package handler

import (
	"context"
	"crypto/sha1"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strings"
	"time"

	"geopress/backend/internal/database"
	"geopress/backend/internal/http/middleware"
	"geopress/backend/internal/model"

	"github.com/gin-gonic/gin"
)

const (
	campaignOptimizationMaxSuggestions             = 6
	campaignOptimizationMinAttributedMetricRows    = 2
	campaignOptimizationMinMetricBackedComparisons = 2
	campaignOptimizationHighEngagementRate         = 0.05
	campaignOptimizationHighPerformerAverageFactor = 1.5
	campaignOptimizationLowPerformerAverageFactor  = 0.5
	campaignOptimizationSourceVersion              = "campaign-optimization.v1"
)

type applyCampaignOptimizationSuggestionRequest struct {
	Confirmation   bool                                     `json:"confirmation"`
	Action         model.CampaignOptimizationAction         `json:"action"`
	ProposedChange model.CampaignOptimizationProposedChange `json:"proposedChange"`
	Attribution    campaignAttributionRequest               `json:"attribution"`
	Metadata       map[string]any                           `json:"metadata"`
}

type campaignOptimizationBuildContext struct {
	input   campaignReportInput
	summary model.CampaignReportSummary
}

type campaignOptimizationResult struct {
	createdTopics        []model.CampaignTopic
	updatedTopics        []model.CampaignTopic
	createdCalendarItems []model.CampaignCalendarItem
	updatedCalendarItems []model.CampaignCalendarItem
	warnings             []string
	attribution          model.CampaignAttributionMetadata
	metadata             map[string]any
}

func (h *WorkspaceHandler) CampaignOptimizationSuggestions(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	campaignID := strings.TrimSpace(c.Param("campaignId"))
	input, found, err := h.loadCampaignOptimizationReportInput(c, workspaceID, campaignID)
	if err != nil {
		log.Printf("campaign optimization data load failed: workspaceId=%s campaignId=%s error=%v", workspaceID, campaignID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "campaign optimization data load failed"})
		return
	}
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"error": "campaign not found"})
		return
	}

	summary := buildCampaignReportSummary(input)
	response := buildCampaignOptimizationSuggestions(campaignOptimizationBuildContext{input: input, summary: summary})
	c.JSON(http.StatusOK, response)
}

func (h *WorkspaceHandler) ApplyCampaignOptimizationSuggestion(c *gin.Context) {
	workspaceID, ok := h.authorizedWorkspaceID(c)
	if !ok {
		return
	}
	userID := middleware.CurrentUserID(c)
	campaignID := strings.TrimSpace(c.Param("campaignId"))
	suggestionID := strings.TrimSpace(c.Param("suggestionId"))
	if suggestionID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "suggestionId is required"})
		return
	}

	var req applyCampaignOptimizationSuggestionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid request body"})
		return
	}
	if !req.Confirmation {
		c.JSON(http.StatusBadRequest, gin.H{"error": "confirmation=true is required"})
		return
	}
	if !campaignOptimizationActionApplies(req.Action) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "unsupported optimization action"})
		return
	}

	input, found, err := h.loadCampaignOptimizationReportInput(c, workspaceID, campaignID)
	if err != nil {
		log.Printf("campaign optimization data load failed: workspaceId=%s campaignId=%s error=%v", workspaceID, campaignID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "campaign optimization data load failed"})
		return
	}
	if !found {
		c.JSON(http.StatusNotFound, gin.H{"error": "campaign not found"})
		return
	}
	summary := buildCampaignReportSummary(input)
	suggestions := buildCampaignOptimizationSuggestions(campaignOptimizationBuildContext{input: input, summary: summary})
	suggestion, suggestionFound := campaignOptimizationSuggestionByID(suggestions.Suggestions, suggestionID)
	if !suggestionFound || suggestion.Blocked || suggestion.Action == model.CampaignOptimizationDiagnostic {
		c.JSON(http.StatusConflict, gin.H{"error": "optimization suggestion is stale or blocked"})
		return
	}
	if suggestion.Action != req.Action {
		c.JSON(http.StatusConflict, gin.H{"error": "optimization suggestion action is stale"})
		return
	}

	now := time.Now().UTC()
	result, applyErr := buildCampaignOptimizationApply(input, summary, suggestion, req, userID, now)
	if applyErr != nil {
		c.JSON(applyErr.status, gin.H{"error": applyErr.message})
		return
	}

	if err := h.saveCampaignOptimizationChanges(c.Request.Context(), result.createdTopics, result.updatedTopics, result.createdCalendarItems, result.updatedCalendarItems); err != nil {
		if errors.Is(err, database.ErrCampaignOptimizationConflict) {
			c.JSON(http.StatusConflict, gin.H{"error": "optimization suggestion is stale or blocked"})
			return
		}
		log.Printf("campaign optimization persistence failed: workspaceId=%s campaignId=%s suggestionId=%s error=%v", workspaceID, campaignID, suggestionID, err)
		c.JSON(http.StatusInternalServerError, gin.H{"error": "campaign optimization was not persisted"})
		return
	}

	h.mu.Lock()
	h.campaignTopics = append(h.campaignTopics, result.createdTopics...)
	for _, updated := range result.updatedTopics {
		for index := range h.campaignTopics {
			if h.campaignTopics[index].WorkspaceID == updated.WorkspaceID && h.campaignTopics[index].CampaignID == updated.CampaignID && h.campaignTopics[index].ID == updated.ID {
				h.campaignTopics[index] = updated
				break
			}
		}
	}
	h.campaignCalendarItems = append(h.campaignCalendarItems, result.createdCalendarItems...)
	for _, updated := range result.updatedCalendarItems {
		for index := range h.campaignCalendarItems {
			if h.campaignCalendarItems[index].WorkspaceID == updated.WorkspaceID && h.campaignCalendarItems[index].CampaignID == updated.CampaignID && h.campaignCalendarItems[index].ID == updated.ID {
				h.campaignCalendarItems[index] = updated
				break
			}
		}
	}
	h.mu.Unlock()

	response := model.ApplyCampaignOptimizationSuggestionResponse{
		WorkspaceID:          workspaceID,
		CampaignID:           campaignID,
		Suggestion:           suggestion,
		CreatedTopics:        result.createdTopics,
		UpdatedTopics:        result.updatedTopics,
		CreatedCalendarItems: result.createdCalendarItems,
		UpdatedCalendarItems: result.updatedCalendarItems,
		ReportSummary:        &summary,
		Warnings:             uniqueStrings(append(result.warnings, suggestion.Warnings...)),
		Attribution:          result.attribution,
		Metadata:             result.metadata,
	}
	c.JSON(http.StatusOK, response)
}

