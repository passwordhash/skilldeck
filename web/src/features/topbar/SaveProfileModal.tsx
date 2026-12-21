import type { FormEvent, JSX } from "react";
import { useState } from "react";
import { ModalDialog } from "@/shared/components/ModalDialog";

interface SaveProfileModalProps {
  open: boolean;
  onClose: () => void;
  onSave: (name: string, description: string) => void;
  isSaving: boolean;
  errorMessage: string | null;
}

export function SaveProfileModal({
  open,
  onClose,
  onSave,
  isSaving,
  errorMessage,
}: SaveProfileModalProps): JSX.Element | null {
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");

  const handleSubmit = (event: FormEvent<HTMLFormElement>): void => {
    event.preventDefault();
    const trimmed = name.trim();
    if (!trimmed) {
      return;
    }
    onSave(trimmed, description.trim());
  };

  return (
    <ModalDialog open={open} title="Save Profile Preset" onClose={onClose} isBusy={isSaving}>
      <form onSubmit={handleSubmit} className="space-y-3">
        {errorMessage && (
          <p
            role="alert"
            className="rounded border border-status-danger bg-status-danger-soft px-2.5 py-2 text-xs text-status-danger"
          >
            {errorMessage}
          </p>
        )}

        <div>
          <label htmlFor="profile-name" className="block text-xs font-medium text-foreground">
            Preset Name
          </label>
          <input
            id="profile-name"
            type="text"
            required
            value={name}
            onChange={(event) => setName(event.target.value)}
            placeholder="e.g. Focused Go Backend"
            className="mt-1 min-h-9 w-full rounded-md border border-border bg-surface px-2.5 text-xs text-foreground"
          />
        </div>

        <div>
          <label
            htmlFor="profile-description"
            className="block text-xs font-medium text-foreground"
          >
            Description
          </label>
          <textarea
            id="profile-description"
            rows={2}
            value={description}
            onChange={(event) => setDescription(event.target.value)}
            placeholder="Optional notes about this preset"
            className="mt-1 w-full rounded-md border border-border bg-surface p-2 text-xs text-foreground"
          />
        </div>

        <div className="flex justify-end gap-2 pt-2">
          <button
            type="button"
            disabled={isSaving}
            onClick={onClose}
            className="min-h-9 rounded-md border border-border bg-surface px-3 text-xs font-medium text-foreground hover:bg-surface-hover"
          >
            Cancel
          </button>
          <button
            type="submit"
            disabled={isSaving || !name.trim()}
            className="min-h-9 rounded-md bg-accent px-3 text-xs font-medium text-accent-foreground hover:opacity-90 disabled:opacity-50"
          >
            Save Preset
          </button>
        </div>
      </form>
    </ModalDialog>
  );
}
