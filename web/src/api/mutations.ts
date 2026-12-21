import { useMutation, useQueryClient } from "@tanstack/react-query";
import type { UseMutationResult } from "@tanstack/react-query";
import {
  applyDoctorFix,
  applyProfile,
  createProfile,
  deleteProfile,
  overrideEdge,
  restoreBackup,
  setBulkPolicies,
  setPolicy,
  triggerJevAnalyze,
  triggerScan,
  updateJevSettings,
} from "@/api/client";
import type {
  BulkPolicyOut,
  CatalogSnapshot,
  CreateProfileIn,
  DoctorFixIn,
  DoctorSummary,
  EdgeOverride,
  EdgeOverrideIn,
  JevAnalysisSummary,
  JevSettingsIn,
  JevStatus,
  Profile,
  RestoreBackupOut,
  SetPolicyIn,
  SetPolicyOut,
} from "@/api/types";

export function useScanMutation(): UseMutationResult<CatalogSnapshot, Error, void> {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: triggerScan,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["snapshot"] });
      void queryClient.invalidateQueries({ queryKey: ["contextPreview"] });
      void queryClient.invalidateQueries({ queryKey: ["entityContent"] });
    },
  });
}

export function useSetPolicyMutation(): UseMutationResult<
  SetPolicyOut,
  Error,
  SetPolicyIn
> {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: setPolicy,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["snapshot"] });
      void queryClient.invalidateQueries({ queryKey: ["contextPreview"] });
    },
  });
}

export function useBulkPolicyMutation(): UseMutationResult<
  BulkPolicyOut,
  Error,
  SetPolicyIn[]
> {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: setBulkPolicies,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["snapshot"] });
      void queryClient.invalidateQueries({ queryKey: ["contextPreview"] });
    },
  });
}

export function useCreateProfileMutation(): UseMutationResult<
  Profile,
  Error,
  CreateProfileIn
> {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: createProfile,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["snapshot"] });
    },
  });
}

export function useApplyProfileMutation(): UseMutationResult<
  CatalogSnapshot,
  Error,
  string
> {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: applyProfile,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["snapshot"] });
      void queryClient.invalidateQueries({ queryKey: ["contextPreview"] });
    },
  });
}

export function useDeleteProfileMutation(): UseMutationResult<
  { deletedId: string },
  Error,
  string
> {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: deleteProfile,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["snapshot"] });
    },
  });
}

export function useJevAnalyzeMutation(): UseMutationResult<
  JevAnalysisSummary,
  Error,
  void
> {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: triggerJevAnalyze,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["snapshot"] });
      void queryClient.invalidateQueries({ queryKey: ["jevSettings"] });
    },
  });
}

export function useOverrideEdgeMutation(): UseMutationResult<
  EdgeOverride,
  Error,
  EdgeOverrideIn
> {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: overrideEdge,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["snapshot"] });
    },
  });
}

export function useUpdateJevSettingsMutation(): UseMutationResult<
  JevStatus,
  Error,
  JevSettingsIn
> {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: updateJevSettings,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["jevSettings"] });
      void queryClient.invalidateQueries({ queryKey: ["snapshot"] });
    },
  });
}

export function useDoctorFixMutation(): UseMutationResult<
  DoctorSummary,
  Error,
  DoctorFixIn
> {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: applyDoctorFix,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["snapshot"] });
      void queryClient.invalidateQueries({ queryKey: ["contextPreview"] });
      void queryClient.invalidateQueries({ queryKey: ["backups"] });
      void queryClient.invalidateQueries({ queryKey: ["entityContent"] });
    },
  });
}

export function useRestoreBackupMutation(): UseMutationResult<
  RestoreBackupOut,
  Error,
  string
> {
  const queryClient = useQueryClient();
  return useMutation({
    mutationFn: restoreBackup,
    onSuccess: () => {
      void queryClient.invalidateQueries({ queryKey: ["snapshot"] });
      void queryClient.invalidateQueries({ queryKey: ["contextPreview"] });
      void queryClient.invalidateQueries({ queryKey: ["backups"] });
      void queryClient.invalidateQueries({ queryKey: ["entityContent"] });
    },
  });
}
