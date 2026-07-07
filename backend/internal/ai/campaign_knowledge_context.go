package ai

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

const (
	MaxCampaignKnowledgeQueries         = 8
	MaxCampaignKnowledgeCandidates      = 8
	MaxCampaignKnowledgeEvidencePerBase = 3
	MaxCampaignKnowledgeTextRunes       = 600
	MaxCampaignKnowledgeReasonRunes     = 260
)

func BuildCampaignKnowledgeRetrievalPlanPrompt(req CampaignKnowledgeRetrievalPlanRequest) PromptTranscript {
	schema := CampaignKnowledgeRetrievalPlanJSONSchema()
	system := strings.Join([]string{
		"你是 Geopress 的战役知识检索规划助手。",
		"你的任务是把已确认的 Campaign Brief 转成稳定的检索计划，供后端在租户权限内查询工作区知识库。",
		"你只能规划查询词，不能声称已经读取知识库，也不能输出知识库 ID、账号、渠道或发布计划。",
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
		"brief": req.Brief,
	}, "", "  ")

	user := fmt.Sprintf(`上下文 JSON：
%s

输出字段说明：
- plan.intent：一句话说明这次知识库检索要支持的业务判断。
- plan.semanticQueries：适合语义检索的短句，围绕目标、受众、产品和成功指标。
- plan.keywordQueries：适合关键词过滤的词或短语。
- warnings：仅放检索计划本身的注意点。

约束：
- 顶层只能返回 plan、warnings。
- plan 必须包含 intent、semanticQueries、keywordQueries。
- 所有数组字段必须返回数组，不能返回 null。
- 不要输出 knowledgeBaseIds、channels、mediaAccounts、platforms 或发布排期。
- 查询词要少而稳，最多 %d 个。`, string(contextJSON), MaxCampaignKnowledgeQueries)

	return PromptTranscript{System: system, User: user, Schema: schema}
}

func BuildCampaignKnowledgeContextPrompt(req CampaignKnowledgeContextRequest) PromptTranscript {
	schema := CampaignKnowledgeContextJSONSchema()
	system := strings.Join([]string{
		"你是 Geopress 的战役知识上下文选择助手。",
		"后端已经按租户权限、知识库可用状态和检索计划返回候选知识库；你只能基于候选集解释推荐。",
		"你不能编造候选集中不存在的知识库 ID，也不能把证据片段当作已验证的外部事实。",
		"你的输出用于让用户选择知识库上下文，不选择渠道、不选择账号、不创建战役。",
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
		"brief":      req.Brief,
		"plan":       req.Plan,
		"candidates": req.Candidates,
	}, "", "  ")

	user := fmt.Sprintf(`上下文 JSON：
%s

输出字段说明：
- recommendedKnowledgeBaseIds：从 candidates 中选择最适合当前战役的 knowledgeBaseId，按推荐优先级排序。
- recommendations：逐项解释为什么推荐该知识库；knowledgeBaseId 必须来自 candidates。
- summary：用一句话说明整体知识上下文是否足够支撑下一步编排。
- warnings：候选为空、证据不足、匹配很弱等风险。

约束：
- 顶层只能返回 recommendedKnowledgeBaseIds、recommendations、summary、warnings。
- 不要输出候选集中不存在的 knowledgeBaseId。
- 不要新增 facts，不要生成内容计划、渠道、账号、排期。
- recommendations 最多 %d 项，每条 reason 不超过 %d 字。`, string(contextJSON), MaxCampaignKnowledgeCandidates, MaxCampaignKnowledgeReasonRunes)

	return PromptTranscript{System: system, User: user, Schema: schema}
}

func CampaignKnowledgeRetrievalPlanJSONSchema() map[string]any {
	stringArray := map[string]any{"type": "array", "items": map[string]any{"type": "string"}}
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"plan": map[string]any{
				"type": "object",
				"properties": map[string]any{
					"intent":          map[string]any{"type": "string"},
					"semanticQueries": stringArray,
					"keywordQueries":  stringArray,
				},
				"required":             []string{"intent", "semanticQueries", "keywordQueries"},
				"additionalProperties": false,
			},
			"warnings": stringArray,
		},
		"required":             []string{"plan", "warnings"},
		"additionalProperties": false,
	}
}

func CampaignKnowledgeContextJSONSchema() map[string]any {
	stringArray := map[string]any{"type": "array", "items": map[string]any{"type": "string"}}
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"recommendedKnowledgeBaseIds": stringArray,
			"recommendations": map[string]any{
				"type": "array",
				"items": map[string]any{
					"type": "object",
					"properties": map[string]any{
						"knowledgeBaseId": map[string]any{"type": "string"},
						"reason":          map[string]any{"type": "string"},
					},
					"required":             []string{"knowledgeBaseId", "reason"},
					"additionalProperties": false,
				},
			},
			"summary":  map[string]any{"type": "string"},
			"warnings": stringArray,
		},
		"required":             []string{"recommendedKnowledgeBaseIds", "recommendations", "summary", "warnings"},
		"additionalProperties": false,
	}
}

