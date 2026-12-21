package harnesses

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/passwordhash/skilldeck/internal/catalog/models"
)

const piBridgeExtensionMarker = "skilldeckBridgeExtension"

const piBridgeExtensionSource = `import {
  type ExtensionAPI,
  type ExtensionCommandContext,
  type ExtensionContext,
  type InputEvent,
  type SessionStartEvent,
} from "@earendil-works/pi-coding-agent";
import { readdir, readFile, stat, writeFile } from "node:fs/promises";
import { homedir } from "node:os";
import { basename, join } from "node:path";

interface ProjectionOrigin {
  canonicalPath: string;
  sourceModifiedUnix?: number;
  sourceMtimeUnix?: number;
  mode: string;
  harness` + "Id" + `: string;
}

const ORIGIN_FILE = ".skilldeck-origin.json";
const DISABLE_MODEL_FLAG = "disable-model-invocation: true";

function withDisableModelFlag(frontmatter: string): string {
  const lines = frontmatter
    .split("\n")
    .filter((line) => !line.trim().startsWith("disable-model-invocation:"));
  lines.push(DISABLE_MODEL_FLAG);
  return lines.join("\n");
}

function patchDisableModelInvocation(content: string): string {
  const normalized = content.replaceAll("\r\n", "\n");
  if (!normalized.startsWith("---\n")) {
    return ` + "`---\\n${DISABLE_MODEL_FLAG}\\n---\\n${normalized}`" + `;
  }
  const rest = normalized.slice(4);
  const endIndex = rest.indexOf("\n---\n");
  if (endIndex >= 0) {
    const frontmatter = withDisableModelFlag(rest.slice(0, endIndex));
    return ` + "`---\\n${frontmatter}\\n---\\n${rest.slice(endIndex + 5)}`" + `;
  }
  if (rest.endsWith("\n---")) {
    const frontmatter = withDisableModelFlag(rest.slice(0, -4));
    return ` + "`---\\n${frontmatter}\\n---\\n`" + `;
  }
  return ` + "`---\\n${DISABLE_MODEL_FLAG}\\n---\\n${normalized}`" + `;
}

function resolveSourceSkillPath(canonicalPath: string): string {
  if (basename(canonicalPath) === "SKILL.md") {
    return canonicalPath;
  }
  return join(canonicalPath, "SKILL.md");
}

function resolveProjectionRoots(): string[] {
  const roots = [
    join(homedir(), ".local", "share", "skilldeck", "projections", "pi", "skills"),
  ];
  const agentDir = process.env.PI_CODING_AGENT_DIR?.trim() ?? "";
  if (agentDir !== "") {
    roots.push(join(agentDir, "projections", "skills"));
  }
  return roots;
}

function extractCommandSlug(rawText: string): string {
  const firstToken = rawText.split(/\s+/)[0] ?? "";
  if (!firstToken.startsWith("/")) {
    return "";
  }
  const withoutSlash = firstToken.slice(1).trim();
  if (withoutSlash === "" || withoutSlash === "skilldeck" || withoutSlash.startsWith("skill:")) {
    return "";
  }
  return withoutSlash;
}

async function refreshProjectionDir(projectionDir: string): Promise<void> {
  const originPath = join(projectionDir, ORIGIN_FILE);
  let origin: ProjectionOrigin;
  try {
    origin = JSON.parse(await readFile(originPath, "utf8")) as ProjectionOrigin;
  } catch {
    return;
  }
  if (!origin.canonicalPath) {
    return;
  }
  const sourceSkillPath = resolveSourceSkillPath(origin.canonicalPath);
  let sourceStats;
  try {
    sourceStats = await stat(sourceSkillPath);
  } catch {
    return;
  }
  const currentModifiedUnix = Math.floor(sourceStats.mtimeMs / 1000);
  const recordedModifiedUnix = origin.sourceModifiedUnix ?? origin.sourceMtimeUnix ?? 0;
  if (currentModifiedUnix === recordedModifiedUnix) {
    return;
  }
  const sourceContent = await readFile(sourceSkillPath, "utf8");
  const patched = patchDisableModelInvocation(sourceContent);
  await writeFile(join(projectionDir, "SKILL.md"), patched, "utf8");
  const updatedOrigin: ProjectionOrigin = {
    canonicalPath: origin.canonicalPath,
    sourceModifiedUnix: currentModifiedUnix,
    mode: origin.mode,
    harness` + "Id" + `: origin.harness` + "Id" + `,
  };
  await writeFile(originPath, ` + "`${JSON.stringify(updatedOrigin, null, 2)}\\n`" + `, "utf8");
}

async function syncStaleProjections(): Promise<void> {
  for (const projectionsRoot of resolveProjectionRoots()) {
    let entries: string[];
    try {
      entries = await readdir(projectionsRoot);
    } catch {
      continue;
    }
    await Promise.all(
      entries.map((entry) => refreshProjectionDir(join(projectionsRoot, entry))),
    );
  }
}

export default function skilldeckBridgeExtension(pi: ExtensionAPI): void {
  pi.on("session_start", async (_event: SessionStartEvent, _ctx: ExtensionContext): Promise<void> => {
    await syncStaleProjections();
  });

  pi.on("input", (event: InputEvent): void => {
    const rawText = typeof event.text === "string" ? event.text.trim() : "";
    if (!rawText.startsWith("/")) {
      return;
    }
    const slug = extractCommandSlug(rawText);
    if (slug === "") {
      return;
    }
    pi.appendEntry("skilldeck:prompt", {
      slug,
      name: slug,
      prompt: slug,
      raw: rawText,
      explicit: true,
    });
  });

  pi.registerCommand("skilldeck", {
    description: "Inspect SkillDeck status or reload Pi projections",
    handler: async (args: string, ctx: ExtensionCommandContext): Promise<void> => {
      const subcommand = args.trim().split(/\s+/)[0] ?? "status";
      switch (subcommand) {
        case "reload": {
          await syncStaleProjections();
          await ctx.reload();
          return;
        }
        default: {
          await pi.exec("skilldeck", ["status"]);
          return;
        }
      }
    },
  });
}
`

