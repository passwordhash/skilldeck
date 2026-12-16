package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/passwordhash/skilldeck/internal/catalog/clients/jev"
	"github.com/passwordhash/skilldeck/internal/catalog/domain"
	"github.com/passwordhash/skilldeck/internal/catalog/harnesses"
	"github.com/passwordhash/skilldeck/internal/catalog/models"
	"github.com/passwordhash/skilldeck/internal/catalog/scanner"
	"github.com/passwordhash/skilldeck/internal/catalog/storage/sqlite"
	"github.com/passwordhash/skilldeck/internal/catalog/transport/httpapi"
	"github.com/passwordhash/skilldeck/internal/catalog/usecase"
	"github.com/passwordhash/skilldeck/web"
)

const (
	defaultHost           = "127.0.0.1"
	defaultPort           = 7420
	httpReadHeaderTimeout = 10 * time.Second
	httpShutdownTimeout   = 5 * time.Second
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

func runCLI(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return runServe(ctx, nil, stdout, stderr)
	}
	switch args[0] {
	case "serve":
		return runServe(ctx, args[1:], stdout, stderr)
	case "status":
		return runStatus(ctx, args[1:], stdout, stderr)
	case "set":
		return runSet(ctx, args[1:], stdout, stderr)
	case "profile":
		return runProfile(ctx, args[1:], stdout, stderr)
	case "analyze":
		return runAnalyze(ctx, stdout)
	case "doctor":
		return runDoctor(ctx, stdout)
	case "backup":
		return runBackup(ctx, args[1:], stdout)
	default:
		return fmt.Errorf("runCLI: unknown command %q", args[0])
	}
}

func newAppRuntime(ctx context.Context) (*appRuntime, error) {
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
	extraAdapters, err := harnesses.LoadDirectoryAdapters(ctx, paths.harnessesDir, paths.homeDir)
	if err == nil {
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

	catalogUC := usecase.NewCatalogUseCase(usecase.Dependencies{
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
		useCase: catalogUC,
	}, nil
}

func runServe(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	fs.SetOutput(stderr)
	host := fs.String("host", defaultHost, "listen host")
	port := fs.Int("port", defaultPort, "listen port")
	openBrowser := fs.Bool("open", false, "open browser")
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("runServe: %w", err)
	}

	app, err := newAppRuntime(ctx)
	if err != nil {
		return fmt.Errorf("runServe: %w", err)
	}
	defer func() {
		_ = app.Close()
	}()

	watchRoots := []string{
		filepath.Join(app.paths.homeDir, ".agents", "skills"),
		filepath.Join(app.paths.homeDir, ".pi", "agent"),
		filepath.Join(app.paths.homeDir, ".codex"),
		filepath.Join(app.paths.homeDir, ".gemini", "config"),
	}
	_ = usecase.StartWatcher(ctx, watchRoots, func() {
		_, _ = app.useCase.Scan(ctx)
	})

	staticFS, err := web.StaticFS()
	if err != nil {
		return fmt.Errorf("runServe: %w", err)
	}
	handler := httpapi.NewServer(app.useCase, staticFS)
	addr := fmt.Sprintf("%s:%d", *host, *port)
	srv := &http.Server{
		Addr:              addr,
		Handler:           handler,
		ReadHeaderTimeout: httpReadHeaderTimeout,
	}

	serverErrCh := make(chan error, 1)
	go func() {
		err := srv.ListenAndServe()
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			serverErrCh <- err
			return
		}
		serverErrCh <- nil
	}()

	url := fmt.Sprintf("http://%s", addr)
	_, _ = fmt.Fprintf(stdout, "SkillDeck listening on %s\n", url)
	if *openBrowser {
		openURL(ctx, url)
	}

	select {
	case err := <-serverErrCh:
		if err != nil {
			return fmt.Errorf("runServe: %w", err)
		}
		return nil
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), httpShutdownTimeout)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
		return nil
	}
}

func runStatus(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	fs.SetOutput(stderr)
	project := fs.String("project", "", "project root")
	if err := fs.Parse(args); err != nil {
		return fmt.Errorf("runStatus: %w", err)
	}

	app, err := newAppRuntime(ctx)
	if err != nil {
		return fmt.Errorf("runStatus: %w", err)
	}
	defer func() {
		_ = app.Close()
	}()

	snapshot, err := app.useCase.GetSnapshot(ctx, *project)
	if err != nil {
		return fmt.Errorf("runStatus: %w", err)
	}

	tw := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "HARNESS\tAUTO\tMANUAL\tOFF\tSTARTUP TOKENS")
	for _, descriptor := range snapshot.Harnesses {
		preview, prevErr := app.useCase.GetContextPreview(ctx, descriptor.ID, *project)
		if prevErr != nil {
			continue
		}
		_, _ = fmt.Fprintf(
			tw,
			"%s\t%d\t%d\t%d\t%d\n",
			descriptor.ID,
			len(preview.AutoItems),
			len(preview.ManualItems),
			len(preview.OffItems),
			preview.TotalStartupTokens,
		)
	}
	_ = tw.Flush()
	_, _ = fmt.Fprintf(
		stdout,
		"\nEntities: %d | Doctor: %d total (%d errors, %d warnings, %d info)\n",
		len(snapshot.Entities),
		snapshot.DoctorSummary.TotalCount,
		snapshot.DoctorSummary.ErrorCount,
		snapshot.DoctorSummary.WarningCount,
		snapshot.DoctorSummary.InfoCount,
	)
	return nil
}

