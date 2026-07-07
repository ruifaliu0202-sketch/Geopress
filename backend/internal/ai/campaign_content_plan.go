package ai

import (
	"encoding/json"
	"fmt"
	"strings"
)

const (
	MaxCampaignContentPlanItems       = 10
	MaxCampaignContentPlanReferences  = 6
	MaxCampaignContentPlanTextRunes   = 700
	MaxCampaignContentPlanReasonRunes = 260
)

func BuildCampaignContentPlanPrompt(req CampaignContentPlanRequest) PromptTranscript {
	schema := CampaignContentPlanJSONSchema()
	system := strings.Join([]string{
		"你是 Geopress 的战役内容规划助手。",
		"你的任务是把已确认的 Campaign Brief、知识库上下文和账号资源编排成可执行内容计划。",
		"你只能使用系统提供的账号 ID 和知识库 ID；不能编造账号、渠道、知识库、数据库 ID、外部平台 ID 或发布任务。",
		"本节点只规划写什么、给谁看、发到哪些账号、依据什么、如何衡量；不要生成正文、不要创建排期、不要发布。",
		"必须输出严格 JSON 对象，不要输出 Markdown 代码块。",
	}, "\n")

	contextJSON, _ := json.MarshalIndent(map[string]any{
		"workspace": map[string]any{
			"id":       req.WorkspaceID,
			"name":     req.Workspace.Name,
			"type":     req.Workspace.Type,
			"industry": emptyAs(req.Workspace.Industry, "未设置"),
			"language": emptyAs(req.Workspace.Language, "zh-CN"),
			"tone":     emptyAs(req.Workspace.Tone, "专业、清晰、克制"),
		},
		"brief":            req.Brief,
		"knowledgeContext": req.KnowledgeContext,
		"accountResource":  req.AccountResource,
	}, "", "  ")

	user := fmt.Sprintf(`上下文 JSON：
%s

输出字段说明：
- plan.objective：沿用 Brief 的核心目标。
- plan.planningPeriod：沿用 Brief 周期；如果为空，给出“待确认周期”。
- plan.strategySummary：一句话说明本次内容编排策略。
- plan.items：每一项是一个可执行内容任务，不是正文。
- plan.risks：事实不足、账号资源不足、定位不匹配等风险。
- plan.assumptions：为了推进规划而采用的假设。
- warnings：模型输出层面的注意点。

约束：
- 顶层只能返回 plan、warnings。
- plan 必须包含 objective、planningPeriod、strategySummary、items、risks、assumptions。
- item 必须包含 clientId、title、angle、targetAudience、accountIds、platformFit、contentFormat、knowledgeReferences、suggestedPublishWindow、successMetric、status。
- item.accountIds 只能来自 accountResource.availableAccounts.accountId 或 accountResource.recommendedAccountIds。
- item.knowledgeReferences 只能来自 knowledgeContext.recommendedKnowledgeBaseIds 或 candidates.knowledgeBaseId。
- item.status 只允许 planned 或 idea。
- 所有数组字段必须返回数组，不能返回 null。
- 不要生成正文、contentId、publishScheduleId、publishJobId、外部平台链接或浏览器自动化字段。
- 内容任务保持实用且有界，最多 %d 条。`, string(contextJSON), MaxCampaignContentPlanItems)

	return PromptTranscript{System: system, User: user, Schema: schema}
}