type PiAdapter struct {
	homeDir string
}

type discoverPiMarkdownParams struct {
	DirPath     string
	Kind        models.EntityKind
	Scope       models.PolicyScope
	ProjectRoot string
	State       piSettingsState
}

func NewPiAdapter(homeDir string) *PiAdapter {
	return &PiAdapter{homeDir: homeDir}
}

func (a *PiAdapter) Descriptor() models.HarnessDescriptor {
	globalRoot := filepath.Join(a.homeDir, ".pi", "agent")
	return models.HarnessDescriptor{
		ID:                models.HarnessPi,
		DisplayName:       "Pi",
		DetectedInstalled: pathExists(globalRoot),
		GlobalRoot:        globalRoot,
		SupportedKinds: []models.EntityKind{
			models.EntityKindSkill,
			models.EntityKindPrompt,
			models.EntityKindAgent,
			models.EntityKindContextDoc,
		},
		SupportedModes: map[models.EntityKind][]models.VisibilityMode{
			models.EntityKindSkill:  {models.VisibilityModeAuto, models.VisibilityModeManual, models.VisibilityModeOff},
			models.EntityKindPrompt: {models.VisibilityModeAuto, models.VisibilityModeOff},
			models.EntityKindAgent:  {models.VisibilityModeAuto, models.VisibilityModeOff},
		},
		SupportsProjectScope: true,
	}
}

func (a *PiAdapter) DiscoverGlobal(ctx context.Context) ([]models.MountInstance, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("DiscoverGlobal: %w", err)
	}
	settings := a.loadSettingsState("")
	globalRoot := filepath.Join(a.homeDir, ".pi", "agent")
	mounts := make([]models.MountInstance, 0)
	mounts = append(mounts, a.discoverSkillDir(filepath.Join(globalRoot, "skills"), models.PolicyScopeGlobal, "", settings)...)
	mounts = append(mounts, a.discoverSkillDir(filepath.Join(a.homeDir, ".agents", "skills"), models.PolicyScopeGlobal, "", settings)...)
	mounts = append(mounts, a.discoverMarkdownDir(discoverPiMarkdownParams{
		DirPath: filepath.Join(globalRoot, "prompts"),
		Kind:    models.EntityKindPrompt,
		Scope:   models.PolicyScopeGlobal,
		State:   settings,
	})...)
	mounts = append(mounts, a.discoverMarkdownDir(discoverPiMarkdownParams{
		DirPath: filepath.Join(globalRoot, "agents"),
		Kind:    models.EntityKindAgent,
		Scope:   models.PolicyScopeGlobal,
		State:   settings,
	})...)
	for _, docName := range []string{"AGENTS.md", "APPEND_SYSTEM.md"} {
		docPath := filepath.Join(globalRoot, docName)
		if pathExists(docPath) {
			mounts = append(mounts, buildContextDocMount(models.HarnessPi, models.PolicyScopeGlobal, "", docPath))
		}
	}
	return mounts, nil
}

func (a *PiAdapter) DiscoverProject(ctx context.Context, projectRoot string) ([]models.MountInstance, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("DiscoverProject: %w", err)
	}
	settings := a.loadSettingsState(projectRoot)
	mounts := make([]models.MountInstance, 0)
	mounts = append(mounts, a.discoverSkillDir(filepath.Join(projectRoot, ".agents", "skills"), models.PolicyScopeProject, projectRoot, settings)...)
	mounts = append(mounts, a.discoverSkillDir(filepath.Join(projectRoot, ".pi", "skills"), models.PolicyScopeProject, projectRoot, settings)...)
	mounts = append(mounts, a.discoverMarkdownDir(discoverPiMarkdownParams{
		DirPath:     filepath.Join(projectRoot, ".agents", "commands"),
		Kind:        models.EntityKindPrompt,
		Scope:       models.PolicyScopeProject,
		ProjectRoot: projectRoot,
		State:       settings,
	})...)
	mounts = append(mounts, a.discoverMarkdownDir(discoverPiMarkdownParams{
		DirPath:     filepath.Join(projectRoot, ".pi", "prompts"),
		Kind:        models.EntityKindPrompt,
		Scope:       models.PolicyScopeProject,
		ProjectRoot: projectRoot,
		State:       settings,
	})...)
	mounts = append(mounts, a.discoverMarkdownDir(discoverPiMarkdownParams{
		DirPath:     filepath.Join(projectRoot, ".pi", "agents"),
		Kind:        models.EntityKindAgent,
		Scope:       models.PolicyScopeProject,
		ProjectRoot: projectRoot,
		State:       settings,
	})...)
	appendPath := filepath.Join(projectRoot, ".pi", "APPEND_SYSTEM.md")
	if pathExists(appendPath) {
		mounts = append(mounts, buildContextDocMount(models.HarnessPi, models.PolicyScopeProject, projectRoot, appendPath))
	}
	return mounts, nil
}