func runSet(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) < 1 {
		return fmt.Errorf("runSet: %w: entity name is required", models.ErrInvalidInput)
	}
	entityName := args[0]
	fs := flag.NewFlagSet("set", flag.ContinueOnError)
	fs.SetOutput(stderr)
	harnessFlag := fs.String("harness", "all", "harness id or all")
	modeFlag := fs.String("mode", "", "auto|manual|off")
	projectFlag := fs.String("project", "", "project root")
	if err := fs.Parse(args[1:]); err != nil {
		return fmt.Errorf("runSet: %w", err)
	}

	mode, err := models.ParseVisibilityMode(*modeFlag)
	if err != nil {
		return fmt.Errorf("runSet: %w", err)
	}

	app, err := newAppRuntime(ctx)
	if err != nil {
		return fmt.Errorf("runSet: %w", err)
	}
	defer func() {
		_ = app.Close()
	}()

	snapshot, err := app.useCase.GetSnapshot(ctx, *projectFlag)
	if err != nil {
		return fmt.Errorf("runSet: %w", err)
	}
	entity, err := findEntityByNameOrID(snapshot.Entities, entityName)
	if err != nil {
		return fmt.Errorf("runSet: %w", err)
	}

	scope := models.PolicyScopeGlobal
	if *projectFlag != "" {
		scope = models.PolicyScopeProject
	}

	targetHarnesses := make([]models.HarnessID, 0)
	if *harnessFlag == "all" {
		for _, descriptor := range snapshot.Harnesses {
			if descriptorSupportsMode(descriptor, entity.Kind, mode) {
				targetHarnesses = append(targetHarnesses, descriptor.ID)
			}
		}
	} else {
		targetHarnesses = append(targetHarnesses, models.HarnessID(*harnessFlag))
	}

	items := make([]models.SetPolicyIn, 0, len(targetHarnesses))
	for _, harnessID := range targetHarnesses {
		items = append(items, models.SetPolicyIn{
			EntityID:    entity.ID,
			HarnessID:   harnessID,
			Scope:       scope,
			ProjectRoot: *projectFlag,
			Mode:        mode,
		})
	}
	results, err := app.useCase.SetPoliciesBulk(ctx, models.BulkPolicyIn{Items: items})
	if err != nil {
		return fmt.Errorf("runSet: %w", err)
	}
	_, _ = fmt.Fprintf(stdout, "Updated %d policy rule(s) for %s -> %s\n", len(results), entity.CanonicalName, mode)
	return nil
}

func runProfile(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("runProfile: %w: subcommand required (list|save|apply)", models.ErrInvalidInput)
	}
	app, err := newAppRuntime(ctx)
	if err != nil {
		return fmt.Errorf("runProfile: %w", err)
	}
	defer func() {
		_ = app.Close()
	}()

	switch args[0] {
	case "list":
		profiles, listErr := app.useCase.ListProfiles(ctx)
		if listErr != nil {
			return fmt.Errorf("runProfile: %w", listErr)
		}
		tw := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
		_, _ = fmt.Fprintln(tw, "ID\tNAME\tENTRIES\tDESCRIPTION")
		for _, profile := range profiles {
			_, _ = fmt.Fprintf(tw, "%s\t%s\t%d\t%s\n", profile.ID, profile.Name, len(profile.Entries), profile.Description)
		}
		_ = tw.Flush()
		return nil
	case "save":
		if len(args) < 2 {
			return fmt.Errorf("runProfile: %w: profile name required", models.ErrInvalidInput)
		}
		name := args[1]
		fs := flag.NewFlagSet("profile save", flag.ContinueOnError)
		fs.SetOutput(stderr)
		description := fs.String("description", "", "profile description")
		if parseErr := fs.Parse(args[2:]); parseErr != nil {
			return fmt.Errorf("runProfile: %w", parseErr)
		}
		profile, createErr := app.useCase.CreateProfile(ctx, models.CreateProfileIn{
			Name:        name,
			Description: *description,
		})
		if createErr != nil {
			return fmt.Errorf("runProfile: %w", createErr)
		}
		_, _ = fmt.Fprintf(stdout, "Saved profile %s (%s) with %d entries\n", profile.Name, profile.ID, len(profile.Entries))
		return nil
	case "apply":
		if len(args) < 2 {
			return fmt.Errorf("runProfile: %w: profile name or id required", models.ErrInvalidInput)
		}
		if _, applyErr := app.useCase.ApplyProfile(ctx, args[1]); applyErr != nil {
			return fmt.Errorf("runProfile: %w", applyErr)
		}
		_, _ = fmt.Fprintf(stdout, "Applied profile %s\n", args[1])
		return nil
	default:
		return fmt.Errorf("runProfile: unknown subcommand %q", args[0])
	}
}