func (h *WorkspaceHandler) loadCampaignOptimizationReportInput(c *gin.Context, workspaceID string, campaignID string) (campaignReportInput, bool, error) {
	now := time.Now().UTC()
	h.mu.RLock()
	campaign, found := h.campaignByID(workspaceID, campaignID)
	if !found {
		h.mu.RUnlock()
		return campaignReportInput{}, false, nil
	}
	input := campaignReportInput{
		Campaign:        campaign,
		CampaignTopics:  filterCampaignTopics(h.campaignTopics, workspaceID, campaignID),
		CalendarItems:   filterCampaignCalendarItems(h.campaignCalendarItems, workspaceID, campaignID),
		Contents:        filterByWorkspace(h.contents, workspaceID, func(item model.Content) string { return item.WorkspaceID }),
		Schedules:       filterByWorkspace(h.schedules, workspaceID, func(item model.PublishSchedule) string { return item.WorkspaceID }),
		Jobs:            filterByWorkspace(h.jobs, workspaceID, func(item model.PublishJob) string { return item.WorkspaceID }),
		Accounts:        filterByWorkspace(h.accounts, workspaceID, func(item model.MediaAccount) string { return item.WorkspaceID }),
		Platforms:       append([]model.MediaPlatform{}, h.platforms...),
		ContentMetrics:  filterCampaignReportContentMetrics(h.contentMetrics, workspaceID),
		CampaignMetrics: filterCampaignMetrics(h.campaignMetrics, workspaceID, campaignID),
		CampaignRollups: filterCampaignRollups(h.campaignRollups, workspaceID, campaignID),
		Now:             now,
	}
	h.mu.RUnlock()

	if h.db != nil && h.db.SQL() != nil {
		ctx, cancel := context.WithTimeout(c.Request.Context(), 2*time.Second)
		defer cancel()
		reportData, dbFound, err := h.db.LoadCampaignReportData(ctx, workspaceID, campaignID)
		if err != nil || !dbFound {
			return campaignReportInput{}, dbFound, err
		}
		input = campaignReportInput{
			Campaign:        reportData.Campaign,
			CampaignTopics:  reportData.CampaignTopics,
			CalendarItems:   reportData.CalendarItems,
			Contents:        reportData.Contents,
			Schedules:       reportData.Schedules,
			Jobs:            reportData.Jobs,
			Accounts:        reportData.Accounts,
			Platforms:       reportData.Platforms,
			ContentMetrics:  reportData.ContentMetrics,
			CampaignMetrics: reportData.CampaignMetrics,
			CampaignRollups: reportData.CampaignRollups,
			Now:             now,
		}
	}
	return input, true, nil
}

func buildCampaignOptimizationSuggestions(ctx campaignOptimizationBuildContext) model.CampaignOptimizationSuggestionsResponse {
	summary := ctx.summary
	readinessWarnings := campaignOptimizationReadinessWarnings(summary)
	readiness := model.CampaignOptimizationDataReadiness{
		HasAttribution:         summary.AttributionReport.AttributedMetricRowCount >= campaignOptimizationMinAttributedMetricRows,
		HasMetricBackedContent: summary.AttributionCoverage.MetricBackedContentCount > 0,
		HasEnoughComparisons:   summary.AttributionCoverage.MetricBackedContentCount >= campaignOptimizationMinMetricBackedComparisons || campaignOptimizationMetricBackedWindowCount(summary.TimeWindowTotals) >= campaignOptimizationMinMetricBackedComparisons,
		Warnings:               readinessWarnings,
	}
	response := model.CampaignOptimizationSuggestionsResponse{
		WorkspaceID: summary.WorkspaceID,
		CampaignID:  summary.CampaignID,
		GeneratedAt: summary.AttributionReport.GeneratedAt,
		SourceReport: model.CampaignOptimizationSourceReport{
			MetricSource:             summary.AttributionReport.MetricSource,
			MetricSnapshotCount:      summary.AttributionReport.MetricSnapshotCount,
			AttributedMetricRowCount: summary.AttributionReport.AttributedMetricRowCount,
			ReportingWindowFrom:      summary.AttributionReport.ReportingWindowFrom,
			ReportingWindowTo:        summary.AttributionReport.ReportingWindowTo,
			Warnings:                 append([]string{}, summary.AttributionReport.Warnings...),
		},
		DataReadiness: readiness,
		Suggestions:   []model.CampaignOptimizationSuggestion{},
		Warnings:      append([]string{}, readinessWarnings...),
	}
	if len(readinessWarnings) > 0 {
		response.Suggestions = append(response.Suggestions, campaignOptimizationDiagnostic(summary, readinessWarnings))
		return response
	}

	itemByID := campaignOptimizationCalendarItemMap(ctx.input.CalendarItems, summary.WorkspaceID, summary.CampaignID)
	topicByID := campaignOptimizationTopicMap(ctx.input)
	winners := campaignOptimizationHighPerformers(summary)
	losers := campaignOptimizationLowPerformers(summary)
	eligibleRows := campaignOptimizationEligibleRows(ctx.input.CalendarItems, summary.WorkspaceID, summary.CampaignID, ctx.input.Now)

	if len(winners) > 0 && ctx.input.Campaign.ContentQuota > 0 && len(ctx.input.CalendarItems) < ctx.input.Campaign.ContentQuota {
		response.Suggestions = append(response.Suggestions, campaignOptimizationAddTopicSuggestion(ctx.input, summary, winners[0], itemByID, topicByID))
	}
	if len(winners) > 0 {
		response.Suggestions = append(response.Suggestions, campaignOptimizationReuseTopicSuggestion(ctx.input, summary, winners[0], itemByID, topicByID))
	}
	if len(losers) > 0 {
		response.Suggestions = append(response.Suggestions, campaignOptimizationPauseTopicSuggestion(ctx.input, summary, losers[0], eligibleRows, itemByID, topicByID))
	}
	if suggestion, ok := campaignOptimizationRescheduleSuggestion(ctx.input, summary, eligibleRows); ok {
		response.Suggestions = append(response.Suggestions, suggestion)
	}
	if len(response.Suggestions) == 0 {
		response.Suggestions = append(response.Suggestions, campaignOptimizationDiagnostic(summary, []string{"no_safe_planning_action"}))
	}
	sortCampaignOptimizationSuggestions(response.Suggestions)
	if len(response.Suggestions) > campaignOptimizationMaxSuggestions {
		response.Suggestions = response.Suggestions[:campaignOptimizationMaxSuggestions]
	}
	return response
}

