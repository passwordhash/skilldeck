package models

import (
	"fmt"
	"time"
)

type IssueKind string

const (
	IssueBrokenDependency   IssueKind = "broken_dependency"
	IssueTriggerCollision   IssueKind = "trigger_collision"
	IssueSafetyManualAdvice IssueKind = "safety_manual_advice"
	IssueSplitBrainDrift    IssueKind = "split_brain_drift"
	IssueBrokenSymlink      IssueKind = "broken_symlink"
	IssueMissingSkillMD     IssueKind = "missing_skill_md"
	IssueDuplicateMount     IssueKind = "duplicate_mount"
	IssueNameMismatch       IssueKind = "name_mismatch"
	IssueNestedSkillPack    IssueKind = "nested_skill_pack"
	IssuePreRestoreBackup   IssueKind = "pre_restore_backup"
)

type IssueSeverity string

const (
	IssueSeverityError   IssueSeverity = "error"
	IssueSeverityWarning IssueSeverity = "warning"
	IssueSeverityInfo    IssueSeverity = "info"
)

type FixAction string

const (
	FixActionSetManual         FixAction = "set_manual"
	FixActionRemoveBrokenLink  FixAction = "remove_broken_link"
	FixActionRelinkToCanonical FixAction = "relink_to_canonical"
	FixActionDedupMount        FixAction = "dedup_mount"
	FixActionEnableDependency  FixAction = "enable_dependency"
)

func ParseFixAction(raw string) (FixAction, error) {
	switch FixAction(raw) {
	case FixActionSetManual,
		FixActionRemoveBrokenLink,
		FixActionRelinkToCanonical,
		FixActionDedupMount,
		FixActionEnableDependency:
		return FixAction(raw), nil
	default:
		return "", fmt.Errorf("ParseFixAction: %w: %q", ErrInvalidInput, raw)
	}
}

type DoctorIssue struct {
	ID               string        `json:"id"`
	Kind             IssueKind     `json:"kind"`
	Severity         IssueSeverity `json:"severity"`
	Title            string        `json:"title"`
	Detail           string        `json:"detail"`
	EntityID         string        `json:"entityId"`
	EntityName       string        `json:"entityName"`
	DependencyName   string        `json:"dependencyName"`
	HarnessID        HarnessID     `json:"harnessId"`
	TargetPath       string        `json:"targetPath"`
	CanonicalPath    string        `json:"canonicalPath"`
	UnifiedDiff      string        `json:"unifiedDiff"`
	SuggestedActions []FixAction   `json:"suggestedActions"`
}

type DoctorSummary struct {
	TotalCount   int           `json:"totalCount"`
	ErrorCount   int           `json:"errorCount"`
	WarningCount int           `json:"warningCount"`
	InfoCount    int           `json:"infoCount"`
	Issues       []DoctorIssue `json:"issues"`
}

type BackupRecord struct {
	ID           string            `json:"id"`
	IssueKind    IssueKind         `json:"issueKind"`
	Summary      string            `json:"summary"`
	OriginalPath string            `json:"originalPath"`
	BackupDir    string            `json:"backupDir"`
	RestoreMeta  map[string]string `json:"restoreMeta"`
	CreatedAt    time.Time         `json:"createdAt"`
	RestoredAt   *time.Time        `json:"restoredAt"`
}
