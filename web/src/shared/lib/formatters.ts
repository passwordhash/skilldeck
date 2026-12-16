const integerFormatter = new Intl.NumberFormat("en-US", {
  maximumFractionDigits: 0,
});

const dateTimeFormatter = new Intl.DateTimeFormat("en-US", {
  month: "short",
  day: "2-digit",
  hour: "2-digit",
  minute: "2-digit",
  hour12: false,
});

export function formatCount(value: number): string {
  return integerFormatter.format(value);
}

export function formatTokens(tokens: number): string {
  return `${integerFormatter.format(tokens)} tok`;
}

export function formatProbability(probability: number): string {
  return probability.toFixed(2);
}

export function formatLineRange(start: number, end: number): string {
  if (start <= 0 && end <= 0) {
    return "L0";
  }
  if (end <= start) {
    return `L${String(start)}`;
  }
  return `L${String(start)}-${String(end)}`;
}

export function formatTimestamp(iso: string | null | undefined): string {
  if (!iso) {
    return "Never";
  }
  const parsed = new Date(iso);
  if (Number.isNaN(parsed.getTime())) {
    return iso;
  }
  return dateTimeFormatter.format(parsed);
}

export function buildEditorUri(editor: "zed" | "vscode", filePath: string): string {
  const normalized = filePath.startsWith("/") ? filePath : `/${filePath}`;
  if (editor === "zed") {
    return `zed://file${normalized}`;
  }
  return `vscode://file${normalized}`;
}
