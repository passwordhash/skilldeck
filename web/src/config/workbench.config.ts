export const WORKBENCH_TABS = {
  GRAPH: "graph",
  MATRIX: "matrix",
  CONTEXT: "context",
  DOCTOR: "doctor",
} as const;

export type WorkbenchTab = (typeof WORKBENCH_TABS)[keyof typeof WORKBENCH_TABS];

export const VISIBILITY_MODES = {
  AUTO: "auto",
  MANUAL: "manual",
  OFF: "off",
} as const;

export const ENTITY_KINDS = {
  SKILL: "skill",
  PROMPT: "prompt",
  AGENT: "agent",
  CONTEXT_DOC: "context_doc",
} as const;

export const GRAPH_ENTITY_KINDS = [
  ENTITY_KINDS.SKILL,
  ENTITY_KINDS.PROMPT,
  ENTITY_KINDS.AGENT,
  ENTITY_KINDS.CONTEXT_DOC,
] as const;

export const MATRIX_KIND_FILTERS = {
  ALL: "all",
  SKILL: "skill",
  PROMPT: "prompt",
  AGENT: "agent",
} as const;

export type MatrixKindFilter =
  (typeof MATRIX_KIND_FILTERS)[keyof typeof MATRIX_KIND_FILTERS];

export const POLICY_SCOPES = {
  GLOBAL: "global",
  PROJECT: "project",
} as const;

export const EDGE_KINDS = {
  MANDATORY_INVOKE: "mandatory_invoke",
  CONDITIONAL_INVOKE: "conditional_invoke",
  SPAWNS_AGENT: "spawns_agent",
  HANDOFF_PARTNER: "handoff_partner",
  REFERENCES_FILE: "references_file",
  CONFLICTS_WITH: "conflicts_with",
} as const;

export const EDGE_ORIGINS = {
  AST: "ast",
  JEV: "jev",
} as const;

export const EDGE_VERDICTS = {
  CONFIRMED: "confirmed",
  DISMISSED: "dismissed",
  RESET: "reset",
} as const;

export const JEV_PROVIDERS = {
  OPENROUTER: "openrouter",
  TYPESAFE: "typesafe",
} as const;

export const JEV_PROVIDER_DEFAULTS = {
  openrouter: {
    model: "typesafe/jev-latest",
    baseUrl: "https://openrouter.ai/api/alpha/decisions",
  },
  typesafe: {
    model: "jev-latest",
    baseUrl: "https://api.typesafe.ai/v1/systemone",
  },
} as const;

export const CONTEXT_SECTIONS = {
  AUTO: "auto",
  MANUAL: "manual",
  SHADOWED: "shadowed",
  OFF: "off",
} as const;

export type ContextSection =
  (typeof CONTEXT_SECTIONS)[keyof typeof CONTEXT_SECTIONS];

export const THEME_MODES = {
  LIGHT: "light",
  DARK: "dark",
} as const;

export type ThemeMode = (typeof THEME_MODES)[keyof typeof THEME_MODES];

export const DEBOUNCE_MS = 300;
export const DEFAULT_JEV_THRESHOLD = 0.7;
export const MIN_JEV_THRESHOLD = 0.5;
export const MAX_JEV_THRESHOLD = 0.95;
export const GLOBAL_PROJECT_VALUE = "";
export const ALL_FILTER_VALUE = "__all__";
export const THEME_STORAGE_KEY = "skilldeck-theme";
export const LIVE_POLL_MS = 3000;

export const API_ERROR_CODES = {
  JEV_NOT_CONFIGURED: "jev_not_configured",
} as const;
