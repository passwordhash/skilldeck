package models

import "time"

type ContextLayerKind string

const (
	ContextLayerGlobalInstructions  ContextLayerKind = "global_instructions"
	ContextLayerZoneInstructions    ContextLayerKind = "zone_instructions"
	ContextLayerProjectInstructions ContextLayerKind = "project_instructions"
	ContextLayerSubdirInstructions  ContextLayerKind = "subdir_instructions"
	ContextLayerAppendSystem        ContextLayerKind = "append_system"
)

type ContextStackLayer struct {
	Order    int              `json:"order"`
	Kind     ContextLayerKind `json:"kind"`
	Label    string           `json:"label"`
	FilePath string           `json:"filePath"`
	Tokens   int              `json:"tokens"`
	Exists   bool             `json:"exists"`
}

type EffectiveContextItem struct {
	EntityID       string         `json:"entityId"`
	CanonicalName  string         `json:"canonicalName"`
	Kind           EntityKind     `json:"kind"`
	EffectiveMode  VisibilityMode `json:"effectiveMode"`
	SourcePath     string         `json:"sourcePath"`
	ShadowedByPath string         `json:"shadowedByPath"`
	IsShadowed     bool           `json:"isShadowed"`
	DescTokens     int            `json:"descTokens"`
	BodyTokens     int            `json:"bodyTokens"`
	Activations30d int            `json:"activations30d"`
}

type ContextPreview struct {
	HarnessID          HarnessID              `json:"harnessId"`
	ProjectRoot        string                 `json:"projectRoot"`
	Layers             []ContextStackLayer    `json:"layers"`
	AutoItems          []EffectiveContextItem `json:"autoItems"`
	ManualItems        []EffectiveContextItem `json:"manualItems"`
	ShadowedItems      []EffectiveContextItem `json:"shadowedItems"`
	OffItems           []EffectiveContextItem `json:"offItems"`
	DeadWeightItems    []EffectiveContextItem `json:"deadWeightItems"`
	InstructionTokens  int                    `json:"instructionTokens"`
	AutoSkillTokens    int                    `json:"autoSkillTokens"`
	TotalStartupTokens int                    `json:"totalStartupTokens"`
	NameConflicts      []string               `json:"nameConflicts"`
}

type SessionActivation struct {
	EntitySlug  string     `json:"entitySlug"`
	EntityPath  string     `json:"entityPath"`
	EntityKind  EntityKind `json:"entityKind"`
	HarnessID   HarnessID  `json:"harnessId"`
	ProjectHint string     `json:"projectHint"`
	SessionFile string     `json:"sessionFile"`
	ActivatedAt time.Time  `json:"activatedAt"`
	Explicit    bool       `json:"explicit"`
}

type SessionFileRecord struct {
	FilePath    string              `json:"filePath"`
	HarnessID   HarnessID           `json:"harnessId"`
	MtimeUnix   int64               `json:"mtimeUnix"`
	SizeBytes   int64               `json:"sizeBytes"`
	ProjectHint string              `json:"projectHint"`
	Activations []SessionActivation `json:"activations"`
}

type SessionUsageStat struct {
	EntityID        string            `json:"entityId"`
	CanonicalName   string            `json:"canonicalName"`
	TotalRuns30d    int               `json:"totalRuns30d"`
	RunsByHarness   map[HarnessID]int `json:"runsByHarness"`
	LastActivatedAt *time.Time        `json:"lastActivatedAt"`
}
