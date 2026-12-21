import type { JSX } from "react";
import type { CatalogSnapshot } from "@/api/types";
import { WORKBENCH_TABS } from "@/config/workbench.config";
import type { WorkbenchTab } from "@/config/workbench.config";
import { ContextScreen } from "@/features/context/ContextScreen";
import { DoctorScreen } from "@/features/doctor/DoctorScreen";
import { GraphScreen } from "@/features/graph/GraphScreen";
import { MatrixScreen } from "@/features/matrix/MatrixScreen";
import { WorkbenchErrorBoundary } from "@/shared/components/WorkbenchErrorBoundary";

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
    </WorkbenchErrorBoundary>
  );
}