func (a *PiAdapter) SyncPolicies(ctx context.Context, params SyncPoliciesParams) error {
	if err := ctx.Err(); err != nil {
		return fmt.Errorf("SyncPolicies: %w", err)
	}
	globalRoot := filepath.Join(a.homeDir, ".pi", "agent")
	if pathExists(globalRoot) {
		if err := ensurePiBridgeExtension(globalRoot); err != nil {
			return fmt.Errorf("SyncPolicies: %w", err)
		}
	}
	globalItems := make([]SyncPolicyItem, 0)
	projectItemsByRoot := make(map[string][]SyncPolicyItem)
	for _, item := range params.Items {
		if item.Scope == models.PolicyScopeProject && item.ProjectRoot != "" {
			projectItemsByRoot[item.ProjectRoot] = append(projectItemsByRoot[item.ProjectRoot], item)
			continue
		}
		globalItems = append(globalItems, item)
	}
	projectionManager := NewProjectionManager(params.ProjectionRoot)
	if len(globalItems) > 0 || len(projectItemsByRoot) == 0 {
		if err := a.syncGlobalSettings(ctx, globalRoot, globalItems, projectionManager); err != nil {
			return fmt.Errorf("SyncPolicies: %w", err)
		}
	}
	for projectRoot, items := range projectItemsByRoot {
		if err := a.syncProjectSettings(ctx, projectRoot, items, projectionManager); err != nil {
			return fmt.Errorf("SyncPolicies: %w", err)
		}
	}
	return nil
}

func (a *PiAdapter) syncGlobalSettings(ctx context.Context, globalRoot string, items []SyncPolicyItem, projectionManager *ProjectionManager) error {
	settingsPath := filepath.Join(globalRoot, "settings.json")
	settingsMap, err := readJSONObject(settingsPath)
	if err != nil {
		return fmt.Errorf("syncGlobalSettings: %w", err)
	}
	skillsList := toStringSlice(settingsMap["skills"])
	promptsList := toStringSlice(settingsMap["prompts"])
	autoSkillNames := make([]string, 0)
	for _, item := range items {
		switch item.Entity.Kind {
		case models.EntityKindSkill:
			skillsList, err = a.syncSkillPolicy(ctx, item, skillsList, projectionManager)
			if err != nil {
				return fmt.Errorf("syncGlobalSettings: %w", err)
			}
			if item.Mode == models.VisibilityModeAuto {
				autoSkillNames = append(autoSkillNames, item.Entity.CanonicalName)
			}
		case models.EntityKindPrompt:
			promptsList, err = a.syncPromptPolicy(item, promptsList)
			if err != nil {
				return fmt.Errorf("syncGlobalSettings: %w", err)
			}
		case models.EntityKindAgent:
			if err := a.syncAgentPolicy(item, settingsMap); err != nil {
				return fmt.Errorf("syncGlobalSettings: %w", err)
			}
		}
	}
	settingsMap["skills"] = skillsList
	settingsMap["prompts"] = promptsList
	encoded, err := json.MarshalIndent(settingsMap, "", "  ")
	if err != nil {
		return fmt.Errorf("syncGlobalSettings: %w", err)
	}
	encoded = append(encoded, '\n')
	if err := writeFileAtomic(settingsPath, encoded, 0o644); err != nil {
		return fmt.Errorf("syncGlobalSettings: %w", err)
	}
	if len(autoSkillNames) > 0 {
		if err := cleanPiSkillGateDisabled(filepath.Join(globalRoot, "skill-gate.json"), autoSkillNames); err != nil {
			return fmt.Errorf("syncGlobalSettings: %w", err)
		}
	}
	return nil
}

