package service

import (
	"strings"
	"time"

	"geopress/backend/internal/ai"
	"geopress/backend/internal/model"
)

type CreateContentVariantCommand struct {
	ID                  string
	WorkspaceID         string
	MasterContentID     string
	PlatformID          string
	PublishFormatID     string
	MediaAccountID      string
	Title               string
	Summary             string
	Body                string
	Keywords            []string
	Status              model.ContentVariantStatus
	Source              string
	GenerationRequestID string
	GenerationRunID     string
	Provenance          map[string]any
	CreatedAt           time.Time
}

type ContentVariantDependencies struct {
	MasterContent     model.Content
	Platform          model.MediaPlatform
	MediaAccount      *model.MediaAccount
	GenerationRequest *model.GenerationRequest
	GenerationRun     *model.ContentGenerationRun
	ExistingVariants  []model.ContentVariant
}

type ContentVariantService struct{}

func (ContentVariantService) Build(command CreateContentVariantCommand, dependencies ContentVariantDependencies) (model.ContentVariant, error) {
	command.WorkspaceID = strings.TrimSpace(command.WorkspaceID)
	command.MasterContentID = strings.TrimSpace(command.MasterContentID)
	command.PlatformID = strings.TrimSpace(command.PlatformID)
	command.PublishFormatID = strings.TrimSpace(command.PublishFormatID)
	command.MediaAccountID = strings.TrimSpace(command.MediaAccountID)
	command.GenerationRequestID = strings.TrimSpace(command.GenerationRequestID)
	command.GenerationRunID = strings.TrimSpace(command.GenerationRunID)
	if command.ID == "" || command.WorkspaceID == "" || command.MasterContentID == "" || command.PlatformID == "" || command.PublishFormatID == "" {
		return model.ContentVariant{}, NewError(ErrorCodeValidation, "variant id, workspace, master content, platform, and publish format are required")
	}
	if dependencies.MasterContent.ID != command.MasterContentID || dependencies.MasterContent.WorkspaceID != command.WorkspaceID {
		return model.ContentVariant{}, NewError(ErrorCodeNotFound, "master content not found")
	}
	if dependencies.Platform.ID != command.PlatformID || !dependencies.Platform.Enabled {
		return model.ContentVariant{}, NewError(ErrorCodeNotFound, "media platform not found")
	}
	if err := validateContentVariantAccount(command, dependencies.MediaAccount); err != nil {
		return model.ContentVariant{}, err
	}
	publishFormatID, format, err := validateContentVariantFormat(command.PublishFormatID, dependencies.Platform)
	if err != nil {
		return model.ContentVariant{}, err
	}
	keywords := cleanVariantStrings(command.Keywords)
	draft := ai.GeneratedDraft{
		Title:    strings.TrimSpace(command.Title),
		Summary:  strings.TrimSpace(command.Summary),
		Body:     strings.TrimSpace(command.Body),
		Keywords: keywords,
	}
	if err := format.ValidateDraft(draft); err != nil {
		return model.ContentVariant{}, WrapError(ErrorCodeValidation, "channel-ready copy is invalid", err)
	}
	if err := validateContentVariantProvenance(command, dependencies); err != nil {
		return model.ContentVariant{}, err
	}
	if contentVariantTargetExists(dependencies.ExistingVariants, command.PlatformID, publishFormatID, command.MediaAccountID) {
		return model.ContentVariant{}, NewError(ErrorCodeConflict, "content variant target already exists")
	}
	status := command.Status
	if status == "" {
		status = model.ContentVariantDraft
	}
	if status != model.ContentVariantDraft && status != model.ContentVariantReview && status != model.ContentVariantReady {
		return model.ContentVariant{}, NewError(ErrorCodeValidation, "content variant status is not valid for creation")
	}
	createdAt := command.CreatedAt
	if createdAt.IsZero() {
		createdAt = time.Now().UTC()
	}
	return model.ContentVariant{
		ID:                  command.ID,
		WorkspaceID:         command.WorkspaceID,
		MasterContentID:     command.MasterContentID,
		PlatformID:          command.PlatformID,
		PublishFormatID:     publishFormatID,
		MediaAccountID:      command.MediaAccountID,
		Title:               draft.Title,
		Summary:             draft.Summary,
		Body:                draft.Body,
		Keywords:            keywords,
		Status:              status,
		Source:              defaultVariantString(strings.TrimSpace(command.Source), "manual_variant"),
		GenerationRequestID: command.GenerationRequestID,
		GenerationRunID:     command.GenerationRunID,
		Provenance:          nonNilVariantMap(command.Provenance),
		CreatedAt:           createdAt,
		UpdatedAt:           createdAt,
	}, nil
}

