package models

import (
	"fmt"
	"time"
)

type EntityKind string

const (
	EntityKindSkill      EntityKind = "skill"
	EntityKindPrompt     EntityKind = "prompt"
	EntityKindAgent      EntityKind = "agent"
	EntityKindContextDoc EntityKind = "context_doc"
)

func ParseEntityKind(raw string) (EntityKind, error) {
	switch EntityKind(raw) {
	case EntityKindSkill, EntityKindPrompt, EntityKindAgent, EntityKindContextDoc:
		return EntityKind(raw), nil
	default:
		return "", fmt.Errorf("ParseEntityKind: %w: %q", ErrInvalidInput, raw)
	}
}

type SourceKind string

const (
	SourceKindHarnessGlobal SourceKind = "harness_global"
	SourceKindSharedGlobal  SourceKind = "shared_global"
	SourceKindGitRepo       SourceKind = "git_repo"
	SourceKindProject       SourceKind = "project"
	SourceKindPackage       SourceKind = "package"
)

func ParseSourceKind(raw string) (SourceKind, error) {
	switch SourceKind(raw) {
	case SourceKindHarnessGlobal, SourceKindSharedGlobal, SourceKindGitRepo, SourceKindProject, SourceKindPackage:
		return SourceKind(raw), nil
	default:
		return "", fmt.Errorf("ParseSourceKind: %w: %q", ErrInvalidInput, raw)
	}
}

type SourceRoot struct {
	ID           string     `json:"id"`
	Kind         SourceKind `json:"kind"`
	RootPath     string     `json:"rootPath"`
	Label        string     `json:"label"`
	GitCommonDir string     `json:"gitCommonDir"`
	IsReadOnly   bool       `json:"isReadOnly"`
	Enabled      bool       `json:"enabled"`
}

type WorktreeDeltaStatus string

const (
	WorktreeDeltaAdded    WorktreeDeltaStatus = "added"
	WorktreeDeltaModified WorktreeDeltaStatus = "modified"
)

type WorktreeDelta struct {
	WorktreeName  string              `json:"worktreeName"`
	WorktreePath  string              `json:"worktreePath"`
	RelativePath  string              `json:"relativePath"`
	Status        WorktreeDeltaStatus `json:"status"`
	ContentSHA256 string              `json:"contentSha256"`
	UnifiedDiff   string              `json:"unifiedDiff"`
}

type MountInstance struct {
	ID            string         `json:"id"`
	EntityID      string         `json:"entityId"`
	CanonicalName string         `json:"canonicalName"`
	EntityKind    EntityKind     `json:"entityKind"`
	HarnessID     HarnessID      `json:"harnessId"`
	Scope         PolicyScope    `json:"scope"`
	ProjectRoot   string         `json:"projectRoot"`
	MountPath     string         `json:"mountPath"`
	RealPath      string         `json:"realPath"`
	IsSymlink     bool           `json:"isSymlink"`
	IsBroken      bool           `json:"isBroken"`
	IsBuiltin     bool           `json:"isBuiltin"`
	IsPlugin      bool           `json:"isPlugin"`
	DetectedMode  VisibilityMode `json:"detectedMode"`
	MountSHA256   string         `json:"mountSha256"`
}

type FrontmatterMeta struct {
	Name                    string         `json:"name"`
	Description             string         `json:"description"`
	ArgumentHint            string         `json:"argumentHint"`
	DisableModelInvocation  bool           `json:"disableModelInvocation"`
	Skills                  []string       `json:"skills"`
	ExcludeTools            []string       `json:"excludeTools"`
	AllowImplicitInvocation *bool          `json:"allowImplicitInvocation"`
	Compatibility           map[string]any `json:"compatibility"`
	RawFields               map[string]any `json:"rawFields"`
}

type Entity struct {
	ID                  string                            `json:"id"`
	Kind                EntityKind                        `json:"kind"`
	CanonicalName       string                            `json:"canonicalName"`
	DisplayName         string                            `json:"displayName"`
	CanonicalPath       string                            `json:"canonicalPath"`
	SourceID            string                            `json:"sourceId"`
	SourceLabel         string                            `json:"sourceLabel"`
	ProjectRoot         string                            `json:"projectRoot"`
	ContentSHA256       string                            `json:"contentSha256"`
	Description         string                            `json:"description"`
	Frontmatter         FrontmatterMeta                   `json:"frontmatter"`
	Blocks              []MarkdownBlock                   `json:"blocks"`
	WorktreeDeltas      []WorktreeDelta                   `json:"worktreeDeltas"`
	Mounts              []MountInstance                   `json:"mounts"`
	Policies            []PolicyRule                      `json:"policies"`
	Compatibility       map[HarnessID]CompatibilityReport `json:"compatibility"`
	BodyTokens          int                               `json:"bodyTokens"`
	DescTokens          int                               `json:"descTokens"`
	DomainTag           string                            `json:"domainTag"`
	ManualRecommendProb float64                           `json:"manualRecommendProb"`
	Activations30d      int                               `json:"activations30d"`
	LastActivatedAt     *time.Time                        `json:"lastActivatedAt"`
	IsBuiltin           bool                              `json:"isBuiltin"`
	HasDrift            bool                              `json:"hasDrift"`
	HasBrokenDeps       bool                              `json:"hasBrokenDeps"`
	UpdatedAt           time.Time                         `json:"updatedAt"`
}

type EntityContentDetail struct {
	EntityID       string          `json:"entityId"`
	CanonicalPath  string          `json:"canonicalPath"`
	RawContent     string          `json:"rawContent"`
	Blocks         []MarkdownBlock `json:"blocks"`
	DriftDiff      string          `json:"driftDiff"`
	WorktreeDeltas []WorktreeDelta `json:"worktreeDeltas"`
}

type ProjectSummary struct {
	RootPath      string `json:"rootPath"`
	Name          string `json:"name"`
	GitCommonDir  string `json:"gitCommonDir"`
	WorktreeCount int    `json:"worktreeCount"`
	DeltaCount    int    `json:"deltaCount"`
	EntityCount   int    `json:"entityCount"`
}
