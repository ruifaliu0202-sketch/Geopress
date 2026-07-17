package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"geopress/backend/internal/model"
)

func TestCreateMediaAccountSyncJobIdempotencyAndHashConflictInMemory(t *testing.T) {
	router := testWorkspaceRouter()
	request := func(payload string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/media-account-matrix/acc_xhs_acme/sync-jobs", bytes.NewBufferString(payload))
		req.Header.Set("Authorization", "Bearer demo-token")
		req.Header.Set("X-Workspace-ID", "wks_acme")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	body := `{"syncType":"metrics","idempotencyKey":"same-key","requestPayload":{"reason":"manual"}}`
	first := request(body)
	if first.Code != http.StatusAccepted {
		t.Fatalf("first sync status = %d, body=%s", first.Code, first.Body.String())
	}
	var firstJob model.MediaAccountSyncJob
	if err := json.Unmarshal(first.Body.Bytes(), &firstJob); err != nil {
		t.Fatal(err)
	}
	second := request(body)
	var secondJob model.MediaAccountSyncJob
	if second.Code != http.StatusAccepted || json.Unmarshal(second.Body.Bytes(), &secondJob) != nil || secondJob.ID != firstJob.ID {
		t.Fatalf("same idempotency request was not reused: status=%d body=%s", second.Code, second.Body.String())
	}
	conflict := request(`{"syncType":"metrics","idempotencyKey":"same-key","requestPayload":{"reason":"different"}}`)
	if conflict.Code != http.StatusConflict {
		t.Fatalf("hash conflict status = %d, want %d, body=%s", conflict.Code, http.StatusConflict, conflict.Body.String())
	}
	withoutKey := request(`{"syncType":"metrics","requestPayload":{"reason":"one"}}`)
	withoutKey2 := request(`{"syncType":"metrics","requestPayload":{"reason":"two"}}`)
	var one, two model.MediaAccountSyncJob
	_ = json.Unmarshal(withoutKey.Body.Bytes(), &one)
	_ = json.Unmarshal(withoutKey2.Body.Bytes(), &two)
	if withoutKey.Code != http.StatusAccepted || withoutKey2.Code != http.StatusAccepted || one.ID == two.ID {
		t.Fatalf("missing idempotency keys should create distinct jobs: %d/%d %s/%s", withoutKey.Code, withoutKey2.Code, one.ID, two.ID)
	}
}
