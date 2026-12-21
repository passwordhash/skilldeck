import type { z } from "zod";
import type {
  compatibilityReportSchema,
  compatibilityStatusSchema,
  contextLayerKindSchema,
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
} from "@/api/schemas.base";
import type {
  catalogSnapshotSchema,
  doctorIssueSchema,
  doctorSummarySchema,
  entitySchema,
  frontmatterMetaSchema,
  graphEdgeSchema,
  jevStatusSchema,
  mountInstanceSchema,
  profileEntrySchema,
  profileSchema,
  projectSummarySchema,
  sourceRootSchema,
} from "@/api/schemas";
import type {
  backupRecordSchema,
  bulkPolicyOutSchema,
  contextPreviewSchema,
  contextStackLayerSchema,
  edgeOverrideSchema,
  effectiveContextItemSchema,
  entityContentDetailSchema,
  jevAnalysisSummarySchema,
  restoreBackupOutSchema,
  setPolicyOutSchema,
} from "@/api/schemas.endpoints";

export type EntityKind = z.infer<typeof entityKindSchema>;
export type SourceKind = z.infer<typeof sourceKindSchema>;
export type ContextLayerKind = z.infer<typeof contextLayerKindSchema>;
export type VisibilityMode = z.infer<typeof visibilityModeSchema>;
export type PolicyScope = z.infer<typeof policyScopeSchema>;
export type CompatibilityStatus = z.infer<typeof compatibilityStatusSchema>;
export type EdgeKind = z.infer<typeof edgeKindSchema>;
export type EdgeOrigin = z.infer<typeof edgeOriginSchema>;
export type EdgeVerdict = z.infer<typeof edgeVerdictSchema>;
export type IssueKind = z.infer<typeof issueKindSchema>;
export type IssueSeverity = z.infer<typeof issueSeveritySchema>;
export type FixAction = z.infer<typeof fixActionSchema>;
export type JevProvider = z.infer<typeof jevProviderSchema>;

export type MarkdownBlock = z.infer<typeof markdownBlockSchema>;
export type WorktreeDelta = z.infer<typeof worktreeDeltaSchema>;
export type HarnessDescriptor = z.infer<typeof harnessDescriptorSchema>;
export type PolicyRule = z.infer<typeof policyRuleSchema>;
export type CompatibilityReport = z.infer<typeof compatibilityReportSchema>;
export type MountInstance = z.infer<typeof mountInstanceSchema>;
export type FrontmatterMeta = z.infer<typeof frontmatterMetaSchema>;
export type Entity = z.infer<typeof entitySchema>;
export type GraphEdge = z.infer<typeof graphEdgeSchema>;
export type DoctorIssue = z.infer<typeof doctorIssueSchema>;
export type DoctorSummary = z.infer<typeof doctorSummarySchema>;
export type JevStatus = z.infer<typeof jevStatusSchema>;
export type ProfileEntry = z.infer<typeof profileEntrySchema>;
export type Profile = z.infer<typeof profileSchema>;
export type SourceRoot = z.infer<typeof sourceRootSchema>;
export type ProjectSummary = z.infer<typeof projectSummarySchema>;
export type CatalogSnapshot = z.infer<typeof catalogSnapshotSchema>;
export type EntityContentDetail = z.infer<typeof entityContentDetailSchema>;
export type SetPolicyOut = z.infer<typeof setPolicyOutSchema>;
export type BulkPolicyOut = z.infer<typeof bulkPolicyOutSchema>;
export type ContextStackLayer = z.infer<typeof contextStackLayerSchema>;
export type EffectiveContextItem = z.infer<typeof effectiveContextItemSchema>;
export type ContextPreview = z.infer<typeof contextPreviewSchema>;
export type JevAnalysisSummary = z.infer<typeof jevAnalysisSummarySchema>;
export type EdgeOverride = z.infer<typeof edgeOverrideSchema>;
export type EdgeOverrideVerdict = Exclude<EdgeVerdict, "">;
export type BackupRecord = z.infer<typeof backupRecordSchema>;
export type RestoreBackupOut = z.infer<typeof restoreBackupOutSchema>;

export interface SetPolicyIn {
  entityId: string;
  harnessId: string;
  scope: PolicyScope;
  projectRoot: string;
  mode: VisibilityMode;
}

export interface CreateProfileIn {
  name: string;
  description: string;
  projectRoot: string;
}

export interface EdgeOverrideIn {
  fromEntityId: string;
  targetSlug: string;
  edgeKind: EdgeKind;
  verdict: EdgeOverrideVerdict;
}

export interface JevSettingsIn {
  provider: JevProvider;
  apiKey: string;
  model: string;
  autoAnalyzeOnScan: boolean;
  baseUrl: string;
}

export interface DoctorFixIn {
  issueId: string;
  action: FixAction;
}
