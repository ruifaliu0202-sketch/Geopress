package ai

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestBuildPromptIncludesOnlySelectedObservationalPerformanceContext(t *testing.T) {
	request := performancePromptTestRequest()
	basePrompt := BuildPrompt(request)
	if strings.Contains(basePrompt.User, "历史表现观察上下文") {
		t.Fatal("default generation prompt must not include performance context")
	}

	request.Performance = performancePromptTestContext(PerformanceInsightDecisionNoEligibleData)
	noDataPrompt := BuildPrompt(request)
	if noDataPrompt.User != basePrompt.User || noDataPrompt.System != basePrompt.System {
		t.Fatal("no eligible performance data must keep the generation prompt unchanged")
	}

	request.Performance = performancePromptTestContext(PerformanceInsightDecisionSelected)
	selectedPrompt := BuildPrompt(request)
	for _, expected := range []string{"历史表现观察上下文 JSON", "非因果", `"freshMeasuredCount":3`, "不能覆盖知识事实、品牌约束、用户指定渠道或发布格式"} {
		if !strings.Contains(selectedPrompt.System+selectedPrompt.User, expected) {
			t.Fatalf("selected prompt missing %q: %s", expected, selectedPrompt.User)
		}
	}
	stagePrompt := BuildGenerationStagePrompt(GenerationStagePlan, request, nil, nil)
	if !strings.Contains(stagePrompt.User, "历史表现观察上下文 JSON") {
		t.Fatal("generation planning stage must receive the same bounded performance context")
	}
}

func TestPerformanceContextUsesDistinctPromptVersion(t *testing.T) {
	provider := NewMockProvider()
	request := performancePromptTestRequest()
	base, err := provider.Generate(context.Background(), request)
	if err != nil {
		t.Fatalf("base generate: %v", err)
	}
	if base.PromptVersion != PromptVersion {
		t.Fatalf("base prompt version = %q", base.PromptVersion)
	}
	request.Performance = performancePromptTestContext(PerformanceInsightDecisionSelected)
	selected, err := provider.Generate(context.Background(), request)
	if err != nil {
		t.Fatalf("selected generate: %v", err)
	}
	if selected.PromptVersion != PerformancePromptVersion {
		t.Fatalf("performance prompt version = %q, want %q", selected.PromptVersion, PerformancePromptVersion)
	}
}

func performancePromptTestRequest() GenerateRequest {
	return GenerateRequest{
		ContentType:     "article",
		Keywords:        []string{"内容增长"},
		Workspace:       WorkspaceContext{Name: "测试工作区", Type: "personal", Language: "zh-CN"},
		Skill:           SelectWritingSkill("article"),
		PublishFormat:   SelectPublishFormat("article"),
		KnowledgeChunks: []KnowledgeChunk{{ID: "chunk_1", Title: "事实", Content: "已确认的知识事实。"}},
	}
}

func performancePromptTestContext(decision string) PerformanceInsightContext {
	context := PerformanceInsightContext{
		Requested: true, Decision: decision, Reason: "test", ContextVersion: PerformanceInsightContextVersion,
		GeneratedAt:           time.Date(2026, time.July, 10, 12, 0, 0, 0, time.UTC),
		Target:                PerformanceInsightTarget{PlatformID: "platform", PublishFormatID: "article", KnowledgeEvidenceIDs: []string{"chunk_1"}},
		SelectedAggregateKeys: []string{}, Signals: []PerformanceInsightSignal{}, Guidance: []string{},
	}
	if decision == PerformanceInsightDecisionSelected {
		context.SelectedAggregateKeys = []string{"platform:platform"}
		context.Signals = []PerformanceInsightSignal{{
			Dimension: "platform", Key: "platform", Label: "测试平台", SampleCount: 3, MeasuredCount: 3,
			FreshMeasuredCount: 3, FreshnessStatus: "fresh", Confidence: "medium", ComparisonEligible: true,
			Metrics:  PerformanceInsightMetrics{AverageViewCount: 100, EngagementPerView: 0.1},
			Evidence: PerformanceInsightEvidence{PublishJobIDs: []string{"job_1"}, MetricIDs: []string{"metric_1"}, ContentVariantIDs: []string{}},
		}}
		context.Guidance = []string{"仅作为观察信号，不代表因果关系。"}
	}
	return context
}
