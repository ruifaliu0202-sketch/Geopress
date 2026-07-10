package service

import (
	"encoding/json"
	"strings"
	"time"

	"geopress/backend/internal/ai"
	"geopress/backend/internal/model"
)

const MaxContentVariantGenerationTargets = 12

type ContentVariantGenerationTarget struct {
	PlatformID      string `json:"platformId"`
	PublishFormatID string `json:"publishFormatId"`
	MediaAccountID  string `json:"mediaAccountId,omitempty"`
}

type ContentVariantGenerationCommand struct {
	WorkspaceID     string
	UserID          string
	MasterContentID string
	Targets         []ContentVariantGenerationTarget
}

type ContentVariantGenerationDependencies struct {
	Workspace               model.Workspace
	MasterContent           model.Content
	Platforms               []model.MediaPlatform
	MediaAccounts           []model.MediaAccount
	ExistingVariants        []model.ContentVariant
	SourceGenerationRequest *model.GenerationRequest
}

type ContentVariantTargetResolution struct {
	Target          ContentVariantGenerationTarget
	Platform        model.MediaPlatform
	MediaAccount    *model.MediaAccount
	PublishFormat   ai.PublishFormat
	WritingSkill    ai.WritingSkill
	ExistingVariant *model.ContentVariant
	Error           error
}

type ContentVariantGenerationRecords struct {
	GenerationRequest model.GenerationRequest
	Variant           model.ContentVariant
}

type ContentVariantGenerationService struct {
	variantService ContentVariantService
}

func (service ContentVariantGenerationService) ResolveTargets(command ContentVariantGenerationCommand, dependencies ContentVariantGenerationDependencies) ([]ContentVariantTargetResolution, error) {
	command.WorkspaceID = strings.TrimSpace(command.WorkspaceID)
	command.MasterContentID = strings.TrimSpace(command.MasterContentID)
	if command.WorkspaceID == "" || command.UserID == "" || command.MasterContentID == "" {
		return nil, NewError(ErrorCodeValidation, "workspace, user, and master content are required")
	}
	if dependencies.Workspace.ID != command.WorkspaceID || dependencies.MasterContent.ID != command.MasterContentID || dependencies.MasterContent.WorkspaceID != command.WorkspaceID {
		return nil, NewError(ErrorCodeNotFound, "master content not found")
	}
	if len(command.Targets) == 0 {
		return nil, NewError(ErrorCodeValidation, "at least one variant target is required")
	}
	if len(command.Targets) > MaxContentVariantGenerationTargets {
		return nil, NewError(ErrorCodeValidation, "too many variant targets")
	}

	results := make([]ContentVariantTargetResolution, 0, len(command.Targets))
	seen := map[string]bool{}
	for _, input := range command.Targets {
		target := normalizeVariantGenerationTarget(input)
		resolution := ContentVariantTargetResolution{Target: target}
		if target.PlatformID == "" || target.PublishFormatID == "" {
			resolution.Error = NewError(ErrorCodeValidation, "platformId and publishFormatId are required")
			results = append(results, resolution)
			continue
		}
		key := contentVariantGenerationTargetKey(target)
		if seen[key] {
			resolution.Error = NewError(ErrorCodeConflict, "duplicate variant target in request")
			results = append(results, resolution)
			continue
		}
		seen[key] = true

		platform, found := generationPlatformByID(dependencies.Platforms, target.PlatformID)
		if !found || !platform.Enabled {
			resolution.Error = NewError(ErrorCodeNotFound, "media platform not found")
			results = append(results, resolution)
			continue
		}
		resolution.Platform = platform
		if target.MediaAccountID != "" {
			account, found := generationAccountByID(dependencies.MediaAccounts, command.WorkspaceID, target.MediaAccountID)
			if !found {
				resolution.Error = NewError(ErrorCodeNotFound, "media account not found")
				results = append(results, resolution)
				continue
			}
			if account.PlatformID != target.PlatformID {
				resolution.Error = NewError(ErrorCodeValidation, "media account does not belong to selected platform")
				results = append(results, resolution)
				continue
			}
			resolution.MediaAccount = &account
		}
		publishFormatID, publishFormat, err := validateContentVariantFormat(target.PublishFormatID, platform)
		if err != nil {
			resolution.Error = err
			results = append(results, resolution)
			continue
		}
		resolution.Target.PublishFormatID = publishFormatID
		resolution.PublishFormat = publishFormat
		resolution.WritingSkill = ai.SelectWritingSkill(publishFormatID)
		if existing, found := generatedVariantForTarget(dependencies.ExistingVariants, command.WorkspaceID, command.MasterContentID, resolution.Target); found {
			resolution.ExistingVariant = &existing
		}
		results = append(results, resolution)
	}
	return results, nil
}

