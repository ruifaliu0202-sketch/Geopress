package handler

import (
	"fmt"
	"math"
	"sort"
	"strings"
	"time"

	"geopress/backend/internal/domain"
	"geopress/backend/internal/model"
)

const (
	campaignAccountReadinessReady      = "ready"
	campaignAccountReadinessNeedsSetup = "needs_setup"
	campaignAccountReadinessBlocked    = "blocked"

	campaignAccountRecommendedActionContinue       = "continue"
	campaignAccountRecommendedActionReviewAccounts = "review_accounts"
	campaignAccountRecommendedActionConnectAccount = "connect_account"
)

type campaignAccountResourceTool struct {
	now time.Time
}

type campaignAccountResourceScanInput struct {
	WorkspaceID      string
	Brief            model.CampaignGoalBrief
	KnowledgeContext map[string]any
	Accounts         []model.MediaAccountMatrixItem
}

type campaignAccountResourceCandidate struct {
	Account            model.MediaAccount                `json:"account"`
	Platform           model.MediaPlatform               `json:"platform"`
	LatestSnapshot     *model.MediaAccountMetricSnapshot `json:"latestSnapshot,omitempty"`
	ContentMetricCount int                               `json:"contentMetricCount"`
	DataFreshness      string                            `json:"dataFreshness"`
	Score              float64                           `json:"score"`
	Recommended        bool                              `json:"recommended"`
	Publishable        bool                              `json:"publishable"`
	Reasons            []string                          `json:"reasons"`
	Warnings           []string                          `json:"warnings"`
}

type campaignAccountReadinessAssessment struct {
	Status            string   `json:"status"`
	Confidence        float64  `json:"confidence"`
	RecommendedAction string   `json:"recommendedAction"`
	Reasons           []string `json:"reasons"`
	Blocking          bool     `json:"blocking"`
}

type campaignAccountResourceScanResult struct {
	ToolName              string                             `json:"toolName"`
	AvailableAccounts     []campaignAccountResourceCandidate `json:"availableAccounts"`
	RecommendedAccountIDs []string                           `json:"recommendedAccountIds"`
	BlockedAccounts       []campaignAccountResourceCandidate `json:"blockedAccounts"`
	Readiness             campaignAccountReadinessAssessment `json:"readiness"`
	Summary               string                             `json:"summary"`
	Warnings              []string                           `json:"warnings"`
}

func newCampaignAccountResourceTool(now time.Time) campaignAccountResourceTool {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	return campaignAccountResourceTool{now: now}
}

func (tool campaignAccountResourceTool) Scan(input campaignAccountResourceScanInput) campaignAccountResourceScanResult {
	candidates := make([]campaignAccountResourceCandidate, 0, len(input.Accounts))
	for _, item := range input.Accounts {
		candidate := tool.scoreAccount(input.Brief, item)
		candidates = append(candidates, candidate)
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].Publishable != candidates[j].Publishable {
			return candidates[i].Publishable
		}
		if candidates[i].Score != candidates[j].Score {
			return candidates[i].Score > candidates[j].Score
		}
		return candidates[i].Account.Name < candidates[j].Account.Name
	})

	available := make([]campaignAccountResourceCandidate, 0, len(candidates))
	blocked := make([]campaignAccountResourceCandidate, 0)
	recommendedIDs := []string{}
	for index, candidate := range candidates {
		if candidate.Publishable {
			if index < 5 && candidate.Score >= 0.45 {
				candidate.Recommended = true
				recommendedIDs = append(recommendedIDs, candidate.Account.ID)
			}
			available = append(available, candidate)
			continue
		}
		blocked = append(blocked, candidate)
	}
	if len(recommendedIDs) == 0 {
		for index := range available {
			if index >= 3 {
				break
			}
			available[index].Recommended = true
			recommendedIDs = append(recommendedIDs, available[index].Account.ID)
		}
	}

	readiness := assessCampaignAccountReadiness(available, blocked, recommendedIDs)
	warnings := campaignAccountScanWarnings(len(input.Accounts), available, blocked, readiness)
	return campaignAccountResourceScanResult{
		ToolName:              "workspace.media_accounts.scan",
		AvailableAccounts:     available,
		RecommendedAccountIDs: recommendedIDs,
		BlockedAccounts:       blocked,
		Readiness:             readiness,
		Summary:               campaignAccountScanSummary(available, blocked, readiness),
		Warnings:              warnings,
	}
}