func campaignOptimizationDiagnostic(summary model.CampaignReportSummary, warnings []string) model.CampaignOptimizationSuggestion {
	return model.CampaignOptimizationSuggestion{
		ID:                   campaignOptimizationID("diagnostic.readiness", summary.CampaignID, "campaign", summary.CampaignID),
		RuleID:               "diagnostic.readiness",
		Action:               model.CampaignOptimizationDiagnostic,
		Severity:             "info",
		Title:                "暂无可安全应用的优化动作",
		Reason:               "当前归因报表数据不足或没有符合规划层变更条件的排期行。",
		Evidence:             []string{fmt.Sprintf("attributedMetricRowCount=%d", summary.AttributionReport.AttributedMetricRowCount), fmt.Sprintf("metricBackedContentCount=%d", summary.AttributionCoverage.MetricBackedContentCount)},
		Confidence:           0.4,
		Target:               model.CampaignOptimizationTarget{},
		ProposedChange:       model.CampaignOptimizationProposedChange{},
		PreviewOnly:          true,
		RequiresConfirmation: false,
		Blocked:              true,
		BlockedReason:        strings.Join(warnings, ","),
		Warnings:             append([]string{}, warnings...),
		Metadata:             map[string]any{},
	}
}

func campaignOptimizationReadinessWarnings(summary model.CampaignReportSummary) []string {
	warnings := []string{}
	if summary.AttributionReport.AttributedMetricRowCount < campaignOptimizationMinAttributedMetricRows {
		warnings = append(warnings, "attribution_sparse")
	}
	if summary.AttributionCoverage.MetricBackedContentCount == 0 {
		warnings = append(warnings, "metric_backed_content_missing")
	} else if summary.AttributionCoverage.MetricBackedContentCount < campaignOptimizationMinMetricBackedComparisons {
		warnings = append(warnings, "comparison_sample_small")
	}
	if summary.AttributionCoverage.StaleMetricAccountCount > 0 {
		warnings = append(warnings, "stale_metrics")
	}
	if summary.AttributionCoverage.AmbiguousMetricMatchCount > 0 {
		warnings = append(warnings, "ambiguous_metrics")
	}
	if summary.AttributionCoverage.UnattributedMetricRowCount > 0 || summary.AttributionReport.UnattributedMetricRowCount > 0 {
		warnings = append(warnings, "unattributed_metrics")
	}
	if len(summary.AttributionCoverage.Warnings) > 0 || len(summary.AttributionReport.Warnings) > 0 {
		warnings = append(warnings, "report_warnings_present")
	}
	return uniqueStrings(warnings)
}

func campaignOptimizationMetricBackedWindowCount(items []model.CampaignTimeWindowAttributionTotal) int {
	count := 0
	for _, item := range items {
		if item.MetricSnapshotCount > 0 {
			count++
		}
	}
	return count
}

func campaignOptimizationAddTopicSuggestion(input campaignReportInput, summary model.CampaignReportSummary, winner model.CampaignContentAttributionTotal, itemByID map[string]model.CampaignCalendarItem, topicByID map[string]model.CampaignTopic) model.CampaignOptimizationSuggestion {
	sourceItem := itemByID[winner.CalendarItemID]
	sourceTopic := topicByID[sourceItem.TopicID]
	title := strings.TrimSpace(winner.Title)
	if title == "" {
		title = strings.TrimSpace(sourceItem.Title)
	}
	title = defaultString("复盘延展："+strings.TrimPrefix(title, "复盘延展："), "复盘延展选题")
	change := campaignOptimizationFollowupChange(sourceItem, sourceTopic, winner, title)
	return campaignOptimizationActionSuggestion(input.Campaign.ID, "optimization.add_topic.high_performer", model.CampaignOptimizationAddTopic, "补充高表现延展选题", "战役仍有内容配额缺口，且归因报表中存在高表现内容，可新增一个安全规划稿。", "warning", 0.82, winner, change, []string{
		fmt.Sprintf("contentQuota=%d", input.Campaign.ContentQuota),
		fmt.Sprintf("calendarItemCount=%d", len(input.CalendarItems)),
		fmt.Sprintf("winnerEngagementRate=%.4f", winner.Totals.EngagementRate),
		fmt.Sprintf("campaignAverageEngagementRate=%.4f", summary.Totals.EngagementRate),
	})
}

