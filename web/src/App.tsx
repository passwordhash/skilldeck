import type { JSX } from "react";
import { useCallback, useState } from "react";
import {
  useApplyProfileMutation,
  useCreateProfileMutation,
  useDeleteProfileMutation,
  useJevAnalyzeMutation,
  useJevSettingsQuery,
  useScanMutation,
  useSnapshotQuery,
  useUpdateJevSettingsMutation,
} from "@/api/queries";
import type { JevSettingsIn } from "@/api/types";
import { API_ERROR_CODES, GLOBAL_PROJECT_VALUE, WORKBENCH_TABS } from "@/config/workbench.config";
import type { WorkbenchTab } from "@/config/workbench.config";
import { InspectorDrawer } from "@/features/inspector/InspectorDrawer";
import { JevSettingsModal } from "@/features/topbar/JevSettingsModal";
import { SaveProfileModal } from "@/features/topbar/SaveProfileModal";
import { TopBar } from "@/features/topbar/TopBar";
import { getApiErrorCode } from "@/api/client";
import { ErrorBanner } from "@/shared/components/ErrorBanner";
import { StatusState } from "@/shared/components/StatusState";
import { WorkbenchErrorBoundary } from "@/shared/components/WorkbenchErrorBoundary";
import { WorkbenchSkeleton } from "@/shared/components/WorkbenchSkeleton";
import { useTheme } from "@/shared/hooks/useTheme";
import { WorkbenchViewport } from "@/WorkbenchViewport";

