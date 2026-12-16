import type {
  CompatibilityStatus,
  EdgeKind,
  EntityKind,
  FixAction,
  IssueKind,
  VisibilityMode,
} from "../api/types";

export const ENTITY_KIND_LABELS: Record<EntityKind, string> = {
  skill: "Skill",
  prompt: "Prompt",
  agent: "Agent",
  context_doc: "Context Doc",
};

export const VISIBILITY_MODE_LABELS: Record<VisibilityMode, string> = {
  auto: "AUTO",
  manual: "MANUAL",
  off: "OFF",
};

export const COMPATIBILITY_LABELS: Record<CompatibilityStatus, string> = {
  native: "Native",
  convertible: "Convertible",
  partial: "Partial",
  unsupported: "Unsupported",
};

export const EDGE_KIND_LABELS: Record<EdgeKind, string> = {
  mandatory_invoke: "Mandatory Invoke",
  conditional_invoke: "Conditional Invoke",
  spawns_agent: "Spawns Agent",
  handoff_partner: "Handoff Partner",
  references_file: "References File",
  conflicts_with: "Conflicts With",
};

export const FIX_ACTION_LABELS: Record<FixAction, string> = {
  set_manual: "Switch to MANUAL",
  remove_broken_link: "Remove Broken Link",
  relink_to_canonical: "Backup & Relink",
  dedup_mount: "Deduplicate Mount",
  enable_dependency: "Enable Dependency",
};

export const DOCTOR_GROUPS = {
  BROKEN_DEPS: "broken_deps",
  COLLISIONS: "collisions",
  DRIFT: "drift",
  FILESYSTEM: "filesystem",
} as const;

export type DoctorGroupKey = (typeof DOCTOR_GROUPS)[keyof typeof DOCTOR_GROUPS];

export const DOCTOR_GROUP_LABELS: Record<DoctorGroupKey, string> = {
  broken_deps: "Broken Dependencies",
  collisions: "Trigger Collisions & Safety Advice",
  drift: "Split-Brain Drift",
  filesystem: "Filesystem Anomalies",
};

export const ISSUE_KIND_TO_GROUP: Record<IssueKind, DoctorGroupKey> = {
  broken_dependency: DOCTOR_GROUPS.BROKEN_DEPS,
  trigger_collision: DOCTOR_GROUPS.COLLISIONS,
  safety_manual_advice: DOCTOR_GROUPS.COLLISIONS,
  split_brain_drift: DOCTOR_GROUPS.DRIFT,
  broken_symlink: DOCTOR_GROUPS.FILESYSTEM,
  missing_skill_md: DOCTOR_GROUPS.FILESYSTEM,
  duplicate_mount: DOCTOR_GROUPS.FILESYSTEM,
  name_mismatch: DOCTOR_GROUPS.FILESYSTEM,
  nested_skill_pack: DOCTOR_GROUPS.FILESYSTEM,
};
