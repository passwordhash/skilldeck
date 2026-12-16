import type { JSX } from "react";
import { useCallback, useState } from "react";
import {
  useApplyProfileMutation,
  useCreateProfileMutation,
  useJevAnalyzeMutation,
  useJevSettingsQuery,
  useScanMutation,
  useSnapshotQuery,
  useUpdateJevSettingsMutation,
} from "./api/queries";
import type { JevSettingsIn } from "./api/types";
import {
  GLOBAL_PROJECT_VALUE,
  WORKBENCH_TABS,
} from "./config/workbench.config";
import type { WorkbenchTab } from "./config/workbench.config";
import { ContextScreen } from "./features/context/ContextScreen";
import { DoctorScreen } from "./features/doctor/DoctorScreen";
import { GraphScreen } from "./features/graph/GraphScreen";
import { InspectorDrawer } from "./features/inspector/InspectorDrawer";
import { MatrixScreen } from "./features/matrix/MatrixScreen";
import { JevSettingsModal } from "./features/topbar/JevSettingsModal";
import { SaveProfileModal } from "./features/topbar/SaveProfileModal";
import { TopBar } from "./features/topbar/TopBar";
import { StatusState } from "./shared/components/StatusState";
import { WorkbenchSkeleton } from "./shared/components/WorkbenchSkeleton";
import { useTheme } from "./shared/hooks/useTheme";

export function App(): JSX.Element {
  const [activeTab, setActiveTab] = useState<WorkbenchTab>(WORKBENCH_TABS.GRAPH);
  const [selectedProject, setSelectedProject] = useState(GLOBAL_PROJECT_VALUE);
  const [inspected, setInspected] = useState<{
    entityId: string;
    blockId: string | null;
  } | null>(null);
  const [saveProfileOpen, setSaveProfileOpen] = useState(false);
  const [jevSettingsOpen, setJevSettingsOpen] = useState(false);

  const { theme, toggleTheme } = useTheme();
  const snapshotQuery = useSnapshotQuery(selectedProject);
  const jevSettingsQuery = useJevSettingsQuery();
  const scanMutation = useScanMutation();
  const jevAnalyzeMutation = useJevAnalyzeMutation();
  const applyProfileMutation = useApplyProfileMutation();
  const createProfileMutation = useCreateProfileMutation();
  const updateJevSettingsMutation = useUpdateJevSettingsMutation();

  const handleSelectEntity = useCallback(
    (entityId: string, blockId?: string): void => {
      setInspected({ entityId, blockId: blockId ?? null });
    },
    [],
  );

  const handleSaveProfile = useCallback(
    (name: string, description: string): void => {
      createProfileMutation.mutate(
        { name, description, projectRoot: selectedProject },
        { onSuccess: () => setSaveProfileOpen(false) },
      );
    },
    [createProfileMutation, selectedProject],
  );

  const handleSaveJevSettings = useCallback(
    (payload: JevSettingsIn): void => {
      updateJevSettingsMutation.mutate(payload, {
        onSuccess: () => setJevSettingsOpen(false),
      });
    },
    [updateJevSettingsMutation],
  );

  const snapshot = snapshotQuery.data;

  return (
    <div className="flex h-full flex-col bg-surface text-foreground">
      <TopBar
        activeTab={activeTab}
        onTabChange={setActiveTab}
        snapshot={snapshot}
        selectedProject={selectedProject}
        onProjectChange={setSelectedProject}
        onApplyProfile={(id) => applyProfileMutation.mutate(id)}
        onOpenSaveProfile={() => setSaveProfileOpen(true)}
        onRescan={() => scanMutation.mutate()}
        isScanning={scanMutation.isPending}
        onJevAnalyze={() => jevAnalyzeMutation.mutate()}
        isAnalyzing={jevAnalyzeMutation.isPending}
        onOpenJevSettings={() => setJevSettingsOpen(true)}
        theme={theme}
        onToggleTheme={toggleTheme}
      />

      <main className="relative min-h-0 flex-1 overflow-hidden">
        {snapshotQuery.isLoading && <WorkbenchSkeleton rows={8} />}
        {snapshotQuery.isError && (
          <div className="p-6">
            <StatusState
              variant="error"
              title="Failed to load catalog snapshot"
              description={snapshotQuery.error.message}
              actionLabel="Retry"
              onAction={() => void snapshotQuery.refetch()}
            />
          </div>
        )}
        {snapshot && activeTab === WORKBENCH_TABS.GRAPH && (
          <GraphScreen
            snapshot={snapshot}
            projectRoot={selectedProject}
            onSelectEntity={handleSelectEntity}
          />
        )}
        {snapshot && activeTab === WORKBENCH_TABS.MATRIX && (
          <MatrixScreen
            snapshot={snapshot}
            projectRoot={selectedProject}
            onSelectEntity={handleSelectEntity}
          />
        )}
        {snapshot && activeTab === WORKBENCH_TABS.CONTEXT && (
          <ContextScreen
            snapshot={snapshot}
            projectRoot={selectedProject}
            onSelectEntity={handleSelectEntity}
          />
        )}
        {snapshot && activeTab === WORKBENCH_TABS.DOCTOR && (
          <DoctorScreen snapshot={snapshot} />
        )}
      </main>

      {snapshot && inspected && (
        <InspectorDrawer
          key={`${inspected.entityId}-${inspected.blockId ?? ""}`}
          snapshot={snapshot}
          entityId={inspected.entityId}
          initialBlockId={inspected.blockId}
          projectRoot={selectedProject}
          onClose={() => setInspected(null)}
        />
      )}

      <SaveProfileModal
        open={saveProfileOpen}
        onClose={() => setSaveProfileOpen(false)}
        onSave={handleSaveProfile}
        isSaving={createProfileMutation.isPending}
      />

      <JevSettingsModal
        open={jevSettingsOpen}
        onClose={() => setJevSettingsOpen(false)}
        status={jevSettingsQuery.data ?? snapshot?.jevStatus}
        onSave={handleSaveJevSettings}
        isSaving={updateJevSettingsMutation.isPending}
      />
    </div>
  );
}
