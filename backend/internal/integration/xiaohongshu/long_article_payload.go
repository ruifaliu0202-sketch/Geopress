package xiaohongshu

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"

	"geopress/backend/internal/integration/publisher"
	"geopress/backend/internal/model"
)

type LongArticleTemplateIntent string

const (
	LongArticleTemplateAuto       LongArticleTemplateIntent = "auto"
	LongArticleTemplateMinimal    LongArticleTemplateIntent = "minimal"
	LongArticleTemplateLiterary   LongArticleTemplateIntent = "literary"
	LongArticleTemplateStructured LongArticleTemplateIntent = "structured"
	LongArticleTemplateNotebook   LongArticleTemplateIntent = "notebook"
	LongArticleTemplateVisual     LongArticleTemplateIntent = "visual"
)

type LongArticleContentDeclarationType string

const (
	LongArticleDeclarationNone                   LongArticleContentDeclarationType = "none"
	LongArticleDeclarationFictionalEntertainment LongArticleContentDeclarationType = "fictional_entertainment"
	LongArticleDeclarationAIGenerated            LongArticleContentDeclarationType = "ai_generated"
	LongArticleDeclarationMarketing              LongArticleContentDeclarationType = "marketing"
	LongArticleDeclarationContentSource          LongArticleContentDeclarationType = "content_source"
)

type LongArticleContentSource string

const (
	LongArticleContentSourceSelfCreated LongArticleContentSource = "self_created"
	LongArticleContentSourceReposted    LongArticleContentSource = "reposted"
)

type LongArticleVisibility string

const (
	LongArticleVisibilityPublic  LongArticleVisibility = "public"
	LongArticleVisibilityPrivate LongArticleVisibility = "private"
	LongArticleVisibilityMutual  LongArticleVisibility = "mutual"
)

type LongArticleCover struct {
	ShowAuthor      bool   `json:"showAuthor"`
	AuthorName      string `json:"authorName"`
	ShowReadingInfo bool   `json:"showReadingInfo"`
}

type LongArticleContentDeclaration struct {
	Type   LongArticleContentDeclarationType `json:"type"`
	Source LongArticleContentSource          `json:"source,omitempty"`
}

type LongArticlePlatformPayload struct {
	NoteTitle          string                        `json:"noteTitle"`
	Caption            string                        `json:"caption"`
	Topics             []string                      `json:"topics"`
	TemplateIntent     LongArticleTemplateIntent     `json:"templateIntent"`
	Cover              LongArticleCover              `json:"cover"`
	ContentDeclaration LongArticleContentDeclaration `json:"contentDeclaration"`
	Visibility         LongArticleVisibility         `json:"visibility"`
	AllowRemix         *bool                         `json:"allowRemix,omitempty"`
	AllowCopy          *bool                         `json:"allowCopy,omitempty"`
}

func defaultLongArticlePlatformPayload(content model.Content, preparedTitle string, hashtags []string) LongArticlePlatformPayload {
	declarationType := LongArticleDeclarationNone
	if isAIContent(content) {
		declarationType = LongArticleDeclarationAIGenerated
	}
	topics := normalizeLongArticleTopics(hashtags)
	caption := truncateRunes(defaultLongArticleCaption(content), longArticleCaptionLimit(topics))

	return LongArticlePlatformPayload{
		NoteTitle:          truncateRunes(strings.TrimSpace(preparedTitle), 20),
		Caption:            caption,
		Topics:             topics,
		TemplateIntent:     LongArticleTemplateAuto,
		Cover:              LongArticleCover{},
		ContentDeclaration: LongArticleContentDeclaration{Type: declarationType},
		Visibility:         LongArticleVisibilityPublic,
		AllowRemix:         boolPointer(true),
		AllowCopy:          boolPointer(true),
	}
}

func defaultLongArticlePlatformPayloadFromPost(post publisher.PreparedPost) LongArticlePlatformPayload {
	content := model.Content{
		Title: post.Title,
		Body:  post.Body,
	}
	payload := defaultLongArticlePlatformPayload(content, post.Title, post.Hashtags)
	payload.AllowRemix = nil
	payload.AllowCopy = nil
	return payload
}

func resolveLongArticlePlatformPayload(post publisher.PreparedPost) (LongArticlePlatformPayload, error) {
	fallback := defaultLongArticlePlatformPayloadFromPost(post)
	payload := fallback
	raw := bytes.TrimSpace(post.PlatformPayload)
	if len(raw) > 0 && !bytes.Equal(raw, []byte("null")) {
		if err := json.Unmarshal(raw, &payload); err != nil {
			return LongArticlePlatformPayload{}, fmt.Errorf("decode xiaohongshu platform payload: %w", err)
		}
	}
	payload.Topics = normalizeLongArticleTopics(payload.Topics)
	if payload.ContentDeclaration.Type != LongArticleDeclarationContentSource {
		payload.ContentDeclaration.Source = ""
	}
	if err := validateLongArticlePlatformPayload(payload); err != nil {
		return LongArticlePlatformPayload{}, err
	}
	return payload, nil
}

// NormalizeLongArticlePlatformPayload validates and canonicalizes the confirmed
// Xiaohongshu options before a publish package is persisted.
func NormalizeLongArticlePlatformPayload(post publisher.PreparedPost) (json.RawMessage, error) {
	payload, err := resolveLongArticlePlatformPayload(post)
	if err != nil {
		return nil, err
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return nil, fmt.Errorf("encode xiaohongshu platform payload: %w", err)
	}
	return raw, nil
}

