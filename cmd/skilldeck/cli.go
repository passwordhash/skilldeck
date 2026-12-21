package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/passwordhash/skilldeck/internal/catalog/models"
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
		return runAnalyze(ctx, stdout, stderr)
	case "doctor":
		return runDoctor(ctx, stdout, stderr)
	case "backup":
		return runBackup(ctx, args[1:], stdout, stderr)
	default:
		return fmt.Errorf("runCLI: unknown command %q", args[0])
	}
}

func runServe(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	flagSet := flag.NewFlagSet("serve", flag.ContinueOnError)
	flagSet.SetOutput(stderr)
	host := flagSet.String("host", defaultHost, "listen host")
	port := flagSet.Int("port", defaultPort, "listen port")
	openBrowser := flagSet.Bool("open", false, "open browser")
	if err := flagSet.Parse(args); err != nil {
		return fmt.Errorf("runServe: %w", err)
	}

	app, err := newAppRuntime(ctx, stderr)
	if err != nil {
		return fmt.Errorf("runServe: %w", err)
	}
	defer func() {
		_ = app.Close()
	}()

	warn := func(format string, args ...any) {
		if stderr != nil {
			_, _ = fmt.Fprintf(stderr, "warning: "+format+"\n", args...)
		}
	}
	// One scan at startup: projects and file anomalies live only in process memory.
	if _, scanErr := app.useCase.Scan(ctx); scanErr != nil {
		warn("startup scan failed: %v", scanErr)
	}
	if syncErr := app.useCase.SyncPoliciesFromStore(ctx); syncErr != nil {
		warn("harness configs were not synced with stored policies: %v", syncErr)
	}

	watchRoots := usecase.DefaultWatchRoots(app.paths.homeDir)
	watchErr := usecase.StartWatcher(ctx, watchRoots, func() error {
		_, err := app.useCase.Scan(ctx)
		return err
	}, func(err error) {
		warn("%v", err)
	})
	if watchErr != nil {
		warn("filesystem watcher disabled: %v", watchErr)
	}

	staticFS, err := web.StaticFS()
	if err != nil {
		return fmt.Errorf("runServe: %w", err)
	}
	handler := httpapi.NewServer(app.useCase, staticFS)
	listenAddress := fmt.Sprintf("%s:%d", *host, *port)
	httpServer := &http.Server{
		Addr:              listenAddress,
		Handler:           handler,
		ReadHeaderTimeout: httpReadHeaderTimeout,
	}

	serverErrCh := make(chan error, 1)
	go func() {
		listenErr := httpServer.ListenAndServe()
		if listenErr != nil && !errors.Is(listenErr, http.ErrServerClosed) {
			serverErrCh <- listenErr
			return
		}
		serverErrCh <- nil
	}()

	serverURL := fmt.Sprintf("http://%s", listenAddress)
	_, _ = fmt.Fprintf(stdout, "SkillDeck listening on %s\n", serverURL)
	if *openBrowser {
		openURL(ctx, serverURL)
	}

	select {
	case serveErr := <-serverErrCh:
		if serveErr != nil {
			return fmt.Errorf("runServe: %w", serveErr)
		}
		return nil
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), httpShutdownTimeout)
		defer cancel()
		if shutdownErr := httpServer.Shutdown(shutdownCtx); shutdownErr != nil && stderr != nil {
			_, _ = fmt.Fprintf(stderr, "warning: http server shutdown failed: %v\n", shutdownErr)
		}
		return nil
	}
}

