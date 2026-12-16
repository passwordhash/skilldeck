package main

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/passwordhash/skilldeck/internal/catalog/clients/jev"
	"github.com/passwordhash/skilldeck/internal/catalog/domain"
	"github.com/passwordhash/skilldeck/internal/catalog/harnesses"
	"github.com/passwordhash/skilldeck/internal/catalog/models"
	"github.com/passwordhash/skilldeck/internal/catalog/scanner"
	"github.com/passwordhash/skilldeck/internal/catalog/storage/sqlite"
	"github.com/passwordhash/skilldeck/internal/catalog/usecase"
)

type appPaths struct {
	homeDir        string
	dbPath         string
	projectionsDir string
	backupsDir     string
	configPath     string
	harnessesDir   string
}

type appRuntime struct {
	paths   appPaths
	store   *sqlite.Store
	useCase *usecase.CatalogUseCase
}

func (a *appRuntime) Close() error {
	if a == nil || a.store == nil {
		return nil
	}
	return a.store.Close()
}

func newAppRuntime(ctx context.Context, stderr io.Writer) (*appRuntime, error) {
	paths, err := resolveAppPaths()
	if err != nil {
		return nil, fmt.Errorf("newAppRuntime: %w", err)
	}

	store, err := sqlite.Open(ctx, paths.dbPath)
	if err != nil {
		return nil, fmt.Errorf("newAppRuntime: %w", err)
	}

	registry := harnesses.NewRegistry(
		harnesses.NewPiAdapter(paths.homeDir),
		harnesses.NewCodexAdapter(paths.homeDir, harnesses.NewDefaultConverter()),
		harnesses.NewAntigravityAdapter(paths.homeDir),
	)
	extraAdapters, adapterErr := harnesses.LoadDirectoryAdapters(ctx, paths.harnessesDir, paths.homeDir)
	if adapterErr != nil {
		if stderr != nil {
			_, _ = fmt.Fprintf(stderr, "warning: failed to load custom directory adapters: %v\n", adapterErr)
		}
	} else {
		for _, adapter := range extraAdapters {
			registry.Register(adapter)
		}
	}

	catalogScanner := scanner.NewScanner(registry, scanner.ScanOptions{
		HomeDir:        paths.homeDir,
		DocumentParser: parseDocumentAdapter,
	})
	sessionIndexer := scanner.NewSessionIndexer(registry, paths.homeDir)
	backupManager := harnesses.NewBackupManager(paths.backupsDir)
	jevClient := jev.NewClient(nil)

	catalogUseCase := usecase.NewCatalogUseCase(usecase.Dependencies{
		Store:          store,
		Scanner:        catalogScanner,
		SessionIndexer: sessionIndexer,
		Registry:       registry,
		JevClient:      jevClient,
		BackupManager:  backupManager,
		ConfigPath:     paths.configPath,
		ProjectionRoot: paths.projectionsDir,
		HomeDir:        paths.homeDir,
	})

	return &appRuntime{
		paths:   paths,
		store:   store,
		useCase: catalogUseCase,
	}, nil
}

func resolveAppPaths() (appPaths, error) {
	homeDir := strings.TrimSpace(os.Getenv("SKILLDECK_HOME"))
	if homeDir == "" {
		resolved, err := os.UserHomeDir()
		if err != nil {
			return appPaths{}, fmt.Errorf("resolveAppPaths: %w", err)
		}
		homeDir = resolved
	}
	dataRoot := filepath.Join(homeDir, ".local", "share", "skilldeck")
	configRoot := filepath.Join(homeDir, ".config", "skilldeck")
	return appPaths{
		homeDir:        homeDir,
		dbPath:         filepath.Join(dataRoot, "state.db"),
		projectionsDir: filepath.Join(dataRoot, "projections"),
		backupsDir:     filepath.Join(dataRoot, "backups"),
		configPath:     filepath.Join(configRoot, "config.json"),
		harnessesDir:   filepath.Join(configRoot, "harnesses"),
	}, nil
}

func parseDocumentAdapter(kind models.EntityKind, raw string) (scanner.DocumentParseOutput, error) {
	parsed, err := domain.ParseDocument(kind, raw)
	if err != nil {
		return scanner.DocumentParseOutput{}, fmt.Errorf("parseDocumentAdapter: %w", err)
	}
	return scanner.DocumentParseOutput{
		Frontmatter: parsed.Frontmatter,
		Body:        parsed.Body,
		Blocks:      parsed.Blocks,
	}, nil
}
