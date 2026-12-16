import type {
  Entity,
  HarnessDescriptor,
  PolicyScope,
  VisibilityMode,
} from "../../api/types";
import { POLICY_SCOPES, VISIBILITY_MODES } from "../../config/workbench.config";

export function getSupportedModes(
  harness: HarnessDescriptor,
  entityKind: Entity["kind"],
): VisibilityMode[] {
  const modes = harness.supportedModes[entityKind];
  if (modes && modes.length > 0) {
    return modes;
  }
  return [VISIBILITY_MODES.AUTO, VISIBILITY_MODES.MANUAL, VISIBILITY_MODES.OFF];
}

export function resolveEffectiveMode(
  entity: Entity,
  harnessId: string,
  projectRoot: string,
): VisibilityMode {
  if (projectRoot) {
    const projectPolicy = entity.policies.find(
      (p) =>
        p.harnessId === harnessId &&
        p.scope === POLICY_SCOPES.PROJECT &&
        p.projectRoot === projectRoot,
    );
    if (projectPolicy) {
      return projectPolicy.desiredMode;
    }
  }

  const globalPolicy = entity.policies.find(
    (p) => p.harnessId === harnessId && p.scope === POLICY_SCOPES.GLOBAL,
  );
  if (globalPolicy) {
    return globalPolicy.desiredMode;
  }

  const mount = entity.mounts.find((m) => m.harnessId === harnessId);
  if (mount) {
    return mount.detectedMode;
  }

  return VISIBILITY_MODES.OFF;
}

export function resolvePolicyScope(
  harness: HarnessDescriptor,
  projectRoot: string,
): PolicyScope {
  if (projectRoot && harness.supportsProjectScope) {
    return POLICY_SCOPES.PROJECT;
  }
  return POLICY_SCOPES.GLOBAL;
}

export function collectDomainTags(entities: Entity[]): string[] {
  const tags = new Set<string>();
  for (const entity of entities) {
    if (entity.domainTag) {
      tags.add(entity.domainTag);
    }
  }
  return Array.from(tags).sort();
}
