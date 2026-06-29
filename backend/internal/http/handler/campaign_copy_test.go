package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"geopress/backend/internal/model"

	"github.com/gin-gonic/gin"
)

type campaignCopySideEffects struct {
	Campaigns         int
	Topics            int
	CalendarItems     int
	Contents          int
	Schedules         int
	Jobs              int
	Generations       int
	TokenUsageEvents  int
	SkillUsageMetrics int
	CampaignMetrics   int
	CampaignRollups   int
}

func TestCampaignCopyCreatesSafeDraftWithoutExecutionState(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	source := seedCampaignCopySource(t, handler)
	before := campaignCopySideEffectsSnapshot(handler)

	rec := postCampaignCopy(t, router, source.ID, `{"metadata":{"report":{"unsafe":true},"safeLabel":"reuse"},"attribution":{"operatorNotes":"copy for next month"}}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}
	var response model.CampaignCopyResponse
	decodeCampaignCopyResponse(t, rec, &response)

	if response.SourceCampaignID != source.ID || response.Campaign.ID == source.ID || response.Campaign.WorkspaceID != source.WorkspaceID {
		t.Fatalf("unexpected copied campaign: %#v", response.Campaign)
	}
	if response.Campaign.Status != model.CampaignDraft || response.Campaign.StartAt != nil || response.Campaign.EndAt != nil {
		t.Fatalf("campaign should be a safe draft with cleared window: %#v", response.Campaign)
	}
	if response.Topics == nil || response.CalendarItems == nil || response.TopicIDBySourceID == nil || response.CalendarItemIDBySourceID == nil || response.Warnings == nil {
		t.Fatalf("response collections must be non-null: %#v", response)
	}
	if response.CopiedTopicCount != 2 || response.CopiedCalendarItemCount != 2 {
		t.Fatalf("unexpected copy counts: %#v", response)
	}
	if _, leaked := response.Metadata["report"]; leaked {
		t.Fatalf("response metadata leaked report state: %#v", response.Metadata)
	}
	if _, ok := response.Metadata["safeLabel"]; !ok {
		t.Fatalf("response metadata should keep safe request keys: %#v", response.Metadata)
	}
	assertCopyMetadata(t, response.Campaign.Metadata, "sourceCampaignId", source.ID)

	for _, topic := range response.Topics {
		if topic.ID == "" || topic.CampaignID != response.Campaign.ID || topic.ContentID != "" {
			t.Fatalf("topic retained execution state: %#v", topic)
		}
		if topic.Status != model.CampaignTopicIdea && topic.Status != model.CampaignTopicPlanned {
			t.Fatalf("topic status not safe: %#v", topic)
		}
		assertNoExecutionMetadata(t, topic.Metadata)
		assertCopyMetadata(t, topic.Metadata, "executionStateCopied", false)
	}
	for _, item := range response.CalendarItems {
		if item.ID == "" || item.CampaignID != response.Campaign.ID {
			t.Fatalf("calendar item not copied into new campaign: %#v", item)
		}
		if item.ContentID != "" || item.PublishScheduleID != "" || item.PublishJobID != "" || item.AssignedUserID != "" {
			t.Fatalf("calendar item retained execution links: %#v", item)
		}
		if item.Status != model.CampaignCalendarPlanned || item.PublishWindowStartAt != nil || item.PublishWindowEndAt != nil {
			t.Fatalf("calendar item not reset to safe planning state: %#v", item)
		}
		if item.ApprovalRequired && item.ApprovalStatus != "pending" {
			t.Fatalf("approval should reset to pending: %#v", item)
		}
		if strings.HasPrefix(item.TopicID, "ct_src") {
			t.Fatalf("calendar item still points to source topic: %#v", item)
		}
		assertNoExecutionMetadata(t, item.Metadata)
		assertCopyMetadata(t, item.Metadata, "executionStateCopied", false)
	}

	after := campaignCopySideEffectsSnapshot(handler)
	assertCampaignCopySideEffects(t, before, after, 1, response.CopiedTopicCount, response.CopiedCalendarItemCount)

	reportReq := httptest.NewRequest(http.MethodGet, fmt.Sprintf("/api/campaigns/%s/report-summary", response.Campaign.ID), nil)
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
	if summary.ContentCount != 0 || summary.PublishJobCount != 0 || summary.ScheduledItemCount != 0 {
		t.Fatalf("copied campaign report should start without execution state: %#v", summary)
	}
}

func TestCampaignCopyRejectsInvalidInputsWithoutSideEffects(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	source := seedCampaignCopySource(t, handler)
	cases := []struct {
		name       string
		workspace  string
		campaignID string
		body       string
		want       int
	}{
		{name: "unknown source", workspace: "wks_personal", campaignID: "cmp_missing", body: `{}`, want: http.StatusNotFound},
		{name: "cross workspace source", workspace: "wks_acme", campaignID: source.ID, body: `{}`, want: http.StatusNotFound},
		{name: "blank name", workspace: "wks_personal", campaignID: source.ID, body: `{"name":"   "}`, want: http.StatusBadRequest},
		{name: "invalid status", workspace: "wks_personal", campaignID: source.ID, body: `{"status":"active"}`, want: http.StatusBadRequest},
		{name: "invalid approval strategy", workspace: "wks_personal", campaignID: source.ID, body: `{"approvalStrategy":"keep_approved"}`, want: http.StatusBadRequest},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			before := campaignCopySideEffectsSnapshot(handler)
			req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaigns/%s/copies", tc.campaignID), bytes.NewBufferString(tc.body))
			req.Header.Set("Authorization", "Bearer demo-token")
			req.Header.Set("X-Workspace-ID", tc.workspace)
			req.Header.Set("Content-Type", "application/json")
			rec := httptest.NewRecorder()
			router.ServeHTTP(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("status = %d, want %d, body = %s", rec.Code, tc.want, rec.Body.String())
			}
			after := campaignCopySideEffectsSnapshot(handler)
			if after != before {
				t.Fatalf("rejected copy mutated state: before=%#v after=%#v", before, after)
			}
		})
	}
}

func TestCampaignCopySanitizesNestedExecutionMetadata(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	source := seedCampaignCopySource(t, handler)

	rec := postCampaignCopy(t, router, source.ID, `{
		"metadata": {
			"safe": {
				"label": "keep",
				"nested": {
					"audience": "founders",
					"report": {"unsafe": true},
					"publishLink": "https://example.invalid/published",
					"contentId": "cnt_unsafe",
					"scheduleId": "sch_unsafe",
					"jobId": "job_unsafe",
					"generationId": "gen_unsafe",
					"metrics": {"views": 100}
				},
				"items": [
					{"name": "safe item", "report": {"unsafe": true}, "contentId": "cnt_nested"},
					{"safeNested": {"value": "keep this"}, "publishLink": "unsafe", "jobId": "job_nested"}
				]
			}
		}
	}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}
	var response model.CampaignCopyResponse
	decodeCampaignCopyResponse(t, rec, &response)

	for label, metadata := range map[string]map[string]any{
		"response": response.Metadata,
		"campaign": response.Campaign.Metadata,
	} {
		assertMetadataJSONOmits(t, label, metadata, []string{"report", "publishLink", "contentId", "scheduleId", "jobId", "generationId", "metrics", "cnt_unsafe", "sch_unsafe", "job_unsafe", "gen_unsafe"})
		safe, ok := metadata["safe"].(map[string]any)
		if !ok {
			t.Fatalf("%s metadata lost safe object: %#v", label, metadata)
		}
		if safe["label"] != "keep" {
			t.Fatalf("%s metadata lost safe primitive: %#v", label, safe)
		}
		nested, ok := safe["nested"].(map[string]any)
		if !ok || nested["audience"] != "founders" {
			t.Fatalf("%s metadata lost safe nested map: %#v", label, safe)
		}
		items, ok := safe["items"].([]any)
		if !ok || len(items) != 2 {
			t.Fatalf("%s metadata lost safe nested slice: %#v", label, safe)
		}
	}
}

