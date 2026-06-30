package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"

	"geopress/backend/internal/model"
)

func TestMockCampaignPlanDraftIsDeterministicAndBounded(t *testing.T) {
	req := testCampaignPlanDraftRequest()
	provider := NewMockProvider()

	first, err := provider.DraftCampaignPlan(context.Background(), req)
	if err != nil {
		t.Fatalf("first draft failed: %v", err)
	}
	second, err := provider.DraftCampaignPlan(context.Background(), req)
	if err != nil {
		t.Fatalf("second draft failed: %v", err)
	}
	if !reflect.DeepEqual(first.DraftTopics, second.DraftTopics) || !reflect.DeepEqual(first.DraftCalendarItems, second.DraftCalendarItems) || !reflect.DeepEqual(first.Warnings, second.Warnings) {
		t.Fatalf("mock output is not deterministic:\nfirst=%#v\nsecond=%#v", first, second)
	}
	if len(first.DraftTopics) == 0 || len(first.DraftCalendarItems) == 0 {
		t.Fatalf("expected non-empty rows: %#v", first)
	}
	if len(first.DraftTopics) > MaxCampaignPlanDraftTopics || len(first.DraftCalendarItems) > MaxCampaignPlanDraftCalendarItems {
		t.Fatalf("mock row count exceeds bounds: topics=%d calendar=%d", len(first.DraftTopics), len(first.DraftCalendarItems))
	}
	for _, topic := range first.DraftTopics {
		if topic.ContentType != "article" && topic.ContentType != "short_video" {
			t.Fatalf("topic used unsupported content type: %#v", topic)
		}
	}
	for _, item := range first.DraftCalendarItems {
		if item.MediaAccountID != "acc_1" && item.MediaAccountID != "acc_2" {
			t.Fatalf("calendar item used unsupported account: %#v", item)
		}
		if item.Channel != "xiaohongshu" && item.Channel != "sohu" {
			t.Fatalf("calendar item used unsupported channel: %#v", item)
		}
		if item.ContentType != "article" && item.ContentType != "short_video" {
			t.Fatalf("calendar item used unsupported content type: %#v", item)
		}
		if item.PublishWindowStartAt == nil || item.PublishWindowEndAt == nil {
			t.Fatalf("expected planned row windows inside supplied window: %#v", item)
		}
		if item.PublishWindowStartAt.Before(*req.PlanningWindow.StartAt) || item.PublishWindowEndAt.After(*req.PlanningWindow.EndAt) {
			t.Fatalf("calendar window escaped planning window: %#v", item)
		}
	}
	if first.Provider != ProviderMock || first.Model == "" || first.PromptVersion != CampaignPlanDraftPromptVersion || first.Prompt.User == "" || len(first.RawOutput) == 0 || first.TokenUsage.TotalTokens == 0 {
		t.Fatalf("provider diagnostics not populated: %#v", first)
	}
}

func TestMockCampaignPlanDraftAllowsEmptyAccountScopeAndNoPlanningWindow(t *testing.T) {
	req := testCampaignPlanDraftRequest()
	req.AccountScope = model.CampaignAccountScope{}
	req.Channels = nil
	req.PlanningWindow = model.CampaignPublishWindowIntent{}
	provider := NewMockProvider()

	result, err := provider.DraftCampaignPlan(context.Background(), req)
	if err != nil {
		t.Fatalf("draft failed: %v", err)
	}
	if len(result.Warnings) < 2 {
		t.Fatalf("expected account/channel warnings, got %#v", result.Warnings)
	}
	for _, item := range result.DraftCalendarItems {
		if item.MediaAccountID != "" || item.Channel != "" {
			t.Fatalf("empty scope should not invent account/channel: %#v", item)
		}
		if item.PublishWindowStartAt != nil || item.PublishWindowEndAt != nil {
			t.Fatalf("absent planning window should leave row windows nil: %#v", item)
		}
	}
}

