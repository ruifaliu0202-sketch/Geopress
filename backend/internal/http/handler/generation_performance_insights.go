package handler

import (
	"context"
	"fmt"
	"log"
	"time"

	"geopress/backend/internal/ai"
	"geopress/backend/internal/model"
	"geopress/backend/internal/service"
)

func performanceInsightTraceStep(context ai.PerformanceInsightContext) ai.GenerationTraceStep {
	step := ai.GenerationTraceStep{
		ID: ai.GenerationStagePerformance, Label: "表现参考", Status: "skipped",
		Details: []string{}, Warnings: []string{}, PerformanceInsights: &context,
	}
	switch context.Decision {
	case ai.PerformanceInsightDecisionSelected:
		step.Status = "succeeded"
		step.Summary = fmt.Sprintf("已选择 %d 组符合门槛的历史观察信号。", len(context.Signals))
		for _, signal := range context.Signals {
			step.Details = append(step.Details, fmt.Sprintf("%s：%d 个新鲜实测样本，平均阅读/播放 %.1f，每次阅读互动 %.2f%%。", signal.Label, signal.FreshMeasuredCount, signal.Metrics.AverageViewCount, signal.Metrics.EngagementPerView*100))
		}
		step.Details = append(step.Details, context.Guidance...)
	case ai.PerformanceInsightDecisionDisabled:
		step.Summary = "本次未启用历史表现参考，生成链路保持原有事实与格式约束。"
	case ai.PerformanceInsightDecisionNoEligibleData:
		step.Summary = "没有符合新鲜度和最小样本门槛的目标相关数据，本次未注入表现参考。"
		if context.Reason == "performance_lookup_unavailable" {
			step.Warnings = append(step.Warnings, "表现数据暂时不可用，已按无表现参考继续生成。")
		}
	default:
		step.Summary = "表现参考仍在等待选择。"
	}
	return step
}

func generationPerformanceAttribution(metadata map[string]any, tracked bool, context ai.PerformanceInsightContext) map[string]any {
	if !tracked {
		return metadata
	}
	return mergeAnyMaps(metadata, map[string]any{"performanceInsights": context})
}

func (h *WorkspaceHandler) generationPerformanceInsights(
	ctx context.Context,
	workspaceID string,
	requested bool,
	platformID string,
	publishFormatID string,
	mediaAccountID string,
	skillPackageVersionID string,
	knowledgeEvidenceIDs []string,
	now time.Time,
) ai.PerformanceInsightContext {
	command := service.PerformanceInsightSelectionCommand{
		WorkspaceID:           workspaceID,
		Requested:             requested,
		PlatformID:            platformID,
		PublishFormatID:       publishFormatID,
		MediaAccountID:        mediaAccountID,
		SkillPackageVersionID: skillPackageVersionID,
		KnowledgeEvidenceIDs:  knowledgeEvidenceIDs,
		Now:                   now,
	}
	if !requested {
		return (service.PerformanceInsightSelector{}).Select(command)
	}

	query := model.CreationPerformanceQuery{
		From: now.AddDate(0, 0, -model.CreationPerformanceDefaultWindowDays),
		To:   now,
	}
	if h.db != nil && h.db.SQL() != nil {
		dbCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		evidence, err := h.db.CreationPerformanceEvidence(dbCtx, workspaceID, query)
		if err != nil {
			log.Printf("lookup generation performance insights for workspace %s: %v", workspaceID, err)
			command.LookupUnavailable = true
		} else {
			command.Evidence = evidence
		}
		return (service.PerformanceInsightSelector{}).Select(command)
	}

	h.mu.RLock()
	snapshot := service.CreationPerformanceSnapshot{
		Jobs:        append([]model.PublishJob(nil), h.jobs...),
		Results:     append([]model.PublishResultRecord(nil), h.publishResults...),
		Metrics:     append([]model.ContentMetric(nil), h.contentMetrics...),
		Variants:    append([]model.ContentVariant(nil), h.contentVariants...),
		Generations: append([]model.GenerationRequest(nil), h.generations...),
		Accounts:    append([]model.MediaAccount(nil), h.accounts...),
		Platforms:   append([]model.MediaPlatform(nil), h.platforms...),
	}
	h.mu.RUnlock()
	command.Evidence = (service.CreationPerformanceService{}).EvidenceFromSnapshot(workspaceID, query, snapshot)
	return (service.PerformanceInsightSelector{}).Select(command)
}

func initialGenerationPerformanceInsights(requested bool, platformID string, publishFormatID string, mediaAccountID string, skillPackageVersionID string, now time.Time) ai.PerformanceInsightContext {
	decision := ai.PerformanceInsightDecisionDisabled
	reason := "request_opt_out"
	if requested {
		decision = ai.PerformanceInsightDecisionPending
		reason = "awaiting_selection"
	}
	return ai.PerformanceInsightContext{
		Requested:      requested,
		Decision:       decision,
		Reason:         reason,
		ContextVersion: ai.PerformanceInsightContextVersion,
		GeneratedAt:    now,
		Target: ai.PerformanceInsightTarget{
			PlatformID:            platformID,
			PublishFormatID:       publishFormatID,
			MediaAccountID:        mediaAccountID,
			SkillPackageVersionID: skillPackageVersionID,
			KnowledgeEvidenceIDs:  []string{},
		},
		SelectedAggregateKeys: []string{},
		Signals:               []ai.PerformanceInsightSignal{},
		Guidance:              []string{},
	}
}