func (ContentVariantGenerationService) BuildAIRequest(command ContentVariantGenerationCommand, dependencies ContentVariantGenerationDependencies, target ContentVariantTargetResolution) (ai.GenerateRequest, error) {
	if target.Error != nil || target.ExistingVariant != nil || target.PublishFormat.ID == "" {
		return ai.GenerateRequest{}, NewError(ErrorCodeValidation, "variant target is not ready for generation")
	}
	keywords := cleanVariantStrings(dependencies.MasterContent.Keywords)
	if len(keywords) == 0 {
		keywords = []string{strings.TrimSpace(dependencies.MasterContent.Title)}
	}
	if len(keywords) == 0 || strings.TrimSpace(dependencies.MasterContent.Body) == "" {
		return ai.GenerateRequest{}, NewError(ErrorCodeValidation, "master content must include a title or keyword and body")
	}
	accountName := ""
	if target.MediaAccount != nil {
		accountName = target.MediaAccount.Name
	}
	return ai.GenerateRequest{
		WorkspaceID: command.WorkspaceID,
		UserID:      command.UserID,
		ContentType: target.PublishFormat.ID,
		Keywords:    keywords,
		KeywordPrompt: "将已接受主草稿适配为目标渠道文案；只重组主稿已有事实，" +
			"不得新增主稿外事实，也不得原样复制主稿正文。",
		Workspace: ai.WorkspaceContext{
			Name:     dependencies.Workspace.Name,
			Type:     dependencies.Workspace.Type,
			Industry: dependencies.Workspace.Industry,
			Language: dependencies.Workspace.Language,
			Tone:     dependencies.Workspace.Tone,
		},
		Skill:           target.WritingSkill,
		PublishFormat:   target.PublishFormat,
		KnowledgeChunks: []ai.KnowledgeChunk{},
		MasterContent: &ai.MasterContentContext{
			ID:       dependencies.MasterContent.ID,
			Title:    dependencies.MasterContent.Title,
			Summary:  dependencies.MasterContent.Summary,
			Body:     dependencies.MasterContent.Body,
			Keywords: cleanVariantStrings(dependencies.MasterContent.Keywords),
			Source:   dependencies.MasterContent.Source,
		},
		VariantTarget: &ai.VariantTargetContext{
			PlatformID:       target.Platform.ID,
			PlatformType:     target.Platform.Type,
			PlatformName:     target.Platform.Name,
			MediaAccountID:   target.Target.MediaAccountID,
			MediaAccountName: accountName,
		},
	}, nil
}

func (service ContentVariantGenerationService) BuildRecords(
	command ContentVariantGenerationCommand,
	dependencies ContentVariantGenerationDependencies,
	target ContentVariantTargetResolution,
	generationID string,
	variantID string,
	response ai.GenerateResponse,
	createdAt time.Time,
) (ContentVariantGenerationRecords, error) {
	if strings.TrimSpace(generationID) == "" || strings.TrimSpace(variantID) == "" {
		return ContentVariantGenerationRecords{}, NewError(ErrorCodeValidation, "generation and variant ids are required")
	}
	if err := target.PublishFormat.ValidateDraft(response.Draft); err != nil {
		return ContentVariantGenerationRecords{}, WrapError(ErrorCodeDependency, "generated variant is not channel-ready", err)
	}
	if strings.TrimSpace(response.Draft.Body) == strings.TrimSpace(dependencies.MasterContent.Body) {
		return ContentVariantGenerationRecords{}, NewError(ErrorCodeDependency, "generated variant copied the master body without channel adaptation")
	}
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}
	attribution := contentVariantGenerationProvenance(dependencies, target, generationID, response)
	generation := model.GenerationRequest{
		ID:                    generationID,
		WorkspaceID:           command.WorkspaceID,
		UserID:                command.UserID,
		ContentID:             command.MasterContentID,
		Provider:              response.Provider,
		Model:                 response.Model,
		ContentType:           target.PublishFormat.ID,
		Keywords:              cleanVariantStrings(response.Draft.Keywords),
		Prompt:                marshalVariantGenerationValue(response.Prompt),
		PromptVersion:         response.PromptVersion,
		SkillID:               response.SkillID,
		SkillVersion:          response.SkillVersion,
		RetrievedKnowledgeIDs: append([]string{}, response.RetrievedIDs...),
		RawOutput:             string(response.RawOutput),
		ParsedOutput:          marshalVariantGenerationValue(map[string]any{"draft": response.Draft}),
		InputTokens:           response.TokenUsage.InputTokens,
		OutputTokens:          response.TokenUsage.OutputTokens,
		TotalTokens:           response.TokenUsage.TotalTokens,
		Status:                "succeeded",
		AttributionMetadata:   attribution,
		CreatedAt:             createdAt,
	}
	variant, err := service.variantService.Build(CreateContentVariantCommand{
		ID:                  variantID,
		WorkspaceID:         command.WorkspaceID,
		MasterContentID:     command.MasterContentID,
		PlatformID:          target.Target.PlatformID,
		PublishFormatID:     target.Target.PublishFormatID,
		MediaAccountID:      target.Target.MediaAccountID,
		Title:               response.Draft.Title,
		Summary:             response.Draft.Summary,
		Body:                response.Draft.Body,
		Keywords:            response.Draft.Keywords,
		Status:              model.ContentVariantReview,
		Source:              "ai_channel_variant",
		GenerationRequestID: generationID,
		Provenance:          attribution,
		CreatedAt:           createdAt,
	}, ContentVariantDependencies{
		MasterContent:     dependencies.MasterContent,
		Platform:          target.Platform,
		MediaAccount:      target.MediaAccount,
		GenerationRequest: &generation,
		ExistingVariants:  dependencies.ExistingVariants,
	})
	if err != nil {
		return ContentVariantGenerationRecords{}, err
	}
	return ContentVariantGenerationRecords{GenerationRequest: generation, Variant: variant}, nil
}

