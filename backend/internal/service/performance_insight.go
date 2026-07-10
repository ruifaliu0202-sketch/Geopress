package service

import (
	"encoding/json"
	"sort"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"geopress/backend/internal/ai"
	"geopress/backend/internal/model"
)

const (
	PerformanceInsightMaxGroups           = 4
	PerformanceInsightMaxEvidenceIDs      = 12
	PerformanceInsightMaxKnowledgeTargets = 12
	PerformanceInsightMaxSerializedBytes  = 4096
	performanceInsightMaxTextRunes        = 160
)

type PerformanceInsightSelectionCommand struct {
	WorkspaceID           string
	Requested             bool
	PlatformID            string
	PublishFormatID       string
	MediaAccountID        string
	SkillPackageVersionID string
	KnowledgeEvidenceIDs  []string
	Evidence              []model.CreationPerformanceEvidence
	LookupUnavailable     bool
	Now                   time.Time
}

type PerformanceInsightSelector struct{}

func (PerformanceInsightSelector) Select(command PerformanceInsightSelectionCommand) ai.PerformanceInsightContext {
	now := command.Now.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}
	context := emptyPerformanceInsightContext(command, now)
	if !command.Requested {
		context.Decision = ai.PerformanceInsightDecisionDisabled
		context.Reason = "request_opt_out"
		return finalizePerformanceInsightContext(context)
	}
	if command.LookupUnavailable {
		context.Decision = ai.PerformanceInsightDecisionNoEligibleData
		context.Reason = "performance_lookup_unavailable"
		return finalizePerformanceInsightContext(context)
	}

	tenantEvidence := make([]model.CreationPerformanceEvidence, 0, len(command.Evidence))
	for _, item := range command.Evidence {
		// 选择器再次执行租户过滤，避免调用方误把其他工作区证据带入提示词。
		if item.WorkspaceID == command.WorkspaceID {
			tenantEvidence = append(tenantEvidence, item)
		}
	}
	if len(tenantEvidence) == 0 {
		context.Decision = ai.PerformanceInsightDecisionNoEligibleData
		context.Reason = "no_tenant_performance_evidence"
		return finalizePerformanceInsightContext(context)
	}

	query := model.CreationPerformanceQuery{
		From: now.AddDate(0, 0, -model.CreationPerformanceDefaultWindowDays),
		To:   now,
	}
	performance := (CreationPerformanceService{}).Build(query, tenantEvidence, now)
	candidates := performanceInsightCandidates(command, performance)
	if len(candidates) == 0 {
		context.Decision = ai.PerformanceInsightDecisionNoEligibleData
		context.Reason = "no_comparison_eligible_target_groups"
		return finalizePerformanceInsightContext(context)
	}

	if len(candidates) > PerformanceInsightMaxGroups {
		candidates = candidates[:PerformanceInsightMaxGroups]
	}
	context.Decision = ai.PerformanceInsightDecisionSelected
	context.Reason = "selected_comparison_eligible_target_groups"
	for _, candidate := range candidates {
		context.SelectedAggregateKeys = append(context.SelectedAggregateKeys, candidate.Aggregate.Dimension+":"+candidate.Aggregate.Key)
		context.Signals = append(context.Signals, performanceInsightSignal(candidate.Aggregate))
	}
	context.Signals = boundPerformanceInsightEvidence(context.Signals, PerformanceInsightMaxEvidenceIDs)
	context.Guidance = performanceInsightGuidance(context.Signals)
	context = finalizePerformanceInsightContext(context)
	for context.SerializedBytes > PerformanceInsightMaxSerializedBytes && len(context.Signals) > 1 {
		context.Signals = context.Signals[:len(context.Signals)-1]
		context.SelectedAggregateKeys = context.SelectedAggregateKeys[:len(context.SelectedAggregateKeys)-1]
		context.Signals = boundPerformanceInsightEvidence(context.Signals, PerformanceInsightMaxEvidenceIDs)
		context.Guidance = performanceInsightGuidance(context.Signals)
		context = finalizePerformanceInsightContext(context)
	}
	if context.SerializedBytes > PerformanceInsightMaxSerializedBytes {
		context.Decision = ai.PerformanceInsightDecisionNoEligibleData
		context.Reason = "bounded_context_could_not_be_built"
		context.SelectedAggregateKeys = []string{}
		context.Signals = []ai.PerformanceInsightSignal{}
		context.Guidance = []string{}
		context = finalizePerformanceInsightContext(context)
	}
	return context
}

type performanceInsightCandidate struct {
	Aggregate model.CreationPerformanceAggregate
	Priority  int
}