func campaignOptimizationReuseTopicSuggestion(input campaignReportInput, summary model.CampaignReportSummary, winner model.CampaignContentAttributionTotal, itemByID map[string]model.CampaignCalendarItem, topicByID map[string]model.CampaignTopic) model.CampaignOptimizationSuggestion {
	sourceItem := itemByID[winner.CalendarItemID]
	sourceTopic := topicByID[sourceItem.TopicID]
	title := strings.TrimSpace(sourceTopic.Title)
	if title == "" {
		title = strings.TrimSpace(winner.Title)
	}
	title = defaultString("复用："+strings.TrimPrefix(title, "复用："), "复用高表现选题")
	change := campaignOptimizationFollowupChange(sourceItem, sourceTopic, winner, title)
	return campaignOptimizationActionSuggestion(input.Campaign.ID, "optimization.reuse_topic.high_performer", model.CampaignOptimizationReuseTopic, "复用高表现选题结构", "归因报表显示该内容表现高于战役均值，可复用其选题结构创建新的规划排期。", "info", 0.78, winner, change, []string{
		fmt.Sprintf("winnerViews=%d", winner.Totals.ViewCount),
		fmt.Sprintf("winnerEngagement=%d", winner.Totals.EngagementCount),
		fmt.Sprintf("campaignAverageEngagementRate=%.4f", summary.Totals.EngagementRate),
	})
}

func campaignOptimizationPauseTopicSuggestion(input campaignReportInput, summary model.CampaignReportSummary, loser model.CampaignContentAttributionTotal, eligibleRows []model.CampaignCalendarItem, itemByID map[string]model.CampaignCalendarItem, topicByID map[string]model.CampaignTopic) model.CampaignOptimizationSuggestion {
	sourceItem := itemByID[loser.CalendarItemID]
	sourceTopic := topicByID[sourceItem.TopicID]
	targetRows := campaignOptimizationPauseTargets(sourceItem, eligibleRows)
	blocked := len(targetRows) == 0
	blockedReason := ""
	if blocked {
		blockedReason = "no_eligible_future_unlinked_rows"
	}
	targetID := sourceItem.TopicID
	if targetID == "" {
		targetID = sourceItem.ID
	}
	suggestion := campaignOptimizationActionSuggestion(input.Campaign.ID, "optimization.pause_topic.low_performer", model.CampaignOptimizationPauseTopic, "暂停低表现后续规划", "归因报表中存在低表现内容，建议跳过同主题或同账号频道的未来未链接排期。", "warning", 0.74, loser, model.CampaignOptimizationProposedChange{
		Status:               string(model.CampaignCalendarSkipped),
		SourceTopicID:        sourceItem.TopicID,
		SourceCalendarItemID: sourceItem.ID,
	}, []string{
		fmt.Sprintf("lowPerformerViews=%d", loser.Totals.ViewCount),
		fmt.Sprintf("lowPerformerEngagementRate=%.4f", loser.Totals.EngagementRate),
		fmt.Sprintf("campaignAverageEngagementRate=%.4f", summary.Totals.EngagementRate),
		fmt.Sprintf("eligibleCalendarItemCount=%d", len(targetRows)),
	})
	suggestion.ID = campaignOptimizationID(suggestion.RuleID, input.Campaign.ID, "topic", targetID)
	suggestion.Target.TopicID = sourceItem.TopicID
	suggestion.Target.CalendarItemID = ""
	suggestion.Blocked = blocked
	suggestion.BlockedReason = blockedReason
	suggestion.Metadata["eligibleCalendarItemIds"] = campaignOptimizationCalendarItemIDs(targetRows)
	suggestion.Metadata["sourceTopicTitle"] = sourceTopic.Title
	return suggestion
}

func campaignOptimizationRescheduleSuggestion(input campaignReportInput, summary model.CampaignReportSummary, eligibleRows []model.CampaignCalendarItem) (model.CampaignOptimizationSuggestion, bool) {
	if len(summary.TimeWindowTotals) < 2 || len(eligibleRows) == 0 || summary.AttributionReport.AttributedMetricRowCount < campaignOptimizationMinAttributedMetricRows {
		return model.CampaignOptimizationSuggestion{}, false
	}
	windows := append([]model.CampaignTimeWindowAttributionTotal{}, summary.TimeWindowTotals...)
	sort.SliceStable(windows, func(i, j int) bool {
		if windows[i].Totals.EngagementRate == windows[j].Totals.EngagementRate {
			return windows[i].WindowKey < windows[j].WindowKey
		}
		return windows[i].Totals.EngagementRate > windows[j].Totals.EngagementRate
	})
	best := windows[0]
	weak := windows[len(windows)-1]
	if best.WindowKey == weak.WindowKey || best.MetricSnapshotCount == 0 || weak.MetricSnapshotCount == 0 || best.Totals.EngagementRate <= weak.Totals.EngagementRate {
		return model.CampaignOptimizationSuggestion{}, false
	}
	target := campaignOptimizationRescheduleTarget(eligibleRows, weak, input.Now)
	if target.ID == "" {
		return model.CampaignOptimizationSuggestion{}, false
	}
	start, end := campaignOptimizationFutureWindow(input.Now, best.WindowStart, best.WindowEnd)
	suggestion := model.CampaignOptimizationSuggestion{
		ID:       campaignOptimizationID("optimization.reschedule_item.strong_window", input.Campaign.ID, "calendar", target.ID),
		RuleID:   "optimization.reschedule_item.strong_window",
		Action:   model.CampaignOptimizationRescheduleItem,
		Severity: "info",
		Title:    "调整到高表现时间窗口",
		Reason:   "归因报表显示存在明显更强的时间窗口，可移动一个未来未链接排期。",
		Evidence: []string{
			fmt.Sprintf("strongWindow=%s", best.WindowKey),
			fmt.Sprintf("strongWindowEngagementRate=%.4f", best.Totals.EngagementRate),
			fmt.Sprintf("weakWindow=%s", weak.WindowKey),
			fmt.Sprintf("weakWindowEngagementRate=%.4f", weak.Totals.EngagementRate),
		},
		Confidence: 0.7,
		Target: model.CampaignOptimizationTarget{
			CalendarItemID: target.ID,
			TopicID:        target.TopicID,
			MediaAccountID: target.MediaAccountID,
			WindowKey:      best.WindowKey,
		},
		ProposedChange: model.CampaignOptimizationProposedChange{
			PublishWindowStartAt: &start,
			PublishWindowEndAt:   &end,
		},
		PreviewOnly:          true,
		RequiresConfirmation: true,
		Blocked:              false,
		BlockedReason:        "",
		Warnings:             []string{},
		Metadata: map[string]any{
			"sourceWindowKey": weak.WindowKey,
			"targetWindowKey": best.WindowKey,
		},
	}
	return suggestion, true
}