func TestCampaignCopySkipsCanceledOrSkippedRowsByDefault(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	source := seedCampaignCopySource(t, handler)

	rec := postCampaignCopy(t, router, source.ID, `{}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}
	var response model.CampaignCopyResponse
	decodeCampaignCopyResponse(t, rec, &response)
	if response.SkippedCalendarItemCount != 2 || response.CopiedCalendarItemCount != 2 {
		t.Fatalf("unexpected skipped/copied calendar count: %#v", response)
	}
	if !containsWarning(response.Warnings, "calendar_item_skipped") {
		t.Fatalf("expected skipped row warning: %#v", response.Warnings)
	}
	for _, item := range response.CalendarItems {
		if item.Status != model.CampaignCalendarPlanned {
			t.Fatalf("copied item should be planned: %#v", item)
		}
	}

	includeRec := postCampaignCopy(t, router, source.ID, `{"includeCanceledOrSkippedItems":true}`)
	if includeRec.Code != http.StatusCreated {
		t.Fatalf("include status = %d, want %d, body = %s", includeRec.Code, http.StatusCreated, includeRec.Body.String())
	}
	var includeResponse model.CampaignCopyResponse
	decodeCampaignCopyResponse(t, includeRec, &includeResponse)
	if includeResponse.SkippedCalendarItemCount != 0 || includeResponse.CopiedCalendarItemCount != 4 {
		t.Fatalf("include should copy all rows safely: %#v", includeResponse)
	}
}

func TestCampaignCopyPreservesAndRemapsStructureSafely(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	source := seedCampaignCopySource(t, handler)

	rec := postCampaignCopy(t, router, source.ID, `{}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}
	var response model.CampaignCopyResponse
	decodeCampaignCopyResponse(t, rec, &response)

	firstID := response.CalendarItemIDBySourceID["cci_src_1"]
	secondID := response.CalendarItemIDBySourceID["cci_src_2"]
	if firstID == "" || secondID == "" || firstID == "cci_src_1" || secondID == "cci_src_2" {
		t.Fatalf("calendar ID map not populated safely: %#v", response.CalendarItemIDBySourceID)
	}
	second := findCopiedCalendarItem(t, response.CalendarItems, secondID)
	if len(second.DependencyItemIDs) != 1 || second.DependencyItemIDs[0] != firstID {
		t.Fatalf("same-copy dependency not remapped: %#v", second.DependencyItemIDs)
	}
	if containsString(second.DependencyItemIDs, "cci_src_skipped") || containsString(second.DependencyItemIDs, "cci_src_missing") {
		t.Fatalf("dependency IDs leaked source rows: %#v", second.DependencyItemIDs)
	}
	if !containsWarning(response.Warnings, "calendar_item_dependency_dropped") {
		t.Fatalf("expected dropped dependency warning: %#v", response.Warnings)
	}
	for _, item := range response.CalendarItems {
		if item.TopicID != "" && !strings.HasPrefix(item.TopicID, "ct_") {
			t.Fatalf("unexpected topic ID: %#v", item)
		}
		if item.TopicID == "ct_src_1" || item.TopicID == "ct_src_2" {
			t.Fatalf("calendar item points at source topic: %#v", item)
		}
	}
}

