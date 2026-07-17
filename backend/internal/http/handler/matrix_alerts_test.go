package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"geopress/backend/internal/matrixalerts"
	"geopress/backend/internal/model"
)

func TestMatrixAlertAPIIsolationPaginationAndOptimisticActions(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	store := handler.matrixAlertStore.(*matrixalerts.MemoryStore)
	store.SetEvaluationInput(matrixalerts.EvaluationInput{
		Accounts: []model.MediaAccount{
			{ID: "alert-personal-a", WorkspaceID: "wks_personal", PlatformID: "plt", Status: "expired", HealthStatus: "healthy"},
			{ID: "alert-personal-b", WorkspaceID: "wks_personal", PlatformID: "plt", Status: "expired", HealthStatus: "healthy"},
			{ID: "alert-acme", WorkspaceID: "wks_acme", PlatformID: "plt", Status: "expired", HealthStatus: "healthy"},
		},
		Platforms: map[string]matrixalerts.PlatformEvidence{}, Snapshots: map[string][]model.MediaAccountMetricSnapshot{},
		SyncJobs: map[string][]model.MediaAccountSyncJob{}, PublishRuns: map[string][]model.PublishJobRun{}, RuleStates: map[string]matrixalerts.RuleState{},
	})
	worker := matrixalerts.NewWorker(store)
	if err := worker.EvaluateOnce(t.Context()); err != nil {
		t.Fatalf("evaluate alerts: %v", err)
	}

	first := alertRequest(router, http.MethodGet, "/api/media-account-matrix/alerts?status=open&ruleType=authorization_expired&limit=1", "demo-token", "wks_personal", "")
	if first.Code != http.StatusOK {
		t.Fatalf("first page status=%d body=%s", first.Code, first.Body.String())
	}
	var page matrixalerts.Page
	if err := json.Unmarshal(first.Body.Bytes(), &page); err != nil || len(page.Items) != 1 || !page.HasMore || page.NextCursor == "" || page.Summary.Total != 2 {
		t.Fatalf("first page=%#v err=%v body=%s", page, err, first.Body.String())
	}
	second := alertRequest(router, http.MethodGet, "/api/media-account-matrix/alerts?status=open&ruleType=authorization_expired&limit=1&cursor="+url.QueryEscape(page.NextCursor), "demo-token", "wks_personal", "")
	var secondPage matrixalerts.Page
	if second.Code != http.StatusOK || json.Unmarshal(second.Body.Bytes(), &secondPage) != nil || len(secondPage.Items) != 1 || secondPage.HasMore {
		t.Fatalf("second page status=%d body=%s decoded=%#v", second.Code, second.Body.String(), secondPage)
	}

	personal := page.Items[0]
	acmePage, err := store.List(t.Context(), "wks_acme", matrixalerts.Filter{})
	if err != nil || len(acmePage.Items) != 1 {
		t.Fatalf("acme alerts=%#v err=%v", acmePage, err)
	}
	cross := alertRequest(router, http.MethodGet, "/api/media-account-matrix/alerts/"+acmePage.Items[0].ID, "demo-token", "wks_personal", "")
	if cross.Code != http.StatusNotFound {
		t.Fatalf("cross tenant status=%d body=%s", cross.Code, cross.Body.String())
	}

	ack := alertRequest(router, http.MethodPost, "/api/media-account-matrix/alerts/"+personal.ID+"/acknowledge", "demo-token", "wks_personal", `{"expectedVersion":1}`)
	var acknowledged matrixalerts.Alert
	if ack.Code != http.StatusOK || json.Unmarshal(ack.Body.Bytes(), &acknowledged) != nil || acknowledged.Status != matrixalerts.StatusAcknowledged || acknowledged.Version != 2 {
		t.Fatalf("ack status=%d body=%s", ack.Code, ack.Body.String())
	}
	replay := alertRequest(router, http.MethodPost, "/api/media-account-matrix/alerts/"+personal.ID+"/acknowledge", "demo-token", "wks_personal", `{"expectedVersion":2}`)
	var replayed matrixalerts.Alert
	if replay.Code != http.StatusOK || json.Unmarshal(replay.Body.Bytes(), &replayed) != nil || replayed.Version != 2 {
		t.Fatalf("ack replay status=%d body=%s", replay.Code, replay.Body.String())
	}
	stale := alertRequest(router, http.MethodPost, "/api/media-account-matrix/alerts/"+personal.ID+"/resolve", "demo-token", "wks_personal", `{"expectedVersion":1}`)
	if stale.Code != http.StatusConflict || !bytes.Contains(stale.Body.Bytes(), []byte("matrix_alert_version_conflict")) {
		t.Fatalf("stale status=%d body=%s", stale.Code, stale.Body.String())
	}

	editor := alertRequest(router, http.MethodPost, "/api/media-account-matrix/alerts/"+acmePage.Items[0].ID+"/acknowledge", "growth-token", "wks_acme", `{"expectedVersion":1}`)
	if editor.Code != http.StatusForbidden {
		t.Fatalf("editor mutation status=%d body=%s", editor.Code, editor.Body.String())
	}
	assign := alertRequest(router, http.MethodPost, "/api/media-account-matrix/alerts/"+personal.ID+"/assign", "demo-token", "wks_personal", `{"expectedVersion":2,"assigneeUserId":"usr_demo"}`)
	var assigned matrixalerts.Alert
	if assign.Code != http.StatusOK || json.Unmarshal(assign.Body.Bytes(), &assigned) != nil || assigned.AssigneeUserID != "usr_demo" || assigned.Version != 3 {
		t.Fatalf("assign status=%d body=%s", assign.Code, assign.Body.String())
	}
	resolve := alertRequest(router, http.MethodPost, "/api/media-account-matrix/alerts/"+personal.ID+"/resolve", "demo-token", "wks_personal", `{"expectedVersion":3,"note":"已处理"}`)
	if resolve.Code != http.StatusOK {
		t.Fatalf("resolve status=%d body=%s", resolve.Code, resolve.Body.String())
	}
	events := alertRequest(router, http.MethodGet, "/api/media-account-matrix/alerts/"+personal.ID+"/events", "demo-token", "wks_personal", "")
	var eventBody struct {
		Items []matrixalerts.Event `json:"items"`
	}
	if events.Code != http.StatusOK || json.Unmarshal(events.Body.Bytes(), &eventBody) != nil || len(eventBody.Items) != 4 {
		t.Fatalf("events status=%d body=%s decoded=%#v", events.Code, events.Body.String(), eventBody)
	}
}

func alertRequest(router http.Handler, method, path, token, workspaceID, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, bytes.NewBufferString(body))
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Workspace-ID", workspaceID)
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}