func campaignOptimizationActionSuggestion(campaignID string, ruleID string, action model.CampaignOptimizationAction, title string, reason string, severity string, confidence float64, row model.CampaignContentAttributionTotal, change model.CampaignOptimizationProposedChange, evidence []string) model.CampaignOptimizationSuggestion {
	return model.CampaignOptimizationSuggestion{
		ID:         campaignOptimizationID(ruleID, campaignID, "content", row.CalendarItemID),
		RuleID:     ruleID,
		Action:     action,
		Severity:   severity,
		Title:      title,
		Reason:     reason,
		Evidence:   evidence,
		Confidence: confidence,
		Target: model.CampaignOptimizationTarget{
			TopicID:        change.SourceTopicID,
			CalendarItemID: row.CalendarItemID,
			ContentID:      row.ContentID,
			PublishJobID:   row.PublishJobID,
			MediaAccountID: row.MediaAccountID,
			PlatformID:     row.PlatformID,
		},
		ProposedChange:       change,
		PreviewOnly:          true,
		RequiresConfirmation: true,
		Blocked:              false,
		BlockedReason:        "",
		Warnings:             []string{},
		Metadata: map[string]any{
			"metricSnapshotCount": row.MetricSnapshotCount,
			"sourceTitle":         row.Title,
		},
	}
}

func campaignOptimizationFollowupChange(sourceItem model.CampaignCalendarItem, sourceTopic model.CampaignTopic, winner model.CampaignContentAttributionTotal, title string) model.CampaignOptimizationProposedChange {
	return model.CampaignOptimizationProposedChange{
		Title:                title,
		Brief:                defaultString(strings.TrimSpace(sourceTopic.Brief), strings.TrimSpace(sourceItem.Brief)),
		ContentType:          defaultString(strings.TrimSpace(sourceItem.ContentType), defaultString(strings.TrimSpace(sourceTopic.ContentType), "article")),
		Channel:              strings.TrimSpace(sourceItem.Channel),
		MediaAccountID:       winner.MediaAccountID,
		SourceTopicID:        sourceItem.TopicID,
		SourceCalendarItemID: sourceItem.ID,
	}
}

type campaignOptimizationApplyError struct {
	status  int
	message string
}

func buildCampaignOptimizationApply(input campaignReportInput, summary model.CampaignReportSummary, suggestion model.CampaignOptimizationSuggestion, req applyCampaignOptimizationSuggestionRequest, userID string, now time.Time) (campaignOptimizationResult, *campaignOptimizationApplyError) {
	attribution := normalizeCampaignAttribution(req.Attribution, "campaign_optimization", string(suggestion.Action), campaignOptimizationSourceVersion)
	metadata := campaignMetadataWithAttribution(sanitizeCampaignOptimizationMetadata(req.Metadata), attribution)
	metadata["optimization"] = campaignOptimizationProvenance(suggestion, attribution, userID, now, summary, req.Metadata)
	result := campaignOptimizationResult{
		createdTopics:        []model.CampaignTopic{},
		updatedTopics:        []model.CampaignTopic{},
		createdCalendarItems: []model.CampaignCalendarItem{},
		updatedCalendarItems: []model.CampaignCalendarItem{},
		warnings:             []string{},
		attribution:          attribution,
		metadata:             metadata,
	}
	switch suggestion.Action {
	case model.CampaignOptimizationAddTopic, model.CampaignOptimizationReuseTopic:
		topic, item, err := campaignOptimizationBuildTopicAndItem(input, suggestion, req.ProposedChange, metadata, now)
		if err != nil {
			return result, err
		}
		result.createdTopics = append(result.createdTopics, topic)
		result.createdCalendarItems = append(result.createdCalendarItems, item)
	case model.CampaignOptimizationPauseTopic:
		if strings.TrimSpace(attribution.OperatorNotes) == "" {
			return result, &campaignOptimizationApplyError{status: http.StatusBadRequest, message: "operatorNotes is required for pause_topic"}
		}
		items, err := campaignOptimizationBuildPauseItems(input, suggestion, metadata, now)
		if err != nil {
			return result, err
		}
		result.updatedCalendarItems = append(result.updatedCalendarItems, items...)
	case model.CampaignOptimizationRescheduleItem:
		if strings.TrimSpace(attribution.OperatorNotes) == "" {
			return result, &campaignOptimizationApplyError{status: http.StatusBadRequest, message: "operatorNotes is required for reschedule_item"}
		}
		item, err := campaignOptimizationBuildRescheduleItem(input, suggestion, req.ProposedChange, metadata, now)
		if err != nil {
			return result, err
		}
		result.updatedCalendarItems = append(result.updatedCalendarItems, item)
	default:
		return result, &campaignOptimizationApplyError{status: http.StatusConflict, message: "optimization suggestion is not applicable"}
	}
	return result, nil
}

