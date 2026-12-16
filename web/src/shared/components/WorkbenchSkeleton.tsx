import type { JSX } from "react";

interface WorkbenchSkeletonProps {
  rows?: number;
}

export function WorkbenchSkeleton({ rows = 6 }: WorkbenchSkeletonProps): JSX.Element {
  return (
    <div className="space-y-3 p-4" aria-busy="true" aria-label="Loading workbench">
      <div className="h-9 w-1/3 animate-pulse rounded bg-surface-muted" />
      <div className="space-y-2 rounded-md border border-border bg-surface-elevated p-3">
        {Array.from({ length: rows }).map((_, index) => (
          <div
            key={index}
            className="h-8 w-full animate-pulse rounded bg-surface-muted"
          />
        ))}
      </div>
    </div>
  );
}
