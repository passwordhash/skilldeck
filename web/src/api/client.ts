import { z } from "zod";
import type { ZodType, ZodTypeDef } from "zod";
import { catalogSnapshotSchema, jevStatusSchema, profileSchema } from "@/api/schemas";
import {
  backupsListSchema,
  bulkPolicyOutSchema,
  contextPreviewSchema,
  deleteProfileOutSchema,
  doctorFixOutSchema,
  edgeOverrideSchema,
  entityContentDetailSchema,
  jevAnalysisSummarySchema,
  restoreBackupOutSchema,
  setPolicyOutSchema,
} from "@/api/schemas.endpoints";
import type {
  BackupRecord,
  BulkPolicyOut,
  CatalogSnapshot,
  ContextPreview,
  CreateProfileIn,
  DoctorFixIn,
  DoctorSummary,
  EdgeOverride,
  EdgeOverrideIn,
  EntityContentDetail,
  JevAnalysisSummary,
  JevSettingsIn,
  JevStatus,
  Profile,
  RestoreBackupOut,
  SetPolicyIn,
  SetPolicyOut,
} from "@/api/types";

const apiErrorEnvelopeSchema = z.object({
  error: z.object({
    code: z.string(),
    message: z.string(),
  }),
});

export class ApiError extends Error {
  public readonly code: string;
  public readonly status: number;

  public constructor(code: string, message: string, status: number) {
    super(message);
    this.name = "ApiError";
    this.code = code;
    this.status = status;
  }
}

export function getApiErrorCode(error: unknown): string | null {
  return error instanceof ApiError ? error.code : null;
}

async function readErrorMessage(response: Response): Promise<ApiError> {
  const fallback = `Request failed with status ${String(response.status)}`;
  const text = await response.text();
  if (!text) {
    return new ApiError("request_failed", fallback, response.status);
  }
  try {
    const parsed: unknown = JSON.parse(text);
    const envelope = apiErrorEnvelopeSchema.safeParse(parsed);
    if (envelope.success) {
      return new ApiError(envelope.data.error.code, envelope.data.error.message, response.status);
    }
  } catch {
    // Not JSON: fall through to raw text.
  }
  return new ApiError("request_failed", text, response.status);
}

async function requestJson<T>(
  url: string,
  schema: ZodType<T, ZodTypeDef, unknown>,
  init?: RequestInit,
): Promise<T> {
  const response = await fetch(url, {
    ...init,
    headers: {
      "Content-Type": "application/json",
      ...init?.headers,
    },
  });

  if (!response.ok) {
    throw await readErrorMessage(response);
  }

  const data: unknown = await response.json();
  return schema.parse(data);
}

export function fetchSnapshot(projectRoot: string): Promise<CatalogSnapshot> {
  const query = projectRoot ? `?project=${encodeURIComponent(projectRoot)}` : "";
  return requestJson(`/api/v1/snapshot${query}`, catalogSnapshotSchema);
}

export function triggerScan(): Promise<CatalogSnapshot> {
  return requestJson("/api/v1/scan", catalogSnapshotSchema, { method: "POST" });
}

export function fetchEntityContent(entityId: string): Promise<EntityContentDetail> {
  return requestJson(
    `/api/v1/entities/${encodeURIComponent(entityId)}/content`,
    entityContentDetailSchema,
  );
}

export function setPolicy(payload: SetPolicyIn): Promise<SetPolicyOut> {
  return requestJson("/api/v1/policies", setPolicyOutSchema, {
    method: "POST",
    body: JSON.stringify(payload),
  });
}

export function setBulkPolicies(items: SetPolicyIn[]): Promise<BulkPolicyOut> {
  return requestJson("/api/v1/policies/bulk", bulkPolicyOutSchema, {
    method: "POST",
    body: JSON.stringify({ items }),
  });
}

export function createProfile(payload: CreateProfileIn): Promise<Profile> {
  return requestJson("/api/v1/profiles", profileSchema, {
    method: "POST",
    body: JSON.stringify(payload),
  });
}

export function applyProfile(profileId: string): Promise<CatalogSnapshot> {
  return requestJson(
    `/api/v1/profiles/${encodeURIComponent(profileId)}/apply`,
    catalogSnapshotSchema,
    { method: "POST" },
  );
}

export function deleteProfile(profileId: string): Promise<{ deletedId: string }> {
  return requestJson(
    `/api/v1/profiles/${encodeURIComponent(profileId)}`,
    deleteProfileOutSchema,
    { method: "DELETE" },
  );
}

export function fetchContextPreview(
  harnessId: string,
  projectRoot: string,
): Promise<ContextPreview> {
  const params = new URLSearchParams({ harness: harnessId });
  if (projectRoot) {
    params.set("project", projectRoot);
  }
  return requestJson(
    `/api/v1/context-preview?${params.toString()}`,
    contextPreviewSchema,
  );
}

export function triggerJevAnalyze(): Promise<JevAnalysisSummary> {
  return requestJson("/api/v1/jev/analyze", jevAnalysisSummarySchema, {
    method: "POST",
  });
}

export function overrideEdge(payload: EdgeOverrideIn): Promise<EdgeOverride> {
  return requestJson("/api/v1/edges/override", edgeOverrideSchema, {
    method: "POST",
    body: JSON.stringify(payload),
  });
}

export function fetchJevSettings(): Promise<JevStatus> {
  return requestJson("/api/v1/jev/settings", jevStatusSchema);
}

export function updateJevSettings(payload: JevSettingsIn): Promise<JevStatus> {
  return requestJson("/api/v1/jev/settings", jevStatusSchema, {
    method: "PUT",
    body: JSON.stringify(payload),
  });
}

export async function applyDoctorFix(payload: DoctorFixIn): Promise<DoctorSummary> {
  const response = await requestJson("/api/v1/doctor/fix", doctorFixOutSchema, {
    method: "POST",
    body: JSON.stringify(payload),
  });
  return response.doctorSummary;
}

export async function fetchBackups(): Promise<BackupRecord[]> {
  const response = await requestJson("/api/v1/backups", backupsListSchema);
  return response.items;
}

export function restoreBackup(backupId: string): Promise<RestoreBackupOut> {
  return requestJson(
    `/api/v1/backups/${encodeURIComponent(backupId)}/restore`,
    restoreBackupOutSchema,
    { method: "POST" },
  );
}
