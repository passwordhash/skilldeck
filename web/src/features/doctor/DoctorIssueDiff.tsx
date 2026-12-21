import type { JSX } from "react";
import { useState } from "react";
import { ChevronDown, ChevronRight } from "lucide-react";

interface DoctorIssueDiffProps {
  unifiedDiff: string;
}

export function DoctorIssueDiff({ unifiedDiff }: DoctorIssueDiffProps): JSX.Element {
  const [diffOpen, setDiffOpen] = useState(false);

  return (
    <div className="mt-2 border-t border-border pt-2">
      <button
        type="button"
        aria-expanded={diffOpen}
        onClick={() => setDiffOpen((previous) => !previous)}
        className="inline-flex min-h-9 items-center gap-1 text-xs font-medium text-foreground-muted hover:text-foreground"
      >
        {diffOpen ? (
          <ChevronDown className="h-3.5 w-3.5" />
        ) : (
          <ChevronRight className="h-3.5 w-3.5" />
        )}
        <span>{diffOpen ? "Hide unified diff" : "Show unified diff"}</span>
      </button>
      {diffOpen && (
        <pre className="mt-2 max-h-60 overflow-auto rounded border border-border bg-surface p-2 font-mono text-[11px] text-foreground">
          {unifiedDiff}
        </pre>
      )}
    </div>
  );
}
