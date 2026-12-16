import type { JSX } from "react";
import { useCallback, useMemo, useState } from "react";
import { Copy, ExternalLink, X } from "lucide-react";
import {
  useEntityContentQuery,
  useOverrideEdgeMutation,
  useSetPolicyMutation,
} from "../../api/queries";
import type {
  CatalogSnapshot,
  EdgeVerdict,
  GraphEdge,
  HarnessDescriptor,
  VisibilityMode,
} from "../../api/types";
import { ENTITY_KIND_LABELS } from "../../config/labels.config";
import { resolvePolicyScope } from "../../shared/lib/entity.utils";
import {
  buildEditorUri,
  formatCount,
  formatTokens,
} from "../../shared/lib/formatters";
import { InspectorEdges } from "./InspectorEdges";
import { InspectorPolicies } from "./InspectorPolicies";
import { InspectorSource } from "./InspectorSource";

interface InspectorDrawerProps {
  snapshot: CatalogSnapshot;
  entityId: string | null;
  initialBlockId: string | null;
  projectRoot: string;
  onClose: () => void;
}

export function InspectorDrawer({
  snapshot,
  entityId,
  initialBlockId,
  projectRoot,
  onClose,
}: InspectorDrawerProps): JSX.Element | null {
  const [selectedBlockId, setSelectedBlockId] = useState<string | null>(
    initialBlockId,
  );
  const [copied, setCopied] = useState(false);

  const entity = useMemo(
    () => snapshot.entities.find((e) => e.id === entityId) ?? null,
    [snapshot.entities, entityId],
  );

  const entityNameById = useMemo(() => {
    const map = new Map<string, string>();
    for (const item of snapshot.entities) {
      map.set(item.id, item.canonicalName);
    }
    return map;
  }, [snapshot.entities]);

  const contentQuery = useEntityContentQuery(entity?.id ?? null);
  const setPolicyMutation = useSetPolicyMutation();
  const overrideEdgeMutation = useOverrideEdgeMutation();

  const handleModeChange = useCallback(
    (harness: HarnessDescriptor, mode: VisibilityMode): void => {
      if (!entity) {
        return;
      }
      setPolicyMutation.mutate({
        entityId: entity.id,
        harnessId: harness.id,
        scope: resolvePolicyScope(harness, projectRoot),
        projectRoot,
        mode,
      });
    },
    [entity, projectRoot, setPolicyMutation],
  );

  const handleOverrideEdge = useCallback(
    (edge: GraphEdge, verdict: EdgeVerdict): void => {
      overrideEdgeMutation.mutate({
        fromEntityId: edge.fromEntityId,
        targetSlug: edge.targetSlug,
        edgeKind: edge.edgeKind,
        verdict,
      });
    },
    [overrideEdgeMutation],
  );

  const handleCopyPath = useCallback((): void => {
    if (!entity) {
      return;
    }
    void navigator.clipboard.writeText(entity.canonicalPath).then(() => {
      setCopied(true);
      window.setTimeout(() => setCopied(false), 1500);
    });
  }, [entity]);

  if (!entity) {
    return null;
  }

  return (
    <aside
      aria-label="Entity inspector"
      className="fixed inset-y-0 end-0 z-40 flex w-full max-w-lg flex-col border-s border-border bg-surface-elevated"
    >
      <div className="flex items-start justify-between gap-2 border-b border-border p-4">
        <div className="min-w-0">
          <div className="flex items-center gap-2">
            <span className="rounded bg-surface-muted px-1.5 py-0.5 text-[10px] font-medium text-foreground-muted">
              {ENTITY_KIND_LABELS[entity.kind]}
            </span>
            <span className="text-[11px] text-foreground-muted tabular-nums">
              {formatTokens(entity.descTokens)} · {formatCount(entity.activations30d)} runs
            </span>
          </div>
          <h2 className="mt-1 truncate text-sm font-semibold text-foreground">
            {entity.canonicalName}
          </h2>
          <p className="truncate font-mono text-[11px] text-foreground-muted">
            {entity.canonicalPath}
          </p>
        </div>
        <button
          type="button"
          onClick={onClose}
          aria-label="Close inspector"
          className="inline-flex min-h-9 min-w-9 shrink-0 items-center justify-center rounded text-foreground-muted hover:bg-surface-hover hover:text-foreground"
        >
          <X className="h-4 w-4" />
        </button>
      </div>

      <div className="flex flex-wrap items-center gap-2 border-b border-border px-4 py-2">
        <a
          href={buildEditorUri("zed", entity.canonicalPath)}
          className="inline-flex min-h-9 items-center gap-1.5 rounded-md border border-border bg-surface px-2.5 text-xs font-medium text-foreground hover:bg-surface-hover"
        >
          <ExternalLink className="h-3.5 w-3.5" />
          <span>Open in Zed</span>
        </a>
        <a
          href={buildEditorUri("vscode", entity.canonicalPath)}
          className="inline-flex min-h-9 items-center gap-1.5 rounded-md border border-border bg-surface px-2.5 text-xs font-medium text-foreground hover:bg-surface-hover"
        >
          <ExternalLink className="h-3.5 w-3.5" />
          <span>Open in VS Code</span>
        </a>
        <button
          type="button"
          onClick={handleCopyPath}
          className="inline-flex min-h-9 items-center gap-1.5 rounded-md border border-border bg-surface px-2.5 text-xs font-medium text-foreground hover:bg-surface-hover"
        >
          <Copy className="h-3.5 w-3.5" />
          <span>{copied ? "Copied" : "Copy Path"}</span>
        </button>
      </div>

      <div className="flex-1 overflow-y-auto">
        <InspectorPolicies
          entity={entity}
          harnesses={snapshot.harnesses}
          projectRoot={projectRoot}
          onModeChange={handleModeChange}
          isUpdating={setPolicyMutation.isPending}
        />
        <InspectorEdges
          entityId={entity.id}
          edges={snapshot.edges}
          entityNameById={entityNameById}
          onSelectBlock={setSelectedBlockId}
          onOverrideEdge={handleOverrideEdge}
          isUpdating={overrideEdgeMutation.isPending}
        />
        <InspectorSource
          content={contentQuery.data}
          isLoading={contentQuery.isLoading}
          isError={contentQuery.isError}
          onRetry={() => void contentQuery.refetch()}
          activeBlockId={selectedBlockId ?? initialBlockId}
        />
      </div>
    </aside>
  );
}
