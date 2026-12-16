import type { JSX } from "react";

export function InspectorSourceSkeleton(): JSX.Element {
  return (
    <div className="space-y-2 p-4" aria-busy="true" aria-label="Loading source">
      <div className="h-4 w-1/3 animate-pulse rounded bg-surface-muted" />
      <div className="h-40 w-full animate-pulse rounded bg-surface-muted" />
    </div>
  );
}
