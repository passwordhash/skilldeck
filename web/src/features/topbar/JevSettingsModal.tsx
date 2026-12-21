import type { FormEvent, JSX } from "react";
import { useState } from "react";
import type { JevProvider, JevSettingsIn, JevStatus } from "@/api/types";
import { JEV_PROVIDER_DEFAULTS, JEV_PROVIDERS } from "@/config/workbench.config";
import { JevSettingsFields } from "@/features/topbar/JevSettingsFields";
import { ModalDialog } from "@/shared/components/ModalDialog";

interface JevSettingsModalProps {
  open: boolean;
  onClose: () => void;
  status: JevStatus;
  onSave: (payload: JevSettingsIn) => void;
  isSaving: boolean;
  errorMessage: string | null;
}

function getProviderDefaults(candidate: JevProvider): { model: string; baseUrl: string } {
  return candidate === JEV_PROVIDERS.TYPESAFE
    ? JEV_PROVIDER_DEFAULTS.typesafe
    : JEV_PROVIDER_DEFAULTS.openrouter;
}

export function JevSettingsModal({
  open,
  onClose,
  status,
  onSave,
  isSaving,
  errorMessage,
}: JevSettingsModalProps): JSX.Element | null {
  const initialProvider: JevProvider =
    status?.provider === JEV_PROVIDERS.TYPESAFE
      ? JEV_PROVIDERS.TYPESAFE
      : JEV_PROVIDERS.OPENROUTER;

  const [provider, setProvider] = useState<JevProvider>(initialProvider);
  const [apiKey, setApiKey] = useState("");
  const [model, setModel] = useState(status?.model ?? "");
  const [baseUrl, setBaseUrl] = useState(status.baseUrl);
  const [autoAnalyzeOnScan, setAutoAnalyzeOnScan] = useState(
    status?.autoAnalyzeOnScan ?? false,
  );

  const handleProviderChange = (nextProvider: JevProvider): void => {
    const previousDefaults = getProviderDefaults(provider);
    const nextDefaults = getProviderDefaults(nextProvider);
    setProvider(nextProvider);
    if (model.trim() === "" || model.trim() === previousDefaults.model) {
      setModel(nextDefaults.model);
    }
    if (baseUrl.trim() === "" || baseUrl.trim() === previousDefaults.baseUrl) {
      setBaseUrl(nextDefaults.baseUrl);
    }
  };

  const handleApiKeyChange = (nextKey: string): void => {
    setApiKey(nextKey);
    if (nextKey.trim().startsWith("apikey_") && provider !== JEV_PROVIDERS.TYPESAFE) {
      handleProviderChange(JEV_PROVIDERS.TYPESAFE);
    }
  };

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
    <ModalDialog open={open} title="Jev Semantic Analyzer Settings" onClose={onClose} isBusy={isSaving}>
      <form onSubmit={handleSubmit} className="space-y-3">
        {errorMessage && (
          <p
            role="alert"
            className="rounded border border-status-danger bg-status-danger-soft px-2.5 py-2 text-xs text-status-danger"
          >
            {errorMessage}
          </p>
        )}

        <JevSettingsFields
          provider={provider}
          onProviderChange={handleProviderChange}
          apiKey={apiKey}
          onApiKeyChange={handleApiKeyChange}
          maskedKey={status.maskedKey}
          model={model}
          onModelChange={setModel}
          baseUrl={baseUrl}
          onBaseUrlChange={setBaseUrl}
          autoAnalyzeOnScan={autoAnalyzeOnScan}
          onAutoAnalyzeChange={setAutoAnalyzeOnScan}
        />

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