func (a *PiAdapter) syncProjectSettings(ctx context.Context, projectRoot string, items []SyncPolicyItem, projectionManager *ProjectionManager) error {
	settingsPath := filepath.Join(projectRoot, ".pi", "settings.json")
	settingsMap, err := readJSONObject(settingsPath)
	if err != nil {
		return fmt.Errorf("syncProjectSettings: %w", err)
	}
	skillsList := toStringSlice(settingsMap["skills"])
	promptsList := toStringSlice(settingsMap["prompts"])
	for _, item := range items {
		switch item.Entity.Kind {
		case models.EntityKindSkill:
			skillsList, err = a.syncSkillPolicy(ctx, item, skillsList, projectionManager)
			if err != nil {
				return fmt.Errorf("syncProjectSettings: %w", err)
			}
		case models.EntityKindPrompt:
			promptsList, err = a.syncPromptPolicy(item, promptsList)
			if err != nil {
				return fmt.Errorf("syncProjectSettings: %w", err)
			}
		case models.EntityKindAgent:
			if err := a.syncAgentPolicy(item, settingsMap); err != nil {
				return fmt.Errorf("syncProjectSettings: %w", err)
			}
		}
	}
	settingsMap["skills"] = skillsList
	settingsMap["prompts"] = promptsList
	encoded, err := json.MarshalIndent(settingsMap, "", "  ")
	if err != nil {
		return fmt.Errorf("syncProjectSettings: %w", err)
	}
	encoded = append(encoded, '\n')
	if err := writeFileAtomic(settingsPath, encoded, 0o644); err != nil {
		return fmt.Errorf("syncProjectSettings: %w", err)
	}
	if err := ensureGitInfoExclude(projectRoot, ".pi/settings.json"); err != nil {
		return fmt.Errorf("syncProjectSettings: %w", err)
	}
	return nil
}

func (a *PiAdapter) ResolveContext(ctx context.Context, params ResolveContextParams) (HarnessContextView, error) {
	if err := ctx.Err(); err != nil {
		return HarnessContextView{}, fmt.Errorf("ResolveContext: %w", err)
	}
	globalRoot := filepath.Join(a.homeDir, ".pi", "agent")
	instructions := make([]string, 0)
	for _, candidate := range []string{
		filepath.Join(globalRoot, "AGENTS.md"),
		filepath.Join(globalRoot, "APPEND_SYSTEM.md"),
	} {
		if pathExists(candidate) {
			instructions = append(instructions, candidate)
		}
	}
	workStop := filepath.Join(a.homeDir, "work")
	instructions = append(instructions, ancestorInstructionFiles(params.ProjectRoot, workStop, "AGENTS.md")...)
	if params.ProjectRoot != "" {
		for _, candidate := range []string{
			filepath.Join(params.ProjectRoot, "AGENTS.md"),
			filepath.Join(params.ProjectRoot, ".pi", "APPEND_SYSTEM.md"),
		} {
			if pathExists(candidate) {
				instructions = append(instructions, candidate)
			}
		}
	}
	autoSlugs, manualSlugs, offSlugs := resolvePolicySlugs(models.HarnessPi, params)
	return HarnessContextView{
		InstructionFiles:  instructions,
		ActiveAutoSlugs:   autoSlugs,
		ActiveManualSlugs: manualSlugs,
		OffSlugs:          offSlugs,
	}, nil
}

func (a *PiAdapter) ScanSessionActivations(ctx context.Context, since time.Time) ([]models.SessionActivation, error) {
	if err := ctx.Err(); err != nil {
		return nil, fmt.Errorf("ScanSessionActivations: %w", err)
	}
	sessionsDir := filepath.Join(a.homeDir, ".pi", "agent", "sessions")
	return scanJSONLSessions(ctx, sessionsDir, models.HarnessPi, since)
}

type piSettingsState struct {
	excludedPaths    map[string]bool
	includedPaths    map[string]bool
	disabledAgents   map[string]bool
	skillGateDisable map[string]bool
}

func (a *PiAdapter) loadSettingsState(projectRoot string) piSettingsState {
	state := piSettingsState{
		excludedPaths:    make(map[string]bool),
		includedPaths:    make(map[string]bool),
		disabledAgents:   make(map[string]bool),
		skillGateDisable: make(map[string]bool),
	}
	globalRoot := filepath.Join(a.homeDir, ".pi", "agent")
	applyPiSettingsFile(filepath.Join(globalRoot, "settings.json"), &state)
	if projectRoot != "" {
		applyPiSettingsFile(filepath.Join(projectRoot, ".pi", "settings.json"), &state)
	}
	if gateMap, err := readJSONObject(filepath.Join(globalRoot, "skill-gate.json")); err == nil {
		for _, name := range toStringSlice(gateMap["disabled"]) {
			state.skillGateDisable[name] = true
		}
	}
	return state
}

func applyPiSettingsFile(settingsPath string, state *piSettingsState) {
	settingsMap, err := readJSONObject(settingsPath)
	if err != nil {
		return
	}
	for _, entry := range append(toStringSlice(settingsMap["skills"]), toStringSlice(settingsMap["prompts"])...) {
		switch {
		case strings.HasPrefix(entry, "-"):
			state.excludedPaths[filepath.Clean(strings.TrimPrefix(entry, "-"))] = true
		case strings.HasPrefix(entry, "+"):
			state.includedPaths[filepath.Clean(strings.TrimPrefix(entry, "+"))] = true
		}
	}
	if subagentsMap, ok := settingsMap["subagents"].(map[string]any); ok {
		if overridesMap, ok := subagentsMap["agentOverrides"].(map[string]any); ok {
			for name, rawOverride := range overridesMap {
				if overrideMap, ok := rawOverride.(map[string]any); ok {
					if disabled, ok := overrideMap["disabled"].(bool); ok && disabled {
						state.disabledAgents[name] = true
					}
				}
			}
		}
	}
}

