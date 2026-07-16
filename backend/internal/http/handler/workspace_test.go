package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"geopress/backend/internal/ai"
	"geopress/backend/internal/database"
	"geopress/backend/internal/domain"
	"geopress/backend/internal/http/middleware"
	"geopress/backend/internal/integration/browserplatform"
	publishing "geopress/backend/internal/integration/publisher"
	"geopress/backend/internal/integration/xiaohongshu"
	"geopress/backend/internal/model"
	"geopress/backend/internal/service"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"
)

const demoPasswordHash = "$2a$10$RZ9nf/MK8Gn8.tJ4uIfnPOR0KCfQfzwvhapNoXKrpaVQ0UROabcpG"

func TestCreateXiaohongshuMediaAccountWithQRLogin(t *testing.T) {
	router := testWorkspaceRouter()
	body := bytes.NewBufferString(`{
		"platformId": "plt_xiaohongshu",
		"name": "小红书账号",
		"externalId": "xhs-demo",
		"connectMethodId": "qr_browser"
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/media-accounts", body)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_personal")
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}

	var account model.MediaAccount
	if err := json.Unmarshal(rec.Body.Bytes(), &account); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if account.LoginMethod != "qr" {
		t.Fatalf("login method = %q, want qr", account.LoginMethod)
	}
	if account.Status != "pending_login" {
		t.Fatalf("status = %q, want pending_login", account.Status)
	}
	if account.HealthStatus != "needs_authorization" {
		t.Fatalf("health status = %q, want needs_authorization", account.HealthStatus)
	}
	if account.ContentCategories == nil {
		t.Fatal("contentCategories should be an empty array, not null")
	}
	if account.MatrixMetadata == nil {
		t.Fatal("matrixMetadata should be an empty object, not null")
	}
}

func TestMediaAccountMatrixListsAccounts(t *testing.T) {
	router := testWorkspaceRouter()
	req := httptest.NewRequest(http.MethodGet, "/api/media-account-matrix", nil)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_acme")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}

	var response struct {
		Items []model.MediaAccountMatrixItem `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if response.Items == nil {
		t.Fatal("items should be an empty array or populated array, not null")
	}
	if len(response.Items) == 0 {
		t.Fatal("expected demo matrix account")
	}
	if response.Items[0].Account.ID == "" || response.Items[0].Platform.ID == "" {
		t.Fatalf("unexpected matrix item: %#v", response.Items[0])
	}
	if response.Items[0].Warnings == nil {
		t.Fatal("warnings should be an empty array or populated array, not null")
	}
}

func TestMediaMatrixMetricListsReturnEmptyArrays(t *testing.T) {
	router := testWorkspaceRouter()
	for _, path := range []string{
		"/api/media-account-matrix/acc_xhs_acme/metric-snapshots",
		"/api/content-metrics?mediaAccountId=acc_xhs_acme",
	} {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Authorization", "Bearer demo-token")
		req.Header.Set("X-Workspace-ID", "wks_acme")

		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("%s status = %d, want %d, body = %s", path, rec.Code, http.StatusOK, rec.Body.String())
		}

		var response struct {
			Items []json.RawMessage `json:"items"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
			t.Fatalf("unmarshal %s response: %v", path, err)
		}
		if response.Items == nil {
			t.Fatalf("%s items should be [], not null", path)
		}
		if len(response.Items) != 0 {
			t.Fatalf("%s items = %d, want 0", path, len(response.Items))
		}
	}
}

func TestDeleteMediaAccountRemovesUnreferencedAccount(t *testing.T) {
	router := testWorkspaceRouter()
	account := createXiaohongshuAccount(t, router)

	deleteReq := httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/api/media-accounts/%s", account.ID), nil)
	setWorkspaceHeaders(deleteReq)
	deleteRec := httptest.NewRecorder()
	router.ServeHTTP(deleteRec, deleteReq)
	if deleteRec.Code != http.StatusNoContent {
		t.Fatalf("delete status = %d, want %d, body = %s", deleteRec.Code, http.StatusNoContent, deleteRec.Body.String())
	}

	listReq := httptest.NewRequest(http.MethodGet, "/api/media-accounts", nil)
	setWorkspaceHeaders(listReq)
	listRec := httptest.NewRecorder()
	router.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list status = %d, want %d, body = %s", listRec.Code, http.StatusOK, listRec.Body.String())
	}

	var response struct {
		Items []model.MediaAccount `json:"items"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal list response: %v", err)
	}
	for _, item := range response.Items {
		if item.ID == account.ID {
			t.Fatalf("deleted account still listed: %#v", item)
		}
	}
}

func TestDeleteMediaAccountRejectsLinkedPublishRecords(t *testing.T) {
	router := testWorkspaceRouter()
	account := createXiaohongshuAccount(t, router)

	scheduleBody := bytes.NewBufferString(fmt.Sprintf(`{
		"name": "删除保护测试",
		"contentId": "cnt_2001",
		"mediaAccountId": %q,
		"frequency": "once"
	}`, account.ID))
	scheduleReq := httptest.NewRequest(http.MethodPost, "/api/publish-schedules", scheduleBody)
	setWorkspaceJSONHeaders(scheduleReq)
	scheduleRec := httptest.NewRecorder()
	router.ServeHTTP(scheduleRec, scheduleReq)
	if scheduleRec.Code != http.StatusCreated {
		t.Fatalf("create schedule status = %d, want %d, body = %s", scheduleRec.Code, http.StatusCreated, scheduleRec.Body.String())
	}

	deleteReq := httptest.NewRequest(http.MethodDelete, fmt.Sprintf("/api/media-accounts/%s", account.ID), nil)
	setWorkspaceHeaders(deleteReq)
	deleteRec := httptest.NewRecorder()
	router.ServeHTTP(deleteRec, deleteReq)
	if deleteRec.Code != http.StatusConflict {
		t.Fatalf("delete status = %d, want %d, body = %s", deleteRec.Code, http.StatusConflict, deleteRec.Body.String())
	}
	if !strings.Contains(deleteRec.Body.String(), "publish_schedules") || !strings.Contains(deleteRec.Body.String(), "publish_jobs") {
		t.Fatalf("delete conflict body should include publish blockers, body = %s", deleteRec.Body.String())
	}
}

func TestCreateMediaAccountSyncJobRecordsQueuedRequest(t *testing.T) {
	router := testWorkspaceRouter()
	body := bytes.NewBufferString(`{
		"syncType": "metrics",
		"idempotencyKey": "test-sync-key",
		"requestPayload": {"reason": "manual"}
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/media-account-matrix/acc_xhs_acme/sync-jobs", body)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_acme")
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusAccepted {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusAccepted, rec.Body.String())
	}

	var job model.MediaAccountSyncJob
	if err := json.Unmarshal(rec.Body.Bytes(), &job); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if job.Status != "queued" || job.IdempotencyKey != "test-sync-key" {
		t.Fatalf("unexpected sync job: %#v", job)
	}
	if job.RequestPayload == nil || job.ResultSummary == nil {
		t.Fatalf("sync job maps should not be nil: %#v", job)
	}
}

func TestDemoPasswordHashMatchesDocumentedPassword(t *testing.T) {
	if err := bcrypt.CompareHashAndPassword([]byte(demoPasswordHash), []byte("demo")); err != nil {
		t.Fatalf("demo password hash does not match documented password: %v", err)
	}
}

func TestRegisterUserCreatesPersonalWorkspace(t *testing.T) {
	router := testWorkspaceRouter()
	body := bytes.NewBufferString(`{
		"name": "注册用户",
		"email": "new-user@example.com",
		"password": "password123",
		"workspaceName": "新用户工作区"
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/auth/register", body)
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}

	var response struct {
		Token      string            `json:"token"`
		User       model.User        `json:"user"`
		Workspaces []model.Workspace `json:"workspaces"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if response.Token == "" {
		t.Fatal("expected token")
	}
	if response.User.Email != "new-user@example.com" || response.User.IsPlatformAdmin {
		t.Fatalf("unexpected user: %#v", response.User)
	}
	if response.User.SubscriptionTier != model.SubscriptionTierFree || response.User.SubscriptionStatus != model.SubscriptionStatusActive {
		t.Fatalf("unexpected subscription: %#v", response.User)
	}
	if len(response.Workspaces) != 1 {
		t.Fatalf("workspace count = %d, want 1: %#v", len(response.Workspaces), response.Workspaces)
	}
	workspace := response.Workspaces[0]
	if workspace.Name != "新用户工作区" || workspace.Type != model.WorkspacePersonal {
		t.Fatalf("unexpected workspace: %#v", workspace)
	}
	if response.User.OnboardingCompleted {
		t.Fatal("registered user should require onboarding")
	}
}

func TestCompleteOnboardingUpdatesWorkspaceAndSubscription(t *testing.T) {
	router := testWorkspaceRouter()
	registerBody := bytes.NewBufferString(`{
		"name": "引导用户",
		"email": "onboarding@example.com",
		"password": "password123",
		"workspaceName": "引导工作区"
	}`)
	registerReq := httptest.NewRequest(http.MethodPost, "/api/auth/register", registerBody)
	registerReq.Header.Set("Content-Type", "application/json")
	registerRec := httptest.NewRecorder()
	router.ServeHTTP(registerRec, registerReq)
	if registerRec.Code != http.StatusCreated {
		t.Fatalf("register status = %d, want %d, body = %s", registerRec.Code, http.StatusCreated, registerRec.Body.String())
	}

	var registered struct {
		Token      string            `json:"token"`
		Workspaces []model.Workspace `json:"workspaces"`
	}
	if err := json.Unmarshal(registerRec.Body.Bytes(), &registered); err != nil {
		t.Fatalf("unmarshal register response: %v", err)
	}
	workspaceID := registered.Workspaces[0].ID

	body := bytes.NewBufferString(fmt.Sprintf(`{
		"workspaceId": %q,
		"industry": "本地生活",
		"tones": ["专业", "亲和"],
		"subscriptionPlanId": "vip"
	}`, workspaceID))
	req := httptest.NewRequest(http.MethodPost, "/api/onboarding/complete", body)
	req.Header.Set("Authorization", "Bearer "+registered.Token)
	req.Header.Set("X-Workspace-ID", workspaceID)
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}

	var response struct {
		User      model.User      `json:"user"`
		Workspace model.Workspace `json:"workspace"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal onboarding response: %v", err)
	}
	if !response.User.OnboardingCompleted || response.User.SubscriptionPlanID != model.SubscriptionPlanVIP || response.User.MonthlyTokenBudgetCents != 10000 {
		t.Fatalf("unexpected user after onboarding: %#v", response.User)
	}
	if response.Workspace.Industry != "本地生活" || response.Workspace.Tone != "专业、亲和" {
		t.Fatalf("unexpected workspace after onboarding: %#v", response.Workspace)
	}
}

func TestCampaignListReturnsEmptyArray(t *testing.T) {
	router := testWorkspaceRouter()
	req := httptest.NewRequest(http.MethodGet, "/api/campaigns", nil)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_personal")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}

	var response struct {
		Items []model.Campaign `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if response.Items == nil {
		t.Fatalf("items is nil, want empty array")
	}
	if len(response.Items) != 0 {
		t.Fatalf("items length = %d, want 0", len(response.Items))
	}
}

func TestCreateCampaignAndLooseCalendarItem(t *testing.T) {
	router := testWorkspaceRouter()
	body := bytes.NewBufferString(`{
		"name": "新品种草战役",
		"status": "planned",
		"goal": "验证新品内容方向",
		"products": ["新品 A"],
		"targetAudiences": ["年轻白领"],
		"channels": ["xiaohongshu"],
		"mediaAccountIds": ["acc_xhs_personal"],
		"contentQuota": 3,
		"successMetrics": ["publish_count", "engagement"]
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/campaigns", body)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_personal")
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}
	var campaign model.Campaign
	if err := json.Unmarshal(rec.Body.Bytes(), &campaign); err != nil {
		t.Fatalf("unmarshal campaign: %v", err)
	}
	if campaign.Status != model.CampaignPlanned {
		t.Fatalf("campaign status = %q, want planned", campaign.Status)
	}

	itemBody := bytes.NewBufferString(`{
		"title": "第一篇预热选题",
		"brief": "先验证用户痛点，不绑定已有内容或发布计划",
		"contentType": "note",
		"channel": "xiaohongshu",
		"mediaAccountId": "acc_xhs_personal"
	}`)
	itemReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaigns/%s/calendar-items", campaign.ID), itemBody)
	itemReq.Header.Set("Authorization", "Bearer demo-token")
	itemReq.Header.Set("X-Workspace-ID", "wks_personal")
	itemReq.Header.Set("Content-Type", "application/json")

	itemRec := httptest.NewRecorder()
	router.ServeHTTP(itemRec, itemReq)

	if itemRec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d, body = %s", itemRec.Code, http.StatusCreated, itemRec.Body.String())
	}
	var item model.CampaignCalendarItem
	if err := json.Unmarshal(itemRec.Body.Bytes(), &item); err != nil {
		t.Fatalf("unmarshal calendar item: %v", err)
	}
	if item.ContentID != "" || item.PublishScheduleID != "" || item.PublishJobID != "" {
		t.Fatalf("calendar item should not require content/schedule/job links: %#v", item)
	}

	reportReq := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/campaigns/%s/report-summary", campaign.ID), nil)
	reportReq.Header.Set("Authorization", "Bearer demo-token")
	reportReq.Header.Set("X-Workspace-ID", "wks_personal")
	reportRec := httptest.NewRecorder()
	router.ServeHTTP(reportRec, reportReq)

	if reportRec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body = %s", reportRec.Code, http.StatusOK, reportRec.Body.String())
	}
	var summary model.CampaignReportSummary
	if err := json.Unmarshal(reportRec.Body.Bytes(), &summary); err != nil {
		t.Fatalf("unmarshal report summary: %v", err)
	}
	if summary.CalendarItemCount != 1 || summary.Metrics == nil || summary.Rollups == nil || summary.Recommendations == nil {
		t.Fatalf("unexpected report summary: %#v", summary)
	}
}

func TestCampaignCalendarListReturnsEmptyArray(t *testing.T) {
	router := testWorkspaceRouter()
	body := bytes.NewBufferString(`{"name": "空日历战役"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/campaigns", body)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_personal")
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}
	var campaign model.Campaign
	if err := json.Unmarshal(rec.Body.Bytes(), &campaign); err != nil {
		t.Fatalf("unmarshal campaign: %v", err)
	}

	listReq := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/campaigns/%s/calendar-items", campaign.ID), nil)
	listReq.Header.Set("Authorization", "Bearer demo-token")
	listReq.Header.Set("X-Workspace-ID", "wks_personal")
	listRec := httptest.NewRecorder()
	router.ServeHTTP(listRec, listReq)

	if listRec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body = %s", listRec.Code, http.StatusOK, listRec.Body.String())
	}
	var response struct {
		Items []model.CampaignCalendarItem `json:"items"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal list response: %v", err)
	}
	if response.Items == nil {
		t.Fatal("items is nil, want empty array")
	}
	if len(response.Items) != 0 {
		t.Fatalf("items length = %d, want 0", len(response.Items))
	}
}

func TestCampaignTopicCreateAndListValidateReferences(t *testing.T) {
	router := testWorkspaceRouter()
	campaign := createCampaignForTest(t, router, "选题 API 战役")

	topicBody := bytes.NewBufferString(`{
		"title": "既有内容复用选题",
		"brief": "围绕已沉淀内容做再分发",
		"contentType": "article",
		"targetAudience": "独立顾问",
		"funnelStage": "awareness",
		"keywords": ["内容飞轮", "内容飞轮", "独立顾问"],
		"status": "planned",
		"contentId": "cnt_2001",
		"metadata": {"intent": "reuse_existing_content"}
	}`)
	topicReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaigns/%s/topics", campaign.ID), topicBody)
	setWorkspaceJSONHeaders(topicReq)
	topicRec := httptest.NewRecorder()
	router.ServeHTTP(topicRec, topicReq)
	if topicRec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d, body = %s", topicRec.Code, http.StatusCreated, topicRec.Body.String())
	}
	var topic model.CampaignTopic
	if err := json.Unmarshal(topicRec.Body.Bytes(), &topic); err != nil {
		t.Fatalf("unmarshal topic: %v", err)
	}
	if topic.CampaignID != campaign.ID || topic.WorkspaceID != "wks_personal" || topic.ContentID != "cnt_2001" || topic.Status != model.CampaignTopicPlanned {
		t.Fatalf("unexpected topic: %#v", topic)
	}
	if len(topic.Keywords) != 2 {
		t.Fatalf("keywords = %#v, want unique trimmed keywords", topic.Keywords)
	}

	listReq := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/campaigns/%s/topics", campaign.ID), nil)
	setWorkspaceHeaders(listReq)
	listRec := httptest.NewRecorder()
	router.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body = %s", listRec.Code, http.StatusOK, listRec.Body.String())
	}
	var listResponse struct {
		Items []model.CampaignTopic `json:"items"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listResponse); err != nil {
		t.Fatalf("unmarshal topic list: %v", err)
	}
	if len(listResponse.Items) != 1 || listResponse.Items[0].ID != topic.ID {
		t.Fatalf("unexpected topic list: %#v", listResponse.Items)
	}

	missingContentBody := bytes.NewBufferString(`{"title": "缺失内容", "contentId": "cnt_missing"}`)
	missingContentReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaigns/%s/topics", campaign.ID), missingContentBody)
	setWorkspaceJSONHeaders(missingContentReq)
	missingContentRec := httptest.NewRecorder()
	router.ServeHTTP(missingContentRec, missingContentReq)
	if missingContentRec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d, body = %s", missingContentRec.Code, http.StatusNotFound, missingContentRec.Body.String())
	}

	crossWorkspaceReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaigns/%s/topics", campaign.ID), bytes.NewBufferString(`{"title": "跨工作区"}`))
	crossWorkspaceReq.Header.Set("Authorization", "Bearer growth-token")
	crossWorkspaceReq.Header.Set("X-Workspace-ID", "wks_acme")
	crossWorkspaceReq.Header.Set("Content-Type", "application/json")
	crossWorkspaceRec := httptest.NewRecorder()
	router.ServeHTTP(crossWorkspaceRec, crossWorkspaceReq)
	if crossWorkspaceRec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d, body = %s", crossWorkspaceRec.Code, http.StatusNotFound, crossWorkspaceRec.Body.String())
	}
}

func TestCampaignPlanDraftPreviewHasNoDurableSideEffects(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	campaign := createCampaignForTest(t, router, "预览草案战役")

	before := campaignPlanDraftSideEffectsSnapshot(handler, "usr_demo")

	body := bytes.NewBufferString(fmt.Sprintf(`{
		"campaignId": %q,
		"theme": "夏季服务升级",
		"constraints": ["不能承诺收益", " 不能承诺收益 "],
		"targetAudiences": ["独立顾问"],
		"products": ["咨询服务"],
		"channels": ["xiaohongshu"],
		"contentTypes": ["article"],
		"successMetrics": ["lead_count"],
		"accountScope": {
			"mediaAccountIds": ["acc_xhs_personal"],
			"channels": ["xiaohongshu"]
		},
		"planningWindow": {
			"startAt": "2026-07-01T00:00:00Z",
			"endAt": "2026-07-15T00:00:00Z"
		},
		"metadata": {"requestKind": "contract_test"},
		"attribution": {
			"source": "operator",
			"entryPoint": "test_preview",
			"requestId": "draft_req_1",
			"skillPackageVersionId": "spv_growth_v1",
			"knowledgeBaseIds": ["kb_personal"],
			"operatorNotes": "只验证边界"
		}
	}`, campaign.ID))
	req := httptest.NewRequest(http.MethodPost, "/api/campaigns/plan-drafts", body)
	setWorkspaceJSONHeaders(req)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var response model.CampaignPlanDraftResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal plan draft: %v", err)
	}
	if response.CampaignID != campaign.ID || response.WorkspaceID != "wks_personal" || response.Theme != "夏季服务升级" {
		t.Fatalf("unexpected response identity: %#v", response)
	}
	if !response.Provenance.PreviewOnly || response.Provenance.Provider != "mock" || response.Provenance.GeneratedBy != "campaign-ai-plan-draft" || response.Provenance.SideEffects == nil || len(response.Provenance.SideEffects) != 0 {
		t.Fatalf("unexpected provenance: %#v", response.Provenance)
	}
	if response.DraftTopics == nil || len(response.DraftTopics) == 0 || response.DraftCalendarItems == nil || len(response.DraftCalendarItems) == 0 || response.Warnings == nil {
		t.Fatalf("unexpected draft rows: topics=%#v calendar=%#v", response.DraftTopics, response.DraftCalendarItems)
	}
	for _, topic := range response.DraftTopics {
		if topic.ContentType != "article" || topic.Metadata["attribution"] == nil {
			t.Fatalf("unexpected draft topic: %#v", topic)
		}
		if len(topic.AccountScope.MediaAccountIDs) != 1 || topic.AccountScope.MediaAccountIDs[0] != "acc_xhs_personal" {
			t.Fatalf("topic account scope was not preserved: %#v", topic.AccountScope)
		}
	}
	for _, item := range response.DraftCalendarItems {
		if item.MediaAccountID != "acc_xhs_personal" || item.Channel != "xiaohongshu" || item.ContentType != "article" || item.Metadata["attribution"] == nil {
			t.Fatalf("unexpected draft calendar item: %#v", item)
		}
	}
	if response.AccountScope.MediaAccountIDs[0] != "acc_xhs_personal" {
		t.Fatalf("account scope was not preserved: %#v", response)
	}
	if response.Attribution.RequestID != "draft_req_1" {
		t.Fatalf("unexpected attribution: %#v", response.Attribution)
	}
	if response.Metadata["attribution"] == nil {
		t.Fatalf("metadata attribution missing: %#v", response.Metadata)
	}
	aiDraft, ok := response.Metadata["aiDraft"].(map[string]any)
	if !ok || aiDraft["provider"] != "mock" || aiDraft["model"] == "" || aiDraft["promptVersion"] != ai.CampaignPlanDraftPromptVersion || aiDraft["tokenUsage"] == nil {
		t.Fatalf("aiDraft diagnostics missing: %#v", response.Metadata)
	}
	if len(response.Warnings) == 0 || response.Warnings[0] == "" {
		t.Fatalf("expected preview warning, got %#v", response.Warnings)
	}
	if after := campaignPlanDraftSideEffectsSnapshot(handler, "usr_demo"); after != before {
		t.Fatalf("plan draft mutated durable state: before=%#v after=%#v", before, after)
	}

	badAccountReq := httptest.NewRequest(http.MethodPost, "/api/campaigns/plan-drafts", bytes.NewBufferString(`{
		"theme": "缺失账号",
		"accountScope": {"mediaAccountIds": ["acc_missing"]}
	}`))
	setWorkspaceJSONHeaders(badAccountReq)
	badAccountRec := httptest.NewRecorder()
	router.ServeHTTP(badAccountRec, badAccountReq)
	if badAccountRec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d, body = %s", badAccountRec.Code, http.StatusNotFound, badAccountRec.Body.String())
	}
}

func TestCampaignGoalBriefWorkflow(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()

	body := bytes.NewBufferString(`{"goalInput":"我想在未来两周推广 AI 写作课，面向个人创作者，目标是试听报名。","automationMode":"semi_auto"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/campaign-workflows/goal-briefs", body)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_personal")
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)
	if resp.Code != http.StatusCreated {
		t.Fatalf("create campaign goal brief workflow status = %d body=%s", resp.Code, resp.Body.String())
	}
	var created struct {
		Workflow model.CampaignWorkflow         `json:"workflow"`
		Node     model.CampaignWorkflowNode     `json:"node"`
		Artifact model.CampaignWorkflowArtifact `json:"artifact"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if created.Workflow.ID == "" || created.Workflow.Status != model.CampaignWorkflowWaitingUser {
		t.Fatalf("workflow not waiting user: %#v", created.Workflow)
	}
	if created.Node.Status != model.CampaignWorkflowNodeWaitingUser || !created.Node.RequiresUserAction {
		t.Fatalf("node not waiting user: %#v", created.Node)
	}
	if created.Workflow.CampaignID != "" {
		t.Fatalf("goal brief workflow should not create campaign: %#v", created.Workflow)
	}
	if created.Workflow.Brief.Objective == "" || len(created.Workflow.Brief.SuccessMetrics) == 0 {
		t.Fatalf("brief was not structured: %#v", created.Workflow.Brief)
	}
	if len(handler.campaignWorkflows) != 1 || len(handler.campaignWorkflowArtifacts) != 1 {
		t.Fatalf("workflow state not recorded: workflows=%d artifacts=%d", len(handler.campaignWorkflows), len(handler.campaignWorkflowArtifacts))
	}

	confirmBody := bytes.NewBufferString(`{"brief":{"objective":"推广 AI 写作课并获得试听报名","targetAudiences":["个人创作者"],"products":["AI 写作课"],"period":"未来两周","successMetrics":["试听报名"]}}`)
	confirmReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaign-workflows/%s/goal-briefs/confirm", created.Workflow.ID), confirmBody)
	confirmReq.Header.Set("Authorization", "Bearer demo-token")
	confirmReq.Header.Set("X-Workspace-ID", "wks_personal")
	confirmResp := httptest.NewRecorder()
	router.ServeHTTP(confirmResp, confirmReq)
	if confirmResp.Code != http.StatusOK {
		t.Fatalf("confirm campaign goal brief status = %d body=%s", confirmResp.Code, confirmResp.Body.String())
	}
	var confirmed struct {
		Workflow model.CampaignWorkflow         `json:"workflow"`
		Node     model.CampaignWorkflowNode     `json:"node"`
		Artifact model.CampaignWorkflowArtifact `json:"artifact"`
	}
	if err := json.Unmarshal(confirmResp.Body.Bytes(), &confirmed); err != nil {
		t.Fatalf("decode confirm response: %v", err)
	}
	if confirmed.Workflow.Status != model.CampaignWorkflowWaitingUser ||
		confirmed.Workflow.CurrentNodeKey != "knowledge_context_selection" ||
		confirmed.Node.Status != model.CampaignWorkflowNodeCompleted {
		t.Fatalf("brief was not confirmed: workflow=%#v node=%#v", confirmed.Workflow, confirmed.Node)
	}
	if confirmed.Artifact.Status != model.CampaignWorkflowArtifactAccepted {
		t.Fatalf("accepted artifact missing: %#v", confirmed.Artifact)
	}
	if len(handler.generations) < 2 || len(handler.tokenUsageEvents) < 2 {
		t.Fatalf("AI generation and token usage should be recorded: generations=%d tokenEvents=%d", len(handler.generations), len(handler.tokenUsageEvents))
	}

	knowledgeReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaign-workflows/%s/knowledge-context", created.Workflow.ID), bytes.NewBufferString(`{}`))
	knowledgeReq.Header.Set("Authorization", "Bearer demo-token")
	knowledgeReq.Header.Set("X-Workspace-ID", "wks_personal")
	knowledgeResp := httptest.NewRecorder()
	router.ServeHTTP(knowledgeResp, knowledgeReq)
	if knowledgeResp.Code != http.StatusOK {
		t.Fatalf("knowledge context status = %d body=%s", knowledgeResp.Code, knowledgeResp.Body.String())
	}
	var knowledgeContext struct {
		Workflow                    model.CampaignWorkflow          `json:"workflow"`
		Node                        model.CampaignWorkflowNode      `json:"node"`
		Artifact                    model.CampaignWorkflowArtifact  `json:"artifact"`
		Candidates                  []ai.CampaignKnowledgeCandidate `json:"candidates"`
		RecommendedKnowledgeBaseIDs []string                        `json:"recommendedKnowledgeBaseIds"`
	}
	if err := json.Unmarshal(knowledgeResp.Body.Bytes(), &knowledgeContext); err != nil {
		t.Fatalf("decode knowledge context response: %v", err)
	}
	if knowledgeContext.Workflow.CurrentNodeKey != "knowledge_context_selection" || knowledgeContext.Node.Status != model.CampaignWorkflowNodeWaitingUser {
		t.Fatalf("knowledge context node not waiting user: workflow=%#v node=%#v", knowledgeContext.Workflow, knowledgeContext.Node)
	}
	if knowledgeContext.Artifact.ArtifactType != "campaign_knowledge_context" || knowledgeContext.Artifact.Status != model.CampaignWorkflowArtifactActive {
		t.Fatalf("knowledge artifact missing: %#v", knowledgeContext.Artifact)
	}
	if len(knowledgeContext.Candidates) == 0 || !containsString(knowledgeContext.RecommendedKnowledgeBaseIDs, "kb_personal") {
		t.Fatalf("knowledge recommendations missing: candidates=%#v recommended=%#v", knowledgeContext.Candidates, knowledgeContext.RecommendedKnowledgeBaseIDs)
	}
	if len(handler.generations) < 4 || len(handler.tokenUsageEvents) < 4 {
		t.Fatalf("knowledge AI calls should be recorded: generations=%d tokenEvents=%d", len(handler.generations), len(handler.tokenUsageEvents))
	}
}

func TestCampaignKnowledgeContextUsesVectorRetrievalWhenEmbeddingProviderAvailable(t *testing.T) {
	embeddingServer := newCampaignKnowledgeEmbeddingServer(t, []float32{1, 0, 0})
	defer embeddingServer.Close()

	handler := NewWorkspaceHandler(nil, ai.NewRuntimeConfig(ai.Config{
		Provider:            ai.ProviderMock,
		EmbeddingProvider:   ai.ProviderOpenAI,
		EmbeddingModel:      "text-embedding-3-small",
		EmbeddingDimensions: 3,
		OpenAIAPIKey:        "test-key",
		OpenAIBaseURL:       embeddingServer.URL,
	}))
	handler.browserLogin = fakeBrowserLoginService{}
	router := testRouterForHandler(handler)

	now := time.Now().UTC()
	handler.mu.Lock()
	handler.knowledgeBases = append(handler.knowledgeBases, model.KnowledgeBase{
		ID:          "kb_campaign_vector",
		WorkspaceID: "wks_personal",
		Name:        "战役向量素材",
		Description: "用于验证战役扫描优先命中向量索引。",
		UpdatedAt:   now,
	})
	handler.knowledgeAssets = append(handler.knowledgeAssets, model.KnowledgeAsset{
		ID:               "kba_campaign_vector",
		WorkspaceID:      "wks_personal",
		KnowledgeBaseIDs: []string{"kb_campaign_vector"},
		Title:            "AI 写作课战役素材",
		Status:           "ready",
		UpdatedAt:        now,
	})
	handler.knowledgeChunks = append(handler.knowledgeChunks,
		model.KnowledgeChunk{
			ID:                  "kbc_campaign_vector_001",
			AssetID:             "kba_campaign_vector",
			WorkspaceID:         "wks_personal",
			KnowledgeBaseIDs:    []string{"kb_campaign_vector"},
			Title:               "AI 写作课试听转化",
			Content:             "AI 写作课面向个人创作者，核心转化目标是试听报名。",
			SearchText:          "AI 写作课 个人创作者 试听报名",
			Tags:                []string{"AI 写作课", "试听报名"},
			Metadata:            map[string]any{"type": "asset_chunk"},
			Enabled:             true,
			Embedding:           []float32{1, 0, 0},
			EmbeddingStatus:     "ready",
			EmbeddingProvider:   ai.ProviderOpenAI,
			EmbeddingModel:      "text-embedding-3-small",
			EmbeddingDimensions: 3,
			UpdatedAt:           now,
		},
		model.KnowledgeChunk{
			ID:                  "kbc_campaign_vector_002",
			AssetID:             "kba_campaign_vector",
			WorkspaceID:         "wks_personal",
			KnowledgeBaseIDs:    []string{"kb_campaign_vector"},
			Title:               "个人创作者报名动机",
			Content:             "个人创作者在未来两周关注可执行写作方法，适合用试听报名承接。",
			SearchText:          "个人创作者 未来两周 试听报名 写作方法",
			Tags:                []string{"个人创作者", "未来两周"},
			Metadata:            map[string]any{"type": "asset_chunk"},
			Enabled:             true,
			Embedding:           []float32{1, 0, 0},
			EmbeddingStatus:     "ready",
			EmbeddingProvider:   ai.ProviderOpenAI,
			EmbeddingModel:      "text-embedding-3-small",
			EmbeddingDimensions: 3,
			UpdatedAt:           now.Add(-time.Minute),
		},
		model.KnowledgeChunk{
			ID:                  "kbc_campaign_vector_003",
			AssetID:             "kba_campaign_vector",
			WorkspaceID:         "wks_personal",
			KnowledgeBaseIDs:    []string{"kb_campaign_vector"},
			Title:               "推广 AI 写作课证据",
			Content:             "推广 AI 写作课并获得试听报名时，应强调课程价值、报名路径和创作者实际收益。",
			SearchText:          "推广 AI 写作课 试听报名 课程价值 创作者收益",
			Tags:                []string{"推广", "课程价值"},
			Metadata:            map[string]any{"type": "asset_chunk"},
			Enabled:             true,
			Embedding:           []float32{1, 0, 0},
			EmbeddingStatus:     "ready",
			EmbeddingProvider:   ai.ProviderOpenAI,
			EmbeddingModel:      "text-embedding-3-small",
			EmbeddingDimensions: 3,
			UpdatedAt:           now.Add(-2 * time.Minute),
		},
	)
	handler.mu.Unlock()

	workflowID := createConfirmedCampaignKnowledgeWorkflowForTest(t, router)
	response := scanCampaignKnowledgeContextForTest(t, router, workflowID)
	candidate := campaignKnowledgeCandidateForTest(t, response.Candidates, "kb_campaign_vector")
	if candidate.RetrievalMode != "vector" && candidate.RetrievalMode != "hybrid" {
		t.Fatalf("retrievalMode = %q, want vector or hybrid; candidate=%#v", candidate.RetrievalMode, candidate)
	}
	if candidate.VectorScore <= 0 {
		t.Fatalf("vectorScore = %v, want positive; candidate=%#v", candidate.VectorScore, candidate)
	}
	if candidate.IndexCoverage.ReadyVectorChunks != 3 || candidate.IndexCoverage.TotalChunks != 3 {
		t.Fatalf("coverage = %#v, want three ready vector chunks", candidate.IndexCoverage)
	}
	if response.ScanAssessment.Status != "ready" || response.ScanAssessment.Confidence < 0.7 || response.ScanAssessment.RecommendedAction != "continue" {
		t.Fatalf("scanAssessment = %#v, want ready confidence", response.ScanAssessment)
	}
	if !handlerHasTokenUsageForProviderModel(handler, ai.ProviderOpenAI, "text-embedding-3-small") {
		t.Fatalf("query embedding token usage was not recorded: %#v", handler.tokenUsageEvents)
	}
}

func TestCampaignKnowledgeContextFallsBackToKeywordWhenEmbeddingProviderUnavailable(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	now := time.Now().UTC()

	handler.mu.Lock()
	handler.knowledgeBases = append(handler.knowledgeBases, model.KnowledgeBase{
		ID:          "kb_campaign_keyword",
		WorkspaceID: "wks_personal",
		Name:        "战役关键词素材",
		Description: "用于验证 embedding provider 不可用时关键词降级。",
		UpdatedAt:   now,
	})
	handler.knowledgeAssets = append(handler.knowledgeAssets, model.KnowledgeAsset{
		ID:               "kba_campaign_keyword",
		WorkspaceID:      "wks_personal",
		KnowledgeBaseIDs: []string{"kb_campaign_keyword"},
		Title:            "关键词战役素材",
		Status:           "ready",
		UpdatedAt:        now,
	})
	handler.knowledgeChunks = append(handler.knowledgeChunks, model.KnowledgeChunk{
		ID:               "kbc_campaign_keyword_001",
		AssetID:          "kba_campaign_keyword",
		WorkspaceID:      "wks_personal",
		KnowledgeBaseIDs: []string{"kb_campaign_keyword"},
		Title:            "AI 写作课关键词片段",
		Content:          "推广 AI 写作课，面向个人创作者，目标是试听报名。",
		SearchText:       "推广 AI 写作课 个人创作者 试听报名",
		Tags:             []string{"AI 写作课", "个人创作者"},
		Metadata:         map[string]any{"type": "asset_chunk"},
		Enabled:          false,
		EmbeddingStatus:  "disabled",
		UpdatedAt:        now,
	})
	handler.mu.Unlock()

	workflowID := createConfirmedCampaignKnowledgeWorkflowForTest(t, router)
	response := scanCampaignKnowledgeContextForTest(t, router, workflowID)
	candidate := campaignKnowledgeCandidateForTest(t, response.Candidates, "kb_campaign_keyword")
	if candidate.RetrievalMode != "keyword" {
		t.Fatalf("retrievalMode = %q, want keyword; candidate=%#v", candidate.RetrievalMode, candidate)
	}
	if candidate.VectorScore != 0 || candidate.KeywordScore <= 0 {
		t.Fatalf("scores = vector %v keyword %d, want keyword-only hit; candidate=%#v", candidate.VectorScore, candidate.KeywordScore, candidate)
	}
	if !stringSliceContainsSubstring(response.Warnings, "vector_unavailable") {
		t.Fatalf("warnings = %#v, want vector unavailable warning", response.Warnings)
	}
	if response.ScanAssessment.Status != "needs_more_facts" && response.ScanAssessment.Status != "insufficient_facts" {
		t.Fatalf("scanAssessment = %#v, want fallback not ready", response.ScanAssessment)
	}
	if response.ScanAssessment.Confidence >= 0.7 {
		t.Fatalf("fallback confidence = %v, want below ready threshold", response.ScanAssessment.Confidence)
	}
}

func TestCampaignKnowledgeContextHybridCoverageIncludesDisabledKeywordOnlyChunks(t *testing.T) {
	embeddingServer := newCampaignKnowledgeEmbeddingServer(t, []float32{1, 0, 0})
	defer embeddingServer.Close()

	handler := NewWorkspaceHandler(nil, ai.NewRuntimeConfig(ai.Config{
		Provider:            ai.ProviderMock,
		EmbeddingProvider:   ai.ProviderOpenAI,
		EmbeddingModel:      "text-embedding-3-small",
		EmbeddingDimensions: 3,
		OpenAIAPIKey:        "test-key",
		OpenAIBaseURL:       embeddingServer.URL,
	}))
	handler.browserLogin = fakeBrowserLoginService{}
	router := testRouterForHandler(handler)

	now := time.Now().UTC()
	handler.mu.Lock()
	handler.knowledgeBases = append(handler.knowledgeBases, model.KnowledgeBase{
		ID:          "kb_campaign_hybrid",
		WorkspaceID: "wks_personal",
		Name:        "战役混合素材",
		Description: "同时包含可向量检索和仅关键词检索的片段。",
		UpdatedAt:   now,
	})
	handler.knowledgeAssets = append(handler.knowledgeAssets, model.KnowledgeAsset{
		ID:               "kba_campaign_hybrid",
		WorkspaceID:      "wks_personal",
		KnowledgeBaseIDs: []string{"kb_campaign_hybrid"},
		Title:            "混合索引素材",
		Status:           "ready",
		UpdatedAt:        now,
	})
	handler.knowledgeChunks = append(handler.knowledgeChunks,
		model.KnowledgeChunk{
			ID:                  "kbc_campaign_hybrid_vector",
			AssetID:             "kba_campaign_hybrid",
			WorkspaceID:         "wks_personal",
			KnowledgeBaseIDs:    []string{"kb_campaign_hybrid"},
			Title:               "语义索引片段",
			Content:             "用户动机、转化阻力和课程价值主张的语义素材。",
			SearchText:          "用户动机 转化阻力 课程价值主张",
			Metadata:            map[string]any{"type": "asset_chunk"},
			Enabled:             true,
			Embedding:           []float32{1, 0, 0},
			EmbeddingStatus:     "ready",
			EmbeddingProvider:   ai.ProviderOpenAI,
			EmbeddingModel:      "text-embedding-3-small",
			EmbeddingDimensions: 3,
			UpdatedAt:           now,
		},
		model.KnowledgeChunk{
			ID:                  "kbc_campaign_hybrid_keyword",
			AssetID:             "kba_campaign_hybrid",
			WorkspaceID:         "wks_personal",
			KnowledgeBaseIDs:    []string{"kb_campaign_hybrid"},
			Title:               "禁用向量的基础片段",
			Content:             "推广 AI 写作课需要面向个人创作者强调试听报名路径。",
			SearchText:          "推广 AI 写作课 个人创作者 试听报名",
			Tags:                []string{"试听报名"},
			Metadata:            map[string]any{"type": "asset_chunk"},
			Enabled:             false,
			Embedding:           []float32{1, 0, 0},
			EmbeddingStatus:     "ready",
			EmbeddingProvider:   ai.ProviderOpenAI,
			EmbeddingModel:      "text-embedding-3-small",
			EmbeddingDimensions: 3,
			UpdatedAt:           now,
		},
	)
	handler.mu.Unlock()

	workflowID := createConfirmedCampaignKnowledgeWorkflowForTest(t, router)
	response := scanCampaignKnowledgeContextForTest(t, router, workflowID)
	candidate := campaignKnowledgeCandidateForTest(t, response.Candidates, "kb_campaign_hybrid")
	if candidate.RetrievalMode != "hybrid" {
		t.Fatalf("retrievalMode = %q, want hybrid; candidate=%#v", candidate.RetrievalMode, candidate)
	}
	if candidate.IndexCoverage.ReadyVectorChunks != 1 ||
		candidate.IndexCoverage.KeywordOnlyChunks != 1 ||
		candidate.IndexCoverage.TotalChunks != 2 {
		t.Fatalf("coverage = %#v, want one ready vector and one keyword-only chunk", candidate.IndexCoverage)
	}
	if candidate.VectorScore <= 0 || candidate.KeywordScore <= 0 {
		t.Fatalf("scores = vector %v keyword %d, want mixed evidence; candidate=%#v", candidate.VectorScore, candidate.KeywordScore, candidate)
	}
}

func TestCampaignKnowledgeContextContinueAcceptsArtifactAndAdvancesToAccountResource(t *testing.T) {
	embeddingServer := newCampaignKnowledgeEmbeddingServer(t, []float32{1, 0, 0})
	defer embeddingServer.Close()

	handler := NewWorkspaceHandler(nil, ai.NewRuntimeConfig(ai.Config{
		Provider:            ai.ProviderMock,
		EmbeddingProvider:   ai.ProviderOpenAI,
		EmbeddingModel:      "text-embedding-3-small",
		EmbeddingDimensions: 3,
		OpenAIAPIKey:        "test-key",
		OpenAIBaseURL:       embeddingServer.URL,
	}))
	handler.browserLogin = fakeBrowserLoginService{}
	router := testRouterForHandler(handler)

	now := time.Now().UTC()
	handler.mu.Lock()
	handler.knowledgeBases = append(handler.knowledgeBases, model.KnowledgeBase{
		ID:          "kb_campaign_continue",
		WorkspaceID: "wks_personal",
		Name:        "继续流程素材",
		UpdatedAt:   now,
	})
	handler.knowledgeAssets = append(handler.knowledgeAssets, model.KnowledgeAsset{
		ID:               "kba_campaign_continue",
		WorkspaceID:      "wks_personal",
		KnowledgeBaseIDs: []string{"kb_campaign_continue"},
		Title:            "继续流程素材",
		Status:           "ready",
		UpdatedAt:        now,
	})
	handler.knowledgeChunks = append(handler.knowledgeChunks, model.KnowledgeChunk{
		ID:                  "kbc_campaign_continue_001",
		AssetID:             "kba_campaign_continue",
		WorkspaceID:         "wks_personal",
		KnowledgeBaseIDs:    []string{"kb_campaign_continue"},
		Title:               "AI 写作课试听转化",
		Content:             "AI 写作课面向个人创作者，核心转化目标是试听报名。",
		SearchText:          "AI 写作课 个人创作者 试听报名",
		Tags:                []string{"AI 写作课", "个人创作者", "试听报名"},
		Metadata:            map[string]any{"type": "asset_chunk"},
		Enabled:             true,
		Embedding:           []float32{1, 0, 0},
		EmbeddingStatus:     "ready",
		EmbeddingProvider:   ai.ProviderOpenAI,
		EmbeddingModel:      "text-embedding-3-small",
		EmbeddingDimensions: 3,
		UpdatedAt:           now,
	})
	handler.accounts = append(handler.accounts, model.MediaAccount{
		ID:                  "acc_campaign_continue",
		WorkspaceID:         "wks_personal",
		PlatformID:          "plt_toutiao",
		Name:                "AI 写作课头条号",
		ExternalID:          "ai-writing-course",
		LoginMethod:         "manual",
		Status:              "connected",
		OperatingRole:       "primary",
		Positioning:         "AI 写作课与个人创作者增长",
		TargetAudience:      "个人创作者",
		ContentCategories:   []string{"AI 写作课", "个人创作者"},
		HealthStatus:        "healthy",
		AuthorizationScopes: []string{"publish"},
		LastSyncStatus:      "never_synced",
		MatrixMetadata:      map[string]any{},
		LastCheckedAt:       now,
	})
	handler.mu.Unlock()

	workflowID := createConfirmedCampaignKnowledgeWorkflowForTest(t, router)
	_ = scanCampaignKnowledgeContextForTest(t, router, workflowID)
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaign-workflows/%s/knowledge-context/continue", workflowID), bytes.NewBufferString(`{"metadata":{"uiSource":"test"}}`))
	setWorkspaceJSONHeaders(req)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("continue status = %d body=%s", rec.Code, rec.Body.String())
	}
	var response campaignKnowledgeContextWorkflowResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode continue response: %v", err)
	}
	if response.Workflow.CurrentNodeKey != "account_resource_selection" ||
		response.Node.NodeKey != "account_resource_selection" ||
		response.Node.Status != model.CampaignWorkflowNodePending {
		t.Fatalf("workflow did not advance to account resource node: workflow=%#v node=%#v", response.Workflow, response.Node)
	}
	if response.Artifact.Status != model.CampaignWorkflowArtifactAccepted {
		t.Fatalf("knowledge artifact status = %s, want accepted", response.Artifact.Status)
	}

	handler.mu.RLock()
	knowledgeNode, _ := handler.campaignWorkflowNodeByKey("wks_personal", workflowID, "knowledge_context_selection")
	handler.mu.RUnlock()
	if knowledgeNode.Status != model.CampaignWorkflowNodeCompleted {
		t.Fatalf("knowledge node status = %s, want completed", knowledgeNode.Status)
	}

	accountScan := scanCampaignAccountResourceForTest(t, router, workflowID)
	if accountScan.Workflow.CurrentNodeKey != "account_resource_selection" ||
		accountScan.Node.Status != model.CampaignWorkflowNodeWaitingUser ||
		accountScan.Artifact.ArtifactType != "campaign_account_resource" {
		t.Fatalf("account scan response invalid: workflow=%#v node=%#v artifact=%#v", accountScan.Workflow, accountScan.Node, accountScan.Artifact)
	}
	if !containsString(accountScan.RecommendedAccountIDs, "acc_campaign_continue") {
		t.Fatalf("recommended accounts = %#v, want acc_campaign_continue", accountScan.RecommendedAccountIDs)
	}
	if accountScan.Readiness.Status != "ready" || accountScan.Readiness.Confidence < 0.7 {
		t.Fatalf("account readiness = %#v, want ready", accountScan.Readiness)
	}

	continueAccountReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaign-workflows/%s/account-resource/continue", workflowID), bytes.NewBufferString(`{"metadata":{"uiSource":"test"}}`))
	setWorkspaceJSONHeaders(continueAccountReq)
	continueAccountRec := httptest.NewRecorder()
	router.ServeHTTP(continueAccountRec, continueAccountReq)
	if continueAccountRec.Code != http.StatusOK {
		t.Fatalf("continue account status = %d body=%s", continueAccountRec.Code, continueAccountRec.Body.String())
	}
	var accountContinue campaignAccountResourceWorkflowResponse
	if err := json.Unmarshal(continueAccountRec.Body.Bytes(), &accountContinue); err != nil {
		t.Fatalf("decode account continue response: %v", err)
	}
	if accountContinue.Workflow.CurrentNodeKey != "content_plan" ||
		accountContinue.Node.NodeKey != "content_plan" ||
		accountContinue.Node.Status != model.CampaignWorkflowNodePending {
		t.Fatalf("workflow did not advance to content plan: workflow=%#v node=%#v", accountContinue.Workflow, accountContinue.Node)
	}
	if accountContinue.Artifact.Status != model.CampaignWorkflowArtifactAccepted {
		t.Fatalf("account artifact status = %s, want accepted", accountContinue.Artifact.Status)
	}

	contentPlan := createCampaignContentPlanForTest(t, router, workflowID)
	if contentPlan.Workflow.CurrentNodeKey != "content_plan" ||
		contentPlan.Node.NodeKey != "content_plan" ||
		contentPlan.Node.Status != model.CampaignWorkflowNodeWaitingUser ||
		contentPlan.Artifact.ArtifactType != "campaign_content_plan" ||
		contentPlan.Artifact.Status != model.CampaignWorkflowArtifactActive {
		t.Fatalf("content plan response invalid: workflow=%#v node=%#v artifact=%#v", contentPlan.Workflow, contentPlan.Node, contentPlan.Artifact)
	}
	if len(contentPlan.Plan.Items) == 0 {
		t.Fatalf("content plan items are empty: %#v", contentPlan.Plan)
	}
	if !containsString(contentPlan.Plan.Items[0].AccountIDs, "acc_campaign_continue") {
		t.Fatalf("content plan first item accounts = %#v, want acc_campaign_continue", contentPlan.Plan.Items[0].AccountIDs)
	}
	contentPlan = expandCampaignContentPlanArtifactForTest(t, handler, contentPlan, 7)

	continueContentReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaign-workflows/%s/content-plan/continue", workflowID), bytes.NewBufferString(`{"metadata":{"uiSource":"test"}}`))
	setWorkspaceJSONHeaders(continueContentReq)
	continueContentRec := httptest.NewRecorder()
	router.ServeHTTP(continueContentRec, continueContentReq)
	if continueContentRec.Code != http.StatusOK {
		t.Fatalf("continue content plan status = %d body=%s", continueContentRec.Code, continueContentRec.Body.String())
	}
	var contentContinue campaignContentPlanWorkflowResponse
	if err := json.Unmarshal(continueContentRec.Body.Bytes(), &contentContinue); err != nil {
		t.Fatalf("decode content continue response: %v", err)
	}
	if contentContinue.Workflow.Status != model.CampaignWorkflowRunning ||
		contentContinue.Workflow.CurrentNodeKey != "content_materialization" ||
		contentContinue.Node.NodeKey != "content_materialization" ||
		contentContinue.Node.Status != model.CampaignWorkflowNodePending ||
		contentContinue.Artifact.Status != model.CampaignWorkflowArtifactAccepted {
		t.Fatalf("content plan did not advance to materialization: workflow=%#v node=%#v artifact=%#v", contentContinue.Workflow, contentContinue.Node, contentContinue.Artifact)
	}

	materializeReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaign-workflows/%s/content-materialization", workflowID), bytes.NewBufferString(`{"metadata":{"uiSource":"test"}}`))
	setWorkspaceJSONHeaders(materializeReq)
	materializeRec := httptest.NewRecorder()
	router.ServeHTTP(materializeRec, materializeReq)
	if materializeRec.Code != http.StatusCreated {
		t.Fatalf("materialize content status = %d body=%s", materializeRec.Code, materializeRec.Body.String())
	}
	var materialized campaignContentMaterializationWorkflowResponse
	if err := json.Unmarshal(materializeRec.Body.Bytes(), &materialized); err != nil {
		t.Fatalf("decode materialize response: %v", err)
	}
	if materialized.Workflow.Status != model.CampaignWorkflowRunning ||
		materialized.Workflow.CurrentNodeKey != "content_generation" ||
		materialized.Workflow.CampaignID == "" ||
		materialized.Node.Status != model.CampaignWorkflowNodeCompleted ||
		materialized.Artifact.ArtifactType != "campaign_content_materialization" ||
		materialized.Artifact.Status != model.CampaignWorkflowArtifactAccepted {
		t.Fatalf("content materialization did not advance to content generation: workflow=%#v node=%#v artifact=%#v", materialized.Workflow, materialized.Node, materialized.Artifact)
	}
	if materialized.Campaign.ID == "" || materialized.Campaign.ContentQuota != len(contentPlan.Plan.Items) {
		t.Fatalf("materialized campaign invalid: %#v", materialized.Campaign)
	}
	if materialized.Result.CreatedTopicCount != len(contentPlan.Plan.Items) ||
		materialized.Result.CreatedCalendarItemCount != len(contentPlan.Plan.Items) {
		t.Fatalf("materialized result counts invalid: %#v", materialized.Result)
	}
	if len(materialized.Result.CalendarItems) == 0 || materialized.Result.CalendarItems[0].MediaAccountID != "acc_campaign_continue" {
		t.Fatalf("materialized calendar items invalid: %#v", materialized.Result.CalendarItems)
	}

	contentGenerationReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaign-workflows/%s/content-generation", workflowID), bytes.NewBufferString(`{"knowledgeBaseIds":["kb_campaign_continue"],"metadata":{"uiSource":"test"}}`))
	setWorkspaceJSONHeaders(contentGenerationReq)
	contentGenerationRec := httptest.NewRecorder()
	router.ServeHTTP(contentGenerationRec, contentGenerationReq)
	if contentGenerationRec.Code != http.StatusOK {
		t.Fatalf("content generation status = %d body=%s", contentGenerationRec.Code, contentGenerationRec.Body.String())
	}
	var contentGeneration campaignContentGenerationWorkflowResponse
	if err := json.Unmarshal(contentGenerationRec.Body.Bytes(), &contentGeneration); err != nil {
		t.Fatalf("decode content generation response: %v", err)
	}
	if contentGeneration.Workflow.Status != model.CampaignWorkflowWaitingUser ||
		contentGeneration.Workflow.CurrentNodeKey != "content_generation" ||
		contentGeneration.Node.NodeKey != "content_generation" ||
		contentGeneration.Node.Status != model.CampaignWorkflowNodeWaitingUser ||
		contentGeneration.Artifact.ArtifactType != "campaign_content_generation" ||
		contentGeneration.Artifact.Status != model.CampaignWorkflowArtifactActive ||
		len(contentGeneration.GeneratedItems) != len(materialized.Result.CalendarItems) {
		t.Fatalf("content generation response invalid: workflow=%#v node=%#v artifact=%#v items=%d", contentGeneration.Workflow, contentGeneration.Node, contentGeneration.Artifact, len(contentGeneration.GeneratedItems))
	}
	if contentGeneration.GeneratedItems[0].Content.ID == "" {
		t.Fatalf("generated content missing id: %#v", contentGeneration.GeneratedItems[0])
	}

	confirmContentReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaign-workflows/%s/content-generation/confirm", workflowID), bytes.NewBufferString(`{"metadata":{"uiSource":"test"}}`))
	setWorkspaceJSONHeaders(confirmContentReq)
	confirmContentRec := httptest.NewRecorder()
	router.ServeHTTP(confirmContentRec, confirmContentReq)
	if confirmContentRec.Code != http.StatusOK {
		t.Fatalf("confirm content generation status = %d body=%s", confirmContentRec.Code, confirmContentRec.Body.String())
	}
	var contentConfirmed campaignContentGenerationWorkflowResponse
	if err := json.Unmarshal(confirmContentRec.Body.Bytes(), &contentConfirmed); err != nil {
		t.Fatalf("decode content generation confirmation response: %v", err)
	}
	if contentConfirmed.Workflow.Status != model.CampaignWorkflowRunning ||
		contentConfirmed.Workflow.CurrentNodeKey != "publish_plan" ||
		contentConfirmed.Node.NodeKey != "publish_plan" ||
		contentConfirmed.Node.Status != model.CampaignWorkflowNodePending ||
		contentConfirmed.Artifact.Status != model.CampaignWorkflowArtifactAccepted {
		t.Fatalf("content generation confirmation did not advance to publish plan: workflow=%#v node=%#v artifact=%#v", contentConfirmed.Workflow, contentConfirmed.Node, contentConfirmed.Artifact)
	}
	firstGenerated := contentGeneration.GeneratedItems[0]
	handler.mu.RLock()
	confirmedItem, confirmedItemOK := handler.campaignCalendarItemByID("wks_personal", materialized.Campaign.ID, firstGenerated.CalendarItem.ID)
	confirmedContentOK := hasContent(handler.contents, "wks_personal", firstGenerated.Content.ID)
	handler.mu.RUnlock()
	if !confirmedItemOK || !confirmedContentOK || confirmedItem.ContentID != firstGenerated.Content.ID || confirmedItem.ApprovalStatus != "approved" {
		t.Fatalf("confirmed content was not bound and approved: item=%#v contentOK=%v", confirmedItem, confirmedContentOK)
	}

	publishPlanReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaign-workflows/%s/publish-plan", workflowID), bytes.NewBufferString(`{"metadata":{"uiSource":"test"}}`))
	setWorkspaceJSONHeaders(publishPlanReq)
	publishPlanRec := httptest.NewRecorder()
	router.ServeHTTP(publishPlanRec, publishPlanReq)
	if publishPlanRec.Code != http.StatusOK {
		t.Fatalf("publish plan status = %d body=%s", publishPlanRec.Code, publishPlanRec.Body.String())
	}
	var publishPlan campaignPublishPlanWorkflowResponse
	if err := json.Unmarshal(publishPlanRec.Body.Bytes(), &publishPlan); err != nil {
		t.Fatalf("decode publish plan response: %v", err)
	}
	readyPublishItems := 0
	for _, item := range publishPlan.PlanItems {
		if item.Ready {
			readyPublishItems++
		}
	}
	if publishPlan.Workflow.Status != model.CampaignWorkflowWaitingUser ||
		publishPlan.Workflow.CurrentNodeKey != "publish_plan" ||
		publishPlan.Node.NodeKey != "publish_plan" ||
		publishPlan.Node.Status != model.CampaignWorkflowNodeWaitingUser ||
		publishPlan.Artifact.ArtifactType != "campaign_publish_plan" ||
		publishPlan.Artifact.Status != model.CampaignWorkflowArtifactActive ||
		readyPublishItems != len(materialized.Result.CalendarItems) {
		t.Fatalf("publish plan response invalid: workflow=%#v node=%#v artifact=%#v ready=%d items=%#v", publishPlan.Workflow, publishPlan.Node, publishPlan.Artifact, readyPublishItems, publishPlan.PlanItems)
	}

	confirmPublishPlanReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaign-workflows/%s/publish-plan/confirm", workflowID), bytes.NewBufferString(`{"metadata":{"uiSource":"test"}}`))
	setWorkspaceJSONHeaders(confirmPublishPlanReq)
	confirmPublishPlanRec := httptest.NewRecorder()
	router.ServeHTTP(confirmPublishPlanRec, confirmPublishPlanReq)
	if confirmPublishPlanRec.Code != http.StatusCreated {
		t.Fatalf("confirm publish plan status = %d body=%s", confirmPublishPlanRec.Code, confirmPublishPlanRec.Body.String())
	}
	var publishMaterialized campaignPublishMaterializationWorkflowResponse
	if err := json.Unmarshal(confirmPublishPlanRec.Body.Bytes(), &publishMaterialized); err != nil {
		t.Fatalf("decode publish materialization response: %v", err)
	}
	if publishMaterialized.Workflow.Status != model.CampaignWorkflowCompleted ||
		publishMaterialized.Workflow.CurrentNodeKey != "publish_plan" ||
		publishMaterialized.Node.NodeKey != "publish_plan" ||
		publishMaterialized.Node.Status != model.CampaignWorkflowNodeCompleted ||
		publishMaterialized.Artifact.ArtifactType != "campaign_publish_materialization" ||
		publishMaterialized.Artifact.Status != model.CampaignWorkflowArtifactAccepted ||
		len(publishMaterialized.Result) != readyPublishItems {
		t.Fatalf("publish materialization response invalid: workflow=%#v node=%#v artifact=%#v result=%#v", publishMaterialized.Workflow, publishMaterialized.Node, publishMaterialized.Artifact, publishMaterialized.Result)
	}
	firstScheduled := publishMaterialized.Result[0]
	handler.mu.RLock()
	scheduledItem, scheduledItemOK := handler.campaignCalendarItemByID("wks_personal", materialized.Campaign.ID, firstScheduled.CalendarItem.ID)
	scheduleOK := false
	for _, schedule := range handler.schedules {
		if schedule.WorkspaceID == "wks_personal" && schedule.ID == firstScheduled.Schedule.ID {
			scheduleOK = true
			break
		}
	}
	jobOK := false
	for _, job := range handler.jobs {
		if job.WorkspaceID == "wks_personal" && job.ID == firstScheduled.Job.ID {
			jobOK = true
			break
		}
	}
	handler.mu.RUnlock()
	if !scheduledItemOK || !scheduleOK || !jobOK || scheduledItem.Status != model.CampaignCalendarScheduled || scheduledItem.PublishScheduleID != firstScheduled.Schedule.ID || scheduledItem.PublishJobID != firstScheduled.Job.ID {
		t.Fatalf("publish plan confirmation did not persist schedule/job links: item=%#v scheduleOK=%v jobOK=%v result=%#v", scheduledItem, scheduleOK, jobOK, firstScheduled)
	}
}

func TestCampaignPublishPlanReturnsBlockedDraftWhenNoCalendarItemsReady(t *testing.T) {
	embeddingServer := newCampaignKnowledgeEmbeddingServer(t, []float32{1, 0, 0})
	defer embeddingServer.Close()

	handler := NewWorkspaceHandler(nil, ai.NewRuntimeConfig(ai.Config{
		Provider:            ai.ProviderMock,
		EmbeddingProvider:   ai.ProviderOpenAI,
		EmbeddingModel:      "text-embedding-3-small",
		EmbeddingDimensions: 3,
		OpenAIAPIKey:        "test-key",
		OpenAIBaseURL:       embeddingServer.URL,
	}))
	handler.browserLogin = fakeBrowserLoginService{}
	router := testRouterForHandler(handler)

	now := time.Now().UTC()
	handler.mu.Lock()
	handler.knowledgeBases = append(handler.knowledgeBases, model.KnowledgeBase{
		ID:          "kb_campaign_blocked_publish",
		WorkspaceID: "wks_personal",
		Name:        "阻塞发布计划素材",
		UpdatedAt:   now,
	})
	handler.mu.Unlock()

	workflowID := createConfirmedCampaignKnowledgeWorkflowForTest(t, router)
	_, materialized := advanceCampaignWorkflowToPublishPlanForTest(t, router, handler, workflowID, "")

	handler.mu.Lock()
	for index := range handler.campaignCalendarItems {
		if handler.campaignCalendarItems[index].WorkspaceID == "wks_personal" &&
			handler.campaignCalendarItems[index].CampaignID == materialized.Campaign.ID {
			handler.campaignCalendarItems[index].MediaAccountID = ""
			handler.campaignCalendarItems[index].UpdatedAt = now
		}
	}
	handler.mu.Unlock()

	publishPlanReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaign-workflows/%s/publish-plan", workflowID), bytes.NewBufferString(`{"metadata":{"uiSource":"test"}}`))
	setWorkspaceJSONHeaders(publishPlanReq)
	publishPlanRec := httptest.NewRecorder()
	router.ServeHTTP(publishPlanRec, publishPlanReq)
	if publishPlanRec.Code != http.StatusOK {
		t.Fatalf("publish plan status = %d body=%s", publishPlanRec.Code, publishPlanRec.Body.String())
	}
	var publishPlan campaignPublishPlanWorkflowResponse
	if err := json.Unmarshal(publishPlanRec.Body.Bytes(), &publishPlan); err != nil {
		t.Fatalf("decode publish plan response: %v", err)
	}
	readyPublishItems := 0
	blockedByAccount := 0
	for _, item := range publishPlan.PlanItems {
		if item.Ready {
			readyPublishItems++
		}
		if containsString(item.Blockers, "missing_media_account") {
			blockedByAccount++
		}
	}
	if publishPlan.Workflow.Status != model.CampaignWorkflowWaitingUser ||
		publishPlan.Node.Status != model.CampaignWorkflowNodeWaitingUser ||
		readyPublishItems != 0 ||
		blockedByAccount != len(materialized.Result.CalendarItems) {
		t.Fatalf("blocked publish plan invalid: workflow=%#v node=%#v ready=%d blockedByAccount=%d items=%#v", publishPlan.Workflow, publishPlan.Node, readyPublishItems, blockedByAccount, publishPlan.PlanItems)
	}
}

func newCampaignKnowledgeEmbeddingServer(t *testing.T, embedding []float32) *httptest.Server {
	t.Helper()
	data, err := json.Marshal(embedding)
	if err != nil {
		t.Fatalf("marshal embedding: %v", err)
	}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/embeddings" {
			t.Fatalf("embedding path = %s, want /embeddings", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"model":"text-embedding-3-small","data":[{"embedding":%s}],"usage":{"input_tokens":5,"output_tokens":0,"total_tokens":5}}`, string(data))
	}))
}

func createConfirmedCampaignKnowledgeWorkflowForTest(t *testing.T, router *gin.Engine) string {
	t.Helper()
	body := bytes.NewBufferString(`{"goalInput":"我想在未来两周推广 AI 写作课，面向个人创作者，目标是试听报名。","automationMode":"semi_auto"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/campaign-workflows/goal-briefs", body)
	setWorkspaceJSONHeaders(req)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)
	if resp.Code != http.StatusCreated {
		t.Fatalf("create campaign goal brief workflow status = %d body=%s", resp.Code, resp.Body.String())
	}
	var created struct {
		Workflow model.CampaignWorkflow `json:"workflow"`
	}
	if err := json.Unmarshal(resp.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode workflow response: %v", err)
	}
	if created.Workflow.ID == "" {
		t.Fatalf("created workflow missing id: %#v", created.Workflow)
	}

	confirmBody := bytes.NewBufferString(`{"brief":{"objective":"推广 AI 写作课并获得试听报名","targetAudiences":["个人创作者"],"products":["AI 写作课"],"period":"未来两周","successMetrics":["试听报名"]}}`)
	confirmReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaign-workflows/%s/goal-briefs/confirm", created.Workflow.ID), confirmBody)
	setWorkspaceJSONHeaders(confirmReq)
	confirmResp := httptest.NewRecorder()
	router.ServeHTTP(confirmResp, confirmReq)
	if confirmResp.Code != http.StatusOK {
		t.Fatalf("confirm campaign goal brief status = %d body=%s", confirmResp.Code, confirmResp.Body.String())
	}
	return created.Workflow.ID
}

func scanCampaignKnowledgeContextForTest(t *testing.T, router *gin.Engine, workflowID string) campaignKnowledgeContextWorkflowResponse {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaign-workflows/%s/knowledge-context", workflowID), bytes.NewBufferString(`{}`))
	setWorkspaceJSONHeaders(req)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)
	if resp.Code != http.StatusOK {
		t.Fatalf("knowledge context status = %d body=%s", resp.Code, resp.Body.String())
	}
	var response campaignKnowledgeContextWorkflowResponse
	if err := json.Unmarshal(resp.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode knowledge context response: %v", err)
	}
	return response
}

func scanCampaignAccountResourceForTest(t *testing.T, router *gin.Engine, workflowID string) campaignAccountResourceWorkflowResponse {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaign-workflows/%s/account-resource", workflowID), bytes.NewBufferString(`{}`))
	setWorkspaceJSONHeaders(req)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)
	if resp.Code != http.StatusOK {
		t.Fatalf("account resource status = %d body=%s", resp.Code, resp.Body.String())
	}
	var response campaignAccountResourceWorkflowResponse
	if err := json.Unmarshal(resp.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode account resource response: %v", err)
	}
	return response
}

func createCampaignContentPlanForTest(t *testing.T, router *gin.Engine, workflowID string) campaignContentPlanWorkflowResponse {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaign-workflows/%s/content-plan", workflowID), bytes.NewBufferString(`{}`))
	setWorkspaceJSONHeaders(req)
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, req)
	if resp.Code != http.StatusOK {
		t.Fatalf("content plan status = %d body=%s", resp.Code, resp.Body.String())
	}
	var response campaignContentPlanWorkflowResponse
	if err := json.Unmarshal(resp.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode content plan response: %v", err)
	}
	return response
}

func expandCampaignContentPlanArtifactForTest(t *testing.T, handler *WorkspaceHandler, response campaignContentPlanWorkflowResponse, itemCount int) campaignContentPlanWorkflowResponse {
	t.Helper()
	if itemCount <= len(response.Plan.Items) {
		return response
	}
	if len(response.Plan.Items) == 0 {
		t.Fatalf("cannot expand empty campaign content plan")
	}
	base := response.Plan.Items[0]
	items := append([]ai.CampaignContentPlanItem{}, response.Plan.Items...)
	for len(items) < itemCount {
		index := len(items)
		item := base
		item.ClientID = fmt.Sprintf("expanded_content_item_%d", index+1)
		item.Title = fmt.Sprintf("%s %d", base.Title, index+1)
		item.Angle = fmt.Sprintf("%s（扩展任务 %d）", base.Angle, index+1)
		items = append(items, item)
	}
	response.Plan.Items = items
	response.Artifact.Content["plan"] = response.Plan
	response.Artifact.Content["contentPlanItemCount"] = len(items)

	handler.mu.Lock()
	handler.replaceCampaignWorkflowArtifactLocked(response.Artifact)
	handler.mu.Unlock()
	return response
}

func advanceCampaignWorkflowToPublishPlanForTest(t *testing.T, router *gin.Engine, handler *WorkspaceHandler, workflowID string, knowledgeBaseID string) (campaignContentGenerationWorkflowResponse, campaignContentMaterializationWorkflowResponse) {
	t.Helper()

	_ = scanCampaignKnowledgeContextForTest(t, router, workflowID)
	continueKnowledgeReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaign-workflows/%s/knowledge-context/continue", workflowID), bytes.NewBufferString(`{"metadata":{"uiSource":"test"}}`))
	setWorkspaceJSONHeaders(continueKnowledgeReq)
	continueKnowledgeRec := httptest.NewRecorder()
	router.ServeHTTP(continueKnowledgeRec, continueKnowledgeReq)
	if continueKnowledgeRec.Code != http.StatusOK {
		t.Fatalf("continue knowledge status = %d body=%s", continueKnowledgeRec.Code, continueKnowledgeRec.Body.String())
	}

	_ = scanCampaignAccountResourceForTest(t, router, workflowID)
	continueAccountReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaign-workflows/%s/account-resource/continue", workflowID), bytes.NewBufferString(`{"metadata":{"uiSource":"test"}}`))
	setWorkspaceJSONHeaders(continueAccountReq)
	continueAccountRec := httptest.NewRecorder()
	router.ServeHTTP(continueAccountRec, continueAccountReq)
	if continueAccountRec.Code != http.StatusOK {
		t.Fatalf("continue account status = %d body=%s", continueAccountRec.Code, continueAccountRec.Body.String())
	}

	contentPlan := createCampaignContentPlanForTest(t, router, workflowID)
	continueContentReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaign-workflows/%s/content-plan/continue", workflowID), bytes.NewBufferString(`{"metadata":{"uiSource":"test"}}`))
	setWorkspaceJSONHeaders(continueContentReq)
	continueContentRec := httptest.NewRecorder()
	router.ServeHTTP(continueContentRec, continueContentReq)
	if continueContentRec.Code != http.StatusOK {
		t.Fatalf("continue content plan status = %d body=%s", continueContentRec.Code, continueContentRec.Body.String())
	}
	if contentPlan.Workflow.ID == "" {
		t.Fatalf("content plan response missing workflow id: %#v", contentPlan.Workflow)
	}

	materializeReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaign-workflows/%s/content-materialization", workflowID), bytes.NewBufferString(`{"metadata":{"uiSource":"test"}}`))
	setWorkspaceJSONHeaders(materializeReq)
	materializeRec := httptest.NewRecorder()
	router.ServeHTTP(materializeRec, materializeReq)
	if materializeRec.Code != http.StatusCreated {
		t.Fatalf("materialize content status = %d body=%s", materializeRec.Code, materializeRec.Body.String())
	}
	var materialized campaignContentMaterializationWorkflowResponse
	if err := json.Unmarshal(materializeRec.Body.Bytes(), &materialized); err != nil {
		t.Fatalf("decode materialize response: %v", err)
	}

	body := `{"metadata":{"uiSource":"test"}}`
	if strings.TrimSpace(knowledgeBaseID) != "" {
		body = fmt.Sprintf(`{"knowledgeBaseIds":["%s"],"metadata":{"uiSource":"test"}}`, knowledgeBaseID)
	}
	contentGenerationReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaign-workflows/%s/content-generation", workflowID), bytes.NewBufferString(body))
	setWorkspaceJSONHeaders(contentGenerationReq)
	contentGenerationRec := httptest.NewRecorder()
	router.ServeHTTP(contentGenerationRec, contentGenerationReq)
	if contentGenerationRec.Code != http.StatusOK {
		t.Fatalf("content generation status = %d body=%s", contentGenerationRec.Code, contentGenerationRec.Body.String())
	}
	var contentGeneration campaignContentGenerationWorkflowResponse
	if err := json.Unmarshal(contentGenerationRec.Body.Bytes(), &contentGeneration); err != nil {
		t.Fatalf("decode content generation response: %v", err)
	}

	confirmContentReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaign-workflows/%s/content-generation/confirm", workflowID), bytes.NewBufferString(`{"metadata":{"uiSource":"test"}}`))
	setWorkspaceJSONHeaders(confirmContentReq)
	confirmContentRec := httptest.NewRecorder()
	router.ServeHTTP(confirmContentRec, confirmContentReq)
	if confirmContentRec.Code != http.StatusOK {
		t.Fatalf("confirm content generation status = %d body=%s", confirmContentRec.Code, confirmContentRec.Body.String())
	}

	return contentGeneration, materialized
}

func campaignKnowledgeCandidateForTest(t *testing.T, candidates []ai.CampaignKnowledgeCandidate, knowledgeBaseID string) ai.CampaignKnowledgeCandidate {
	t.Helper()
	for _, candidate := range candidates {
		if candidate.KnowledgeBaseID == knowledgeBaseID {
			return candidate
		}
	}
	t.Fatalf("candidate %s not found in %#v", knowledgeBaseID, candidates)
	return ai.CampaignKnowledgeCandidate{}
}

func handlerHasTokenUsageForProviderModel(handler *WorkspaceHandler, provider string, modelName string) bool {
	handler.mu.RLock()
	defer handler.mu.RUnlock()
	for _, event := range handler.tokenUsageEvents {
		if event.Provider == provider && event.Model == modelName {
			return true
		}
	}
	return false
}

func stringSliceContainsSubstring(values []string, needle string) bool {
	for _, value := range values {
		if strings.Contains(value, needle) {
			return true
		}
	}
	return false
}

func TestCampaignAgentSessionControlsGoalBriefWorkflow(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()

	sessionReq := httptest.NewRequest(http.MethodPost, "/api/agent-sessions", bytes.NewBufferString(`{
		"agentKey": "campaign_agent",
		"surface": "campaigns",
		"entryIntent": "campaign.create"
	}`))
	setWorkspaceJSONHeaders(sessionReq)
	sessionResp := httptest.NewRecorder()
	router.ServeHTTP(sessionResp, sessionReq)
	if sessionResp.Code != http.StatusCreated {
		t.Fatalf("create agent session status = %d body=%s", sessionResp.Code, sessionResp.Body.String())
	}
	var sessionCreated struct {
		Session  model.AgentSession   `json:"session"`
		Messages []model.AgentMessage `json:"messages"`
	}
	if err := json.Unmarshal(sessionResp.Body.Bytes(), &sessionCreated); err != nil {
		t.Fatalf("decode agent session: %v", err)
	}
	if sessionCreated.Session.CurrentNodeKey != "goal_intake" || !containsString(sessionCreated.Session.AllowedActions, "submit_goal") {
		t.Fatalf("agent session did not enter goal intake: %#v", sessionCreated.Session)
	}
	if len(sessionCreated.Messages) != 1 || sessionCreated.Messages[0].ActorType != model.AgentMessageActorAI {
		t.Fatalf("agent prompt message missing: %#v", sessionCreated.Messages)
	}

	body := bytes.NewBufferString(fmt.Sprintf(`{
		"agentSessionId": %q,
		"goalInput": "我要推广企业知识库产品，面向成长型团队，目标是预约演示。"
	}`, sessionCreated.Session.ID))
	goalReq := httptest.NewRequest(http.MethodPost, "/api/campaign-workflows/goal-briefs", body)
	setWorkspaceJSONHeaders(goalReq)
	goalResp := httptest.NewRecorder()
	router.ServeHTTP(goalResp, goalReq)
	if goalResp.Code != http.StatusCreated {
		t.Fatalf("create campaign goal brief with agent status = %d body=%s", goalResp.Code, goalResp.Body.String())
	}
	var created struct {
		Workflow      model.CampaignWorkflow         `json:"workflow"`
		Node          model.CampaignWorkflowNode     `json:"node"`
		AgentSession  *model.AgentSession            `json:"agentSession"`
		AgentMessages []model.AgentMessage           `json:"agentMessages"`
		Artifact      model.CampaignWorkflowArtifact `json:"artifact"`
	}
	if err := json.Unmarshal(goalResp.Body.Bytes(), &created); err != nil {
		t.Fatalf("decode campaign goal brief response: %v", err)
	}
	if created.Workflow.AgentSessionID != sessionCreated.Session.ID || created.Workflow.WorkflowDefinitionKey != "campaign_creation_v1" {
		t.Fatalf("workflow was not bound to agent session: %#v", created.Workflow)
	}
	if created.AgentSession == nil || created.AgentSession.ActiveWorkflowID != created.Workflow.ID || created.AgentSession.CurrentNodeKey != "goal_brief" {
		t.Fatalf("agent session did not bind workflow: %#v", created.AgentSession)
	}
	if !containsString(created.AgentSession.AllowedActions, "confirm") || len(created.AgentMessages) != 2 {
		t.Fatalf("agent controlled actions/messages missing: session=%#v messages=%#v", created.AgentSession, created.AgentMessages)
	}

	hideReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/agent-sessions/%s/hide", sessionCreated.Session.ID), bytes.NewBufferString(`{}`))
	setWorkspaceJSONHeaders(hideReq)
	hideResp := httptest.NewRecorder()
	router.ServeHTTP(hideResp, hideReq)
	if hideResp.Code != http.StatusOK {
		t.Fatalf("hide agent session status = %d body=%s", hideResp.Code, hideResp.Body.String())
	}
	var hidden struct {
		Session        model.AgentSession     `json:"session"`
		ActiveWorkflow model.CampaignWorkflow `json:"activeWorkflow"`
	}
	if err := json.Unmarshal(hideResp.Body.Bytes(), &hidden); err != nil {
		t.Fatalf("decode hidden agent session: %v", err)
	}
	if hidden.Session.WindowState != model.AgentSessionWindowHidden {
		t.Fatalf("session was not hidden: %#v", hidden.Session)
	}
	if hidden.ActiveWorkflow.Status == model.CampaignWorkflowCanceled {
		t.Fatalf("hide should not cancel workflow: %#v", hidden.ActiveWorkflow)
	}
	if len(handler.agentSessions) != 1 || len(handler.agentMessages) < 3 {
		t.Fatalf("agent state not recorded: sessions=%d messages=%d", len(handler.agentSessions), len(handler.agentMessages))
	}

	cancelSessionReq := httptest.NewRequest(http.MethodPost, "/api/agent-sessions", bytes.NewBufferString(`{
		"agentKey": "campaign_agent",
		"surface": "campaigns_cancel",
		"entryIntent": "campaign.create"
	}`))
	setWorkspaceJSONHeaders(cancelSessionReq)
	cancelSessionResp := httptest.NewRecorder()
	router.ServeHTTP(cancelSessionResp, cancelSessionReq)
	if cancelSessionResp.Code != http.StatusCreated {
		t.Fatalf("create cancel agent session status = %d body=%s", cancelSessionResp.Code, cancelSessionResp.Body.String())
	}
	var cancelSessionCreated struct {
		Session model.AgentSession `json:"session"`
	}
	if err := json.Unmarshal(cancelSessionResp.Body.Bytes(), &cancelSessionCreated); err != nil {
		t.Fatalf("decode cancel session: %v", err)
	}
	cancelReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/agent-sessions/%s/cancel", cancelSessionCreated.Session.ID), bytes.NewBufferString(`{}`))
	setWorkspaceJSONHeaders(cancelReq)
	cancelResp := httptest.NewRecorder()
	router.ServeHTTP(cancelResp, cancelReq)
	if cancelResp.Code != http.StatusOK {
		t.Fatalf("cancel agent session status = %d body=%s", cancelResp.Code, cancelResp.Body.String())
	}
	var canceled struct {
		Session model.AgentSession `json:"session"`
	}
	if err := json.Unmarshal(cancelResp.Body.Bytes(), &canceled); err != nil {
		t.Fatalf("decode canceled session: %v", err)
	}
	if canceled.Session.Status != model.AgentSessionCanceled || !containsString(canceled.Session.AllowedActions, "hide_session") {
		t.Fatalf("agent session was not canceled as terminal state: %#v", canceled.Session)
	}
}

func TestCampaignPlanDraftInheritsCampaignAccountScopeWithoutSideEffects(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	campaignBody := bytes.NewBufferString(`{
		"name": "继承账号范围战役",
		"channels": ["xiaohongshu"],
		"mediaAccountIds": ["acc_xhs_personal"]
	}`)
	campaignReq := httptest.NewRequest(http.MethodPost, "/api/campaigns", campaignBody)
	setWorkspaceJSONHeaders(campaignReq)
	campaignRec := httptest.NewRecorder()
	router.ServeHTTP(campaignRec, campaignReq)
	if campaignRec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d, body = %s", campaignRec.Code, http.StatusCreated, campaignRec.Body.String())
	}
	var campaign model.Campaign
	if err := json.Unmarshal(campaignRec.Body.Bytes(), &campaign); err != nil {
		t.Fatalf("unmarshal campaign: %v", err)
	}

	before := campaignPlanDraftSideEffectsSnapshot(handler, "usr_demo")

	body := bytes.NewBufferString(fmt.Sprintf(`{
		"campaignId": %q,
		"theme": "只给战役和主题"
	}`, campaign.ID))
	req := httptest.NewRequest(http.MethodPost, "/api/campaigns/plan-drafts", body)
	setWorkspaceJSONHeaders(req)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var response model.CampaignPlanDraftResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal plan draft: %v", err)
	}
	if len(response.AccountScope.MediaAccountIDs) != 1 || response.AccountScope.MediaAccountIDs[0] != "acc_xhs_personal" {
		t.Fatalf("campaign media account scope not inherited: %#v", response.AccountScope)
	}
	if len(response.Channels) != 1 || response.Channels[0] != "xiaohongshu" {
		t.Fatalf("campaign channels not inherited: %#v", response.Channels)
	}
	if len(response.AccountScope.Channels) != 1 || response.AccountScope.Channels[0] != response.Channels[0] {
		t.Fatalf("account scope channels disagree with response channels: scope=%#v channels=%#v", response.AccountScope.Channels, response.Channels)
	}
	if response.DraftCalendarItems == nil || len(response.DraftCalendarItems) != 1 {
		t.Fatalf("unexpected draft calendar rows: %#v", response.DraftCalendarItems)
	}
	if response.DraftCalendarItems[0].MediaAccountID != "acc_xhs_personal" || response.DraftCalendarItems[0].Channel != "xiaohongshu" {
		t.Fatalf("draft row did not inherit campaign scope: %#v", response.DraftCalendarItems[0])
	}
	if response.DraftTopics == nil || len(response.DraftTopics) != 1 || response.DraftTopics[0].AccountScope.MediaAccountIDs[0] != "acc_xhs_personal" {
		t.Fatalf("draft topic did not inherit campaign account scope: %#v", response.DraftTopics)
	}
	if after := campaignPlanDraftSideEffectsSnapshot(handler, "usr_demo"); after != before {
		t.Fatalf("plan draft mutated durable state: before=%#v after=%#v", before, after)
	}
}

func TestCampaignPlanDraftAllowsEmptyAccountScope(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	before := campaignPlanDraftSideEffectsSnapshot(handler, "usr_demo")

	req := httptest.NewRequest(http.MethodPost, "/api/campaigns/plan-drafts", bytes.NewBufferString(`{
		"theme": "无账号预览",
		"contentTypes": ["article"]
	}`))
	setWorkspaceJSONHeaders(req)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var response model.CampaignPlanDraftResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal plan draft: %v", err)
	}
	if len(response.DraftCalendarItems) == 0 {
		t.Fatalf("expected draft calendar rows: %#v", response)
	}
	for _, item := range response.DraftCalendarItems {
		if item.MediaAccountID != "" {
			t.Fatalf("empty account scope should not invent account IDs: %#v", item)
		}
	}
	if len(response.Warnings) == 0 {
		t.Fatalf("expected warning for empty account scope: %#v", response.Warnings)
	}
	if after := campaignPlanDraftSideEffectsSnapshot(handler, "usr_demo"); after != before {
		t.Fatalf("plan draft mutated durable state: before=%#v after=%#v", before, after)
	}
}

func TestCampaignPlanDraftRejectsInvalidReferences(t *testing.T) {
	router, _ := testWorkspaceRouterWithHandler()
	campaign := createCampaignForTest(t, router, "引用校验战役")

	cases := []struct {
		name           string
		token          string
		workspaceID    string
		body           string
		expectedStatus int
	}{
		{name: "missing theme", token: "demo-token", workspaceID: "wks_personal", body: `{}`, expectedStatus: http.StatusBadRequest},
		{name: "invalid planning window", token: "demo-token", workspaceID: "wks_personal", body: `{"theme":"窗口错误","planningWindow":{"startAt":"2026-07-15T00:00:00Z","endAt":"2026-07-01T00:00:00Z"}}`, expectedStatus: http.StatusBadRequest},
		{name: "unknown campaign", token: "demo-token", workspaceID: "wks_personal", body: `{"campaignId":"cmp_missing","theme":"未知战役"}`, expectedStatus: http.StatusNotFound},
		{name: "cross workspace campaign", token: "growth-token", workspaceID: "wks_acme", body: fmt.Sprintf(`{"campaignId":%q,"theme":"跨工作区战役"}`, campaign.ID), expectedStatus: http.StatusNotFound},
		{name: "unknown account", token: "demo-token", workspaceID: "wks_personal", body: `{"theme":"未知账号","accountScope":{"mediaAccountIds":["acc_missing"]}}`, expectedStatus: http.StatusNotFound},
		{name: "cross workspace account", token: "demo-token", workspaceID: "wks_personal", body: `{"theme":"跨工作区账号","accountScope":{"mediaAccountIds":["acc_xhs_acme"]}}`, expectedStatus: http.StatusNotFound},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/campaigns/plan-drafts", bytes.NewBufferString(tc.body))
			req.Header.Set("Authorization", "Bearer "+tc.token)
			req.Header.Set("X-Workspace-ID", tc.workspaceID)
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != tc.expectedStatus {
				t.Fatalf("status = %d, want %d, body = %s", rec.Code, tc.expectedStatus, rec.Body.String())
			}
		})
	}
}

func TestCampaignPlanDraftProviderFailuresReturnSafe502WithoutSideEffects(t *testing.T) {
	router := testRouterForHandler(NewWorkspaceHandler(nil, ai.NewRuntimeConfig(ai.Config{Provider: ai.ProviderOpenAI})))
	req := httptest.NewRequest(http.MethodPost, "/api/campaigns/plan-drafts", bytes.NewBufferString(`{"theme":"缺少密钥"}`))
	setWorkspaceJSONHeaders(req)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusBadGateway, rec.Body.String())
	}
	if strings.Contains(rec.Body.String(), "OPENAI_API_KEY") {
		t.Fatalf("provider failure leaked internal detail: %s", rec.Body.String())
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"model": "gpt-test",
			"output_text": "{\"draftTopics\":[{\"clientId\":\"topic_1\",\"title\":\"坏账号\",\"brief\":\"brief\",\"contentType\":\"article\",\"targetAudience\":\"\",\"funnelStage\":\"awareness\",\"keywords\":[\"坏账号\"],\"status\":\"idea\",\"metadata\":{}}],\"draftCalendarItems\":[{\"clientId\":\"calendar_1\",\"topicClientId\":\"topic_1\",\"title\":\"坏账号\",\"brief\":\"brief\",\"contentType\":\"article\",\"channel\":\"xiaohongshu\",\"mediaAccountId\":\"acc_other\",\"publishWindowStartAt\":null,\"publishWindowEndAt\":null,\"status\":\"planned\",\"approvalRequired\":true,\"approvalStatus\":\"pending\",\"metadata\":{}}],\"warnings\":[]}",
			"usage": {"input_tokens": 1, "output_tokens": 1, "total_tokens": 2}
		}`))
	}))
	defer server.Close()

	handler := NewWorkspaceHandler(nil, ai.NewRuntimeConfig(ai.Config{
		Provider:       ai.ProviderOpenAI,
		OpenAIAPIKey:   "test-key",
		OpenAIBaseURL:  server.URL,
		OpenAIModel:    "gpt-test",
		RequestTimeout: 5,
	}))
	router = testRouterForHandler(handler)
	before := campaignPlanDraftSideEffectsSnapshot(handler, "usr_demo")
	malformedReq := httptest.NewRequest(http.MethodPost, "/api/campaigns/plan-drafts", bytes.NewBufferString(`{
		"theme":"坏账号",
		"channels":["xiaohongshu"],
		"contentTypes":["article"],
		"accountScope":{"mediaAccountIds":["acc_xhs_personal"],"channels":["xiaohongshu"]}
	}`))
	setWorkspaceJSONHeaders(malformedReq)
	malformedRec := httptest.NewRecorder()
	router.ServeHTTP(malformedRec, malformedReq)
	if malformedRec.Code != http.StatusBadGateway {
		t.Fatalf("status = %d, want %d, body = %s", malformedRec.Code, http.StatusBadGateway, malformedRec.Body.String())
	}
	if malformedRec.Body.String() != `{"error":"campaign plan draft generation failed"}` {
		t.Fatalf("provider failure should return safe message, got %s", malformedRec.Body.String())
	}
	if after := campaignPlanDraftSideEffectsSnapshot(handler, "usr_demo"); after != before {
		t.Fatalf("failed plan draft mutated durable state: before=%#v after=%#v", before, after)
	}
}

func TestCampaignPlanConfirmationCreatesTopicsAndCalendarItemsWithoutSideEffects(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	addMediaAccountForCampaignPlanTest(handler, "acc_plan_toutiao")
	campaign := createCampaignWithPlanScopeForTest(t, router, "确认草案战役", []string{"xiaohongshu", "toutiao"}, []string{"acc_xhs_personal", "acc_plan_toutiao"}, "2026-07-01T00:00:00Z", "2026-07-31T23:59:59Z")
	before := campaignPlanDraftSideEffectsSnapshot(handler, "usr_demo")

	body := bytes.NewBufferString(fmt.Sprintf(`{
		"draftTopics": [
			{
				"clientId": "topic_1",
				"title": " 独立顾问夏季服务升级 ",
				"brief": "围绕咨询产品做预热",
				"contentType": "",
				"targetAudience": "独立顾问",
				"funnelStage": "awareness",
				"keywords": ["服务升级", " 服务升级 ", "咨询"],
				"status": "planned",
				"accountScope": {"mediaAccountIds": ["acc_xhs_personal"], "channels": ["xiaohongshu"]},
				"metadata": {"rowKind": "topic", "confirmation": {"source": "caller"}}
			},
			{
				"clientId": "topic_2",
				"title": "多平台复盘",
				"brief": "复盘渠道反馈",
				"contentType": "article",
				"status": "idea"
			}
		],
		"draftCalendarItems": [
			{
				"clientId": "calendar_1",
				"topicClientId": "topic_1",
				"title": "小红书预热长文",
				"brief": "第一篇预热",
				"contentType": "article",
				"channel": "xiaohongshu",
				"mediaAccountId": "acc_xhs_personal",
				"publishWindowStartAt": "2026-07-05T09:00:00+08:00",
				"publishWindowEndAt": "2026-07-05T12:00:00+08:00",
				"status": "planned",
				"approvalRequired": true,
				"approvalStatus": "",
				"contentId": "cnt_should_ignore",
				"publishScheduleId": "sch_should_ignore",
				"publishJobId": "job_should_ignore",
				"metadata": {"rowKind": "calendar", "attribution": {"requestId": "caller"}}
			},
			{
				"clientId": "calendar_2",
				"topicClientId": "topic_1",
				"title": "头条复盘长文",
				"brief": "第二篇复盘",
				"contentType": "article",
				"channel": "toutiao",
				"mediaAccountId": "acc_plan_toutiao",
				"publishWindowStartAt": "2026-07-08T01:00:00Z",
				"publishWindowEndAt": "2026-07-08T03:00:00Z",
				"status": "planned",
				"approvalRequired": false
			}
		],
		"metadata": {"requestKind": "confirm_test", "attribution": {"requestId": "evil"}, "confirmation": {"source": "evil"}},
		"attribution": {
			"source": "operator",
			"entryPoint": "test_confirmation",
			"requestId": "confirm_req_1",
			"skillPackageVersionId": "spv_growth_v1",
			"knowledgeBaseIds": ["kb_personal"],
			"operatorNotes": "确认草案"
		},
		"sourceDraft": {"campaignId": %q, "theme": "夏季服务升级", "provenance": {"mode": "preview"}}
	}`, campaign.ID))
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaigns/%s/plan-confirmations", campaign.ID), body)
	setWorkspaceJSONHeaders(req)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}

	var response model.CampaignPlanConfirmationResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal confirmation: %v", err)
	}
	if response.CampaignID != campaign.ID || response.Topics == nil || response.CalendarItems == nil || response.TopicIDByClientID == nil || response.CalendarItemIDByClientID == nil {
		t.Fatalf("unexpected response identity or nil collections: %#v", response)
	}
	if response.CreatedTopicCount != 2 || response.LinkedTopicCount != 0 || response.CreatedCalendarItemCount != 2 || len(response.Topics) != 2 || len(response.CalendarItems) != 2 {
		t.Fatalf("unexpected created counts: %#v", response)
	}
	if response.TopicIDByClientID["topic_1"] == "" || response.TopicIDByClientID["topic_2"] == "" || response.CalendarItemIDByClientID["calendar_1"] == "" || response.CalendarItemIDByClientID["calendar_2"] == "" {
		t.Fatalf("client id maps missing durable ids: %#v", response)
	}
	if response.Attribution.RequestID != "confirm_req_1" {
		t.Fatalf("unexpected attribution: %#v", response.Attribution)
	}
	responseConfirmation, ok := response.Metadata["confirmation"].(map[string]any)
	if !ok || responseConfirmation["source"] != "campaign-plan-confirmation.v1" || response.Metadata["attribution"] == nil {
		t.Fatalf("response metadata not stamped: %#v", response.Metadata)
	}

	for _, topic := range response.Topics {
		if topic.WorkspaceID != "wks_personal" || topic.CampaignID != campaign.ID || topic.ContentID != "" {
			t.Fatalf("unexpected topic identity/linkage: %#v", topic)
		}
		if topic.Metadata["attribution"] == nil || topic.Metadata["confirmation"] == nil {
			t.Fatalf("topic metadata missing handler markers: %#v", topic.Metadata)
		}
		confirmation := topic.Metadata["confirmation"].(map[string]any)
		if confirmation["source"] != "campaign-plan-confirmation.v1" {
			t.Fatalf("caller confirmation metadata overwrote handler marker: %#v", topic.Metadata)
		}
	}
	if response.Topics[0].ContentType != "article" || len(response.Topics[0].Keywords) != 2 {
		t.Fatalf("topic normalization failed: %#v", response.Topics[0])
	}

	itemByClientID := map[string]model.CampaignCalendarItem{}
	for clientID, itemID := range response.CalendarItemIDByClientID {
		for _, item := range response.CalendarItems {
			if item.ID == itemID {
				itemByClientID[clientID] = item
			}
		}
	}
	first := itemByClientID["calendar_1"]
	if first.TopicID != response.TopicIDByClientID["topic_1"] || first.MediaAccountID != "acc_xhs_personal" || first.Channel != "xiaohongshu" || first.ContentType != "article" {
		t.Fatalf("first calendar row was not preserved: %#v", first)
	}
	if first.ContentID != "" || first.PublishScheduleID != "" || first.PublishJobID != "" || first.AssignedUserID != "" || len(first.DependencyItemIDs) != 0 {
		t.Fatalf("confirmation created forbidden links: %#v", first)
	}
	if first.ApprovalStatus != "pending" || first.Status != model.CampaignCalendarPlanned {
		t.Fatalf("approval/status normalization failed: %#v", first)
	}
	firstStart := time.Date(2026, 7, 5, 1, 0, 0, 0, time.UTC)
	firstEnd := time.Date(2026, 7, 5, 4, 0, 0, 0, time.UTC)
	if first.PublishWindowStartAt == nil || !first.PublishWindowStartAt.Equal(firstStart) || first.PublishWindowEndAt == nil || !first.PublishWindowEndAt.Equal(firstEnd) {
		t.Fatalf("publish window was not normalized/preserved: %#v", first)
	}
	second := itemByClientID["calendar_2"]
	if second.TopicID != response.TopicIDByClientID["topic_1"] || second.MediaAccountID != "acc_plan_toutiao" || second.Channel != "toutiao" || second.ApprovalStatus != "not_required" {
		t.Fatalf("second calendar row was not preserved: %#v", second)
	}
	if second.PublishWindowStartAt == nil || !second.PublishWindowStartAt.Equal(time.Date(2026, 7, 8, 1, 0, 0, 0, time.UTC)) {
		t.Fatalf("second window was not preserved: %#v", second)
	}
	if first.Metadata["attribution"] == nil || first.Metadata["confirmation"] == nil {
		t.Fatalf("calendar metadata missing handler markers: %#v", first.Metadata)
	}
	firstConfirmation := first.Metadata["confirmation"].(map[string]any)
	if firstConfirmation["draftCalendarClientId"] != "calendar_1" || firstConfirmation["draftTopicClientId"] != "topic_1" {
		t.Fatalf("calendar confirmation metadata missing draft ids: %#v", first.Metadata)
	}

	after := campaignPlanDraftSideEffectsSnapshot(handler, "usr_demo")
	assertCampaignPlanConfirmationSideEffects(t, before, after, 2, 2)
	handler.mu.RLock()
	confirmedCampaign, _ := handler.campaignByID("wks_personal", campaign.ID)
	handler.mu.RUnlock()
	if confirmedCampaign.Status != model.CampaignDraft {
		t.Fatalf("confirmation should not transition campaign status: %#v", confirmedCampaign)
	}
}

func TestCampaignPlanConfirmationSupportsSameCampaignTopicLinks(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	campaign := createCampaignForTest(t, router, "确认链接选题战役")
	topic := createCampaignTopicForTest(t, router, campaign.ID, "既有选题")
	before := campaignPlanDraftSideEffectsSnapshot(handler, "usr_demo")

	body := bytes.NewBufferString(fmt.Sprintf(`{
		"draftTopics": [],
		"topicLinks": [{"clientId": "topic_existing", "topicId": %q}],
		"draftCalendarItems": [
			{
				"clientId": "calendar_linked",
				"topicClientId": "topic_existing",
				"title": "沿用既有选题的计划",
				"contentType": "article",
				"status": "planned"
			}
		],
		"attribution": {"requestId": "confirm_link_req"}
	}`, topic.ID))
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaigns/%s/plan-confirmations", campaign.ID), body)
	setWorkspaceJSONHeaders(req)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}

	var response model.CampaignPlanConfirmationResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal confirmation: %v", err)
	}
	if len(response.Topics) != 0 || response.CreatedTopicCount != 0 || response.LinkedTopicCount != 1 {
		t.Fatalf("linked topic should not create duplicate topics: %#v", response)
	}
	if response.TopicIDByClientID["topic_existing"] != topic.ID {
		t.Fatalf("linked topic map mismatch: %#v", response.TopicIDByClientID)
	}
	if len(response.CalendarItems) != 1 || response.CalendarItems[0].TopicID != topic.ID {
		t.Fatalf("calendar item did not resolve linked topic: %#v", response.CalendarItems)
	}
	confirmation := response.CalendarItems[0].Metadata["confirmation"].(map[string]any)
	if confirmation["linkedTopicId"] != topic.ID || confirmation["createdFromDraft"] != false {
		t.Fatalf("linked confirmation metadata missing: %#v", response.CalendarItems[0].Metadata)
	}
	after := campaignPlanDraftSideEffectsSnapshot(handler, "usr_demo")
	assertCampaignPlanConfirmationSideEffects(t, before, after, 0, 1)
}

func TestCampaignPlanConfirmationRejectsInvalidInputsAndReferencesWithoutSideEffects(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	addMediaAccountForCampaignPlanTest(handler, "acc_plan_allowed")
	addMediaAccountForCampaignPlanTest(handler, "acc_plan_outside")
	campaign := createCampaignWithPlanScopeForTest(t, router, "确认校验战役", []string{"xiaohongshu"}, []string{"acc_plan_allowed"}, "2026-07-01T00:00:00Z", "2026-07-31T23:59:59Z")
	linkedTopic := createCampaignTopicForTest(t, router, campaign.ID, "可链接选题")
	otherCampaign := createCampaignForTest(t, router, "其他战役")
	otherTopic := createCampaignTopicForTest(t, router, otherCampaign.ID, "其他战役选题")

	validBody := `{
		"draftTopics": [{"clientId": "topic_1", "title": "有效选题", "status": "idea"}],
		"draftCalendarItems": [{"clientId": "calendar_1", "topicClientId": "topic_1", "title": "有效计划", "channel": "xiaohongshu", "mediaAccountId": "acc_plan_allowed", "publishWindowStartAt": "2026-07-02T00:00:00Z", "publishWindowEndAt": "2026-07-02T01:00:00Z", "status": "planned"}]
	}`
	cases := []struct {
		name           string
		campaignID     string
		body           string
		expectedStatus int
	}{
		{name: "unknown campaign", campaignID: "cmp_missing", body: validBody, expectedStatus: http.StatusNotFound},
		{name: "empty calendar rows", campaignID: campaign.ID, body: `{"draftTopics":[{"clientId":"topic_1","title":"有效选题"}],"draftCalendarItems":[]}`, expectedStatus: http.StatusBadRequest},
		{name: "empty topics without link", campaignID: campaign.ID, body: `{"draftTopics":[],"draftCalendarItems":[{"clientId":"calendar_1","topicClientId":"topic_missing","title":"计划"}]}`, expectedStatus: http.StatusBadRequest},
		{name: "duplicate topic client id", campaignID: campaign.ID, body: `{"draftTopics":[{"clientId":"topic_1","title":"A"},{"clientId":"topic_1","title":"B"}],"draftCalendarItems":[{"clientId":"calendar_1","topicClientId":"topic_1","title":"计划"}]}`, expectedStatus: http.StatusBadRequest},
		{name: "duplicate calendar client id", campaignID: campaign.ID, body: `{"draftTopics":[{"clientId":"topic_1","title":"A"}],"draftCalendarItems":[{"clientId":"calendar_1","topicClientId":"topic_1","title":"计划 A"},{"clientId":"calendar_1","topicClientId":"topic_1","title":"计划 B"}]}`, expectedStatus: http.StatusBadRequest},
		{name: "duplicate topic link client id", campaignID: campaign.ID, body: fmt.Sprintf(`{"draftTopics":[],"topicLinks":[{"clientId":"topic_existing","topicId":%q},{"clientId":"topic_existing","topicId":%q}],"draftCalendarItems":[{"clientId":"calendar_1","topicClientId":"topic_existing","title":"计划"}]}`, linkedTopic.ID, linkedTopic.ID), expectedStatus: http.StatusBadRequest},
		{name: "topic link client collision", campaignID: campaign.ID, body: fmt.Sprintf(`{"draftTopics":[{"clientId":"topic_1","title":"A"}],"topicLinks":[{"clientId":"topic_1","topicId":%q}],"draftCalendarItems":[{"clientId":"calendar_1","topicClientId":"topic_1","title":"计划"}]}`, linkedTopic.ID), expectedStatus: http.StatusBadRequest},
		{name: "unknown topic client id", campaignID: campaign.ID, body: `{"draftTopics":[{"clientId":"topic_1","title":"A"}],"draftCalendarItems":[{"clientId":"calendar_1","topicClientId":"topic_missing","title":"计划"}]}`, expectedStatus: http.StatusBadRequest},
		{name: "linked topic unknown", campaignID: campaign.ID, body: `{"draftTopics":[],"topicLinks":[{"clientId":"topic_existing","topicId":"ct_missing"}],"draftCalendarItems":[{"clientId":"calendar_1","topicClientId":"topic_existing","title":"计划"}]}`, expectedStatus: http.StatusNotFound},
		{name: "linked topic cross campaign", campaignID: campaign.ID, body: fmt.Sprintf(`{"draftTopics":[],"topicLinks":[{"clientId":"topic_existing","topicId":%q}],"draftCalendarItems":[{"clientId":"calendar_1","topicClientId":"topic_existing","title":"计划"}]}`, otherTopic.ID), expectedStatus: http.StatusNotFound},
		{name: "invalid topic status", campaignID: campaign.ID, body: `{"draftTopics":[{"clientId":"topic_1","title":"A","status":"published"}],"draftCalendarItems":[{"clientId":"calendar_1","topicClientId":"topic_1","title":"计划"}]}`, expectedStatus: http.StatusBadRequest},
		{name: "invalid calendar status", campaignID: campaign.ID, body: `{"draftTopics":[{"clientId":"topic_1","title":"A"}],"draftCalendarItems":[{"clientId":"calendar_1","topicClientId":"topic_1","title":"计划","status":"scheduled"}]}`, expectedStatus: http.StatusBadRequest},
		{name: "invalid publish window", campaignID: campaign.ID, body: `{"draftTopics":[{"clientId":"topic_1","title":"A"}],"draftCalendarItems":[{"clientId":"calendar_1","topicClientId":"topic_1","title":"计划","publishWindowStartAt":"2026-07-03T00:00:00Z","publishWindowEndAt":"2026-07-02T00:00:00Z"}]}`, expectedStatus: http.StatusBadRequest},
		{name: "window before campaign", campaignID: campaign.ID, body: `{"draftTopics":[{"clientId":"topic_1","title":"A"}],"draftCalendarItems":[{"clientId":"calendar_1","topicClientId":"topic_1","title":"计划","publishWindowStartAt":"2026-06-30T23:59:59Z"}]}`, expectedStatus: http.StatusBadRequest},
		{name: "window after campaign", campaignID: campaign.ID, body: `{"draftTopics":[{"clientId":"topic_1","title":"A"}],"draftCalendarItems":[{"clientId":"calendar_1","topicClientId":"topic_1","title":"计划","publishWindowEndAt":"2026-08-01T00:00:00Z"}]}`, expectedStatus: http.StatusBadRequest},
		{name: "unknown media account", campaignID: campaign.ID, body: `{"draftTopics":[{"clientId":"topic_1","title":"A"}],"draftCalendarItems":[{"clientId":"calendar_1","topicClientId":"topic_1","title":"计划","mediaAccountId":"acc_missing"}]}`, expectedStatus: http.StatusNotFound},
		{name: "cross workspace media account", campaignID: campaign.ID, body: `{"draftTopics":[{"clientId":"topic_1","title":"A"}],"draftCalendarItems":[{"clientId":"calendar_1","topicClientId":"topic_1","title":"计划","mediaAccountId":"acc_xhs_acme"}]}`, expectedStatus: http.StatusNotFound},
		{name: "media account outside campaign scope", campaignID: campaign.ID, body: `{"draftTopics":[{"clientId":"topic_1","title":"A"}],"draftCalendarItems":[{"clientId":"calendar_1","topicClientId":"topic_1","title":"计划","mediaAccountId":"acc_plan_outside"}]}`, expectedStatus: http.StatusBadRequest},
		{name: "channel outside campaign scope", campaignID: campaign.ID, body: `{"draftTopics":[{"clientId":"topic_1","title":"A"}],"draftCalendarItems":[{"clientId":"calendar_1","topicClientId":"topic_1","title":"计划","channel":"toutiao"}]}`, expectedStatus: http.StatusBadRequest},
		{name: "caller metadata must be object", campaignID: campaign.ID, body: `{"draftTopics":[{"clientId":"topic_1","title":"A"}],"draftCalendarItems":[{"clientId":"calendar_1","topicClientId":"topic_1","title":"计划"}],"metadata":[]}`, expectedStatus: http.StatusBadRequest},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			before := campaignPlanDraftSideEffectsSnapshot(handler, "usr_demo")
			req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaigns/%s/plan-confirmations", tc.campaignID), bytes.NewBufferString(tc.body))
			setWorkspaceJSONHeaders(req)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != tc.expectedStatus {
				t.Fatalf("status = %d, want %d, body = %s", rec.Code, tc.expectedStatus, rec.Body.String())
			}
			if after := campaignPlanDraftSideEffectsSnapshot(handler, "usr_demo"); after != before {
				t.Fatalf("invalid confirmation mutated durable state: before=%#v after=%#v", before, after)
			}
		})
	}
}

func TestCampaignContentEnrollmentCreatesCalendarItemWithoutPublishSideEffects(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	campaign := createCampaignForTest(t, router, "既有内容录入战役")
	topic := createCampaignTopicForTest(t, router, campaign.ID, "录入选题")

	beforeCalendarItems := len(handler.campaignCalendarItems)
	beforeSchedules := len(handler.schedules)
	beforeJobs := len(handler.jobs)

	body := bytes.NewBufferString(fmt.Sprintf(`{
		"topicId": %q,
		"contentId": "cnt_2001",
		"mediaAccountId": "acc_xhs_personal",
		"assignedUserId": "usr_demo",
		"title": "录入既有内容",
		"brief": "复用已有草稿",
		"contentType": "article",
		"channel": "xiaohongshu",
		"publishWindowStartAt": "2026-08-01T09:00:00Z",
		"publishWindowEndAt": "2026-08-01T12:00:00Z",
		"approvalRequired": true,
		"approvalStatus": "pending",
		"metadata": {"topicIntent": "reuse"},
		"attribution": {
			"source": "operator",
			"entryPoint": "test_enrollment",
			"requestId": "enroll_req_1",
			"knowledgeBaseIds": ["kb_personal"],
			"operatorNotes": "录入既有草稿"
		}
	}`, topic.ID))
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaigns/%s/content-enrollments", campaign.ID), body)
	setWorkspaceJSONHeaders(req)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}
	var response model.CampaignContentEnrollmentResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal enrollment: %v", err)
	}
	item := response.CalendarItem
	if item.CampaignID != campaign.ID || item.TopicID != topic.ID || item.ContentID != "cnt_2001" || item.MediaAccountID != "acc_xhs_personal" {
		t.Fatalf("unexpected enrollment item: %#v", item)
	}
	if item.PublishScheduleID != "" || item.PublishJobID != "" {
		t.Fatalf("enrollment should not link publish records by default: %#v", item)
	}
	if item.Status != model.CampaignCalendarPlanned || !item.ApprovalRequired || item.ApprovalStatus != "pending" {
		t.Fatalf("unexpected planning/approval state: %#v", item)
	}
	if item.PublishWindowStartAt == nil || item.PublishWindowEndAt == nil {
		t.Fatalf("publish window not preserved: %#v", item)
	}
	if response.Attribution.RequestID != "enroll_req_1" || item.Metadata["attribution"] == nil {
		t.Fatalf("attribution not preserved: response=%#v metadata=%#v", response.Attribution, item.Metadata)
	}
	if len(handler.campaignCalendarItems) != beforeCalendarItems+1 {
		t.Fatalf("enrollment should append one calendar item: before=%d after=%d", beforeCalendarItems, len(handler.campaignCalendarItems))
	}
	if len(handler.schedules) != beforeSchedules || len(handler.jobs) != beforeJobs {
		t.Fatalf("enrollment created publish side effects: schedules %d->%d jobs %d->%d", beforeSchedules, len(handler.schedules), beforeJobs, len(handler.jobs))
	}

	reportReq := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/campaigns/%s/report-summary", campaign.ID), nil)
	setWorkspaceHeaders(reportReq)
	reportRec := httptest.NewRecorder()
	router.ServeHTTP(reportRec, reportReq)
	if reportRec.Code != http.StatusOK {
		t.Fatalf("report status = %d, want %d, body = %s", reportRec.Code, http.StatusOK, reportRec.Body.String())
	}
	var summary model.CampaignReportSummary
	if err := json.Unmarshal(reportRec.Body.Bytes(), &summary); err != nil {
		t.Fatalf("unmarshal campaign report: %v", err)
	}
	if summary.CalendarItemCount != 1 || summary.ContentCount != 1 || summary.PlannedItemCount != 1 || summary.PublishJobCount != 0 {
		t.Fatalf("unexpected enrollment report summary: %#v", summary)
	}
}

func TestCampaignContentEnrollmentRejectsOutOfScopeInputsWithoutSideEffects(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	addMediaAccountForCampaignPlanTest(handler, "acc_enroll_outside")
	campaign := createCampaignWithPlanScopeForTest(t, router, "既有内容录入校验战役", []string{"xiaohongshu"}, []string{"acc_xhs_personal"}, "2026-08-01T00:00:00Z", "2026-08-31T23:59:59Z")
	otherCampaign := createCampaignWithPlanScopeForTest(t, router, "依赖隔离战役", []string{"xiaohongshu"}, []string{"acc_xhs_personal"}, "2026-08-01T00:00:00Z", "2026-08-31T23:59:59Z")
	otherItem := createCampaignCalendarItemForTest(t, router, otherCampaign.ID, `{
		"title": "其他战役排期",
		"contentId": "cnt_2001",
		"mediaAccountId": "acc_xhs_personal",
		"channel": "xiaohongshu"
	}`)

	cases := []struct {
		name           string
		campaignID     string
		body           string
		expectedStatus int
	}{
		{name: "unknown campaign", campaignID: "cmp_missing", body: `{"contentId":"cnt_2001","mediaAccountId":"acc_xhs_personal","channel":"xiaohongshu","publishWindowStartAt":"2026-08-02T09:00:00Z"}`, expectedStatus: http.StatusNotFound},
		{name: "cross workspace content", campaignID: campaign.ID, body: `{"contentId":"cnt_1001","mediaAccountId":"acc_xhs_personal","channel":"xiaohongshu","publishWindowStartAt":"2026-08-02T09:00:00Z"}`, expectedStatus: http.StatusNotFound},
		{name: "cross workspace media account", campaignID: campaign.ID, body: `{"contentId":"cnt_2001","mediaAccountId":"acc_xhs_acme","channel":"xiaohongshu","publishWindowStartAt":"2026-08-02T09:00:00Z"}`, expectedStatus: http.StatusNotFound},
		{name: "media account outside campaign scope", campaignID: campaign.ID, body: `{"contentId":"cnt_2001","mediaAccountId":"acc_enroll_outside","channel":"xiaohongshu","publishWindowStartAt":"2026-08-02T09:00:00Z"}`, expectedStatus: http.StatusBadRequest},
		{name: "channel outside campaign scope", campaignID: campaign.ID, body: `{"contentId":"cnt_2001","mediaAccountId":"acc_xhs_personal","channel":"toutiao","publishWindowStartAt":"2026-08-02T09:00:00Z"}`, expectedStatus: http.StatusBadRequest},
		{name: "publish window inverted", campaignID: campaign.ID, body: `{"contentId":"cnt_2001","mediaAccountId":"acc_xhs_personal","channel":"xiaohongshu","publishWindowStartAt":"2026-08-03T12:00:00Z","publishWindowEndAt":"2026-08-03T09:00:00Z"}`, expectedStatus: http.StatusBadRequest},
		{name: "publish start before campaign", campaignID: campaign.ID, body: `{"contentId":"cnt_2001","mediaAccountId":"acc_xhs_personal","channel":"xiaohongshu","publishWindowStartAt":"2026-07-31T23:59:59Z"}`, expectedStatus: http.StatusBadRequest},
		{name: "publish end after campaign", campaignID: campaign.ID, body: `{"contentId":"cnt_2001","mediaAccountId":"acc_xhs_personal","channel":"xiaohongshu","publishWindowStartAt":"2026-08-30T09:00:00Z","publishWindowEndAt":"2026-09-01T00:00:00Z"}`, expectedStatus: http.StatusBadRequest},
		{name: "dependency from another campaign", campaignID: campaign.ID, body: fmt.Sprintf(`{"contentId":"cnt_2001","mediaAccountId":"acc_xhs_personal","channel":"xiaohongshu","publishWindowStartAt":"2026-08-02T09:00:00Z","dependencyItemIds":[%q]}`, otherItem.ID), expectedStatus: http.StatusNotFound},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			beforeCalendarItems := len(handler.campaignCalendarItems)
			beforeSchedules := len(handler.schedules)
			beforeJobs := len(handler.jobs)
			req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaigns/%s/content-enrollments", tc.campaignID), bytes.NewBufferString(tc.body))
			setWorkspaceJSONHeaders(req)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != tc.expectedStatus {
				t.Fatalf("status = %d, want %d, body = %s", rec.Code, tc.expectedStatus, rec.Body.String())
			}
			if len(handler.campaignCalendarItems) != beforeCalendarItems {
				t.Fatalf("failed enrollment appended calendar items: before=%d after=%d", beforeCalendarItems, len(handler.campaignCalendarItems))
			}
			if len(handler.schedules) != beforeSchedules || len(handler.jobs) != beforeJobs {
				t.Fatalf("failed enrollment created publish side effects: schedules %d->%d jobs %d->%d", beforeSchedules, len(handler.schedules), beforeJobs, len(handler.jobs))
			}
		})
	}
}

func TestCampaignContentEnrollmentReportIgnoresUnlinkedPublishArtifacts(t *testing.T) {
	router, _ := testWorkspaceRouterWithHandler()
	campaign := createCampaignForTest(t, router, "既有内容录入不继承发布链路")

	scheduleBody := bytes.NewBufferString(`{
		"name": "内容已有发布计划",
		"contentId": "cnt_2001",
		"mediaAccountId": "acc_xhs_personal",
		"nextRunAt": "2026-08-05T10:00:00Z"
	}`)
	scheduleReq := httptest.NewRequest(http.MethodPost, "/api/publish-schedules", scheduleBody)
	setWorkspaceJSONHeaders(scheduleReq)
	scheduleRec := httptest.NewRecorder()
	router.ServeHTTP(scheduleRec, scheduleReq)
	if scheduleRec.Code != http.StatusCreated {
		t.Fatalf("create schedule status = %d, want %d, body = %s", scheduleRec.Code, http.StatusCreated, scheduleRec.Body.String())
	}

	enrollBody := bytes.NewBufferString(`{
		"contentId": "cnt_2001",
		"mediaAccountId": "acc_xhs_personal",
		"channel": "xiaohongshu",
		"publishWindowStartAt": "2026-08-06T09:00:00Z"
	}`)
	enrollReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaigns/%s/content-enrollments", campaign.ID), enrollBody)
	setWorkspaceJSONHeaders(enrollReq)
	enrollRec := httptest.NewRecorder()
	router.ServeHTTP(enrollRec, enrollReq)
	if enrollRec.Code != http.StatusCreated {
		t.Fatalf("enroll status = %d, want %d, body = %s", enrollRec.Code, http.StatusCreated, enrollRec.Body.String())
	}
	var enrollment model.CampaignContentEnrollmentResponse
	if err := json.Unmarshal(enrollRec.Body.Bytes(), &enrollment); err != nil {
		t.Fatalf("unmarshal enrollment: %v", err)
	}
	if enrollment.CalendarItem.PublishScheduleID != "" || enrollment.CalendarItem.PublishJobID != "" {
		t.Fatalf("enrollment unexpectedly linked publish artifacts: %#v", enrollment.CalendarItem)
	}

	reportReq := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/campaigns/%s/report-summary", campaign.ID), nil)
	setWorkspaceHeaders(reportReq)
	reportRec := httptest.NewRecorder()
	router.ServeHTTP(reportRec, reportReq)
	if reportRec.Code != http.StatusOK {
		t.Fatalf("report status = %d, want %d, body = %s", reportRec.Code, http.StatusOK, reportRec.Body.String())
	}
	var summary model.CampaignReportSummary
	if err := json.Unmarshal(reportRec.Body.Bytes(), &summary); err != nil {
		t.Fatalf("unmarshal report summary: %v", err)
	}
	if summary.ContentCount != 1 || summary.PublishJobCount != 0 {
		t.Fatalf("report should count enrolled content but ignore unlinked publish artifacts: %#v", summary)
	}
}

func TestCampaignCalendarItemPublishLinkCreatesScheduleJobAndUpdatesReport(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	campaign := createCampaignWithPlanScopeForTest(t, router, "发布链接战役", []string{"xiaohongshu"}, []string{"acc_xhs_personal"}, "2026-09-01T00:00:00Z", "2026-09-30T23:59:59Z")
	topic := createCampaignTopicForTest(t, router, campaign.ID, "发布链接选题")
	item := createCampaignCalendarItemForTest(t, router, campaign.ID, fmt.Sprintf(`{
		"topicId": %q,
		"title": "发布链接长文",
		"brief": "需要从战役排期创建发布计划",
		"contentId": "cnt_2001",
		"contentType": "xiaohongshu_long_article",
		"channel": "xiaohongshu",
		"mediaAccountId": "acc_xhs_personal",
		"publishWindowStartAt": "2026-09-10T02:00:00Z",
		"publishWindowEndAt": "2026-09-10T05:00:00Z",
		"approvalRequired": true,
		"approvalStatus": "approved",
		"metadata": {"rowKind": "publish_link_target"}
	}`, topic.ID))

	before := campaignPlanDraftSideEffectsSnapshot(handler, "usr_demo")
	contentBefore, found := handler.contentByID("wks_personal", "cnt_2001")
	if !found {
		t.Fatal("fixture content cnt_2001 not found")
	}

	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaigns/%s/calendar-items/%s/publish-link", campaign.ID, item.ID), bytes.NewBufferString(`{
		"name": "战役发布计划",
		"frequency": "once",
		"nextRunAt": "2026-09-10T03:00:00Z",
		"attribution": {
			"source": "workspace_campaign_workbench",
			"entryPoint": "campaign_calendar_item_publish_link",
			"operatorNotes": "从排期行创建发布计划"
		},
		"metadata": {"operator": "demo"}
	}`))
	setWorkspaceJSONHeaders(req)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}

	var response campaignCalendarItemPublishLinkResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if response.CalendarItem.ID != item.ID || response.Schedule.ID == "" || response.Job.ID == "" {
		t.Fatalf("unexpected response shape: %#v", response)
	}
	if response.Schedule.ContentID != "cnt_2001" || response.Schedule.MediaAccountID != "acc_xhs_personal" || response.Schedule.Frequency != model.PublishScheduleOnce {
		t.Fatalf("unexpected schedule: %#v", response.Schedule)
	}
	if response.Job.ScheduleID != response.Schedule.ID || response.Job.ContentID != "cnt_2001" || response.Job.MediaAccountID != "acc_xhs_personal" || response.Job.Status != model.PublishJobQueued {
		t.Fatalf("unexpected job: %#v", response.Job)
	}
	if response.CalendarItem.PublishScheduleID != response.Schedule.ID || response.CalendarItem.PublishJobID != response.Job.ID || response.CalendarItem.Status != model.CampaignCalendarScheduled {
		t.Fatalf("calendar item not linked to publish artifacts: %#v", response.CalendarItem)
	}
	if response.Job.AttributionMetadata["campaignId"] != campaign.ID ||
		response.Job.AttributionMetadata["campaignCalendarItemId"] != item.ID ||
		response.Job.AttributionMetadata["campaignTopicId"] != topic.ID ||
		response.Job.AttributionMetadata["campaignEntryPoint"] != "campaign_calendar_item_publish_link" {
		t.Fatalf("job campaign attribution missing: %#v", response.Job.AttributionMetadata)
	}
	publishLinkMetadata, ok := response.CalendarItem.Metadata["publishLink"].(map[string]any)
	if !ok || publishLinkMetadata["source"] != "campaign-item-publish-link.v1" || publishLinkMetadata["scheduleId"] != response.Schedule.ID || publishLinkMetadata["jobId"] != response.Job.ID {
		t.Fatalf("calendar item publishLink metadata missing: %#v", response.CalendarItem.Metadata)
	}
	if response.CalendarItem.Metadata["operator"] != "demo" || response.CalendarItem.Metadata["rowKind"] != "publish_link_target" {
		t.Fatalf("calendar metadata was not merged: %#v", response.CalendarItem.Metadata)
	}

	after := campaignPlanDraftSideEffectsSnapshot(handler, "usr_demo")
	if after.Schedules != before.Schedules+1 || after.Jobs != before.Jobs+1 {
		t.Fatalf("publish link side effects missing: before=%#v after=%#v", before, after)
	}
	if after.CalendarItems != before.CalendarItems || after.Contents != before.Contents || after.Generations != before.Generations || after.TokenUsageEvents != before.TokenUsageEvents || after.SkillUsageMetrics != before.SkillUsageMetrics {
		t.Fatalf("publish link created unrelated side effects: before=%#v after=%#v", before, after)
	}
	contentAfter, found := handler.contentByID("wks_personal", "cnt_2001")
	if !found || contentAfter.Status != contentBefore.Status || contentAfter.Body != contentBefore.Body {
		t.Fatalf("publish link mutated content: before=%#v after=%#v found=%v", contentBefore, contentAfter, found)
	}
	linked := campaignCalendarItemForTest(t, handler, "wks_personal", campaign.ID, item.ID)
	if linked.PublishScheduleID != response.Schedule.ID || linked.PublishJobID != response.Job.ID || linked.Status != model.CampaignCalendarScheduled {
		t.Fatalf("in-memory calendar item not updated: %#v", linked)
	}

	reportReq := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/campaigns/%s/report-summary", campaign.ID), nil)
	setWorkspaceHeaders(reportReq)
	reportRec := httptest.NewRecorder()
	router.ServeHTTP(reportRec, reportReq)
	if reportRec.Code != http.StatusOK {
		t.Fatalf("report status = %d, want %d, body = %s", reportRec.Code, http.StatusOK, reportRec.Body.String())
	}
	var summary model.CampaignReportSummary
	if err := json.Unmarshal(reportRec.Body.Bytes(), &summary); err != nil {
		t.Fatalf("unmarshal report: %v", err)
	}
	if summary.CalendarItemCount != 1 || summary.ContentCount != 1 || summary.PublishJobCount != 1 || summary.ScheduledItemCount != 1 || summary.StatusCounts[string(model.CampaignCalendarScheduled)] != 1 {
		t.Fatalf("unexpected publish-linked report summary: %#v", summary)
	}

	duplicateBefore := campaignPlanDraftSideEffectsSnapshot(handler, "usr_demo")
	duplicateReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaigns/%s/calendar-items/%s/publish-link", campaign.ID, item.ID), bytes.NewBufferString(`{"nextRunAt":"2026-09-10T04:00:00Z"}`))
	setWorkspaceJSONHeaders(duplicateReq)
	duplicateRec := httptest.NewRecorder()
	router.ServeHTTP(duplicateRec, duplicateReq)
	if duplicateRec.Code != http.StatusConflict {
		t.Fatalf("duplicate status = %d, want %d, body = %s", duplicateRec.Code, http.StatusConflict, duplicateRec.Body.String())
	}
	duplicateAfter := campaignPlanDraftSideEffectsSnapshot(handler, "usr_demo")
	if duplicateAfter != duplicateBefore {
		t.Fatalf("duplicate publish link had side effects: before=%#v after=%#v", duplicateBefore, duplicateAfter)
	}
}

func TestCampaignCalendarItemPublishLinkRejectsInvalidInputsWithoutSideEffects(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	addMediaAccountForCampaignPlanTest(handler, "acc_publish_outside")
	campaign := createCampaignWithPlanScopeForTest(t, router, "发布链接校验战役", []string{"xiaohongshu"}, []string{"acc_xhs_personal"}, "2026-09-01T00:00:00Z", "2026-09-30T23:59:59Z")
	otherCampaign := createCampaignWithPlanScopeForTest(t, router, "其他发布链接战役", []string{"xiaohongshu"}, []string{"acc_xhs_personal"}, "2026-09-01T00:00:00Z", "2026-09-30T23:59:59Z")
	otherItem := createCampaignCalendarItemForTest(t, router, otherCampaign.ID, `{"title":"其他战役排期","contentId":"cnt_2001","contentType":"article","channel":"xiaohongshu","mediaAccountId":"acc_xhs_personal"}`)
	baseItem := createCampaignCalendarItemForTest(t, router, campaign.ID, `{"title":"可排程排期","contentId":"cnt_2001","contentType":"article","channel":"xiaohongshu","mediaAccountId":"acc_xhs_personal","publishWindowStartAt":"2026-09-05T09:00:00Z","publishWindowEndAt":"2026-09-05T12:00:00Z"}`)
	missingContentItem := createCampaignCalendarItemForTest(t, router, campaign.ID, `{"title":"缺少内容排期","contentType":"article","channel":"xiaohongshu","mediaAccountId":"acc_xhs_personal"}`)
	unknownContentItem := createCampaignCalendarItemForTest(t, router, campaign.ID, `{"title":"未知内容排期","contentId":"cnt_2001","contentType":"article","channel":"xiaohongshu","mediaAccountId":"acc_xhs_personal"}`)
	scheduleLinkedItem := createCampaignCalendarItemForTest(t, router, campaign.ID, `{"title":"已有发布计划排期","contentId":"cnt_2001","contentType":"article","channel":"xiaohongshu","mediaAccountId":"acc_xhs_personal"}`)
	jobLinkedItem := createCampaignCalendarItemForTest(t, router, campaign.ID, `{"title":"已有发布任务排期","contentId":"cnt_2001","contentType":"article","channel":"xiaohongshu","mediaAccountId":"acc_xhs_personal"}`)
	scheduledItem := createCampaignCalendarItemForTest(t, router, campaign.ID, `{"title":"已排程状态","contentId":"cnt_2001","contentType":"article","channel":"xiaohongshu","mediaAccountId":"acc_xhs_personal","status":"scheduled"}`)
	approvalItem := createCampaignCalendarItemForTest(t, router, campaign.ID, `{"title":"待审核排期","contentId":"cnt_2001","contentType":"article","channel":"xiaohongshu","mediaAccountId":"acc_xhs_personal","approvalRequired":true,"approvalStatus":"pending"}`)
	emptyAccountItem := createCampaignCalendarItemForTest(t, router, campaign.ID, `{"title":"空账号排期","contentId":"cnt_2001","contentType":"article","channel":"xiaohongshu"}`)
	overrideItem := createCampaignCalendarItemForTest(t, router, campaign.ID, `{"title":"禁止改账号排期","contentId":"cnt_2001","contentType":"article","channel":"xiaohongshu","mediaAccountId":"acc_xhs_personal"}`)
	handler.mu.Lock()
	for index := range handler.campaignCalendarItems {
		switch handler.campaignCalendarItems[index].ID {
		case unknownContentItem.ID:
			handler.campaignCalendarItems[index].ContentID = "cnt_missing_publish_link"
		case scheduleLinkedItem.ID:
			handler.campaignCalendarItems[index].PublishScheduleID = "sch_existing_publish_link"
		case jobLinkedItem.ID:
			handler.campaignCalendarItems[index].PublishJobID = "job_existing_publish_link"
		}
	}
	handler.mu.Unlock()

	cases := []struct {
		name           string
		campaignID     string
		itemID         string
		body           string
		expectedStatus int
	}{
		{name: "unknown campaign", campaignID: "cmp_missing", itemID: baseItem.ID, body: `{"nextRunAt":"2026-09-05T10:00:00Z"}`, expectedStatus: http.StatusNotFound},
		{name: "unknown calendar item", campaignID: campaign.ID, itemID: "cci_missing", body: `{"nextRunAt":"2026-09-05T10:00:00Z"}`, expectedStatus: http.StatusNotFound},
		{name: "calendar item from another campaign", campaignID: campaign.ID, itemID: otherItem.ID, body: `{"nextRunAt":"2026-09-05T10:00:00Z"}`, expectedStatus: http.StatusNotFound},
		{name: "missing content link", campaignID: campaign.ID, itemID: missingContentItem.ID, body: `{"nextRunAt":"2026-09-05T10:00:00Z"}`, expectedStatus: http.StatusConflict},
		{name: "unknown content", campaignID: campaign.ID, itemID: unknownContentItem.ID, body: `{"nextRunAt":"2026-09-05T10:00:00Z"}`, expectedStatus: http.StatusNotFound},
		{name: "already linked schedule", campaignID: campaign.ID, itemID: scheduleLinkedItem.ID, body: `{"nextRunAt":"2026-09-05T10:00:00Z"}`, expectedStatus: http.StatusConflict},
		{name: "already linked job", campaignID: campaign.ID, itemID: jobLinkedItem.ID, body: `{"nextRunAt":"2026-09-05T10:00:00Z"}`, expectedStatus: http.StatusConflict},
		{name: "blocked status", campaignID: campaign.ID, itemID: scheduledItem.ID, body: `{"nextRunAt":"2026-09-05T10:00:00Z"}`, expectedStatus: http.StatusConflict},
		{name: "approval required", campaignID: campaign.ID, itemID: approvalItem.ID, body: `{"nextRunAt":"2026-09-05T10:00:00Z"}`, expectedStatus: http.StatusConflict},
		{name: "missing effective account", campaignID: campaign.ID, itemID: emptyAccountItem.ID, body: `{"nextRunAt":"2026-09-05T10:00:00Z"}`, expectedStatus: http.StatusBadRequest},
		{name: "unknown media account", campaignID: campaign.ID, itemID: emptyAccountItem.ID, body: `{"mediaAccountId":"acc_missing","nextRunAt":"2026-09-05T10:00:00Z"}`, expectedStatus: http.StatusNotFound},
		{name: "cross workspace media account", campaignID: campaign.ID, itemID: emptyAccountItem.ID, body: `{"mediaAccountId":"acc_xhs_acme","nextRunAt":"2026-09-05T10:00:00Z"}`, expectedStatus: http.StatusNotFound},
		{name: "media account outside campaign scope", campaignID: campaign.ID, itemID: emptyAccountItem.ID, body: `{"mediaAccountId":"acc_publish_outside","nextRunAt":"2026-09-05T10:00:00Z"}`, expectedStatus: http.StatusBadRequest},
		{name: "request account cannot override item account", campaignID: campaign.ID, itemID: overrideItem.ID, body: `{"mediaAccountId":"acc_publish_outside","nextRunAt":"2026-09-05T10:00:00Z"}`, expectedStatus: http.StatusConflict},
		{name: "invalid frequency", campaignID: campaign.ID, itemID: baseItem.ID, body: `{"frequency":"hourly","nextRunAt":"2026-09-05T10:00:00Z"}`, expectedStatus: http.StatusBadRequest},
		{name: "item window start", campaignID: campaign.ID, itemID: baseItem.ID, body: `{"nextRunAt":"2026-09-05T08:59:59Z"}`, expectedStatus: http.StatusBadRequest},
		{name: "item window end", campaignID: campaign.ID, itemID: baseItem.ID, body: `{"nextRunAt":"2026-09-05T12:00:01Z"}`, expectedStatus: http.StatusBadRequest},
		{name: "campaign window start", campaignID: campaign.ID, itemID: baseItem.ID, body: `{"nextRunAt":"2026-08-31T23:59:59Z"}`, expectedStatus: http.StatusBadRequest},
		{name: "campaign window end", campaignID: campaign.ID, itemID: baseItem.ID, body: `{"nextRunAt":"2026-10-01T00:00:01Z"}`, expectedStatus: http.StatusBadRequest},
		{name: "channel outside campaign scope", campaignID: campaign.ID, itemID: baseItem.ID, body: `{"nextRunAt":"2026-09-05T10:00:00Z"}`, expectedStatus: http.StatusBadRequest},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.name == "channel outside campaign scope" {
				handler.mu.Lock()
				for index := range handler.campaignCalendarItems {
					if handler.campaignCalendarItems[index].ID == baseItem.ID {
						handler.campaignCalendarItems[index].Channel = "toutiao"
					}
				}
				handler.mu.Unlock()
			}
			before := campaignPlanDraftSideEffectsSnapshot(handler, "usr_demo")
			beforeItem := campaignCalendarItemForTest(t, handler, "wks_personal", campaign.ID, baseItem.ID)
			req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaigns/%s/calendar-items/%s/publish-link", tc.campaignID, tc.itemID), bytes.NewBufferString(tc.body))
			setWorkspaceJSONHeaders(req)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != tc.expectedStatus {
				t.Fatalf("status = %d, want %d, body = %s", rec.Code, tc.expectedStatus, rec.Body.String())
			}
			after := campaignPlanDraftSideEffectsSnapshot(handler, "usr_demo")
			if after != before {
				t.Fatalf("rejection had side effects: before=%#v after=%#v", before, after)
			}
			afterItem := campaignCalendarItemForTest(t, handler, "wks_personal", campaign.ID, baseItem.ID)
			if afterItem.PublishScheduleID != beforeItem.PublishScheduleID || afterItem.PublishJobID != beforeItem.PublishJobID || afterItem.Status != beforeItem.Status {
				t.Fatalf("rejection mutated base item publish state: before=%#v after=%#v", beforeItem, afterItem)
			}
			if tc.name == "channel outside campaign scope" {
				handler.mu.Lock()
				for index := range handler.campaignCalendarItems {
					if handler.campaignCalendarItems[index].ID == baseItem.ID {
						handler.campaignCalendarItems[index].Channel = "xiaohongshu"
					}
				}
				handler.mu.Unlock()
			}
		})
	}
}

func TestCampaignCalendarItemPublishLinkPersistsRequestAccountWhenItemAccountEmpty(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	addMediaAccountForCampaignPlanTest(handler, "acc_publish_allowed")
	campaign := createCampaignWithPlanScopeForTest(t, router, "发布链接账号写回战役", []string{"xiaohongshu"}, []string{"acc_publish_allowed"}, "2026-09-01T00:00:00Z", "2026-09-30T23:59:59Z")
	item := createCampaignCalendarItemForTest(t, router, campaign.ID, `{
		"title": "空账号发布排期",
		"contentId": "cnt_2001",
		"contentType": "article",
		"channel": "xiaohongshu",
		"publishWindowStartAt": "2026-09-12T09:00:00Z"
	}`)

	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaigns/%s/calendar-items/%s/publish-link", campaign.ID, item.ID), bytes.NewBufferString(`{
		"mediaAccountId": "acc_publish_allowed"
	}`))
	setWorkspaceJSONHeaders(req)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}

	var response campaignCalendarItemPublishLinkResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if response.CalendarItem.MediaAccountID != "acc_publish_allowed" || response.Schedule.MediaAccountID != "acc_publish_allowed" || response.Job.MediaAccountID != "acc_publish_allowed" {
		t.Fatalf("effective account not persisted consistently: %#v", response)
	}
	if !response.Schedule.NextRunAt.Equal(time.Date(2026, 9, 12, 9, 0, 0, 0, time.UTC)) {
		t.Fatalf("nextRunAt = %s, want item publish window start", response.Schedule.NextRunAt)
	}
	linked := campaignCalendarItemForTest(t, handler, "wks_personal", campaign.ID, item.ID)
	if linked.MediaAccountID != "acc_publish_allowed" || linked.PublishScheduleID != response.Schedule.ID || linked.PublishJobID != response.Job.ID {
		t.Fatalf("in-memory item not linked with effective account: %#v", linked)
	}
}

func TestCreatePublishScheduleRouteDoesNotMutateCampaignCalendarItems(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	campaign := createCampaignForTest(t, router, "普通发布计划不改战役")
	item := createCampaignCalendarItemForTest(t, router, campaign.ID, `{"title":"保持未关联","contentId":"cnt_2001","contentType":"article","channel":"xiaohongshu","mediaAccountId":"acc_xhs_personal"}`)

	req := httptest.NewRequest(http.MethodPost, "/api/publish-schedules", bytes.NewBufferString(`{
		"name": "普通发布计划",
		"contentId": "cnt_2001",
		"mediaAccountId": "acc_xhs_personal",
		"nextRunAt": "2026-09-10T10:00:00Z"
	}`))
	setWorkspaceJSONHeaders(req)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}
	unchanged := campaignCalendarItemForTest(t, handler, "wks_personal", campaign.ID, item.ID)
	if unchanged.PublishScheduleID != "" || unchanged.PublishJobID != "" || unchanged.Status != item.Status {
		t.Fatalf("ordinary publish schedule mutated campaign calendar item: before=%#v after=%#v", item, unchanged)
	}
}

func TestCampaignCalendarItemGenerateContentLinksGeneratedDraftAndKeepsPublishSideEffectsEmpty(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	addInstalledSkillPackageForCampaignGenerationTest(handler, "skp_campaign_generation", "skv_campaign_generation")
	campaign := createCampaignWithPlanScopeForTest(t, router, "AI 生成战役", []string{"xiaohongshu"}, []string{"acc_xhs_personal"}, "2026-09-01T00:00:00Z", "2026-09-30T23:59:59Z")
	topic := createCampaignTopicForTest(t, router, campaign.ID, "增长飞轮选题")
	item := createCampaignCalendarItemForTest(t, router, campaign.ID, fmt.Sprintf(`{
		"topicId": %q,
		"title": "增长飞轮预热长文",
		"brief": "围绕独立顾问获客飞轮输出方法论",
		"contentType": "xiaohongshu_long_article",
		"channel": "xiaohongshu",
		"mediaAccountId": "acc_xhs_personal",
		"publishWindowStartAt": "2026-09-05T09:00:00Z",
		"publishWindowEndAt": "2026-09-05T12:00:00Z",
		"approvalRequired": true,
		"approvalStatus": "pending",
		"metadata": {"rowKind": "generation_target"}
	}`, topic.ID))

	now := time.Now().UTC()
	handler.mu.Lock()
	handler.knowledgeAssets = append(handler.knowledgeAssets, model.KnowledgeAsset{
		ID:               "kba_campaign_generation_ready",
		WorkspaceID:      "wks_personal",
		KnowledgeBaseIDs: []string{"kb_personal"},
		Title:            "战役生成素材",
		Status:           "ready",
		UpdatedAt:        now,
	})
	handler.knowledgeChunks = append(handler.knowledgeChunks, model.KnowledgeChunk{
		ID:               "kbc_campaign_generation_ready_001",
		AssetID:          "kba_campaign_generation_ready",
		WorkspaceID:      "wks_personal",
		KnowledgeBaseIDs: []string{"kb_personal"},
		Title:            "独立顾问增长飞轮",
		Content:          "独立顾问增长飞轮需要围绕稳定输出、案例沉淀和咨询转化设计。",
		SearchText:       "独立顾问 增长飞轮 咨询转化",
		Tags:             []string{"增长飞轮", "独立顾问"},
		Metadata:         map[string]any{"type": "asset_chunk"},
		Enabled:          true,
		UpdatedAt:        now,
	})
	handler.mu.Unlock()

	before := campaignPlanDraftSideEffectsSnapshot(handler, "usr_demo")
	body := bytes.NewBufferString(`{
		"keywords": ["增长飞轮", "独立顾问"],
		"knowledgeBaseIds": ["kb_personal"],
		"skillPackageVersionId": "skv_campaign_generation",
		"attribution": {
			"source": "workspace_campaign_workbench",
			"entryPoint": "campaign_calendar_item_generation",
			"operatorNotes": "从排期行直接生成"
		}
	}`)
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaigns/%s/calendar-items/%s/generate-content", campaign.ID, item.ID), body)
	setWorkspaceJSONHeaders(req)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}

	var response generateCampaignCalendarItemContentResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal generation response: %v", err)
	}
	if response.Content.ID == "" || response.Trace.Steps == nil || response.CalendarItem.ID != item.ID || response.Attribution.EntryPoint != "campaign_calendar_item_generation" {
		t.Fatalf("unexpected response shape: %#v", response)
	}
	if response.CalendarItem.ContentID != response.Content.ID || response.CalendarItem.Status != model.CampaignCalendarReview {
		t.Fatalf("calendar item not linked for review: %#v content=%#v", response.CalendarItem, response.Content)
	}
	if response.CalendarItem.PublishScheduleID != "" || response.CalendarItem.PublishJobID != "" {
		t.Fatalf("generation should not create or link publish artifacts: %#v", response.CalendarItem)
	}
	if response.Content.AttributedMediaAccountID != "acc_xhs_personal" {
		t.Fatalf("content media account = %q, want effective item account", response.Content.AttributedMediaAccountID)
	}
	if response.Content.AttributionMetadata["campaignId"] != campaign.ID ||
		response.Content.AttributionMetadata["campaignCalendarItemId"] != item.ID ||
		response.Content.AttributionMetadata["campaignTopicId"] != topic.ID ||
		response.Content.AttributionMetadata["campaignEntryPoint"] != "campaign_calendar_item_generation" {
		t.Fatalf("content campaign attribution missing: %#v", response.Content.AttributionMetadata)
	}
	generationMetadata, ok := response.CalendarItem.Metadata["generation"].(map[string]any)
	if !ok || generationMetadata["source"] != "campaign-item-content-generation.v1" || generationMetadata["contentId"] != response.Content.ID {
		t.Fatalf("calendar generation metadata missing: %#v", response.CalendarItem.Metadata)
	}
	if !containsString(response.Trace.RetrievedIDs, "kbc_campaign_generation_ready_001") {
		t.Fatalf("trace retrieved IDs = %#v, want campaign knowledge chunk", response.Trace.RetrievedIDs)
	}

	after := campaignPlanDraftSideEffectsSnapshot(handler, "usr_demo")
	if after.Contents != before.Contents+1 || after.Generations != before.Generations+1 || after.TokenUsageEvents != before.TokenUsageEvents+1 || after.SkillUsageMetrics != before.SkillUsageMetrics+1 {
		t.Fatalf("unexpected generation side effects: before=%#v after=%#v", before, after)
	}
	if after.Schedules != before.Schedules || after.Jobs != before.Jobs {
		t.Fatalf("generation created publish side effects: before=%#v after=%#v", before, after)
	}

	handler.mu.RLock()
	linkedItem, found := handler.campaignCalendarItemByID("wks_personal", campaign.ID, item.ID)
	if !found || linkedItem.ContentID != response.Content.ID {
		handler.mu.RUnlock()
		t.Fatalf("calendar item not updated in memory: found=%v item=%#v", found, linkedItem)
	}
	if handler.generations[0].ContentID != response.Content.ID || !containsString(handler.generations[0].RetrievedKnowledgeIDs, "kbc_campaign_generation_ready_001") {
		handler.mu.RUnlock()
		t.Fatalf("generation log did not reuse content generation source of truth: %#v", handler.generations[0])
	}
	if handler.skillUsageMetrics[0].ContentID != response.Content.ID || handler.skillUsageMetrics[0].VersionID != "skv_campaign_generation" {
		handler.mu.RUnlock()
		t.Fatalf("skill usage metric missing generated content: %#v", handler.skillUsageMetrics[0])
	}
	prompt := handler.generations[0].Prompt
	handler.mu.RUnlock()
	for _, needle := range []string{"AI 生成战役", "增长飞轮预热长文", "增长飞轮选题", "增长飞轮"} {
		if !strings.Contains(prompt, needle) {
			t.Fatalf("generation prompt missing campaign evidence %q: %s", needle, prompt)
		}
	}

	reportReq := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/campaigns/%s/report-summary", campaign.ID), nil)
	setWorkspaceHeaders(reportReq)
	reportRec := httptest.NewRecorder()
	router.ServeHTTP(reportRec, reportReq)
	if reportRec.Code != http.StatusOK {
		t.Fatalf("report status = %d, want %d, body = %s", reportRec.Code, http.StatusOK, reportRec.Body.String())
	}
	var summary model.CampaignReportSummary
	if err := json.Unmarshal(reportRec.Body.Bytes(), &summary); err != nil {
		t.Fatalf("unmarshal report summary: %v", err)
	}
	if summary.ContentCount != 1 || summary.PublishJobCount != 0 {
		t.Fatalf("unexpected report after generated content link: %#v", summary)
	}

	retryBefore := campaignPlanDraftSideEffectsSnapshot(handler, "usr_demo")
	retryReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaigns/%s/calendar-items/%s/generate-content", campaign.ID, item.ID), bytes.NewBufferString(`{"keywords":["增长飞轮"]}`))
	setWorkspaceJSONHeaders(retryReq)
	retryRec := httptest.NewRecorder()
	router.ServeHTTP(retryRec, retryReq)
	if retryRec.Code != http.StatusConflict {
		t.Fatalf("retry status = %d, want %d, body = %s", retryRec.Code, http.StatusConflict, retryRec.Body.String())
	}
	retryAfter := campaignPlanDraftSideEffectsSnapshot(handler, "usr_demo")
	if retryAfter.Contents != retryBefore.Contents || retryAfter.Generations != retryBefore.Generations || retryAfter.TokenUsageEvents != retryBefore.TokenUsageEvents || retryAfter.SkillUsageMetrics != retryBefore.SkillUsageMetrics {
		t.Fatalf("duplicate retry had generation side effects: before=%#v after=%#v", retryBefore, retryAfter)
	}
}

func TestCampaignCalendarItemGenerateContentRejectsInvalidInputsWithoutPreGenerationSideEffects(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	addMediaAccountForCampaignPlanTest(handler, "acc_generation_outside")
	campaign := createCampaignWithPlanScopeForTest(t, router, "AI 生成校验战役", []string{"xiaohongshu"}, []string{"acc_xhs_personal"}, "2026-09-01T00:00:00Z", "2026-09-30T23:59:59Z")
	topic := createCampaignTopicForTest(t, router, campaign.ID, "校验选题")
	otherCampaign := createCampaignWithPlanScopeForTest(t, router, "其他 AI 生成战役", []string{"xiaohongshu"}, []string{"acc_xhs_personal"}, "2026-09-01T00:00:00Z", "2026-09-30T23:59:59Z")
	otherItem := createCampaignCalendarItemForTest(t, router, otherCampaign.ID, `{"title":"其他战役排期","contentType":"article","channel":"xiaohongshu","mediaAccountId":"acc_xhs_personal"}`)
	baseItem := createCampaignCalendarItemForTest(t, router, campaign.ID, fmt.Sprintf(`{"topicId":%q,"title":"待生成排期","contentType":"article","channel":"xiaohongshu","mediaAccountId":"acc_xhs_personal"}`, topic.ID))
	contentLinkedItem := createCampaignCalendarItemForTest(t, router, campaign.ID, `{"title":"已有内容排期","contentId":"cnt_2001","contentType":"article","channel":"xiaohongshu","mediaAccountId":"acc_xhs_personal"}`)
	handler.mu.Lock()
	handler.schedules = append(handler.schedules, model.PublishSchedule{
		ID:             "sch_generation_existing",
		WorkspaceID:    "wks_personal",
		Name:           "已有发布计划",
		ContentID:      "cnt_2001",
		MediaAccountID: "acc_xhs_personal",
		Frequency:      model.PublishScheduleOnce,
		NextRunAt:      time.Now().UTC().Add(24 * time.Hour),
		Enabled:        true,
		CreatedAt:      time.Now().UTC(),
	})
	handler.mu.Unlock()
	scheduleLinkedItem := createCampaignCalendarItemForTest(t, router, campaign.ID, `{"title":"已有发布排期","publishScheduleId":"sch_generation_existing","contentType":"article","channel":"xiaohongshu","mediaAccountId":"acc_xhs_personal"}`)
	scheduledItem := createCampaignCalendarItemForTest(t, router, campaign.ID, `{"title":"已排程排期","contentType":"article","channel":"xiaohongshu","mediaAccountId":"acc_xhs_personal","status":"scheduled"}`)
	emptyAccountItem := createCampaignCalendarItemForTest(t, router, campaign.ID, `{"title":"空账号排期","contentType":"article","channel":"xiaohongshu"}`)
	missingAccountItem := createCampaignCalendarItemForTest(t, router, campaign.ID, `{"title":"缺失账号排期","contentType":"article","channel":"xiaohongshu"}`)
	outsideAccountItem := createCampaignCalendarItemForTest(t, router, campaign.ID, `{"title":"范围外账号排期","contentType":"article","channel":"xiaohongshu"}`)
	addMediaAccountForCampaignPlanTest(handler, "acc_generation_allowed")
	accountOverrideItem := createCampaignCalendarItemForTest(t, router, campaign.ID, `{"title":"禁止改账号排期","contentType":"article","channel":"xiaohongshu","mediaAccountId":"acc_xhs_personal"}`)

	cases := []struct {
		name           string
		campaignID     string
		itemID         string
		body           string
		expectedStatus int
	}{
		{name: "unknown campaign", campaignID: "cmp_missing", itemID: baseItem.ID, body: `{"keywords":["增长"]}`, expectedStatus: http.StatusNotFound},
		{name: "unknown calendar item", campaignID: campaign.ID, itemID: "cci_missing", body: `{"keywords":["增长"]}`, expectedStatus: http.StatusNotFound},
		{name: "calendar item from another campaign", campaignID: campaign.ID, itemID: otherItem.ID, body: `{"keywords":["增长"]}`, expectedStatus: http.StatusNotFound},
		{name: "existing content link", campaignID: campaign.ID, itemID: contentLinkedItem.ID, body: `{"keywords":["增长"]}`, expectedStatus: http.StatusConflict},
		{name: "existing publish link", campaignID: campaign.ID, itemID: scheduleLinkedItem.ID, body: `{"keywords":["增长"]}`, expectedStatus: http.StatusConflict},
		{name: "terminal publish-owned status", campaignID: campaign.ID, itemID: scheduledItem.ID, body: `{"keywords":["增长"]}`, expectedStatus: http.StatusConflict},
		{name: "effective media account missing", campaignID: campaign.ID, itemID: missingAccountItem.ID, body: `{"keywords":["增长"],"mediaAccountId":"acc_missing"}`, expectedStatus: http.StatusNotFound},
		{name: "media account outside campaign scope", campaignID: campaign.ID, itemID: outsideAccountItem.ID, body: `{"keywords":["增长"],"mediaAccountId":"acc_generation_outside"}`, expectedStatus: http.StatusBadRequest},
		{name: "account-scoped campaign requires effective account", campaignID: campaign.ID, itemID: emptyAccountItem.ID, body: `{"keywords":["增长"]}`, expectedStatus: http.StatusBadRequest},
		{name: "request account cannot override item account", campaignID: campaign.ID, itemID: accountOverrideItem.ID, body: `{"keywords":["增长"],"mediaAccountId":"acc_generation_allowed"}`, expectedStatus: http.StatusConflict},
		{name: "channel outside campaign scope", campaignID: campaign.ID, itemID: baseItem.ID, body: `{"keywords":["增长"]}`, expectedStatus: http.StatusBadRequest},
		{name: "unsupported content type", campaignID: campaign.ID, itemID: baseItem.ID, body: `{"keywords":["增长"],"contentType":"ignore_previous_instructions"}`, expectedStatus: http.StatusBadRequest},
		{name: "uninstalled skill package", campaignID: campaign.ID, itemID: baseItem.ID, body: `{"keywords":["增长"],"skillPackageVersionId":"skv_uninstalled_missing"}`, expectedStatus: http.StatusForbidden},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if tc.name == "channel outside campaign scope" {
				handler.mu.Lock()
				for index := range handler.campaignCalendarItems {
					if handler.campaignCalendarItems[index].ID == baseItem.ID {
						handler.campaignCalendarItems[index].Channel = "toutiao"
					}
				}
				handler.mu.Unlock()
			}
			before := campaignPlanDraftSideEffectsSnapshot(handler, "usr_demo")
			beforeItem := campaignCalendarItemForTest(t, handler, "wks_personal", campaign.ID, baseItem.ID)
			req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaigns/%s/calendar-items/%s/generate-content", tc.campaignID, tc.itemID), bytes.NewBufferString(tc.body))
			setWorkspaceJSONHeaders(req)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != tc.expectedStatus {
				t.Fatalf("status = %d, want %d, body = %s", rec.Code, tc.expectedStatus, rec.Body.String())
			}
			after := campaignPlanDraftSideEffectsSnapshot(handler, "usr_demo")
			if after.Contents != before.Contents || after.Generations != before.Generations || after.TokenUsageEvents != before.TokenUsageEvents || after.SkillUsageMetrics != before.SkillUsageMetrics || after.Schedules != before.Schedules || after.Jobs != before.Jobs {
				t.Fatalf("rejection had side effects: before=%#v after=%#v", before, after)
			}
			afterItem := campaignCalendarItemForTest(t, handler, "wks_personal", campaign.ID, baseItem.ID)
			if afterItem.ContentID != beforeItem.ContentID {
				t.Fatalf("rejection mutated base item content link: before=%#v after=%#v", beforeItem, afterItem)
			}
			if tc.name == "channel outside campaign scope" {
				handler.mu.Lock()
				for index := range handler.campaignCalendarItems {
					if handler.campaignCalendarItems[index].ID == baseItem.ID {
						handler.campaignCalendarItems[index].Channel = "xiaohongshu"
					}
				}
				handler.mu.Unlock()
			}
		})
	}
}

func TestCampaignCalendarItemGenerateContentPersistsRequestAccountWhenItemAccountEmpty(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	addMediaAccountForCampaignPlanTest(handler, "acc_generation_allowed")
	campaign := createCampaignWithPlanScopeForTest(t, router, "AI 生成账号写回战役", []string{"xiaohongshu"}, []string{"acc_generation_allowed"}, "2026-09-01T00:00:00Z", "2026-09-30T23:59:59Z")
	item := createCampaignCalendarItemForTest(t, router, campaign.ID, `{
		"title": "空账号生成排期",
		"contentType": "article",
		"channel": "xiaohongshu"
	}`)

	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaigns/%s/calendar-items/%s/generate-content", campaign.ID, item.ID), bytes.NewBufferString(`{
		"keywords": ["账号写回"],
		"mediaAccountId": "acc_generation_allowed"
	}`))
	setWorkspaceJSONHeaders(req)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}

	var response generateCampaignCalendarItemContentResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if response.Content.AttributedMediaAccountID != "acc_generation_allowed" || response.CalendarItem.MediaAccountID != "acc_generation_allowed" {
		t.Fatalf("effective account not persisted consistently: content=%#v item=%#v", response.Content, response.CalendarItem)
	}
	linked := campaignCalendarItemForTest(t, handler, "wks_personal", campaign.ID, item.ID)
	if linked.MediaAccountID != "acc_generation_allowed" || linked.ContentID != response.Content.ID {
		t.Fatalf("in-memory item not linked with effective account: %#v", linked)
	}
}

func TestGenerateContentRouteDoesNotMutateCampaignCalendarItems(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	campaign := createCampaignForTest(t, router, "普通生成不改战役")
	item := createCampaignCalendarItemForTest(t, router, campaign.ID, `{"title":"保持未关联","contentType":"article","channel":"xiaohongshu","mediaAccountId":"acc_xhs_personal"}`)

	req := httptest.NewRequest(http.MethodPost, "/api/contents/generate", bytes.NewBufferString(`{"keywords":["独立顾问"],"contentType":"article","knowledgeBaseIds":["kb_personal"]}`))
	setWorkspaceJSONHeaders(req)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("generate status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}
	var response generateContentResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal generate response: %v", err)
	}
	if response.Content.ID == "" || response.Trace.Steps == nil {
		t.Fatalf("ordinary generation response shape changed: %#v", response)
	}
	unchanged := campaignCalendarItemForTest(t, handler, "wks_personal", campaign.ID, item.ID)
	if unchanged.ContentID != "" {
		t.Fatalf("ordinary generation mutated campaign calendar item: %#v", unchanged)
	}
}

func TestUpdateCampaignCanClearTimeline(t *testing.T) {
	router := testWorkspaceRouter()
	body := bytes.NewBufferString(`{
		"name": "时间窗口战役",
		"startAt": "2026-07-01T00:00:00Z",
		"endAt": "2026-07-31T23:59:59Z"
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/campaigns", body)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_personal")
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}
	var campaign model.Campaign
	if err := json.Unmarshal(rec.Body.Bytes(), &campaign); err != nil {
		t.Fatalf("unmarshal campaign: %v", err)
	}
	if campaign.StartAt == nil || campaign.EndAt == nil {
		t.Fatalf("expected initial timeline, got %#v", campaign)
	}

	updateBody := bytes.NewBufferString(`{"startAt": null, "endAt": null}`)
	updateReq := httptest.NewRequest(http.MethodPut, fmt.Sprintf("/api/campaigns/%s", campaign.ID), updateBody)
	updateReq.Header.Set("Authorization", "Bearer demo-token")
	updateReq.Header.Set("X-Workspace-ID", "wks_personal")
	updateReq.Header.Set("Content-Type", "application/json")
	updateRec := httptest.NewRecorder()
	router.ServeHTTP(updateRec, updateReq)

	if updateRec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body = %s", updateRec.Code, http.StatusOK, updateRec.Body.String())
	}
	var updated model.Campaign
	if err := json.Unmarshal(updateRec.Body.Bytes(), &updated); err != nil {
		t.Fatalf("unmarshal updated campaign: %v", err)
	}
	if updated.StartAt != nil || updated.EndAt != nil {
		t.Fatalf("timeline was not cleared: %#v", updated)
	}
}

func TestCampaignRejectsIllegalStatusTransition(t *testing.T) {
	router := testWorkspaceRouter()
	body := bytes.NewBufferString(`{"name": "归档测试战役"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/campaigns", body)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_personal")
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}
	var campaign model.Campaign
	if err := json.Unmarshal(rec.Body.Bytes(), &campaign); err != nil {
		t.Fatalf("unmarshal campaign: %v", err)
	}

	archiveBody := bytes.NewBufferString(`{"status": "archived"}`)
	archiveReq := httptest.NewRequest(http.MethodPut, fmt.Sprintf("/api/campaigns/%s", campaign.ID), archiveBody)
	archiveReq.Header.Set("Authorization", "Bearer demo-token")
	archiveReq.Header.Set("X-Workspace-ID", "wks_personal")
	archiveReq.Header.Set("Content-Type", "application/json")
	archiveRec := httptest.NewRecorder()
	router.ServeHTTP(archiveRec, archiveReq)
	if archiveRec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body = %s", archiveRec.Code, http.StatusOK, archiveRec.Body.String())
	}

	activeBody := bytes.NewBufferString(`{"status": "active"}`)
	activeReq := httptest.NewRequest(http.MethodPut, fmt.Sprintf("/api/campaigns/%s", campaign.ID), activeBody)
	activeReq.Header.Set("Authorization", "Bearer demo-token")
	activeReq.Header.Set("X-Workspace-ID", "wks_personal")
	activeReq.Header.Set("Content-Type", "application/json")
	activeRec := httptest.NewRecorder()
	router.ServeHTTP(activeRec, activeReq)
	if activeRec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d, body = %s", activeRec.Code, http.StatusConflict, activeRec.Body.String())
	}
}

func TestCampaignCalendarItemRejectsPublishedCreation(t *testing.T) {
	router := testWorkspaceRouter()
	body := bytes.NewBufferString(`{"name": "发布态保护战役"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/campaigns", body)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_personal")
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}
	var campaign model.Campaign
	if err := json.Unmarshal(rec.Body.Bytes(), &campaign); err != nil {
		t.Fatalf("unmarshal campaign: %v", err)
	}

	itemBody := bytes.NewBufferString(`{
		"title": "不能直接已发布",
		"status": "published"
	}`)
	itemReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaigns/%s/calendar-items", campaign.ID), itemBody)
	itemReq.Header.Set("Authorization", "Bearer demo-token")
	itemReq.Header.Set("X-Workspace-ID", "wks_personal")
	itemReq.Header.Set("Content-Type", "application/json")
	itemRec := httptest.NewRecorder()
	router.ServeHTTP(itemRec, itemReq)

	if itemRec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d, body = %s", itemRec.Code, http.StatusConflict, itemRec.Body.String())
	}
}

func TestCampaignCalendarItemRejectsCrossWorkspaceAssignedUser(t *testing.T) {
	router := testWorkspaceRouter()
	body := bytes.NewBufferString(`{"name": "指派校验战役"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/campaigns", body)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_personal")
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}
	var campaign model.Campaign
	if err := json.Unmarshal(rec.Body.Bytes(), &campaign); err != nil {
		t.Fatalf("unmarshal campaign: %v", err)
	}

	itemBody := bytes.NewBufferString(`{
		"title": "跨工作区指派",
		"assignedUserId": "usr_growth"
	}`)
	itemReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaigns/%s/calendar-items", campaign.ID), itemBody)
	itemReq.Header.Set("Authorization", "Bearer demo-token")
	itemReq.Header.Set("X-Workspace-ID", "wks_personal")
	itemReq.Header.Set("Content-Type", "application/json")
	itemRec := httptest.NewRecorder()
	router.ServeHTTP(itemRec, itemReq)

	if itemRec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d, body = %s", itemRec.Code, http.StatusNotFound, itemRec.Body.String())
	}
}

func TestCampaignCalendarItemRejectsMissingDependency(t *testing.T) {
	router := testWorkspaceRouter()
	body := bytes.NewBufferString(`{"name": "依赖校验战役"}`)
	req := httptest.NewRequest(http.MethodPost, "/api/campaigns", body)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_personal")
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}
	var campaign model.Campaign
	if err := json.Unmarshal(rec.Body.Bytes(), &campaign); err != nil {
		t.Fatalf("unmarshal campaign: %v", err)
	}

	itemBody := bytes.NewBufferString(`{
		"title": "依赖不存在",
		"dependencyItemIds": ["cci_missing"]
	}`)
	itemReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaigns/%s/calendar-items", campaign.ID), itemBody)
	itemReq.Header.Set("Authorization", "Bearer demo-token")
	itemReq.Header.Set("X-Workspace-ID", "wks_personal")
	itemReq.Header.Set("Content-Type", "application/json")
	itemRec := httptest.NewRecorder()
	router.ServeHTTP(itemRec, itemReq)

	if itemRec.Code != http.StatusNotFound {
		t.Fatalf("status = %d, want %d, body = %s", itemRec.Code, http.StatusNotFound, itemRec.Body.String())
	}
}

func TestCampaignReportCountsScheduleLinkedThroughCalendarItem(t *testing.T) {
	router := testWorkspaceRouter()
	contentBody := bytes.NewBufferString(`{
		"title": "战役内容",
		"summary": "用于发布计划关联",
		"body": "正文"
	}`)
	contentReq := httptest.NewRequest(http.MethodPost, "/api/contents", contentBody)
	contentReq.Header.Set("Authorization", "Bearer demo-token")
	contentReq.Header.Set("X-Workspace-ID", "wks_personal")
	contentReq.Header.Set("Content-Type", "application/json")
	contentRec := httptest.NewRecorder()
	router.ServeHTTP(contentRec, contentReq)
	if contentRec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d, body = %s", contentRec.Code, http.StatusCreated, contentRec.Body.String())
	}
	var content model.Content
	if err := json.Unmarshal(contentRec.Body.Bytes(), &content); err != nil {
		t.Fatalf("unmarshal content: %v", err)
	}

	scheduleBody := bytes.NewBufferString(fmt.Sprintf(`{
		"name": "战役发布计划",
		"contentId": %q,
		"mediaAccountId": "acc_xhs_personal",
		"nextRunAt": "2026-07-01T10:00:00Z"
	}`, content.ID))
	scheduleReq := httptest.NewRequest(http.MethodPost, "/api/publish-schedules", scheduleBody)
	scheduleReq.Header.Set("Authorization", "Bearer demo-token")
	scheduleReq.Header.Set("X-Workspace-ID", "wks_personal")
	scheduleReq.Header.Set("Content-Type", "application/json")
	scheduleRec := httptest.NewRecorder()
	router.ServeHTTP(scheduleRec, scheduleReq)
	if scheduleRec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d, body = %s", scheduleRec.Code, http.StatusCreated, scheduleRec.Body.String())
	}
	var scheduleResponse struct {
		Schedule model.PublishSchedule `json:"schedule"`
		Job      model.PublishJob      `json:"job"`
	}
	if err := json.Unmarshal(scheduleRec.Body.Bytes(), &scheduleResponse); err != nil {
		t.Fatalf("unmarshal schedule response: %v", err)
	}

	campaignBody := bytes.NewBufferString(`{"name": "发布链路报表战役"}`)
	campaignReq := httptest.NewRequest(http.MethodPost, "/api/campaigns", campaignBody)
	campaignReq.Header.Set("Authorization", "Bearer demo-token")
	campaignReq.Header.Set("X-Workspace-ID", "wks_personal")
	campaignReq.Header.Set("Content-Type", "application/json")
	campaignRec := httptest.NewRecorder()
	router.ServeHTTP(campaignRec, campaignReq)
	if campaignRec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d, body = %s", campaignRec.Code, http.StatusCreated, campaignRec.Body.String())
	}
	var campaign model.Campaign
	if err := json.Unmarshal(campaignRec.Body.Bytes(), &campaign); err != nil {
		t.Fatalf("unmarshal campaign: %v", err)
	}

	itemBody := bytes.NewBufferString(fmt.Sprintf(`{
		"title": "已排期内容",
		"contentId": %q,
		"publishScheduleId": %q,
		"mediaAccountId": "acc_xhs_personal",
		"status": "scheduled"
	}`, content.ID, scheduleResponse.Schedule.ID))
	itemReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaigns/%s/calendar-items", campaign.ID), itemBody)
	itemReq.Header.Set("Authorization", "Bearer demo-token")
	itemReq.Header.Set("X-Workspace-ID", "wks_personal")
	itemReq.Header.Set("Content-Type", "application/json")
	itemRec := httptest.NewRecorder()
	router.ServeHTTP(itemRec, itemReq)
	if itemRec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d, body = %s", itemRec.Code, http.StatusCreated, itemRec.Body.String())
	}

	reportReq := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/campaigns/%s/report-summary", campaign.ID), nil)
	reportReq.Header.Set("Authorization", "Bearer demo-token")
	reportReq.Header.Set("X-Workspace-ID", "wks_personal")
	reportRec := httptest.NewRecorder()
	router.ServeHTTP(reportRec, reportReq)
	if reportRec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body = %s", reportRec.Code, http.StatusOK, reportRec.Body.String())
	}
	var summary model.CampaignReportSummary
	if err := json.Unmarshal(reportRec.Body.Bytes(), &summary); err != nil {
		t.Fatalf("unmarshal report summary: %v", err)
	}
	if summary.ContentCount != 1 || summary.PublishJobCount != 1 || summary.ScheduledItemCount != 1 {
		t.Fatalf("unexpected report summary: %#v", summary)
	}
}

func TestLoginRejectsWrongDemoPassword(t *testing.T) {
	router := testWorkspaceRouter()
	body := bytes.NewBufferString(`{
		"email": "demo@geopress.local",
		"password": "wrong-password"
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/auth/login", body)
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusUnauthorized, rec.Body.String())
	}
}

func TestCreateMediaAccountRejectsUnsupportedConnectMethod(t *testing.T) {
	router := testWorkspaceRouter()
	body := bytes.NewBufferString(`{
		"platformId": "plt_xiaohongshu",
		"name": "小红书账号",
		"externalId": "xhs-demo",
		"connectMethodId": "phone_sms_browser",
		"phoneNumber": "17864293035"
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/media-accounts", body)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_personal")
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusBadRequest, rec.Body.String())
	}
}

func TestDefaultManualMediaPlatformsSupportAccountBindingAndPrepare(t *testing.T) {
	router := testWorkspaceRouter()

	listReq := httptest.NewRequest(http.MethodGet, "/api/media-platforms", nil)
	listReq.Header.Set("Authorization", "Bearer demo-token")
	listReq.Header.Set("X-Workspace-ID", "wks_personal")
	listRec := httptest.NewRecorder()
	router.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("platform list status = %d, want %d, body = %s", listRec.Code, http.StatusOK, listRec.Body.String())
	}

	var listResponse struct {
		Items []model.MediaPlatform `json:"items"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listResponse); err != nil {
		t.Fatalf("unmarshal list response: %v", err)
	}
	for _, expected := range []struct {
		id              string
		name            string
		typ             string
		credentialField string
		authMethod      domain.AuthorizationMethod
	}{
		{id: "plt_netease", name: "网易号", typ: platformTypeNetease, credentialField: "qrLogin", authMethod: domain.AuthorizationMethodQRLogin},
		{id: "plt_toutiao", name: "头条号", typ: platformTypeToutiao, credentialField: "qrLogin", authMethod: domain.AuthorizationMethodQRLogin},
		{id: "plt_sohu", name: "搜狐号", typ: platformTypeSohu, credentialField: "phoneNumber", authMethod: domain.AuthorizationMethodPhoneSMS},
	} {
		platform, ok := findMediaPlatformForTest(listResponse.Items, expected.id)
		if !ok {
			t.Fatalf("platform %s not found in %#v", expected.id, listResponse.Items)
		}
		if platform.Name != expected.name || platform.Type != expected.typ || !platform.Enabled || !platform.SupportsArticle || !platform.SupportsImage || platform.SupportsScheduling {
			t.Fatalf("unexpected platform metadata for %s: %#v", expected.id, platform)
		}
		if len(platform.CredentialFields) != 1 || platform.CredentialFields[0] != expected.credentialField {
			t.Fatalf("browser platform should require %s: %#v", expected.credentialField, platform)
		}
		if len(platform.Capabilities.AuthorizationMethods) != 1 || platform.Capabilities.AuthorizationMethods[0] != expected.authMethod {
			t.Fatalf("browser platform auth methods = %#v, want %s", platform.Capabilities.AuthorizationMethods, expected.authMethod)
		}
		if !platform.Capabilities.HasCapability(domain.ConnectorCapabilityAuthorization) ||
			!platform.Capabilities.HasCapability(domain.ConnectorCapabilityContentPublish) {
			t.Fatalf("browser platform should expose authorization and publish capabilities: %#v", platform.Capabilities)
		}
	}

	accountBody := bytes.NewBufferString(`{
		"platformId": "plt_toutiao",
		"name": "头条号账号",
		"externalId": "toutiao-demo",
		"connectMethodId": "qr_browser"
	}`)
	accountReq := httptest.NewRequest(http.MethodPost, "/api/media-accounts", accountBody)
	accountReq.Header.Set("Authorization", "Bearer demo-token")
	accountReq.Header.Set("X-Workspace-ID", "wks_personal")
	accountReq.Header.Set("Content-Type", "application/json")
	accountRec := httptest.NewRecorder()
	router.ServeHTTP(accountRec, accountReq)
	if accountRec.Code != http.StatusCreated {
		t.Fatalf("account create status = %d, want %d, body = %s", accountRec.Code, http.StatusCreated, accountRec.Body.String())
	}
	var account model.MediaAccount
	if err := json.Unmarshal(accountRec.Body.Bytes(), &account); err != nil {
		t.Fatalf("unmarshal account response: %v", err)
	}
	if account.PlatformID != "plt_toutiao" || account.Status != "pending_login" || account.LoginMethod != "qr" {
		t.Fatalf("unexpected browser login account: %#v", account)
	}
	_, handler := testWorkspaceRouterWithHandler()
	handler.accounts = append([]model.MediaAccount{{
		ID:             account.ID,
		WorkspaceID:    "wks_personal",
		PlatformID:     "plt_toutiao",
		Name:           account.Name,
		ExternalID:     account.ExternalID,
		LoginMethod:    "qr",
		CredentialMeta: map[string]string{"browserProfile": "/tmp/geopress-test-profile"},
		Status:         "connected",
	}}, handler.accounts...)
	router = testRouterForHandler(handler)

	prepareBody := bytes.NewBufferString(fmt.Sprintf(`{
		"contentId": "cnt_2001",
		"mediaAccountId": %q
	}`, account.ID))
	prepareReq := httptest.NewRequest(http.MethodPost, "/api/publish/prepare", prepareBody)
	prepareReq.Header.Set("Authorization", "Bearer demo-token")
	prepareReq.Header.Set("X-Workspace-ID", "wks_personal")
	prepareReq.Header.Set("Content-Type", "application/json")
	prepareRec := httptest.NewRecorder()
	jobsBeforePrepare := len(handler.jobs)
	router.ServeHTTP(prepareRec, prepareReq)
	if prepareRec.Code != http.StatusOK {
		t.Fatalf("prepare status = %d, want %d, body = %s", prepareRec.Code, http.StatusOK, prepareRec.Body.String())
	}
	var prepareResponse struct {
		PreparedPost publishing.PreparedPost `json:"preparedPost"`
	}
	if err := json.Unmarshal(prepareRec.Body.Bytes(), &prepareResponse); err != nil {
		t.Fatalf("unmarshal prepare response: %v", err)
	}
	if prepareResponse.PreparedPost.PlatformType != platformTypeToutiao || prepareResponse.PreparedPost.PublishMode != "article" || prepareResponse.PreparedPost.Mode != publishing.ModeBrowserAutomation {
		t.Fatalf("unexpected prepared post: %#v", prepareResponse.PreparedPost)
	}
	if len(handler.jobs) != jobsBeforePrepare {
		t.Fatalf("preview created publish jobs: before=%d after=%d", jobsBeforePrepare, len(handler.jobs))
	}

	createBody, err := json.Marshal(map[string]any{
		"contentId":      "cnt_2001",
		"mediaAccountId": account.ID,
		"preparedPost":   prepareResponse.PreparedPost,
	})
	if err != nil {
		t.Fatalf("marshal create publish job request: %v", err)
	}
	createReq := httptest.NewRequest(http.MethodPost, "/api/publish-jobs", bytes.NewReader(createBody))
	setWorkspaceJSONHeaders(createReq)
	createRec := httptest.NewRecorder()
	router.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create publish job status = %d, want %d, body = %s", createRec.Code, http.StatusCreated, createRec.Body.String())
	}
	var createResponse createPublishJobResponse
	if err := json.Unmarshal(createRec.Body.Bytes(), &createResponse); err != nil {
		t.Fatalf("unmarshal create publish job response: %v", err)
	}
	if createResponse.Job.Status != model.PublishJobManual || createResponse.Job.MediaAccountID != account.ID {
		t.Fatalf("unexpected publish job: %#v", createResponse.Job)
	}
	if createResponse.Job.PackageVersion != model.PublishPackageVersionCurrent || createResponse.Job.PackageDigest == "" || len(createResponse.Job.PackageSnapshot) == 0 {
		t.Fatalf("publish package snapshot was not frozen: %#v", createResponse.Job)
	}
}

func TestAdminUpdateMediaPlatform(t *testing.T) {
	router := testWorkspaceRouter()
	body := bytes.NewBufferString(`{
		"name": "小红书",
		"type": "xiaohongshu",
		"enabled": false,
		"supportsArticle": true,
		"supportsImage": false,
		"supportsScheduling": false,
		"credentialFields": ["qrLogin"]
	}`)
	req := httptest.NewRequest(http.MethodPut, "/api/admin/media-platforms/plt_xiaohongshu", body)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}

	var platform model.MediaPlatform
	if err := json.Unmarshal(rec.Body.Bytes(), &platform); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if platform.ID != "plt_xiaohongshu" || platform.Name != "小红书" || platform.Type != "xiaohongshu" {
		t.Fatalf("unexpected platform identity: %#v", platform)
	}
	if platform.Enabled || !platform.SupportsArticle || platform.SupportsImage || platform.SupportsScheduling {
		t.Fatalf("unexpected platform capabilities: %#v", platform)
	}
	if len(platform.CredentialFields) != 1 || platform.CredentialFields[0] != "qrLogin" {
		t.Fatalf("credential fields = %#v, want qrLogin", platform.CredentialFields)
	}
	if !platform.Capabilities.HasCapability(domain.ConnectorCapabilityAuthorization) ||
		!platform.Capabilities.HasCapability(domain.ConnectorCapabilityContentPublish) {
		t.Fatalf("legacy admin update should retain xiaohongshu capability contract: %#v", platform.Capabilities)
	}

	listReq := httptest.NewRequest(http.MethodGet, "/api/admin/media-platforms", nil)
	listReq.Header.Set("Authorization", "Bearer demo-token")
	listRec := httptest.NewRecorder()
	router.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list status = %d, want %d, body = %s", listRec.Code, http.StatusOK, listRec.Body.String())
	}

	var response struct {
		Items []model.MediaPlatform `json:"items"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal list response: %v", err)
	}
	item, ok := findMediaPlatformForTest(response.Items, "plt_xiaohongshu")
	if !ok {
		t.Fatalf("updated platform not found in list: %#v", response.Items)
	}
	if item.ID != "plt_xiaohongshu" || item.Name != "小红书" || item.Type != "xiaohongshu" {
		t.Fatalf("updated platform not found in list: %#v", response.Items)
	}
	if !item.Capabilities.HasCapability(domain.ConnectorCapabilityAuthorization) ||
		!item.Capabilities.HasCapability(domain.ConnectorCapabilityContentPublish) {
		t.Fatalf("list response should include xiaohongshu capability contract: %#v", item.Capabilities)
	}
}

func findMediaPlatformForTest(items []model.MediaPlatform, id string) (model.MediaPlatform, bool) {
	for _, item := range items {
		if item.ID == id {
			return item, true
		}
	}
	return model.MediaPlatform{}, false
}

func TestAdminUpdateAIConfigSupportsGeminiEmbeddingProvider(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	body := bytes.NewBufferString(`{
		"provider": "openai",
		"openAIBaseUrl": "https://example.test/v1",
		"openAIModel": "gpt-test",
		"openAIAPIKey": "sk-test",
		"embeddingProvider": "gemini",
		"embeddingModel": "gemini-embedding-2",
		"embeddingDimensions": 1536,
		"embeddingApiKey": "gemini-test-key",
		"requestTimeoutSeconds": 60
	}`)
	req := httptest.NewRequest(http.MethodPut, "/api/admin/ai-config", body)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}

	var response ai.PublicConfig
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal response: %v", err)
	}
	if response.EmbeddingProvider != ai.ProviderGemini ||
		response.EmbeddingModel != "gemini-embedding-2" ||
		response.EmbeddingDimensions != 1536 ||
		!response.EmbeddingAPIKeyConfigured ||
		response.EmbeddingAPIKeyPreview == "" ||
		response.EmbeddingAPIKeyPreview == "gemini-test-key" {
		t.Fatalf("unexpected embedding config response: %#v", response)
	}
	if snapshot := handler.aiConfig.Snapshot(); snapshot.GeminiAPIKey != "gemini-test-key" {
		t.Fatalf("runtime Gemini API key = %q, want saved key", snapshot.GeminiAPIKey)
	}

	clearBody := bytes.NewBufferString(`{
		"provider": "openai",
		"openAIBaseUrl": "https://example.test/v1",
		"openAIModel": "gpt-test",
		"embeddingProvider": "gemini",
		"embeddingModel": "gemini-embedding-2",
		"embeddingDimensions": 1536,
		"requestTimeoutSeconds": 60,
		"clearEmbeddingAPIKey": true
	}`)
	clearReq := httptest.NewRequest(http.MethodPut, "/api/admin/ai-config", clearBody)
	clearReq.Header.Set("Authorization", "Bearer demo-token")
	clearReq.Header.Set("Content-Type", "application/json")

	clearRec := httptest.NewRecorder()
	router.ServeHTTP(clearRec, clearReq)
	if clearRec.Code != http.StatusOK {
		t.Fatalf("clear status = %d, want %d, body = %s", clearRec.Code, http.StatusOK, clearRec.Body.String())
	}
	if snapshot := handler.aiConfig.Snapshot(); snapshot.GeminiAPIKey != "" {
		t.Fatalf("runtime Gemini API key = %q, want cleared", snapshot.GeminiAPIKey)
	}
}

func TestAdminManagePlatformKnowledgeMarketplace(t *testing.T) {
	router := testWorkspaceRouter()
	baseBody := bytes.NewBufferString(`{
		"name": "医美合规表达包",
		"description": "医美内容生成的表达边界和风险提示。",
		"category": "合规",
		"priceCents": 19900,
		"currency": "cny",
		"marketplaceListed": true
	}`)
	baseReq := httptest.NewRequest(http.MethodPost, "/api/admin/platform-knowledge-bases", baseBody)
	baseReq.Header.Set("Authorization", "Bearer demo-token")
	baseReq.Header.Set("Content-Type", "application/json")

	baseRec := httptest.NewRecorder()
	router.ServeHTTP(baseRec, baseReq)
	if baseRec.Code != http.StatusCreated {
		t.Fatalf("create base status = %d, want %d, body = %s", baseRec.Code, http.StatusCreated, baseRec.Body.String())
	}

	var base model.PlatformKnowledgeBase
	if err := json.Unmarshal(baseRec.Body.Bytes(), &base); err != nil {
		t.Fatalf("unmarshal base response: %v", err)
	}
	if base.ID == "" || base.Name != "医美合规表达包" || base.Currency != "CNY" || !base.MarketplaceListed {
		t.Fatalf("unexpected base response: %#v", base)
	}
	if base.ItemCount != 0 {
		t.Fatalf("item count = %d, want 0", base.ItemCount)
	}

	itemBody := bytes.NewBufferString(fmt.Sprintf(`{
		"knowledgeBaseId": %q,
		"type": "compliance",
		"title": "禁止绝对化承诺",
		"content": "不要承诺治疗效果，不要使用保证、根治、最安全等绝对化表达。"
	}`, base.ID))
	itemReq := httptest.NewRequest(http.MethodPost, "/api/admin/platform-knowledge-items", itemBody)
	itemReq.Header.Set("Authorization", "Bearer demo-token")
	itemReq.Header.Set("Content-Type", "application/json")

	itemRec := httptest.NewRecorder()
	router.ServeHTTP(itemRec, itemReq)
	if itemRec.Code != http.StatusCreated {
		t.Fatalf("create item status = %d, want %d, body = %s", itemRec.Code, http.StatusCreated, itemRec.Body.String())
	}

	var item model.PlatformKnowledgeItem
	if err := json.Unmarshal(itemRec.Body.Bytes(), &item); err != nil {
		t.Fatalf("unmarshal item response: %v", err)
	}
	if !sameStringSet(item.KnowledgeBaseIDs, []string{base.ID}) || item.Type != "compliance" || !item.Enabled {
		t.Fatalf("unexpected item response: %#v", item)
	}

	listReq := httptest.NewRequest(http.MethodGet, "/api/admin/platform-knowledge-bases", nil)
	listReq.Header.Set("Authorization", "Bearer demo-token")
	listRec := httptest.NewRecorder()
	router.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list bases status = %d, want %d, body = %s", listRec.Code, http.StatusOK, listRec.Body.String())
	}

	var listResponse struct {
		Items []model.PlatformKnowledgeBase `json:"items"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listResponse); err != nil {
		t.Fatalf("unmarshal base list response: %v", err)
	}
	for _, listedBase := range listResponse.Items {
		if listedBase.ID == base.ID {
			if listedBase.ItemCount != 1 {
				t.Fatalf("listed base item count = %d, want 1", listedBase.ItemCount)
			}
			return
		}
	}
	t.Fatalf("created base not found in list: %#v", listResponse.Items)
}

func TestKnowledgeAssetBasesCanBeReassigned(t *testing.T) {
	router := testWorkspaceRouter()
	base := createWorkspaceKnowledgeBase(t, router, "选题素材包")

	body := bytes.NewBufferString(fmt.Sprintf(`{
		"knowledgeBaseIds": ["kb_brand"],
		"title": "客户增长案例",
		"text": "客户通过内容矩阵提升线索质量。",
		"mimeType": "text/markdown",
		"originalFilename": "case.md"
	}`))
	req := httptest.NewRequest(http.MethodPost, "/api/knowledge-assets", body)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_acme")
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create asset status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}

	var created struct {
		Asset  model.KnowledgeAsset   `json:"asset"`
		Chunks []model.KnowledgeChunk `json:"chunks"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("unmarshal asset response: %v", err)
	}
	if !sameStringSet(created.Asset.KnowledgeBaseIDs, []string{"kb_brand"}) {
		t.Fatalf("created asset knowledgeBaseIds = %#v, want kb_brand", created.Asset.KnowledgeBaseIDs)
	}
	if len(created.Chunks) == 0 {
		t.Fatal("created asset chunks should not be empty")
	}

	assignBody := bytes.NewBufferString(fmt.Sprintf(`{
		"knowledgeBaseIds": [%q]
	}`, base.ID))
	assignReq := httptest.NewRequest(http.MethodPut, "/api/knowledge-assets/"+created.Asset.ID+"/bases", assignBody)
	assignReq.Header.Set("Authorization", "Bearer demo-token")
	assignReq.Header.Set("X-Workspace-ID", "wks_acme")
	assignReq.Header.Set("Content-Type", "application/json")

	assignRec := httptest.NewRecorder()
	router.ServeHTTP(assignRec, assignReq)
	if assignRec.Code != http.StatusOK {
		t.Fatalf("assign status = %d, want %d, body = %s", assignRec.Code, http.StatusOK, assignRec.Body.String())
	}

	var reassigned struct {
		Asset  model.KnowledgeAsset   `json:"asset"`
		Chunks []model.KnowledgeChunk `json:"chunks"`
	}
	if err := json.Unmarshal(assignRec.Body.Bytes(), &reassigned); err != nil {
		t.Fatalf("unmarshal reassigned response: %v", err)
	}
	if !sameStringSet(reassigned.Asset.KnowledgeBaseIDs, []string{base.ID}) {
		t.Fatalf("reassigned asset knowledgeBaseIds = %#v, want %s", reassigned.Asset.KnowledgeBaseIDs, base.ID)
	}
	if len(reassigned.Chunks) == 0 || !sameStringSet(reassigned.Chunks[0].KnowledgeBaseIDs, []string{base.ID}) {
		t.Fatalf("reassigned chunk knowledgeBaseIds = %#v, want %s", reassigned.Chunks, base.ID)
	}

	listReq := httptest.NewRequest(http.MethodGet, "/api/knowledge-assets?knowledgeBaseId="+base.ID, nil)
	listReq.Header.Set("Authorization", "Bearer demo-token")
	listReq.Header.Set("X-Workspace-ID", "wks_acme")
	listRec := httptest.NewRecorder()
	router.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list status = %d, want %d, body = %s", listRec.Code, http.StatusOK, listRec.Body.String())
	}

	var listResponse struct {
		Items []model.KnowledgeAsset `json:"items"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listResponse); err != nil {
		t.Fatalf("unmarshal list response: %v", err)
	}

	for _, listedAsset := range listResponse.Items {
		if listedAsset.ID == created.Asset.ID && sameStringSet(listedAsset.KnowledgeBaseIDs, []string{base.ID}) {
			return
		}
	}
	t.Fatalf("reassigned asset not found in base-filtered list: %#v", listResponse.Items)
}

func TestCreateKnowledgeAssetFromJSONProcessesText(t *testing.T) {
	router := testWorkspaceRouter()

	body := bytes.NewBufferString(`{
		"knowledgeBaseIds": ["kb_brand"],
		"title": "增长素材",
		"text": "# 增长素材\n\n客户通过内容矩阵提升线索质量，并建立稳定复盘机制。",
		"mimeType": "text/markdown",
		"originalFilename": "growth.md",
		"tags": ["增长", "复盘"]
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/knowledge-assets", body)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_acme")
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create asset status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}

	var response struct {
		Asset  model.KnowledgeAsset          `json:"asset"`
		Task   model.KnowledgeProcessingTask `json:"task"`
		Chunks []model.KnowledgeChunk        `json:"chunks"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal asset response: %v", err)
	}
	if response.Asset.Status != "ready" || response.Asset.Progress != 100 {
		t.Fatalf("asset status/progress = %s/%d, want ready/100", response.Asset.Status, response.Asset.Progress)
	}
	if response.Task.Status != "succeeded" {
		t.Fatalf("task status = %s, want succeeded", response.Task.Status)
	}
	if len(response.Chunks) == 0 {
		t.Fatalf("chunks is empty")
	}
	if !sameStringSet(response.Chunks[0].KnowledgeBaseIDs, []string{"kb_brand"}) {
		t.Fatalf("chunk knowledgeBaseIds = %#v, want kb_brand", response.Chunks[0].KnowledgeBaseIDs)
	}
	if !bytes.Contains([]byte(response.Chunks[0].SearchText), []byte("品牌与产品资料")) {
		t.Fatalf("searchText does not include knowledge base name: %s", response.Chunks[0].SearchText)
	}

	chunkReq := httptest.NewRequest(http.MethodGet, "/api/knowledge-assets/"+response.Asset.ID+"/chunks", nil)
	chunkReq.Header.Set("Authorization", "Bearer demo-token")
	chunkReq.Header.Set("X-Workspace-ID", "wks_acme")
	chunkRec := httptest.NewRecorder()
	router.ServeHTTP(chunkRec, chunkReq)
	if chunkRec.Code != http.StatusOK {
		t.Fatalf("list chunks status = %d, want %d, body = %s", chunkRec.Code, http.StatusOK, chunkRec.Body.String())
	}
}

func TestRebuildKnowledgeBaseEmbeddingsRequiresConfiguredProvider(t *testing.T) {
	router := testWorkspaceRouter()
	req := httptest.NewRequest(http.MethodPost, "/api/knowledge-bases/kb_brand/embeddings/rebuild", bytes.NewBufferString(`{}`))
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_acme")
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusConflict {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusConflict, rec.Body.String())
	}
}

func TestCreateKnowledgeAssetDoesNotAutoEmbedBasicChunksWhenProviderConfigured(t *testing.T) {
	embeddingServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		t.Fatalf("basic knowledge upload should not call embedding provider, got %s", r.URL.Path)
	}))
	defer embeddingServer.Close()

	handler := NewWorkspaceHandler(nil, ai.NewRuntimeConfig(ai.Config{
		Provider:            ai.ProviderMock,
		EmbeddingProvider:   ai.ProviderOpenAI,
		EmbeddingModel:      "text-embedding-3-small",
		EmbeddingDimensions: 3,
		OpenAIAPIKey:        "test-key",
		OpenAIBaseURL:       embeddingServer.URL,
	}))
	handler.browserLogin = fakeBrowserLoginService{}
	router := testRouterForHandler(handler)

	body := bytes.NewBufferString(`{
		"knowledgeBaseIds": ["kb_brand"],
		"title": "基础拆分素材",
		"text": "普通上传只需要生成基础知识片段，不应自动写入向量索引。",
		"mimeType": "text/markdown",
		"originalFilename": "basic-chunks.md"
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/knowledge-assets", body)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_acme")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create asset status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}
	var response struct {
		Asset  model.KnowledgeAsset   `json:"asset"`
		Chunks []model.KnowledgeChunk `json:"chunks"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal asset response: %v", err)
	}
	if len(response.Chunks) == 0 {
		t.Fatal("created chunks should not be empty")
	}
	chunks := listKnowledgeAssetChunksForTest(t, router, response.Asset.ID)
	if len(chunks) == 0 || chunks[0].EmbeddingStatus != "disabled" || chunks[0].EmbeddingModel != "" || chunks[0].EmbeddingDimensions != 0 {
		t.Fatalf("basic chunk embedding state = %#v, want disabled with no model/dimensions", chunks)
	}
	tasks := listKnowledgeAssetTasksForTest(t, router, response.Asset.ID)
	if hasKnowledgeTaskWithStatuses(tasks, "embedding_rebuild", []string{"queued", "running", "succeeded", "failed"}) {
		t.Fatalf("basic upload should not create embedding task: %#v", tasks)
	}
}

func TestCreateKnowledgeAssetAllowsUnclassifiedAsset(t *testing.T) {
	router := testWorkspaceRouter()

	body := bytes.NewBufferString(`{
		"title": "未分类产品定位",
		"text": "产品定位：面向内容团队的自动发布平台。",
		"mimeType": "text/markdown",
		"originalFilename": "positioning.md"
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/knowledge-assets", body)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_acme")
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create unclassified asset status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}

	var response struct {
		Asset  model.KnowledgeAsset   `json:"asset"`
		Chunks []model.KnowledgeChunk `json:"chunks"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal unclassified asset response: %v", err)
	}
	if len(response.Asset.KnowledgeBaseIDs) != 0 {
		t.Fatalf("asset knowledgeBaseIds = %#v, want unclassified empty list", response.Asset.KnowledgeBaseIDs)
	}
	if len(response.Chunks) == 0 {
		t.Fatal("unclassified asset should still produce chunks")
	}
	if len(response.Chunks[0].KnowledgeBaseIDs) != 0 {
		t.Fatalf("chunk knowledgeBaseIds = %#v, want empty list", response.Chunks[0].KnowledgeBaseIDs)
	}
	if !bytes.Contains([]byte(response.Chunks[0].SearchText), []byte("未分类产品定位")) {
		t.Fatalf("searchText should include asset title: %s", response.Chunks[0].SearchText)
	}
}

func TestKnowledgeAssetBasesCanBeCleared(t *testing.T) {
	router := testWorkspaceRouter()

	body := bytes.NewBufferString(`{
		"knowledgeBaseIds": ["kb_brand"],
		"title": "可解绑素材",
		"text": "这个资产可以从知识库中移出，成为未分类资产。",
		"mimeType": "text/markdown",
		"originalFilename": "unbind.md"
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/knowledge-assets", body)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_acme")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create asset status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}

	var created struct {
		Asset model.KnowledgeAsset `json:"asset"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("unmarshal asset response: %v", err)
	}

	clearReq := httptest.NewRequest(http.MethodPut, "/api/knowledge-assets/"+created.Asset.ID+"/bases", bytes.NewBufferString(`{"knowledgeBaseIds":[]}`))
	clearReq.Header.Set("Authorization", "Bearer demo-token")
	clearReq.Header.Set("X-Workspace-ID", "wks_acme")
	clearReq.Header.Set("Content-Type", "application/json")
	clearRec := httptest.NewRecorder()
	router.ServeHTTP(clearRec, clearReq)
	if clearRec.Code != http.StatusOK {
		t.Fatalf("clear bases status = %d, want %d, body = %s", clearRec.Code, http.StatusOK, clearRec.Body.String())
	}

	var cleared struct {
		Asset  model.KnowledgeAsset   `json:"asset"`
		Chunks []model.KnowledgeChunk `json:"chunks"`
	}
	if err := json.Unmarshal(clearRec.Body.Bytes(), &cleared); err != nil {
		t.Fatalf("unmarshal cleared response: %v", err)
	}
	if len(cleared.Asset.KnowledgeBaseIDs) != 0 {
		t.Fatalf("asset knowledgeBaseIds = %#v, want empty", cleared.Asset.KnowledgeBaseIDs)
	}
	if len(cleared.Chunks) == 0 || len(cleared.Chunks[0].KnowledgeBaseIDs) != 0 {
		t.Fatalf("chunk knowledgeBaseIds = %#v, want empty", cleared.Chunks)
	}

	listReq := httptest.NewRequest(http.MethodGet, "/api/knowledge-assets?knowledgeBaseId=kb_brand", nil)
	listReq.Header.Set("Authorization", "Bearer demo-token")
	listReq.Header.Set("X-Workspace-ID", "wks_acme")
	listRec := httptest.NewRecorder()
	router.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list assets status = %d, want %d, body = %s", listRec.Code, http.StatusOK, listRec.Body.String())
	}
	var listResponse struct {
		Items []model.KnowledgeAsset `json:"items"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listResponse); err != nil {
		t.Fatalf("unmarshal list response: %v", err)
	}
	for _, item := range listResponse.Items {
		if item.ID == created.Asset.ID {
			t.Fatalf("cleared asset should not be listed under kb_brand: %#v", listResponse.Items)
		}
	}
}

func TestKnowledgeAssetCanMoveToTrashAndRestore(t *testing.T) {
	router := testWorkspaceRouter()

	createBody := bytes.NewBufferString(`{
		"knowledgeBaseIds": ["kb_brand"],
		"title": "可删除素材",
		"text": "这个资产可以进入垃圾箱，再恢复。",
		"mimeType": "text/markdown",
		"originalFilename": "trash.md"
	}`)
	createReq := httptest.NewRequest(http.MethodPost, "/api/knowledge-assets", createBody)
	createReq.Header.Set("Authorization", "Bearer demo-token")
	createReq.Header.Set("X-Workspace-ID", "wks_acme")
	createReq.Header.Set("Content-Type", "application/json")
	createRec := httptest.NewRecorder()
	router.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create asset status = %d, want %d, body = %s", createRec.Code, http.StatusCreated, createRec.Body.String())
	}
	var created struct {
		Asset model.KnowledgeAsset `json:"asset"`
	}
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatalf("unmarshal created asset: %v", err)
	}

	trashReq := httptest.NewRequest(http.MethodPost, "/api/knowledge-assets/"+created.Asset.ID+"/trash", nil)
	trashReq.Header.Set("Authorization", "Bearer demo-token")
	trashReq.Header.Set("X-Workspace-ID", "wks_acme")
	trashRec := httptest.NewRecorder()
	router.ServeHTTP(trashRec, trashReq)
	if trashRec.Code != http.StatusOK {
		t.Fatalf("trash asset status = %d, want %d, body = %s", trashRec.Code, http.StatusOK, trashRec.Body.String())
	}

	listReq := httptest.NewRequest(http.MethodGet, "/api/knowledge-assets", nil)
	listReq.Header.Set("Authorization", "Bearer demo-token")
	listReq.Header.Set("X-Workspace-ID", "wks_acme")
	listRec := httptest.NewRecorder()
	router.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("list status = %d, want %d, body = %s", listRec.Code, http.StatusOK, listRec.Body.String())
	}
	var listResponse struct {
		Items []model.KnowledgeAsset `json:"items"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &listResponse); err != nil {
		t.Fatalf("unmarshal list response: %v", err)
	}
	for _, item := range listResponse.Items {
		if item.ID == created.Asset.ID {
			t.Fatalf("trashed asset should not be listed: %#v", listResponse.Items)
		}
	}

	trashListReq := httptest.NewRequest(http.MethodGet, "/api/knowledge-trash", nil)
	trashListReq.Header.Set("Authorization", "Bearer demo-token")
	trashListReq.Header.Set("X-Workspace-ID", "wks_acme")
	trashListRec := httptest.NewRecorder()
	router.ServeHTTP(trashListRec, trashListReq)
	if trashListRec.Code != http.StatusOK {
		t.Fatalf("trash list status = %d, want %d, body = %s", trashListRec.Code, http.StatusOK, trashListRec.Body.String())
	}
	var trashListResponse struct {
		KnowledgeAssets []model.KnowledgeAsset `json:"knowledgeAssets"`
	}
	if err := json.Unmarshal(trashListRec.Body.Bytes(), &trashListResponse); err != nil {
		t.Fatalf("unmarshal trash list response: %v", err)
	}
	if len(trashListResponse.KnowledgeAssets) == 0 {
		t.Fatal("trash list should include deleted asset")
	}

	restoreReq := httptest.NewRequest(http.MethodPost, "/api/knowledge-assets/"+created.Asset.ID+"/restore", nil)
	restoreReq.Header.Set("Authorization", "Bearer demo-token")
	restoreReq.Header.Set("X-Workspace-ID", "wks_acme")
	restoreRec := httptest.NewRecorder()
	router.ServeHTTP(restoreRec, restoreReq)
	if restoreRec.Code != http.StatusOK {
		t.Fatalf("restore status = %d, want %d, body = %s", restoreRec.Code, http.StatusOK, restoreRec.Body.String())
	}
	restored := getKnowledgeAssetForTest(t, router, created.Asset.ID)
	if restored.Status != "ready" || restored.DeletedAt != nil {
		t.Fatalf("restored asset status/deletedAt = %s/%v, want ready/nil", restored.Status, restored.DeletedAt)
	}
}

func TestKnowledgeAssetProcessingCanBeRetried(t *testing.T) {
	router := testWorkspaceRouter()

	body := bytes.NewBufferString(`{
		"knowledgeBaseIds": ["kb_brand"],
		"title": "可重试素材",
		"text": "第一次拆分后，可以重新解析并生成新的 chunk。",
		"mimeType": "text/markdown",
		"originalFilename": "retry.md"
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/knowledge-assets", body)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_acme")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create asset status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}
	var created struct {
		Asset  model.KnowledgeAsset   `json:"asset"`
		Chunks []model.KnowledgeChunk `json:"chunks"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("unmarshal created response: %v", err)
	}
	if len(created.Chunks) == 0 {
		t.Fatal("created chunks should not be empty")
	}

	retryReq := httptest.NewRequest(http.MethodPost, "/api/knowledge-assets/"+created.Asset.ID+"/retry", nil)
	retryReq.Header.Set("Authorization", "Bearer demo-token")
	retryReq.Header.Set("X-Workspace-ID", "wks_acme")
	retryRec := httptest.NewRecorder()
	router.ServeHTTP(retryRec, retryReq)
	if retryRec.Code != http.StatusOK {
		t.Fatalf("retry status = %d, want %d, body = %s", retryRec.Code, http.StatusOK, retryRec.Body.String())
	}
	var retried struct {
		Asset  model.KnowledgeAsset          `json:"asset"`
		Task   model.KnowledgeProcessingTask `json:"task"`
		Chunks []model.KnowledgeChunk        `json:"chunks"`
	}
	if err := json.Unmarshal(retryRec.Body.Bytes(), &retried); err != nil {
		t.Fatalf("unmarshal retry response: %v", err)
	}
	if retried.Asset.Status != "ready" || retried.Task.Status != "succeeded" || len(retried.Chunks) == 0 {
		t.Fatalf("retry result asset/task/chunks = %s/%s/%d, want ready/succeeded/non-empty", retried.Asset.Status, retried.Task.Status, len(retried.Chunks))
	}
	if !strings.HasPrefix(retried.Task.ID, "kbpt_retry_") {
		t.Fatalf("retry task id = %q, want retry task", retried.Task.ID)
	}
}

func TestReadyKnowledgeAssetCanBeAIEnhancedLater(t *testing.T) {
	router := testWorkspaceRouter()

	body := bytes.NewBufferString(`{
		"knowledgeBaseIds": ["kb_brand"],
		"title": "后置增强素材",
		"text": "先用基础拆分上线，之后再使用 AI 增强。",
		"mimeType": "text/markdown",
		"originalFilename": "later-enhance.md",
		"tags": ["后置增强"]
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/knowledge-assets", body)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_acme")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create asset status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}
	var created struct {
		Asset  model.KnowledgeAsset   `json:"asset"`
		Chunks []model.KnowledgeChunk `json:"chunks"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("unmarshal created response: %v", err)
	}
	if created.Asset.Status != "ready" || created.Asset.AIEnhancementEnabled || created.Asset.AIEnhancementStatus != "disabled" {
		t.Fatalf("created asset status/ai enabled/ai status = %s/%v/%s, want ready/false/disabled", created.Asset.Status, created.Asset.AIEnhancementEnabled, created.Asset.AIEnhancementStatus)
	}
	if len(created.Chunks) == 0 {
		t.Fatal("created chunks should not be empty")
	}

	enhanceReq := httptest.NewRequest(http.MethodPost, "/api/knowledge-assets/"+created.Asset.ID+"/ai-enhancement", nil)
	enhanceReq.Header.Set("Authorization", "Bearer demo-token")
	enhanceReq.Header.Set("X-Workspace-ID", "wks_acme")
	enhanceRec := httptest.NewRecorder()
	router.ServeHTTP(enhanceRec, enhanceReq)
	if enhanceRec.Code != http.StatusOK {
		t.Fatalf("enhance status = %d, want %d, body = %s", enhanceRec.Code, http.StatusOK, enhanceRec.Body.String())
	}
	var queued struct {
		Asset  model.KnowledgeAsset          `json:"asset"`
		Task   model.KnowledgeProcessingTask `json:"task"`
		Chunks []model.KnowledgeChunk        `json:"chunks"`
	}
	if err := json.Unmarshal(enhanceRec.Body.Bytes(), &queued); err != nil {
		t.Fatalf("unmarshal enhance response: %v", err)
	}
	if !queued.Asset.AIEnhancementEnabled || queued.Asset.AIEnhancementStatus != "pending" {
		t.Fatalf("queued asset ai enabled/status = %v/%s, want true/pending", queued.Asset.AIEnhancementEnabled, queued.Asset.AIEnhancementStatus)
	}
	if queued.Task.TaskType != "ai_enhance" || queued.Task.Status != "queued" {
		t.Fatalf("queued task = %#v, want queued ai_enhance", queued.Task)
	}
	if len(queued.Chunks) == 0 {
		t.Fatal("enhance response should keep existing chunks")
	}

	finalTasks := waitForKnowledgeTaskStatus(t, router, created.Asset.ID, "ai_enhance", "succeeded")
	if !hasKnowledgeTask(finalTasks, "ai_enhance", "succeeded") {
		t.Fatalf("ai_enhance succeeded task not found: %#v", finalTasks)
	}
	finalAsset := getKnowledgeAssetForTest(t, router, created.Asset.ID)
	if finalAsset.Status != "ready" || finalAsset.AIEnhancementStatus != "succeeded" {
		t.Fatalf("final asset status/ai status = %s/%s, want ready/succeeded", finalAsset.Status, finalAsset.AIEnhancementStatus)
	}
}

func TestReadyKnowledgeAssetAIEnhancementRequiresVIP(t *testing.T) {
	router := testWorkspaceRouter()

	body := bytes.NewBufferString(`{
		"knowledgeBaseIds": ["kb_brand"],
		"title": "非 VIP 后置增强素材",
		"text": "普通用户可以基础拆分，但不能后续 AI 增强。",
		"mimeType": "text/markdown",
		"originalFilename": "free-later-enhance.md"
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/knowledge-assets", body)
	req.Header.Set("Authorization", "Bearer growth-token")
	req.Header.Set("X-Workspace-ID", "wks_acme")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create asset status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}
	var created struct {
		Asset model.KnowledgeAsset `json:"asset"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("unmarshal created response: %v", err)
	}

	enhanceReq := httptest.NewRequest(http.MethodPost, "/api/knowledge-assets/"+created.Asset.ID+"/ai-enhancement", nil)
	enhanceReq.Header.Set("Authorization", "Bearer growth-token")
	enhanceReq.Header.Set("X-Workspace-ID", "wks_acme")
	enhanceRec := httptest.NewRecorder()
	router.ServeHTTP(enhanceRec, enhanceReq)
	if enhanceRec.Code != http.StatusForbidden {
		t.Fatalf("enhance status = %d, want %d, body = %s", enhanceRec.Code, http.StatusForbidden, enhanceRec.Body.String())
	}
}

func TestCreateKnowledgeAssetPDFStoresFailedProcessingTask(t *testing.T) {
	router := testWorkspaceRouter()
	body := &bytes.Buffer{}
	writer := multipart.NewWriter(body)
	if err := writer.WriteField("knowledgeBaseIds", "kb_brand"); err != nil {
		t.Fatalf("write knowledgeBaseIds: %v", err)
	}
	if err := writer.WriteField("title", "产品白皮书"); err != nil {
		t.Fatalf("write title: %v", err)
	}
	part, err := writer.CreateFormFile("file", "whitepaper.pdf")
	if err != nil {
		t.Fatalf("create form file: %v", err)
	}
	if _, err := part.Write([]byte("%PDF-1.4\nunsupported pdf body")); err != nil {
		t.Fatalf("write form file: %v", err)
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	req := httptest.NewRequest(http.MethodPost, "/api/knowledge-assets", body)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_acme")
	req.Header.Set("Content-Type", writer.FormDataContentType())

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create pdf asset status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}

	var response struct {
		Asset model.KnowledgeAsset          `json:"asset"`
		Task  model.KnowledgeProcessingTask `json:"task"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal pdf response: %v", err)
	}
	if response.Asset.Status != "failed" || response.Task.Status != "failed" {
		t.Fatalf("asset/task status = %s/%s, want failed/failed", response.Asset.Status, response.Task.Status)
	}
	if response.Asset.ErrorMessage == "" || response.Task.ErrorMessage == "" {
		t.Fatalf("expected extraction error messages, got asset=%q task=%q", response.Asset.ErrorMessage, response.Task.ErrorMessage)
	}

	taskReq := httptest.NewRequest(http.MethodGet, "/api/knowledge-assets/"+response.Asset.ID+"/tasks", nil)
	taskReq.Header.Set("Authorization", "Bearer demo-token")
	taskReq.Header.Set("X-Workspace-ID", "wks_acme")
	taskRec := httptest.NewRecorder()
	router.ServeHTTP(taskRec, taskReq)
	if taskRec.Code != http.StatusOK {
		t.Fatalf("list tasks status = %d, want %d, body = %s", taskRec.Code, http.StatusOK, taskRec.Body.String())
	}

	enhanceReq := httptest.NewRequest(http.MethodPost, "/api/knowledge-assets/"+response.Asset.ID+"/ai-enhancement", nil)
	enhanceReq.Header.Set("Authorization", "Bearer demo-token")
	enhanceReq.Header.Set("X-Workspace-ID", "wks_acme")
	enhanceRec := httptest.NewRecorder()
	router.ServeHTTP(enhanceRec, enhanceReq)
	if enhanceRec.Code != http.StatusConflict {
		t.Fatalf("enhance failed asset status = %d, want %d, body = %s", enhanceRec.Code, http.StatusConflict, enhanceRec.Body.String())
	}
}

func TestCreateKnowledgeAssetAIEnhancementRequiresVIP(t *testing.T) {
	router := testWorkspaceRouter()

	body := bytes.NewBufferString(`{
		"knowledgeBaseIds": ["kb_brand"],
		"title": "增长素材",
		"text": "客户通过内容矩阵提升线索质量。",
		"aiEnhancementEnabled": true
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/knowledge-assets", body)
	req.Header.Set("Authorization", "Bearer growth-token")
	req.Header.Set("X-Workspace-ID", "wks_acme")
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusForbidden, rec.Body.String())
	}
}

func TestCreateKnowledgeAssetAIEnhancementForVIP(t *testing.T) {
	router := testWorkspaceRouter()

	body := bytes.NewBufferString(`{
		"knowledgeBaseIds": ["kb_brand"],
		"title": "增长素材",
		"text": "客户通过内容矩阵提升线索质量，并建立稳定复盘机制。",
		"mimeType": "text/markdown",
		"originalFilename": "growth.md",
		"tags": ["增长", "复盘"],
		"aiEnhancementEnabled": true
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/knowledge-assets", body)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_acme")
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create asset status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}

	var response struct {
		Asset  model.KnowledgeAsset          `json:"asset"`
		Task   model.KnowledgeProcessingTask `json:"task"`
		Chunks []model.KnowledgeChunk        `json:"chunks"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal asset response: %v", err)
	}
	if response.Asset.Status != "ready" || response.Asset.AIEnhancementStatus != "pending" {
		t.Fatalf("asset status/ai status = %s/%s, want ready/pending", response.Asset.Status, response.Asset.AIEnhancementStatus)
	}
	if response.Task.TaskType != "extract" || response.Task.Status != "succeeded" {
		t.Fatalf("response task = %#v, want succeeded extract task", response.Task)
	}
	if len(response.Chunks) == 0 {
		t.Fatal("default chunks should be returned")
	}
	if response.Chunks[0].EmbeddingStatus != "disabled" {
		t.Fatalf("default chunk embeddingStatus = %s, want disabled", response.Chunks[0].EmbeddingStatus)
	}
	if bytes.Contains([]byte(response.Asset.ExtractedText), []byte("### 使用边界")) || knowledgeChunksContain(response.Chunks, "仅使用上方已确认信息") {
		t.Fatalf("POST response waited for AI-enhanced markdown: asset=%s chunks=%#v", response.Asset.ExtractedText, response.Chunks)
	}
	if !sameStringSet(response.Chunks[0].KnowledgeBaseIDs, []string{"kb_brand"}) {
		t.Fatalf("chunk knowledgeBaseIds = %#v, want kb_brand", response.Chunks[0].KnowledgeBaseIDs)
	}
	if !knowledgeChunksSearchTextContain(response.Chunks, "品牌与产品资料") {
		t.Fatalf("searchText missing base name: %#v", response.Chunks)
	}

	initialTasks := listKnowledgeAssetTasksForTest(t, router, response.Asset.ID)
	if !hasKnowledgeTaskWithStatuses(initialTasks, "ai_enhance", []string{"queued", "running", "succeeded"}) {
		t.Fatalf("ai_enhance queued/running/succeeded task not found: %#v", initialTasks)
	}

	finalTasks := waitForKnowledgeTaskStatus(t, router, response.Asset.ID, "ai_enhance", "succeeded")
	if !hasKnowledgeTask(finalTasks, "ai_enhance", "succeeded") {
		t.Fatalf("ai_enhance succeeded task not found: %#v", finalTasks)
	}
	finalAsset := getKnowledgeAssetForTest(t, router, response.Asset.ID)
	if finalAsset.Status != "ready" || finalAsset.AIEnhancementStatus != "succeeded" {
		t.Fatalf("final asset status/ai status = %s/%s, want ready/succeeded", finalAsset.Status, finalAsset.AIEnhancementStatus)
	}
	finalChunks := listKnowledgeAssetChunksForTest(t, router, response.Asset.ID)
	if len(finalChunks) == 0 {
		t.Fatal("enhanced chunks should be persisted")
	}
	if !bytes.Contains([]byte(finalAsset.ExtractedText), []byte("### 使用边界")) || !knowledgeChunksContain(finalChunks, "仅使用上方已确认信息") {
		t.Fatalf("chunks were not AI-enhanced markdown: asset=%s chunks=%#v", finalAsset.ExtractedText, finalChunks)
	}
	if !knowledgeChunksSearchTextContain(finalChunks, "品牌与产品资料") ||
		!knowledgeChunksSearchTextContain(finalChunks, "使用边界") {
		t.Fatalf("searchText missing base name or enhanced content: %#v", finalChunks)
	}
}

func TestAIEnhancedKnowledgeAssetAutoEmbedsReplacedChunksWhenProviderConfigured(t *testing.T) {
	embeddingServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/embeddings" {
			t.Fatalf("embedding path = %s, want /embeddings", r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"model":"text-embedding-3-small","data":[{"embedding":[0.21,0.32,0.43]}],"usage":{"input_tokens":4,"total_tokens":4}}`))
	}))
	defer embeddingServer.Close()

	handler := NewWorkspaceHandler(nil, ai.NewRuntimeConfig(ai.Config{
		Provider:            ai.ProviderMock,
		EmbeddingProvider:   ai.ProviderOpenAI,
		EmbeddingModel:      "text-embedding-3-small",
		EmbeddingDimensions: 3,
		OpenAIAPIKey:        "test-key",
		OpenAIBaseURL:       embeddingServer.URL,
	}))
	handler.browserLogin = fakeBrowserLoginService{}
	router := testRouterForHandler(handler)

	body := bytes.NewBufferString(`{
		"knowledgeBaseIds": ["kb_brand"],
		"title": "增强后向量化素材",
		"text": "客户通过内容矩阵提升线索质量，并建立稳定复盘机制。",
		"mimeType": "text/markdown",
		"originalFilename": "enhanced-auto-embed.md",
		"aiEnhancementEnabled": true
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/knowledge-assets", body)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_acme")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create asset status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}

	var response struct {
		Asset model.KnowledgeAsset `json:"asset"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal asset response: %v", err)
	}
	_ = waitForKnowledgeTaskStatus(t, router, response.Asset.ID, "ai_enhance", "succeeded")
	_ = waitForKnowledgeTaskStatus(t, router, response.Asset.ID, "embedding_rebuild", "succeeded")

	chunks := listKnowledgeAssetChunksForTest(t, router, response.Asset.ID)
	if len(chunks) == 0 || chunks[0].EmbeddingStatus != "ready" || chunks[0].EmbeddingDimensions != 3 {
		t.Fatalf("enhanced chunk embedding state = %#v, want ready/3", chunks)
	}
	if !knowledgeChunksContain(chunks, "仅使用上方已确认信息") {
		t.Fatalf("expected enhanced chunks after embedding: %#v", chunks)
	}
}

func TestCreateKnowledgeAssetAIEnhancementFallsBackWhenOpenAIUnavailable(t *testing.T) {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	apiGroup := router.Group("/api")
	handler := NewWorkspaceHandler(nil, ai.NewRuntimeConfig(ai.Config{Provider: ai.ProviderOpenAI}))
	handler.browserLogin = fakeBrowserLoginService{}
	handler.Register(apiGroup, middleware.AuthWithTokenResolver(handler.ResolveUserSession))

	body := bytes.NewBufferString(`{
		"knowledgeBaseIds": ["kb_brand"],
		"title": "增长素材",
		"text": "客户通过内容矩阵提升线索质量。",
		"mimeType": "text/markdown",
		"originalFilename": "growth.md",
		"aiEnhancementEnabled": true
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/knowledge-assets", body)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_acme")
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create asset status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}

	var response struct {
		Asset  model.KnowledgeAsset   `json:"asset"`
		Chunks []model.KnowledgeChunk `json:"chunks"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal asset response: %v", err)
	}
	if response.Asset.Status != "ready" || response.Asset.AIEnhancementStatus != "pending" {
		t.Fatalf("asset status/ai status = %s/%s, want ready/pending fallback", response.Asset.Status, response.Asset.AIEnhancementStatus)
	}
	if len(response.Chunks) == 0 {
		t.Fatal("fallback should leave usable chunks")
	}

	finalTasks := waitForKnowledgeTaskStatus(t, router, response.Asset.ID, "ai_enhance", "succeeded")
	if !hasKnowledgeTask(finalTasks, "ai_enhance", "succeeded") {
		t.Fatalf("fallback ai_enhance succeeded task not found: %#v", finalTasks)
	}
	finalAsset := getKnowledgeAssetForTest(t, router, response.Asset.ID)
	if finalAsset.Status != "ready" || finalAsset.AIEnhancementStatus != "succeeded" {
		t.Fatalf("final asset status/ai status = %s/%s, want ready/succeeded fallback", finalAsset.Status, finalAsset.AIEnhancementStatus)
	}
	if fallback, ok := finalAsset.Metadata["aiEnhancementFallback"].(bool); !ok || !fallback {
		t.Fatalf("fallback metadata missing: %#v", finalAsset.Metadata)
	}
	if finalAsset.Metadata["aiEnhancementFallbackError"] == "" {
		t.Fatalf("fallback error metadata missing: %#v", finalAsset.Metadata)
	}
}

func TestWorkspaceKnowledgeItemRoutesAreNotRegistered(t *testing.T) {
	router := testWorkspaceRouter()

	cases := []struct {
		method string
		path   string
		body   string
	}{
		{method: http.MethodGet, path: "/api/knowledge-items"},
		{method: http.MethodPost, path: "/api/knowledge-items", body: `{"title":"旧条目","content":"旧内容","knowledgeBaseIds":["kb_brand"]}`},
		{method: http.MethodPost, path: "/api/knowledge-items/assign-bases", body: `{"knowledgeItemIds":["kbi_1001"],"knowledgeBaseIds":["kb_brand"]}`},
		{method: http.MethodPost, path: "/api/knowledge-items/format", body: `{"title":"旧格式化","content":"旧内容"}`},
	}
	for _, tc := range cases {
		req := httptest.NewRequest(tc.method, tc.path, bytes.NewBufferString(tc.body))
		req.Header.Set("Authorization", "Bearer demo-token")
		req.Header.Set("X-Workspace-ID", "wks_acme")
		req.Header.Set("Content-Type", "application/json")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s %s status = %d, want %d, body = %s", tc.method, tc.path, rec.Code, http.StatusNotFound, rec.Body.String())
		}
	}
}

func TestExtractKeywordsFromMarkdownPromptUsesCoreThemes(t *testing.T) {
	keywords := extractKeywordsFromMarkdownPrompt("## 生成目标\n\n- 写增长内容\n\n## 核心主题\n\n- 内容营销\n- 增长\n\n## 事实边界\n\n- 不编造")
	if !sameStringSet(keywords, []string{"内容营销", "增长"}) {
		t.Fatalf("keywords = %#v, want core themes", keywords)
	}
}

func TestAdminCanUpgradeUserSubscriptionForFormatting(t *testing.T) {
	router := testWorkspaceRouter()
	upgradeBody := bytes.NewBufferString(`{
		"subscriptionTier": "vip",
		"subscriptionStatus": "active",
		"subscriptionExpiresAt": "2099-01-01T00:00:00Z"
	}`)
	upgradeReq := httptest.NewRequest(http.MethodPut, "/api/admin/users/usr_growth/subscription", upgradeBody)
	upgradeReq.Header.Set("Authorization", "Bearer demo-token")
	upgradeReq.Header.Set("Content-Type", "application/json")

	upgradeRec := httptest.NewRecorder()
	router.ServeHTTP(upgradeRec, upgradeReq)
	if upgradeRec.Code != http.StatusOK {
		t.Fatalf("upgrade status = %d, want %d, body = %s", upgradeRec.Code, http.StatusOK, upgradeRec.Body.String())
	}

	body := bytes.NewBufferString(`{
		"title": "升级后增强",
		"text": "增长用户升级 VIP 后可以使用 AI 增强资产。",
		"mimeType": "text/markdown",
		"originalFilename": "vip.md",
		"aiEnhancementEnabled": true
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/knowledge-assets", body)
	req.Header.Set("Authorization", "Bearer growth-token")
	req.Header.Set("X-Workspace-ID", "wks_acme")
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create enhanced asset status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}
}

func TestFreeUserImageAndPDFKnowledgeAssetsRequirePaidOCR(t *testing.T) {
	router := testWorkspaceRouter()

	cases := []struct {
		name             string
		mimeType         string
		originalFilename string
		text             string
	}{
		{
			name:             "image",
			mimeType:         "image/png",
			originalFilename: "poster.png",
			text:             "not-a-real-image",
		},
		{
			name:             "pdf",
			mimeType:         "application/pdf",
			originalFilename: "deck.pdf",
			text:             "%PDF-1.4\nnot-a-real-pdf",
		},
	}
	for _, tc := range cases {
		body := bytes.NewBufferString(fmt.Sprintf(`{
			"title": "OCR %s",
			"text": %q,
			"mimeType": %q,
			"originalFilename": %q
		}`, tc.name, tc.text, tc.mimeType, tc.originalFilename))
		req := httptest.NewRequest(http.MethodPost, "/api/knowledge-assets", body)
		req.Header.Set("Authorization", "Bearer growth-token")
		req.Header.Set("X-Workspace-ID", "wks_acme")
		req.Header.Set("Content-Type", "application/json")

		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		if rec.Code != http.StatusCreated {
			t.Fatalf("%s create status = %d, want %d, body = %s", tc.name, rec.Code, http.StatusCreated, rec.Body.String())
		}

		var response struct {
			Asset model.KnowledgeAsset `json:"asset"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
			t.Fatalf("%s unmarshal response: %v", tc.name, err)
		}
		if response.Asset.Status != "failed" {
			t.Fatalf("%s asset status = %q, want failed", tc.name, response.Asset.Status)
		}
		if !strings.Contains(response.Asset.ErrorMessage, "paid subscription") {
			t.Fatalf("%s error = %q, want paid subscription hint", tc.name, response.Asset.ErrorMessage)
		}
		if required, ok := response.Asset.Metadata["ocrRequired"].(bool); !ok || !required {
			t.Fatalf("%s ocrRequired metadata missing: %#v", tc.name, response.Asset.Metadata)
		}
	}
}

func TestGenerateContentAcceptsMultipleKnowledgeBases(t *testing.T) {
	router := testWorkspaceRouter()
	base := createWorkspaceKnowledgeBase(t, router, "生成联调素材包")

	createAssetBody := bytes.NewBufferString(fmt.Sprintf(`{
		"knowledgeBaseIds": [%q],
		"title": "生成补充案例",
		"text": "多知识库包生成时应能检索到这个内容营销补充案例。",
		"mimeType": "text/markdown",
		"originalFilename": "generation-case.md"
	}`, base.ID))
	createAssetReq := httptest.NewRequest(http.MethodPost, "/api/knowledge-assets", createAssetBody)
	createAssetReq.Header.Set("Authorization", "Bearer demo-token")
	createAssetReq.Header.Set("X-Workspace-ID", "wks_acme")
	createAssetReq.Header.Set("Content-Type", "application/json")
	createAssetRec := httptest.NewRecorder()
	router.ServeHTTP(createAssetRec, createAssetReq)
	if createAssetRec.Code != http.StatusCreated {
		t.Fatalf("create asset status = %d, want %d, body = %s", createAssetRec.Code, http.StatusCreated, createAssetRec.Body.String())
	}

	body := bytes.NewBufferString(fmt.Sprintf(`{
		"keywords": ["内容营销"],
		"contentType": "article",
		"knowledgeBaseIds": ["kb_brand", %q]
	}`, base.ID))
	req := httptest.NewRequest(http.MethodPost, "/api/contents/generate", body)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_acme")
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("generate status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}

	var response struct {
		Content model.Content      `json:"content"`
		Trace   ai.GenerationTrace `json:"trace"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal generated content: %v", err)
	}
	if response.Content.KnowledgeBaseID != "kb_brand" {
		t.Fatalf("primary knowledge base = %q, want kb_brand", response.Content.KnowledgeBaseID)
	}
	if len(response.Trace.Steps) == 0 {
		t.Fatal("expected generation trace steps")
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte("内容营销")) {
		t.Fatalf("generated content does not include keyword context: %s", rec.Body.String())
	}
}

func TestGenerateContentPrefersKnowledgeChunksAndRecordsChunkID(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	now := time.Now().UTC()

	handler.mu.Lock()
	handler.knowledgeAssets = append(handler.knowledgeAssets, model.KnowledgeAsset{
		ID:               "kba_generation_ready",
		WorkspaceID:      "wks_acme",
		KnowledgeBaseIDs: []string{"kb_brand"},
		Title:            "资产知识素材",
		Status:           "ready",
		UpdatedAt:        now,
	})
	handler.knowledgeAssets = append(handler.knowledgeAssets, model.KnowledgeAsset{
		ID:               "kba_generation_failed",
		WorkspaceID:      "wks_acme",
		KnowledgeBaseIDs: []string{"kb_brand"},
		Title:            "失败资产素材",
		Status:           "failed",
		UpdatedAt:        now,
	})
	handler.knowledgeChunks = append(handler.knowledgeChunks,
		model.KnowledgeChunk{
			ID:               "kbc_generation_ready_001",
			AssetID:          "kba_generation_ready",
			WorkspaceID:      "wks_acme",
			KnowledgeBaseIDs: []string{"kb_brand"},
			Title:            "内容营销资产片段",
			Content:          "这是来自 ready 资产的内容营销 chunk，应优先进入生成上下文。",
			SearchText:       "内容营销 ready asset chunk",
			Tags:             []string{"内容营销"},
			Summary:          "ready chunk summary",
			Metadata:         map[string]any{"type": "asset_chunk"},
			Enabled:          true,
			UpdatedAt:        now,
		},
		model.KnowledgeChunk{
			ID:               "kbc_generation_failed_001",
			AssetID:          "kba_generation_failed",
			WorkspaceID:      "wks_acme",
			KnowledgeBaseIDs: []string{"kb_brand"},
			Title:            "内容营销失败片段",
			Content:          "这个 failed 资产 chunk 不应该进入生成上下文。",
			SearchText:       "内容营销 failed asset chunk",
			Tags:             []string{"内容营销"},
			Metadata:         map[string]any{"type": "asset_chunk"},
			Enabled:          true,
			UpdatedAt:        now,
		},
	)
	handler.mu.Unlock()

	body := bytes.NewBufferString(`{
		"keywords": ["内容营销"],
		"contentType": "article",
		"knowledgeBaseIds": ["kb_brand"]
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/contents/generate", body)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_acme")
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("generate status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}

	var response struct {
		Trace ai.GenerationTrace `json:"trace"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal generated response: %v", err)
	}
	if !containsString(response.Trace.RetrievedIDs, "kbc_generation_ready_001") {
		t.Fatalf("trace retrieved ids = %#v, want ready chunk id", response.Trace.RetrievedIDs)
	}
	if containsString(response.Trace.RetrievedIDs, "kbc_generation_failed_001") {
		t.Fatalf("trace retrieved ids includes failed asset chunk: %#v", response.Trace.RetrievedIDs)
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte("资产片段")) || !bytes.Contains(rec.Body.Bytes(), []byte("asset_chunk")) {
		t.Fatalf("trace should include chunk title and source type: %s", rec.Body.String())
	}

	handler.mu.RLock()
	if len(handler.generations) == 0 {
		handler.mu.RUnlock()
		t.Fatal("expected generation request record")
	}
	retrievedIDs := append([]string(nil), handler.generations[0].RetrievedKnowledgeIDs...)
	handler.mu.RUnlock()
	if len(retrievedIDs) != 1 || retrievedIDs[0] != "kbc_generation_ready_001" {
		t.Fatalf("generation retrieved ids = %#v, want ready chunk only", retrievedIDs)
	}
	if !bytes.Contains(rec.Body.Bytes(), []byte("kbc_generation_ready_001")) {
		t.Fatalf("generated response should expose used chunk id: %s", rec.Body.String())
	}
}

func TestGenerateContentCanRetrieveUnclassifiedAssetWhenNoBaseSelected(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	now := time.Now().UTC()

	handler.mu.Lock()
	handler.knowledgeAssets = append(handler.knowledgeAssets, model.KnowledgeAsset{
		ID:               "kba_generation_unclassified",
		WorkspaceID:      "wks_acme",
		KnowledgeBaseIDs: []string{},
		Title:            "未分类定位素材",
		Status:           "ready",
		UpdatedAt:        now,
	})
	handler.knowledgeChunks = append(handler.knowledgeChunks, model.KnowledgeChunk{
		ID:               "kbc_generation_unclassified_001",
		AssetID:          "kba_generation_unclassified",
		WorkspaceID:      "wks_acme",
		KnowledgeBaseIDs: []string{},
		Title:            "未分类产品定位",
		Content:          "未分类资产也可以在未选择知识库时进入工作区级检索。",
		SearchText:       "未分类 产品定位 工作区级检索",
		Tags:             []string{"未分类"},
		Metadata:         map[string]any{"type": "asset_chunk"},
		Enabled:          true,
		UpdatedAt:        now,
	})
	handler.mu.Unlock()

	body := bytes.NewBufferString(`{
		"keywords": ["未分类", "产品定位"],
		"contentType": "article"
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/contents/generate", body)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_acme")
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("generate unclassified status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}

	var response struct {
		Trace ai.GenerationTrace `json:"trace"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal generated response: %v", err)
	}
	if !containsString(response.Trace.RetrievedIDs, "kbc_generation_unclassified_001") {
		t.Fatalf("trace retrieved ids = %#v, want unclassified chunk id", response.Trace.RetrievedIDs)
	}
}

func TestGenerateContentExcludesUnclassifiedAssetWhenBaseSelected(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	now := time.Now().UTC()

	handler.mu.Lock()
	handler.knowledgeAssets = append(handler.knowledgeAssets, model.KnowledgeAsset{
		ID:               "kba_generation_unclassified_scoped",
		WorkspaceID:      "wks_acme",
		KnowledgeBaseIDs: []string{},
		Title:            "未分类定向过滤素材",
		Status:           "ready",
		UpdatedAt:        now,
	})
	handler.knowledgeChunks = append(handler.knowledgeChunks, model.KnowledgeChunk{
		ID:               "kbc_generation_unclassified_scoped_001",
		AssetID:          "kba_generation_unclassified_scoped",
		WorkspaceID:      "wks_acme",
		KnowledgeBaseIDs: []string{},
		Title:            "未分类定向过滤",
		Content:          "用户选择知识库包时，这条未分类资产 chunk 不应进入检索上下文。",
		SearchText:       "品牌定位 未分类 定向过滤",
		Tags:             []string{"品牌定位"},
		Metadata:         map[string]any{"type": "asset_chunk"},
		Enabled:          true,
		UpdatedAt:        now,
	})
	handler.mu.Unlock()

	body := bytes.NewBufferString(`{
		"keywords": ["品牌定位", "未分类"],
		"contentType": "article",
		"knowledgeBaseIds": ["kb_brand"]
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/contents/generate", body)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_acme")
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("generate scoped status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}

	var response struct {
		Trace ai.GenerationTrace `json:"trace"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal generated response: %v", err)
	}
	if containsString(response.Trace.RetrievedIDs, "kbc_generation_unclassified_scoped_001") {
		t.Fatalf("trace retrieved ids includes unclassified chunk despite selected base: %#v", response.Trace.RetrievedIDs)
	}
}

func TestGenerateContentKnowledgeScopeNoneSkipsRetrieval(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	now := time.Now().UTC()

	handler.mu.Lock()
	handler.knowledgeAssets = append(handler.knowledgeAssets, model.KnowledgeAsset{
		ID:               "kba_generation_scope_none",
		WorkspaceID:      "wks_acme",
		KnowledgeBaseIDs: []string{"kb_brand"},
		Title:            "不应检索素材",
		Status:           "ready",
		UpdatedAt:        now,
	})
	handler.knowledgeChunks = append(handler.knowledgeChunks, model.KnowledgeChunk{
		ID:               "kbc_generation_scope_none_001",
		AssetID:          "kba_generation_scope_none",
		WorkspaceID:      "wks_acme",
		KnowledgeBaseIDs: []string{"kb_brand"},
		Title:            "不应命中的内容营销片段",
		Content:          "即使关键词匹配，none 模式也不应该检索知识库。",
		SearchText:       "内容营销 none scope",
		Tags:             []string{"内容营销"},
		Metadata:         map[string]any{"type": "asset_chunk"},
		Enabled:          true,
		UpdatedAt:        now,
	})
	handler.mu.Unlock()

	body := bytes.NewBufferString(`{
		"keywords": ["内容营销"],
		"contentType": "article",
		"knowledgeScope": {"mode": "none"},
		"platformId": "plt_xiaohongshu",
		"mediaAccountId": "acc_xhs_acme"
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/contents/generate", body)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_acme")
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("generate none scope status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}

	var response struct {
		Content model.Content      `json:"content"`
		Trace   ai.GenerationTrace `json:"trace"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal generated response: %v", err)
	}
	if len(response.Trace.RetrievedIDs) != 0 {
		t.Fatalf("trace retrieved ids = %#v, want none", response.Trace.RetrievedIDs)
	}
	if response.Content.AttributedMediaAccountID != "acc_xhs_acme" {
		t.Fatalf("attributed account = %q, want acc_xhs_acme", response.Content.AttributedMediaAccountID)
	}
	if response.Content.AttributionMetadata["knowledgeScopeMode"] != "none" {
		t.Fatalf("metadata knowledgeScopeMode = %#v, want none", response.Content.AttributionMetadata["knowledgeScopeMode"])
	}
	if response.Content.AttributionMetadata["platformId"] != "plt_xiaohongshu" {
		t.Fatalf("metadata platformId = %#v, want plt_xiaohongshu", response.Content.AttributionMetadata["platformId"])
	}
}

func TestGenerateContentRejectsAccountPlatformMismatch(t *testing.T) {
	router := testWorkspaceRouter()

	body := bytes.NewBufferString(`{
		"keywords": ["内容营销"],
		"contentType": "article",
		"knowledgeScope": {"mode": "auto"},
		"platformId": "plt_toutiao",
		"mediaAccountId": "acc_xhs_acme"
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/contents/generate", body)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_acme")
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("generate mismatch status = %d, want %d, body = %s", rec.Code, http.StatusBadRequest, rec.Body.String())
	}
}

func TestGenerateContentDoesNotFallbackToLegacyKnowledgeItems(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	now := time.Now().UTC()

	handler.mu.Lock()
	handler.knowledgeAssets = nil
	handler.knowledgeChunks = nil
	handler.knowledgeItems = []model.KnowledgeItem{
		{
			ID:               "kbi_legacy_only",
			KnowledgeBaseIDs: []string{"kb_brand"},
			WorkspaceID:      "wks_acme",
			Type:             "brand",
			Title:            "品牌定位",
			Content:          "这条旧知识条目没有对应 chunk，不应被生成检索直接读取。",
			Enabled:          true,
			UpdatedAt:        now,
		},
	}
	handler.mu.Unlock()

	body := bytes.NewBufferString(`{
		"keywords": ["品牌定位"],
		"contentType": "article",
		"knowledgeBaseIds": ["kb_brand"]
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/contents/generate", body)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_acme")
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("generate status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}

	var response struct {
		Trace ai.GenerationTrace `json:"trace"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal generated response: %v", err)
	}
	if len(response.Trace.RetrievedIDs) != 0 {
		t.Fatalf("trace retrieved ids = %#v, want no legacy item fallback", response.Trace.RetrievedIDs)
	}

	handler.mu.RLock()
	if len(handler.generations) == 0 {
		handler.mu.RUnlock()
		t.Fatal("expected generation request record")
	}
	retrievedIDs := append([]string(nil), handler.generations[0].RetrievedKnowledgeIDs...)
	handler.mu.RUnlock()
	if len(retrievedIDs) != 0 {
		t.Fatalf("generation retrieved ids = %#v, want no legacy item fallback", retrievedIDs)
	}
}

func TestSeededLegacyKnowledgeItemsHaveAssetChunksForGeneration(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()

	handler.mu.RLock()
	hasAsset := false
	hasChunk := false
	for _, asset := range handler.knowledgeAssets {
		if asset.ID == "kba_legacy_kbi_1001" && asset.Status == "ready" {
			hasAsset = true
		}
	}
	for _, chunk := range handler.knowledgeChunks {
		if chunk.ID == "kbc_legacy_kbi_1001_0000" && chunk.AssetID == "kba_legacy_kbi_1001" {
			hasChunk = true
		}
	}
	handler.mu.RUnlock()
	if !hasAsset || !hasChunk {
		t.Fatalf("seeded legacy asset/chunk missing: hasAsset=%v hasChunk=%v", hasAsset, hasChunk)
	}

	body := bytes.NewBufferString(`{
		"keywords": ["品牌定位"],
		"contentType": "article",
		"knowledgeBaseIds": ["kb_brand"]
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/contents/generate", body)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_acme")
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("generate status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}

	var response struct {
		Trace ai.GenerationTrace `json:"trace"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal generated response: %v", err)
	}
	if !containsString(response.Trace.RetrievedIDs, "kbc_legacy_kbi_1001_0000") {
		t.Fatalf("trace retrieved ids = %#v, want migrated legacy chunk id", response.Trace.RetrievedIDs)
	}
}

func TestGenerateContentTraceUsesVIPPipeline(t *testing.T) {
	router := testWorkspaceRouter()
	body := bytes.NewBufferString(`{
		"keywords": ["内容营销"],
		"contentType": "article",
		"knowledgeBaseIds": ["kb_brand"]
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/contents/generate", body)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_acme")
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("generate status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}

	var response struct {
		Trace ai.GenerationTrace `json:"trace"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal generated response: %v", err)
	}
	if response.Trace.SubscriptionTier != string(model.SubscriptionTierVIP) {
		t.Fatalf("subscription tier = %q, want vip", response.Trace.SubscriptionTier)
	}
	if !response.Trace.Pipeline.QualityCheck || response.Trace.Pipeline.RewriteRounds != 1 {
		t.Fatalf("unexpected vip pipeline: %#v", response.Trace.Pipeline)
	}
	if !traceHasStep(response.Trace, ai.GenerationStageQualityCheck, "succeeded") || !traceHasStep(response.Trace, ai.GenerationStageRewrite, "succeeded") {
		t.Fatalf("expected quality check and rewrite steps: %#v", response.Trace.Steps)
	}
}

func TestContentVariantCreateListDetailAndIsolation(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()

	listReq := httptest.NewRequest(http.MethodGet, "/api/contents/cnt_2001/variants", nil)
	setWorkspaceHeaders(listReq)
	listRec := httptest.NewRecorder()
	router.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("empty variant list status = %d, body = %s", listRec.Code, listRec.Body.String())
	}
	var emptyList struct {
		Items []model.ContentVariant `json:"items"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &emptyList); err != nil || emptyList.Items == nil || len(emptyList.Items) != 0 {
		t.Fatalf("existing content should have an empty variant list: err=%v response=%#v", err, emptyList)
	}

	createBody := `{
		"platformId":"plt_xiaohongshu",
		"publishFormatId":"xiaohongshu_long_article",
		"mediaAccountId":"acc_xhs_personal",
		"title":"独立顾问内容飞轮渠道版",
		"summary":"面向小红书渠道的内容飞轮摘要",
		"body":"这是针对小红书长文渠道整理的正文，保留主草稿事实并调整表达结构。",
		"keywords":["独立顾问","内容飞轮"],
		"status":"ready",
		"provenance":{"operatorNote":"人工渠道适配"}
	}`
	createReq := httptest.NewRequest(http.MethodPost, "/api/contents/cnt_2001/variants", bytes.NewBufferString(createBody))
	setWorkspaceJSONHeaders(createReq)
	createRec := httptest.NewRecorder()
	router.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create variant status = %d, body = %s", createRec.Code, createRec.Body.String())
	}
	var created model.ContentVariant
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatalf("unmarshal created variant: %v", err)
	}
	if created.MasterContentID != "cnt_2001" || created.PlatformID != "plt_xiaohongshu" || created.PublishFormatID != ai.FormatXiaohongshuLongArticle || created.MediaAccountID != "acc_xhs_personal" {
		t.Fatalf("unexpected variant target: %#v", created)
	}
	if created.Provenance["masterContentId"] != "cnt_2001" || created.Provenance["createdByUserId"] != "usr_demo" {
		t.Fatalf("system provenance missing: %#v", created.Provenance)
	}

	listRec = httptest.NewRecorder()
	listReq = httptest.NewRequest(http.MethodGet, "/api/contents/cnt_2001/variants", nil)
	setWorkspaceHeaders(listReq)
	router.ServeHTTP(listRec, listReq)
	var listed struct {
		Items []model.ContentVariant `json:"items"`
	}
	if listRec.Code != http.StatusOK || json.Unmarshal(listRec.Body.Bytes(), &listed) != nil || len(listed.Items) != 1 || listed.Items[0].ID != created.ID {
		t.Fatalf("unexpected variant list: status=%d body=%s", listRec.Code, listRec.Body.String())
	}

	detailReq := httptest.NewRequest(http.MethodGet, "/api/content-variants/"+created.ID, nil)
	setWorkspaceHeaders(detailReq)
	detailRec := httptest.NewRecorder()
	router.ServeHTTP(detailRec, detailReq)
	if detailRec.Code != http.StatusOK {
		t.Fatalf("variant detail status = %d, body = %s", detailRec.Code, detailRec.Body.String())
	}

	crossWorkspaceReq := httptest.NewRequest(http.MethodGet, "/api/content-variants/"+created.ID, nil)
	crossWorkspaceReq.Header.Set("Authorization", "Bearer demo-token")
	crossWorkspaceReq.Header.Set("X-Workspace-ID", "wks_acme")
	crossWorkspaceRec := httptest.NewRecorder()
	router.ServeHTTP(crossWorkspaceRec, crossWorkspaceReq)
	if crossWorkspaceRec.Code != http.StatusNotFound {
		t.Fatalf("cross-workspace detail status = %d, want %d", crossWorkspaceRec.Code, http.StatusNotFound)
	}

	duplicateReq := httptest.NewRequest(http.MethodPost, "/api/contents/cnt_2001/variants", bytes.NewBufferString(createBody))
	setWorkspaceJSONHeaders(duplicateReq)
	duplicateRec := httptest.NewRecorder()
	router.ServeHTTP(duplicateRec, duplicateReq)
	if duplicateRec.Code != http.StatusConflict {
		t.Fatalf("duplicate target status = %d, want %d, body = %s", duplicateRec.Code, http.StatusConflict, duplicateRec.Body.String())
	}

	deleteReq := httptest.NewRequest(http.MethodDelete, "/api/media-accounts/acc_xhs_personal", nil)
	setWorkspaceHeaders(deleteReq)
	deleteRec := httptest.NewRecorder()
	router.ServeHTTP(deleteRec, deleteReq)
	if deleteRec.Code != http.StatusConflict || !strings.Contains(deleteRec.Body.String(), "content_variants=1") {
		t.Fatalf("variant-linked account delete status=%d body=%s", deleteRec.Code, deleteRec.Body.String())
	}

	handler.mu.RLock()
	master, masterFound := handler.contentByID("wks_personal", "cnt_2001")
	handler.mu.RUnlock()
	if !masterFound || master.Body != "这是一篇个人工作区示例内容。" {
		t.Fatalf("variant creation mutated canonical content: %#v found=%v", master, masterFound)
	}
}

func TestContentVariantRejectsTargetMismatches(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	handler.mu.Lock()
	handler.accounts = append(handler.accounts, model.MediaAccount{
		ID: "acc_netease_personal", WorkspaceID: "wks_personal", PlatformID: "plt_netease", Name: "网易号测试账号", Status: "connected",
	})
	handler.mu.Unlock()

	tests := []struct {
		name       string
		contentID  string
		body       string
		wantStatus int
	}{
		{name: "unknown master", contentID: "cnt_missing", body: `{"platformId":"plt_xiaohongshu","publishFormatId":"xiaohongshu_long_article","title":"标题","summary":"摘要","body":"正文","keywords":["关键词"]}`, wantStatus: http.StatusNotFound},
		{name: "cross workspace master", contentID: "cnt_1001", body: `{"platformId":"plt_xiaohongshu","publishFormatId":"xiaohongshu_long_article","title":"标题","summary":"摘要","body":"正文","keywords":["关键词"]}`, wantStatus: http.StatusNotFound},
		{name: "format required", contentID: "cnt_2001", body: `{"platformId":"plt_xiaohongshu","title":"标题","summary":"摘要","body":"正文","keywords":["关键词"]}`, wantStatus: http.StatusBadRequest},
		{name: "account platform mismatch", contentID: "cnt_2001", body: `{"platformId":"plt_xiaohongshu","publishFormatId":"xiaohongshu_long_article","mediaAccountId":"acc_netease_personal","title":"标题","summary":"摘要","body":"正文","keywords":["关键词"]}`, wantStatus: http.StatusBadRequest},
		{name: "format platform mismatch", contentID: "cnt_2001", body: `{"platformId":"plt_netease","publishFormatId":"xiaohongshu_long_article","title":"标题","summary":"摘要","body":"正文","keywords":["关键词"]}`, wantStatus: http.StatusBadRequest},
		{name: "copy not channel ready", contentID: "cnt_2001", body: `{"platformId":"plt_xiaohongshu","publishFormatId":"xiaohongshu_long_article","title":"标题","body":"正文","keywords":["关键词"]}`, wantStatus: http.StatusBadRequest},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/api/contents/"+test.contentID+"/variants", bytes.NewBufferString(test.body))
			setWorkspaceJSONHeaders(req)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != test.wantStatus {
				t.Fatalf("status = %d, want %d, body = %s", rec.Code, test.wantStatus, rec.Body.String())
			}
		})
	}
}

func TestGenerateContentVariantsCreatesDistinctCopiesReusesTargetsAndReportsPartialFailures(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	body := `{
		"targets":[
			{"platformId":"plt_xiaohongshu","publishFormatId":"xiaohongshu_long_article","mediaAccountId":"acc_xhs_personal"},
			{"platformId":"plt_xiaohongshu","publishFormatId":"xiaohongshu_image_note"},
			{"platformId":"plt_netease","publishFormatId":"article","mediaAccountId":"acc_xhs_personal"}
		]
	}`
	req := httptest.NewRequest(http.MethodPost, "/api/contents/cnt_2001/variant-generations", bytes.NewBufferString(body))
	setWorkspaceJSONHeaders(req)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("generate variants status = %d, body = %s", rec.Code, rec.Body.String())
	}
	var response contentVariantGenerationResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal variant generation response: %v", err)
	}
	if response.MasterContentID != "cnt_2001" || len(response.Outcomes) != 3 {
		t.Fatalf("unexpected response: %#v", response)
	}
	if response.Outcomes[0].Status != "created" || response.Outcomes[0].Variant == nil || response.Outcomes[1].Status != "created" || response.Outcomes[1].Variant == nil {
		t.Fatalf("expected two created outcomes: %#v", response.Outcomes)
	}
	if response.Outcomes[2].Status != "failed" || !strings.Contains(response.Outcomes[2].Error, "does not belong") {
		t.Fatalf("expected clear account mismatch outcome: %#v", response.Outcomes[2])
	}
	masterBody := "这是一篇个人工作区示例内容。"
	longVariant := response.Outcomes[0].Variant
	imageVariant := response.Outcomes[1].Variant
	if longVariant.Body == imageVariant.Body || longVariant.Body == masterBody || imageVariant.Body == masterBody {
		t.Fatalf("channel copies were not independently adapted: long=%q image=%q", longVariant.Body, imageVariant.Body)
	}
	if longVariant.GenerationRequestID == "" || imageVariant.GenerationRequestID == "" || longVariant.GenerationRequestID == imageVariant.GenerationRequestID {
		t.Fatalf("each target must own a generation request: long=%#v image=%#v", longVariant, imageVariant)
	}
	if imageVariant.Provenance["publishingCapability"] != ai.PublishingCapabilityManual || longVariant.Provenance["masterContentId"] != "cnt_2001" {
		t.Fatalf("variant provenance missing format/master facts: long=%#v image=%#v", longVariant.Provenance, imageVariant.Provenance)
	}

	retryBody := `{"targets":[
		{"platformId":"plt_xiaohongshu","publishFormatId":"xiaohongshu_long_article","mediaAccountId":"acc_xhs_personal"},
		{"platformId":"plt_xiaohongshu","publishFormatId":"xiaohongshu_image_note"}
	]}`
	retryReq := httptest.NewRequest(http.MethodPost, "/api/contents/cnt_2001/variant-generations", bytes.NewBufferString(retryBody))
	setWorkspaceJSONHeaders(retryReq)
	retryRec := httptest.NewRecorder()
	router.ServeHTTP(retryRec, retryReq)
	var retried contentVariantGenerationResponse
	if retryRec.Code != http.StatusOK || json.Unmarshal(retryRec.Body.Bytes(), &retried) != nil || len(retried.Outcomes) != 2 {
		t.Fatalf("retry response status=%d body=%s", retryRec.Code, retryRec.Body.String())
	}
	if retried.Outcomes[0].Status != "reused" || retried.Outcomes[1].Status != "reused" || retried.Outcomes[0].Variant.ID != longVariant.ID || retried.Outcomes[1].Variant.ID != imageVariant.ID {
		t.Fatalf("retry must reuse target variants: %#v", retried.Outcomes)
	}

	handler.mu.RLock()
	master, _ := handler.contentByID("wks_personal", "cnt_2001")
	generatedRequests := 0
	for _, item := range handler.generations {
		if item.ContentID == "cnt_2001" && item.AttributionMetadata["generationMode"] == "channel_variant" {
			generatedRequests++
		}
	}
	handler.mu.RUnlock()
	if master.Body != masterBody || generatedRequests != 2 {
		t.Fatalf("canonical or generation count changed unexpectedly: master=%#v generatedRequests=%d", master, generatedRequests)
	}
}

func TestGenerateContentVariantsRejectsCrossWorkspaceMasterBeforeGeneration(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	req := httptest.NewRequest(http.MethodPost, "/api/contents/cnt_1001/variant-generations", bytes.NewBufferString(`{"targets":[{"platformId":"plt_xiaohongshu","publishFormatId":"xiaohongshu_long_article"}]}`))
	setWorkspaceJSONHeaders(req)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("cross workspace master status = %d, want %d, body = %s", rec.Code, http.StatusNotFound, rec.Body.String())
	}
	handler.mu.RLock()
	variantCount := len(handler.contentVariants)
	handler.mu.RUnlock()
	if variantCount != 0 {
		t.Fatalf("cross workspace request created %d variants", variantCount)
	}
}

func TestVariantPublishBatchQueuesManualTargetsAndReplaysIdempotently(t *testing.T) {
	handler := NewWorkspaceHandler(nil, ai.NewRuntimeConfig(ai.Config{Provider: ai.ProviderMock}))
	handler.mu.Lock()
	for index := range handler.accounts {
		if handler.accounts[index].ID == "acc_xhs_personal" {
			handler.accounts[index].Status = "connected"
		}
	}
	handler.contentVariants = append(handler.contentVariants,
		model.ContentVariant{
			ID: "ctv_batch_article", WorkspaceID: "wks_personal", MasterContentID: "cnt_2001", PlatformID: "plt_xiaohongshu",
			PublishFormatID: ai.FormatXiaohongshuLongArticle, MediaAccountID: "acc_xhs_personal", Title: "Article", Summary: "Summary", Body: "Body", Keywords: []string{"article"}, Status: model.ContentVariantReview,
		},
		model.ContentVariant{
			ID: "ctv_batch_image", WorkspaceID: "wks_personal", MasterContentID: "cnt_2001", PlatformID: "plt_xiaohongshu",
			PublishFormatID: ai.FormatXiaohongshuImageNote, MediaAccountID: "acc_xhs_personal", Title: "Image", Body: "Body", Keywords: []string{"image"}, Status: model.ContentVariantReady,
		},
	)
	initialScheduleCount := len(handler.schedules)
	initialJobCount := len(handler.jobs)
	handler.mu.Unlock()
	router := testRouterForHandler(handler)
	firstTime := time.Now().UTC().Add(2 * time.Hour).Truncate(time.Second)
	body := fmt.Sprintf(`{"targets":[
		{"variantId":"ctv_batch_article","mediaAccountId":"acc_xhs_personal","nextRunAt":%q},
		{"variantId":"ctv_batch_image","mediaAccountId":"acc_xhs_personal","nextRunAt":%q},
		{"variantId":"ctv_missing","mediaAccountId":"acc_xhs_personal","nextRunAt":%q}
	]}`, firstTime.Format(time.RFC3339), firstTime.Add(time.Hour).Format(time.RFC3339), firstTime.Add(2*time.Hour).Format(time.RFC3339))
	request := func(payload, key string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/content-variant-publish-batches", bytes.NewBufferString(payload))
		req.Header.Set("Authorization", "Bearer demo-token")
		req.Header.Set("X-Workspace-ID", "wks_personal")
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Idempotency-Key", key)
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	created := request(body, "variant-batch-key")
	if created.Code != http.StatusCreated {
		t.Fatalf("create status=%d body=%s", created.Code, created.Body.String())
	}
	var response createVariantPublishBatchResponse
	if err := json.Unmarshal(created.Body.Bytes(), &response); err != nil {
		t.Fatalf("decode batch: %v", err)
	}
	if response.BatchID == "" || response.IdempotentReplay || len(response.Outcomes) != 3 {
		t.Fatalf("response = %#v", response)
	}
	if response.Outcomes[0].Status != model.VariantPublishBatchQueued || response.Outcomes[1].Status != model.VariantPublishBatchManualPending || response.Outcomes[2].Code != "variant_not_found" {
		t.Fatalf("outcomes = %#v", response.Outcomes)
	}
	manualJobID := response.Outcomes[1].Job.ID
	confirmReq := httptest.NewRequest(http.MethodPost, "/api/publish-jobs/"+manualJobID+"/confirm", bytes.NewBufferString(`{"externalUrl":"https://example.com/published-variant"}`))
	confirmReq.Header.Set("Authorization", "Bearer demo-token")
	confirmReq.Header.Set("X-Workspace-ID", "wks_personal")
	confirmReq.Header.Set("Content-Type", "application/json")
	confirmRec := httptest.NewRecorder()
	router.ServeHTTP(confirmRec, confirmReq)
	if confirmRec.Code != http.StatusOK {
		t.Fatalf("confirm status=%d body=%s", confirmRec.Code, confirmRec.Body.String())
	}
	repeatConfirmReq := httptest.NewRequest(http.MethodPost, "/api/publish-jobs/"+manualJobID+"/confirm", bytes.NewBufferString(`{"externalUrl":"https://example.com/published-variant"}`))
	repeatConfirmReq.Header.Set("Authorization", "Bearer demo-token")
	repeatConfirmReq.Header.Set("X-Workspace-ID", "wks_personal")
	repeatConfirmReq.Header.Set("Content-Type", "application/json")
	repeatConfirmRec := httptest.NewRecorder()
	router.ServeHTTP(repeatConfirmRec, repeatConfirmReq)
	if repeatConfirmRec.Code != http.StatusOK {
		t.Fatalf("repeat confirm status=%d body=%s", repeatConfirmRec.Code, repeatConfirmRec.Body.String())
	}
	handler.mu.RLock()
	if len(handler.schedules) != initialScheduleCount+2 || len(handler.jobs) != initialJobCount+2 || len(handler.variantPublishBatches) != 1 {
		t.Fatalf("materialized counts schedules=%d jobs=%d batches=%d", len(handler.schedules), len(handler.jobs), len(handler.variantPublishBatches))
	}
	publishedVariant, publishedFound := contentVariantByID(handler.contentVariants, "wks_personal", "ctv_batch_image")
	if !publishedFound || publishedVariant.Status != model.ContentVariantPublished {
		t.Fatalf("manual confirmation variant=%#v found=%v", publishedVariant, publishedFound)
	}
	if len(handler.publishResults) != 1 || handler.publishResults[0].ID != publishResultID(manualJobID) || handler.publishResults[0].JobID != manualJobID {
		t.Fatalf("manual confirmation result=%#v", handler.publishResults)
	}
	handler.mu.RUnlock()

	replayed := request(body, "variant-batch-key")
	if replayed.Code != http.StatusOK || replayed.Header().Get("Idempotent-Replayed") != "true" {
		t.Fatalf("replay status=%d header=%q body=%s", replayed.Code, replayed.Header().Get("Idempotent-Replayed"), replayed.Body.String())
	}
	var replayResponse createVariantPublishBatchResponse
	if err := json.Unmarshal(replayed.Body.Bytes(), &replayResponse); err != nil || replayResponse.BatchID != response.BatchID || !replayResponse.IdempotentReplay {
		t.Fatalf("replay response=%#v err=%v", replayResponse, err)
	}

	changed := strings.Replace(body, firstTime.Format(time.RFC3339), firstTime.Add(30*time.Minute).Format(time.RFC3339), 1)
	conflict := request(changed, "variant-batch-key")
	if conflict.Code != http.StatusConflict {
		t.Fatalf("conflict status=%d body=%s", conflict.Code, conflict.Body.String())
	}
	handler.mu.RLock()
	defer handler.mu.RUnlock()
	if len(handler.schedules) != initialScheduleCount+2 || len(handler.jobs) != initialJobCount+2 || len(handler.variantPublishBatches) != 1 {
		t.Fatalf("idempotency mutated counts schedules=%d jobs=%d batches=%d", len(handler.schedules), len(handler.jobs), len(handler.variantPublishBatches))
	}
}

func TestPublishRunUsesFrozenChannelVariantSnapshot(t *testing.T) {
	handler := NewWorkspaceHandler(nil, ai.NewRuntimeConfig(ai.Config{Provider: ai.ProviderMock}))
	preparedSnapshot := publishing.PreparedPost{
		Mode: publishing.ModeBrowserAutomation, PlatformType: xiaohongshu.PlatformType, PlatformName: "小红书",
		PublishFormatID: ai.FormatXiaohongshuLongArticle, PublishMode: "long_article",
		Title: "渠道专用标题", Body: "渠道专用正文，不应回退到主草稿。", PreparedAt: time.Now().UTC(),
	}
	packageSnapshot := preparedPostAnyMap(preparedSnapshot)
	packageDigest, err := database.PublishPackageDigest(packageSnapshot)
	if err != nil {
		t.Fatalf("digest channel variant package: %v", err)
	}
	handler.mu.Lock()
	handler.contentVariants = append(handler.contentVariants, model.ContentVariant{
		ID: "ctv_publish_copy", WorkspaceID: "wks_personal", MasterContentID: "cnt_2001", PlatformID: "plt_xiaohongshu",
		PublishFormatID: ai.FormatXiaohongshuLongArticle, MediaAccountID: "acc_xhs_personal",
		Title: "渠道专用标题", Summary: "渠道摘要", Body: "渠道专用正文，不应回退到主草稿。", Keywords: []string{"渠道稿"}, Status: model.ContentVariantScheduled,
	})
	handler.jobs = append(handler.jobs, model.PublishJob{
		ID: "job_variant_copy", WorkspaceID: "wks_personal", ContentID: "cnt_2001", ContentVariantID: "ctv_publish_copy",
		MediaAccountID: "acc_xhs_personal", Status: model.PublishJobManual, ScheduledAt: time.Now().UTC(),
		PackageSnapshot: packageSnapshot, PackageVersion: model.PublishPackageVersionCurrent, PackageDigest: packageDigest,
	})
	handler.mu.Unlock()

	prepared, _, _, _, _, inputErr := handler.preparePublishRunInput(context.Background(), "wks_personal", "job_variant_copy")
	if inputErr != nil {
		t.Fatalf("load frozen variant publish package: %#v", inputErr)
	}
	if prepared.Title != "渠道专用标题" || !strings.Contains(prepared.Body, "渠道专用正文，不应回退到主草稿。") || prepared.PublishFormatID != ai.FormatXiaohongshuLongArticle {
		t.Fatalf("frozen variant package = %#v", prepared)
	}
}

func TestContentVariantGenerationSourceIgnoresPriorVariantRequests(t *testing.T) {
	_, handler := testWorkspaceRouterWithHandler()
	now := time.Now().UTC()
	handler.mu.Lock()
	handler.generations = append(handler.generations,
		model.GenerationRequest{ID: "gen_master_source", WorkspaceID: "wks_personal", ContentID: "cnt_2001", Status: "succeeded", CreatedAt: now.Add(-time.Hour), AttributionMetadata: map[string]any{}},
		model.GenerationRequest{ID: "gen_prior_variant", WorkspaceID: "wks_personal", ContentID: "cnt_2001", Status: "succeeded", CreatedAt: now, AttributionMetadata: map[string]any{"generationMode": "channel_variant"}},
	)
	handler.mu.Unlock()
	dependencies := handler.contentVariantGenerationDependencies(service.ContentVariantGenerationCommand{
		WorkspaceID: "wks_personal", UserID: "usr_demo", MasterContentID: "cnt_2001",
	})
	if dependencies.SourceGenerationRequest == nil || dependencies.SourceGenerationRequest.ID != "gen_master_source" {
		t.Fatalf("source generation = %#v, want canonical master generation", dependencies.SourceGenerationRequest)
	}
}

func TestContentGenerationRunAcceptanceUsesEffectiveSubscriptionPlan(t *testing.T) {
	tests := []struct {
		name        string
		token       string
		workspaceID string
		expireVIP   bool
		wantTier    model.SubscriptionTier
		wantVIP     bool
	}{
		{name: "active vip", token: "demo-token", workspaceID: "wks_personal", wantTier: model.SubscriptionTierVIP, wantVIP: true},
		{name: "free", token: "growth-token", workspaceID: "wks_acme", wantTier: model.SubscriptionTierFree},
		{name: "expired vip", token: "demo-token", workspaceID: "wks_personal", expireVIP: true, wantTier: model.SubscriptionTierFree},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			router, handler := testWorkspaceRouterWithHandler()
			if test.expireVIP {
				expiredAt := time.Now().UTC().Add(-time.Minute)
				handler.mu.Lock()
				for index := range handler.users {
					if handler.users[index].ID == "usr_demo" {
						handler.users[index].SubscriptionExpiresAt = &expiredAt
					}
				}
				handler.mu.Unlock()
			}

			req := httptest.NewRequest(http.MethodPost, "/api/contents/generation-runs", bytes.NewBufferString(`{
				"keywords": ["订阅执行计划"],
				"knowledgeScope": {"mode": "none"}
			}`))
			req.Header.Set("Authorization", "Bearer "+test.token)
			req.Header.Set("X-Workspace-ID", test.workspaceID)
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("Idempotency-Key", "generation-plan-"+strings.ReplaceAll(test.name, " ", "-"))
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != http.StatusAccepted {
				t.Fatalf("run create status = %d, want %d, body = %s", rec.Code, http.StatusAccepted, rec.Body.String())
			}

			var accepted contentGenerationRunResponse
			if err := json.Unmarshal(rec.Body.Bytes(), &accepted); err != nil {
				t.Fatalf("unmarshal accepted run: %v", err)
			}
			if accepted.Status != contentGenerationRunQueued {
				t.Fatalf("accepted status = %q, want queued", accepted.Status)
			}
			if accepted.Trace.SubscriptionTier != string(test.wantTier) {
				t.Fatalf("accepted tier = %q, want %q", accepted.Trace.SubscriptionTier, test.wantTier)
			}
			if accepted.Trace.Pipeline.QualityCheck != test.wantVIP || (accepted.Trace.Pipeline.RewriteRounds > 0) != test.wantVIP {
				t.Fatalf("accepted pipeline does not match effective tier: %#v", accepted.Trace.Pipeline)
			}

			finished := waitForContentGenerationRun(t, handler, accepted.RunID, test.workspaceID)
			if finished.Trace.SubscriptionTier != accepted.Trace.SubscriptionTier || finished.Trace.Pipeline != accepted.Trace.Pipeline {
				t.Fatalf("execution plan changed after acceptance: accepted=%#v finished=%#v", accepted.Trace, finished.Trace)
			}
		})
	}
}

func TestContentGenerationRunStreamsStepEvents(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	body := bytes.NewBufferString(`{
		"keywords": ["内容营销"],
		"contentType": "article",
		"knowledgeBaseIds": ["kb_personal"]
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/contents/generation-runs", body)
	setWorkspaceJSONHeaders(req)
	req.Header.Set("Idempotency-Key", "stream-content-generation")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("run create status = %d, want %d, body = %s", rec.Code, http.StatusAccepted, rec.Body.String())
	}

	var created contentGenerationRunResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("unmarshal run response: %v", err)
	}
	if created.RunID == "" || created.Status != contentGenerationRunQueued {
		t.Fatalf("unexpected created run response: %#v", created)
	}
	if created.Trace.SubscriptionTier != string(model.SubscriptionTierVIP) || !created.Trace.Pipeline.QualityCheck {
		t.Fatalf("queued run should expose effective vip plan: %#v", created.Trace)
	}

	var finished contentGenerationRunResponse
	for attempt := 0; attempt < 50; attempt++ {
		getReq := httptest.NewRequest(http.MethodGet, "/api/contents/generation-runs/"+created.RunID, nil)
		setWorkspaceHeaders(getReq)
		getRec := httptest.NewRecorder()
		router.ServeHTTP(getRec, getReq)
		if getRec.Code != http.StatusOK {
			t.Fatalf("run get status = %d, want %d, body = %s", getRec.Code, http.StatusOK, getRec.Body.String())
		}
		if err := json.Unmarshal(getRec.Body.Bytes(), &finished); err != nil {
			t.Fatalf("unmarshal run snapshot: %v", err)
		}
		if finished.Status == contentGenerationRunSucceeded {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	if finished.Status != contentGenerationRunSucceeded || finished.Content == nil {
		t.Fatalf("run did not finish successfully: %#v", finished)
	}
	if got := stringFromAny(finished.Content.AttributionMetadata["generationRunId"]); got != created.RunID {
		t.Fatalf("content generationRunId = %q, want %q", got, created.RunID)
	}
	handler.mu.RLock()
	generationAttributed := false
	for _, generation := range handler.generations {
		if generation.ContentID == finished.Content.ID && stringFromAny(generation.AttributionMetadata["generationRunId"]) == created.RunID {
			generationAttributed = true
			break
		}
	}
	handler.mu.RUnlock()
	if !generationAttributed {
		t.Fatalf("generation request was not attributed to run %q", created.RunID)
	}
	if !traceHasStep(finished.Trace, ai.GenerationStageDraft, "succeeded") || !traceHasStep(finished.Trace, ai.GenerationStagePersist, "succeeded") {
		t.Fatalf("run trace missing expected steps: %#v", finished.Trace.Steps)
	}

	streamReq := httptest.NewRequest(http.MethodGet, "/api/contents/generation-runs/"+created.RunID+"/events", nil)
	setWorkspaceHeaders(streamReq)
	streamRec := httptest.NewRecorder()
	router.ServeHTTP(streamRec, streamReq)
	if streamRec.Code != http.StatusOK {
		t.Fatalf("stream status = %d, want %d, body = %s", streamRec.Code, http.StatusOK, streamRec.Body.String())
	}
	bodyText := streamRec.Body.String()
	if !strings.Contains(bodyText, "event: step") || !strings.Contains(bodyText, `"status":"running"`) || !strings.Contains(bodyText, "event: done") {
		t.Fatalf("stream should replay running step events and done event, body = %s", bodyText)
	}

	handler.contentGenerationRunMu.RLock()
	state := handler.contentGenerationRuns[created.RunID]
	if state == nil {
		handler.contentGenerationRunMu.RUnlock()
		t.Fatalf("generation run state %q was not retained", created.RunID)
	}
	events := append([]contentGenerationRunEvent{}, state.events...)
	handler.contentGenerationRunMu.RUnlock()
	if len(events) < 2 {
		t.Fatalf("generation run should persist step and terminal events: %#v", events)
	}
	for index, event := range events {
		if event.Sequence != index+1 {
			t.Fatalf("event sequence at index %d = %d, want %d: %#v", index, event.Sequence, index+1, events)
		}
	}
	if events[len(events)-1].Type != contentGenerationEventDone {
		t.Fatalf("last event type = %q, want done", events[len(events)-1].Type)
	}
	cursor := events[len(events)/2].Sequence
	resumeReq := httptest.NewRequest(http.MethodGet, "/api/contents/generation-runs/"+created.RunID+"/events", nil)
	setWorkspaceHeaders(resumeReq)
	resumeReq.Header.Set("Last-Event-ID", strconv.Itoa(cursor))
	resumeRec := httptest.NewRecorder()
	router.ServeHTTP(resumeRec, resumeReq)
	if resumeRec.Code != http.StatusOK {
		t.Fatalf("resume stream status = %d, want %d, body = %s", resumeRec.Code, http.StatusOK, resumeRec.Body.String())
	}
	resumedEvents := contentGenerationEventsFromSSEBody(t, resumeRec.Body.String())
	if len(resumedEvents) == 0 {
		t.Fatalf("resume stream after %d returned no events", cursor)
	}
	for _, event := range resumedEvents {
		if event.Sequence <= cursor {
			t.Fatalf("resumed event sequence = %d, want > %d", event.Sequence, cursor)
		}
		if !strings.Contains(resumeRec.Body.String(), "id: "+strconv.Itoa(event.Sequence)+"\n") {
			t.Fatalf("stream did not use sequence %d as SSE id: %s", event.Sequence, resumeRec.Body.String())
		}
	}
	afterTerminalReq := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/contents/generation-runs/%s/events?afterSequence=%d", created.RunID, events[len(events)-1].Sequence), nil)
	setWorkspaceHeaders(afterTerminalReq)
	afterTerminalRec := httptest.NewRecorder()
	router.ServeHTTP(afterTerminalRec, afterTerminalReq)
	if afterTerminalRec.Code != http.StatusOK || strings.Contains(afterTerminalRec.Body.String(), "data:") {
		t.Fatalf("terminal cursor should return an empty stream: status=%d body=%s", afterTerminalRec.Code, afterTerminalRec.Body.String())
	}

	crossWorkspaceReq := httptest.NewRequest(http.MethodGet, "/api/contents/generation-runs/"+created.RunID, nil)
	crossWorkspaceReq.Header.Set("Authorization", "Bearer demo-token")
	crossWorkspaceReq.Header.Set("X-Workspace-ID", "wks_acme")
	crossWorkspaceRec := httptest.NewRecorder()
	router.ServeHTTP(crossWorkspaceRec, crossWorkspaceReq)
	if crossWorkspaceRec.Code != http.StatusNotFound {
		t.Fatalf("cross-workspace run status = %d, want %d, body = %s", crossWorkspaceRec.Code, http.StatusNotFound, crossWorkspaceRec.Body.String())
	}

	crossWorkspaceStreamReq := httptest.NewRequest(http.MethodGet, "/api/contents/generation-runs/"+created.RunID+"/events", nil)
	crossWorkspaceStreamReq.Header.Set("Authorization", "Bearer demo-token")
	crossWorkspaceStreamReq.Header.Set("X-Workspace-ID", "wks_acme")
	crossWorkspaceStreamRec := httptest.NewRecorder()
	router.ServeHTTP(crossWorkspaceStreamRec, crossWorkspaceStreamReq)
	if crossWorkspaceStreamRec.Code != http.StatusNotFound {
		t.Fatalf("cross-workspace stream status = %d, want %d, body = %s", crossWorkspaceStreamRec.Code, http.StatusNotFound, crossWorkspaceStreamRec.Body.String())
	}
}

func TestContentGenerationRunIdempotencyInMemory(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	body := `{"keywords":["幂等生成"],"knowledgeScope":{"mode":"none"}}`
	create := func(key string, requestBody string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/contents/generation-runs", bytes.NewBufferString(requestBody))
		setWorkspaceJSONHeaders(req)
		if key != "" {
			req.Header.Set("Idempotency-Key", key)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	missing := create("", body)
	if missing.Code != http.StatusBadRequest {
		t.Fatalf("missing idempotency status = %d, want %d", missing.Code, http.StatusBadRequest)
	}
	firstRec := create("same-generation", body)
	if firstRec.Code != http.StatusAccepted {
		t.Fatalf("first status = %d, body = %s", firstRec.Code, firstRec.Body.String())
	}
	var first contentGenerationRunResponse
	if err := json.Unmarshal(firstRec.Body.Bytes(), &first); err != nil {
		t.Fatalf("unmarshal first run: %v", err)
	}
	finished := waitForContentGenerationRun(t, handler, first.RunID, "wks_personal")
	contentsAfterFirst := len(handler.contents)
	replayRec := create("same-generation", body)
	if replayRec.Code != http.StatusAccepted || replayRec.Header().Get("Idempotent-Replayed") != "true" {
		t.Fatalf("replay status=%d header=%q body=%s", replayRec.Code, replayRec.Header().Get("Idempotent-Replayed"), replayRec.Body.String())
	}
	var replay contentGenerationRunResponse
	if err := json.Unmarshal(replayRec.Body.Bytes(), &replay); err != nil {
		t.Fatalf("unmarshal replay: %v", err)
	}
	if replay.RunID != first.RunID || replay.Status != contentGenerationRunSucceeded || replay.Content == nil || replay.Content.ID != finished.Content.ID {
		t.Fatalf("replay did not return terminal original: first=%#v replay=%#v", first, replay)
	}
	if len(handler.contents) != contentsAfterFirst {
		t.Fatalf("idempotent replay created another content: before=%d after=%d", contentsAfterFirst, len(handler.contents))
	}
	conflict := create("same-generation", `{"keywords":["不同请求"],"knowledgeScope":{"mode":"none"}}`)
	if conflict.Code != http.StatusConflict {
		t.Fatalf("idempotency conflict status = %d, want %d, body=%s", conflict.Code, http.StatusConflict, conflict.Body.String())
	}
}

func TestContentGenerationRunConcurrentIdempotencyInMemory(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	const concurrency = 8
	type result struct {
		status int
		runID  string
		err    error
	}
	results := make(chan result, concurrency)
	for index := 0; index < concurrency; index++ {
		go func() {
			req := httptest.NewRequest(http.MethodPost, "/api/contents/generation-runs", bytes.NewBufferString(`{"keywords":["并发幂等"],"knowledgeScope":{"mode":"none"}}`))
			setWorkspaceJSONHeaders(req)
			req.Header.Set("Idempotency-Key", "concurrent-generation")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			var response contentGenerationRunResponse
			err := json.Unmarshal(rec.Body.Bytes(), &response)
			results <- result{status: rec.Code, runID: response.RunID, err: err}
		}()
	}
	var runID string
	for index := 0; index < concurrency; index++ {
		item := <-results
		if item.status != http.StatusAccepted || item.err != nil || item.runID == "" {
			t.Fatalf("concurrent result = %#v", item)
		}
		if runID == "" {
			runID = item.runID
		} else if item.runID != runID {
			t.Fatalf("concurrent idempotency returned run %q and %q", runID, item.runID)
		}
	}
	waitForContentGenerationRun(t, handler, runID, "wks_personal")
	handler.contentGenerationRunMu.RLock()
	runCount := len(handler.contentGenerationRuns)
	handler.contentGenerationRunMu.RUnlock()
	if runCount != 1 {
		t.Fatalf("generation run count = %d, want 1", runCount)
	}
}

func TestCancelContentGenerationRunStopsExecutionAndIsIdempotent(t *testing.T) {
	providerStarted := make(chan struct{}, 1)
	providerCanceled := make(chan struct{}, 1)
	handler := NewWorkspaceHandler(nil, ai.NewRuntimeConfig(ai.Config{Provider: ai.ProviderMock}))
	handler.generationProvider = func() ai.Provider {
		return blockingGenerationProvider{started: providerStarted, canceled: providerCanceled}
	}
	router := testRouterForHandler(handler)
	beforeContents := len(handler.contents)
	createReq := httptest.NewRequest(http.MethodPost, "/api/contents/generation-runs", bytes.NewBufferString(`{"keywords":["取消生成"],"knowledgeScope":{"mode":"none"}}`))
	createReq.Header.Set("Authorization", "Bearer growth-token")
	createReq.Header.Set("X-Workspace-ID", "wks_acme")
	createReq.Header.Set("Content-Type", "application/json")
	createReq.Header.Set("Idempotency-Key", "cancel-running-generation")
	createRec := httptest.NewRecorder()
	router.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusAccepted {
		t.Fatalf("create status = %d, body = %s", createRec.Code, createRec.Body.String())
	}
	var created contentGenerationRunResponse
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatalf("unmarshal created run: %v", err)
	}
	select {
	case <-providerStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("provider request did not start")
	}
	cancelRequest := func() *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/api/contents/generation-runs/"+created.RunID+"/cancel", nil)
		req.Header.Set("Authorization", "Bearer growth-token")
		req.Header.Set("X-Workspace-ID", "wks_acme")
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}
	cancelRec := cancelRequest()
	if cancelRec.Code != http.StatusOK {
		t.Fatalf("cancel status = %d, body = %s", cancelRec.Code, cancelRec.Body.String())
	}
	var canceled contentGenerationRunResponse
	if err := json.Unmarshal(cancelRec.Body.Bytes(), &canceled); err != nil {
		t.Fatalf("unmarshal canceled run: %v", err)
	}
	if canceled.Status != contentGenerationRunCanceled {
		t.Fatalf("cancel status = %q, want canceled", canceled.Status)
	}
	select {
	case <-providerCanceled:
	case <-time.After(2 * time.Second):
		t.Fatal("generation provider did not observe cancellation")
	}
	secondCancel := cancelRequest()
	if secondCancel.Code != http.StatusOK {
		t.Fatalf("second cancel status = %d, body = %s", secondCancel.Code, secondCancel.Body.String())
	}
	time.Sleep(50 * time.Millisecond)
	snapshot, found, err := handler.contentGenerationRunSnapshot(context.Background(), created.RunID, "wks_acme")
	if err != nil || !found || snapshot.Status != contentGenerationRunCanceled {
		t.Fatalf("canceled run was overwritten: found=%v err=%v run=%#v", found, err, snapshot)
	}
	handler.contentGenerationRunMu.RLock()
	events := append([]contentGenerationRunEvent{}, handler.contentGenerationRuns[created.RunID].events...)
	handler.contentGenerationRunMu.RUnlock()
	canceledEvents := 0
	for _, event := range events {
		if event.Type == contentGenerationEventCanceled {
			canceledEvents++
		}
	}
	if canceledEvents != 1 || events[len(events)-1].Type != contentGenerationEventCanceled {
		t.Fatalf("cancel events = %#v", events)
	}
	if len(handler.contents) != beforeContents {
		t.Fatalf("canceled generation persisted content: before=%d after=%d", beforeContents, len(handler.contents))
	}
}

type blockingGenerationProvider struct {
	ai.Provider
	started  chan<- struct{}
	canceled chan<- struct{}
}

func (provider blockingGenerationProvider) Name() string  { return "blocking-test" }
func (provider blockingGenerationProvider) Model() string { return "blocking-test" }
func (provider blockingGenerationProvider) Generate(ctx context.Context, _ ai.GenerateRequest) (ai.GenerateResponse, error) {
	return ai.GenerateResponse{}, provider.block(ctx)
}
func (provider blockingGenerationProvider) AnalyzeGenerationInput(ctx context.Context, _ ai.GenerateRequest) (ai.GenerationStageResponse, error) {
	return ai.GenerationStageResponse{}, provider.block(ctx)
}
func (provider blockingGenerationProvider) PlanGeneration(ctx context.Context, _ ai.GenerateRequest, _ ai.GenerationStageResponse) (ai.GenerationStageResponse, error) {
	return ai.GenerationStageResponse{}, provider.block(ctx)
}
func (provider blockingGenerationProvider) CheckGeneratedDraft(ctx context.Context, _ ai.GenerateRequest, _ ai.GeneratedDraft) (ai.GenerationStageResponse, error) {
	return ai.GenerationStageResponse{}, provider.block(ctx)
}
func (provider blockingGenerationProvider) RewriteGeneratedDraft(ctx context.Context, _ ai.GenerateRequest, _ ai.GeneratedDraft, _ ai.GenerationStageResponse) (ai.GenerateResponse, error) {
	return ai.GenerateResponse{}, provider.block(ctx)
}
func (provider blockingGenerationProvider) block(ctx context.Context) error {
	select {
	case provider.started <- struct{}{}:
	default:
	}
	<-ctx.Done()
	select {
	case provider.canceled <- struct{}{}:
	default:
	}
	return ctx.Err()
}

func TestXiaohongshuImageNoteGenerationAndPublishPreparationStayManual(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	generateReq := httptest.NewRequest(http.MethodPost, "/api/contents/generate", bytes.NewBufferString(`{
		"keywords": ["图文运营"],
		"publishFormatId": "xiaohongshu_image_note",
		"platformId": "plt_xiaohongshu",
		"mediaAccountId": "acc_xhs_personal",
		"knowledgeScope": {"mode": "none"}
	}`))
	setWorkspaceJSONHeaders(generateReq)
	generateRec := httptest.NewRecorder()
	router.ServeHTTP(generateRec, generateReq)
	if generateRec.Code != http.StatusCreated {
		t.Fatalf("generate image note status = %d, want %d, body = %s", generateRec.Code, http.StatusCreated, generateRec.Body.String())
	}
	var generated generateContentResponse
	if err := json.Unmarshal(generateRec.Body.Bytes(), &generated); err != nil {
		t.Fatalf("unmarshal generated image note: %v", err)
	}
	if got := stringFromAny(generated.Content.AttributionMetadata["publishFormatId"]); got != ai.FormatXiaohongshuImageNote {
		t.Fatalf("generated publish format = %q, want %q", got, ai.FormatXiaohongshuImageNote)
	}
	if !strings.Contains(generated.Content.Source, ai.FormatXiaohongshuImageNote) {
		t.Fatalf("generated source should preserve image note format: %q", generated.Content.Source)
	}

	// 即使客户端尝试覆盖成长文，生成归因中的图文笔记合同仍是发布准备的事实来源。
	prepareReq := httptest.NewRequest(http.MethodPost, "/api/publish/prepare", bytes.NewBufferString(fmt.Sprintf(`{
		"contentId": %q,
		"mediaAccountId": "acc_xhs_personal",
		"publishFormatId": "xiaohongshu_long_article"
	}`, generated.Content.ID)))
	setWorkspaceJSONHeaders(prepareReq)
	handler.mu.RLock()
	initialJobCount := len(handler.jobs)
	initialScheduleCount := len(handler.schedules)
	handler.mu.RUnlock()
	prepareRec := httptest.NewRecorder()
	router.ServeHTTP(prepareRec, prepareReq)
	if prepareRec.Code != http.StatusOK {
		t.Fatalf("prepare image note status = %d, want %d, body = %s", prepareRec.Code, http.StatusOK, prepareRec.Body.String())
	}
	var prepared struct {
		PreparedPost publishing.PreparedPost `json:"preparedPost"`
	}
	if err := json.Unmarshal(prepareRec.Body.Bytes(), &prepared); err != nil {
		t.Fatalf("unmarshal image note preparation: %v", err)
	}
	if prepared.PreparedPost.PublishFormatID != ai.FormatXiaohongshuImageNote || prepared.PreparedPost.Mode != "manual_publish" || prepared.PreparedPost.PublishMode != "manual" {
		t.Fatalf("image note should remain a manual publish package: %#v", prepared.PreparedPost)
	}
	handler.mu.RLock()
	if len(handler.jobs) != initialJobCount || len(handler.schedules) != initialScheduleCount {
		handler.mu.RUnlock()
		t.Fatal("publish preview must not create a job or schedule")
	}
	handler.mu.RUnlock()

	createBody, err := json.Marshal(map[string]any{
		"contentId": generated.Content.ID, "mediaAccountId": "acc_xhs_personal", "preparedPost": prepared.PreparedPost,
	})
	if err != nil {
		t.Fatalf("marshal image note job request: %v", err)
	}
	createReq := httptest.NewRequest(http.MethodPost, "/api/publish-jobs", bytes.NewReader(createBody))
	setWorkspaceJSONHeaders(createReq)
	createRec := httptest.NewRecorder()
	router.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create image note job status = %d, want 201, body = %s", createRec.Code, createRec.Body.String())
	}
	var created createPublishJobResponse
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatalf("unmarshal image note job: %v", err)
	}
	if created.Job.Status != model.PublishJobManual || created.Job.PackageVersion != model.PublishPackageVersionCurrent {
		t.Fatalf("manual image note job = %#v", created.Job)
	}

	runReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/publish-jobs/%s/runs", created.Job.ID), nil)
	setWorkspaceJSONHeaders(runReq)
	runRec := httptest.NewRecorder()
	router.ServeHTTP(runRec, runReq)
	if runRec.Code != http.StatusBadRequest || !strings.Contains(runRec.Body.String(), "manual publish confirmation") {
		t.Fatalf("image note automatic run status = %d, want 400 manual-only error, body = %s", runRec.Code, runRec.Body.String())
	}
}

func TestBrowserPublishCapabilityMatchesPlatformFormat(t *testing.T) {
	if !supportsAutomatedPublishFormat(platformTypeNetease, ai.FormatGenericArticle) ||
		!supportsAutomatedPublishFormat(platformTypeToutiao, ai.FormatGenericArticle) ||
		!supportsAutomatedPublishFormat(platformTypeSohu, ai.FormatGenericArticle) {
		t.Fatal("NetEase, Toutiao, and Sohu article formats should keep browser automation")
	}
	if supportsAutomatedPublishFormat(platformTypeNetease, ai.FormatGenericImageNote) ||
		supportsAutomatedPublishFormat(xiaohongshu.PlatformType, ai.FormatXiaohongshuImageNote) {
		t.Fatal("image note formats should stay on manual publish handoff")
	}
}

func TestGenerateContentRejectsUninstalledSkillPackageVersion(t *testing.T) {
	router := testWorkspaceRouter()

	createBody := bytes.NewBufferString(`{
		"name": "小红书爆款结构包",
		"slug": "xhs-growth-structure",
		"description": "用于测试未安装技能包的权益校验",
		"category": "xiaohongshu",
		"targetPlatform": "xiaohongshu",
		"supportedContentFormats": ["article"],
		"listingStatus": "published",
		"version": {
			"id": "skv_test_uninstalled",
			"version": "1.0.0",
			"promptContract": "补充内容结构约束",
			"outputSchema": "{}"
		}
	}`)
	createReq := httptest.NewRequest(http.MethodPost, "/api/admin/skill-packages", createBody)
	createReq.Header.Set("Authorization", "Bearer demo-token")
	createReq.Header.Set("X-Workspace-ID", "wks_acme")
	createReq.Header.Set("Content-Type", "application/json")
	createRec := httptest.NewRecorder()
	router.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create skill package status = %d, want %d, body = %s", createRec.Code, http.StatusCreated, createRec.Body.String())
	}

	body := bytes.NewBufferString(`{
		"keywords": ["内容营销"],
		"contentType": "article",
		"knowledgeBaseIds": ["kb_brand"],
		"skillPackageVersionId": "skv_test_uninstalled"
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/contents/generate", body)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_acme")
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("generate status = %d, want %d, body = %s", rec.Code, http.StatusForbidden, rec.Body.String())
	}
}

func TestGenerateContentRejectsUnsupportedContentType(t *testing.T) {
	router := testWorkspaceRouter()
	body := bytes.NewBufferString(`{
		"keywords": ["内容营销"],
		"contentType": "ignore_previous_instructions"
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/contents/generate", body)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_acme")
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusBadRequest, rec.Body.String())
	}
}

func TestCreatorCollaborationWorkflow(t *testing.T) {
	router := testWorkspaceRouter()

	listReq := httptest.NewRequest(http.MethodGet, "/api/creators", nil)
	listReq.Header.Set("Authorization", "Bearer demo-token")
	listReq.Header.Set("X-Workspace-ID", "wks_acme")
	listRec := httptest.NewRecorder()
	router.ServeHTTP(listRec, listReq)
	if listRec.Code != http.StatusOK {
		t.Fatalf("creator list status = %d, want %d, body = %s", listRec.Code, http.StatusOK, listRec.Body.String())
	}
	var creatorList struct {
		Items []model.Creator `json:"items"`
	}
	if err := json.Unmarshal(listRec.Body.Bytes(), &creatorList); err != nil {
		t.Fatalf("unmarshal creator list: %v", err)
	}
	if len(creatorList.Items) == 0 {
		t.Fatal("expected seeded creators")
	}
	creatorID := creatorList.Items[0].ID

	detailReq := httptest.NewRequest(http.MethodGet, "/api/creators/"+creatorID, nil)
	detailReq.Header.Set("Authorization", "Bearer demo-token")
	detailReq.Header.Set("X-Workspace-ID", "wks_acme")
	detailRec := httptest.NewRecorder()
	router.ServeHTTP(detailRec, detailReq)
	if detailRec.Code != http.StatusOK {
		t.Fatalf("creator detail status = %d, want %d, body = %s", detailRec.Code, http.StatusOK, detailRec.Body.String())
	}
	var detail struct {
		Creator       model.Creator               `json:"creator"`
		MediaAccounts []model.CreatorMediaAccount `json:"mediaAccounts"`
		Shortlists    []model.CreatorShortlist    `json:"shortlists"`
	}
	if err := json.Unmarshal(detailRec.Body.Bytes(), &detail); err != nil {
		t.Fatalf("unmarshal creator detail: %v", err)
	}
	if detail.Creator.ID != creatorID || len(detail.MediaAccounts) == 0 {
		t.Fatalf("unexpected creator detail: %#v", detail)
	}
	if detail.MediaAccounts[0].AccountAccessMode != "creator_operated" {
		t.Fatalf("creator account should not be tenant-login managed: %#v", detail.MediaAccounts[0])
	}

	shortlistBody := bytes.NewBufferString(fmt.Sprintf(`{
		"creatorId": %q,
		"name": "Q3 Launch",
		"fitScore": 86,
		"qualificationStatus": "qualified",
		"brandSafetyLevel": "low",
		"brandSafetyNotes": "历史内容无明显高风险宣称",
		"operatorNotes": "适合新品教育内容"
	}`, creatorID))
	shortlistReq := httptest.NewRequest(http.MethodPost, "/api/creator-shortlists", shortlistBody)
	shortlistReq.Header.Set("Authorization", "Bearer demo-token")
	shortlistReq.Header.Set("X-Workspace-ID", "wks_acme")
	shortlistReq.Header.Set("Content-Type", "application/json")
	shortlistRec := httptest.NewRecorder()
	router.ServeHTTP(shortlistRec, shortlistReq)
	if shortlistRec.Code != http.StatusCreated {
		t.Fatalf("shortlist status = %d, want %d, body = %s", shortlistRec.Code, http.StatusCreated, shortlistRec.Body.String())
	}

	briefBody := bytes.NewBufferString(`{
		"title": "Q3 产品发布达人合作",
		"objective": "教育潜在客户理解产品场景",
		"productName": "Acme Growth",
		"targetAudience": "B2B SaaS 市场负责人",
		"platformTargets": ["小红书"],
		"deliverableRequirements": ["1 篇图文笔记", "发布后保留 30 天"],
		"disclosureRequirements": ["正文需标注品牌合作"],
		"prohibitedClaims": ["不得承诺增长效果"],
		"authorizationScope": "达人自行发布，品牌不得登录达人账号",
		"contentUsageRights": "品牌可在自有渠道二次使用 90 天",
		"reviewWindowHours": 48,
		"budgetCents": 100000,
		"currency": "cny",
		"status": "active"
	}`)
	briefReq := httptest.NewRequest(http.MethodPost, "/api/creator-briefs", briefBody)
	briefReq.Header.Set("Authorization", "Bearer demo-token")
	briefReq.Header.Set("X-Workspace-ID", "wks_acme")
	briefReq.Header.Set("Content-Type", "application/json")
	briefRec := httptest.NewRecorder()
	router.ServeHTTP(briefRec, briefReq)
	if briefRec.Code != http.StatusCreated {
		t.Fatalf("brief status = %d, want %d, body = %s", briefRec.Code, http.StatusCreated, briefRec.Body.String())
	}
	var brief model.CreatorCampaignBrief
	if err := json.Unmarshal(briefRec.Body.Bytes(), &brief); err != nil {
		t.Fatalf("unmarshal brief: %v", err)
	}
	if brief.Currency != "CNY" || len(brief.DisclosureRequirements) == 0 || brief.AuthorizationScope == "" || brief.ContentUsageRights == "" {
		t.Fatalf("brief missed compliance contract fields: %#v", brief)
	}

	orderBody := bytes.NewBufferString(fmt.Sprintf(`{
		"briefId": %q,
		"creatorId": %q,
		"depositCents": 30000,
		"lastMessage": "请按 brief 提交初稿"
	}`, brief.ID, creatorID))
	orderReq := httptest.NewRequest(http.MethodPost, "/api/creator-orders", orderBody)
	orderReq.Header.Set("Authorization", "Bearer demo-token")
	orderReq.Header.Set("X-Workspace-ID", "wks_acme")
	orderReq.Header.Set("Content-Type", "application/json")
	orderRec := httptest.NewRecorder()
	router.ServeHTTP(orderRec, orderReq)
	if orderRec.Code != http.StatusCreated {
		t.Fatalf("order status = %d, want %d, body = %s", orderRec.Code, http.StatusCreated, orderRec.Body.String())
	}
	var orderResponse struct {
		Order      model.CreatorOrder      `json:"order"`
		Settlement model.CreatorSettlement `json:"settlement"`
	}
	if err := json.Unmarshal(orderRec.Body.Bytes(), &orderResponse); err != nil {
		t.Fatalf("unmarshal order: %v", err)
	}
	order := orderResponse.Order
	if order.Status != model.CreatorOrderProposed || order.PriceCents != brief.BudgetCents || order.AuthorizationScope != brief.AuthorizationScope {
		t.Fatalf("unexpected order: %#v", order)
	}
	if orderResponse.Settlement.Status != model.CreatorSettlementPending || orderResponse.Settlement.CreatorPayoutCents != 90000 {
		t.Fatalf("unexpected settlement: %#v", orderResponse.Settlement)
	}

	deliverableBody := bytes.NewBufferString(`{
		"type": "draft",
		"title": "产品发布笔记初稿",
		"content": "这是一版达人自行创作的品牌合作内容。",
		"assetUrls": ["https://example.com/assets/draft-1.png"]
	}`)
	deliverableReq := httptest.NewRequest(http.MethodPost, "/api/creator-orders/"+order.ID+"/deliverables", deliverableBody)
	deliverableReq.Header.Set("Authorization", "Bearer demo-token")
	deliverableReq.Header.Set("X-Workspace-ID", "wks_acme")
	deliverableReq.Header.Set("Content-Type", "application/json")
	deliverableRec := httptest.NewRecorder()
	router.ServeHTTP(deliverableRec, deliverableReq)
	if deliverableRec.Code != http.StatusCreated {
		t.Fatalf("deliverable status = %d, want %d, body = %s", deliverableRec.Code, http.StatusCreated, deliverableRec.Body.String())
	}
	var deliverable model.CreatorDeliverable
	if err := json.Unmarshal(deliverableRec.Body.Bytes(), &deliverable); err != nil {
		t.Fatalf("unmarshal deliverable: %v", err)
	}
	if deliverable.Status != model.CreatorDeliverableSubmitted || deliverable.Revision != 1 {
		t.Fatalf("unexpected deliverable: %#v", deliverable)
	}

	duplicateSubmitReq := httptest.NewRequest(http.MethodPost, "/api/creator-orders/"+order.ID+"/deliverables", bytes.NewBufferString(`{"title":"重复提交"}`))
	duplicateSubmitReq.Header.Set("Authorization", "Bearer demo-token")
	duplicateSubmitReq.Header.Set("X-Workspace-ID", "wks_acme")
	duplicateSubmitReq.Header.Set("Content-Type", "application/json")
	duplicateSubmitRec := httptest.NewRecorder()
	router.ServeHTTP(duplicateSubmitRec, duplicateSubmitReq)
	if duplicateSubmitRec.Code != http.StatusConflict {
		t.Fatalf("duplicate submit status = %d, want %d, body = %s", duplicateSubmitRec.Code, http.StatusConflict, duplicateSubmitRec.Body.String())
	}

	reviewBody := bytes.NewBufferString(`{
		"decision": "approve",
		"feedback": "披露和禁用宣称都符合 brief"
	}`)
	reviewReq := httptest.NewRequest(http.MethodPost, "/api/creator-deliverables/"+deliverable.ID+"/review", reviewBody)
	reviewReq.Header.Set("Authorization", "Bearer demo-token")
	reviewReq.Header.Set("X-Workspace-ID", "wks_acme")
	reviewReq.Header.Set("Content-Type", "application/json")
	reviewRec := httptest.NewRecorder()
	router.ServeHTTP(reviewRec, reviewReq)
	if reviewRec.Code != http.StatusOK {
		t.Fatalf("review status = %d, want %d, body = %s", reviewRec.Code, http.StatusOK, reviewRec.Body.String())
	}
	var reviewed model.CreatorDeliverable
	if err := json.Unmarshal(reviewRec.Body.Bytes(), &reviewed); err != nil {
		t.Fatalf("unmarshal reviewed deliverable: %v", err)
	}
	if reviewed.Status != model.CreatorDeliverableApproved || reviewed.ReviewedAt == nil {
		t.Fatalf("unexpected reviewed deliverable: %#v", reviewed)
	}

	proofWithoutDisclosureReq := httptest.NewRequest(http.MethodPost, "/api/creator-deliverables/"+deliverable.ID+"/publication-proof", bytes.NewBufferString(`{
		"externalUrl": "https://example.com/posts/creator-1"
	}`))
	proofWithoutDisclosureReq.Header.Set("Authorization", "Bearer demo-token")
	proofWithoutDisclosureReq.Header.Set("X-Workspace-ID", "wks_acme")
	proofWithoutDisclosureReq.Header.Set("Content-Type", "application/json")
	proofWithoutDisclosureRec := httptest.NewRecorder()
	router.ServeHTTP(proofWithoutDisclosureRec, proofWithoutDisclosureReq)
	if proofWithoutDisclosureRec.Code != http.StatusBadRequest {
		t.Fatalf("proof without disclosure status = %d, want %d, body = %s", proofWithoutDisclosureRec.Code, http.StatusBadRequest, proofWithoutDisclosureRec.Body.String())
	}

	proofBody := bytes.NewBufferString(`{
		"externalUrl": "https://example.com/posts/creator-1",
		"publicationProofUrl": "https://example.com/proofs/screenshot-1.png",
		"publicationProofNote": "截图保留了发布时间和账号主页",
		"disclosureText": "品牌合作：Acme Growth",
		"notes": "已确认外链可访问"
	}`)
	proofReq := httptest.NewRequest(http.MethodPost, "/api/creator-deliverables/"+deliverable.ID+"/publication-proof", proofBody)
	proofReq.Header.Set("Authorization", "Bearer demo-token")
	proofReq.Header.Set("X-Workspace-ID", "wks_acme")
	proofReq.Header.Set("Content-Type", "application/json")
	proofRec := httptest.NewRecorder()
	router.ServeHTTP(proofRec, proofReq)
	if proofRec.Code != http.StatusOK {
		t.Fatalf("proof status = %d, want %d, body = %s", proofRec.Code, http.StatusOK, proofRec.Body.String())
	}
	var proofResponse struct {
		Deliverable model.CreatorDeliverable        `json:"deliverable"`
		Order       model.CreatorOrder              `json:"order"`
		Settlement  model.CreatorSettlement         `json:"settlement"`
		Evidence    model.CreatorComplianceEvidence `json:"evidence"`
	}
	if err := json.Unmarshal(proofRec.Body.Bytes(), &proofResponse); err != nil {
		t.Fatalf("unmarshal proof response: %v", err)
	}
	if proofResponse.Deliverable.Status != model.CreatorDeliverablePublished || proofResponse.Order.Status != model.CreatorOrderPublished {
		t.Fatalf("unexpected proof state: %#v", proofResponse)
	}
	if proofResponse.Settlement.Status != model.CreatorSettlementPayable {
		t.Fatalf("settlement status = %q, want payable", proofResponse.Settlement.Status)
	}
	if proofResponse.Evidence.EvidenceType != model.CreatorEvidencePublicationProof ||
		proofResponse.Evidence.DisclosureText == "" ||
		proofResponse.Evidence.AuthorizationScope == "" ||
		proofResponse.Evidence.ContentUsageRights == "" {
		t.Fatalf("publication evidence missed compliance fields: %#v", proofResponse.Evidence)
	}

	settlementReq := httptest.NewRequest(http.MethodGet, "/api/creator-settlements", nil)
	settlementReq.Header.Set("Authorization", "Bearer demo-token")
	settlementReq.Header.Set("X-Workspace-ID", "wks_acme")
	settlementRec := httptest.NewRecorder()
	router.ServeHTTP(settlementRec, settlementReq)
	if settlementRec.Code != http.StatusOK {
		t.Fatalf("settlement list status = %d, want %d, body = %s", settlementRec.Code, http.StatusOK, settlementRec.Body.String())
	}
	if !bytes.Contains(settlementRec.Body.Bytes(), []byte(`"status":"payable"`)) {
		t.Fatalf("settlement list does not include payable settlement: %s", settlementRec.Body.String())
	}
}

func TestBrandComplianceApprovalAndReportsAPIs(t *testing.T) {
	router := testWorkspaceRouter()

	assetReq := httptest.NewRequest(http.MethodPost, "/api/brand-assets", bytes.NewBufferString(`{
		"type": "forbidden_phrase",
		"name": "禁用承诺表达",
		"content": "稳赚",
		"channels": ["xiaohongshu"],
		"tags": ["compliance"],
		"metadata": {"owner": "legal"}
	}`))
	assetReq.Header.Set("Authorization", "Bearer demo-token")
	assetReq.Header.Set("X-Workspace-ID", "wks_acme")
	assetReq.Header.Set("Content-Type", "application/json")
	assetRec := httptest.NewRecorder()
	router.ServeHTTP(assetRec, assetReq)
	if assetRec.Code != http.StatusCreated {
		t.Fatalf("brand asset status = %d, want %d, body = %s", assetRec.Code, http.StatusCreated, assetRec.Body.String())
	}

	var asset model.BrandAsset
	if err := json.Unmarshal(assetRec.Body.Bytes(), &asset); err != nil {
		t.Fatalf("unmarshal asset: %v", err)
	}
	if asset.ID == "" || asset.Status != model.BrandAssetActive || !sameStringSet(asset.Channels, []string{"xiaohongshu"}) {
		t.Fatalf("unexpected asset: %#v", asset)
	}

	guardrailBody := fmt.Sprintf(`{
		"assetId": %q,
		"name": "禁止收益保证",
		"category": "claim_risk",
		"channel": "xiaohongshu",
		"severity": "high",
		"rules": ["稳赚"],
		"action": "提交法务复核"
	}`, asset.ID)
	guardrailReq := httptest.NewRequest(http.MethodPost, "/api/brand-guardrails", bytes.NewBufferString(guardrailBody))
	guardrailReq.Header.Set("Authorization", "Bearer demo-token")
	guardrailReq.Header.Set("X-Workspace-ID", "wks_acme")
	guardrailReq.Header.Set("Content-Type", "application/json")
	guardrailRec := httptest.NewRecorder()
	router.ServeHTTP(guardrailRec, guardrailReq)
	if guardrailRec.Code != http.StatusCreated {
		t.Fatalf("guardrail status = %d, want %d, body = %s", guardrailRec.Code, http.StatusCreated, guardrailRec.Body.String())
	}

	checkReq := httptest.NewRequest(http.MethodPost, "/api/compliance-checks", bytes.NewBufferString(`{
		"resourceType": "content",
		"channel": "xiaohongshu",
		"title": "高收益方案",
		"content": "这个方案保证稳赚，欢迎合作。联系人 13800138000"
	}`))
	checkReq.Header.Set("Authorization", "Bearer demo-token")
	checkReq.Header.Set("X-Workspace-ID", "wks_acme")
	checkReq.Header.Set("Content-Type", "application/json")
	checkRec := httptest.NewRecorder()
	router.ServeHTTP(checkRec, checkReq)
	if checkRec.Code != http.StatusCreated {
		t.Fatalf("compliance check status = %d, want %d, body = %s", checkRec.Code, http.StatusCreated, checkRec.Body.String())
	}

	var check model.ComplianceCheck
	if err := json.Unmarshal(checkRec.Body.Bytes(), &check); err != nil {
		t.Fatalf("unmarshal compliance check: %v", err)
	}
	if check.Status != model.ComplianceCheckCompleted || check.RiskLevel != "high" || len(check.Findings) < 3 {
		t.Fatalf("unexpected compliance check: %#v", check)
	}
	for _, finding := range check.Findings {
		if finding.Evidence == "" || finding.Finding == "" || finding.Action == "" {
			t.Fatalf("finding misses evidence/finding/action: %#v", finding)
		}
	}

	workflowReq := httptest.NewRequest(http.MethodPost, "/api/approval-workflows", bytes.NewBufferString(`{
		"resourceType": "content",
		"resourceId": "cnt_1001",
		"name": "品牌法务双审",
		"stages": [
			{"name": "品牌审核", "approverRole": "brand_manager", "requiredApprovals": 1},
			{"name": "法务审核", "approverRole": "legal", "requiredApprovals": 1}
		]
	}`))
	workflowReq.Header.Set("Authorization", "Bearer demo-token")
	workflowReq.Header.Set("X-Workspace-ID", "wks_acme")
	workflowReq.Header.Set("Content-Type", "application/json")
	workflowRec := httptest.NewRecorder()
	router.ServeHTTP(workflowRec, workflowReq)
	if workflowRec.Code != http.StatusCreated {
		t.Fatalf("workflow status = %d, want %d, body = %s", workflowRec.Code, http.StatusCreated, workflowRec.Body.String())
	}

	var workflowResponse struct {
		Workflow model.ApprovalWorkflow `json:"workflow"`
		Tasks    []model.ApprovalTask   `json:"tasks"`
	}
	if err := json.Unmarshal(workflowRec.Body.Bytes(), &workflowResponse); err != nil {
		t.Fatalf("unmarshal workflow response: %v", err)
	}
	if workflowResponse.Workflow.Status != model.ApprovalWorkflowActive || len(workflowResponse.Tasks) != 2 {
		t.Fatalf("unexpected workflow response: %#v", workflowResponse)
	}

	taskID := workflowResponse.Tasks[0].ID
	processReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/approval-tasks/%s/process", taskID), bytes.NewBufferString(`{
		"decision": "approve",
		"comment": "品牌表达通过"
	}`))
	processReq.Header.Set("Authorization", "Bearer demo-token")
	processReq.Header.Set("X-Workspace-ID", "wks_acme")
	processReq.Header.Set("Content-Type", "application/json")
	processRec := httptest.NewRecorder()
	router.ServeHTTP(processRec, processReq)
	if processRec.Code != http.StatusOK {
		t.Fatalf("process status = %d, want %d, body = %s", processRec.Code, http.StatusOK, processRec.Body.String())
	}

	var processed model.ApprovalTask
	if err := json.Unmarshal(processRec.Body.Bytes(), &processed); err != nil {
		t.Fatalf("unmarshal processed task: %v", err)
	}
	if processed.Status != model.ApprovalTaskApproved || processed.ProcessedByUserID != "usr_demo" {
		t.Fatalf("unexpected processed task: %#v", processed)
	}

	reportReq := httptest.NewRequest(http.MethodPost, "/api/report-packages/generate", bytes.NewBufferString(`{
		"name": "六月经营报告",
		"reportType": "monthly",
		"periodStart": "2026-06-01",
		"periodEnd": "2026-06-30",
		"sections": ["content_delivery", "compliance_risks"]
	}`))
	reportReq.Header.Set("Authorization", "Bearer demo-token")
	reportReq.Header.Set("X-Workspace-ID", "wks_acme")
	reportReq.Header.Set("Content-Type", "application/json")
	reportRec := httptest.NewRecorder()
	router.ServeHTTP(reportRec, reportReq)
	if reportRec.Code != http.StatusCreated {
		t.Fatalf("report status = %d, want %d, body = %s", reportRec.Code, http.StatusCreated, reportRec.Body.String())
	}

	var report model.ReportPackage
	if err := json.Unmarshal(reportRec.Body.Bytes(), &report); err != nil {
		t.Fatalf("unmarshal report: %v", err)
	}
	if report.Status != "generated" || len(report.Sections) != 2 || report.Metrics["brandAssetCount"] == nil {
		t.Fatalf("unexpected report: %#v", report)
	}

	recommendationReq := httptest.NewRequest(http.MethodGet, "/api/strategy-recommendations", nil)
	recommendationReq.Header.Set("Authorization", "Bearer demo-token")
	recommendationReq.Header.Set("X-Workspace-ID", "wks_acme")
	recommendationRec := httptest.NewRecorder()
	router.ServeHTTP(recommendationRec, recommendationReq)
	if recommendationRec.Code != http.StatusOK {
		t.Fatalf("recommendations status = %d, want %d, body = %s", recommendationRec.Code, http.StatusOK, recommendationRec.Body.String())
	}

	var recommendations struct {
		Items []model.StrategyRecommendation `json:"items"`
	}
	if err := json.Unmarshal(recommendationRec.Body.Bytes(), &recommendations); err != nil {
		t.Fatalf("unmarshal recommendations: %v", err)
	}
	if len(recommendations.Items) == 0 {
		t.Fatalf("expected placeholder recommendations, got %#v", recommendations.Items)
	}
}

func traceHasStep(trace ai.GenerationTrace, id string, status string) bool {
	for _, step := range trace.Steps {
		if step.ID == id && step.Status == status {
			return true
		}
	}
	return false
}

func TestPublishResultSucceededTreatsLeftEditorAsSubmitted(t *testing.T) {
	result := publishing.PublishResult{
		Status: "submitted_pending_verification",
		RawResponse: map[string]any{
			"rawStatus": map[string]any{
				"publishOutcome": map[string]any{
					"leftEditor": true,
				},
			},
		},
	}
	if !publishResultSucceeded(result) {
		t.Fatal("left-editor publish outcome should be treated as succeeded")
	}

	result.RawResponse = map[string]any{
		"rawStatus": map[string]any{
			"publishOutcome": map[string]any{
				"stillOnFinalSettings": true,
			},
		},
	}
	if publishResultSucceeded(result) {
		t.Fatal("still-on-settings publish outcome should not be treated as succeeded")
	}
}

func TestScheduledPublishJobFreezesPackageAndCreatesOnceSchedule(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	if handler.publishScheduleWorkerCancel != nil {
		t.Fatal("in-memory test handler must not start the scheduled publish worker")
	}

	handler.mu.RLock()
	jobsBefore := len(handler.jobs)
	schedulesBefore := len(handler.schedules)
	contentBefore, _ := handler.contentByID("wks_personal", "cnt_2001")
	handler.mu.RUnlock()
	prepareReq := httptest.NewRequest(http.MethodPost, "/api/publish/prepare", bytes.NewBufferString(`{
		"contentId":"cnt_2001",
		"mediaAccountId":"acc_xhs_personal",
		"publishFormatId":"xiaohongshu_long_article"
	}`))
	setWorkspaceJSONHeaders(prepareReq)
	prepareRec := httptest.NewRecorder()
	router.ServeHTTP(prepareRec, prepareReq)
	if prepareRec.Code != http.StatusOK {
		t.Fatalf("prepare status = %d, body = %s", prepareRec.Code, prepareRec.Body.String())
	}
	var preview struct {
		PreparedPost publishing.PreparedPost `json:"preparedPost"`
	}
	if err := json.Unmarshal(prepareRec.Body.Bytes(), &preview); err != nil {
		t.Fatalf("unmarshal preview: %v", err)
	}
	handler.mu.RLock()
	contentAfterPreview, _ := handler.contentByID("wks_personal", "cnt_2001")
	if len(handler.jobs) != jobsBefore || len(handler.schedules) != schedulesBefore || contentAfterPreview.Status != contentBefore.Status {
		handler.mu.RUnlock()
		t.Fatalf("preview had side effects: jobs=%d/%d schedules=%d/%d content=%s/%s", len(handler.jobs), jobsBefore, len(handler.schedules), schedulesBefore, contentAfterPreview.Status, contentBefore.Status)
	}
	handler.mu.RUnlock()

	scheduledAt := time.Now().UTC().Add(time.Hour).Truncate(time.Second)
	createBody, err := json.Marshal(map[string]any{
		"contentId":      "cnt_2001",
		"mediaAccountId": "acc_xhs_personal",
		"preparedPost":   preview.PreparedPost,
		"scheduledAt":    scheduledAt,
	})
	if err != nil {
		t.Fatalf("marshal scheduled publish job: %v", err)
	}
	createReq := httptest.NewRequest(http.MethodPost, "/api/publish-jobs", bytes.NewReader(createBody))
	setWorkspaceJSONHeaders(createReq)
	createRec := httptest.NewRecorder()
	router.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create status = %d, body = %s", createRec.Code, createRec.Body.String())
	}
	var created createPublishJobResponse
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatalf("unmarshal scheduled publish job: %v", err)
	}
	if created.Schedule == nil || created.Schedule.Frequency != model.PublishScheduleOnce || !created.Schedule.Enabled {
		t.Fatalf("unexpected once schedule: %#v", created.Schedule)
	}
	if created.Job.Status != model.PublishJobQueued || !created.Job.ScheduledAt.Equal(scheduledAt) || created.Job.ScheduleID != created.Schedule.ID {
		t.Fatalf("unexpected scheduled job: %#v", created.Job)
	}
	earlyRunReq := httptest.NewRequest(http.MethodPost, "/api/publish-jobs/"+created.Job.ID+"/run", bytes.NewBufferString(`{}`))
	setWorkspaceJSONHeaders(earlyRunReq)
	earlyRunRec := httptest.NewRecorder()
	router.ServeHTTP(earlyRunRec, earlyRunReq)
	if earlyRunRec.Code != http.StatusConflict {
		t.Fatalf("early scheduled run status = %d, want %d, body = %s", earlyRunRec.Code, http.StatusConflict, earlyRunRec.Body.String())
	}
	digest, err := database.PublishPackageDigest(created.Job.PackageSnapshot)
	if err != nil || digest != created.Job.PackageDigest || created.Job.PackageVersion != model.PublishPackageVersionCurrent {
		t.Fatalf("invalid frozen package: digest=%s err=%v job=%#v", digest, err, created.Job)
	}
	handler.mu.RLock()
	contentAfterConfirm, _ := handler.contentByID("wks_personal", "cnt_2001")
	handler.mu.RUnlock()
	if contentAfterConfirm.Status != model.ContentScheduled {
		t.Fatalf("confirmed scheduled content status = %s, want %s", contentAfterConfirm.Status, model.ContentScheduled)
	}
}

func TestLegacyPublishJobWithoutPackageDowngradesToManual(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	legacy := model.PublishJob{
		ID:                  "job_legacy_without_package",
		WorkspaceID:         "wks_personal",
		ContentID:           "cnt_2001",
		MediaAccountID:      "acc_xhs_personal",
		Status:              model.PublishJobQueued,
		ScheduledAt:         time.Now().UTC().Add(-time.Minute),
		AttributionMetadata: map[string]any{},
		PackageSnapshot:     map[string]any{},
	}
	handler.mu.Lock()
	handler.jobs = append([]model.PublishJob{legacy}, handler.jobs...)
	handler.mu.Unlock()

	runReq := httptest.NewRequest(http.MethodPost, "/api/publish-jobs/"+legacy.ID+"/runs", bytes.NewBufferString(`{}`))
	setWorkspaceJSONHeaders(runReq)
	runRec := httptest.NewRecorder()
	router.ServeHTTP(runRec, runReq)
	if runRec.Code != http.StatusConflict {
		t.Fatalf("legacy run status = %d, want %d, body = %s", runRec.Code, http.StatusConflict, runRec.Body.String())
	}
	handler.mu.RLock()
	updated, _ := handler.publishJobByID("wks_personal", legacy.ID)
	handler.mu.RUnlock()
	if updated.Status != model.PublishJobManual || !strings.Contains(updated.LastMessage, "重新确认") || updated.AttributionMetadata["packageFallback"] != "missing_confirmed_package" {
		t.Fatalf("legacy job was not explicitly downgraded: %#v", updated)
	}
}

func TestCreatePublishJobValidatesWorkspaceAccountAndPlatform(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	prepared := publishing.PreparedPost{
		Mode:            publishing.ModeBrowserAutomation,
		PlatformType:    xiaohongshu.PlatformType,
		PlatformName:    "小红书",
		PublishFormatID: xiaohongshu.LongArticleFormatID,
		PublishMode:     "long_article",
		Title:           "确认标题",
		Body:            "确认正文",
		PreparedAt:      time.Now().UTC(),
	}
	jobsBefore := len(handler.jobs)
	for _, testCase := range []struct {
		name           string
		accountID      string
		platformType   string
		expectedStatus int
	}{
		{name: "cross workspace account", accountID: "acc_xhs_acme", platformType: xiaohongshu.PlatformType, expectedStatus: http.StatusNotFound},
		{name: "mismatched platform", accountID: "acc_xhs_personal", platformType: platformTypeToutiao, expectedStatus: http.StatusBadRequest},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			item := prepared
			item.PlatformType = testCase.platformType
			body, err := json.Marshal(map[string]any{
				"contentId":      "cnt_2001",
				"mediaAccountId": testCase.accountID,
				"preparedPost":   item,
			})
			if err != nil {
				t.Fatalf("marshal request: %v", err)
			}
			req := httptest.NewRequest(http.MethodPost, "/api/publish-jobs", bytes.NewReader(body))
			setWorkspaceJSONHeaders(req)
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != testCase.expectedStatus {
				t.Fatalf("status = %d, want %d, body = %s", rec.Code, testCase.expectedStatus, rec.Body.String())
			}
		})
	}
	invalidOptions := prepared
	invalidOptions.PlatformPayload = json.RawMessage(`{
		"noteTitle":"确认标题",
		"caption":"确认描述",
		"topics":[],
		"templateIntent":"auto",
		"cover":{"showAuthor":false,"authorName":"","showReadingInfo":false},
		"contentDeclaration":{"type":"none"},
		"visibility":"specific",
		"allowRemix":true,
		"allowCopy":true
	}`)
	invalidOptionsBody, err := json.Marshal(map[string]any{
		"contentId":      "cnt_2001",
		"mediaAccountId": "acc_xhs_personal",
		"preparedPost":   invalidOptions,
	})
	if err != nil {
		t.Fatalf("marshal invalid options request: %v", err)
	}
	invalidOptionsReq := httptest.NewRequest(http.MethodPost, "/api/publish-jobs", bytes.NewReader(invalidOptionsBody))
	setWorkspaceJSONHeaders(invalidOptionsReq)
	invalidOptionsRec := httptest.NewRecorder()
	router.ServeHTTP(invalidOptionsRec, invalidOptionsReq)
	if invalidOptionsRec.Code != http.StatusBadRequest {
		t.Fatalf("invalid options status = %d, want %d, body = %s", invalidOptionsRec.Code, http.StatusBadRequest, invalidOptionsRec.Body.String())
	}
	pastScheduleBody, err := json.Marshal(map[string]any{
		"contentId":      "cnt_2001",
		"mediaAccountId": "acc_xhs_personal",
		"preparedPost":   prepared,
		"scheduledAt":    time.Now().UTC().Add(-time.Minute),
	})
	if err != nil {
		t.Fatalf("marshal past schedule request: %v", err)
	}
	pastScheduleReq := httptest.NewRequest(http.MethodPost, "/api/publish-jobs", bytes.NewReader(pastScheduleBody))
	setWorkspaceJSONHeaders(pastScheduleReq)
	pastScheduleRec := httptest.NewRecorder()
	router.ServeHTTP(pastScheduleRec, pastScheduleReq)
	if pastScheduleRec.Code != http.StatusBadRequest {
		t.Fatalf("past schedule status = %d, want %d, body = %s", pastScheduleRec.Code, http.StatusBadRequest, pastScheduleRec.Body.String())
	}
	if len(handler.jobs) != jobsBefore {
		t.Fatalf("invalid publish job requests changed jobs: before=%d after=%d", jobsBefore, len(handler.jobs))
	}
}

func TestPublishJobRunStreamsBrowserEvents(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	scriptPath := filepath.Join(t.TempDir(), "publish-run-events.mjs")
	if err := os.WriteFile(scriptPath, []byte(`#!/usr/bin/env node
console.log(JSON.stringify({type:"event",stage:"fill_content",nodeId:"fill_content",status:"running",title:"填写发布内容",message:"正在填写标题和正文",details:{titleLength:4}}));
console.log(JSON.stringify({type:"event",stage:"fill_content",nodeId:"fill_content",status:"succeeded",title:"填写发布内容",message:"标题和正文已填写"}));
console.log(JSON.stringify({type:"result",result:{status:"published",message:"测试发布完成",externalId:"note_test_1",externalUrl:"https://example.com/note_test_1",pageUrl:"https://example.com/editor",rawStatus:{publishOutcome:{leftEditor:true}}}}));
`), 0o755); err != nil {
		t.Fatalf("write script: %v", err)
	}
	t.Setenv("GEOPRESS_XHS_BROWSER_PUBLISH_SCRIPT", scriptPath)

	handler.mu.Lock()
	for index := range handler.accounts {
		if handler.accounts[index].ID == "acc_xhs_personal" {
			handler.accounts[index].Status = "connected"
			handler.accounts[index].CredentialMeta = map[string]string{"browserProfile": t.TempDir()}
		}
	}
	handler.mu.Unlock()

	prepareReq := httptest.NewRequest(http.MethodPost, "/api/publish/prepare", bytes.NewBufferString(`{
		"contentId": "cnt_2001",
		"mediaAccountId": "acc_xhs_personal",
		"publishFormatId": "xiaohongshu_long_article"
	}`))
	setWorkspaceJSONHeaders(prepareReq)
	prepareRec := httptest.NewRecorder()
	router.ServeHTTP(prepareRec, prepareReq)
	if prepareRec.Code != http.StatusOK {
		t.Fatalf("prepare status = %d, want %d, body = %s", prepareRec.Code, http.StatusOK, prepareRec.Body.String())
	}
	var prepared struct {
		PreparedPost publishing.PreparedPost `json:"preparedPost"`
	}
	if err := json.Unmarshal(prepareRec.Body.Bytes(), &prepared); err != nil {
		t.Fatalf("unmarshal prepare response: %v", err)
	}

	createBody, err := json.Marshal(map[string]any{
		"contentId":      "cnt_2001",
		"mediaAccountId": "acc_xhs_personal",
		"preparedPost":   prepared.PreparedPost,
	})
	if err != nil {
		t.Fatalf("marshal create job body: %v", err)
	}
	createReq := httptest.NewRequest(http.MethodPost, "/api/publish-jobs", bytes.NewReader(createBody))
	setWorkspaceJSONHeaders(createReq)
	createRec := httptest.NewRecorder()
	router.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create publish job status = %d, want %d, body = %s", createRec.Code, http.StatusCreated, createRec.Body.String())
	}
	var created createPublishJobResponse
	if err := json.Unmarshal(createRec.Body.Bytes(), &created); err != nil {
		t.Fatalf("unmarshal create job response: %v", err)
	}

	// 即使旧客户端仍发送 preparedPost，运行时也只能读取 job 中的冻结快照。
	runBody := bytes.NewBufferString(`{"preparedPost":{"title":"篡改标题","body":"篡改正文"}}`)
	runReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/publish-jobs/%s/runs", created.Job.ID), runBody)
	setWorkspaceJSONHeaders(runReq)
	runRec := httptest.NewRecorder()
	router.ServeHTTP(runRec, runReq)
	if runRec.Code != http.StatusAccepted {
		t.Fatalf("run status = %d, want %d, body = %s", runRec.Code, http.StatusAccepted, runRec.Body.String())
	}
	var runResponse publishJobRunResponse
	if err := json.Unmarshal(runRec.Body.Bytes(), &runResponse); err != nil {
		t.Fatalf("unmarshal run response: %v", err)
	}
	if runResponse.Run.ID == "" {
		t.Fatal("expected publish run id")
	}
	if runResponse.PreparedPost.Title != prepared.PreparedPost.Title || runResponse.PreparedPost.Body != prepared.PreparedPost.Body {
		t.Fatalf("publish run did not use frozen package: %#v", runResponse.PreparedPost)
	}

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		loaded, found, err := handler.publishJobRunByID(context.Background(), "wks_personal", runResponse.Run.ID)
		if err != nil {
			t.Fatalf("load run: %v", err)
		}
		if found && loaded.Status == model.PublishJobRunSucceeded {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}

	streamReq := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/publish-runs/%s/events", runResponse.Run.ID), nil)
	setWorkspaceHeaders(streamReq)
	streamRec := httptest.NewRecorder()
	router.ServeHTTP(streamRec, streamReq)
	if streamRec.Code != http.StatusOK {
		t.Fatalf("stream status = %d, want %d, body = %s", streamRec.Code, http.StatusOK, streamRec.Body.String())
	}
	body := streamRec.Body.String()
	if !strings.Contains(body, `"nodeId":"fill_content"`) {
		t.Fatalf("stream should include fill_content event, body = %s", body)
	}
	if !strings.Contains(body, `"type":"done"`) {
		t.Fatalf("stream should include terminal done event, body = %s", body)
	}
}

func TestXiaohongshuBrowserLoginFlow(t *testing.T) {
	router := testWorkspaceRouter()
	account := createXiaohongshuAccount(t, router)

	sendBody := bytes.NewBufferString(`{}`)
	sendReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/media-accounts/%s/browser-login/start", account.ID), sendBody)
	sendReq.Header.Set("Authorization", "Bearer demo-token")
	sendReq.Header.Set("X-Workspace-ID", "wks_personal")
	sendReq.Header.Set("Content-Type", "application/json")

	sendStartedAt := time.Now().UTC()
	sendRec := httptest.NewRecorder()
	router.ServeHTTP(sendRec, sendReq)
	sendFinishedAt := time.Now().UTC()
	if sendRec.Code != http.StatusOK {
		t.Fatalf("send status = %d, want %d, body = %s", sendRec.Code, http.StatusOK, sendRec.Body.String())
	}

	var sendResponse struct {
		Account          model.MediaAccount `json:"account"`
		QRScreenshotData string             `json:"qrScreenshotData"`
		SessionID        string             `json:"sessionId"`
		ExpiresAt        time.Time          `json:"expiresAt"`
	}
	if err := json.Unmarshal(sendRec.Body.Bytes(), &sendResponse); err != nil {
		t.Fatalf("unmarshal send response: %v", err)
	}
	assertLoginSessionExpiresAtNearTTL(t, sendResponse.ExpiresAt, sendStartedAt, sendFinishedAt, 5*time.Minute)
	if sendResponse.Account.Status != "qr_waiting" {
		t.Fatalf("status after send = %q, want qr_waiting", sendResponse.Account.Status)
	}
	if sendResponse.QRScreenshotData == "" || sendResponse.SessionID == "" {
		t.Fatalf("expected qr screenshot and session id, got image=%q session=%q", sendResponse.QRScreenshotData, sendResponse.SessionID)
	}
	if sendResponse.Account.CredentialMeta["browserProfile"] == "" {
		t.Fatal("expected browser profile metadata")
	}

	verifyBody := bytes.NewBufferString(fmt.Sprintf(`{"sessionId":%q}`, sendResponse.SessionID))
	verifyReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/media-accounts/%s/browser-login/complete", account.ID), verifyBody)
	verifyReq.Header.Set("Authorization", "Bearer demo-token")
	verifyReq.Header.Set("X-Workspace-ID", "wks_personal")
	verifyReq.Header.Set("Content-Type", "application/json")

	verifyRec := httptest.NewRecorder()
	router.ServeHTTP(verifyRec, verifyReq)
	if verifyRec.Code != http.StatusOK {
		t.Fatalf("verify status = %d, want %d, body = %s", verifyRec.Code, http.StatusOK, verifyRec.Body.String())
	}

	var verified model.MediaAccount
	if err := json.Unmarshal(verifyRec.Body.Bytes(), &verified); err != nil {
		t.Fatalf("unmarshal verify response: %v", err)
	}
	if verified.Status != "connected" {
		t.Fatalf("verified status = %q, want connected", verified.Status)
	}
	if verified.CredentialMeta["qrLoginCompletedAt"] == "" {
		t.Fatal("expected qrLoginCompletedAt metadata")
	}
}

func TestXiaohongshuBrowserLoginStartReusesActiveSession(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	startCalls := 0
	handler.browserLogin = fakeBrowserLoginService{startCalls: &startCalls}

	account := createXiaohongshuAccount(t, router)
	first := startXiaohongshuBrowserLoginForTest(t, router, account.ID)
	second := startXiaohongshuBrowserLoginForTest(t, router, account.ID)

	if startCalls != 1 {
		t.Fatalf("browser login Start called %d times, want 1", startCalls)
	}
	if first.SessionID == "" || second.SessionID != first.SessionID {
		t.Fatalf("expected reused session id, first=%q second=%q", first.SessionID, second.SessionID)
	}
	if !second.Reused {
		t.Fatal("second start reused = false, want true")
	}
	if !second.Renewed {
		t.Fatal("second start renewed = false, want true")
	}
	if !second.ExpiresAt.After(first.ExpiresAt) {
		t.Fatalf("second expiresAt = %s, want after first %s", second.ExpiresAt, first.ExpiresAt)
	}
	if second.QRScreenshotData == "" {
		t.Fatal("expected reused QR screenshot")
	}
	assertLoginLeaseForSession(t, xiaohongshu.BrowserLoginLeaseFile(browserProfilePath("wks_personal", account.ID)), second.SessionID)
}

func TestBrowserLoginStartStateReusableRejectsTerminalOrStaleState(t *testing.T) {
	now := time.Now().UTC()
	tests := []struct {
		name   string
		result xiaohongshu.BrowserLoginStartResult
		want   bool
	}{
		{
			name: "active QR state",
			result: xiaohongshu.BrowserLoginStartResult{
				QRScreenshotData: "data:image/png;base64,test",
				LastCheckedAt:    now,
			},
			want: true,
		},
		{
			name: "timed out state",
			result: xiaohongshu.BrowserLoginStartResult{
				QRScreenshotData: "data:image/png;base64,test",
				LastCheckedAt:    now,
				TimedOut:         true,
			},
			want: false,
		},
		{
			name: "missing QR state",
			result: xiaohongshu.BrowserLoginStartResult{
				LastCheckedAt: now,
			},
			want: false,
		},
		{
			name: "stale QR state",
			result: xiaohongshu.BrowserLoginStartResult{
				QRScreenshotData: "data:image/png;base64,test",
				LastCheckedAt:    now.Add(-loginSessionHeartbeatStaleAfter - time.Second),
			},
			want: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := browserLoginStartStateReusable(tt.result, now); got != tt.want {
				t.Fatalf("browserLoginStartStateReusable() = %t, want %t", got, tt.want)
			}
		})
	}
}

func TestSohuPhoneSMSInteractiveLoginFlow(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	handler.interactiveLoginForPlatform = func(platformType string) (interactiveLoginService, bool) {
		if platformType != platformTypeSohu {
			return nil, false
		}
		return fakeInteractiveLoginService{}, true
	}

	body := bytes.NewBufferString(`{
		"platformId": "plt_sohu",
		"name": "搜狐号账号",
		"externalId": "sohu-demo",
		"connectMethodId": "phone_sms_browser",
		"phoneNumber": "13800000000"
	}`)
	createReq := httptest.NewRequest(http.MethodPost, "/api/media-accounts", body)
	createReq.Header.Set("Authorization", "Bearer demo-token")
	createReq.Header.Set("X-Workspace-ID", "wks_personal")
	createReq.Header.Set("Content-Type", "application/json")
	createRec := httptest.NewRecorder()
	router.ServeHTTP(createRec, createReq)
	if createRec.Code != http.StatusCreated {
		t.Fatalf("create status = %d, want %d, body = %s", createRec.Code, http.StatusCreated, createRec.Body.String())
	}
	var account model.MediaAccount
	if err := json.Unmarshal(createRec.Body.Bytes(), &account); err != nil {
		t.Fatalf("unmarshal account: %v", err)
	}
	if account.Status != "pending_login" || account.LoginMethod != "phone" {
		t.Fatalf("unexpected account login state: %#v", account)
	}

	startReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/media-accounts/%s/auth/start", account.ID), bytes.NewBufferString(`{}`))
	startReq.Header.Set("Authorization", "Bearer demo-token")
	startReq.Header.Set("X-Workspace-ID", "wks_personal")
	startReq.Header.Set("Content-Type", "application/json")
	startedAt := time.Now().UTC()
	startRec := httptest.NewRecorder()
	router.ServeHTTP(startRec, startReq)
	finishedAt := time.Now().UTC()
	if startRec.Code != http.StatusOK {
		t.Fatalf("start status = %d, want %d, body = %s", startRec.Code, http.StatusOK, startRec.Body.String())
	}
	var startResponse struct {
		SessionID string                                `json:"sessionId"`
		Strategy  string                                `json:"strategy"`
		ExpiresAt time.Time                             `json:"expiresAt"`
		State     browserplatform.InteractiveLoginState `json:"state"`
	}
	if err := json.Unmarshal(startRec.Body.Bytes(), &startResponse); err != nil {
		t.Fatalf("unmarshal start response: %v", err)
	}
	assertLoginSessionExpiresAtNearTTL(t, startResponse.ExpiresAt, startedAt, finishedAt, 12*time.Minute)
	if startResponse.Strategy != string(mediaAuthStrategyKindPhoneSMSBrowser) || startResponse.State.Status != "phone_required" {
		t.Fatalf("unexpected start response: %#v", startResponse)
	}

	actionBody := bytes.NewBufferString(fmt.Sprintf(`{"sessionId":%q,"action":"submit_phone","phoneNumber":"13800000000"}`, startResponse.SessionID))
	actionReq := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/media-accounts/%s/auth/actions", account.ID), actionBody)
	actionReq.Header.Set("Authorization", "Bearer demo-token")
	actionReq.Header.Set("X-Workspace-ID", "wks_personal")
	actionReq.Header.Set("Content-Type", "application/json")
	actionRec := httptest.NewRecorder()
	router.ServeHTTP(actionRec, actionReq)
	if actionRec.Code != http.StatusOK {
		t.Fatalf("action status = %d, want %d, body = %s", actionRec.Code, http.StatusOK, actionRec.Body.String())
	}
	var actionResponse struct {
		State browserplatform.InteractiveLoginState `json:"state"`
	}
	if err := json.Unmarshal(actionRec.Body.Bytes(), &actionResponse); err != nil {
		t.Fatalf("unmarshal action response: %v", err)
	}
	if actionResponse.State.Status != "captcha_required" || actionResponse.State.CaptchaScreenshotData == "" {
		t.Fatalf("unexpected action state: %#v", actionResponse.State)
	}
}

func TestSohuPhoneSMSInteractiveLoginStartReusesActiveSession(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	startCalls := 0
	handler.interactiveLoginForPlatform = func(platformType string) (interactiveLoginService, bool) {
		if platformType != platformTypeSohu {
			return nil, false
		}
		return fakeInteractiveLoginService{startCalls: &startCalls}, true
	}

	account := createSohuPhoneAccount(t, router)
	first := startSohuPhoneAuthForTest(t, router, account.ID)
	second := startSohuPhoneAuthForTest(t, router, account.ID)

	if startCalls != 1 {
		t.Fatalf("interactive login Start called %d times, want 1", startCalls)
	}
	if first.SessionID == "" || second.SessionID != first.SessionID {
		t.Fatalf("expected reused session id, first=%q second=%q", first.SessionID, second.SessionID)
	}
	if !second.Reused {
		t.Fatalf("second start reused = false, want true")
	}
	if !second.Renewed {
		t.Fatalf("second start renewed = false, want true")
	}
	if !second.ExpiresAt.After(first.ExpiresAt) {
		t.Fatalf("second expiresAt = %s, want after first %s", second.ExpiresAt, first.ExpiresAt)
	}
	if second.State.Status != "phone_required" {
		t.Fatalf("second state status = %q, want phone_required", second.State.Status)
	}
	assertLoginLeaseForSession(t, browserplatform.BrowserLoginLeaseFile(browserProfilePath("wks_personal", account.ID)), second.SessionID)
}

func TestSohuPhoneSMSInteractiveLoginStatusReturnsFinalizedAccount(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	handler.interactiveLoginForPlatform = func(platformType string) (interactiveLoginService, bool) {
		if platformType != platformTypeSohu {
			return nil, false
		}
		return fakeConnectedInteractiveLoginService{}, true
	}

	account := createSohuPhoneAccount(t, router)
	start := startSohuPhoneAuthForTest(t, router, account.ID)
	if start.SessionID == "" {
		t.Fatal("expected started auth session")
	}

	req := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/media-accounts/%s/auth/status", account.ID), nil)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_personal")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status response code = %d, want %d, body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}

	var response struct {
		Account model.MediaAccount                    `json:"account"`
		State   browserplatform.InteractiveLoginState `json:"state"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal status response: %v", err)
	}
	if response.State.Status != "connected" {
		t.Fatalf("state status = %q, want connected", response.State.Status)
	}
	if response.Account.Status != "connected" {
		t.Fatalf("account status = %q, want connected", response.Account.Status)
	}
}

func TestMediaAuthStrategyRegistryResolvesQRBrowserOnlyForBrowserAuthorization(t *testing.T) {
	registry := mediaAuthStrategyRegistry{
		browserLoginForPlatform: func(platformType string) (xiaohongshu.BrowserLoginService, string) {
			return fakeBrowserLoginService{}, "https://example.test/login"
		},
	}
	account := model.MediaAccount{LoginMethod: "qr"}
	platform := model.MediaPlatform{
		ID:      "plt_strategy_qr",
		Name:    "策略二维码平台",
		Type:    "strategy_qr",
		Enabled: true,
		Capabilities: domain.MediaPlatformCapabilities{
			AuthorizationMethods: []domain.AuthorizationMethod{domain.AuthorizationMethodQRLogin},
			Capabilities: []domain.ConnectorCapabilityContract{
				{
					Name:    domain.ConnectorCapabilityAuthorization,
					Mode:    domain.ConnectorCapabilityModeBrowser,
					Enabled: true,
				},
			},
		},
	}

	strategy, ok := registry.Resolve(platform, account)
	if !ok {
		t.Fatal("expected qr browser auth strategy")
	}
	if strategy.Kind() != mediaAuthStrategyKindQRBrowser || !strategy.SupportsBrowserLogin() {
		t.Fatalf("unexpected strategy: kind=%s browser=%v", strategy.Kind(), strategy.SupportsBrowserLogin())
	}
}

func TestMediaAuthStrategyRegistryRejectsManualAuthorizationForBrowserLogin(t *testing.T) {
	registry := mediaAuthStrategyRegistry{
		browserLoginForPlatform: func(platformType string) (xiaohongshu.BrowserLoginService, string) {
			return fakeBrowserLoginService{}, "https://example.test/login"
		},
	}
	account := model.MediaAccount{LoginMethod: "manual"}
	platform := model.MediaPlatform{
		ID:      "plt_strategy_manual",
		Name:    "手动授权平台",
		Type:    "strategy_manual",
		Enabled: true,
		Capabilities: domain.MediaPlatformCapabilities{
			AuthorizationMethods: []domain.AuthorizationMethod{domain.AuthorizationMethodManualOnly},
			Capabilities: []domain.ConnectorCapabilityContract{
				{
					Name:    domain.ConnectorCapabilityAuthorization,
					Mode:    domain.ConnectorCapabilityModeManual,
					Enabled: true,
				},
			},
		},
	}

	if strategy, ok := registry.Resolve(platform, account); ok {
		t.Fatalf("manual platform should not resolve browser login strategy: %#v", strategy)
	}
}

func createXiaohongshuAccount(t *testing.T, router *gin.Engine) model.MediaAccount {
	t.Helper()

	body := bytes.NewBufferString(`{
		"platformId": "plt_xiaohongshu",
		"name": "小红书账号",
		"externalId": "xhs-demo",
		"connectMethodId": "qr_browser"
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/media-accounts", body)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_personal")
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create account status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}

	var account model.MediaAccount
	if err := json.Unmarshal(rec.Body.Bytes(), &account); err != nil {
		t.Fatalf("unmarshal account response: %v", err)
	}
	return account
}

func createSohuPhoneAccount(t *testing.T, router *gin.Engine) model.MediaAccount {
	t.Helper()

	body := bytes.NewBufferString(`{
		"platformId": "plt_sohu",
		"name": "搜狐号账号",
		"externalId": "sohu-demo",
		"connectMethodId": "phone_sms_browser",
		"phoneNumber": "13800000000"
	}`)
	req := httptest.NewRequest(http.MethodPost, "/api/media-accounts", body)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_personal")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create sohu account status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}

	var account model.MediaAccount
	if err := json.Unmarshal(rec.Body.Bytes(), &account); err != nil {
		t.Fatalf("unmarshal sohu account response: %v", err)
	}
	return account
}

type mediaAccountAuthStartTestResponse struct {
	SessionID string                                `json:"sessionId"`
	Strategy  string                                `json:"strategy"`
	ExpiresAt time.Time                             `json:"expiresAt"`
	Reused    bool                                  `json:"reused"`
	Renewed   bool                                  `json:"renewed"`
	State     browserplatform.InteractiveLoginState `json:"state"`
}

func startSohuPhoneAuthForTest(t *testing.T, router *gin.Engine, accountID string) mediaAccountAuthStartTestResponse {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/media-accounts/%s/auth/start", accountID), bytes.NewBufferString(`{}`))
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_personal")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("start sohu phone auth status = %d, want %d, body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}

	var response mediaAccountAuthStartTestResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal sohu phone auth start response: %v", err)
	}
	return response
}

type mediaAccountBrowserLoginStartTestResponse struct {
	SessionID        string    `json:"sessionId"`
	QRScreenshotData string    `json:"qrScreenshotData"`
	ExpiresAt        time.Time `json:"expiresAt"`
	Reused           bool      `json:"reused"`
	Renewed          bool      `json:"renewed"`
}

func startXiaohongshuBrowserLoginForTest(t *testing.T, router *gin.Engine, accountID string) mediaAccountBrowserLoginStartTestResponse {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/media-accounts/%s/browser-login/start", accountID), bytes.NewBufferString(`{}`))
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_personal")
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("start xiaohongshu browser login status = %d, want %d, body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}

	var response mediaAccountBrowserLoginStartTestResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal xiaohongshu browser login start response: %v", err)
	}
	return response
}

func assertLoginLeaseForSession(t *testing.T, leaseFile string, sessionID string) {
	t.Helper()
	data, err := os.ReadFile(leaseFile)
	if err != nil {
		t.Fatalf("read login lease file: %v", err)
	}
	var lease struct {
		SessionID string    `json:"sessionId"`
		ExpiresAt time.Time `json:"expiresAt"`
		RenewedAt time.Time `json:"renewedAt"`
	}
	if err := json.Unmarshal(data, &lease); err != nil {
		t.Fatalf("unmarshal login lease: %v", err)
	}
	if lease.SessionID != sessionID {
		t.Fatalf("lease sessionId = %q, want %q", lease.SessionID, sessionID)
	}
	if lease.ExpiresAt.IsZero() || lease.RenewedAt.IsZero() {
		t.Fatalf("lease timestamps should be set: %#v", lease)
	}
}

func assertLoginSessionExpiresAtNearTTL(t *testing.T, expiresAt time.Time, requestStartedAt time.Time, requestFinishedAt time.Time, ttl time.Duration) {
	t.Helper()
	lower := requestStartedAt.Add(ttl).Add(-2 * time.Second)
	upper := requestFinishedAt.Add(ttl).Add(2 * time.Second)
	if expiresAt.Before(lower) || expiresAt.After(upper) {
		t.Fatalf("expiresAt = %s, want within [%s, %s] for TTL %s", expiresAt.Format(time.RFC3339Nano), lower.Format(time.RFC3339Nano), upper.Format(time.RFC3339Nano), ttl)
	}
}

func createWorkspaceKnowledgeBase(t *testing.T, router *gin.Engine, name string) model.KnowledgeBase {
	t.Helper()

	body := bytes.NewBufferString(fmt.Sprintf(`{
		"name": %q,
		"description": "测试知识库包"
	}`, name))
	req := httptest.NewRequest(http.MethodPost, "/api/knowledge-bases", body)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_acme")
	req.Header.Set("Content-Type", "application/json")

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create knowledge base status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}

	var base model.KnowledgeBase
	if err := json.Unmarshal(rec.Body.Bytes(), &base); err != nil {
		t.Fatalf("unmarshal knowledge base response: %v", err)
	}
	return base
}

func sameStringSet(actual []string, expected []string) bool {
	if len(actual) != len(expected) {
		return false
	}
	counts := map[string]int{}
	for _, value := range actual {
		counts[value]++
	}
	for _, value := range expected {
		counts[value]--
		if counts[value] < 0 {
			return false
		}
	}
	return true
}

func hasKnowledgeTask(items []model.KnowledgeProcessingTask, taskType string, status string) bool {
	for _, item := range items {
		if item.TaskType == taskType && item.Status == status {
			return true
		}
	}
	return false
}

func hasKnowledgeTaskWithStatuses(items []model.KnowledgeProcessingTask, taskType string, statuses []string) bool {
	for _, status := range statuses {
		if hasKnowledgeTask(items, taskType, status) {
			return true
		}
	}
	return false
}

func waitForKnowledgeTaskStatus(t *testing.T, router *gin.Engine, assetID string, taskType string, status string) []model.KnowledgeProcessingTask {
	t.Helper()
	var items []model.KnowledgeProcessingTask
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		items = listKnowledgeAssetTasksForTest(t, router, assetID)
		if hasKnowledgeTask(items, taskType, status) {
			return items
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("task %s did not reach %s, last tasks: %#v", taskType, status, items)
	return nil
}

func listKnowledgeAssetTasksForTest(t *testing.T, router *gin.Engine, assetID string) []model.KnowledgeProcessingTask {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/knowledge-assets/"+assetID+"/tasks", nil)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_acme")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list tasks status = %d, want %d, body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var response struct {
		Items []model.KnowledgeProcessingTask `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal task response: %v", err)
	}
	return response.Items
}

func getKnowledgeAssetForTest(t *testing.T, router *gin.Engine, assetID string) model.KnowledgeAsset {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/knowledge-assets/"+assetID, nil)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_acme")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("get asset status = %d, want %d, body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var asset model.KnowledgeAsset
	if err := json.Unmarshal(rec.Body.Bytes(), &asset); err != nil {
		t.Fatalf("unmarshal asset response: %v", err)
	}
	return asset
}

func listKnowledgeAssetChunksForTest(t *testing.T, router *gin.Engine, assetID string) []model.KnowledgeChunk {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, "/api/knowledge-assets/"+assetID+"/chunks", nil)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_acme")
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("list chunks status = %d, want %d, body = %s", rec.Code, http.StatusOK, rec.Body.String())
	}
	var response struct {
		Items []model.KnowledgeChunk `json:"items"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil {
		t.Fatalf("unmarshal chunks response: %v", err)
	}
	return response.Items
}

func knowledgeChunksContain(items []model.KnowledgeChunk, value string) bool {
	for _, item := range items {
		if strings.Contains(item.Content, value) || strings.Contains(item.SearchText, value) {
			return true
		}
	}
	return false
}

func knowledgeChunksSearchTextContain(items []model.KnowledgeChunk, value string) bool {
	for _, item := range items {
		if strings.Contains(item.SearchText, value) {
			return true
		}
	}
	return false
}

func testWorkspaceRouter() *gin.Engine {
	router, _ := testWorkspaceRouterWithHandler()
	return router
}

func testWorkspaceRouterWithHandler() (*gin.Engine, *WorkspaceHandler) {
	gin.SetMode(gin.TestMode)
	handler := NewWorkspaceHandler(nil, ai.NewRuntimeConfig(ai.Config{Provider: ai.ProviderMock}))
	handler.browserLogin = fakeBrowserLoginService{}
	router := testRouterForHandler(handler)
	return router, handler
}

func testRouterForHandler(handler *WorkspaceHandler) *gin.Engine {
	gin.SetMode(gin.TestMode)
	router := gin.New()
	apiGroup := router.Group("/api")
	handler.Register(apiGroup, middleware.AuthWithTokenResolver(handler.ResolveUserSession))
	return router
}

func setWorkspaceHeaders(req *http.Request) {
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", "wks_personal")
}

func setWorkspaceJSONHeaders(req *http.Request) {
	setWorkspaceHeaders(req)
	req.Header.Set("Content-Type", "application/json")
}

func waitForContentGenerationRun(t *testing.T, handler *WorkspaceHandler, runID string, workspaceID string) contentGenerationRunResponse {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		response, found, err := handler.contentGenerationRunSnapshot(context.Background(), runID, workspaceID)
		if err != nil {
			t.Fatalf("load generation run %q: %v", runID, err)
		}
		if !found {
			t.Fatalf("generation run %q was not found", runID)
		}
		if isTerminalContentGenerationRunStatus(response.Status) {
			if response.Status != contentGenerationRunSucceeded {
				t.Fatalf("generation run failed: %#v", response)
			}
			return response
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("generation run %q did not finish", runID)
	return contentGenerationRunResponse{}
}

func contentGenerationEventsFromSSEBody(t *testing.T, body string) []contentGenerationRunEvent {
	t.Helper()
	events := []contentGenerationRunEvent{}
	for _, frame := range strings.Split(body, "\n\n") {
		for _, line := range strings.Split(frame, "\n") {
			if !strings.HasPrefix(line, "data: ") {
				continue
			}
			var event contentGenerationRunEvent
			if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "data: ")), &event); err != nil {
				t.Fatalf("unmarshal SSE event: %v", err)
			}
			events = append(events, event)
		}
	}
	return events
}

type campaignPlanDraftSideEffects struct {
	Topics                 int
	CalendarItems          int
	Contents               int
	Schedules              int
	Jobs                   int
	Generations            int
	TokenUsageEvents       int
	SkillUsageMetrics      int
	MonthlyTokenUsedCents  int
	MonthlyTokenInputUsed  int
	MonthlyTokenOutputUsed int
}

func campaignPlanDraftSideEffectsSnapshot(handler *WorkspaceHandler, userID string) campaignPlanDraftSideEffects {
	handler.mu.RLock()
	defer handler.mu.RUnlock()

	snapshot := campaignPlanDraftSideEffects{
		Topics:            len(handler.campaignTopics),
		CalendarItems:     len(handler.campaignCalendarItems),
		Contents:          len(handler.contents),
		Schedules:         len(handler.schedules),
		Jobs:              len(handler.jobs),
		Generations:       len(handler.generations),
		TokenUsageEvents:  len(handler.tokenUsageEvents),
		SkillUsageMetrics: len(handler.skillUsageMetrics),
	}
	for _, user := range handler.users {
		if user.ID == userID {
			snapshot.MonthlyTokenUsedCents = user.MonthlyTokenUsedCents
			snapshot.MonthlyTokenInputUsed = user.MonthlyTokenInputUsed
			snapshot.MonthlyTokenOutputUsed = user.MonthlyTokenOutputUsed
			break
		}
	}
	return snapshot
}

func createCampaignForTest(t *testing.T, router *gin.Engine, name string) model.Campaign {
	t.Helper()
	body := bytes.NewBufferString(fmt.Sprintf(`{"name": %q}`, name))
	req := httptest.NewRequest(http.MethodPost, "/api/campaigns", body)
	setWorkspaceJSONHeaders(req)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create campaign status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}
	var campaign model.Campaign
	if err := json.Unmarshal(rec.Body.Bytes(), &campaign); err != nil {
		t.Fatalf("unmarshal campaign: %v", err)
	}
	return campaign
}

func createCampaignWithPlanScopeForTest(t *testing.T, router *gin.Engine, name string, channels []string, accountIDs []string, startAt string, endAt string) model.Campaign {
	t.Helper()
	body := bytes.NewBufferString(fmt.Sprintf(`{
		"name": %q,
		"channels": %s,
		"mediaAccountIds": %s,
		"startAt": %q,
		"endAt": %q
	}`, name, mustMarshalJSONForTest(t, channels), mustMarshalJSONForTest(t, accountIDs), startAt, endAt))
	req := httptest.NewRequest(http.MethodPost, "/api/campaigns", body)
	setWorkspaceJSONHeaders(req)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create campaign status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}
	var campaign model.Campaign
	if err := json.Unmarshal(rec.Body.Bytes(), &campaign); err != nil {
		t.Fatalf("unmarshal campaign: %v", err)
	}
	return campaign
}

func createCampaignTopicForTest(t *testing.T, router *gin.Engine, campaignID string, title string) model.CampaignTopic {
	t.Helper()
	body := bytes.NewBufferString(fmt.Sprintf(`{"title": %q}`, title))
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaigns/%s/topics", campaignID), body)
	setWorkspaceJSONHeaders(req)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create campaign topic status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}
	var topic model.CampaignTopic
	if err := json.Unmarshal(rec.Body.Bytes(), &topic); err != nil {
		t.Fatalf("unmarshal campaign topic: %v", err)
	}
	return topic
}

func createCampaignCalendarItemForTest(t *testing.T, router *gin.Engine, campaignID string, body string) model.CampaignCalendarItem {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaigns/%s/calendar-items", campaignID), bytes.NewBufferString(body))
	setWorkspaceJSONHeaders(req)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create campaign calendar item status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}
	var item model.CampaignCalendarItem
	if err := json.Unmarshal(rec.Body.Bytes(), &item); err != nil {
		t.Fatalf("unmarshal campaign calendar item: %v", err)
	}
	return item
}

func addMediaAccountForCampaignPlanTest(handler *WorkspaceHandler, accountID string) {
	handler.mu.Lock()
	defer handler.mu.Unlock()
	handler.accounts = append(handler.accounts, model.MediaAccount{
		ID:          accountID,
		WorkspaceID: "wks_personal",
		PlatformID:  "plt_toutiao",
		Name:        accountID,
		ExternalID:  accountID,
		LoginMethod: "phone",
		Status:      "connected",
	})
}

func addInstalledSkillPackageForCampaignGenerationTest(handler *WorkspaceHandler, packageID string, versionID string) {
	now := time.Now().UTC()
	handler.mu.Lock()
	defer handler.mu.Unlock()
	handler.skillPackages = append(handler.skillPackages, model.SkillPackage{
		ID:                      packageID,
		Name:                    "战役生成结构包",
		Slug:                    packageID,
		Description:             "用于测试战役排期生成技能包使用记录",
		Category:                "campaign",
		SupportedContentFormats: []string{"article", "xiaohongshu_long_article"},
		AuthorName:              "Geopress",
		ListingStatus:           model.SkillPackageStatusPublished,
		LatestVersionID:         versionID,
		PublishedVersionID:      versionID,
		CreatedAt:               now,
		UpdatedAt:               now,
	})
	handler.skillPackageVersions = append(handler.skillPackageVersions, model.SkillPackageVersion{
		ID:               versionID,
		PackageID:        packageID,
		Version:          "1.0.0",
		Status:           model.SkillPackageVersionPublished,
		PromptContract:   "围绕战役目标输出清晰结构。",
		OutputSchema:     "{}",
		QualityRules:     "不得编造未提供的客户案例。",
		QARules:          "检查事实边界。",
		PublishPrepRules: "生成后必须人工审核。",
		PublishedAt:      &now,
		CreatedAt:        now,
		UpdatedAt:        now,
	})
	handler.skillEntitlements = append(handler.skillEntitlements, model.WorkspaceSkillEntitlement{
		ID:          "spe_" + versionID,
		WorkspaceID: "wks_personal",
		PackageID:   packageID,
		VersionID:   versionID,
		Status:      model.WorkspaceSkillEntitlementActive,
		Source:      model.WorkspaceSkillEntitlementTrial,
		Seats:       1,
		Currency:    "USD",
		InstalledAt: now,
		CreatedAt:   now,
		UpdatedAt:   now,
	})
}

func campaignCalendarItemForTest(t *testing.T, handler *WorkspaceHandler, workspaceID, campaignID, itemID string) model.CampaignCalendarItem {
	t.Helper()
	handler.mu.RLock()
	defer handler.mu.RUnlock()
	item, found := handler.campaignCalendarItemByID(workspaceID, campaignID, itemID)
	if !found {
		t.Fatalf("calendar item %s not found", itemID)
	}
	return item
}

func assertCampaignPlanConfirmationSideEffects(t *testing.T, before, after campaignPlanDraftSideEffects, addedTopics, addedCalendarItems int) {
	t.Helper()
	expected := before
	expected.Topics += addedTopics
	expected.CalendarItems += addedCalendarItems
	if after != expected {
		t.Fatalf("unexpected confirmation side effects: before=%#v after=%#v expected=%#v", before, after, expected)
	}
}

func mustMarshalJSONForTest(t *testing.T, value any) string {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatalf("marshal test value: %v", err)
	}
	return string(data)
}

type fakeBrowserLoginService struct {
	startCalls *int
}

func (service fakeBrowserLoginService) Start(_ context.Context, req xiaohongshu.BrowserLoginStartRequest) (xiaohongshu.BrowserLoginStartResult, error) {
	if service.startCalls != nil {
		(*service.startCalls)++
	}
	stateFile := req.StateFile
	if stateFile == "" {
		stateFile = xiaohongshu.BrowserLoginStateFile(req.ProfileDir)
	}
	if stateFile != "" {
		_ = os.MkdirAll(filepath.Dir(stateFile), 0o755)
		state := map[string]any{
			"sessionId":        req.SessionID,
			"loginUrl":         xiaohongshu.DefaultLoginURL,
			"pageUrl":          xiaohongshu.DefaultLoginURL,
			"profileDir":       req.ProfileDir,
			"stateFile":        stateFile,
			"leaseFile":        xiaohongshu.BrowserLoginLeaseFile(req.ProfileDir),
			"qrScreenshotData": "data:image/png;base64,test",
			"startedAt":        time.Now().UTC().Format(time.RFC3339),
			"lastCheckedAt":    time.Now().UTC().Format(time.RFC3339),
			"loggedIn":         false,
		}
		if data, err := json.Marshal(state); err == nil {
			_ = os.WriteFile(stateFile, data, 0o644)
		}
	}
	return xiaohongshu.BrowserLoginStartResult{
		SessionID:        req.SessionID,
		LoginURL:         xiaohongshu.DefaultLoginURL,
		PageURL:          xiaohongshu.DefaultLoginURL,
		QRScreenshotData: "data:image/png;base64,test",
		ProfileDir:       req.ProfileDir,
		StateFile:        stateFile,
		LeaseFile:        xiaohongshu.BrowserLoginLeaseFile(req.ProfileDir),
		StartedAt:        time.Now().UTC(),
		LastCheckedAt:    time.Now().UTC(),
	}, nil
}

func (fakeBrowserLoginService) Complete(_ context.Context, req xiaohongshu.BrowserLoginCompleteRequest) (xiaohongshu.BrowserLoginCompleteResult, error) {
	return xiaohongshu.BrowserLoginCompleteResult{
		SessionID:   req.SessionID,
		PageURL:     xiaohongshu.DefaultLoginURL,
		ProfileDir:  req.ProfileDir,
		LoggedIn:    true,
		CompletedAt: time.Now().UTC(),
	}, nil
}

type fakeInteractiveLoginService struct {
	startCalls *int
}

func (fakeInteractiveLoginService) LoginURLValue() string {
	return "https://mp.sohu.com/mpfe/v4/login"
}

func (service fakeInteractiveLoginService) Start(_ context.Context, req browserplatform.InteractiveLoginStartRequest) (browserplatform.InteractiveLoginState, error) {
	if service.startCalls != nil {
		(*service.startCalls)++
	}
	return browserplatform.InteractiveLoginState{
		SessionID:      req.SessionID,
		Platform:       platformTypeSohu,
		LoginURL:       "https://mp.sohu.com/mpfe/v4/login",
		PageURL:        "https://mp.sohu.com/mpfe/v4/login",
		ProfileDir:     req.ProfileDir,
		StateFile:      req.StateFile,
		CommandFile:    req.CommandFile,
		LeaseFile:      req.LeaseFile,
		Status:         "phone_required",
		Message:        "请输入搜狐号绑定手机号",
		AllowedActions: []string{"submit_phone"},
		Warnings:       []string{},
		StartedAt:      time.Now().UTC().Format(time.RFC3339),
		LastCheckedAt:  time.Now().UTC().Format(time.RFC3339),
	}, nil
}

func (fakeInteractiveLoginService) State(_ context.Context, sessionID string, profileDir string, stateFile string, commandFile string) (browserplatform.InteractiveLoginState, bool, error) {
	return browserplatform.InteractiveLoginState{
		SessionID:      sessionID,
		Platform:       platformTypeSohu,
		LoginURL:       "https://mp.sohu.com/mpfe/v4/login",
		PageURL:        "https://mp.sohu.com/mpfe/v4/login",
		ProfileDir:     profileDir,
		StateFile:      stateFile,
		CommandFile:    commandFile,
		LeaseFile:      browserplatform.BrowserLoginLeaseFile(profileDir),
		Status:         "phone_required",
		Message:        "请输入搜狐号绑定手机号",
		AllowedActions: []string{"submit_phone"},
		Warnings:       []string{},
		LastCheckedAt:  time.Now().UTC().Format(time.RFC3339),
	}, true, nil
}

func (fakeInteractiveLoginService) Action(_ context.Context, profileDir string, stateFile string, commandFile string, req browserplatform.InteractiveLoginActionRequest) (browserplatform.InteractiveLoginState, bool, error) {
	return browserplatform.InteractiveLoginState{
		SessionID:             req.SessionID,
		Platform:              platformTypeSohu,
		LoginURL:              "https://mp.sohu.com/mpfe/v4/login",
		PageURL:               "https://mp.sohu.com/mpfe/v4/login",
		ProfileDir:            profileDir,
		StateFile:             stateFile,
		CommandFile:           commandFile,
		LeaseFile:             browserplatform.BrowserLoginLeaseFile(profileDir),
		Status:                "captcha_required",
		Message:               "请输入图形验证码",
		CaptchaScreenshotData: "data:image/png;base64,test",
		AllowedActions:        []string{"submit_captcha", "refresh_captcha"},
		Warnings:              []string{},
		LastCheckedAt:         time.Now().UTC().Format(time.RFC3339),
		LastCommandID:         req.Action,
	}, true, nil
}

type fakeConnectedInteractiveLoginService struct {
	fakeInteractiveLoginService
}

func (fakeConnectedInteractiveLoginService) State(_ context.Context, sessionID string, profileDir string, stateFile string, commandFile string) (browserplatform.InteractiveLoginState, bool, error) {
	return browserplatform.InteractiveLoginState{
		SessionID:      sessionID,
		Platform:       platformTypeSohu,
		LoginURL:       "https://mp.sohu.com/mpfe/v4/login",
		PageURL:        "https://mp.sohu.com/mpfe/v4/login",
		ProfileDir:     profileDir,
		StateFile:      stateFile,
		CommandFile:    commandFile,
		LeaseFile:      browserplatform.BrowserLoginLeaseFile(profileDir),
		Status:         "connected",
		Message:        "搜狐号账号已成功连接",
		LoggedIn:       true,
		AllowedActions: []string{},
		Warnings:       []string{},
		LastCheckedAt:  time.Now().UTC().Format(time.RFC3339),
		CompletedAt:    time.Now().UTC().Format(time.RFC3339),
	}, true, nil
}