func CampaignContentPlanJSONSchema() map[string]any {
	stringArray := map[string]any{"type": "array", "items": map[string]any{"type": "string"}}
	itemSchema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"clientId":               map[string]any{"type": "string"},
			"title":                  map[string]any{"type": "string"},
			"angle":                  map[string]any{"type": "string"},
			"targetAudience":         map[string]any{"type": "string"},
			"accountIds":             stringArray,
			"platformFit":            map[string]any{"type": "string"},
			"contentFormat":          map[string]any{"type": "string"},
			"knowledgeReferences":    stringArray,
			"suggestedPublishWindow": map[string]any{"type": "string"},
			"successMetric":          map[string]any{"type": "string"},
			"status":                 map[string]any{"type": "string", "enum": []string{"planned", "idea"}},
		},
		"required":             []string{"clientId", "title", "angle", "targetAudience", "accountIds", "platformFit", "contentFormat", "knowledgeReferences", "suggestedPublishWindow", "successMetric", "status"},
		"additionalProperties": false,
	}
	planSchema := map[string]any{
		"type": "object",
		"properties": map[string]any{
			"objective":       map[string]any{"type": "string"},
			"planningPeriod":  map[string]any{"type": "string"},
			"strategySummary": map[string]any{"type": "string"},
			"items":           map[string]any{"type": "array", "items": itemSchema},
			"risks":           stringArray,
			"assumptions":     stringArray,
		},
		"required":             []string{"objective", "planningPeriod", "strategySummary", "items", "risks", "assumptions"},
		"additionalProperties": false,
	}
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"plan":     planSchema,
			"warnings": stringArray,
		},
		"required":             []string{"plan", "warnings"},
		"additionalProperties": false,
	}
}

func ValidateCampaignContentPlanResult(result CampaignContentPlanResult, req CampaignContentPlanRequest) (CampaignContentPlanResult, error) {
	allowedAccounts := campaignContentPlanAllowedAccounts(req.AccountResource)
	fallbackAccounts := campaignContentPlanFallbackAccounts(req.AccountResource, allowedAccounts)
	allowedKnowledge := campaignContentPlanAllowedKnowledge(req.KnowledgeContext)
	fallbackKnowledge := campaignContentPlanFallbackKnowledge(req.KnowledgeContext, allowedKnowledge)

	result.Plan.Objective = truncateRunesString(strings.TrimSpace(result.Plan.Objective), MaxCampaignContentPlanTextRunes)
	if result.Plan.Objective == "" {
		result.Plan.Objective = truncateRunesString(strings.TrimSpace(req.Brief.Objective), MaxCampaignContentPlanTextRunes)
	}
	result.Plan.PlanningPeriod = truncateRunesString(strings.TrimSpace(result.Plan.PlanningPeriod), MaxCampaignContentPlanReasonRunes)
	if result.Plan.PlanningPeriod == "" {
		result.Plan.PlanningPeriod = emptyAs(strings.TrimSpace(req.Brief.Period), "待确认周期")
	}
	result.Plan.StrategySummary = truncateRunesString(strings.TrimSpace(result.Plan.StrategySummary), MaxCampaignContentPlanTextRunes)
	if result.Plan.StrategySummary == "" {
		result.Plan.StrategySummary = "围绕已确认目标、知识上下文和账号资源生成内容任务。"
	}
	result.Plan.Risks = capStrings(uniqueStrings(nonEmptyStrings(result.Plan.Risks)), MaxCampaignContentPlanReferences)
	result.Plan.Assumptions = capStrings(uniqueStrings(nonEmptyStrings(result.Plan.Assumptions)), MaxCampaignContentPlanReferences)
	result.Warnings = capStrings(uniqueStrings(nonEmptyStrings(result.Warnings)), MaxCampaignContentPlanReferences)

	if len(result.Plan.Items) == 0 {
		result.Plan.Items = campaignContentPlanFallbackItems(req, fallbackAccounts, fallbackKnowledge)
	}
	if len(result.Plan.Items) > MaxCampaignContentPlanItems {
		result.Plan.Items = result.Plan.Items[:MaxCampaignContentPlanItems]
	}

	for index := range result.Plan.Items {
		item := &result.Plan.Items[index]
		item.ClientID = strings.TrimSpace(item.ClientID)
		if item.ClientID == "" {
			item.ClientID = fmt.Sprintf("content_item_%d", index+1)
		}
		item.Title = truncateRunesString(strings.TrimSpace(item.Title), MaxCampaignContentPlanReasonRunes)
		if item.Title == "" {
			item.Title = campaignContentPlanFallbackTitle(req.Brief, index)
		}
		item.Angle = truncateRunesString(strings.TrimSpace(item.Angle), MaxCampaignContentPlanReasonRunes)
		if item.Angle == "" {
			item.Angle = "围绕目标痛点给出可执行建议。"
		}
		item.TargetAudience = truncateRunesString(strings.TrimSpace(item.TargetAudience), MaxCampaignContentPlanReasonRunes)
		if item.TargetAudience == "" {
			item.TargetAudience = emptyAs(indexedOrFirst(req.Brief.TargetAudiences, index), "目标受众")
		}
		item.AccountIDs = campaignContentPlanFilterIDs(item.AccountIDs, allowedAccounts)
		if len(item.AccountIDs) == 0 {
			item.AccountIDs = campaignContentPlanRoundRobinIDs(fallbackAccounts, index)
		}
		item.PlatformFit = truncateRunesString(strings.TrimSpace(item.PlatformFit), MaxCampaignContentPlanReasonRunes)
		if item.PlatformFit == "" {
			item.PlatformFit = campaignContentPlanPlatformFit(req.AccountResource, item.AccountIDs)
		}
		item.ContentFormat = strings.TrimSpace(item.ContentFormat)
		if item.ContentFormat == "" {
			item.ContentFormat = "article"
		}
		item.KnowledgeReferences = campaignContentPlanFilterIDs(item.KnowledgeReferences, allowedKnowledge)
		if len(item.KnowledgeReferences) == 0 {
			item.KnowledgeReferences = campaignContentPlanRoundRobinIDs(fallbackKnowledge, index)
		}
		item.SuggestedPublishWindow = truncateRunesString(strings.TrimSpace(item.SuggestedPublishWindow), MaxCampaignContentPlanReasonRunes)
		if item.SuggestedPublishWindow == "" {
			item.SuggestedPublishWindow = emptyAs(strings.TrimSpace(req.Brief.Period), "待排期确认")
		}
		item.SuccessMetric = truncateRunesString(strings.TrimSpace(item.SuccessMetric), MaxCampaignContentPlanReasonRunes)
		if item.SuccessMetric == "" {
			item.SuccessMetric = emptyAs(indexedOrFirst(req.Brief.SuccessMetrics, index), "互动、咨询或转化")
		}
		item.Status = strings.TrimSpace(item.Status)
		if item.Status != "planned" && item.Status != "idea" {
			item.Status = "planned"
		}
	}
	result.Plan.Items = campaignContentPlanDeduplicateClientIDs(result.Plan.Items)
	if len(result.Plan.Items) == 0 {
		return CampaignContentPlanResult{}, fmt.Errorf("campaign content plan items are empty")
	}
	if len(allowedAccounts) == 0 {
		result.Warnings = uniqueStrings(append(result.Warnings, "account_resource_empty: 当前没有已确认可用账号，内容计划未绑定账号。"))
	}
	if len(allowedKnowledge) == 0 {
		result.Warnings = uniqueStrings(append(result.Warnings, "knowledge_context_empty: 当前没有已确认知识库引用，内容计划缺少事实依据。"))
	}
	return result, nil
}

