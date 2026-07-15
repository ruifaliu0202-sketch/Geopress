package handler

import (
	"context"

	"geopress/backend/internal/model"
)

func (h *WorkspaceHandler) refreshMediaAccountRiskState(ctx context.Context, account model.MediaAccount) (model.MediaAccount, error) {
	items, err := h.refreshMediaAccountRiskStates(ctx, account.WorkspaceID, []model.MediaAccount{account})
	if err != nil || len(items) == 0 {
		return account, err
	}
	return items[0], nil
}

func (h *WorkspaceHandler) refreshMediaAccountRiskStates(ctx context.Context, workspaceID string, accounts []model.MediaAccount) ([]model.MediaAccount, error) {
	result := append([]model.MediaAccount(nil), accounts...)
	if h.db == nil || h.db.SQL() == nil {
		return result, nil
	}
	matrix, err := h.db.ListMediaAccountMatrix(ctx, workspaceID)
	if err != nil {
		return nil, err
	}
	freshByID := make(map[string]model.MediaAccount, len(matrix))
	for _, item := range matrix {
		freshByID[item.Account.ID] = item.Account
	}
	for index := range result {
		fresh, found := freshByID[result[index].ID]
		if !found {
			continue
		}
		result[index].HealthStatus = fresh.HealthStatus
		result[index].HealthNotes = fresh.HealthNotes
		credentials := make(map[string]string, len(result[index].CredentialMeta)+3)
		for key, value := range result[index].CredentialMeta {
			credentials[key] = value
		}
		for _, key := range []string{"publishRiskStatus", "publishRiskObservedAt", "publishRiskJobId"} {
			if value := fresh.CredentialMeta[key]; value != "" {
				credentials[key] = value
			} else {
				delete(credentials, key)
			}
		}
		result[index].CredentialMeta = credentials
	}
	return result, nil
}