func contentVariantGenerationProvenance(dependencies ContentVariantGenerationDependencies, target ContentVariantTargetResolution, generationID string, response ai.GenerateResponse) map[string]any {
	provenance := map[string]any{
		"generationMode":       "channel_variant",
		"generationRequestId":  generationID,
		"masterContentId":      dependencies.MasterContent.ID,
		"masterContentSource":  dependencies.MasterContent.Source,
		"platformId":           target.Target.PlatformID,
		"platformType":         target.Platform.Type,
		"publishFormatId":      target.Target.PublishFormatID,
		"mediaAccountId":       target.Target.MediaAccountID,
		"publishingCapability": target.PublishFormat.PublishingCapability,
		"automationChannel":    target.PublishFormat.AutomationChannel,
		"provider":             response.Provider,
		"model":                response.Model,
		"promptVersion":        response.PromptVersion,
		"skillId":              response.SkillID,
		"skillVersion":         response.SkillVersion,
		"tokenUsage":           response.TokenUsage,
	}
	if dependencies.SourceGenerationRequest != nil {
		provenance["sourceGenerationRequestId"] = dependencies.SourceGenerationRequest.ID
		provenance["sourceSkillPackageVersionId"] = dependencies.SourceGenerationRequest.SkillPackageVersionID
	}
	return provenance
}

func normalizeVariantGenerationTarget(target ContentVariantGenerationTarget) ContentVariantGenerationTarget {
	target.PlatformID = strings.TrimSpace(target.PlatformID)
	target.PublishFormatID = strings.TrimSpace(target.PublishFormatID)
	target.MediaAccountID = strings.TrimSpace(target.MediaAccountID)
	return target
}

func contentVariantGenerationTargetKey(target ContentVariantGenerationTarget) string {
	return target.PlatformID + "\x00" + target.PublishFormatID + "\x00" + target.MediaAccountID
}

func generationPlatformByID(items []model.MediaPlatform, platformID string) (model.MediaPlatform, bool) {
	for _, item := range items {
		if item.ID == platformID {
			return item, true
		}
	}
	return model.MediaPlatform{}, false
}

func generationAccountByID(items []model.MediaAccount, workspaceID string, accountID string) (model.MediaAccount, bool) {
	for _, item := range items {
		if item.WorkspaceID == workspaceID && item.ID == accountID {
			return item, true
		}
	}
	return model.MediaAccount{}, false
}

func generatedVariantForTarget(items []model.ContentVariant, workspaceID string, masterContentID string, target ContentVariantGenerationTarget) (model.ContentVariant, bool) {
	for _, item := range items {
		if item.WorkspaceID == workspaceID && item.MasterContentID == masterContentID && item.PlatformID == target.PlatformID && item.PublishFormatID == target.PublishFormatID && item.MediaAccountID == target.MediaAccountID {
			return item, true
		}
	}
	return model.ContentVariant{}, false
}

func marshalVariantGenerationValue(value any) string {
	data, err := json.Marshal(value)
	if err != nil {
		return "{}"
	}
	return string(data)
}
