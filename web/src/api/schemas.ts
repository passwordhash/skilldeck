import { z } from "zod";
import {
  compatibilityReportSchema,
  edgeKindSchema,
  edgeOriginSchema,
  edgeVerdictSchema,
  entityKindSchema,
  fixActionSchema,
  harnessDescriptorSchema,
  issueKindSchema,
  issueSeveritySchema,
  jevProviderSchema,
  markdownBlockSchema,
  policyRuleSchema,
  policyScopeSchema,
  visibilityModeSchema,
  worktreeDeltaSchema,
} from "./schemas.base";

export const mountInstanceSchema = z.object({
  id: z.string(),
  entityId: z.string(),
  canonicalName: z.string(),
  entityKind: entityKindSchema,
  harnessId: z.string(),
  scope: policyScopeSchema,
  projectRoot: z.string(),
  mountPath: z.string(),
  realPath: z.string(),
  isSymlink: z.boolean(),
  isBroken: z.boolean(),
  isBuiltin: z.boolean(),
  isPlugin: z.boolean(),
  detectedMode: visibilityModeSchema,
  mountSha256: z.string(),
});

export const entitySchema = z.object({
  id: z.string(),
  kind: entityKindSchema,
  canonicalName: z.string(),
  displayName: z.string(),
  canonicalPath: z.string(),
  sourceId: z.string(),
  sourceLabel: z.string(),
  projectRoot: z.string(),
  contentSha256: z.string(),
  description: z.string(),
  blocks: z.array(markdownBlockSchema).nullable().transform((v) => v ?? []),
  worktreeDeltas: z.array(worktreeDeltaSchema).nullable().transform((v) => v ?? []),
  mounts: z.array(mountInstanceSchema).nullable().transform((v) => v ?? []),
  policies: z.array(policyRuleSchema).nullable().transform((v) => v ?? []),
  compatibility: z
    .record(z.string(), compatibilityReportSchema)
    .nullable()
    .transform((v) => v ?? {}),
  bodyTokens: z.number(),
  descTokens: z.number(),
  domainTag: z.string(),
  manualRecommendProb: z.number(),
  activations30d: z.number(),
  lastActivatedAt: z.string().nullable(),
  isBuiltin: z.boolean(),
  hasDrift: z.boolean(),
  hasBrokenDeps: z.boolean(),
  updatedAt: z.string(),
});

export const graphEdgeSchema = z.object({
  id: z.string(),
  fromEntityId: z.string(),
  toEntityId: z.string(),
  targetSlug: z.string(),
  edgeKind: edgeKindSchema,
  origin: edgeOriginSchema,
  probability: z.number(),
  blockId: z.string(),
  lineStart: z.number(),
  lineEnd: z.number(),
  quoteText: z.string(),
  sourceSha256: z.string(),
  verdict: edgeVerdictSchema,
  brokenInHarnesses: z.array(z.string()).nullable().transform((v) => v ?? []),
});

export const doctorIssueSchema = z.object({
  id: z.string(),
  kind: issueKindSchema,
  severity: issueSeveritySchema,
  title: z.string(),
  detail: z.string(),
  entityId: z.string(),
  entityName: z.string(),
  dependencyName: z.string(),
  harnessId: z.string(),
  targetPath: z.string(),
  canonicalPath: z.string(),
  unifiedDiff: z.string(),
  suggestedActions: z.array(fixActionSchema).nullable().transform((v) => v ?? []),
});

export const doctorSummarySchema = z.object({
  totalCount: z.number(),
  errorCount: z.number(),
  warningCount: z.number(),
  infoCount: z.number(),
  issues: z.array(doctorIssueSchema).nullable().transform((v) => v ?? []),
});

export const jevStatusSchema = z.object({
  configured: z.boolean(),
  provider: jevProviderSchema,
  maskedKey: z.string(),
  model: z.string(),
  autoAnalyzeOnScan: z.boolean(),
  cachedCount: z.number(),
  unindexedCount: z.number(),
  collisionCount: z.number(),
  lastAnalyzedAt: z.string().nullable(),
});

export const profileEntrySchema = z.object({
  canonicalName: z.string(),
  entityKind: entityKindSchema,
  harnessId: z.string(),
  scope: policyScopeSchema,
  projectRoot: z.string(),
  mode: visibilityModeSchema,
});

export const profileSchema = z.object({
  id: z.string(),
  name: z.string(),
  description: z.string(),
  entries: z.array(profileEntrySchema).nullable().transform((v) => v ?? []),
  createdAt: z.string(),
  updatedAt: z.string(),
});

export const sourceRootSchema = z.object({
  id: z.string(),
  kind: z.string(),
  rootPath: z.string(),
  label: z.string(),
  gitCommonDir: z.string(),
  isReadOnly: z.boolean(),
  enabled: z.boolean(),
});

export const projectSummarySchema = z.object({
  rootPath: z.string(),
  name: z.string(),
  gitCommonDir: z.string(),
  worktreeCount: z.number(),
  deltaCount: z.number(),
  entityCount: z.number(),
});

export const catalogSnapshotSchema = z.object({
  harnesses: z.array(harnessDescriptorSchema).nullable().transform((v) => v ?? []),
  sources: z.array(sourceRootSchema).nullable().transform((v) => v ?? []),
  projects: z.array(projectSummarySchema).nullable().transform((v) => v ?? []),
  entities: z.array(entitySchema).nullable().transform((v) => v ?? []),
  edges: z.array(graphEdgeSchema).nullable().transform((v) => v ?? []),
  doctorSummary: doctorSummarySchema,
  jevStatus: jevStatusSchema,
  profiles: z.array(profileSchema).nullable().transform((v) => v ?? []),
  generatedAt: z.string(),
});