func TestValidateCampaignPlanDraftResultRejectsMalformedRows(t *testing.T) {
	base := validCampaignPlanDraftResult()
	scope := CampaignPlanDraftValidationScope{
		AccountScope:   model.CampaignAccountScope{MediaAccountIDs: []string{"acc_1"}, Channels: []string{"xiaohongshu"}},
		Channels:       []string{"xiaohongshu"},
		ContentTypes:   []string{"article"},
		PlanningWindow: testPlanningWindow(),
	}

	cases := []struct {
		name   string
		mutate func(*CampaignPlanDraftResult)
		scope  *CampaignPlanDraftValidationScope
	}{
		{"invalid topic status", func(result *CampaignPlanDraftResult) { result.DraftTopics[0].Status = model.CampaignTopicDrafted }, nil},
		{"invalid calendar status", func(result *CampaignPlanDraftResult) {
			result.DraftCalendarItems[0].Status = model.CampaignCalendarReview
		}, nil},
		{"duplicate topic client ids", func(result *CampaignPlanDraftResult) {
			result.DraftTopics = append(result.DraftTopics, result.DraftTopics[0])
		}, nil},
		{"empty calendar client id", func(result *CampaignPlanDraftResult) { result.DraftCalendarItems[0].ClientID = "" }, nil},
		{"missing topic reference", func(result *CampaignPlanDraftResult) { result.DraftCalendarItems[0].TopicClientID = "missing" }, nil},
		{"disallowed account", func(result *CampaignPlanDraftResult) { result.DraftCalendarItems[0].MediaAccountID = "acc_other" }, nil},
		{"disallowed channel", func(result *CampaignPlanDraftResult) { result.DraftCalendarItems[0].Channel = "netease" }, nil},
		{"disallowed content type", func(result *CampaignPlanDraftResult) { result.DraftCalendarItems[0].ContentType = "image_text" }, nil},
		{"invalid row window", func(result *CampaignPlanDraftResult) {
			start := parseTime(t, "2026-07-03T10:00:00Z")
			end := parseTime(t, "2026-07-03T09:00:00Z")
			result.DraftCalendarItems[0].PublishWindowStartAt = &start
			result.DraftCalendarItems[0].PublishWindowEndAt = &end
		}, nil},
		{"out of planning window", func(result *CampaignPlanDraftResult) {
			start := parseTime(t, "2026-08-03T10:00:00Z")
			end := parseTime(t, "2026-08-03T12:00:00Z")
			result.DraftCalendarItems[0].PublishWindowStartAt = &start
			result.DraftCalendarItems[0].PublishWindowEndAt = &end
		}, nil},
		{"invented window without request window", func(result *CampaignPlanDraftResult) {}, &CampaignPlanDraftValidationScope{
			AccountScope: model.CampaignAccountScope{MediaAccountIDs: []string{"acc_1"}, Channels: []string{"xiaohongshu"}},
			Channels:     []string{"xiaohongshu"},
			ContentTypes: []string{"article"},
		}},
		{"too many topics", func(result *CampaignPlanDraftResult) {
			for len(result.DraftTopics) <= MaxCampaignPlanDraftTopics {
				next := result.DraftTopics[0]
				next.ClientID = next.ClientID + "_x"
				result.DraftTopics = append(result.DraftTopics, next)
			}
		}, nil},
		{"too many calendar rows", func(result *CampaignPlanDraftResult) {
			for len(result.DraftCalendarItems) <= MaxCampaignPlanDraftCalendarItems {
				next := result.DraftCalendarItems[0]
				next.ClientID = next.ClientID + "_x"
				result.DraftCalendarItems = append(result.DraftCalendarItems, next)
			}
		}, nil},
		{"empty topics", func(result *CampaignPlanDraftResult) { result.DraftTopics = nil }, nil},
		{"empty calendar", func(result *CampaignPlanDraftResult) { result.DraftCalendarItems = nil }, nil},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			result := cloneCampaignPlanDraftResult(base)
			tc.mutate(&result)
			validationScope := scope
			if tc.scope != nil {
				validationScope = *tc.scope
			}
			if _, err := ValidateCampaignPlanDraftResult(result, validationScope); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestOpenAICampaignPlanDraftUsesResponsesStrictJSON(t *testing.T) {
	var captured map[string]any
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/responses" {
			t.Fatalf("path = %s, want /responses", r.URL.Path)
		}
		if err := json.NewDecoder(r.Body).Decode(&captured); err != nil {
			t.Fatalf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"model": "gpt-test-campaign",
			"output_text": "{\"draftTopics\":[{\"clientId\":\"topic_1\",\"title\":\"夏季服务升级\",\"brief\":\"brief\",\"contentType\":\"article\",\"targetAudience\":\"独立顾问\",\"funnelStage\":\"awareness\",\"keywords\":[\"夏季服务升级\"],\"status\":\"idea\",\"metadata\":{}}],\"draftCalendarItems\":[{\"clientId\":\"calendar_1\",\"topicClientId\":\"topic_1\",\"title\":\"夏季服务升级\",\"brief\":\"brief\",\"contentType\":\"article\",\"channel\":\"xiaohongshu\",\"mediaAccountId\":\"acc_1\",\"publishWindowStartAt\":\"2026-07-03T10:00:00Z\",\"publishWindowEndAt\":\"2026-07-03T12:00:00Z\",\"status\":\"planned\",\"approvalRequired\":true,\"approvalStatus\":\"pending\",\"metadata\":{}}],\"warnings\":[]}",
			"usage": {"input_tokens": 11, "output_tokens": 22, "total_tokens": 33}
		}`))
	}))
	defer server.Close()

	provider := NewOpenAIProvider(Config{
		Provider:       ProviderOpenAI,
		OpenAIAPIKey:   "test-key",
		OpenAIBaseURL:  server.URL,
		OpenAIModel:    "gpt-test",
		RequestTimeout: 5,
	})
	result, err := provider.DraftCampaignPlan(context.Background(), testCampaignPlanDraftRequest())
	if err != nil {
		t.Fatalf("draft failed: %v", err)
	}
	if captured["store"] != false || captured["model"] != "gpt-test" {
		t.Fatalf("unexpected request payload: %#v", captured)
	}
	textPayload, ok := captured["text"].(map[string]any)
	if !ok {
		t.Fatalf("text payload missing: %#v", captured)
	}
	format, ok := textPayload["format"].(map[string]any)
	if !ok || format["type"] != "json_schema" || format["name"] != "geopress_campaign_plan_draft" || format["strict"] != true {
		t.Fatalf("strict JSON schema format missing: %#v", textPayload)
	}
	if result.Provider != ProviderOpenAI || result.Model != "gpt-test-campaign" || result.TokenUsage.TotalTokens != 33 || result.PromptVersion != CampaignPlanDraftPromptVersion || len(result.RawOutput) == 0 {
		t.Fatalf("unexpected provider diagnostics: %#v", result)
	}
	if len(result.DraftTopics) != 1 || len(result.DraftCalendarItems) != 1 {
		t.Fatalf("unexpected rows: %#v", result)
	}
}

func TestOpenAICampaignPlanDraftRejectsMalformedOutputAndMissingKey(t *testing.T) {
	missingKeyProvider := NewOpenAIProvider(Config{Provider: ProviderOpenAI, OpenAIBaseURL: "http://example.invalid"})
	if _, err := missingKeyProvider.DraftCampaignPlan(context.Background(), testCampaignPlanDraftRequest()); err == nil {
		t.Fatal("expected missing API key error")
	}

	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"model":"gpt-test","output_text":"{\"draftTopics\":[],\"draftCalendarItems\":[],\"warnings\":[]}","usage":{}}`))
	}))
	defer server.Close()

	provider := NewOpenAIProvider(Config{
		Provider:       ProviderOpenAI,
		OpenAIAPIKey:   "test-key",
		OpenAIBaseURL:  server.URL,
		OpenAIModel:    "gpt-test",
		RequestTimeout: 5,
	})
	if _, err := provider.DraftCampaignPlan(context.Background(), testCampaignPlanDraftRequest()); err == nil {
		t.Fatal("expected malformed provider output error")
	}
}

