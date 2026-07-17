package mediaaccountops

import (
	"context"
	"time"

	"geopress/backend/internal/model"
)

type AuditLog struct {
	ID           string         `json:"id"`
	WorkspaceID  string         `json:"workspaceId"`
	ActorID      string         `json:"actorId"`
	Action       string         `json:"action"`
	ResourceType string         `json:"resourceType"`
	ResourceID   string         `json:"resourceId"`
	Metadata     map[string]any `json:"metadata"`
	CreatedAt    time.Time      `json:"createdAt"`
}

type ProfileResult struct {
	Account    model.MediaAccount           `json:"account"`
	Assignment model.MediaAccountAssignment `json:"assignment"`
}

type BulkResult struct {
	Operation model.MediaAccountBulkOperation `json:"operation"`
	Accounts  []model.MediaAccount            `json:"accounts"`
	Jobs      []model.MediaAccountSyncJob     `json:"jobs,omitempty"`
	Replayed  bool                            `json:"replayed"`
	Conflict  bool                            `json:"conflict"`
}

type Store interface {
	ListAccounts(context.Context, string) ([]model.MediaAccount, error)
	ListMembers(context.Context, string) ([]model.WorkspaceMember, error)
	UpdateProfile(context.Context, string, string, string, ProfilePatch, time.Time) (ProfileResult, error)
	ExecuteBulk(context.Context, string, string, string, string, BulkRequest, time.Time) (BulkResult, error)
	ListAuditLogs(context.Context, string, string, int) ([]AuditLog, error)
}