func ValidateCampaignKnowledgeRetrievalPlanResult(result CampaignKnowledgeRetrievalPlanResult) CampaignKnowledgeRetrievalPlanResult {
	result.Plan.Intent = truncateRunesString(strings.TrimSpace(result.Plan.Intent), MaxCampaignKnowledgeTextRunes)
	result.Plan.SemanticQueries = capStrings(uniqueStrings(nonEmptyStrings(result.Plan.SemanticQueries)), MaxCampaignKnowledgeQueries)
	result.Plan.KeywordQueries = capStrings(uniqueStrings(nonEmptyStrings(result.Plan.KeywordQueries)), MaxCampaignKnowledgeQueries)
	result.Warnings = capStrings(uniqueStrings(nonEmptyStrings(result.Warnings)), MaxCampaignKnowledgeQueries)
	return result
}

func ValidateCampaignKnowledgeContextResult(result CampaignKnowledgeContextResult, candidates []CampaignKnowledgeCandidate) CampaignKnowledgeContextResult {
	allowed := map[string]CampaignKnowledgeCandidate{}
	for _, candidate := range candidates {
		id := strings.TrimSpace(candidate.KnowledgeBaseID)
		if id != "" {
			allowed[id] = candidate
		}
	}

	recommendedIDs := make([]string, 0, len(result.Recommendations)+len(result.RecommendedKnowledgeBaseIDs))
	recommendedIDs = append(recommendedIDs, result.RecommendedKnowledgeBaseIDs...)
	for _, recommendation := range result.Recommendations {
		recommendedIDs = append(recommendedIDs, recommendation.KnowledgeBaseID)
	}
	recommendedIDs = uniqueStrings(nonEmptyStrings(recommendedIDs))

	recommendationsByID := map[string]CampaignKnowledgeRecommendation{}
	for _, recommendation := range result.Recommendations {
		id := strings.TrimSpace(recommendation.KnowledgeBaseID)
		if _, ok := allowed[id]; !ok {
			continue
		}
		reason := truncateRunesString(strings.TrimSpace(recommendation.Reason), MaxCampaignKnowledgeReasonRunes)
		if reason == "" {
			reason = "与当前战役目标、受众或产品信息相关。"
		}
		recommendationsByID[id] = CampaignKnowledgeRecommendation{KnowledgeBaseID: id, Reason: reason}
	}

	filteredIDs := []string{}
	for _, id := range recommendedIDs {
		if _, ok := allowed[id]; !ok {
			continue
		}
		filteredIDs = append(filteredIDs, id)
		if _, ok := recommendationsByID[id]; !ok {
			recommendationsByID[id] = CampaignKnowledgeRecommendation{KnowledgeBaseID: id, Reason: "后端检索结果显示该知识库与当前战役目标相关。"}
		}
		if len(filteredIDs) >= MaxCampaignKnowledgeCandidates {
			break
		}
	}

	result.RecommendedKnowledgeBaseIDs = filteredIDs
	result.Recommendations = make([]CampaignKnowledgeRecommendation, 0, len(filteredIDs))
	for _, id := range filteredIDs {
		result.Recommendations = append(result.Recommendations, recommendationsByID[id])
	}
	result.Summary = truncateRunesString(strings.TrimSpace(result.Summary), MaxCampaignKnowledgeTextRunes)
	if result.Summary == "" {
		if len(candidates) == 0 {
			result.Summary = "当前没有检索到可用知识库上下文。"
		} else {
			result.Summary = "已基于后端候选知识库生成推荐。"
		}
	}
	result.Warnings = capStrings(uniqueStrings(nonEmptyStrings(result.Warnings)), MaxCampaignKnowledgeQueries)
	if len(candidates) == 0 {
		result.Warnings = uniqueStrings(append(result.Warnings, "workspace_knowledge_empty: 当前没有可用于该战役的知识库候选。"))
	}
	return result
}

func SortCampaignKnowledgeCandidates(candidates []CampaignKnowledgeCandidate) []CampaignKnowledgeCandidate {
	items := append([]CampaignKnowledgeCandidate{}, candidates...)
	sort.SliceStable(items, func(i, j int) bool {
		if items[i].Score != items[j].Score {
			return items[i].Score > items[j].Score
		}
		return items[i].KnowledgeBaseName < items[j].KnowledgeBaseName
	})
	if len(items) > MaxCampaignKnowledgeCandidates {
		items = items[:MaxCampaignKnowledgeCandidates]
	}
	return items
}
