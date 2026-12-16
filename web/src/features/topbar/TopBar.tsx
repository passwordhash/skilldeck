import type { JSX } from "react";
import { useMemo } from "react";
import {
  BookmarkPlus,
  Moon,
  RefreshCw,
  Settings,
  Sparkles,
  Sun,
} from "lucide-react";
import type { CatalogSnapshot } from "../../api/types";
import {
  GLOBAL_PROJECT_VALUE,
  THEME_MODES,
  WORKBENCH_TABS,
} from "../../config/workbench.config";
import type { ThemeMode, WorkbenchTab } from "../../config/workbench.config";
import { SegmentedControl } from "../../shared/components/SegmentedControl";
import type { SegmentedOption } from "../../shared/components/SegmentedControl";

interface TopBarProps {
  activeTab: WorkbenchTab;
  onTabChange: (tab: WorkbenchTab) => void;
  snapshot: CatalogSnapshot | undefined;
  selectedProject: string;
  onProjectChange: (projectRoot: string) => void;
  onApplyProfile: (profileId: string) => void;
  onOpenSaveProfile: () => void;
  onRescan: () => void;
  isScanning: boolean;
  onJevAnalyze: () => void;
  isAnalyzing: boolean;
  onOpenJevSettings: () => void;
  theme: ThemeMode;
  onToggleTheme: () => void;
}

export function TopBar({
  activeTab,
  onTabChange,
  snapshot,
  selectedProject,
  onProjectChange,
  onApplyProfile,
  onOpenSaveProfile,
  onRescan,
  isScanning,
  onJevAnalyze,
  isAnalyzing,
  onOpenJevSettings,
  theme,
  onToggleTheme,
}: TopBarProps): JSX.Element {
  const doctorCount = snapshot?.doctorSummary.totalCount ?? 0;
  const unindexedCount = snapshot?.jevStatus.unindexedCount ?? 0;
  const projects = snapshot?.projects ?? [];
  const profiles = snapshot?.profiles ?? [];

  const tabOptions = useMemo<SegmentedOption<WorkbenchTab>[]>(
    () => [
      { value: WORKBENCH_TABS.GRAPH, label: "Graph" },
      { value: WORKBENCH_TABS.MATRIX, label: "Matrix" },
      { value: WORKBENCH_TABS.CONTEXT, label: "Context & Sessions" },
      { value: WORKBENCH_TABS.DOCTOR, label: "Doctor", badge: doctorCount },
    ],
    [doctorCount],
  );

  return (
    <header className="flex flex-wrap items-center justify-between gap-2 border-b border-border bg-surface-elevated px-3 py-2">
      <div className="flex flex-wrap items-center gap-3">
        <span className="text-sm font-semibold tracking-tight text-foreground">
          SkillDeck
        </span>
        <SegmentedControl
          options={tabOptions}
          value={activeTab}
          onChange={onTabChange}
          ariaLabel="Workbench views"
        />
      </div>

      <div className="flex flex-wrap items-center gap-2">
        <select
          aria-label="Active project"
          value={selectedProject}
          onChange={(e) => onProjectChange(e.target.value)}
          className="min-h-9 rounded-md border border-border bg-surface px-2.5 text-xs text-foreground"
        >
          <option value={GLOBAL_PROJECT_VALUE}>Global Only</option>
          {projects.map((p) => (
            <option key={p.rootPath} value={p.rootPath}>
              {p.name}
              {p.deltaCount > 0 ? ` (${String(p.deltaCount)} Δ)` : ""}
            </option>
          ))}
        </select>

        <select
          aria-label="Apply profile preset"
          defaultValue=""
          onChange={(e) => {
            if (e.target.value) {
              onApplyProfile(e.target.value);
              e.target.value = "";
            }
          }}
          className="min-h-9 rounded-md border border-border bg-surface px-2.5 text-xs text-foreground"
        >
          <option value="">Apply Preset...</option>
          {profiles.map((p) => (
            <option key={p.id} value={p.id}>
              {p.name}
            </option>
          ))}
        </select>

        <button
          type="button"
          onClick={onOpenSaveProfile}
          aria-label="Save preset"
          className="inline-flex min-h-9 items-center gap-1.5 rounded-md border border-border bg-surface px-2.5 text-xs font-medium text-foreground hover:bg-surface-hover"
        >
          <BookmarkPlus className="h-3.5 w-3.5" />
          <span className="hidden sm:inline">Save Preset</span>
        </button>

        <button
          type="button"
          disabled={isScanning}
          onClick={onRescan}
          className="inline-flex min-h-9 items-center gap-1.5 rounded-md border border-border bg-surface px-2.5 text-xs font-medium text-foreground hover:bg-surface-hover disabled:opacity-50"
        >
          <RefreshCw className={`h-3.5 w-3.5 ${isScanning ? "animate-spin" : ""}`} />
          <span>Rescan</span>
        </button>

        <button
          type="button"
          disabled={isAnalyzing}
          onClick={onJevAnalyze}
          className="inline-flex min-h-9 items-center gap-1.5 rounded-md border border-accent bg-accent px-2.5 text-xs font-medium text-accent-foreground hover:opacity-90 disabled:opacity-50"
        >
          <Sparkles className="h-3.5 w-3.5" />
          <span className="tabular-nums">
            Jev Analyze{unindexedCount > 0 ? ` (${String(unindexedCount)})` : ""}
          </span>
        </button>

        <button
          type="button"
          onClick={onOpenJevSettings}
          aria-label="Jev settings"
          className="inline-flex min-h-9 min-w-9 items-center justify-center rounded-md border border-border bg-surface text-foreground hover:bg-surface-hover"
        >
          <Settings className="h-4 w-4" />
        </button>

        <button
          type="button"
          onClick={onToggleTheme}
          aria-label="Toggle theme"
          className="inline-flex min-h-9 min-w-9 items-center justify-center rounded-md border border-border bg-surface text-foreground hover:bg-surface-hover"
        >
          {theme === THEME_MODES.DARK ? (
            <Sun className="h-4 w-4" />
          ) : (
            <Moon className="h-4 w-4" />
          )}
        </button>
      </div>
    </header>
  );
}
