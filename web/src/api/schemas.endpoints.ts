import { z } from "zod";
import {
  edgeKindSchema,
  edgeVerdictSchema,
  entityKindSchema,
  issueKindSchema,
  markdownBlockSchema,
  policyRuleSchema,
  visibilityModeSchema,
  worktreeDeltaSchema,
} from "./schemas.base";
import { doctorIssueSchema, doctorSummarySchema, profileSchema } from "./schemas";

export const entityContentDetailSchema = z.object({
  entityId: z.string(),
  canonicalPath: z.string(),
  rawContent: z.string(),
  blocks: z.array(markdownBlockSchema).nullable().transform((v) => v ?? []),
  driftDiff: z.string(),
  worktreeDeltas: z.array(worktreeDeltaSchema).nullable().transform((v) => v ?? []),
});

export const setPolicyOutSchema = z.object({
  rule: policyRuleSchema,
  brokenIssues: z.array(doctorIssueSchema).nullable().transform((v) => v ?? []),
});

export const bulkPolicyOutSchema = z.object({
  updatedCount: z.number(),
  brokenIssues: z.array(doctorIssueSchema).nullable().transform((v) => v ?? []),
});

export const profilesListSchema = z.object({
  items: z.array(profileSchema).nullable().transform((v) => v ?? []),
});

export const deleteProfileOutSchema = z.object({
  deletedId: z.string(),
});

export const contextStackLayerSchema = z.object({
  order: z.number(),
  kind: z.string(),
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
  layers: z.array(contextStackLayerSchema).nullable().transform((v) => v ?? []),
  autoItems: z.array(effectiveContextItemSchema).nullable().transform((v) => v ?? []),
  manualItems: z.array(effectiveContextItemSchema).nullable().transform((v) => v ?? []),
  shadowedItems: z.array(effectiveContextItemSchema).nullable().transform((v) => v ?? []),
  offItems: z.array(effectiveContextItemSchema).nullable().transform((v) => v ?? []),
  deadWeightItems: z.array(effectiveContextItemSchema).nullable().transform((v) => v ?? []),
  instructionTokens: z.number(),
  autoSkillTokens: z.number(),
  totalStartupTokens: z.number(),
  nameConflicts: z.array(z.string()).nullable().transform((v) => v ?? []),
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
  restoreMeta: z.record(z.string(), z.string()).nullable().transform((v) => v ?? {}),
  createdAt: z.string(),
  restoredAt: z.string().nullable(),
});

export const backupsListSchema = z.object({
  items: z.array(backupRecordSchema).nullable().transform((v) => v ?? []),
});
