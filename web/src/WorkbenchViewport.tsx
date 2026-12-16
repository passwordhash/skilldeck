import { lazy, Suspense } from "react";
import type { JSX } from "react";
import type { CatalogSnapshot } from "@/api/types";
import { WORKBENCH_TABS } from "@/config/workbench.config";
import type { WorkbenchTab } from "@/config/workbench.config";
import { WorkbenchErrorBoundary } from "@/shared/components/WorkbenchErrorBoundary";
import { WorkbenchSkeleton } from "@/shared/components/WorkbenchSkeleton";

const GraphScreen = lazy(() =>
  import("@/features/graph/GraphScreen").then((module) => ({
    default: module.GraphScreen,
  })),
);
const MatrixScreen = lazy(() =>
  import("@/features/matrix/MatrixScreen").then((module) => ({
    default: module.MatrixScreen,
  })),
);
const ContextScreen = lazy(() =>
  import("@/features/context/ContextScreen").then((module) => ({
    default: module.ContextScreen,
  })),
);
const DoctorScreen = lazy(() =>
  import("@/features/doctor/DoctorScreen").then((module) => ({
    default: module.DoctorScreen,
  })),
);

interface WorkbenchViewportProps {
  activeTab: WorkbenchTab;
  snapshot: CatalogSnapshot;
  projectRoot: string;
  onSelectEntity: (entityId: string, blockId?: string) => void;
  onError: (message: string) => void;
}

export function WorkbenchViewport({
  activeTab,
  snapshot,
  projectRoot,
  onSelectEntity,
  onError,
}: WorkbenchViewportProps): JSX.Element {
  return (
    <WorkbenchErrorBoundary resetKey={activeTab}>
      <Suspense fallback={<WorkbenchSkeleton rows={8} />}>
        {activeTab === WORKBENCH_TABS.GRAPH && (
          <GraphScreen
            snapshot={snapshot}
            projectRoot={projectRoot}
            onSelectEntity={onSelectEntity}
          />
        )}
        {activeTab === WORKBENCH_TABS.MATRIX && (
          <MatrixScreen
            snapshot={snapshot}
            projectRoot={projectRoot}
            onSelectEntity={onSelectEntity}
            onError={onError}
          />
        )}
        {activeTab === WORKBENCH_TABS.CONTEXT && (
          <ContextScreen
            snapshot={snapshot}
            projectRoot={projectRoot}
            onSelectEntity={onSelectEntity}
            onError={onError}
          />
        )}
        {activeTab === WORKBENCH_TABS.DOCTOR && (
          <DoctorScreen snapshot={snapshot} onError={onError} />
        )}
      </Suspense>
    </WorkbenchErrorBoundary>
  );
}