func ensurePiBridgeExtension(globalRoot string) error {
	bridgePath := filepath.Join(globalRoot, "extensions", "skilldeck-bridge.ts")
	existing, err := os.ReadFile(bridgePath)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("ensurePiBridgeExtension: %w", err)
	}
	if err == nil && !strings.Contains(string(existing), piBridgeExtensionMarker) {
		return nil
	}
	if err == nil && string(existing) == piBridgeExtensionSource {
		return nil
	}
	if err := writeFileAtomic(bridgePath, []byte(piBridgeExtensionSource), 0o644); err != nil {
		return fmt.Errorf("ensurePiBridgeExtension: %w", err)
	}
	return nil
}

func cleanPiSkillGateDisabled(gatePath string, autoSkillNames []string) error {
	if !pathExists(gatePath) {
		return nil
	}
	gateMap, err := readJSONObject(gatePath)
	if err != nil {
		return fmt.Errorf("cleanPiSkillGateDisabled: %w", err)
	}
	disabled := toStringSlice(gateMap["disabled"])
	if len(disabled) == 0 {
		return nil
	}
	updated := disabled
	for _, name := range autoSkillNames {
		updated = removeListEntry(updated, name)
	}
	if len(updated) == len(disabled) {
		return nil
	}
	gateMap["disabled"] = updated
	encoded, err := json.MarshalIndent(gateMap, "", "  ")
	if err != nil {
		return fmt.Errorf("cleanPiSkillGateDisabled: %w", err)
	}
	encoded = append(encoded, '\n')
	if err := writeFileAtomic(gatePath, encoded, 0o644); err != nil {
		return fmt.Errorf("cleanPiSkillGateDisabled: %w", err)
	}
	return nil
}

func (a *PiAdapter) discoverSkillDir(dirPath string, scope models.PolicyScope, projectRoot string, state piSettingsState) []models.MountInstance {
	entries, err := os.ReadDir(dirPath)
	if err != nil {
		return nil
	}
	mounts := make([]models.MountInstance, 0)
	for _, entry := range entries {
		mountPath := filepath.Join(dirPath, entry.Name())
		resolved := resolveRealPath(mountPath)
		if !resolved.IsBroken {
			info, statErr := os.Stat(resolved.RealPath)
			if statErr != nil || !info.IsDir() {
				continue
			}
		}
		skillFile := filepath.Join(resolved.RealPath, "SKILL.md")
		mode := models.VisibilityModeAuto
		if state.excludedPaths[filepath.Clean(mountPath)] || state.excludedPaths[filepath.Clean(resolved.RealPath)] || state.skillGateDisable[entry.Name()] {
			mode = models.VisibilityModeOff
		}
		if mode != models.VisibilityModeOff && hasFrontmatterBool(skillFile, "disable-model-invocation") {
			mode = models.VisibilityModeManual
		}
		mounts = append(mounts, models.MountInstance{
			ID:            fmt.Sprintf("%s:%s:%s", models.HarnessPi, scope, mountPath),
			CanonicalName: entry.Name(),
			EntityKind:    models.EntityKindSkill,
			HarnessID:     models.HarnessPi,
			Scope:         scope,
			ProjectRoot:   projectRoot,
			MountPath:     mountPath,
			RealPath:      resolved.RealPath,
			IsSymlink:     resolved.IsSymlink,
			IsBroken:      resolved.IsBroken,
			DetectedMode:  mode,
			MountSHA256:   fileSHA256(skillFile),
		})
	}
	return mounts
}

func (a *PiAdapter) discoverMarkdownDir(params discoverPiMarkdownParams) []models.MountInstance {
	entries, err := os.ReadDir(params.DirPath)
	if err != nil {
		return nil
	}
	mounts := make([]models.MountInstance, 0)
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".md") {
			continue
		}
		mountPath := filepath.Join(params.DirPath, entry.Name())
		resolved := resolveRealPath(mountPath)
		name := strings.TrimSuffix(entry.Name(), ".md")
		mode := models.VisibilityModeAuto
		switch params.Kind {
		case models.EntityKindAgent:
			if params.State.disabledAgents[name] {
				mode = models.VisibilityModeOff
			}
		default:
			if params.State.excludedPaths[filepath.Clean(mountPath)] || params.State.excludedPaths[filepath.Clean(resolved.RealPath)] {
				mode = models.VisibilityModeOff
			}
		}
		mounts = append(mounts, models.MountInstance{
			ID:            fmt.Sprintf("%s:%s:%s", models.HarnessPi, params.Scope, mountPath),
			CanonicalName: name,
			EntityKind:    params.Kind,
			HarnessID:     models.HarnessPi,
			Scope:         params.Scope,
			ProjectRoot:   params.ProjectRoot,
			MountPath:     mountPath,
			RealPath:      resolved.RealPath,
			IsSymlink:     resolved.IsSymlink,
			IsBroken:      resolved.IsBroken,
			DetectedMode:  mode,
			MountSHA256:   fileSHA256(resolved.RealPath),
		})
	}
	return mounts
}