func validateLongArticlePlatformPayload(payload LongArticlePlatformPayload) error {
	if strings.TrimSpace(payload.NoteTitle) == "" {
		return errors.New("xiaohongshu note title is required")
	}
	if utf8.RuneCountInString(payload.NoteTitle) > 20 {
		return errors.New("xiaohongshu note title must not exceed 20 characters")
	}
	if utf8.RuneCountInString(payload.Caption) > 1000 {
		return errors.New("xiaohongshu caption must not exceed 1000 characters")
	}
	if utf8.RuneCountInString(longArticleFinalCaption(payload.Caption, payload.Topics)) > 1000 {
		return errors.New("xiaohongshu caption and topics must not exceed 1000 characters combined")
	}
	if !isLongArticleTemplateIntent(payload.TemplateIntent) {
		return fmt.Errorf("unsupported xiaohongshu template intent: %s", payload.TemplateIntent)
	}
	if utf8.RuneCountInString(payload.Cover.AuthorName) > 20 {
		return errors.New("xiaohongshu cover author name must not exceed 20 characters")
	}
	if !isLongArticleContentDeclarationType(payload.ContentDeclaration.Type) {
		return fmt.Errorf("unsupported xiaohongshu content declaration: %s", payload.ContentDeclaration.Type)
	}
	if payload.ContentDeclaration.Type == LongArticleDeclarationContentSource && !isLongArticleContentSource(payload.ContentDeclaration.Source) {
		return fmt.Errorf("unsupported xiaohongshu content source: %s", payload.ContentDeclaration.Source)
	}
	if !isLongArticleVisibility(payload.Visibility) {
		return fmt.Errorf("unsupported xiaohongshu visibility: %s", payload.Visibility)
	}
	return nil
}

func isLongArticleTemplateIntent(value LongArticleTemplateIntent) bool {
	switch value {
	case LongArticleTemplateAuto,
		LongArticleTemplateMinimal,
		LongArticleTemplateLiterary,
		LongArticleTemplateStructured,
		LongArticleTemplateNotebook,
		LongArticleTemplateVisual:
		return true
	default:
		return false
	}
}

func isLongArticleContentDeclarationType(value LongArticleContentDeclarationType) bool {
	switch value {
	case LongArticleDeclarationNone,
		LongArticleDeclarationFictionalEntertainment,
		LongArticleDeclarationAIGenerated,
		LongArticleDeclarationMarketing,
		LongArticleDeclarationContentSource:
		return true
	default:
		return false
	}
}

func isLongArticleContentSource(value LongArticleContentSource) bool {
	return value == LongArticleContentSourceSelfCreated || value == LongArticleContentSourceReposted
}

func isLongArticleVisibility(value LongArticleVisibility) bool {
	switch value {
	case LongArticleVisibilityPublic,
		LongArticleVisibilityPrivate,
		LongArticleVisibilityMutual:
		return true
	default:
		return false
	}
}

func defaultLongArticleCaption(content model.Content) string {
	value := compactParagraphs(content.Summary)
	if value == "" {
		value = firstNonEmptyParagraph(content.Body)
	}
	return truncateRunes(value, 1000)
}

func firstNonEmptyParagraph(value string) string {
	value = strings.ReplaceAll(value, "\r\n", "\n")
	value = strings.ReplaceAll(value, "\r", "\n")
	for _, paragraph := range strings.Split(value, "\n") {
		if paragraph = strings.TrimSpace(paragraph); paragraph != "" {
			return paragraph
		}
	}
	return ""
}

func normalizeLongArticleTopics(values []string) []string {
	if values == nil {
		return []string{}
	}
	result := make([]string, 0, len(values))
	seen := map[string]struct{}{}
	for _, value := range values {
		value = strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(value), "#"))
		value = strings.Join(strings.Fields(value), "")
		if value == "" {
			continue
		}
		if _, exists := seen[value]; exists {
			continue
		}
		seen[value] = struct{}{}
		result = append(result, value)
		if len(result) == 5 {
			break
		}
	}
	return result
}

func isAIContent(content model.Content) bool {
	source := strings.ToLower(strings.TrimSpace(content.Source))
	if source == "ai" || strings.HasPrefix(source, "ai_") || strings.Contains(source, "mock_ai") || strings.Contains(source, "generated") {
		return true
	}
	if content.AttributionMetadata == nil {
		return false
	}
	for _, key := range []string{"generationRequestId", "generation_request_id", "aiProvider", "aiModel"} {
		if value, exists := content.AttributionMetadata[key]; exists && strings.TrimSpace(fmt.Sprint(value)) != "" {
			return true
		}
	}
	return false
}

func truncateRunes(value string, limit int) string {
	if limit <= 0 {
		return value
	}
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}

func boolPointer(value bool) *bool {
	return &value
}

func longArticleFinalCaption(caption string, topics []string) string {
	topicValues := make([]string, 0, len(topics))
	for _, topic := range topics {
		topicValues = append(topicValues, "#"+topic)
	}
	topicLine := strings.Join(topicValues, " ")
	if topicLine == "" {
		return caption
	}
	if caption == "" {
		return topicLine
	}
	return caption + "\n\n" + topicLine
}

func longArticleCaptionLimit(topics []string) int {
	topicOnly := longArticleFinalCaption("", topics)
	if topicOnly == "" {
		return 1000
	}
	remaining := 1000 - utf8.RuneCountInString(topicOnly) - 2
	if remaining < 0 {
		return 0
	}
	return remaining
}