func campaignOptimizationBuildTopicAndItem(input campaignReportInput, suggestion model.CampaignOptimizationSuggestion, override model.CampaignOptimizationProposedChange, metadata map[string]any, now time.Time) (model.CampaignTopic, model.CampaignCalendarItem, *campaignOptimizationApplyError) {
	change := campaignOptimizationMergePlanningOverrides(suggestion.ProposedChange, override)
	if strings.TrimSpace(change.MediaAccountID) != "" && !sameWorkspaceAccountSet(input.Accounts, input.Campaign.WorkspaceID)[strings.TrimSpace(change.MediaAccountID)] {
		return model.CampaignTopic{}, model.CampaignCalendarItem{}, &campaignOptimizationApplyError{status: http.StatusConflict, message: "optimization suggestion references an invalid account"}
	}
	if !validCampaignCalendarWindow(change.PublishWindowStartAt, change.PublishWindowEndAt) {
		return model.CampaignTopic{}, model.CampaignCalendarItem{}, &campaignOptimizationApplyError{status: http.StatusBadRequest, message: "publish window is invalid"}
	}
	title := defaultString(strings.TrimSpace(change.Title), "优化规划选题")
	topicID := fmt.Sprintf("ct_%d_opt", now.UnixNano())
	topic := model.CampaignTopic{
		ID:             topicID,
		WorkspaceID:    input.Campaign.WorkspaceID,
		CampaignID:     input.Campaign.ID,
		Title:          title,
		Brief:          strings.TrimSpace(change.Brief),
		ContentType:    defaultString(strings.TrimSpace(change.ContentType), "article"),
		TargetAudience: firstString(input.Campaign.TargetAudiences),
		FunnelStage:    "awareness",
		Keywords:       uniqueStrings(cleanKeywords([]string{title, input.Campaign.Goal})),
		Status:         model.CampaignTopicPlanned,
		ContentID:      "",
		Metadata:       cloneAnyMap(metadata),
		CreatedAt:      now,
		UpdatedAt:      now,
	}
	item := model.CampaignCalendarItem{
		ID:                   fmt.Sprintf("cci_%d_opt", now.UnixNano()),
		WorkspaceID:          input.Campaign.WorkspaceID,
		CampaignID:           input.Campaign.ID,
		TopicID:              topic.ID,
		ContentID:            "",
		PublishScheduleID:    "",
		PublishJobID:         "",
		MediaAccountID:       strings.TrimSpace(change.MediaAccountID),
		AssignedUserID:       "",
		Title:                title,
		Brief:                strings.TrimSpace(change.Brief),
		ContentType:          defaultString(strings.TrimSpace(change.ContentType), "article"),
		Channel:              strings.TrimSpace(change.Channel),
		PublishWindowStartAt: utcTimePtr(change.PublishWindowStartAt),
		PublishWindowEndAt:   utcTimePtr(change.PublishWindowEndAt),
		Status:               model.CampaignCalendarPlanned,
		DependencyItemIDs:    []string{},
		ApprovalRequired:     false,
		ApprovalStatus:       "not_required",
		Metadata:             cloneAnyMap(metadata),
		CreatedAt:            now,
		UpdatedAt:            now,
	}
	return topic, item, nil
}

func campaignOptimizationBuildPauseItems(input campaignReportInput, suggestion model.CampaignOptimizationSuggestion, metadata map[string]any, now time.Time) ([]model.CampaignCalendarItem, *campaignOptimizationApplyError) {
	eligible := campaignOptimizationEligibleRows(input.CalendarItems, input.Campaign.WorkspaceID, input.Campaign.ID, input.Now)
	source, ok := campaignOptimizationCalendarItemMap(input.CalendarItems, input.Campaign.WorkspaceID, input.Campaign.ID)[suggestion.ProposedChange.SourceCalendarItemID]
	if !ok {
		return nil, &campaignOptimizationApplyError{status: http.StatusConflict, message: "optimization source row is stale"}
	}
	targets := campaignOptimizationPauseTargets(source, eligible)
	if len(targets) == 0 {
		return nil, &campaignOptimizationApplyError{status: http.StatusConflict, message: "optimization suggestion has no eligible rows"}
	}
	updated := make([]model.CampaignCalendarItem, 0, len(targets))
	for _, item := range targets {
		item.Status = model.CampaignCalendarSkipped
		item.Metadata = mergeAnyMaps(item.Metadata, metadata)
		item.UpdatedAt = now
		updated = append(updated, item)
	}
	return updated, nil
}