func (tool campaignAccountResourceTool) scoreAccount(brief model.CampaignGoalBrief, item model.MediaAccountMatrixItem) campaignAccountResourceCandidate {
	account := item.Account
	platform := item.Platform
	platform.EnsureCapabilities()
	if item.DataFreshness == "" {
		item.DataFreshness = accountSnapshotFreshness(account)
	}

	score := 0.0
	reasons := []string{}
	warnings := append([]string{}, item.Warnings...)
	publishable := true

	if platform.ID == "" || !platform.Enabled {
		publishable = false
		warnings = append(warnings, "media_platform_unavailable: 平台不存在或已停用。")
	} else {
		score += 0.12
	}
	if campaignAccountPlatformCanPublish(platform) {
		score += 0.18
		reasons = append(reasons, "平台支持内容发布能力。")
	} else {
		publishable = false
		warnings = append(warnings, "publish_capability_missing: 平台未声明可发布内容能力。")
	}
	if strings.TrimSpace(account.Status) == "connected" {
		score += 0.22
		reasons = append(reasons, "账号已完成授权连接。")
	} else {
		publishable = false
		warnings = append(warnings, "authorization_required: 账号尚未完成授权。")
	}
	switch strings.TrimSpace(account.HealthStatus) {
	case "healthy", "":
		score += 0.14
	case "warning", "limited":
		score += 0.06
		warnings = append(warnings, "account_health_warning: 账号健康状态需要关注。")
	case "needs_authorization", "expired":
		publishable = false
		warnings = append(warnings, "account_health_blocked: 账号健康状态阻止自动编排。")
	default:
		warnings = append(warnings, "account_health_unknown: 账号健康状态未知。")
	}

	fitScore, fitReasons := campaignAccountBriefFitScore(brief, account, platform)
	score += fitScore * 0.24
	reasons = append(reasons, fitReasons...)

	freshnessScore, freshnessWarning := campaignAccountFreshnessScore(item.DataFreshness)
	score += freshnessScore * 0.06
	if freshnessWarning != "" {
		warnings = append(warnings, freshnessWarning)
	}

	if item.LatestSnapshot != nil {
		score += campaignAccountSnapshotScore(*item.LatestSnapshot) * 0.04
		reasons = append(reasons, "存在账号矩阵指标快照。")
	}
	if strings.TrimSpace(account.OperatingRole) == "primary" {
		score += 0.03
	}
	if strings.TrimSpace(account.Positioning) != "" || strings.TrimSpace(account.TargetAudience) != "" {
		score += 0.03
	}

	score = roundFloat(clampFloat(score, 0, 1), 4)
	return campaignAccountResourceCandidate{
		Account:            account,
		Platform:           platform,
		LatestSnapshot:     item.LatestSnapshot,
		ContentMetricCount: item.ContentMetricCount,
		DataFreshness:      item.DataFreshness,
		Score:              score,
		Publishable:        publishable,
		Reasons:            uniqueStrings(cleanKeywords(reasons)),
		Warnings:           uniqueStrings(cleanKeywords(warnings)),
	}
}

func campaignAccountPlatformCanPublish(platform model.MediaPlatform) bool {
	platform.EnsureCapabilities()
	if platform.Capabilities.HasCapability(domain.ConnectorCapabilityContentPublish) {
		return true
	}
	if platform.SupportsArticle || platform.SupportsImage {
		return true
	}
	for _, format := range platform.Capabilities.ContentFormats {
		if strings.TrimSpace(format) != "" {
			return true
		}
	}
	return false
}

func campaignAccountBriefFitScore(brief model.CampaignGoalBrief, account model.MediaAccount, platform model.MediaPlatform) (float64, []string) {
	haystack := strings.ToLower(strings.Join([]string{
		account.Name,
		account.Persona,
		account.Positioning,
		account.TargetAudience,
		strings.Join(account.ContentCategories, " "),
		platform.Name,
		platform.Type,
	}, " "))
	if strings.TrimSpace(haystack) == "" {
		return 0.2, nil
	}

	score := 0.0
	reasons := []string{}
	productCoverage := campaignKnowledgeFieldCoverage(haystack, brief.Products)
	audienceCoverage := campaignKnowledgeFieldCoverage(haystack, brief.TargetAudiences)
	objectiveCoverage := campaignKnowledgeFieldCoverage(haystack, []string{brief.Objective})
	successCoverage := campaignKnowledgeFieldCoverage(haystack, brief.SuccessMetrics)
	score += productCoverage * 0.28
	score += audienceCoverage * 0.32
	score += objectiveCoverage * 0.25
	score += successCoverage * 0.15
	if productCoverage > 0 {
		reasons = append(reasons, "账号定位或分类与产品信息有匹配。")
	}
	if audienceCoverage > 0 {
		reasons = append(reasons, "账号定位或受众与目标人群有匹配。")
	}
	if score == 0 && (strings.TrimSpace(account.Positioning) != "" || len(account.ContentCategories) > 0) {
		score = 0.25
		reasons = append(reasons, "账号已有定位信息，但与 Brief 的文本匹配较弱。")
	}
	if score == 0 {
		score = 0.12
	}
	return clampFloat(score, 0, 1), reasons
}

