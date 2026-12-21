---
name: add-harness
description: Add support for a new AI coding agent harness (such as Claude Code, Cursor, Windsurf, Cline, OpenCode, or a custom internal agent) to SkillDeck — either via a zero-code YAML directory adapter or a full built-in Go HarnessAdapter.
argument-hint: <harness-name>
---

# Add a New Harness to SkillDeck

Use this skill whenever a user wants to integrate a new AI coding agent ("harness") into SkillDeck so its skills, prompts, subagents, context files, visibility modes (`auto` / `manual` / `off`), and session activations work in the SkillDeck CLI and Workbench UI.

## 1. Choose the Integration Tier First

Before writing code, inspect how the target harness stores and toggles its skills, prompts, and agents on disk, then pick **Tier 1** or **Tier 2**:

| Capability | Tier 1: Declarative YAML (`DirectoryAdapter`) | Tier 2: Built-in Go (`HarnessAdapter`) |
| --- | --- | --- |
| Recompile required | No (loaded at startup from `~/.config/skilldeck/harnesses/*.yaml`) | Yes (compiled into `skilldeck`) |
| Global skills / prompts / agents dirs | Yes (`<dir>/<slug>/SKILL.md` and flat `*.md`) | Yes (any directory or file layout) |
| `off` mode | Removes SkillDeck-managed symlink/projection | Native config exclusion (`TOML` / `JSON` / `YAML`) or managed projection |
| `manual` mode | Optional boolean YAML frontmatter key (`manual_frontmatter_flag`) | Any native mechanism (sidecar YAML, frontmatter projection, config flag, bridge extension) |
| Project-scoped overrides (`--project`) | No (`SupportsProjectScope: false`) | Yes (`SupportsProjectScope: true`) |
| Context stack (`CLAUDE.md`, `AGENTS.md`, etc.) | Slugs only (no instruction-file token stack) | Full global + ancestor + project instruction-file stack |
| Cross-harness format conversion | No | Optional via `EntityConverter` (e.g. Markdown ↔ TOML/JSON) |
| Session usage analytics | JSONL glob via `parseSessionJSONL` | Custom transcript parser in `ScanSessionActivations` |

- **Choose Tier 1** when a local user just wants quick global directory-based syncing without modifying Go code.
- **Choose Tier 2** when contributing first-class support for a harness to the SkillDeck repository (especially if it has its own config file, project-level overrides, context stack files, or custom session logs).

---

## 2. Tier 1 — Declarative YAML Directory Adapter (Zero Code)

SkillDeck automatically loads every `*.yaml` / `*.yml` file in `~/.config/skilldeck/harnesses/` (or `$SKILLDECK_HOME/.config/skilldeck/harnesses/`) via `harnesses.LoadDirectoryAdapters` (`internal/catalog/harnesses/directory_adapter.go`).

Create `~/.config/skilldeck/harnesses/<id>.yaml`:

```yaml
id: claude-code
display_name: Claude Code
global_skills_dir: ~/.claude/skills
global_prompts_dir: ~/.claude/commands
global_agents_dir: ~/.claude/agents
# Optional: frontmatter boolean key SkillDeck sets to `true` inside a managed projection for `manual` mode.
# Omit if the harness only supports `auto` and `off`.
manual_frontmatter_flag: disable-model-invocation
# Optional: glob for JSONL session logs to track skill/prompt/agent run counts.
session_glob: ~/.claude/projects/*/*.jsonl
```

Verify immediately with:

```sh
./bin/skilldeck status
```

---

## 3. Tier 2 — Full Built-in Go `HarnessAdapter`

Follow these steps in order when adding a first-class harness adapter to the repository.

### Step 1: Audit the Target Harness Layout

Determine and document:
1. **Global root & install signal** (e.g. `~/.claude`, `~/.cursor`, `~/.opencode`) used for `Descriptor().GlobalRoot` and `DetectedInstalled`.
2. **Global & project entity paths** for `skill`, `prompt`, `agent`, and `context_doc` (including whether the harness also reads shared `~/.agents/skills` or `<project>/.agents/skills`).
3. **Native visibility controls**:
   - How `off` disables an entity **without deleting user files**.
   - Whether `manual` (explicit slash-command only, excluded from implicit model auto-invocation) exists natively; if not, declare only `{auto, off}` in `Descriptor().SupportedModes` (the UI Matrix and CLI automatically adapt to `SupportedModes`!).
4. **Session transcript format & location** for `ScanSessionActivations`.

### Step 2: Enforce SkillDeck's Core Safety Invariants

Every adapter **must** obey four invariants (enforced across `internal/catalog/harnesses/`):

1. **Never mutate or delete canonical user files or external symlinks**:
   - Never edit an original `SKILL.md` in place, and never `os.Remove` a directory or symlink that does not point into SkillDeck's managed projection root (`~/.local/share/skilldeck/projections/`) or carry `.skilldeck-origin.json`.
   - Use `ProjectionManager` (`internal/catalog/harnesses/projection.go`) when generating `manual` projections, and `writeFileAtomic` for all config writes.
2. **Preserve user settings in shared config files**:
   - Parse into `map[string]any` (for JSON) or use a fenced managed block (`# BEGIN SKILLDECK MANAGED BLOCK` ... `# END SKILLDECK MANAGED BLOCK` for TOML/text) so user keys outside SkillDeck's scope are never stripped.
3. **Keep project Git worktrees clean**:
   - If project-scoped `SyncPolicies` writes a local override file inside `<projectRoot>` (like `.pi/settings.json`), register that relative path via `ensureGitInfoExclude(projectRoot, "<relpath>")` — never modify `.gitignore`.
