package models

import "time"

type ProfileEntry struct {
	CanonicalName string         `json:"canonicalName"`
	EntityKind    EntityKind     `json:"entityKind"`
	HarnessID     HarnessID      `json:"harnessId"`
	Scope         PolicyScope    `json:"scope"`
	ProjectRoot   string         `json:"projectRoot"`
	Mode          VisibilityMode `json:"mode"`
}

type Profile struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Description string         `json:"description"`
	ProjectRoot string         `json:"projectRoot"`
	Entries     []ProfileEntry `json:"entries"`
	CreatedAt   time.Time      `json:"createdAt"`
	UpdatedAt   time.Time      `json:"updatedAt"`
}
