package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"geopress/backend/internal/engagement"
)

func TestEngagementInboxImportReadReplyAndRoleGuard(t *testing.T) {
	router := testWorkspaceRouter()
	importBody := `{"mediaAccountId":"acc_xhs_acme","sourceDigest":"sha256:fixture","checkpointCursor":"page-1","conversations":[{"sourceKey":"comment-thread-1","channel":"comment_thread","externalConversationId":"thread-1","participants":[{"sourceKey":"customer-1","role":"external","displayName":"访客"}],"messages":[{"sourceKey":"comment-1","participantKey":"customer-1","externalMessageId":"comment-1","body":"请问产品适合团队使用吗？","occurredAt":"2026-07-17T08:00:00Z","evidence":{"cookie":"drop-me","source":"manual-fixture"}}]}]}`
	request := httptest.NewRequest(http.MethodPost, "/api/media-account-matrix/engagement/imports", bytes.NewBufferString(importBody))
	setEngagementHeaders(request, "demo-token")
	request.Header.Set("Idempotency-Key", "engagement-import-1")
	response := httptest.NewRecorder()
	router.ServeHTTP(response, request)
	if response.Code != http.StatusCreated {
		t.Fatalf("import status=%d body=%s", response.Code, response.Body.String())
	}

	replay := httptest.NewRequest(http.MethodPost, "/api/media-account-matrix/engagement/imports", bytes.NewBufferString(importBody))
	setEngagementHeaders(replay, "demo-token")
	replay.Header.Set("Idempotency-Key", "engagement-import-1")
	replayResponse := httptest.NewRecorder()
	router.ServeHTTP(replayResponse, replay)
	if replayResponse.Code != http.StatusOK || replayResponse.Header().Get("Idempotent-Replayed") != "true" {
		t.Fatalf("replay status=%d headers=%v body=%s", replayResponse.Code, replayResponse.Header(), replayResponse.Body.String())
	}

	list := httptest.NewRequest(http.MethodGet, "/api/media-account-matrix/engagement/conversations?platformId=plt_xiaohongshu&unread=true", nil)
	setEngagementHeaders(list, "demo-token")
	listResponse := httptest.NewRecorder()
	router.ServeHTTP(listResponse, list)
	if listResponse.Code != http.StatusOK {
		t.Fatalf("list status=%d body=%s", listResponse.Code, listResponse.Body.String())
	}
	var page engagement.Page
	if err := json.Unmarshal(listResponse.Body.Bytes(), &page); err != nil || len(page.Items) != 1 || page.Items[0].UnreadCount != 1 {
		t.Fatalf("page=%#v err=%v", page, err)
	}
	conversationID := page.Items[0].ID

	reply := httptest.NewRequest(http.MethodPost, "/api/media-account-matrix/engagement/conversations/"+conversationID+"/replies", bytes.NewBufferString(`{"replyToMessageId":"","body":"适合多人协作，已为您记录需求。"}`))
	setEngagementHeaders(reply, "demo-token")
	reply.Header.Set("Idempotency-Key", "engagement-reply-1")
	replyResponse := httptest.NewRecorder()
	router.ServeHTTP(replyResponse, reply)
	if replyResponse.Code != http.StatusCreated {
		t.Fatalf("reply status=%d body=%s", replyResponse.Code, replyResponse.Body.String())
	}
	var command engagement.ReplyCommand
	if err := json.Unmarshal(replyResponse.Body.Bytes(), &command); err != nil || command.Status != "manual_required" || command.Mode != "manual" {
		t.Fatalf("command=%#v err=%v", command, err)
	}

	confirm := httptest.NewRequest(http.MethodPost, "/api/media-account-matrix/engagement/replies/"+command.ID+"/manual-confirm", bytes.NewBufferString(`{"externalMessageId":"manual-1","evidenceNote":"运营人员已在平台后台回复"}`))
	setEngagementHeaders(confirm, "demo-token")
	confirmResponse := httptest.NewRecorder()
	router.ServeHTTP(confirmResponse, confirm)
	if confirmResponse.Code != http.StatusOK {
		t.Fatalf("confirm status=%d body=%s", confirmResponse.Code, confirmResponse.Body.String())
	}

	editorImport := httptest.NewRequest(http.MethodPost, "/api/media-account-matrix/engagement/imports", bytes.NewBufferString(importBody))
	setEngagementHeaders(editorImport, "growth-token")
	editorImport.Header.Set("Idempotency-Key", "editor-import")
	editorResponse := httptest.NewRecorder()
	router.ServeHTTP(editorResponse, editorImport)
	if editorResponse.Code != http.StatusForbidden {
		t.Fatalf("editor mutation status=%d body=%s", editorResponse.Code, editorResponse.Body.String())
	}
}

func setEngagementHeaders(request *http.Request, token string) {
	request.Header.Set("Authorization", "Bearer "+token)
	request.Header.Set("X-Workspace-ID", "wks_acme")
	request.Header.Set("Content-Type", "application/json")
}