func validateContentVariantAccount(command CreateContentVariantCommand, account *model.MediaAccount) error {
	if command.MediaAccountID == "" {
		if account != nil {
			return NewError(ErrorCodeValidation, "media account dependency does not match target")
		}
		return nil
	}
	if account == nil || account.ID != command.MediaAccountID || account.WorkspaceID != command.WorkspaceID {
		return NewError(ErrorCodeNotFound, "media account not found")
	}
	if account.PlatformID != command.PlatformID {
		return NewError(ErrorCodeValidation, "media account does not belong to selected platform")
	}
	return nil
}

func validateContentVariantFormat(value string, platform model.MediaPlatform) (string, ai.PublishFormat, error) {
	publishFormatID, ok := ai.NormalizeContentType(value)
	if !ok {
		return "", ai.PublishFormat{}, NewError(ErrorCodeValidation, "publish format is not supported")
	}
	format := ai.SelectPublishFormat(publishFormatID)
	if format.PlatformType != "" && format.PlatformType != platform.Type {
		return "", ai.PublishFormat{}, NewError(ErrorCodeValidation, "publish format does not belong to selected platform")
	}
	capabilityFormat := "article"
	if publishFormatID == ai.FormatGenericImageNote || publishFormatID == ai.FormatXiaohongshuImageNote {
		capabilityFormat = "image"
	}
	if (capabilityFormat == "article" && !platform.SupportsArticle) || (capabilityFormat == "image" && !platform.SupportsImage) {
		return "", ai.PublishFormat{}, NewError(ErrorCodeValidation, "media platform does not support selected publish format")
	}
	platform.EnsureCapabilities()
	if len(platform.Capabilities.ContentFormats) > 0 && !containsVariantString(platform.Capabilities.ContentFormats, capabilityFormat) {
		return "", ai.PublishFormat{}, NewError(ErrorCodeValidation, "media platform capability contract rejects selected publish format")
	}
	return publishFormatID, format, nil
}

func validateContentVariantProvenance(command CreateContentVariantCommand, dependencies ContentVariantDependencies) error {
	if command.GenerationRequestID != "" {
		item := dependencies.GenerationRequest
		if item == nil || item.ID != command.GenerationRequestID || item.WorkspaceID != command.WorkspaceID {
			return NewError(ErrorCodeNotFound, "generation request not found")
		}
		if item.ContentID != "" && item.ContentID != command.MasterContentID {
			return NewError(ErrorCodeValidation, "generation request does not belong to master content")
		}
	}
	if command.GenerationRunID != "" {
		item := dependencies.GenerationRun
		if item == nil || item.ID != command.GenerationRunID || item.WorkspaceID != command.WorkspaceID {
			return NewError(ErrorCodeNotFound, "generation run not found")
		}
		if item.ContentID != "" && item.ContentID != command.MasterContentID {
			return NewError(ErrorCodeValidation, "generation run does not belong to master content")
		}
	}
	return nil
}

func contentVariantTargetExists(items []model.ContentVariant, platformID string, publishFormatID string, mediaAccountID string) bool {
	for _, item := range items {
		if item.PlatformID == platformID && item.PublishFormatID == publishFormatID && item.MediaAccountID == mediaAccountID {
			return true
		}
	}
	return false
}

func cleanVariantStrings(values []string) []string {
	result := []string{}
	seen := map[string]bool{}
	for _, value := range values {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	return result
}

func containsVariantString(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func defaultVariantString(value string, fallback string) string {
	if value == "" {
		return fallback
	}
	return value
}

func nonNilVariantMap(value map[string]any) map[string]any {
	if value == nil {
		return map[string]any{}
	}
	return value
}
