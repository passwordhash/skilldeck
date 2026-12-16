package harnesses

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"github.com/google/uuid"
	"github.com/passwordhash/skilldeck/internal/catalog/models"
)

type CreateBackupParams struct {
	IssueKind  models.IssueKind
	Summary    string
	TargetPath string
	Meta       map[string]string
}

type BackupManager struct {
	backupsRoot string
}

func NewBackupManager(backupsRoot string) *BackupManager {
	return &BackupManager{backupsRoot: backupsRoot}
}

func (b *BackupManager) CreateBackup(ctx context.Context, params CreateBackupParams) (models.BackupRecord, error) {
	if err := ctx.Err(); err != nil {
		return models.BackupRecord{}, fmt.Errorf("CreateBackup: %w", err)
	}
	info, err := os.Lstat(params.TargetPath)
	if err != nil {
		return models.BackupRecord{}, fmt.Errorf("CreateBackup: %w", err)
	}
	now := time.Now().UTC()
	id := uuid.NewString()
	backupDir := filepath.Join(b.backupsRoot, fmt.Sprintf("%s-%s", now.Format("20060102T150405Z"), id))
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		return models.BackupRecord{}, fmt.Errorf("CreateBackup: %w", err)
	}
	restoreMeta := make(map[string]string, len(params.Meta)+2)
	for key, value := range params.Meta {
		restoreMeta[key] = value
	}
	payloadPath := filepath.Join(backupDir, "payload")
	switch {
	case info.Mode()&os.ModeSymlink != 0:
		linkTarget, readErr := os.Readlink(params.TargetPath)
		if readErr != nil {
			return models.BackupRecord{}, fmt.Errorf("CreateBackup: %w", readErr)
		}
		restoreMeta["entryType"] = "symlink"
		restoreMeta["symlinkTarget"] = linkTarget
	case info.IsDir():
		restoreMeta["entryType"] = "directory"
		if err := copyDirectory(params.TargetPath, payloadPath); err != nil {
			return models.BackupRecord{}, fmt.Errorf("CreateBackup: %w", err)
		}
	default:
		restoreMeta["entryType"] = "file"
		if err := copyFile(params.TargetPath, payloadPath, info.Mode().Perm()); err != nil {
			return models.BackupRecord{}, fmt.Errorf("CreateBackup: %w", err)
		}
	}
	record := models.BackupRecord{
		ID:           id,
		IssueKind:    params.IssueKind,
		Summary:      params.Summary,
		OriginalPath: params.TargetPath,
		BackupDir:    backupDir,
		RestoreMeta:  restoreMeta,
		CreatedAt:    now,
	}
	metaBytes, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return models.BackupRecord{}, fmt.Errorf("CreateBackup: %w", err)
	}
	metaBytes = append(metaBytes, '\n')
	if err := writeFileAtomic(filepath.Join(backupDir, "meta.json"), metaBytes, 0o644); err != nil {
		return models.BackupRecord{}, fmt.Errorf("CreateBackup: %w", err)
	}
	return record, nil
}

func (b *BackupManager) RestoreBackup(ctx context.Context, record models.BackupRecord) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("RestoreBackup: %w", err)
	}
	if record.OriginalPath == "" || record.BackupDir == "" {
		return fmt.Errorf("RestoreBackup: %w", models.ErrInvalidInput)
	}
	if _, err := os.Stat(record.BackupDir); err != nil {
		return fmt.Errorf("RestoreBackup: %w", err)
	}
	if err := os.MkdirAll(filepath.Dir(record.OriginalPath), 0o755); err != nil {
		return fmt.Errorf("RestoreBackup: %w", err)
	}
	payloadPath := filepath.Join(record.BackupDir, "payload")
	stagedPath := record.OriginalPath + ".skilldeck-restore-" + uuid.NewString()
	switch record.RestoreMeta["entryType"] {
	case "symlink":
		linkTarget := record.RestoreMeta["symlinkTarget"]
		if linkTarget == "" {
			return fmt.Errorf("RestoreBackup: %w", models.ErrInvalidInput)
		}
		if err := os.Symlink(linkTarget, stagedPath); err != nil {
			return fmt.Errorf("RestoreBackup: %w", err)
		}
	case "directory":
		if _, err := os.Stat(payloadPath); err != nil {
			return fmt.Errorf("RestoreBackup: %w", err)
		}
		if err := copyDirectory(payloadPath, stagedPath); err != nil {
			_ = os.RemoveAll(stagedPath)
			return fmt.Errorf("RestoreBackup: %w", err)
		}
	default:
		info, err := os.Stat(payloadPath)
		if err != nil {
			return fmt.Errorf("RestoreBackup: %w", err)
		}
		if err := copyFile(payloadPath, stagedPath, info.Mode().Perm()); err != nil {
			_ = os.RemoveAll(stagedPath)
			return fmt.Errorf("RestoreBackup: %w", err)
		}
	}
	if err := os.RemoveAll(record.OriginalPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		_ = os.RemoveAll(stagedPath)
		return fmt.Errorf("RestoreBackup: %w", err)
	}
	if err := os.Rename(stagedPath, record.OriginalPath); err != nil {
		_ = os.RemoveAll(stagedPath)
		return fmt.Errorf("RestoreBackup: %w", err)
	}
	return nil
}

func copyDirectory(sourceDir, targetDir string) error {
	err := filepath.WalkDir(sourceDir, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return fmt.Errorf("copyDirectory: %w", walkErr)
		}
		relativePath, err := filepath.Rel(sourceDir, path)
		if err != nil {
			return fmt.Errorf("copyDirectory: %w", err)
		}
		destinationPath := filepath.Join(targetDir, relativePath)
		info, err := os.Lstat(path)
		if err != nil {
			return fmt.Errorf("copyDirectory: %w", err)
		}
		switch {
		case info.Mode()&os.ModeSymlink != 0:
			linkTarget, err := os.Readlink(path)
			if err != nil {
				return fmt.Errorf("copyDirectory: %w", err)
			}
			if err := os.Symlink(linkTarget, destinationPath); err != nil {
				return fmt.Errorf("copyDirectory: %w", err)
			}
			return nil
		case info.IsDir():
			if err := os.MkdirAll(destinationPath, info.Mode().Perm()); err != nil {
				return fmt.Errorf("copyDirectory: %w", err)
			}
			return nil
		default:
			if err := copyFile(path, destinationPath, info.Mode().Perm()); err != nil {
				return fmt.Errorf("copyDirectory: %w", err)
			}
			return nil
		}
	})
	if err != nil {
		return fmt.Errorf("copyDirectory: %w", err)
	}
	return nil
}

func copyFile(sourcePath, targetPath string, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		return fmt.Errorf("copyFile: %w", err)
	}
	sourceFile, err := os.Open(sourcePath)
	if err != nil {
		return fmt.Errorf("copyFile: %w", err)
	}
	defer func() {
		_ = sourceFile.Close()
	}()
	targetFile, err := os.OpenFile(targetPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return fmt.Errorf("copyFile: %w", err)
	}
	if _, err := io.Copy(targetFile, sourceFile); err != nil {
		_ = targetFile.Close()
		return fmt.Errorf("copyFile: %w", err)
	}
	if err := targetFile.Close(); err != nil {
		return fmt.Errorf("copyFile: %w", err)
	}
	return nil
}
