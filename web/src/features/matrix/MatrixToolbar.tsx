import type { JSX } from "react";
import { Search } from "lucide-react";
import type {
  Entity,
  HarnessDescriptor,
  SourceRoot,
  VisibilityMode,
} from "@/api/types";
import {
  ALL_FILTER_VALUE,
  MATRIX_KIND_FILTERS,
} from "@/config/workbench.config";
import type { MatrixKindFilter } from "@/config/workbench.config";
import { MatrixBulkBar } from "@/features/matrix/MatrixBulkBar";
import { SegmentedControl } from "@/shared/components/SegmentedControl";
import type { SegmentedOption } from "@/shared/components/SegmentedControl";

interface MatrixToolbarProps {
  search: string;
  onSearchChange: (value: string) => void;
  kindFilter: MatrixKindFilter;
  onKindFilterChange: (value: MatrixKindFilter) => void;
  sourceId: string;
  onSourceChange: (value: string) => void;
  sources: SourceRoot[];
  domainTag: string;
  onDomainTagChange: (value: string) => void;
  domainTags: string[];
  onlyUnusedAuto: boolean;
  onToggleUnusedAuto: () => void;
  selectedEntities: Entity[];
  bulkHarnessId: string;
  onBulkHarnessChange: (value: string) => void;
  harnesses: HarnessDescriptor[];
  onBulkApply: (mode: VisibilityMode) => void;
  isBulkUpdating: boolean;
  bulkSummary: { applied: number; skipped: number } | null;
}

const KIND_OPTIONS: SegmentedOption<MatrixKindFilter>[] = [
  { value: MATRIX_KIND_FILTERS.ALL, label: "All" },
  { value: MATRIX_KIND_FILTERS.SKILL, label: "Skills" },
  { value: MATRIX_KIND_FILTERS.PROMPT, label: "Prompts" },
  { value: MATRIX_KIND_FILTERS.AGENT, label: "Agents" },
];

export function MatrixToolbar({
  search,
  onSearchChange,
  kindFilter,
  onKindFilterChange,
  sourceId,
  onSourceChange,
  sources,
  domainTag,
  onDomainTagChange,
  domainTags,
  onlyUnusedAuto,
  onToggleUnusedAuto,
  selectedEntities,
  bulkHarnessId,
  onBulkHarnessChange,
  harnesses,
  onBulkApply,
  isBulkUpdating,
  bulkSummary,
}: MatrixToolbarProps): JSX.Element {
  return (
    <div className="space-y-2 border-b border-border bg-surface-elevated px-3 py-2">
      <div className="flex flex-wrap items-center gap-2">
        <div className="relative min-w-[180px] flex-1 sm:max-w-xs">
          <Search className="pointer-events-none absolute start-2.5 top-1/2 h-3.5 w-3.5 -translate-y-1/2 text-foreground-muted" />
          <input
            type="search"
            aria-label="Search entities"
            value={search}
            onChange={(event) => onSearchChange(event.target.value)}
            placeholder="Search skills, prompts, agents..."
            className="min-h-9 w-full rounded-md border border-border bg-surface pe-2.5 ps-8 text-xs text-foreground"
          />
        </div>

        <SegmentedControl
          options={KIND_OPTIONS}
          value={kindFilter}
          onChange={onKindFilterChange}
          ariaLabel="Filter by entity kind"
        />

        <select
          aria-label="Filter by source"
          value={sourceId}
          onChange={(event) => onSourceChange(event.target.value)}
          className="min-h-9 rounded-md border border-border bg-surface px-2.5 text-xs text-foreground"
        >
          <option value={ALL_FILTER_VALUE}>All Sources</option>
          {sources.map((source) => (
            <option key={source.id} value={source.id}>
              {source.label}
            </option>
          ))}
        </select>

        <select
          aria-label="Filter by domain tag"
          value={domainTag}
          onChange={(event) => onDomainTagChange(event.target.value)}
          className="min-h-9 rounded-md border border-border bg-surface px-2.5 text-xs text-foreground"
        >
          <option value={ALL_FILTER_VALUE}>All Domains</option>
          {domainTags.map((tag) => (
            <option key={tag} value={tag}>
              {tag}
            </option>
          ))}
        </select>

        <button
          type="button"
          aria-pressed={onlyUnusedAuto}
          onClick={onToggleUnusedAuto}
          className={`min-h-9 rounded-md border px-2.5 text-xs font-medium ${
            onlyUnusedAuto
              ? "border-status-warning bg-status-warning-soft text-status-warning"
              : "border-border bg-surface text-foreground hover:bg-surface-hover"
          }`}
        >
          Unused AUTO (0 runs)
        </button>
      </div>

      <MatrixBulkBar
        selectedEntities={selectedEntities}
        bulkHarnessId={bulkHarnessId}
        onBulkHarnessChange={onBulkHarnessChange}
        harnesses={harnesses}
        onBulkApply={onBulkApply}
        isBulkUpdating={isBulkUpdating}
        bulkSummary={bulkSummary}
      />
    </div>
  );
}
