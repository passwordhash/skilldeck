import type { FormEvent, JSX } from "react";
import { useState } from "react";
import type { JevProvider, JevSettingsIn, JevStatus } from "../../api/types";
import { JEV_PROVIDERS } from "../../config/workbench.config";
import { ModalDialog } from "../../shared/components/ModalDialog";
import { SegmentedControl } from "../../shared/components/SegmentedControl";
import type { SegmentedOption } from "../../shared/components/SegmentedControl";

interface JevSettingsModalProps {
  open: boolean;
  onClose: () => void;
  status: JevStatus | undefined;
  onSave: (payload: JevSettingsIn) => void;
  isSaving: boolean;
}

const PROVIDER_OPTIONS: SegmentedOption<JevProvider>[] = [
  { value: JEV_PROVIDERS.OPENROUTER, label: "OpenRouter" },
  { value: JEV_PROVIDERS.TYPESAFE, label: "TypeSafe" },
];

export function JevSettingsModal({
  open,
  onClose,
  status,
  onSave,
  isSaving,
}: JevSettingsModalProps): JSX.Element | null {
  const initialProvider: JevProvider =
    status?.provider === JEV_PROVIDERS.TYPESAFE
      ? JEV_PROVIDERS.TYPESAFE
      : JEV_PROVIDERS.OPENROUTER;

  const [provider, setProvider] = useState<JevProvider>(initialProvider);
  const [apiKey, setApiKey] = useState("");
  const [model, setModel] = useState(status?.model ?? "");
  const [baseUrl, setBaseUrl] = useState("");
  const [autoAnalyzeOnScan, setAutoAnalyzeOnScan] = useState(
    status?.autoAnalyzeOnScan ?? false,
  );

  const handleSubmit = (event: FormEvent<HTMLFormElement>): void => {
    event.preventDefault();
    onSave({
      provider,
      apiKey: apiKey.trim(),
      model: model.trim(),
      autoAnalyzeOnScan,
      baseUrl: baseUrl.trim(),
    });
    setApiKey("");
  };

  return (
    <ModalDialog open={open} title="Jev Semantic Analyzer Settings" onClose={onClose}>
      <form onSubmit={handleSubmit} className="space-y-3">
        <div>
          <span className="mb-1 block text-xs font-medium text-foreground">
            Provider
          </span>
          <SegmentedControl
            options={PROVIDER_OPTIONS}
            value={provider}
            onChange={setProvider}
            ariaLabel="Jev provider"
          />
        </div>

        <div>
          <label
            htmlFor="jev-api-key"
            className="block text-xs font-medium text-foreground"
          >
            API Key {status?.maskedKey ? `(${status.maskedKey})` : ""}
          </label>
          <input
            id="jev-api-key"
            type="password"
            value={apiKey}
            onChange={(e) => setApiKey(e.target.value)}
            placeholder="Leave blank to keep existing key"
            className="mt-1 min-h-9 w-full rounded-md border border-border bg-surface px-2.5 text-xs text-foreground"
          />
        </div>

        <div>
          <label
            htmlFor="jev-model"
            className="block text-xs font-medium text-foreground"
          >
            Model
          </label>
          <input
            id="jev-model"
            type="text"
            value={model}
            onChange={(e) => setModel(e.target.value)}
            placeholder="google/gemini-2.5-flash"
            className="mt-1 min-h-9 w-full rounded-md border border-border bg-surface px-2.5 text-xs text-foreground"
          />
        </div>

        <div>
          <label
            htmlFor="jev-base-url"
            className="block text-xs font-medium text-foreground"
          >
            Custom Base URL (optional)
          </label>
          <input
            id="jev-base-url"
            type="url"
            value={baseUrl}
            onChange={(e) => setBaseUrl(e.target.value)}
            placeholder="https://openrouter.ai/api/v1"
            className="mt-1 min-h-9 w-full rounded-md border border-border bg-surface px-2.5 text-xs text-foreground"
          />
        </div>

        <label className="flex min-h-9 items-center gap-2 text-xs text-foreground">
          <input
            type="checkbox"
            checked={autoAnalyzeOnScan}
            onChange={(e) => setAutoAnalyzeOnScan(e.target.checked)}
            className="h-4 w-4 rounded border-border"
          />
          <span>Auto-analyze unindexed entities on rescan</span>
        </label>

        <div className="flex justify-end gap-2 pt-2">
          <button
            type="button"
            onClick={onClose}
            className="min-h-9 rounded-md border border-border bg-surface px-3 text-xs font-medium text-foreground hover:bg-surface-hover"
          >
            Cancel
          </button>
          <button
            type="submit"
            disabled={isSaving}
            className="min-h-9 rounded-md bg-accent px-3 text-xs font-medium text-accent-foreground hover:opacity-90 disabled:opacity-50"
          >
            Save Settings
          </button>
        </div>
      </form>
    </ModalDialog>
  );
}
