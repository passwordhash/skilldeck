import { z } from "zod";

export function zArray<T extends z.ZodTypeAny>(
  item: T,
): z.ZodEffects<z.ZodArray<T>, z.output<T>[], unknown> {
  return z.preprocess((value) => (value == null ? [] : value), z.array(item));
}

export const entityKindSchema = z.enum([
  "skill",
  "prompt",
  "agent",
  "context_doc",
]);

export const sourceKindSchema = z.enum([
  "harness_global",
  "shared_global",
  "git_repo",
  "project",
  "package",
]);

export const contextLayerKindSchema = z.enum([
  "global_instructions",
  "zone_instructions",
  "project_instructions",
  "subdir_instructions",
  "append_system",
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
  supportedKinds: zArray(entityKindSchema),
  supportedModes: z
    .record(z.string(), zArray(visibilityModeSchema))
    .nullable()
    .transform((value) => value ?? {}),
  supportsProjectScope: z.boolean(),
  convertibleKinds: zArray(entityKindSchema),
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
  supportedFields: zArray(z.string()),
  unsupportedFields: zArray(z.string()),
  canProjectConvert: z.boolean(),
  notes: zArray(z.string()),
});
