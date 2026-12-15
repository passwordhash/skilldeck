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

type BackupManager struct {
	backupsRoot string
}

func NewBackupManager(backupsRoot string) *BackupManager {
	return &BackupManager{backupsRoot: backupsRoot}
}

func (b *BackupManager) CreateBackup(ctx context.Context, issueKind models.IssueKind, summary, targetPath string, meta map[string]string) (models.BackupRecord, error) {
	if err := ctx.Err(); err != nil {
		return models.BackupRecord{}, fmt.Errorf("CreateBackup: %w", err)
	}
	info, err := os.Lstat(targetPath)
	if err != nil {
		return models.BackupRecord{}, fmt.Errorf("CreateBackup: %w", err)
	}
	now := time.Now().UTC()
	id := uuid.NewString()
	backupDir := filepath.Join(b.backupsRoot, fmt.Sprintf("%s-%s", now.Format("20060102T150405Z"), id))
	if err := os.MkdirAll(backupDir, 0o755); err != nil {
		return models.BackupRecord{}, fmt.Errorf("CreateBackup: %w", err)
	}
	restoreMeta := make(map[string]string, len(meta)+2)
	for key, value := range meta {
		restoreMeta[key] = value
	}
	payloadPath := filepath.Join(backupDir, "payload")
	switch {
	case info.Mode()&os.ModeSymlink != 0:
		linkTarget, readErr := os.Readlink(targetPath)
		if readErr != nil {
			return models.BackupRecord{}, fmt.Errorf("CreateBackup: %w", readErr)
		}
		restoreMeta["entryType"] = "symlink"
		restoreMeta["symlinkTarget"] = linkTarget
	case info.IsDir():
		restoreMeta["entryType"] = "directory"
		if err := copyDirectory(targetPath, payloadPath); err != nil {
			return models.BackupRecord{}, fmt.Errorf("CreateBackup: %w", err)
		}
	default:
		restoreMeta["entryType"] = "file"
		if err := copyFile(targetPath, payloadPath, info.Mode().Perm()); err != nil {
			return models.BackupRecord{}, fmt.Errorf("CreateBackup: %w", err)
		}
	}
	record := models.BackupRecord{
		ID:           id,
		IssueKind:    issueKind,
		Summary:      summary,
		OriginalPath: targetPath,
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
	if err := os.MkdirAll(filepath.Dir(record.OriginalPath), 0o755); err != nil {
		return fmt.Errorf("RestoreBackup: %w", err)
	}
	if err := os.RemoveAll(record.OriginalPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("RestoreBackup: %w", err)
	}
	payloadPath := filepath.Join(record.BackupDir, "payload")
	switch record.RestoreMeta["entryType"] {
	case "symlink":
		linkTarget := record.RestoreMeta["symlinkTarget"]
		if err := os.Symlink(linkTarget, record.OriginalPath); err != nil {
			return fmt.Errorf("RestoreBackup: %w", err)
		}
	case "directory":
		tempDir := record.OriginalPath + ".skilldeck-restore-" + uuid.NewString()
		if err := copyDirectory(payloadPath, tempDir); err != nil {
			_ = os.RemoveAll(tempDir)
			return fmt.Errorf("RestoreBackup: %w", err)
		}
		if err := os.Rename(tempDir, record.OriginalPath); err != nil {
			_ = os.RemoveAll(tempDir)
			return fmt.Errorf("RestoreBackup: %w", err)
		}
	default:
		info, err := os.Stat(payloadPath)
		if err != nil {
			return fmt.Errorf("RestoreBackup: %w", err)
		}
		content, err := os.ReadFile(payloadPath)
		if err != nil {
			return fmt.Errorf("RestoreBackup: %w", err)
		}
		if err := writeFileAtomic(record.OriginalPath, content, info.Mode().Perm()); err != nil {
			return fmt.Errorf("RestoreBackup: %w", err)
		}
	}
	return nil
}

func copyDirectory(sourceDir, targetDir string) error {
	return filepath.WalkDir(sourceDir, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relPath, err := filepath.Rel(sourceDir, path)
		if err != nil {
			return err
		}
		destPath := filepath.Join(targetDir, relPath)
		info, err := os.Lstat(path)
		if err != nil {
			return err
		}
		switch {
		case info.Mode()&os.ModeSymlink != 0:
			linkTarget, err := os.Readlink(path)
			if err != nil {
				return err
			}
			return os.Symlink(linkTarget, destPath)
		case info.IsDir():
			return os.MkdirAll(destPath, info.Mode().Perm())
		default:
			return copyFile(path, destPath, info.Mode().Perm())
		}
	})
}

func copyFile(sourcePath, targetPath string, perm os.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(targetPath), 0o755); err != nil {
		return err
	}
	sourceFile, err := os.Open(sourcePath)
	if err != nil {
		return err
	}
	defer func() {
		_ = sourceFile.Close()
	}()
	targetFile, err := os.OpenFile(targetPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, perm)
	if err != nil {
		return err
	}
	if _, err := io.Copy(targetFile, sourceFile); err != nil {
		_ = targetFile.Close()
		return err
	}
	return targetFile.Close()
}
