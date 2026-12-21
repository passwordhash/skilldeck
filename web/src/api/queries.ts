import { useQuery } from "@tanstack/react-query";
import type { UseQueryResult } from "@tanstack/react-query";
import { LIVE_POLL_MS } from "@/config/workbench.config";
import {
  fetchBackups,
  fetchContextPreview,
  fetchEntityContent,
  fetchJevSettings,
  fetchSnapshot,
} from "@/api/client";
import type {
  BackupRecord,
  CatalogSnapshot,
  ContextPreview,
  EntityContentDetail,
  JevStatus,
} from "@/api/types";

export {
  useApplyProfileMutation,
  useBulkPolicyMutation,
  useCreateProfileMutation,
  useDeleteProfileMutation,
  useDoctorFixMutation,
  useJevAnalyzeMutation,
  useOverrideEdgeMutation,
  useRestoreBackupMutation,
  useScanMutation,
  useSetPolicyMutation,
  useUpdateJevSettingsMutation,
} from "@/api/mutations";

export const QUERY_KEYS = {
  snapshot: (projectRoot: string) => ["snapshot", projectRoot] as const,
  entityContent: (entityId: string) => ["entityContent", entityId] as const,
  contextPreview: (harnessId: string, projectRoot: string) =>
    ["contextPreview", harnessId, projectRoot] as const,
  jevSettings: () => ["jevSettings"] as const,
  backups: () => ["backups"] as const,
};

export function useSnapshotQuery(
  projectRoot: string,
): UseQueryResult<CatalogSnapshot, Error> {
  return useQuery({
    queryKey: QUERY_KEYS.snapshot(projectRoot),
    queryFn: () => fetchSnapshot(projectRoot),
    refetchInterval: LIVE_POLL_MS,
    refetchIntervalInBackground: false,
  });
}

export function useEntityContentQuery(
  entityId: string | null,
): UseQueryResult<EntityContentDetail, Error> {
  return useQuery({
    queryKey: QUERY_KEYS.entityContent(entityId ?? ""),
    queryFn: () => fetchEntityContent(entityId ?? ""),
    enabled: Boolean(entityId),
  });
}

export function useContextPreviewQuery(
  harnessId: string,
  projectRoot: string,
): UseQueryResult<ContextPreview, Error> {
  return useQuery({
    queryKey: QUERY_KEYS.contextPreview(harnessId, projectRoot),
    queryFn: () => fetchContextPreview(harnessId, projectRoot),
    enabled: Boolean(harnessId),
    refetchInterval: LIVE_POLL_MS,
    refetchIntervalInBackground: false,
  });
}

export function useJevSettingsQuery(): UseQueryResult<JevStatus, Error> {
  return useQuery({
    queryKey: QUERY_KEYS.jevSettings(),
    queryFn: fetchJevSettings,
  });
}

export function useBackupsQuery(): UseQueryResult<BackupRecord[], Error> {
  return useQuery({
    queryKey: QUERY_KEYS.backups(),
    queryFn: fetchBackups,
  });
}
