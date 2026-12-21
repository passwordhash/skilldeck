package models

import (
	"fmt"
	"time"
)

type HarnessID string

const (
	HarnessPi          HarnessID = "pi"
	HarnessCodex       HarnessID = "codex"
	HarnessAntigravity HarnessID = "antigravity"
)

type VisibilityMode string

const (
	VisibilityModeAuto   VisibilityMode = "auto"
	VisibilityModeManual VisibilityMode = "manual"
	VisibilityModeOff    VisibilityMode = "off"
)

func ParseVisibilityMode(raw string) (VisibilityMode, error) {
	switch VisibilityMode(raw) {
	case VisibilityModeAuto, VisibilityModeManual, VisibilityModeOff:
		return VisibilityMode(raw), nil
	default:
		return "", fmt.Errorf("ParseVisibilityMode: %w: %q", ErrInvalidInput, raw)
	}
}

type PolicyScope string

const (
	PolicyScopeGlobal  PolicyScope = "global"
	PolicyScopeProject PolicyScope = "project"
)

func ParsePolicyScope(raw string) (PolicyScope, error) {
	switch PolicyScope(raw) {
	case PolicyScopeGlobal, PolicyScopeProject:
		return PolicyScope(raw), nil
	default:
		return "", fmt.Errorf("ParsePolicyScope: %w: %q", ErrInvalidInput, raw)
	}
}

type HarnessDescriptor struct {
	ID                   HarnessID                       `json:"id"`
	DisplayName          string                          `json:"displayName"`
	DetectedInstalled    bool                            `json:"detectedInstalled"`
	GlobalRoot           string                          `json:"globalRoot"`
	SupportedKinds       []EntityKind                    `json:"supportedKinds"`
	SupportedModes       map[EntityKind][]VisibilityMode `json:"supportedModes"`
	SupportsProjectScope bool                            `json:"supportsProjectScope"`
	ConvertibleKinds     []EntityKind                    `json:"convertibleKinds"`
}

type PolicyRule struct {
	EntityID    string         `json:"entityId"`
	HarnessID   HarnessID      `json:"harnessId"`
	Scope       PolicyScope    `json:"scope"`
	ProjectRoot string         `json:"projectRoot"`
	DesiredMode VisibilityMode `json:"desiredMode"`
	UpdatedAt   time.Time      `json:"updatedAt"`
}

// RestoreBackupOut is the result of a backup restore: the restored record and, when the
// original path existed before the restore, the snapshot of that state taken first.
type RestoreBackupOut struct {
	Record           BackupRecord  `json:"record"`
	PreRestoreBackup *BackupRecord `json:"preRestoreBackup"`
}

type CompatibilityStatus string

const (
	CompatibilityNative      CompatibilityStatus = "native"
	CompatibilityConvertible CompatibilityStatus = "convertible"
	CompatibilityPartial     CompatibilityStatus = "partial"
	CompatibilityUnsupported CompatibilityStatus = "unsupported"
)

type CompatibilityReport struct {
	HarnessID         HarnessID           `json:"harnessId"`
	Status            CompatibilityStatus `json:"status"`
	SupportedFields   []string            `json:"supportedFields"`
	UnsupportedFields []string            `json:"unsupportedFields"`
	CanProjectConvert bool                `json:"canProjectConvert"`
	Notes             []string            `json:"notes"`
}
