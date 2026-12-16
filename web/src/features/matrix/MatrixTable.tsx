import type { JSX } from "react";
import type { Entity, HarnessDescriptor, VisibilityMode } from "@/api/types";
import { MatrixCard } from "@/features/matrix/MatrixCard";
import { MatrixRow } from "@/features/matrix/MatrixRow";

interface MatrixTableProps {
  entities: Entity[];
  harnesses: HarnessDescriptor[];
  projectRoot: string;
  selectedIds: Set<string>;
  onToggleSelect: (entityId: string) => void;
  onSelectEntity: (entityId: string) => void;
  onModeChange: (
    entity: Entity,
    harness: HarnessDescriptor,
    mode: VisibilityMode,
  ) => void;
  isUpdating: boolean;
}

export function MatrixTable({
  entities,
  harnesses,
  projectRoot,
  selectedIds,
  onToggleSelect,
  onSelectEntity,
  onModeChange,
  isUpdating,
}: MatrixTableProps): JSX.Element {
  return (
    <div>
      <div className="space-y-2 md:hidden">
        {entities.map((entity) => (
          <MatrixCard
            key={entity.id}
            entity={entity}
            harnesses={harnesses}
            projectRoot={projectRoot}
            selected={selectedIds.has(entity.id)}
            onToggleSelect={onToggleSelect}
            onSelectEntity={onSelectEntity}
            onModeChange={onModeChange}
            isUpdating={isUpdating}
          />
        ))}
      </div>

      <div className="hidden overflow-x-auto rounded-md border border-border md:block">
        <table className="w-full border-collapse text-xs">
          <thead className="border-b border-border bg-surface-muted text-foreground-muted">
            <tr>
              <th className="w-10 px-3 py-2 text-start" />
              <th className="px-3 py-2 text-start font-medium">Entity</th>
              {harnesses.map((harness) => (
                <th key={harness.id} className="px-3 py-2 text-start font-medium">
                  {harness.displayName}
                </th>
              ))}
              <th className="px-3 py-2 text-end font-medium">Desc Tokens</th>
              <th className="px-3 py-2 text-end font-medium">30d Runs</th>
            </tr>
          </thead>
          <tbody>
            {entities.map((entity) => (
              <MatrixRow
                key={entity.id}
                entity={entity}
                harnesses={harnesses}
                projectRoot={projectRoot}
                selected={selectedIds.has(entity.id)}
                onToggleSelect={onToggleSelect}
                onSelectEntity={onSelectEntity}
                onModeChange={onModeChange}
                isUpdating={isUpdating}
              />
            ))}
          </tbody>
        </table>
      </div>
    </div>
  );
}