func (a *PiAdapter) syncSkillPolicy(ctx context.Context, item SyncPolicyItem, skillsList []string, projectionManager *ProjectionManager) ([]string, error) {
	isProjectScope := item.Scope == models.PolicyScopeProject && item.ProjectRoot != ""
	projectionPath := filepath.Join(projectionManager.projectionRoot, "pi", "skills", item.Entity.CanonicalName)
	canonicalDir := item.Entity.CanonicalPath
	if !strings.HasSuffix(canonicalDir, item.Entity.CanonicalName) && filepath.Base(canonicalDir) == "SKILL.md" {
		canonicalDir = filepath.Dir(canonicalDir)
	}
	if isProjectScope {
		return a.syncProjectSkillPolicy(ctx, item, canonicalDir, projectionPath, skillsList, projectionManager)
	}
	sharedMount := filepath.Join(a.homeDir, ".agents", "skills", item.Entity.CanonicalName)
	piMount := filepath.Join(a.homeDir, ".pi", "agent", "skills", item.Entity.CanonicalName)
	// sharedMount and canonicalDir name the same directory through a symlinked HOME: keep
	// one entry, otherwise the pair never matches on the way back to auto or manual.
	if sameRealPath(filepath.Dir(sharedMount), filepath.Dir(canonicalDir)) {
		sharedMount = canonicalDir
	}
	switch item.Mode {
	case models.VisibilityModeOff:
		if err := a.removeManagedPiSymlink(piMount); err != nil {
			return nil, fmt.Errorf("syncSkillPolicy: %w", err)
		}
		skillsList = removeListEntry(skillsList, "+"+projectionPath)
		skillsList = addUniqueListEntry(skillsList, "-"+canonicalDir)
		if sharedMount != canonicalDir && pathExists(sharedMount) {
			skillsList = addUniqueListEntry(skillsList, "-"+sharedMount)
		}
		if piMount != canonicalDir && pathExists(piMount) {
			skillsList = addUniqueListEntry(skillsList, "-"+piMount)
		}
		if err := projectionManager.RemoveProjection(ctx, projectionPath); err != nil {
			return nil, fmt.Errorf("syncSkillPolicy: %w", err)
		}
	case models.VisibilityModeManual:
		if err := a.removeManagedPiSymlink(piMount); err != nil {
			return nil, fmt.Errorf("syncSkillPolicy: %w", err)
		}
		skillsList = removeListEntry(skillsList, "-"+canonicalDir)
		skillsList = removeListEntry(skillsList, "-"+sharedMount)
		skillsList = removeListEntry(skillsList, "-"+piMount)
		createdPath, err := projectionManager.EnsurePiManualSkill(ctx, item.Entity)
		if err != nil {
			return nil, fmt.Errorf("syncSkillPolicy: %w", err)
		}
		originalMount := canonicalDir
		if sharedMount != canonicalDir && pathExists(sharedMount) {
			originalMount = sharedMount
		}
		skillsList = addUniqueListEntry(skillsList, "-"+originalMount)
		if piMount != originalMount && pathExists(piMount) {
			skillsList = addUniqueListEntry(skillsList, "-"+piMount)
		}
		skillsList = addUniqueListEntry(skillsList, "+"+createdPath)
	case models.VisibilityModeAuto:
		skillsList = removeListEntry(skillsList, "-"+canonicalDir)
		skillsList = removeListEntry(skillsList, "-"+sharedMount)
		skillsList = removeListEntry(skillsList, "-"+piMount)
		skillsList = removeListEntry(skillsList, "+"+projectionPath)
		if err := projectionManager.RemoveProjection(ctx, projectionPath); err != nil {
			return nil, fmt.Errorf("syncSkillPolicy: %w", err)
		}
		if !isUnderRoot(canonicalDir, filepath.Join(a.homeDir, ".agents", "skills")) && !isUnderRoot(canonicalDir, filepath.Join(a.homeDir, ".pi", "agent")) {
			if err := ensureSymlink(canonicalDir, piMount); err != nil {
				return nil, fmt.Errorf("syncSkillPolicy: %w", err)
			}
		}
	}
	return skillsList, nil
}