func campaignOptimizationBuildRescheduleItem(input campaignReportInput, suggestion model.CampaignOptimizationSuggestion, override model.CampaignOptimizationProposedChange, metadata map[string]any, now time.Time) (model.CampaignCalendarItem, *campaignOptimizationApplyError) {
	item, ok := campaignOptimizationCalendarItemMap(input.CalendarItems, input.Campaign.WorkspaceID, input.Campaign.ID)[suggestion.Target.CalendarItemID]
	if !ok || !campaignOptimizationCalendarItemEligible(item, input.Now) {
		return model.CampaignCalendarItem{}, &campaignOptimizationApplyError{status: http.StatusConflict, message: "optimization target row is stale"}
	}
	start := suggestion.ProposedChange.PublishWindowStartAt
	end := suggestion.ProposedChange.PublishWindowEndAt
	if override.PublishWindowStartAt != nil {
		start = override.PublishWindowStartAt
	}
	if override.PublishWindowEndAt != nil {
		end = override.PublishWindowEndAt
	}
	if !validCampaignCalendarWindow(start, end) {
		return model.CampaignCalendarItem{}, &campaignOptimizationApplyError{status: http.StatusBadRequest, message: "publish window is invalid"}
	}
	item.PublishWindowStartAt = utcTimePtr(start)
	item.PublishWindowEndAt = utcTimePtr(end)
	item.Metadata = mergeAnyMaps(item.Metadata, metadata)
	item.UpdatedAt = now
	return item, nil
}

func campaignOptimizationHighPerformers(summary model.CampaignReportSummary) []model.CampaignContentAttributionTotal {
	rows := []model.CampaignContentAttributionTotal{}
	avg := summary.Totals.EngagementRate
	threshold := campaignOptimizationHighEngagementRate
	if avg > 0 && avg*campaignOptimizationHighPerformerAverageFactor > threshold {
		threshold = avg * campaignOptimizationHighPerformerAverageFactor
	}
	for _, row := range summary.ContentTotals {
		if row.MetricSnapshotCount == 0 {
			continue
		}
		if (avg > 0 && row.Totals.EngagementRate >= threshold) || (avg == 0 && (row.Totals.ViewCount > 0 || row.Totals.EngagementCount > 0)) {
			rows = append(rows, row)
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Totals.EngagementRate == rows[j].Totals.EngagementRate {
			if rows[i].Totals.ViewCount == rows[j].Totals.ViewCount {
				return rows[i].CalendarItemID < rows[j].CalendarItemID
			}
			return rows[i].Totals.ViewCount > rows[j].Totals.ViewCount
		}
		return rows[i].Totals.EngagementRate > rows[j].Totals.EngagementRate
	})
	return rows
}

func campaignOptimizationLowPerformers(summary model.CampaignReportSummary) []model.CampaignContentAttributionTotal {
	if summary.AttributionReport.AttributedMetricRowCount < campaignOptimizationMinAttributedMetricRows {
		return []model.CampaignContentAttributionTotal{}
	}
	rows := []model.CampaignContentAttributionTotal{}
	avg := summary.Totals.EngagementRate
	for _, row := range summary.ContentTotals {
		if row.MetricSnapshotCount == 0 {
			continue
		}
		if (avg > 0 && row.Totals.EngagementRate <= avg*campaignOptimizationLowPerformerAverageFactor) || (row.Totals.ViewCount == 0 && summary.Totals.ViewCount > 0) {
			rows = append(rows, row)
		}
	}
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Totals.EngagementRate == rows[j].Totals.EngagementRate {
			return rows[i].CalendarItemID < rows[j].CalendarItemID
		}
		return rows[i].Totals.EngagementRate < rows[j].Totals.EngagementRate
	})
	return rows
}

func campaignOptimizationEligibleRows(items []model.CampaignCalendarItem, workspaceID string, campaignID string, now time.Time) []model.CampaignCalendarItem {
	rows := []model.CampaignCalendarItem{}
	for _, item := range items {
		if item.WorkspaceID == workspaceID && item.CampaignID == campaignID && campaignOptimizationCalendarItemEligible(item, now) {
			rows = append(rows, item)
		}
	}
	sort.SliceStable(rows, func(i, j int) bool { return rows[i].ID < rows[j].ID })
	return rows
}

func campaignOptimizationCalendarItemEligible(item model.CampaignCalendarItem, now time.Time) bool {
	if item.ContentID != "" || item.PublishScheduleID != "" || item.PublishJobID != "" {
		return false
	}
	switch item.Status {
	case model.CampaignCalendarPlanned, model.CampaignCalendarDrafting, model.CampaignCalendarReview, "":
	default:
		return false
	}
	if item.PublishWindowStartAt != nil && item.PublishWindowStartAt.Before(now.Add(-time.Minute)) {
		return false
	}
	return true
}

func campaignOptimizationPauseTargets(source model.CampaignCalendarItem, eligible []model.CampaignCalendarItem) []model.CampaignCalendarItem {
	targets := []model.CampaignCalendarItem{}
	for _, item := range eligible {
		if item.ID == source.ID {
			continue
		}
		if source.TopicID != "" && item.TopicID == source.TopicID {
			targets = append(targets, item)
			continue
		}
		if item.ContentType == source.ContentType && item.Channel == source.Channel && item.MediaAccountID == source.MediaAccountID {
			targets = append(targets, item)
		}
	}
	sort.SliceStable(targets, func(i, j int) bool { return targets[i].ID < targets[j].ID })
	return targets
}

func campaignOptimizationRescheduleTarget(eligible []model.CampaignCalendarItem, weak model.CampaignTimeWindowAttributionTotal, now time.Time) model.CampaignCalendarItem {
	for _, item := range eligible {
		if item.PublishWindowStartAt == nil {
			continue
		}
		start := item.PublishWindowStartAt.UTC()
		if !start.Before(now) && !start.Before(weak.WindowStart) && start.Before(weak.WindowEnd) {
			return item
		}
	}
	return model.CampaignCalendarItem{}
}

func campaignOptimizationFutureWindow(now time.Time, observedStart time.Time, observedEnd time.Time) (time.Time, time.Time) {
	duration := observedEnd.Sub(observedStart)
	if duration <= 0 {
		duration = 2 * time.Hour
	}
	start := time.Date(now.Year(), now.Month(), now.Day(), observedStart.Hour(), observedStart.Minute(), 0, 0, time.UTC).Add(24 * time.Hour)
	for !start.After(now) {
		start = start.Add(24 * time.Hour)
	}
	return start, start.Add(duration)
}

