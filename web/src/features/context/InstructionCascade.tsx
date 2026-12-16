import type { JSX } from "react";
import type { ContextStackLayer } from "@/api/types";
import { formatTokens } from "@/shared/lib/formatters";

interface InstructionCascadeProps {
  layers: ContextStackLayer[];
  instructionTokens: number;
}

export function InstructionCascade({
  layers,
  instructionTokens,
}: InstructionCascadeProps): JSX.Element {
  return (
    <section className="flex flex-col rounded-md border border-border bg-surface-elevated">
      <div className="flex items-center justify-between border-b border-border px-3 py-2">
        <h3 className="text-xs font-semibold text-foreground">
          Instruction Cascade
        </h3>
        <span className="text-xs font-medium text-foreground-muted tabular-nums">
          {formatTokens(instructionTokens)}
        </span>
      </div>
      <div className="divide-y divide-border">
        {layers.length === 0 && (
          <p className="p-3 text-xs text-foreground-muted">
            No instruction layers discovered for this harness.
          </p>
        )}
        {layers.map((layer) => (
          <div key={`${String(layer.order)}-${layer.filePath}`} className="p-3">
            <div className="flex items-center justify-between gap-2">
              <span className="text-xs font-medium text-foreground tabular-nums">
                {layer.order}. {layer.label}
              </span>
              <span
                className={`rounded px-1.5 py-0.5 text-[10px] font-medium tabular-nums ${
                  layer.exists
                    ? "bg-status-auto-soft text-status-auto"
                    : "bg-surface-muted text-foreground-muted"
                }`}
              >
                {layer.exists ? formatTokens(layer.tokens) : "Missing"}
              </span>
            </div>
            <p className="mt-1 truncate font-mono text-[11px] text-foreground-muted">
              {layer.filePath}
            </p>
          </div>
        ))}
      </div>
    </section>
  );
}
