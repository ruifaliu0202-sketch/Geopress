package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"geopress/backend/internal/leads"
)

func TestMatrixLeadDeriveStageAndSourceEventReplay(t *testing.T) {
	router := testWorkspaceRouter()
	derive := httptest.NewRequest(http.MethodPost, "/api/media-account-matrix/leads/derive", bytes.NewBufferString(`{"sourceType":"manual","sourceKey":"manual-handler-1","title":"演示线索"}`))
	setEngagementHeaders(derive, "demo-token")
	derive.Header.Set("Idempotency-Key", "lead-handler-1")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, derive)
	if response.Code != http.StatusCreated {
		t.Fatalf("derive status=%d body=%s", response.Code, response.Body.String())
	}
	var lead leads.Lead
	if err := json.Unmarshal(response.Body.Bytes(), &lead); err != nil || lead.Stage != leads.StageNew {
		t.Fatalf("lead=%#v err=%v", lead, err)
	}
	badTransition := httptest.NewRequest(http.MethodPost, "/api/media-account-matrix/leads/"+lead.ID+"/transitions", bytes.NewBufferString(`{"stage":"converted","expectedVersion":1}`))
	setEngagementHeaders(badTransition, "demo-token")
	badResponse := httptest.NewRecorder()
	router.ServeHTTP(badResponse, badTransition)
	if badResponse.Code != http.StatusBadRequest {
		t.Fatalf("invalid transition status=%d body=%s", badResponse.Code, badResponse.Body.String())
	}

	eventBody := `{"eventType":"form_submission","sourceKey":"form-handler-1","occurredAt":"2026-07-17T08:00:00Z","consentStatus":"unknown","payload":{"nested":{"token":"hidden","ok":"visible"}}}`
	event := httptest.NewRequest(http.MethodPost, "/api/media-account-matrix/lead-source-events", bytes.NewBufferString(eventBody))
	setEngagementHeaders(event, "demo-token")
	eventResponse := httptest.NewRecorder()
	router.ServeHTTP(eventResponse, event)
	if eventResponse.Code != http.StatusCreated {
		t.Fatalf("event status=%d body=%s", eventResponse.Code, eventResponse.Body.String())
	}
	var sourceEvent leads.SourceEvent
	if err := json.Unmarshal(eventResponse.Body.Bytes(), &sourceEvent); err != nil {
		t.Fatal(err)
	}
	replay := httptest.NewRequest(http.MethodPost, "/api/media-account-matrix/lead-source-events", bytes.NewBufferString(eventBody))
	setEngagementHeaders(replay, "demo-token")
	replayResponse := httptest.NewRecorder()
	router.ServeHTTP(replayResponse, replay)
	if replayResponse.Code != http.StatusOK || replayResponse.Header().Get("Idempotent-Replayed") != "true" {
		t.Fatalf("replay status=%d headers=%v body=%s", replayResponse.Code, replayResponse.Header(), replayResponse.Body.String())
	}
	deriveForm := httptest.NewRequest(http.MethodPost, "/api/media-account-matrix/leads/derive", bytes.NewBufferString(`{"sourceType":"form_submission","sourceEventId":"`+sourceEvent.ID+`","title":"表单线索"}`))
	setEngagementHeaders(deriveForm, "demo-token")
	deriveForm.Header.Set("Idempotency-Key", "lead-form-1")
	formResponse := httptest.NewRecorder()
	router.ServeHTTP(formResponse, deriveForm)
	if formResponse.Code != http.StatusCreated {
		t.Fatalf("form derive status=%d body=%s", formResponse.Code, formResponse.Body.String())
	}
}