func performanceInsightCandidates(command PerformanceInsightSelectionCommand, response model.CreationPerformanceResponse) []performanceInsightCandidate {
	candidates := []performanceInsightCandidate{}
	appendMatch := func(items []model.CreationPerformanceAggregate, key string, priority int) {
		if strings.TrimSpace(key) == "" {
			return
		}
		for _, aggregate := range items {
			if aggregate.Key != key || !aggregate.ComparisonEligible || aggregate.FreshMeasuredCount < model.CreationPerformanceMinimumFreshSamples {
				continue
			}
			candidates = append(candidates, performanceInsightCandidate{Aggregate: aggregate, Priority: priority})
		}
	}
	appendMatch(response.ByAccount, command.MediaAccountID, 500)
	appendMatch(response.ByPlatform, command.PlatformID, 400)
	appendMatch(response.ByPublishFormat, command.PublishFormatID, 300)
	appendMatch(response.BySkillPackage, command.SkillPackageVersionID, 200)
	for _, knowledgeID := range uniqueBoundedStrings(command.KnowledgeEvidenceIDs, PerformanceInsightMaxKnowledgeTargets) {
		appendMatch(response.ByKnowledgeEvidence, knowledgeID, 100)
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].Priority != candidates[j].Priority {
			return candidates[i].Priority > candidates[j].Priority
		}
		if candidates[i].Aggregate.FreshMeasuredCount != candidates[j].Aggregate.FreshMeasuredCount {
			return candidates[i].Aggregate.FreshMeasuredCount > candidates[j].Aggregate.FreshMeasuredCount
		}
		return candidates[i].Aggregate.Key < candidates[j].Aggregate.Key
	})
	return candidates
}

func emptyPerformanceInsightContext(command PerformanceInsightSelectionCommand, now time.Time) ai.PerformanceInsightContext {
	return ai.PerformanceInsightContext{
		Requested:      command.Requested,
		Decision:       ai.PerformanceInsightDecisionPending,
		Reason:         "awaiting_selection",
		ContextVersion: ai.PerformanceInsightContextVersion,
		GeneratedAt:    now,
		Target: ai.PerformanceInsightTarget{
			PlatformID:            boundedPerformanceText(command.PlatformID),
			PublishFormatID:       boundedPerformanceText(command.PublishFormatID),
			MediaAccountID:        boundedPerformanceText(command.MediaAccountID),
			SkillPackageVersionID: boundedPerformanceText(command.SkillPackageVersionID),
			KnowledgeEvidenceIDs:  uniqueBoundedStrings(command.KnowledgeEvidenceIDs, PerformanceInsightMaxKnowledgeTargets),
		},
		SelectedAggregateKeys: []string{},
		Signals:               []ai.PerformanceInsightSignal{},
		Guidance:              []string{},
	}
}

func performanceInsightSignal(aggregate model.CreationPerformanceAggregate) ai.PerformanceInsightSignal {
	return ai.PerformanceInsightSignal{
		Dimension:          boundedPerformanceText(aggregate.Dimension),
		Key:                boundedPerformanceText(aggregate.Key),
		Label:              boundedPerformanceText(aggregate.Label),
		SampleCount:        aggregate.SampleCount,
		MeasuredCount:      aggregate.MeasuredCount,
		MissingCount:       aggregate.MissingCount,
		StaleCount:         aggregate.StaleCount,
		FreshMeasuredCount: aggregate.FreshMeasuredCount,
		FreshnessStatus:    aggregate.FreshnessStatus,
		Confidence:         aggregate.Confidence,
		ComparisonEligible: aggregate.ComparisonEligible,
		LatestCapturedAt:   aggregate.LatestCapturedAt,
		Metrics: ai.PerformanceInsightMetrics{
			AverageViewCount:       aggregate.Metrics.AverageViewCount,
			AverageImpressionCount: aggregate.Metrics.AverageImpressionCount,
			AverageEngagementCount: aggregate.Metrics.AverageEngagementCount,
			EngagementPerView:      aggregate.Metrics.EngagementPerView,
			AverageEngagementRate:  aggregate.Metrics.AverageEngagementRate,
		},
		Evidence: ai.PerformanceInsightEvidence{
			PublishJobIDs:                 boundedEvidenceIDs(aggregate.LineageIDs.PublishJobIDs),
			MetricIDs:                     boundedEvidenceIDs(aggregate.LineageIDs.MetricIDs),
			ContentVariantIDs:             boundedEvidenceIDs(aggregate.LineageIDs.ContentVariantIDs),
			SourceGenerationRequestIDs:    boundedEvidenceIDs(aggregate.LineageIDs.SourceGenerationRequestIDs),
			RetrievedKnowledgeEvidenceIDs: boundedEvidenceIDs(aggregate.LineageIDs.RetrievedKnowledgeEvidenceIDs),
		},
	}
}

