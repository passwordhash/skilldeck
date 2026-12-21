import { z } from "zod";
import {
  contextLayerKindSchema,
  edgeKindSchema,
  edgeVerdictSchema,
  entityKindSchema,
  issueKindSchema,
  markdownBlockSchema,
  policyRuleSchema,
  visibilityModeSchema,
  worktreeDeltaSchema,
  zArray,
} from "@/api/schemas.base";
import { doctorIssueSchema, doctorSummarySchema } from "@/api/schemas";

export const entityContentDetailSchema = z.object({
  entityId: z.string(),
  canonicalPath: z.string(),
  rawContent: z.string(),
  blocks: zArray(markdownBlockSchema),
  driftDiff: z.string(),
  worktreeDeltas: zArray(worktreeDeltaSchema),
});

export const setPolicyOutSchema = z.object({
  rule: policyRuleSchema,
  brokenIssues: zArray(doctorIssueSchema),
});

export const bulkPolicyOutSchema = z.object({
  updatedCount: z.number(),
  brokenIssues: zArray(doctorIssueSchema),
});

export const deleteProfileOutSchema = z.object({
  deletedId: z.string(),
});

export const contextStackLayerSchema = z.object({
  order: z.number(),
  kind: contextLayerKindSchema,
  label: z.string(),
  filePath: z.string(),
  tokens: z.number(),
  exists: z.boolean(),
});

export const effectiveContextItemSchema = z.object({
  entityId: z.string(),
  canonicalName: z.string(),
  kind: entityKindSchema,
  effectiveMode: visibilityModeSchema,
  sourcePath: z.string(),
  shadowedByPath: z.string(),
  isShadowed: z.boolean(),
  descTokens: z.number(),
  bodyTokens: z.number(),
  activations30d: z.number(),
});

export const contextPreviewSchema = z.object({
  harnessId: z.string(),
  projectRoot: z.string(),
  layers: zArray(contextStackLayerSchema),
  autoItems: zArray(effectiveContextItemSchema),
  manualItems: zArray(effectiveContextItemSchema),
  shadowedItems: zArray(effectiveContextItemSchema),
  offItems: zArray(effectiveContextItemSchema),
  deadWeightItems: zArray(effectiveContextItemSchema),
  instructionTokens: z.number(),
  autoSkillTokens: z.number(),
  totalStartupTokens: z.number(),
  nameConflicts: zArray(z.string()),
});

export const jevAnalysisSummarySchema = z.object({
  analyzedEntities: z.number(),
  cachedEntities: z.number(),
  discoveredEdges: z.number(),
  collisionsFound: z.number(),
  inputTokens: z.number(),
  estimatedCostUsd: z.number(),
});

export const edgeOverrideSchema = z.object({
  fromEntityId: z.string(),
  targetSlug: z.string(),
  edgeKind: edgeKindSchema,
  verdict: edgeVerdictSchema,
  updatedAt: z.string(),
});

export const doctorFixOutSchema = z.object({
  doctorSummary: doctorSummarySchema,
});

export const backupRecordSchema = z.object({
  id: z.string(),
  issueKind: issueKindSchema,
  summary: z.string(),
  originalPath: z.string(),
  backupDir: z.string(),
  restoreMeta: z
    .record(z.string(), z.string())
    .nullable()
    .transform((value) => value ?? {}),
  createdAt: z.string(),
  restoredAt: z.string().nullable(),
});

export const backupsListSchema = z.object({
  items: zArray(backupRecordSchema),
});

export const restoreBackupOutSchema = z.object({
  record: backupRecordSchema,
  preRestoreBackup: backupRecordSchema.nullable(),
});