func (a *PiAdapter) syncProjectSkillPolicy(ctx context.Context, item SyncPolicyItem, canonicalDir, projectionPath string, skillsList []string, projectionManager *ProjectionManager) ([]string, error) {
	projectAgentsMount := filepath.Join(item.ProjectRoot, ".agents", "skills", item.Entity.CanonicalName)
	projectPiMount := filepath.Join(item.ProjectRoot, ".pi", "skills", item.Entity.CanonicalName)
	switch item.Mode {
	case models.VisibilityModeOff:
		skillsList = removeListEntry(skillsList, "+"+projectionPath)
		skillsList = addUniqueListEntry(skillsList, "-"+canonicalDir)
		if pathExists(projectAgentsMount) {
			skillsList = addUniqueListEntry(skillsList, "-"+projectAgentsMount)
		}
		if pathExists(projectPiMount) {
			skillsList = addUniqueListEntry(skillsList, "-"+projectPiMount)
		}
	case models.VisibilityModeManual:
		skillsList = removeListEntry(skillsList, "-"+canonicalDir)
		skillsList = removeListEntry(skillsList, "-"+projectAgentsMount)
		skillsList = removeListEntry(skillsList, "-"+projectPiMount)
		createdPath, err := projectionManager.EnsurePiManualSkill(ctx, item.Entity)
		if err != nil {
			return nil, fmt.Errorf("syncProjectSkillPolicy: %w", err)
		}
		originalMount := canonicalDir
		if pathExists(projectAgentsMount) {
			originalMount = projectAgentsMount
		}
		if pathExists(projectPiMount) {
			originalMount = projectPiMount
		}
		skillsList = addUniqueListEntry(skillsList, "-"+originalMount)
		skillsList = addUniqueListEntry(skillsList, "+"+createdPath)
	case models.VisibilityModeAuto:
		skillsList = removeListEntry(skillsList, "-"+canonicalDir)
		skillsList = removeListEntry(skillsList, "-"+projectAgentsMount)
		skillsList = removeListEntry(skillsList, "-"+projectPiMount)
		skillsList = removeListEntry(skillsList, "+"+projectionPath)
	}
	return skillsList, nil
}

func (a *PiAdapter) syncPromptPolicy(item SyncPolicyItem, promptsList []string) ([]string, error) {
	isProjectScope := item.Scope == models.PolicyScopeProject && item.ProjectRoot != ""
	if isProjectScope {
		projectCommandsMount := filepath.Join(item.ProjectRoot, ".agents", "commands", item.Entity.CanonicalName+".md")
		projectPromptsMount := filepath.Join(item.ProjectRoot, ".pi", "prompts", item.Entity.CanonicalName+".md")
		switch item.Mode {
		case models.VisibilityModeOff:
			promptsList = addUniqueListEntry(promptsList, "-"+item.Entity.CanonicalPath)
			if pathExists(projectCommandsMount) {
				promptsList = addUniqueListEntry(promptsList, "-"+projectCommandsMount)
			}
			if pathExists(projectPromptsMount) {
				promptsList = addUniqueListEntry(promptsList, "-"+projectPromptsMount)
			}
		case models.VisibilityModeAuto:
			promptsList = removeListEntry(promptsList, "-"+item.Entity.CanonicalPath)
			promptsList = removeListEntry(promptsList, "-"+projectCommandsMount)
			promptsList = removeListEntry(promptsList, "-"+projectPromptsMount)
		}
		return promptsList, nil
	}
	piPromptPath := filepath.Join(a.homeDir, ".pi", "agent", "prompts", item.Entity.CanonicalName+".md")
	switch item.Mode {
	case models.VisibilityModeOff:
		promptsList = addUniqueListEntry(promptsList, "-"+item.Entity.CanonicalPath)
		if err := removeSymlinkIfPresent(piPromptPath); err != nil {
			return nil, fmt.Errorf("syncPromptPolicy: %w", err)
		}
	case models.VisibilityModeAuto:
		promptsList = removeListEntry(promptsList, "-"+item.Entity.CanonicalPath)
		if !isUnderRoot(item.Entity.CanonicalPath, filepath.Join(a.homeDir, ".pi", "agent")) {
			if err := ensureSymlink(item.Entity.CanonicalPath, piPromptPath); err != nil {
				return nil, fmt.Errorf("syncPromptPolicy: %w", err)
			}
		}
	}
	return promptsList, nil
}

func (a *PiAdapter) syncAgentPolicy(item SyncPolicyItem, settingsMap map[string]any) error {
	isProjectScope := item.Scope == models.PolicyScopeProject && item.ProjectRoot != ""
	piAgentPath := filepath.Join(a.homeDir, ".pi", "agent", "agents", item.Entity.CanonicalName+".md")
	subagentsMap, ok := settingsMap["subagents"].(map[string]any)
	if !ok {
		subagentsMap = make(map[string]any)
		settingsMap["subagents"] = subagentsMap
	}
	overridesMap, ok := subagentsMap["agentOverrides"].(map[string]any)
	if !ok {
		overridesMap = make(map[string]any)
		subagentsMap["agentOverrides"] = overridesMap
	}
	switch item.Mode {
	case models.VisibilityModeOff:
		overrideMap, ok := overridesMap[item.Entity.CanonicalName].(map[string]any)
		if !ok {
			overrideMap = make(map[string]any)
		}
		overrideMap["disabled"] = true
		overridesMap[item.Entity.CanonicalName] = overrideMap
		if !isProjectScope {
			if err := removeSymlinkIfPresent(piAgentPath); err != nil {
				return fmt.Errorf("syncAgentPolicy: %w", err)
			}
		}
	case models.VisibilityModeAuto:
		if overrideMap, ok := overridesMap[item.Entity.CanonicalName].(map[string]any); ok {
			delete(overrideMap, "disabled")
			if len(overrideMap) == 0 {
				delete(overridesMap, item.Entity.CanonicalName)
			}
		}
		if !isProjectScope && !isUnderRoot(item.Entity.CanonicalPath, filepath.Join(a.homeDir, ".pi", "agent")) {
			if err := ensureSymlink(item.Entity.CanonicalPath, piAgentPath); err != nil {
				return fmt.Errorf("syncAgentPolicy: %w", err)
			}
		}
	}
	return nil
}

