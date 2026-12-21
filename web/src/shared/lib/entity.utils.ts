import type {
  Entity,
  HarnessDescriptor,
  PolicyScope,
  VisibilityMode,
} from "@/api/types";
import { POLICY_SCOPES, VISIBILITY_MODES } from "@/config/workbench.config";

export function getSupportedModes(
  harness: HarnessDescriptor,
  entityKind: Entity["kind"],
): VisibilityMode[] {
  const isSupported =
    harness.supportedKinds.includes(entityKind) ||
    harness.convertibleKinds.includes(entityKind);
  if (!isSupported) {
    return [];
  }
  return harness.supportedModes[entityKind] ?? [];
}

export function resolveEffectiveMode(
  entity: Entity,
  harnessId: string,
  projectRoot: string,
): VisibilityMode {
  if (projectRoot !== "") {
    const projectPolicy = entity.policies.find(
      (policy) =>
        policy.harnessId === harnessId &&
        policy.scope === POLICY_SCOPES.PROJECT &&
        policy.projectRoot === projectRoot,
    );
    if (projectPolicy) {
      return projectPolicy.desiredMode;
    }
  }

  const globalPolicy = entity.policies.find(
    (policy) =>
      policy.harnessId === harnessId && policy.scope === POLICY_SCOPES.GLOBAL,
  );
  if (globalPolicy) {
    return globalPolicy.desiredMode;
  }

  if (projectRoot !== "") {
    const projectMount = entity.mounts.find(
      (mount) =>
        mount.harnessId === harnessId &&
        mount.scope === POLICY_SCOPES.PROJECT &&
        mount.projectRoot === projectRoot &&
        !mount.isBroken,
    );
    if (projectMount) {
      return projectMount.detectedMode;
    }
  }

  const globalMount = entity.mounts.find(
    (mount) =>
      mount.harnessId === harnessId &&
      mount.scope === POLICY_SCOPES.GLOBAL &&
      !mount.isBroken,
  );
  if (globalMount) {
    return globalMount.detectedMode;
  }

  return VISIBILITY_MODES.OFF;
}

export interface PolicyTarget {
  scope: PolicyScope;
  projectRoot: string;
}

export function resolvePolicyTarget(
  harness: HarnessDescriptor,
  projectRoot: string,
): PolicyTarget {
  if (projectRoot && harness.supportsProjectScope) {
    return { scope: POLICY_SCOPES.PROJECT, projectRoot };
  }
  return { scope: POLICY_SCOPES.GLOBAL, projectRoot: "" };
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