func TestCampaignCopySupportsShellOnlyWhenSourceHasNoRows(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	source := seedCampaignCopyShellSource(handler)
	before := campaignCopySideEffectsSnapshot(handler)

	rec := postCampaignCopy(t, router, source.ID, `{"copyTopics":true,"copyCalendarItems":true}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}
	var response model.CampaignCopyResponse
	decodeCampaignCopyResponse(t, rec, &response)
	if response.Topics == nil || response.CalendarItems == nil || response.TopicIDBySourceID == nil || response.CalendarItemIDBySourceID == nil {
		t.Fatalf("empty response collections must be non-null: %#v", response)
	}
	if len(response.Topics) != 0 || len(response.CalendarItems) != 0 {
		t.Fatalf("shell copy should not create rows: %#v", response)
	}
	after := campaignCopySideEffectsSnapshot(handler)
	assertCampaignCopySideEffects(t, before, after, 1, 0, 0)
}

func TestCampaignCopyFiltersInvalidAccountsWithWarnings(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	source := seedCampaignCopySource(t, handler)

	rec := postCampaignCopy(t, router, source.ID, `{}`)
	if rec.Code != http.StatusCreated {
		t.Fatalf("status = %d, want %d, body = %s", rec.Code, http.StatusCreated, rec.Body.String())
	}
	var response model.CampaignCopyResponse
	decodeCampaignCopyResponse(t, rec, &response)
	if len(response.Campaign.MediaAccountIDs) != 1 || response.Campaign.MediaAccountIDs[0] != "acc_xhs_personal" {
		t.Fatalf("campaign account scope should keep only valid same-workspace accounts: %#v", response.Campaign.MediaAccountIDs)
	}
	if !containsWarning(response.Warnings, "campaign_account_cleared") || !containsWarning(response.Warnings, "calendar_item_account_cleared") {
		t.Fatalf("expected account cleanup warnings: %#v", response.Warnings)
	}

	clearRec := postCampaignCopy(t, router, source.ID, `{"copyAccountScope":false}`)
	if clearRec.Code != http.StatusCreated {
		t.Fatalf("clear status = %d, want %d, body = %s", clearRec.Code, http.StatusCreated, clearRec.Body.String())
	}
	var clearResponse model.CampaignCopyResponse
	decodeCampaignCopyResponse(t, clearRec, &clearResponse)
	if len(clearResponse.Campaign.MediaAccountIDs) != 0 {
		t.Fatalf("campaign account scope should be cleared: %#v", clearResponse.Campaign.MediaAccountIDs)
	}
	for _, item := range clearResponse.CalendarItems {
		if item.MediaAccountID != "" {
			t.Fatalf("calendar account should be cleared: %#v", item)
		}
	}
}

func seedCampaignCopySource(t *testing.T, handler *WorkspaceHandler) model.Campaign {
	t.Helper()
	now := time.Date(2026, 8, 1, 10, 0, 0, 0, time.UTC)
	start := now.Add(24 * time.Hour)
	end := now.Add(14 * 24 * time.Hour)
	source := model.Campaign{
		ID:              "cmp_copy_source",
		WorkspaceID:     "wks_personal",
		Name:            "源战役",
		Description:     "旧描述",
		Status:          model.CampaignCompleted,
		Goal:            "复用结构",
		Products:        []string{"产品A"},
		TargetAudiences: []string{"创业者"},
		Channels:        []string{"xiaohongshu"},
		MediaAccountIDs: []string{"acc_xhs_personal", "acc_missing", "acc_xhs_acme"},
		StartAt:         &start,
		EndAt:           &end,
		BudgetCents:     1200,
		Currency:        "CNY",
		ContentQuota:    8,
		ApprovalPolicy:  "manual",
		SuccessMetrics:  []string{"views"},
		Metadata:        map[string]any{"generation": "unsafe", "report": map[string]any{"done": true}},
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	topics := []model.CampaignTopic{
		{ID: "ct_src_1", WorkspaceID: "wks_personal", CampaignID: source.ID, Title: "保留选题", ContentType: "article", Status: model.CampaignTopicPublished, ContentID: "cnt_2001", Metadata: map[string]any{"publish": "leak"}, CreatedAt: now, UpdatedAt: now},
		{ID: "ct_src_2", WorkspaceID: "wks_personal", CampaignID: source.ID, Title: "规划选题", ContentType: "article", Status: model.CampaignTopicPlanned, Metadata: map[string]any{"metrics": "leak"}, CreatedAt: now, UpdatedAt: now},
		{ID: "ct_src_canceled", WorkspaceID: "wks_personal", CampaignID: source.ID, Title: "取消选题", ContentType: "article", Status: model.CampaignTopicCanceled, Metadata: map[string]any{"report": "leak"}, CreatedAt: now, UpdatedAt: now},
	}
	items := []model.CampaignCalendarItem{
		{ID: "cci_src_1", WorkspaceID: "wks_personal", CampaignID: source.ID, TopicID: "ct_src_1", ContentID: "cnt_2001", PublishScheduleID: "sch_source", PublishJobID: "job_source", MediaAccountID: "acc_xhs_personal", AssignedUserID: "usr_demo", Title: "第一条", ContentType: "article", Channel: "xiaohongshu", PublishWindowStartAt: &start, PublishWindowEndAt: &end, Status: model.CampaignCalendarPublished, ApprovalRequired: true, ApprovalStatus: "approved", Metadata: map[string]any{"publishLink": "unsafe"}, CreatedAt: now, UpdatedAt: now},
		{ID: "cci_src_2", WorkspaceID: "wks_personal", CampaignID: source.ID, TopicID: "ct_src_2", MediaAccountID: "acc_missing", Title: "第二条", ContentType: "article", Channel: "invalid_channel", Status: model.CampaignCalendarReview, DependencyItemIDs: []string{"cci_src_1", "cci_src_skipped", "cci_src_missing"}, ApprovalRequired: true, ApprovalStatus: "approved", Metadata: map[string]any{"metrics": "unsafe"}, CreatedAt: now, UpdatedAt: now},
		{ID: "cci_src_skipped", WorkspaceID: "wks_personal", CampaignID: source.ID, TopicID: "ct_src_2", Title: "跳过条", ContentType: "article", Channel: "xiaohongshu", Status: model.CampaignCalendarSkipped, Metadata: map[string]any{"rollup": "unsafe"}, CreatedAt: now, UpdatedAt: now},
		{ID: "cci_src_canceled", WorkspaceID: "wks_personal", CampaignID: source.ID, TopicID: "ct_src_canceled", Title: "取消条", ContentType: "article", Channel: "xiaohongshu", Status: model.CampaignCalendarCanceled, Metadata: map[string]any{"report": "unsafe"}, CreatedAt: now, UpdatedAt: now},
	}
	handler.mu.Lock()
	defer handler.mu.Unlock()
	handler.campaigns = append(handler.campaigns, source)
	handler.campaignTopics = append(handler.campaignTopics, topics...)
	handler.campaignCalendarItems = append(handler.campaignCalendarItems, items...)
	handler.campaignMetrics = append(handler.campaignMetrics, model.CampaignMetric{ID: "met_copy_source", WorkspaceID: "wks_personal", CampaignID: source.ID})
	handler.campaignRollups = append(handler.campaignRollups, model.CampaignRollup{ID: "roll_copy_source", WorkspaceID: "wks_personal", CampaignID: source.ID})
	return source
}

func seedCampaignCopyShellSource(handler *WorkspaceHandler) model.Campaign {
	now := time.Date(2026, 8, 2, 10, 0, 0, 0, time.UTC)
	source := model.Campaign{ID: "cmp_copy_shell", WorkspaceID: "wks_personal", Name: "空壳战役", Status: model.CampaignArchived, Metadata: map[string]any{}, CreatedAt: now, UpdatedAt: now}
	handler.mu.Lock()
	defer handler.mu.Unlock()
	handler.campaigns = append(handler.campaigns, source)
	return source
}

func postCampaignCopy(t *testing.T, router *gin.Engine, campaignID string, body string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, fmt.Sprintf("/api/campaigns/%s/copies", campaignID), bytes.NewBufferString(body))
	setWorkspaceJSONHeaders(req)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func decodeCampaignCopyResponse(t *testing.T, rec *httptest.ResponseRecorder, response *model.CampaignCopyResponse) {
	t.Helper()
	if err := json.Unmarshal(rec.Body.Bytes(), response); err != nil {
		t.Fatalf("unmarshal campaign copy response: %v", err)
	}
}

func campaignCopySideEffectsSnapshot(handler *WorkspaceHandler) campaignCopySideEffects {
	handler.mu.RLock()
	defer handler.mu.RUnlock()
	return campaignCopySideEffects{
		Campaigns:         len(handler.campaigns),
		Topics:            len(handler.campaignTopics),
		CalendarItems:     len(handler.campaignCalendarItems),
		Contents:          len(handler.contents),
		Schedules:         len(handler.schedules),
		Jobs:              len(handler.jobs),
		Generations:       len(handler.generations),
		TokenUsageEvents:  len(handler.tokenUsageEvents),
		SkillUsageMetrics: len(handler.skillUsageMetrics),
		CampaignMetrics:   len(handler.campaignMetrics),
		CampaignRollups:   len(handler.campaignRollups),
	}
}

func assertCampaignCopySideEffects(t *testing.T, before, after campaignCopySideEffects, addedCampaigns, addedTopics, addedCalendarItems int) {
	t.Helper()
	expected := before
	expected.Campaigns += addedCampaigns
	expected.Topics += addedTopics
	expected.CalendarItems += addedCalendarItems
	if after != expected {
		t.Fatalf("unexpected copy side effects: before=%#v after=%#v expected=%#v", before, after, expected)
	}
}

func assertNoExecutionMetadata(t *testing.T, metadata map[string]any) {
	t.Helper()
	for _, key := range []string{"generation", "publishLink", "aiDraft", "report", "metrics", "rollup", "publish"} {
		if _, ok := metadata[key]; ok {
			t.Fatalf("metadata leaked %s: %#v", key, metadata)
		}
	}
}

func assertMetadataJSONOmits(t *testing.T, label string, metadata map[string]any, blocked []string) {
	t.Helper()
	data, err := json.Marshal(metadata)
	if err != nil {
		t.Fatalf("marshal %s metadata: %v", label, err)
	}
	text := string(data)
	for _, value := range blocked {
		if strings.Contains(text, value) {
			t.Fatalf("%s metadata leaked %q: %s", label, value, text)
		}
	}
}

func assertCopyMetadata(t *testing.T, metadata map[string]any, key string, want any) {
	t.Helper()
	copyMetadata, ok := metadata["copy"].(map[string]any)
	if !ok {
		t.Fatalf("metadata missing copy provenance: %#v", metadata)
	}
	if fmt.Sprint(copyMetadata[key]) != fmt.Sprint(want) {
		t.Fatalf("copy metadata[%s] = %#v, want %#v in %#v", key, copyMetadata[key], want, copyMetadata)
	}
}

func containsWarning(warnings []string, prefix string) bool {
	for _, warning := range warnings {
		if strings.HasPrefix(warning, prefix) || strings.Contains(warning, prefix) {
			return true
		}
	}
	return false
}

func findCopiedCalendarItem(t *testing.T, items []model.CampaignCalendarItem, itemID string) model.CampaignCalendarItem {
	t.Helper()
	for _, item := range items {
		if item.ID == itemID {
			return item
		}
	}
	t.Fatalf("calendar item %s not found in %#v", itemID, items)
	return model.CampaignCalendarItem{}
}