func performanceInsightGuidance(signals []ai.PerformanceInsightSignal) []string {
	guidance := []string{
		"这些指标只是同类历史成功发布样本的观察信号，不代表因果关系或效果承诺。",
		"缺失或过期指标未进入均值，也不得按 0 解释。",
		"仅可用于标题结构、信息层级和互动表达的取舍，不能新增或修改知识事实。",
		"知识证据、品牌约束、用户指定渠道和发布格式始终优先。",
	}
	if len(signals) == 0 {
		return []string{}
	}
	return guidance
}

func finalizePerformanceInsightContext(context ai.PerformanceInsightContext) ai.PerformanceInsightContext {
	if context.SelectedAggregateKeys == nil {
		context.SelectedAggregateKeys = []string{}
	}
	if context.Signals == nil {
		context.Signals = []ai.PerformanceInsightSignal{}
	}
	if context.Guidance == nil {
		context.Guidance = []string{}
	}
	if context.Target.KnowledgeEvidenceIDs == nil {
		context.Target.KnowledgeEvidenceIDs = []string{}
	}
	context.SerializedBytes = 0
	for range 8 {
		serialized, _ := json.Marshal(context)
		size := len(serialized)
		if size == context.SerializedBytes {
			break
		}
		context.SerializedBytes = size
	}
	return context
}

func boundedEvidenceIDs(values []string) []string {
	return uniqueBoundedStrings(values, PerformanceInsightMaxEvidenceIDs)
}

func boundPerformanceInsightEvidence(signals []ai.PerformanceInsightSignal, limit int) []ai.PerformanceInsightSignal {
	bounded := append([]ai.PerformanceInsightSignal(nil), signals...)
	for index := range bounded {
		bounded[index].Evidence = ai.PerformanceInsightEvidence{
			PublishJobIDs:                 []string{},
			MetricIDs:                     []string{},
			ContentVariantIDs:             []string{},
			SourceGenerationRequestIDs:    []string{},
			RetrievedKnowledgeEvidenceIDs: []string{},
		}
	}
	seen := map[string]bool{}
	count := 0
	appendValue := func(target *[]string, values []string, index int) {
		if count >= limit || index >= len(values) {
			return
		}
		value := values[index]
		if value == "" || seen[value] {
			return
		}
		seen[value] = true
		*target = append(*target, value)
		count++
	}
	for evidenceIndex := 0; count < limit; evidenceIndex++ {
		addedBefore := count
		for signalIndex := range signals {
			appendValue(&bounded[signalIndex].Evidence.PublishJobIDs, signals[signalIndex].Evidence.PublishJobIDs, evidenceIndex)
		}
		for signalIndex := range signals {
			appendValue(&bounded[signalIndex].Evidence.MetricIDs, signals[signalIndex].Evidence.MetricIDs, evidenceIndex)
		}
		for signalIndex := range signals {
			appendValue(&bounded[signalIndex].Evidence.ContentVariantIDs, signals[signalIndex].Evidence.ContentVariantIDs, evidenceIndex)
		}
		for signalIndex := range signals {
			appendValue(&bounded[signalIndex].Evidence.SourceGenerationRequestIDs, signals[signalIndex].Evidence.SourceGenerationRequestIDs, evidenceIndex)
		}
		for signalIndex := range signals {
			appendValue(&bounded[signalIndex].Evidence.RetrievedKnowledgeEvidenceIDs, signals[signalIndex].Evidence.RetrievedKnowledgeEvidenceIDs, evidenceIndex)
		}
		if count == addedBefore {
			break
		}
	}
	return bounded
}

func uniqueBoundedStrings(values []string, limit int) []string {
	result := make([]string, 0, min(len(values), limit))
	seen := map[string]bool{}
	for _, value := range values {
		value = boundedPerformanceText(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
		if len(result) == limit {
			break
		}
	}
	return result
}

func boundedPerformanceText(value string) string {
	value = strings.TrimSpace(strings.Map(func(char rune) rune {
		if unicode.IsControl(char) {
			return -1
		}
		return char
	}, value))
	if utf8.RuneCountInString(value) <= performanceInsightMaxTextRunes {
		return value
	}
	runes := []rune(value)
	return string(runes[:performanceInsightMaxTextRunes])
}