func campaignContentPlanAllowedAccounts(resource CampaignContentPlanAccountResource) map[string]bool {
	allowed := map[string]bool{}
	for _, candidate := range resource.AvailableAccounts {
		id := strings.TrimSpace(candidate.AccountID)
		if id != "" {
			allowed[id] = true
		}
	}
	return allowed
}

func campaignContentPlanFallbackAccounts(resource CampaignContentPlanAccountResource, allowed map[string]bool) []string {
	ids := []string{}
	for _, id := range resource.RecommendedAccountIDs {
		if allowed[strings.TrimSpace(id)] {
			ids = append(ids, strings.TrimSpace(id))
		}
	}
	if len(ids) == 0 {
		for _, candidate := range resource.AvailableAccounts {
			if allowed[strings.TrimSpace(candidate.AccountID)] {
				ids = append(ids, strings.TrimSpace(candidate.AccountID))
			}
		}
	}
	return uniqueStrings(ids)
}

func campaignContentPlanAllowedKnowledge(context CampaignContentPlanKnowledgeContext) map[string]bool {
	allowed := map[string]bool{}
	for _, id := range context.RecommendedKnowledgeBaseIDs {
		id = strings.TrimSpace(id)
		if id != "" {
			allowed[id] = true
		}
	}
	for _, candidate := range context.Candidates {
		id := strings.TrimSpace(candidate.KnowledgeBaseID)
		if id != "" {
			allowed[id] = true
		}
	}
	return allowed
}

