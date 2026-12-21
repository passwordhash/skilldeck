import type { JSX } from "react";
import { useCallback, useMemo, useState } from "react";
import {
  useBackupsQuery,
  useDoctorFixMutation,
  useRestoreBackupMutation,
} from "@/api/queries";
import type { BackupRecord, CatalogSnapshot, DoctorIssue, FixAction } from "@/api/types";
import {
  DOCTOR_GROUPS,
  DOCTOR_GROUP_LABELS,
  ISSUE_KIND_TO_GROUP,
} from "@/config/labels.config";
import type { DoctorGroupKey } from "@/config/labels.config";
import { BackupsJournal } from "@/features/doctor/BackupsJournal";
import { DoctorIssueCard } from "@/features/doctor/DoctorIssueCard";
import { StatusState } from "@/shared/components/StatusState";

interface DoctorScreenProps {
  snapshot: CatalogSnapshot;
  onError: (message: string) => void;
}

const GROUP_ORDER: DoctorGroupKey[] = [
  DOCTOR_GROUPS.BROKEN_DEPS,
  DOCTOR_GROUPS.COLLISIONS,
  DOCTOR_GROUPS.DRIFT,
  DOCTOR_GROUPS.FILESYSTEM,
];

export function DoctorScreen({ snapshot, onError }: DoctorScreenProps): JSX.Element {
  const backupsQuery = useBackupsQuery();
  const fixMutation = useDoctorFixMutation();
  const restoreMutation = useRestoreBackupMutation();
  const [lastPreRestoreBackup, setLastPreRestoreBackup] = useState<BackupRecord | null>(null);

  const grouped = useMemo(() => {
    const map: Record<DoctorGroupKey, DoctorIssue[]> = {
      broken_deps: [],
      collisions: [],
      drift: [],
      filesystem: [],
    };
    for (const issue of snapshot.doctorSummary.issues) {
      const group = ISSUE_KIND_TO_GROUP[issue.kind];
      map[group].push(issue);
    }
    return map;
  }, [snapshot.doctorSummary.issues]);

  const handleApplyFix = useCallback(
    (issueId: string, action: FixAction): void => {
      fixMutation.mutate(
        { issueId, action },
        { onError: (error) => onError(error.message) },
      );
    },
    [fixMutation, onError],
  );

  const handleRestore = useCallback(
    (backupId: string): void => {
      restoreMutation.mutate(backupId, {
        onSuccess: (result) => setLastPreRestoreBackup(result.preRestoreBackup),
        onError: (error) => onError(error.message),
      });
    },
    [restoreMutation, onError],
  );

  const hasIssues = snapshot.doctorSummary.issues.length > 0;

  return (
    <div className="h-full overflow-auto p-4">
      <div className="mx-auto max-w-5xl space-y-6">
        {!hasIssues && (
          <StatusState
            variant="empty"
            title="All checks passed"
            description="No broken dependencies, trigger collisions, drift, or filesystem anomalies detected."
          />
        )}

        {hasIssues &&
          GROUP_ORDER.map((groupKey) => {
            const issues = grouped[groupKey];
            if (issues.length === 0) {
              return null;
            }
            return (
              <section key={groupKey} className="space-y-2">
                <h3 className="text-xs font-semibold text-foreground tabular-nums">
                  {DOCTOR_GROUP_LABELS[groupKey]} ({issues.length})
                </h3>
                <div className="space-y-2">
                  {issues.map((issue) => (
                    <DoctorIssueCard
                      key={issue.id}
                      issue={issue}
                      onApplyFix={handleApplyFix}
                      isFixing={fixMutation.isPending}
                    />
                  ))}
                </div>
              </section>
            );
          })}

        <BackupsJournal
          backups={backupsQuery.data}
          isLoading={backupsQuery.isLoading}
          isError={backupsQuery.isError}
          onRetry={() => void backupsQuery.refetch()}
          onRestore={handleRestore}
          isRestoring={restoreMutation.isPending}
          lastPreRestoreBackup={lastPreRestoreBackup}
        />
      </div>
    </div>
  );
}