func campaignOptimizationMergePlanningOverrides(base model.CampaignOptimizationProposedChange, override model.CampaignOptimizationProposedChange) model.CampaignOptimizationProposedChange {
	if strings.TrimSpace(override.Title) != "" {
		base.Title = strings.TrimSpace(override.Title)
	}
	if strings.TrimSpace(override.Brief) != "" {
		base.Brief = strings.TrimSpace(override.Brief)
	}
	if strings.TrimSpace(override.ContentType) != "" {
		base.ContentType = strings.TrimSpace(override.ContentType)
	}
	if strings.TrimSpace(override.Channel) != "" {
		base.Channel = strings.TrimSpace(override.Channel)
	}
	if strings.TrimSpace(override.MediaAccountID) != "" {
		base.MediaAccountID = strings.TrimSpace(override.MediaAccountID)
	}
	if override.PublishWindowStartAt != nil {
		base.PublishWindowStartAt = override.PublishWindowStartAt
	}
	if override.PublishWindowEndAt != nil {
		base.PublishWindowEndAt = override.PublishWindowEndAt
	}
	return base
}

func campaignOptimizationProvenance(suggestion model.CampaignOptimizationSuggestion, attribution model.CampaignAttributionMetadata, userID string, now time.Time, summary model.CampaignReportSummary, clientMetadata map[string]any) map[string]any {
	return map[string]any{
		"source":                campaignOptimizationSourceVersion,
		"suggestionId":          suggestion.ID,
		"ruleId":                suggestion.RuleID,
		"action":                suggestion.Action,
		"appliedAt":             now.Format(time.RFC3339Nano),
		"appliedByUserId":       userID,
		"operatorNotes":         attribution.OperatorNotes,
		"requiresConfirmation":  true,
		"executionStateChanged": false,
		"sourceCalendarItemId":  suggestion.ProposedChange.SourceCalendarItemID,
		"sourceTopicId":         suggestion.ProposedChange.SourceTopicID,
		"sourceContentId":       suggestion.Target.ContentID,
		"sourcePublishJobId":    suggestion.Target.PublishJobID,
		"sourceMediaAccountId":  suggestion.Target.MediaAccountID,
		"evidence":              append([]string{}, suggestion.Evidence...),
		"reportSnapshot": map[string]any{
			"metricSnapshotCount": summary.AttributionReport.MetricSnapshotCount,
			"reportingWindowFrom": timePtrString(summary.AttributionReport.ReportingWindowFrom),
			"reportingWindowTo":   timePtrString(summary.AttributionReport.ReportingWindowTo),
		},
		"clientMetadata": sanitizeCampaignOptimizationMetadata(clientMetadata),
	}
}

func sanitizeCampaignOptimizationMetadata(metadata map[string]any) map[string]any {
	return sanitizeCampaignCopyMetadata(metadata)
}

func campaignOptimizationID(ruleID string, campaignID string, targetKind string, targetID string) string {
	stable := strings.Join([]string{ruleID, campaignID, targetKind, targetID}, "|")
	sum := sha1.Sum([]byte(stable))
	return "opt_" + strings.ReplaceAll(ruleID, ".", "_") + "_" + hex.EncodeToString(sum[:])[:12]
}

func campaignOptimizationSuggestionByID(items []model.CampaignOptimizationSuggestion, id string) (model.CampaignOptimizationSuggestion, bool) {
	for _, item := range items {
		if item.ID == id {
			return item, true
		}
	}
	return model.CampaignOptimizationSuggestion{}, false
}

func campaignOptimizationActionApplies(action model.CampaignOptimizationAction) bool {
	switch action {
	case model.CampaignOptimizationAddTopic, model.CampaignOptimizationPauseTopic, model.CampaignOptimizationRescheduleItem, model.CampaignOptimizationReuseTopic:
		return true
	default:
		return false
	}
}

func sortCampaignOptimizationSuggestions(items []model.CampaignOptimizationSuggestion) {
	severityRank := map[string]int{"critical": 0, "warning": 1, "info": 2}
	sort.SliceStable(items, func(i, j int) bool {
		if severityRank[items[i].Severity] != severityRank[items[j].Severity] {
			return severityRank[items[i].Severity] < severityRank[items[j].Severity]
		}
		if items[i].Confidence != items[j].Confidence {
			return items[i].Confidence > items[j].Confidence
		}
		if items[i].RuleID != items[j].RuleID {
			return items[i].RuleID < items[j].RuleID
		}
		return items[i].ID < items[j].ID
	})
}

func campaignOptimizationCalendarItemMap(items []model.CampaignCalendarItem, workspaceID string, campaignID string) map[string]model.CampaignCalendarItem {
	result := map[string]model.CampaignCalendarItem{}
	for _, item := range items {
		if item.WorkspaceID == workspaceID && item.CampaignID == campaignID {
			result[item.ID] = item
		}
	}
	return result
}

func campaignOptimizationTopicMap(input campaignReportInput) map[string]model.CampaignTopic {
	result := map[string]model.CampaignTopic{}
	for _, topic := range input.CampaignTopics {
		if topic.WorkspaceID == input.Campaign.WorkspaceID && topic.CampaignID == input.Campaign.ID {
			result[topic.ID] = topic
		}
	}
	return result
}

func campaignOptimizationCalendarItemIDs(items []model.CampaignCalendarItem) []string {
	ids := make([]string, 0, len(items))
	for _, item := range items {
		ids = append(ids, item.ID)
	}
	sort.Strings(ids)
	return ids
}

func timePtrString(value *time.Time) string {
	if value == nil {
		return ""
	}
	return value.UTC().Format(time.RFC3339Nano)
}
