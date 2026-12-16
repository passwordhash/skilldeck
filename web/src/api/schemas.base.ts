import { z } from "zod";

export const entityKindSchema = z.enum([
  "skill",
  "prompt",
  "agent",
  "context_doc",
]);

export const visibilityModeSchema = z.enum(["auto", "manual", "off"]);

export const policyScopeSchema = z.enum(["global", "project"]);

export const compatibilityStatusSchema = z.enum([
  "native",
  "convertible",
  "partial",
  "unsupported",
]);

export const edgeKindSchema = z.enum([
  "mandatory_invoke",
  "conditional_invoke",
  "spawns_agent",
  "handoff_partner",
  "references_file",
  "conflicts_with",
]);

export const edgeOriginSchema = z.enum(["ast", "jev"]);

export const edgeVerdictSchema = z.enum(["confirmed", "dismissed", "reset", ""]);

export const issueKindSchema = z.enum([
  "broken_dependency",
  "trigger_collision",
  "safety_manual_advice",
  "split_brain_drift",
  "broken_symlink",
  "missing_skill_md",
  "duplicate_mount",
  "name_mismatch",
  "nested_skill_pack",
]);

export const issueSeveritySchema = z.enum(["error", "warning", "info"]);

export const fixActionSchema = z.enum([
  "set_manual",
  "remove_broken_link",
  "relink_to_canonical",
  "dedup_mount",
  "enable_dependency",
]);

export const jevProviderSchema = z.enum(["openrouter", "typesafe", ""]);

export const markdownBlockSchema = z.object({
  id: z.string(),
  lineStart: z.number(),
  lineEnd: z.number(),
  heading: z.string(),
  text: z.string(),
});

export const worktreeDeltaSchema = z.object({
  worktreeName: z.string(),
  worktreePath: z.string(),
  relativePath: z.string(),
  status: z.enum(["added", "modified"]),
  contentSha256: z.string(),
  unifiedDiff: z.string(),
});

export const harnessDescriptorSchema = z.object({
  id: z.string(),
  displayName: z.string(),
  detectedInstalled: z.boolean(),
  globalRoot: z.string(),
  supportedKinds: z.array(entityKindSchema).nullable().transform((v) => v ?? []),
  supportedModes: z
    .record(z.string(), z.array(visibilityModeSchema))
    .nullable()
    .transform((v) => v ?? {}),
  supportsProjectScope: z.boolean(),
  convertibleKinds: z.array(entityKindSchema).nullable().transform((v) => v ?? []),
});

export const policyRuleSchema = z.object({
  entityId: z.string(),
  harnessId: z.string(),
  scope: policyScopeSchema,
  projectRoot: z.string(),
  desiredMode: visibilityModeSchema,
  updatedAt: z.string(),
});

export const compatibilityReportSchema = z.object({
  harnessId: z.string(),
  status: compatibilityStatusSchema,
  supportedFields: z.array(z.string()).nullable().transform((v) => v ?? []),
  unsupportedFields: z.array(z.string()).nullable().transform((v) => v ?? []),
  canProjectConvert: z.boolean(),
  notes: z.array(z.string()).nullable().transform((v) => v ?? []),
});