func testCampaignPlanDraftRequest() CampaignPlanDraftRequest {
	window := testPlanningWindow()
	return CampaignPlanDraftRequest{
		WorkspaceID: "wks_personal",
		UserID:      "usr_demo",
		Workspace: WorkspaceContext{
			Name:     "Personal Workspace",
			Type:     model.WorkspacePersonal,
			Industry: "咨询",
			Language: "zh-CN",
			Tone:     "专业",
		},
		CampaignID:      "cmp_1",
		CampaignName:    "夏季战役",
		CampaignGoal:    "收集线索",
		CampaignStatus:  model.CampaignPlanned,
		Theme:           "夏季服务升级",
		Constraints:     []string{"不能承诺收益"},
		TargetAudiences: []string{"独立顾问", "小微企业主"},
		Products:        []string{"咨询服务", "诊断服务"},
		Channels:        []string{"xiaohongshu", "sohu"},
		ContentTypes:    []string{"article", "short_video"},
		SuccessMetrics:  []string{"lead_count"},
		AccountScope: model.CampaignAccountScope{
			MediaAccountIDs: []string{"acc_1", "acc_2"},
			Channels:        []string{"xiaohongshu", "sohu"},
		},
		PlanningWindow: window,
		Attribution: model.CampaignAttributionMetadata{
			Source:     "operator",
			EntryPoint: "test",
			RequestID:  "req_1",
		},
		Metadata: map[string]any{"requestKind": "test"},
	}
}

