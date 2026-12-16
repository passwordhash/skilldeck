package models

import "time"

type CatalogSnapshot struct {
	Harnesses     []HarnessDescriptor `json:"harnesses"`
	Sources       []SourceRoot        `json:"sources"`
	Projects      []ProjectSummary    `json:"projects"`
	Entities      []Entity            `json:"entities"`
	Edges         []GraphEdge         `json:"edges"`
	DoctorSummary DoctorSummary       `json:"doctorSummary"`
	JevStatus     JevStatus           `json:"jevStatus"`
	Profiles      []Profile           `json:"profiles"`
	GeneratedAt   time.Time           `json:"generatedAt"`
}

type SetPolicyIn struct {
	EntityID    string         `json:"entityId"`
	HarnessID   HarnessID      `json:"harnessId"`
	Scope       PolicyScope    `json:"scope"`
	ProjectRoot string         `json:"projectRoot"`
	Mode        VisibilityMode `json:"mode"`
}

type SetPolicyOut struct {
	Rule         PolicyRule    `json:"rule"`
	BrokenIssues []DoctorIssue `json:"brokenIssues"`
}

type BulkPolicyIn struct {
	Items []SetPolicyIn `json:"items"`
}

type BulkPolicyOut struct {
	UpdatedCount int           `json:"updatedCount"`
	BrokenIssues []DoctorIssue `json:"brokenIssues"`
}

type CreateProfileIn struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	ProjectRoot string `json:"projectRoot"`
}

type DoctorFixIn struct {
	IssueID string    `json:"issueId"`
	Action  FixAction `json:"action"`
}
