package ai

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"
)

const (
	MaxCampaignGoalBriefListItems = 8
	MaxCampaignGoalBriefTextRunes = 600
)

func BuildCampaignGoalBriefPrompt(req CampaignGoalBriefRequest) PromptTranscript {
	schema := CampaignGoalBriefJSONSchema()
	system := strings.Join([]string{
		"你是 Geopress 的战役目标理解助手。",
		"你的任务是把用户输入的自然语言推广目标，拆解成稳定的结构化 Campaign Brief。",
		"第一节点只处理目标理解，不选择渠道、不选择账号、不检查账号可用性，也不创建战役。",
		"如果用户提到渠道或账号，只把它当作上下文线索，不要输出到结构化字段；渠道和账号由后续系统事实扫描与用户交互选择。",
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
		"userGoalInput": req.GoalInput,
	}, "", "  ")

	user := fmt.Sprintf(`上下文 JSON：
%s

输出字段说明：
- objective：一句话概括用户真正想完成的推广目标。
- targetAudiences：目标受众、人群、角色或客户类型。
- products：被推广的产品、服务、课程、活动、品牌或内容资产。
- period：周期/时间范围；如果用户未说明，返回空字符串。
- successMetrics：衡量成功的业务指标，例如报名、咨询、转化、线索、访问、私信、互动、复购。

约束：
- 顶层只能返回 brief、warnings。
- brief 必须包含 objective、targetAudiences、products、period、successMetrics。
- 所有数组字段必须返回数组，不能返回 null。
- 不要输出 channels、mediaAccounts、platforms、accountIds、knowledgeBaseIds 或发布排期。
- 不要编造用户没有提供的事实；不确定的内容后续由系统事实扫描节点处理。
- 每个数组最多 %d 项。`, string(contextJSON), MaxCampaignGoalBriefListItems)

	return PromptTranscript{System: system, User: user, Schema: schema}
}

func BuildCampaignGoalBriefValidationPrompt(req CampaignGoalBriefValidationRequest) PromptTranscript {
	schema := CampaignGoalBriefValidationJSONSchema()
	system := strings.Join([]string{
		"你是 Geopress 的战役目标 Brief 校验助手。",
		"你的任务是检查用户编辑后的 Campaign Brief 是否仍然表达原始目标，并按 Schema 返回规范化结果。",
		"第一节点只校验目标理解，不选择渠道、不选择账号、不检查账号可用性，也不创建战役。",
		"如果 Brief 中混入渠道、账号或发布任务信息，把它移除或记录为问题；渠道和账号由后续系统事实扫描处理。",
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
		"originalGoalInput": req.OriginalGoalInput,
		"editedBrief":       req.Brief,
	}, "", "  ")

	user := fmt.Sprintf(`上下文 JSON：
%s

校验要求：
- 如果 Brief 能支持后续战役工作流，valid 返回 true。
- 如果 objective 为空、产品/受众/成功指标全部缺失，或者 Brief 与原始目标明显冲突，valid 返回 false，并在 issues 说明。
- brief 字段返回清洗后的 Brief：去掉空项、重复项、渠道/账号/排期内容，保留用户修正后的有效目标信息。
- 所有数组字段必须返回数组，不能返回 null。
- 不要生成 channels、mediaAccounts、platforms、accountIds、knowledgeBaseIds 或发布排期。
- 每个数组最多 %d 项。`, string(contextJSON), MaxCampaignGoalBriefListItems)

	return PromptTranscript{System: system, User: user, Schema: schema}
}

func CampaignGoalBriefJSONSchema() map[string]any {
	briefSchema := campaignGoalBriefSchema()
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"brief":    briefSchema,
			"warnings": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
		},
		"required":             []string{"brief", "warnings"},
		"additionalProperties": false,
	}
}

func CampaignGoalBriefValidationJSONSchema() map[string]any {
	briefSchema := campaignGoalBriefSchema()
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"valid":    map[string]any{"type": "boolean"},
			"brief":    briefSchema,
			"issues":   map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
			"warnings": map[string]any{"type": "array", "items": map[string]any{"type": "string"}},
		},
		"required":             []string{"valid", "brief", "issues", "warnings"},
		"additionalProperties": false,
	}
}

func campaignGoalBriefSchema() map[string]any {
	stringArray := map[string]any{"type": "array", "items": map[string]any{"type": "string"}}
	return map[string]any{
		"type": "object",
		"properties": map[string]any{
			"objective":       map[string]any{"type": "string"},
			"targetAudiences": stringArray,
			"products":        stringArray,
			"period":          map[string]any{"type": "string"},
			"successMetrics":  stringArray,
		},
		"required":             []string{"objective", "targetAudiences", "products", "period", "successMetrics"},
		"additionalProperties": false,
	}
}

func ValidateCampaignGoalBriefResult(result CampaignGoalBriefResult) (CampaignGoalBriefResult, error) {
	brief, err := NormalizeCampaignGoalBrief(result.Brief)
	if err != nil {
		return CampaignGoalBriefResult{}, err
	}
	result.Brief = brief
	result.Warnings = uniqueStrings(result.Warnings)
	return result, nil
}

func ValidateCampaignGoalBriefValidationResult(result CampaignGoalBriefValidationResult) (CampaignGoalBriefValidationResult, error) {
	brief := normalizeCampaignGoalBriefFields(result.Brief)
	result.Brief = brief
	result.Issues = uniqueStrings(result.Issues)
	result.Warnings = uniqueStrings(result.Warnings)
	if strings.TrimSpace(result.Brief.Objective) == "" {
		result.Valid = false
		result.Issues = uniqueStrings(append(result.Issues, "objective is required"))
	}
	if len(result.Brief.TargetAudiences) == 0 && len(result.Brief.Products) == 0 && len(result.Brief.SuccessMetrics) == 0 {
		result.Valid = false
		result.Issues = uniqueStrings(append(result.Issues, "at least one audience, product, or success metric signal is required"))
	}
	if !result.Valid && len(result.Issues) == 0 {
		result.Issues = []string{"brief is not valid for campaign workflow"}
	}
	return result, nil
}

func NormalizeCampaignGoalBrief(brief CampaignGoalBrief) (CampaignGoalBrief, error) {
	brief = normalizeCampaignGoalBriefFields(brief)
	if brief.Objective == "" {
		return CampaignGoalBrief{}, errors.New("campaign goal brief objective is empty")
	}
	return brief, nil
}

func normalizeCampaignGoalBriefFields(brief CampaignGoalBrief) CampaignGoalBrief {
	brief.Objective = truncateRunesString(strings.TrimSpace(brief.Objective), MaxCampaignGoalBriefTextRunes)
	brief.Period = truncateRunesString(strings.TrimSpace(brief.Period), MaxCampaignGoalBriefTextRunes)
	brief.TargetAudiences = capStrings(uniqueStrings(nonEmptyStrings(brief.TargetAudiences)), MaxCampaignGoalBriefListItems)
	brief.Products = capStrings(uniqueStrings(nonEmptyStrings(brief.Products)), MaxCampaignGoalBriefListItems)
	brief.SuccessMetrics = capStrings(uniqueStrings(nonEmptyStrings(brief.SuccessMetrics)), MaxCampaignGoalBriefListItems)
	return brief
}

func capStrings(values []string, max int) []string {
	if max <= 0 || len(values) <= max {
		return values
	}
	return values[:max]
}

func truncateRunesString(value string, max int) string {
	if max <= 0 {
		return value
	}
	runes := []rune(value)
	if len(runes) <= max {
		return value
	}
	return string(runes[:max])
}
