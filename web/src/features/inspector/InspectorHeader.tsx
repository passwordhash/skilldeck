import type { JSX } from "react";
import { useCallback, useEffect, useRef, useState } from "react";
import { Copy, ExternalLink, X } from "lucide-react";
import type { Entity } from "@/api/types";
import { ENTITY_KIND_LABELS } from "@/config/labels.config";
import {
  buildEditorUri,
  formatCount,
  formatTokens,
} from "@/shared/lib/formatters";

interface InspectorHeaderProps {
  entity: Entity;
  onClose: () => void;
}

export function InspectorHeader({
  entity,
  onClose,
}: InspectorHeaderProps): JSX.Element {
  const [copied, setCopied] = useState(false);
  const timerRef = useRef<number | null>(null);

  useEffect(() => {
    return () => {
      if (timerRef.current !== null) {
        window.clearTimeout(timerRef.current);
      }
    };
  }, []);

  const handleCopyPath = useCallback((): void => {
    void navigator.clipboard.writeText(entity.canonicalPath).then(() => {
      if (timerRef.current !== null) {
        window.clearTimeout(timerRef.current);
      }
      setCopied(true);
      timerRef.current = window.setTimeout(() => {
        setCopied(false);
        timerRef.current = null;
      }, 1500);
    });
  }, [entity.canonicalPath]);

  return (
    <div className="border-b border-border">
      <div className="flex items-start justify-between gap-2 p-4">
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

      <div className="flex flex-wrap items-center gap-2 border-t border-border px-4 py-2">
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
    </div>
  );
}
