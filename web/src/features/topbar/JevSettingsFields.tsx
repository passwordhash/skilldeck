import type { JSX } from "react";
import type { JevProvider } from "@/api/types";
import { JEV_PROVIDERS } from "@/config/workbench.config";
import { SegmentedControl } from "@/shared/components/SegmentedControl";
import type { SegmentedOption } from "@/shared/components/SegmentedControl";

interface JevSettingsFieldsProps {
  provider: JevProvider;
  onProviderChange: (provider: JevProvider) => void;
  apiKey: string;
  onApiKeyChange: (value: string) => void;
  maskedKey: string;
  model: string;
  onModelChange: (value: string) => void;
  baseUrl: string;
  onBaseUrlChange: (value: string) => void;
  autoAnalyzeOnScan: boolean;
  onAutoAnalyzeChange: (value: boolean) => void;
}

const PROVIDER_OPTIONS: SegmentedOption<JevProvider>[] = [
  { value: JEV_PROVIDERS.OPENROUTER, label: "OpenRouter" },
  { value: JEV_PROVIDERS.TYPESAFE, label: "TypeSafe" },
];

export function JevSettingsFields({
  provider,
  onProviderChange,
  apiKey,
  onApiKeyChange,
  maskedKey,
  model,
  onModelChange,
  baseUrl,
  onBaseUrlChange,
  autoAnalyzeOnScan,
  onAutoAnalyzeChange,
}: JevSettingsFieldsProps): JSX.Element {
  return (
    <div className="space-y-3">
      <div>
        <span className="mb-1 block text-xs font-medium text-foreground">Provider</span>
        <SegmentedControl
          options={PROVIDER_OPTIONS}
          value={provider}
          onChange={onProviderChange}
          ariaLabel="Jev provider"
        />
      </div>

      <div>
        <label htmlFor="jev-api-key" className="block text-xs font-medium text-foreground">
          API Key {maskedKey ? `(${maskedKey})` : ""}
        </label>
        <input
          id="jev-api-key"
          type="password"
          value={apiKey}
          onChange={(event) => onApiKeyChange(event.target.value)}
          placeholder="Leave blank to keep existing key"
          className="mt-1 min-h-9 w-full rounded-md border border-border bg-surface px-2.5 text-xs text-foreground"
        />
      </div>

      <div>
        <label htmlFor="jev-model" className="block text-xs font-medium text-foreground">
          Model
        </label>
        <input
          id="jev-model"
          type="text"
          value={model}
          onChange={(event) => onModelChange(event.target.value)}
          className="mt-1 min-h-9 w-full rounded-md border border-border bg-surface px-2.5 text-xs text-foreground"
        />
      </div>

      <div>
        <label htmlFor="jev-base-url" className="block text-xs font-medium text-foreground">
          Custom Base URL (optional)
        </label>
        <input
          id="jev-base-url"
          type="url"
          value={baseUrl}
          onChange={(event) => onBaseUrlChange(event.target.value)}
          aria-describedby="jev-base-url-hint"
          className="mt-1 min-h-9 w-full rounded-md border border-border bg-surface px-2.5 text-xs text-foreground"
        />
        <p id="jev-base-url-hint" className="mt-1 text-[11px] text-foreground-muted">
          Leave empty for default
        </p>
      </div>

      <label className="flex min-h-9 items-center gap-2 text-xs text-foreground">
        <input
          type="checkbox"
          checked={autoAnalyzeOnScan}
          onChange={(event) => onAutoAnalyzeChange(event.target.checked)}
          className="h-4 w-4 rounded border-border"
        />
        <span>Auto-analyze unindexed entities on rescan</span>
      </label>
    </div>
  );
}