func runStatus(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	flagSet := flag.NewFlagSet("status", flag.ContinueOnError)
	flagSet.SetOutput(stderr)
	project := flagSet.String("project", "", "project root")
	if err := flagSet.Parse(args); err != nil {
		return fmt.Errorf("runStatus: %w", err)
	}

	app, err := newAppRuntime(ctx, stderr)
	if err != nil {
		return fmt.Errorf("runStatus: %w", err)
	}
	defer func() {
		_ = app.Close()
	}()
	if _, scanErr := app.useCase.Scan(ctx); scanErr != nil {
		return fmt.Errorf("runStatus: %w", scanErr)
	}

	snapshot, err := app.useCase.GetSnapshot(ctx, *project)
	if err != nil {
		return fmt.Errorf("runStatus: %w", err)
	}

	tabWriter := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(tabWriter, "HARNESS\tAUTO\tMANUAL\tOFF\tSTARTUP TOKENS")
	for _, descriptor := range snapshot.Harnesses {
		preview, previewErr := app.useCase.GetContextPreview(ctx, descriptor.ID, *project)
		if previewErr != nil {
			continue
		}
		_, _ = fmt.Fprintf(
			tabWriter,
			"%s\t%d\t%d\t%d\t%d\n",
			descriptor.ID,
			len(preview.AutoItems),
			len(preview.ManualItems),
			len(preview.OffItems),
			preview.TotalStartupTokens,
		)
	}
	_ = tabWriter.Flush()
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
	flagSet := flag.NewFlagSet("set", flag.ContinueOnError)
	flagSet.SetOutput(stderr)
	harnessFlag := flagSet.String("harness", "all", "harness id or all")
	modeFlag := flagSet.String("mode", "", "auto|manual|off")
	projectFlag := flagSet.String("project", "", "project root")
	if err := flagSet.Parse(args[1:]); err != nil {
		return fmt.Errorf("runSet: %w", err)
	}
	if strings.TrimSpace(*projectFlag) != "" {
		absoluteProject, absErr := filepath.Abs(*projectFlag)
		if absErr != nil {
			return fmt.Errorf("runSet: %w", absErr)
		}
		*projectFlag = filepath.Clean(absoluteProject)
	}

	mode, err := models.ParseVisibilityMode(*modeFlag)
	if err != nil {
		return fmt.Errorf("runSet: %w", err)
	}

	app, err := newAppRuntime(ctx, stderr)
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
	_ = entity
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

	if len(targetHarnesses) == 0 {
		harnessIDs := make([]string, 0, len(snapshot.Harnesses))
		for _, descriptor := range snapshot.Harnesses {
			harnessIDs = append(harnessIDs, string(descriptor.ID))
		}
		if stderr != nil {
			_, _ = fmt.Fprintf(
				stderr,
				"warning: no harness supports mode %s for %s %q (harnesses: %s)\n",
				mode,
				entity.Kind,
				entity.CanonicalName,
				strings.Join(harnessIDs, ", "),
			)
		}
		return fmt.Errorf("runSet: %w", models.ErrUnsupportedMode)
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
	result, err := app.useCase.SetPoliciesBulk(ctx, models.BulkPolicyIn{Items: items})
	if err != nil {
		return fmt.Errorf("runSet: %w", err)
	}
	_, _ = fmt.Fprintf(stdout, "Updated %d policy rule(s) for %s -> %s\n", result.UpdatedCount, entity.CanonicalName, mode)
	return nil
}

func runProfile(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("runProfile: %w: subcommand required (list|save|apply)", models.ErrInvalidInput)
	}
	app, err := newAppRuntime(ctx, stderr)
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
		tabWriter := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
		_, _ = fmt.Fprintln(tabWriter, "ID\tNAME\tENTRIES\tDESCRIPTION")
		for _, profile := range profiles {
			_, _ = fmt.Fprintf(tabWriter, "%s\t%s\t%d\t%s\n", profile.ID, profile.Name, len(profile.Entries), profile.Description)
		}
		_ = tabWriter.Flush()
		return nil
	case "save":
		if len(args) < 2 {
			return fmt.Errorf("runProfile: %w: profile name required", models.ErrInvalidInput)
		}
		name := args[1]
		flagSet := flag.NewFlagSet("profile save", flag.ContinueOnError)
		flagSet.SetOutput(stderr)
		description := flagSet.String("description", "", "profile description")
		if parseErr := flagSet.Parse(args[2:]); parseErr != nil {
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
		if _, scanErr := app.useCase.Scan(ctx); scanErr != nil {
			return fmt.Errorf("runProfile: %w", scanErr)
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

func runAnalyze(ctx context.Context, stdout, stderr io.Writer) error {
	app, err := newAppRuntime(ctx, stderr)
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

func runDoctor(ctx context.Context, stdout, stderr io.Writer) error {
	app, err := newAppRuntime(ctx, stderr)
	if err != nil {
		return fmt.Errorf("runDoctor: %w", err)
	}
	defer func() {
		_ = app.Close()
	}()

	if _, scanErr := app.useCase.Scan(ctx); scanErr != nil {
		return fmt.Errorf("runDoctor: %w", scanErr)
	}
	snapshot, err := app.useCase.GetSnapshot(ctx, "")
	if err != nil {
		return fmt.Errorf("runDoctor: %w", err)
	}
	if len(snapshot.DoctorSummary.Issues) == 0 {
		_, _ = fmt.Fprintln(stdout, "No doctor issues found.")
		return nil
	}
	tabWriter := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
	_, _ = fmt.Fprintln(tabWriter, "SEVERITY\tKIND\tENTITY\tTITLE")
	for _, issue := range snapshot.DoctorSummary.Issues {
		_, _ = fmt.Fprintf(tabWriter, "%s\t%s\t%s\t%s\n", issue.Severity, issue.Kind, issue.EntityName, issue.Title)
	}
	_ = tabWriter.Flush()
	return nil
}

func runBackup(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	if len(args) == 0 {
		return fmt.Errorf("runBackup: %w: subcommand required (list|restore)", models.ErrInvalidInput)
	}
	app, err := newAppRuntime(ctx, stderr)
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
		tabWriter := tabwriter.NewWriter(stdout, 0, 4, 2, ' ', 0)
		_, _ = fmt.Fprintln(tabWriter, "ID\tISSUE\tORIGINAL PATH\tCREATED")
		for _, record := range backups {
			_, _ = fmt.Fprintf(tabWriter, "%s\t%s\t%s\t%s\n", record.ID, record.IssueKind, record.OriginalPath, record.CreatedAt.Format(time.RFC3339))
		}
		_ = tabWriter.Flush()
		return nil
	case "restore":
		if len(args) < 2 {
			return fmt.Errorf("runBackup: %w: backup id required", models.ErrInvalidInput)
		}
		result, restoreErr := app.useCase.RestoreBackup(ctx, args[1])
		if restoreErr != nil {
			return fmt.Errorf("runBackup: %w", restoreErr)
		}
		_, _ = fmt.Fprintf(stdout, "Restored backup %s to %s\n", result.Record.ID, result.Record.OriginalPath)
		if result.PreRestoreBackup != nil {
			_, _ = fmt.Fprintf(
				stdout,
				"Previous state of %s saved as pre-restore backup %s\n",
				result.PreRestoreBackup.OriginalPath,
				result.PreRestoreBackup.ID,
			)
		}
		return nil
	default:
		return fmt.Errorf("runBackup: unknown subcommand %q", args[0])
	}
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
	var command *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		command = exec.CommandContext(ctx, "open", targetURL)
	case "windows":
		command = exec.CommandContext(ctx, "rundll32", "url.dll,FileProtocolHandler", targetURL)
	default:
		command = exec.CommandContext(ctx, "xdg-open", targetURL)
	}
	_ = command.Start()
}
