import { useState } from "react";
import type { JSX } from "react";
import { BookmarkPlus, Trash2 } from "lucide-react";
import type { Profile } from "@/api/types";

interface PresetControlsProps {
  profiles: Profile[];
  onApplyProfile: (profileId: string) => void;
  onDeleteProfile: (profileId: string) => void;
  onOpenSaveProfile: () => void;
  isBusy: boolean;
}

export function PresetControls({
  profiles,
  onApplyProfile,
  onDeleteProfile,
  onOpenSaveProfile,
  isBusy,
}: PresetControlsProps): JSX.Element {
  const [selectedId, setSelectedId] = useState("");
  const [confirmDeleteId, setConfirmDeleteId] = useState<string | null>(null);
  const activeId = profiles.some((profile) => profile.id === selectedId)
    ? selectedId
    : "";

  return (
    <div className="flex items-center gap-1.5">
      <select
        aria-label="Select profile preset"
        value={activeId}
        onChange={(event) => {
          setConfirmDeleteId(null);
          setSelectedId(event.target.value);
        }}
        className="min-h-9 rounded-md border border-border bg-surface px-2.5 text-xs text-foreground"
      >
        <option value="">Presets ({String(profiles.length)})</option>
        {profiles.map((profile) => (
          <option key={profile.id} value={profile.id}>
            {profile.name}
          </option>
        ))}
      </select>

      {activeId && (
        <>
          <button
            type="button"
            disabled={isBusy}
            onClick={() => {
              setConfirmDeleteId(null);
              onApplyProfile(activeId);
            }}
            className="min-h-9 rounded-md border border-border bg-surface px-2.5 text-xs font-medium text-foreground hover:bg-surface-hover disabled:opacity-50"
          >
            Apply
          </button>
          {confirmDeleteId === activeId ? (
              <button
                type="button"
                disabled={isBusy}
                onClick={() => {
                  onDeleteProfile(activeId);
                  setConfirmDeleteId(null);
                  setSelectedId("");
                }}
                aria-label="Confirm delete preset"
                className="min-h-9 rounded-md border border-status-danger bg-status-danger-soft px-2.5 text-xs font-medium text-status-danger disabled:opacity-50"
              >
                Confirm delete
              </button>
            ) : (
              <button
                type="button"
                disabled={isBusy}
                onClick={() => setConfirmDeleteId(activeId)}
                aria-label="Delete selected preset"
                className="inline-flex min-h-9 min-w-9 items-center justify-center rounded-md border border-border bg-surface text-status-danger hover:bg-status-danger-soft disabled:opacity-50"
              >
                <Trash2 className="h-3.5 w-3.5" />
              </button>
            )}
        </>
      )}

      <button
        type="button"
        onClick={onOpenSaveProfile}
        aria-label="Save preset"
        className="inline-flex min-h-9 items-center gap-1.5 rounded-md border border-border bg-surface px-2.5 text-xs font-medium text-foreground hover:bg-surface-hover"
      >
        <BookmarkPlus className="h-3.5 w-3.5" />
        <span className="hidden sm:inline">Save Preset</span>
      </button>
    </div>
  );
}