func campaignAccountFreshnessScore(freshness string) (float64, string) {
	switch strings.TrimSpace(freshness) {
	case "fresh":
		return 1, ""
	case "stale":
		return 0.65, "metrics_stale: 账号矩阵数据不是最新，但仍可用于初步规划。"
	case "expired":
		return 0.25, "metrics_expired: 账号矩阵数据已过期。"
	default:
		return 0.15, "metrics_missing: 账号矩阵数据缺失。"
	}
}

func campaignAccountSnapshotScore(snapshot model.MediaAccountMetricSnapshot) float64 {
	score := 0.0
	if snapshot.FollowerCount > 0 {
		score += math.Min(math.Log10(float64(snapshot.FollowerCount)+1)/5, 1) * 0.55
	}
	if snapshot.ContentCount > 0 {
		score += 0.20
	}
	if snapshot.EngagementRate > 0 {
		score += math.Min(snapshot.EngagementRate/0.1, 1) * 0.25
	}
	return clampFloat(score, 0, 1)
}

func assessCampaignAccountReadiness(available []campaignAccountResourceCandidate, blocked []campaignAccountResourceCandidate, recommendedIDs []string) campaignAccountReadinessAssessment {
	usableCount := len(available)
	recommendedCount := len(recommendedIDs)
	bestScore := 0.0
	if len(available) > 0 {
		bestScore = available[0].Score
	}

	confidence := 0.0
	if usableCount > 0 {
		confidence += 0.45
	}
	if recommendedCount > 0 {
		confidence += 0.20
	}
	confidence += clampFloat(bestScore, 0, 1) * 0.25
	if usableCount >= 2 {
		confidence += 0.10
	}
	confidence = clampFloat(confidence, 0, 1)

	status := campaignAccountReadinessBlocked
	recommendedAction := campaignAccountRecommendedActionConnectAccount
	blocking := true
	reasons := []string{}
	switch {
	case usableCount == 0:
		reasons = append(reasons, "没有可用于当前战役的已授权发布账号。")
	case confidence >= 0.7:
		status = campaignAccountReadinessReady
		recommendedAction = campaignAccountRecommendedActionContinue
		blocking = false
		reasons = append(reasons, fmt.Sprintf("已找到 %d 个可发布账号，其中 %d 个进入推荐范围。", usableCount, recommendedCount))
	case confidence >= 0.45:
		status = campaignAccountReadinessNeedsSetup
		recommendedAction = campaignAccountRecommendedActionReviewAccounts
		blocking = false
		reasons = append(reasons, "存在可发布账号，但账号定位、指标或匹配度需要人工确认。")
	default:
		status = campaignAccountReadinessNeedsSetup
		recommendedAction = campaignAccountRecommendedActionReviewAccounts
		blocking = false
		reasons = append(reasons, "账号可用性较弱，建议确认账号选择或先补齐账号信息。")
	}
	if len(blocked) > 0 {
		reasons = append(reasons, fmt.Sprintf("%d 个账号因授权、健康或平台能力问题被排除。", len(blocked)))
	}
	return campaignAccountReadinessAssessment{
		Status:            status,
		Confidence:        roundFloat(confidence, 4),
		RecommendedAction: recommendedAction,
		Reasons:           uniqueStrings(reasons),
		Blocking:          blocking,
	}
}

