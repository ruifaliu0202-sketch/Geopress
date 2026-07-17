package mediaaccountops

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"geopress/backend/internal/model"
)

const (
	ActionAssignGroup       = "assign_group"
	ActionAssignResponsible = "assign_responsible"
	ActionSetSyncEnabled    = "set_sync_enabled"
	ActionRequestSync       = "request_sync"
	MaxBulkTargets          = 100
)

var (
	ErrForbidden           = errors.New("workspace role cannot perform this media account operation")
	ErrVersionConflict     = errors.New("media account profile version is stale")
	ErrParentCycle         = errors.New("media account parent would create a cycle")
	ErrCrossWorkspace      = errors.New("media account operation crosses workspace boundary")
	ErrBulkAuth            = errors.New("bulk authorization is not supported")
	ErrAccountNotFound     = errors.New("media account not found")
	ErrMemberNotFound      = errors.New("workspace member not found")
	ErrIdempotencyConflict = errors.New("bulk operation idempotency key conflicts with request")
)

type ProfilePatch struct {
	ParentAccountID   *string
	AccountGroup      *string
	OperatingRole     *string
	Brand             *string
	BusinessLine      *string
	Region            *string
	Store             *string
	ResponsibleUserID *string
	Version           int64
}

type BulkTarget struct {
	AccountID string `json:"accountId"`
	Version   int64  `json:"version"`
}

type BulkRequest struct {
	Action            string       `json:"action"`
	Targets           []BulkTarget `json:"targets"`
	Group             string       `json:"group,omitempty"`
	ResponsibleUserID string       `json:"responsibleUserId,omitempty"`
	SyncEnabled       *bool        `json:"syncEnabled,omitempty"`
	SyncType          string       `json:"syncType,omitempty"`
}

func CanRead(role string) bool {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "owner", "admin", "editor", "viewer":
		return true
	default:
		return false
	}
}

func CanMutate(role string) bool {
	switch strings.ToLower(strings.TrimSpace(role)) {
	case "owner", "admin":
		return true
	default:
		return false
	}
}

func CanBulkAction(role, action string) bool {
	if CanMutate(role) {
		return true
	}
	return strings.EqualFold(strings.TrimSpace(role), "editor") && action == ActionRequestSync
}

func ValidateBulkRequest(request BulkRequest) error {
	switch request.Action {
	case ActionAssignGroup:
		if strings.TrimSpace(request.Group) == "" {
			return errors.New("group is required")
		}
	case ActionAssignResponsible:
		if strings.TrimSpace(request.ResponsibleUserID) == "" {
			return errors.New("responsibleUserId is required")
		}
	case ActionSetSyncEnabled:
		if request.SyncEnabled == nil {
			return errors.New("syncEnabled is required")
		}
	case ActionRequestSync:
		if strings.TrimSpace(request.SyncType) == "" {
			request.SyncType = "full"
		}
		if request.SyncType != "profile" && request.SyncType != "metrics" && request.SyncType != "full" {
			return errors.New("syncType is invalid")
		}
	default:
		if strings.Contains(strings.ToLower(request.Action), "auth") || strings.Contains(strings.ToLower(request.Action), "login") {
			return ErrBulkAuth
		}
		return fmt.Errorf("unsupported bulk action %q", request.Action)
	}
	if len(request.Targets) == 0 {
		return errors.New("targets are required")
	}
	if len(request.Targets) > MaxBulkTargets {
		return fmt.Errorf("targets must not exceed %d accounts", MaxBulkTargets)
	}
	seen := make(map[string]struct{}, len(request.Targets))
	for _, target := range request.Targets {
		if strings.TrimSpace(target.AccountID) == "" {
			return errors.New("target accountId is required")
		}
		if target.Version < 1 {
			return errors.New("target version is required")
		}
		if _, ok := seen[target.AccountID]; ok {
			return fmt.Errorf("duplicate target account %q", target.AccountID)
		}
		seen[target.AccountID] = struct{}{}
	}
	return nil
}

func ValidateParent(accounts []model.MediaAccount, workspaceID, accountID, parentID string) error {
	workspaceID = strings.TrimSpace(workspaceID)
	accountID = strings.TrimSpace(accountID)
	parentID = strings.TrimSpace(parentID)
	if parentID == "" {
		return nil
	}
	byID := make(map[string]model.MediaAccount, len(accounts))
	for _, account := range accounts {
		if account.WorkspaceID == workspaceID {
			byID[account.ID] = account
		}
	}
	if _, ok := byID[accountID]; !ok {
		return ErrCrossWorkspace
	}
	if parentID == accountID {
		return ErrParentCycle
	}
	current := parentID
	visited := map[string]struct{}{accountID: {}}
	for current != "" {
		if _, ok := visited[current]; ok {
			return ErrParentCycle
		}
		visited[current] = struct{}{}
		parent, ok := byID[current]
		if !ok {
			return ErrCrossWorkspace
		}
		current = strings.TrimSpace(parent.ParentAccountID)
	}
	return nil
}

func ApplyProfilePatch(account model.MediaAccount, patch ProfilePatch) model.MediaAccount {
	if patch.ParentAccountID != nil {
		account.ParentAccountID = strings.TrimSpace(*patch.ParentAccountID)
	}
	if patch.AccountGroup != nil {
		account.AccountGroup = strings.TrimSpace(*patch.AccountGroup)
	}
	if patch.OperatingRole != nil {
		account.OperatingRole = strings.TrimSpace(*patch.OperatingRole)
	}
	if patch.Brand != nil {
		account.Brand = strings.TrimSpace(*patch.Brand)
	}
	if patch.BusinessLine != nil {
		account.BusinessLine = strings.TrimSpace(*patch.BusinessLine)
	}
	if patch.Region != nil {
		account.Region = strings.TrimSpace(*patch.Region)
	}
	if patch.Store != nil {
		account.Store = strings.TrimSpace(*patch.Store)
	}
	if patch.ResponsibleUserID != nil {
		account.ResponsibleUserID = strings.TrimSpace(*patch.ResponsibleUserID)
	}
	account.TopologyVersion++
	return account
}

func RequestHash(request BulkRequest) string {
	encoded, _ := json.Marshal(request)
	digest := sha256.Sum256(encoded)
	return hex.EncodeToString(digest[:])
}