export function App(): JSX.Element {
  const [activeTab, setActiveTab] = useState<WorkbenchTab>(WORKBENCH_TABS.GRAPH);
  const [selectedProject, setSelectedProject] = useState(GLOBAL_PROJECT_VALUE);
  const [inspected, setInspected] = useState<{ entityId: string; blockId: string | null } | null>(null);
  const [saveProfileOpen, setSaveProfileOpen] = useState(false);
  const [jevSettingsOpen, setJevSettingsOpen] = useState(false);
  const [errorBanner, setErrorBanner] = useState<string | null>(null);

  const { theme, toggleTheme } = useTheme();
  const snapshotQuery = useSnapshotQuery(selectedProject);
  const jevSettingsQuery = useJevSettingsQuery();
  const scanMutation = useScanMutation();
  const jevAnalyzeMutation = useJevAnalyzeMutation();
  const applyProfileMutation = useApplyProfileMutation();
  const deleteProfileMutation = useDeleteProfileMutation();
  const createProfileMutation = useCreateProfileMutation();
  const updateJevSettingsMutation = useUpdateJevSettingsMutation();
  const snapshot = snapshotQuery.data;
  const jevStatus = jevSettingsQuery.data;

  const handleSelectEntity = useCallback((entityId: string, blockId?: string): void => {
    setInspected({ entityId, blockId: blockId ?? null });
  }, []);

  const handleCloseInspector = useCallback((): void => setInspected(null), []);
  const handleError = useCallback((message: string): void => setErrorBanner(message), []);

  const handleRescan = useCallback((): void => {
    scanMutation.mutate(undefined, { onError: (error) => setErrorBanner(error.message) });
  }, [scanMutation]);

  const handleApplyProfile = useCallback(
    (profileId: string): void => {
      applyProfileMutation.mutate(profileId, { onError: (error) => setErrorBanner(error.message) });
    },
    [applyProfileMutation],
  );

  const handleDeleteProfile = useCallback(
    (profileId: string): void => {
      deleteProfileMutation.mutate(profileId, { onError: (error) => setErrorBanner(error.message) });
    },
    [deleteProfileMutation],
  );

  const handleSaveProfile = useCallback(
    (name: string, description: string): void => {
      createProfileMutation.mutate(
        { name, description, projectRoot: selectedProject },
        {
          onSuccess: () => setSaveProfileOpen(false),
          onError: (error) => setErrorBanner(error.message),
        },
      );
    },
    [createProfileMutation, selectedProject],
  );

  const handleSaveJevSettings = useCallback(
    (payload: JevSettingsIn): void => {
      updateJevSettingsMutation.mutate(payload, {
        onSuccess: () => setJevSettingsOpen(false),
        onError: (error) => setErrorBanner(error.message),
      });
    },
    [updateJevSettingsMutation],
  );

  const handleOpenSaveProfile = useCallback((): void => {
    createProfileMutation.reset();
    setSaveProfileOpen(true);
  }, [createProfileMutation]);

  const handleOpenJevSettings = useCallback((): void => {
    if (!jevSettingsQuery.data) {
      setErrorBanner("Jev settings are not loaded yet. Try again in a moment.");
      void jevSettingsQuery.refetch();
      return;
    }
    updateJevSettingsMutation.reset();
    setJevSettingsOpen(true);
  }, [jevSettingsQuery, updateJevSettingsMutation]);

  const handleJevAnalyze = useCallback((): void => {
    if (!jevStatus?.configured) {
      handleOpenJevSettings();
      return;
    }
    jevAnalyzeMutation.mutate(undefined, {
      onError: (error) => {
        if (getApiErrorCode(error) === API_ERROR_CODES.JEV_NOT_CONFIGURED) {
          handleOpenJevSettings();
          return;
        }
        setErrorBanner(error.message);
      },
    });
  }, [jevAnalyzeMutation, jevStatus, handleOpenJevSettings]);

  return (
    <WorkbenchErrorBoundary resetKey="app">
    <div className="flex h-full flex-col bg-surface text-foreground">
      <TopBar
        activeTab={activeTab}
        onTabChange={setActiveTab}
        snapshot={snapshot}
        selectedProject={selectedProject}
        onProjectChange={setSelectedProject}
        onApplyProfile={handleApplyProfile}
        onDeleteProfile={handleDeleteProfile}
        isProfileBusy={applyProfileMutation.isPending || deleteProfileMutation.isPending}
        onOpenSaveProfile={handleOpenSaveProfile}
        onRescan={handleRescan}
        isScanning={scanMutation.isPending}
        onJevAnalyze={handleJevAnalyze}
        isAnalyzing={jevAnalyzeMutation.isPending}
        onOpenJevSettings={handleOpenJevSettings}
        theme={theme}
        onToggleTheme={toggleTheme}
      />

      {errorBanner && <ErrorBanner message={errorBanner} onDismiss={() => setErrorBanner(null)} />}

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
        {snapshot && (
          <WorkbenchViewport
            activeTab={activeTab}
            snapshot={snapshot}
            projectRoot={selectedProject}
            onSelectEntity={handleSelectEntity}
            onError={handleError}
          />
        )}
      </main>

      {snapshot && inspected && (
        <InspectorDrawer
          key={`${inspected.entityId}-${inspected.blockId ?? ""}`}
          snapshot={snapshot}
          entityId={inspected.entityId}
          initialBlockId={inspected.blockId}
          projectRoot={selectedProject}
          onClose={handleCloseInspector}
          onError={handleError}
        />
      )}

      {saveProfileOpen && (
        <SaveProfileModal
          open={saveProfileOpen}
          onClose={() => setSaveProfileOpen(false)}
          onSave={handleSaveProfile}
          isSaving={createProfileMutation.isPending}
          errorMessage={createProfileMutation.error?.message ?? null}
        />
      )}

      {jevSettingsOpen && jevStatus && (
        <JevSettingsModal
          open={jevSettingsOpen}
          onClose={() => setJevSettingsOpen(false)}
          status={jevStatus}
          onSave={handleSaveJevSettings}
          isSaving={updateJevSettingsMutation.isPending}
          errorMessage={updateJevSettingsMutation.error?.message ?? null}
        />
      )}
    </div>
    </WorkbenchErrorBoundary>
  );
}