func campaignAccountScanWarnings(total int, available []campaignAccountResourceCandidate, blocked []campaignAccountResourceCandidate, readiness campaignAccountReadinessAssessment) []string {
	warnings := []string{}
	if total == 0 {
		warnings = append(warnings, "media_accounts_empty: 当前工作区没有自媒体账号。")
	}
	if len(available) == 0 && len(blocked) > 0 {
		warnings = append(warnings, "media_accounts_blocked: 工作区账号存在，但没有可发布账号。")
	}
	if readiness.Status == campaignAccountReadinessNeedsSetup {
		warnings = append(warnings, "media_accounts_need_review: 推荐账号可用性需要人工确认。")
	}
	return uniqueStrings(warnings)
}

func campaignAccountScanSummary(available []campaignAccountResourceCandidate, blocked []campaignAccountResourceCandidate, readiness campaignAccountReadinessAssessment) string {
	switch readiness.Status {
	case campaignAccountReadinessReady:
		return fmt.Sprintf("已扫描账号资源，找到 %d 个可发布账号，可进入内容规划。", len(available))
	case campaignAccountReadinessNeedsSetup:
		return fmt.Sprintf("已扫描账号资源，找到 %d 个可发布账号，但建议先确认账号选择。", len(available))
	default:
		if len(blocked) > 0 {
			return "已扫描账号资源，但现有账号均不可直接用于发布。"
		}
		return "当前工作区没有可用于战役编排的自媒体账号。"
	}
}

func campaignAccountResourceOutput(result campaignAccountResourceScanResult) map[string]any {
	return map[string]any{
		"toolName":              result.ToolName,
		"availableAccounts":     result.AvailableAccounts,
		"recommendedAccountIds": result.RecommendedAccountIDs,
		"blockedAccounts":       result.BlockedAccounts,
		"readiness":             result.Readiness,
		"summary":               result.Summary,
		"warnings":              result.Warnings,
	}
}

func campaignAccountReadinessFromAny(value any) campaignAccountReadinessAssessment {
	switch typed := value.(type) {
	case campaignAccountReadinessAssessment:
		return normalizeCampaignAccountReadiness(typed)
	case map[string]any:
		assessment := campaignAccountReadinessAssessment{}
		if status, ok := typed["status"].(string); ok {
			assessment.Status = status
		}
		if confidence, ok := typed["confidence"].(float64); ok {
			assessment.Confidence = confidence
		}
		if action, ok := typed["recommendedAction"].(string); ok {
			assessment.RecommendedAction = action
		}
		if blocking, ok := typed["blocking"].(bool); ok {
			assessment.Blocking = blocking
		}
		if reasons, ok := typed["reasons"].([]any); ok {
			for _, reason := range reasons {
				if text, ok := reason.(string); ok && strings.TrimSpace(text) != "" {
					assessment.Reasons = append(assessment.Reasons, text)
				}
			}
		}
		if reasons, ok := typed["reasons"].([]string); ok {
			assessment.Reasons = append([]string{}, reasons...)
		}
		return normalizeCampaignAccountReadiness(assessment)
	default:
		return normalizeCampaignAccountReadiness(campaignAccountReadinessAssessment{})
	}
}

func normalizeCampaignAccountReadiness(value campaignAccountReadinessAssessment) campaignAccountReadinessAssessment {
	switch strings.TrimSpace(value.Status) {
	case campaignAccountReadinessReady, campaignAccountReadinessNeedsSetup, campaignAccountReadinessBlocked:
	default:
		value.Status = campaignAccountReadinessBlocked
	}
	value.Confidence = clampFloat(value.Confidence, 0, 1)
	switch strings.TrimSpace(value.RecommendedAction) {
	case campaignAccountRecommendedActionContinue, campaignAccountRecommendedActionReviewAccounts, campaignAccountRecommendedActionConnectAccount:
	default:
		if value.Status == campaignAccountReadinessReady {
			value.RecommendedAction = campaignAccountRecommendedActionContinue
		} else if value.Status == campaignAccountReadinessNeedsSetup {
			value.RecommendedAction = campaignAccountRecommendedActionReviewAccounts
		} else {
			value.RecommendedAction = campaignAccountRecommendedActionConnectAccount
		}
	}
	value.Reasons = uniqueStrings(cleanKeywords(value.Reasons))
	value.Blocking = value.Status == campaignAccountReadinessBlocked
	return value
}

func campaignAccountContinueLabel(value any) string {
	readiness := campaignAccountReadinessFromAny(value)
	switch readiness.Status {
	case campaignAccountReadinessReady:
		return "继续"
	case campaignAccountReadinessNeedsSetup:
		return "继续但建议确认账号"
	default:
		return "继续但账号资源不足"
	}
}