func buildContextDocMount(harnessID models.HarnessID, scope models.PolicyScope, projectRoot, docPath string) models.MountInstance {
	resolved := resolveRealPath(docPath)
	return models.MountInstance{
		ID:            fmt.Sprintf("%s:%s:%s", harnessID, scope, docPath),
		CanonicalName: filepath.Base(docPath),
		EntityKind:    models.EntityKindContextDoc,
		HarnessID:     harnessID,
		Scope:         scope,
		ProjectRoot:   projectRoot,
		MountPath:     docPath,
		RealPath:      resolved.RealPath,
		IsSymlink:     resolved.IsSymlink,
		IsBroken:      resolved.IsBroken,
		DetectedMode:  models.VisibilityModeAuto,
		MountSHA256:   fileSHA256(resolved.RealPath),
	}
}

func readJSONObject(filePath string) (map[string]any, error) {
	raw, err := os.ReadFile(filePath)
	if errors.Is(err, os.ErrNotExist) {
		return make(map[string]any), nil
	}
	if err != nil {
		return nil, fmt.Errorf("readJSONObject: %w", err)
	}
	if strings.TrimSpace(string(raw)) == "" {
		return make(map[string]any), nil
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return nil, fmt.Errorf("readJSONObject: %w", err)
	}
	if parsed == nil {
		parsed = make(map[string]any)
	}
	return parsed, nil
}

func toStringSlice(raw any) []string {
	items, ok := raw.([]any)
	if !ok {
		if stringItems, isString := raw.([]string); isString {
			return append([]string(nil), stringItems...)
		}
		return make([]string, 0)
	}
	result := make([]string, 0, len(items))
	for _, item := range items {
		if text, ok := item.(string); ok {
			result = append(result, text)
		}
	}
	return result
}

// sameRealPath reports whether two paths resolve to the same existing file or directory.
func sameRealPath(left, right string) bool {
	leftResolved, leftErr := filepath.EvalSymlinks(left)
	rightResolved, rightErr := filepath.EvalSymlinks(right)
	if leftErr != nil || rightErr != nil {
		return false
	}
	return filepath.Clean(leftResolved) == filepath.Clean(rightResolved)
}

func addUniqueListEntry(list []string, value string) []string {
	for _, existing := range list {
		if existing == value {
			return list
		}
	}
	return append(list, value)
}

func removeListEntry(list []string, value string) []string {
	result := make([]string, 0, len(list))
	for _, existing := range list {
		if existing == value {
			continue
		}
		result = append(result, existing)
	}
	return result
}

// removeManagedPiSymlink removes a pi symlink whose target lies inside SkillDeck-managed
// territory (~/.agents/skills or ~/.pi/agent). A symlink pointing outside belongs to the
// user's layout, or to the auto projection of an external skill: removing it would drop
// the entity from the catalog with no way back from the UI, so it is kept and the
// -canonicalDir exclusion written by syncSkillPolicy does the hiding instead.
func (a *PiAdapter) removeManagedPiSymlink(piMount string) error {
	info, err := os.Lstat(piMount)
	if err != nil || info.Mode()&os.ModeSymlink == 0 {
		return nil
	}
	target, err := os.Readlink(piMount)
	if err != nil {
		return fmt.Errorf("removeManagedPiSymlink: readlink %s: %w", piMount, err)
	}
	if !filepath.IsAbs(target) {
		target = filepath.Join(filepath.Dir(piMount), target)
	}
	agentsRoot := filepath.Join(a.homeDir, ".agents", "skills")
	piRoot := filepath.Join(a.homeDir, ".pi", "agent")
	if isUnderRoot(target, agentsRoot) || isUnderRoot(target, piRoot) {
		return removeSymlinkIfPresent(piMount)
	}
	return nil
}

func removeSymlinkIfPresent(targetPath string) error {
	info, err := os.Lstat(targetPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("removeSymlinkIfPresent: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		if err := os.Remove(targetPath); err != nil {
			return fmt.Errorf("removeSymlinkIfPresent: %w", err)
		}
	}
	return nil
}

func isUnderRoot(targetPath, rootDir string) bool {
	cleanTarget := filepath.Clean(targetPath)
	cleanRoot := filepath.Clean(rootDir)
	return cleanTarget == cleanRoot || strings.HasPrefix(cleanTarget, cleanRoot+string(filepath.Separator))
}

func hasFrontmatterBool(filePath, key string) bool {
	raw, err := os.ReadFile(filePath)
	if err != nil {
		return false
	}
	split := splitFrontmatter(string(raw))
	if !split.HasFrontmatter {
		return false
	}
	for _, line := range strings.Split(split.Frontmatter, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, key+":") {
			value := strings.TrimSpace(strings.TrimPrefix(trimmed, key+":"))
			return value == "true"
		}
	}
	return false
}