4. **Survive broken symlinks during discovery**:
   - Always resolve entries with `resolveRealPath(mountPath)`. If `resolved.IsBroken` is `true`, still emit the `models.MountInstance` with `IsBroken: true` (do not fail the scan) so **Doctor** can report and fix it.

### Step 3: Add the Model Constant

In `internal/catalog/models/harness.go`, add the new `HarnessID` constant:

```go
const (
	HarnessPi          HarnessID = "pi"
	HarnessCodex       HarnessID = "codex"
	HarnessAntigravity HarnessID = "antigravity"
	Harness<Name>      HarnessID = "<id>"
)
```

### Step 4: Implement `internal/catalog/harnesses/<id>_adapter.go`

Implement all six methods of `harnesses.HarnessAdapter` (`internal/catalog/harnesses/contract.go`):

1. `Descriptor() models.HarnessDescriptor` — declare `ID`, `DisplayName`, `DetectedInstalled`, `GlobalRoot`, `SupportedKinds`, `SupportedModes`, `SupportsProjectScope`, and optional `ConvertibleKinds`.
2. `DiscoverGlobal(ctx context.Context) ([]models.MountInstance, error)` — check `ctx.Err()`, read native config state to set `DetectedMode` (`auto` / `manual` / `off`), and emit `MountInstance` records with deterministic IDs (`fmt.Sprintf("%s:%s:%s", Harness<Name>, scope, mountPath)`).
3. `DiscoverProject(ctx context.Context, projectRoot string) ([]models.MountInstance, error)` — discover project-scoped skills, prompts, agents, and context docs (return `nil, nil` if `SupportsProjectScope` is `false`).
4. `SyncPolicies(ctx context.Context, params SyncPoliciesParams) error` — partition `params.Items` into global vs per-`ProjectRoot` items and atomically apply `auto`, `manual`, and `off` transitions. Remember: when a policy rule is deleted/reset, `CatalogUseCase` sends a trailing `Mode: auto` item so the adapter cleans up exclusions and managed projections.
5. `ResolveContext(ctx context.Context, params ResolveContextParams) (HarnessContextView, error)` — return ordered `InstructionFiles` (global → ancestor → project context docs) and call `resolvePolicySlugs(models.Harness<Name>, params)` for `ActiveAutoSlugs`, `ActiveManualSlugs`, and `OffSlugs`.
6. `ScanSessionActivations(ctx context.Context, since time.Time) ([]models.SessionActivation, error)` — parse session transcripts modified after `since` (use `scanJSONLSessions` from `session_activations.go` if transcripts are JSONL, or custom parsing if structured differently). Note: `scanner.SessionIndexer` (`internal/catalog/scanner/sessions.go`) automatically invokes `adapter.ScanSessionActivations` for every registered harness beyond `pi`/`codex`/`antigravity`.

### Step 5: Wire Registry, Watcher, Compatibility & Optional Hooks

Check each integration point:

1. **Runtime Registry (`cmd/skilldeck/app.go`)**:
   Register `harnesses.New<Name>Adapter(paths.homeDir)` inside `harnesses.NewRegistry(...)` in `newAppRuntime`.
2. **Live Filesystem Watcher (`internal/catalog/usecase/watcher.go`)**:
   Append the new harness's global skill/prompt/agent directories to `DefaultWatchRoots(homeDir)` so edits on disk trigger live UI reloads.
3. **Frontmatter Compatibility (`internal/catalog/domain/compatibility.go`)**:
   Add `models.Harness<Name>` to `isFieldSupportedByHarness` so **Doctor** accurately reports unsupported frontmatter fields.
4. **Optional — Format Converter (`internal/catalog/harnesses/converter.go`)**:
   If the harness requires converted artifacts (e.g. Markdown agent → TOML/JSON), extend `DefaultConverter.CanConvert` and `Convert`.
5. **Optional — Project Worktree & Context Doc Discovery (`internal/catalog/scanner/worktree.go`, `internal/catalog/scanner/discovery.go`)**:
   - Add `.<harness>` to `trackedDirs` / `isAgentArtifactPath` in `worktree.go` if project overrides live in git worktrees.
   - Add harness-specific root context docs (e.g. `CLAUDE.md`) to `scanProjectRoot` in `discovery.go` if not already emitted by `DiscoverProject`.
6. **Frontend (`web/src/`)**:
   No hardcoded harness list exists in `web/src/` — `Graph`, `Matrix`, `Context & Sessions`, and `Inspector` automatically render any harness returned in `snapshot.harnesses`! Verify badge initials in `EntityNode` if two harnesses share the same first letter.

### Step 6: Write Adapter & Regression Tests

In `internal/catalog/harnesses/adapters_test.go`, add table-driven tests covering:
- Global and project discovery (`DetectedMode` for `auto`, `manual`, `off`, plus broken symlinks).
- Full policy sync round-trip (`auto` → `manual` → `off` → `auto`) verifying config cleanliness and projection cleanup.
- External symlink preservation (switching an external symlinked skill to `off` or `manual` must **never** delete the user's symlink target).
- `ResolveContext` instruction-file ordering and token preview counts.

### Step 7: Run All Repository Quality Gates

All gates must pass with zero warnings/issues before finishing:

```sh
make test
make lint
npm --prefix web run lint
npm --prefix web run type-check
make web-build
make build
git checkout -- web/dist/index.html
```

Finally, smoke-test the compiled binary against an isolated sandbox:

```sh
TMP_HOME="$(mktemp -d)"
SKILLDECK_HOME="$TMP_HOME" ./bin/skilldeck status
rm -rf "$TMP_HOME"
```
