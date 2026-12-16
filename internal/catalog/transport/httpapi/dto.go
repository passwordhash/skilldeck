package httpapi

import "github.com/passwordhash/skilldeck/internal/catalog/models"

type errorDetail struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

type errorEnvelope struct {
	Error errorDetail `json:"error"`
}

type bulkPolicyResponse struct {
	UpdatedCount int                  `json:"updatedCount"`
	BrokenIssues []models.DoctorIssue `json:"brokenIssues"`
}

type profilesResponse struct {
	Items []models.Profile `json:"items"`
}

type deleteProfileResponse struct {
	DeletedID string `json:"deletedId"`
}

type doctorFixResponse struct {
	DoctorSummary models.DoctorSummary `json:"doctorSummary"`
}

type backupsResponse struct {
	Items []models.BackupRecord `json:"items"`
}