func campaignContentPlanFallbackKnowledge(context CampaignContentPlanKnowledgeContext, allowed map[string]bool) []string {
	ids := []string{}
	for _, id := range context.RecommendedKnowledgeBaseIDs {
		id = strings.TrimSpace(id)
		if allowed[id] {
			ids = append(ids, id)
		}
	}
	if len(ids) == 0 {
		for _, candidate := range context.Candidates {
			id := strings.TrimSpace(candidate.KnowledgeBaseID)
			if allowed[id] {
				ids = append(ids, id)
			}
		}
	}
	return uniqueStrings(ids)
}

func campaignContentPlanFilterIDs(ids []string, allowed map[string]bool) []string {
	filtered := []string{}
	for _, id := range uniqueStrings(nonEmptyStrings(ids)) {
		if allowed[strings.TrimSpace(id)] {
			filtered = append(filtered, strings.TrimSpace(id))
		}
	}
	return filtered
}

func campaignContentPlanRoundRobinIDs(ids []string, index int) []string {
	if len(ids) == 0 {
		return []string{}
	}
	return []string{ids[index%len(ids)]}
}

func campaignContentPlanDeduplicateClientIDs(items []CampaignContentPlanItem) []CampaignContentPlanItem {
	seen := map[string]int{}
	for index := range items {
		id := items[index].ClientID
		if seen[id] > 0 {
			items[index].ClientID = fmt.Sprintf("%s_%d", id, seen[id]+1)
		}
		seen[id]++
	}
	return items
}

func campaignContentPlanFallbackItems(req CampaignContentPlanRequest, accountIDs []string, knowledgeIDs []string) []CampaignContentPlanItem {
	count := 3
	if len(req.Brief.Products)+len(req.Brief.TargetAudiences) <= 1 {
		count = 2
	}
	items := make([]CampaignContentPlanItem, 0, count)
	for index := 0; index < count; index++ {
		items = append(items, CampaignContentPlanItem{
			ClientID:               fmt.Sprintf("content_item_%d", index+1),
			Title:                  campaignContentPlanFallbackTitle(req.Brief, index),
			Angle:                  "基于已确认知识上下文回应目标受众的关键问题。",
			TargetAudience:         emptyAs(indexedOrFirst(req.Brief.TargetAudiences, index), "目标受众"),
			AccountIDs:             campaignContentPlanRoundRobinIDs(accountIDs, index),
			PlatformFit:            campaignContentPlanPlatformFit(req.AccountResource, campaignContentPlanRoundRobinIDs(accountIDs, index)),
			ContentFormat:          "article",
			KnowledgeReferences:    campaignContentPlanRoundRobinIDs(knowledgeIDs, index),
			SuggestedPublishWindow: emptyAs(req.Brief.Period, "待排期确认"),
			SuccessMetric:          emptyAs(indexedOrFirst(req.Brief.SuccessMetrics, index), "互动、咨询或转化"),
			Status:                 "planned",
		})
	}
	return items
}

func campaignContentPlanFallbackTitle(brief CampaignGoalBrief, index int) string {
	product := indexedOrFirst(brief.Products, index)
	audience := indexedOrFirst(brief.TargetAudiences, index)
	if product != "" && audience != "" {
		return fmt.Sprintf("%s给%s的行动建议", product, audience)
	}
	if product != "" {
		return fmt.Sprintf("%s推广内容方向 %d", product, index+1)
	}
	if audience != "" {
		return fmt.Sprintf("%s关注的核心问题 %d", audience, index+1)
	}
	return fmt.Sprintf("战役内容任务 %d", index+1)
}

func campaignContentPlanPlatformFit(resource CampaignContentPlanAccountResource, accountIDs []string) string {
	if len(accountIDs) == 0 {
		return "未绑定账号，需后续确认发布平台。"
	}
	names := []string{}
	for _, id := range accountIDs {
		for _, candidate := range resource.AvailableAccounts {
			if candidate.AccountID == id {
				names = append(names, emptyAs(candidate.PlatformName, candidate.PlatformType))
			}
		}
	}
	names = uniqueStrings(nonEmptyStrings(names))
	if len(names) == 0 {
		return "适配已选账号的常规内容形态。"
	}
	return "适配 " + strings.Join(names, "、") + " 的账号定位与内容形态。"
}
