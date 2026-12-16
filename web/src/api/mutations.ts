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
} from "./client";
import type {
  BackupRecord,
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
  SetPolicyIn,
  SetPolicyOut,
} from "./types";

export function useScanMutation(): UseMutationResult<CatalogSnapshot, Error, void> {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: triggerScan,
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["snapshot"] });
      void qc.invalidateQueries({ queryKey: ["contextPreview"] });
    },
  });
}

export function useSetPolicyMutation(): UseMutationResult<
  SetPolicyOut,
  Error,
  SetPolicyIn
> {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: setPolicy,
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["snapshot"] });
      void qc.invalidateQueries({ queryKey: ["contextPreview"] });
    },
  });
}

export function useBulkPolicyMutation(): UseMutationResult<
  BulkPolicyOut,
  Error,
  SetPolicyIn[]
> {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: setBulkPolicies,
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["snapshot"] });
      void qc.invalidateQueries({ queryKey: ["contextPreview"] });
    },
  });
}

export function useCreateProfileMutation(): UseMutationResult<
  Profile,
  Error,
  CreateProfileIn
> {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: createProfile,
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["snapshot"] });
    },
  });
}

export function useApplyProfileMutation(): UseMutationResult<
  CatalogSnapshot,
  Error,
  string
> {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: applyProfile,
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["snapshot"] });
      void qc.invalidateQueries({ queryKey: ["contextPreview"] });
    },
  });
}

export function useDeleteProfileMutation(): UseMutationResult<
  { deletedId: string },
  Error,
  string
> {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: deleteProfile,
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["snapshot"] });
    },
  });
}

export function useJevAnalyzeMutation(): UseMutationResult<
  JevAnalysisSummary,
  Error,
  void
> {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: triggerJevAnalyze,
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["snapshot"] });
      void qc.invalidateQueries({ queryKey: ["jevSettings"] });
    },
  });
}

export function useOverrideEdgeMutation(): UseMutationResult<
  EdgeOverride,
  Error,
  EdgeOverrideIn
> {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: overrideEdge,
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["snapshot"] });
    },
  });
}

export function useUpdateJevSettingsMutation(): UseMutationResult<
  JevStatus,
  Error,
  JevSettingsIn
> {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: updateJevSettings,
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["jevSettings"] });
      void qc.invalidateQueries({ queryKey: ["snapshot"] });
    },
  });
}

export function useDoctorFixMutation(): UseMutationResult<
  DoctorSummary,
  Error,
  DoctorFixIn
> {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: applyDoctorFix,
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["snapshot"] });
      void qc.invalidateQueries({ queryKey: ["contextPreview"] });
      void qc.invalidateQueries({ queryKey: ["backups"] });
    },
  });
}

export function useRestoreBackupMutation(): UseMutationResult<
  BackupRecord,
  Error,
  string
> {
  const qc = useQueryClient();
  return useMutation({
    mutationFn: restoreBackup,
    onSuccess: () => {
      void qc.invalidateQueries({ queryKey: ["snapshot"] });
      void qc.invalidateQueries({ queryKey: ["backups"] });
    },
  });
}