func testPlanningWindow() model.CampaignPublishWindowIntent {
	start := parseTime(nil, "2026-07-01T00:00:00Z")
	end := parseTime(nil, "2026-07-15T00:00:00Z")
	return model.CampaignPublishWindowIntent{StartAt: &start, EndAt: &end}
}

func validCampaignPlanDraftResult() CampaignPlanDraftResult {
	start := parseTime(nil, "2026-07-03T10:00:00Z")
	end := parseTime(nil, "2026-07-03T12:00:00Z")
	return CampaignPlanDraftResult{
		DraftTopics: []CampaignPlanDraftTopic{
			{
				ClientID:       "topic_1",
				Title:          "夏季服务升级",
				Brief:          "brief",
				ContentType:    "article",
				TargetAudience: "独立顾问",
				FunnelStage:    "awareness",
				Keywords:       []string{"夏季服务升级"},
				Status:         model.CampaignTopicIdea,
				Metadata:       map[string]any{},
			},
		},
		DraftCalendarItems: []CampaignPlanDraftCalendarItem{
			{
				ClientID:             "calendar_1",
				TopicClientID:        "topic_1",
				Title:                "夏季服务升级",
				Brief:                "brief",
				ContentType:          "article",
				Channel:              "xiaohongshu",
				MediaAccountID:       "acc_1",
				PublishWindowStartAt: &start,
				PublishWindowEndAt:   &end,
				Status:               model.CampaignCalendarPlanned,
				ApprovalRequired:     true,
				ApprovalStatus:       "pending",
				Metadata:             map[string]any{},
			},
		},
		Warnings:      []string{},
		Provider:      ProviderMock,
		Model:         "mock",
		PromptVersion: CampaignPlanDraftPromptVersion,
	}
}

func cloneCampaignPlanDraftResult(value CampaignPlanDraftResult) CampaignPlanDraftResult {
	data, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	var cloned CampaignPlanDraftResult
	if err := json.Unmarshal(data, &cloned); err != nil {
		panic(err)
	}
	return cloned
}

func parseTime(t *testing.T, value string) time.Time {
	if t != nil {
		t.Helper()
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		if t != nil {
			t.Fatalf("parse time: %v", err)
		}
		panic(err)
	}
	return parsed
}
