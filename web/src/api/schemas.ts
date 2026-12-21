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
  sourceKindSchema,
  visibilityModeSchema,
  worktreeDeltaSchema,
  zArray,
} from "@/api/schemas.base";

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

export const frontmatterMetaSchema = z.object({
  name: z.string(),
  description: z.string(),
  argumentHint: z.string(),
  disableModelInvocation: z.boolean(),
  skills: zArray(z.string()),
  excludeTools: zArray(z.string()),
  allowImplicitInvocation: z.boolean().nullable(),
  compatibility: z
    .record(z.string(), z.unknown())
    .nullable()
    .transform((value) => value ?? {}),
  rawFields: z
    .record(z.string(), z.unknown())
    .nullable()
    .transform((value) => value ?? {}),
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
  frontmatter: frontmatterMetaSchema,
  blocks: zArray(markdownBlockSchema),
  worktreeDeltas: zArray(worktreeDeltaSchema),
  mounts: zArray(mountInstanceSchema),
  policies: zArray(policyRuleSchema),
  compatibility: z
    .record(z.string(), compatibilityReportSchema)
    .nullable()
    .transform((value) => value ?? {}),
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
  brokenInHarnesses: zArray(z.string()),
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
  suggestedActions: zArray(fixActionSchema),
});

export const doctorSummarySchema = z.object({
  totalCount: z.number(),
  errorCount: z.number(),
  warningCount: z.number(),
  infoCount: z.number(),
  issues: zArray(doctorIssueSchema),
});

export const jevStatusSchema = z.object({
  configured: z.boolean(),
  provider: jevProviderSchema,
  maskedKey: z.string(),
  model: z.string(),
  baseUrl: z.string(),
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
  entries: zArray(profileEntrySchema),
  createdAt: z.string(),
  updatedAt: z.string(),
});

export const sourceRootSchema = z.object({
  id: z.string(),
  kind: sourceKindSchema,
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
  harnesses: zArray(harnessDescriptorSchema),
  sources: zArray(sourceRootSchema),
  projects: zArray(projectSummarySchema),
  entities: zArray(entitySchema),
  edges: zArray(graphEdgeSchema),
  doctorSummary: doctorSummarySchema,
  jevStatus: jevStatusSchema,
  profiles: zArray(profileSchema),
  generatedAt: z.string(),
});