func runAnalyze(ctx context.Context, stdout io.Writer) error {
	app, err := newAppRuntime(ctx)
	if err != nil {
		return fmt.Errorf("runAnalyze: %w", err)
	}
	defer func() {
		_ = app.Close()
	}()

	summary, err := app.useCase.AnalyzeJev(ctx)
	if err != nil {
		return fmt.Errorf("runAnalyze: %w", err)
	}
	_, _ = fmt.Fprintf(
		stdout,
		"Analyzed: %d | Cached: %d | Edges: %d | Collisions: %d | Cost: $%.4f\n",
		summary.AnalyzedEntities,
		summary.CachedEntities,
		summary.DiscoveredEdges,
		summary.CollisionsFound,
		summary.EstimatedCostUSD,
	)
	return nil
}

func runDoctor(ctx context.Context, stdout io.Writer) error {
	app, err := newAppRuntime(ctx)
	if err != nil {
		return fmt.Errorf("runDoctor: %w", err)
	}
	defer func() {
		_ = app.Close()
	}()

	snapshot, err := app.useCase.GetSnapshot(ctx, "")
	if err != nil {
		return fmt.Errorf("runDoctor: %w", err)
	}
	if len(snapshot.DoctorSummary.Issues) == 0 {
		_, _ = fmt.Fprintln(stdout, "No doctor issues found.")
		return nil
	}
	tw := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(tw, "SEVERITY\tKIND\tENTITY\tTITLE")
	for _, issue := range snapshot.DoctorSummary.Issues {
		_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", issue.Severity, issue.Kind, issue.EntityName, issue.Title)
	}
	_ = tw.Flush()
	return nil
}

func runBackup(ctx context.Context, args []string, stdout io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("runBackup: %w: subcommand required (list|restore)", models.ErrInvalidInput)
	}
	app, err := newAppRuntime(ctx)
	if err != nil {
		return fmt.Errorf("runBackup: %w", err)
	}
	defer func() {
		_ = app.Close()
	}()

	switch args[0] {
	case "list":
		backups, listErr := app.useCase.ListBackups(ctx)
		if listErr != nil {
			return fmt.Errorf("runBackup: %w", listErr)
		}
		tw := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
		_, _ = fmt.Fprintln(tw, "ID\tISSUE\tORIGINAL PATH\tCREATED")
		for _, record := range backups {
			_, _ = fmt.Fprintf(tw, "%s\t%s\t%s\t%s\n", record.ID, record.IssueKind, record.OriginalPath, record.CreatedAt.Format(time.RFC3339))
		}
		_ = tw.Flush()
		return nil
	case "restore":
		if len(args) < 2 {
			return fmt.Errorf("runBackup: %w: backup id required", models.ErrInvalidInput)
		}
		record, restoreErr := app.useCase.RestoreBackup(ctx, args[1])
		if restoreErr != nil {
			return fmt.Errorf("runBackup: %w", restoreErr)
		}
		_, _ = fmt.Fprintf(stdout, "Restored backup %s to %s\n", record.ID, record.OriginalPath)
		return nil
	default:
		return fmt.Errorf("runBackup: unknown subcommand %q", args[0])
	}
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

func findEntityByNameOrID(entities []models.Entity, nameOrID string) (models.Entity, error) {
	for _, entity := range entities {
		if entity.ID == nameOrID || entity.CanonicalName == nameOrID {
			return entity, nil
		}
	}
	return models.Entity{}, fmt.Errorf("findEntityByNameOrID: %w: %s", models.ErrNotFound, nameOrID)
}

func descriptorSupportsMode(
	descriptor models.HarnessDescriptor,
	kind models.EntityKind,
	mode models.VisibilityMode,
) bool {
	supported, ok := descriptor.SupportedModes[kind]
	if !ok {
		return false
	}
	for _, candidate := range supported {
		if candidate == mode {
			return true
		}
	}
	return false
}

func openURL(ctx context.Context, targetURL string) {
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.CommandContext(ctx, "open", targetURL)
	case "windows":
		cmd = exec.CommandContext(ctx, "rundll32", "url.dll,FileProtocolHandler", targetURL)
	default:
		cmd = exec.CommandContext(ctx, "xdg-open", targetURL)
	}
	_ = cmd.Start()
}
