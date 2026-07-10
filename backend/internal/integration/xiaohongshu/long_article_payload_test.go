package xiaohongshu

import (
	"encoding/json"
	"strings"
	"testing"

	"geopress/backend/internal/integration/publisher"
	"geopress/backend/internal/model"
)

func TestDefaultLongArticlePlatformPayload(t *testing.T) {
	payload := defaultLongArticlePlatformPayload(model.Content{
		Title:   "这是一个会被截断为二十个字符以内的小红书笔记标题",
		Summary: " 保留用户可见的最终描述。 ",
		Author:  "内容团队",
		Source:  "ai_openai_compatible:xiaohongshu_long_article",
	}, "这是一个会被截断为二十个字符以内的小红书笔记标题", []string{
		"#增长", "内容", "增长", "品牌", "产品", "运营", "超出上限",
	})

	if got := len([]rune(payload.NoteTitle)); got != 20 {
		t.Fatalf("note title length = %d, want 20", got)
	}
	if payload.Caption != "保留用户可见的最终描述。" {
		t.Fatalf("caption = %q", payload.Caption)
	}
	if got := strings.Join(payload.Topics, ","); got != "增长,内容,品牌,产品,运营" {
		t.Fatalf("topics = %q", got)
	}
	if payload.TemplateIntent != LongArticleTemplateAuto {
		t.Fatalf("template intent = %q", payload.TemplateIntent)
	}
	if payload.Cover.ShowAuthor || payload.Cover.ShowReadingInfo || payload.Cover.AuthorName != "" {
		t.Fatalf("unexpected cover defaults: %#v", payload.Cover)
	}
	if payload.ContentDeclaration.Type != LongArticleDeclarationAIGenerated {
		t.Fatalf("declaration = %#v, want ai_generated", payload.ContentDeclaration)
	}
	if payload.Visibility != LongArticleVisibilityPublic {
		t.Fatalf("visibility = %q", payload.Visibility)
	}
	if payload.AllowRemix == nil || !*payload.AllowRemix || payload.AllowCopy == nil || !*payload.AllowCopy {
		t.Fatalf("new payload should snapshot enabled permission defaults: %#v", payload)
	}
}

func TestDefaultLongArticlePlatformPayloadReservesCaptionSpaceForTopics(t *testing.T) {
	payload := defaultLongArticlePlatformPayload(model.Content{
		Summary: strings.Repeat("字", 1000),
	}, "标题", []string{"#增长", "#内容"})
	if got := len([]rune(longArticleFinalCaption(payload.Caption, payload.Topics))); got != 1000 {
		t.Fatalf("final caption length = %d, want 1000", got)
	}
	if err := validateLongArticlePlatformPayload(payload); err != nil {
		t.Fatalf("default payload should be valid: %v", err)
	}
}

func TestResolveLongArticlePlatformPayloadPreservesExplicitValues(t *testing.T) {
	raw := json.RawMessage(`{
		"noteTitle":" 最终标题 ",
		"caption":" 描述原样保留 ",
		"topics":["#增长","增长","内容 策略","品牌","产品","运营","ignored"],
		"templateIntent":"structured",
		"cover":{"showAuthor":true,"authorName":"作者名","showReadingInfo":false},
		"contentDeclaration":{"type":"content_source","source":"self_created"},
		"visibility":"mutual",
		"allowRemix":false,
		"allowCopy":true
	}`)
	payload, err := resolveLongArticlePlatformPayload(publisher.PreparedPost{
		Title:           "旧标题",
		Body:            "旧正文",
		Hashtags:        []string{"#旧话题"},
		PlatformPayload: raw,
	})
	if err != nil {
		t.Fatalf("resolve payload: %v", err)
	}

	if payload.NoteTitle != " 最终标题 " || payload.Caption != " 描述原样保留 " {
		t.Fatalf("explicit title/caption were changed: %#v", payload)
	}
	if got := strings.Join(payload.Topics, ","); got != "增长,内容策略,品牌,产品,运营" {
		t.Fatalf("topics = %q", got)
	}
	if payload.TemplateIntent != LongArticleTemplateStructured || payload.Visibility != LongArticleVisibilityMutual {
		t.Fatalf("explicit options were not retained: %#v", payload)
	}
	if !payload.Cover.ShowAuthor || payload.Cover.AuthorName != "作者名" || payload.Cover.ShowReadingInfo {
		t.Fatalf("cover = %#v", payload.Cover)
	}
	if payload.ContentDeclaration.Type != LongArticleDeclarationContentSource || payload.ContentDeclaration.Source != LongArticleContentSourceSelfCreated {
		t.Fatalf("declaration = %#v", payload.ContentDeclaration)
	}
	if payload.AllowRemix == nil || *payload.AllowRemix || payload.AllowCopy == nil || !*payload.AllowCopy {
		t.Fatalf("permission values were not retained: %#v", payload)
	}
}

func TestResolveLongArticlePlatformPayloadKeepsLegacyPermissionsUnspecified(t *testing.T) {
	payload, err := resolveLongArticlePlatformPayload(publisher.PreparedPost{
		Title:    "旧发布包标题",
		Body:     "旧发布包正文",
		Hashtags: []string{"#旧话题"},
	})
	if err != nil {
		t.Fatalf("resolve legacy payload: %v", err)
	}
	if payload.AllowRemix != nil || payload.AllowCopy != nil {
		t.Fatalf("legacy permissions should remain unspecified: %#v", payload)
	}
	if payload.ContentDeclaration.Type != LongArticleDeclarationNone || payload.Visibility != LongArticleVisibilityPublic {
		t.Fatalf("unexpected legacy safety defaults: %#v", payload)
	}
}

func TestValidateLongArticlePlatformPayload(t *testing.T) {
	valid := defaultLongArticlePlatformPayload(model.Content{}, "有效标题", nil)
	tests := []struct {
		name   string
		mutate func(*LongArticlePlatformPayload)
	}{
		{name: "missing note title", mutate: func(value *LongArticlePlatformPayload) { value.NoteTitle = " " }},
		{name: "long note title", mutate: func(value *LongArticlePlatformPayload) { value.NoteTitle = strings.Repeat("题", 21) }},
		{name: "long caption", mutate: func(value *LongArticlePlatformPayload) { value.Caption = strings.Repeat("字", 1001) }},
		{name: "caption and topics too long", mutate: func(value *LongArticlePlatformPayload) {
			value.Caption = strings.Repeat("字", 998)
			value.Topics = []string{"话题"}
		}},
		{name: "unknown template", mutate: func(value *LongArticlePlatformPayload) { value.TemplateIntent = "unknown" }},
		{name: "long author", mutate: func(value *LongArticlePlatformPayload) { value.Cover.AuthorName = strings.Repeat("人", 21) }},
		{name: "unknown declaration", mutate: func(value *LongArticlePlatformPayload) { value.ContentDeclaration.Type = "unknown" }},
		{name: "missing content source", mutate: func(value *LongArticlePlatformPayload) {
			value.ContentDeclaration = LongArticleContentDeclaration{Type: LongArticleDeclarationContentSource}
		}},
		{name: "unknown visibility", mutate: func(value *LongArticlePlatformPayload) { value.Visibility = "unknown" }},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			payload := valid
			test.mutate(&payload)
			if err := validateLongArticlePlatformPayload(payload); err == nil {
				t.Fatalf("expected validation error for %#v", payload)
			}
		})
	}
}

func TestResolveLongArticlePlatformPayloadRejectsMalformedJSON(t *testing.T) {
	_, err := resolveLongArticlePlatformPayload(publisher.PreparedPost{
		Title:           "标题",
		Body:            "正文",
		PlatformPayload: json.RawMessage(`{"noteTitle":`),
	})
	if err == nil {
		t.Fatal("expected malformed payload error")
	}
}

func TestNormalizeLongArticlePlatformPayloadRejectsUnsupportedVisibility(t *testing.T) {
	_, err := NormalizeLongArticlePlatformPayload(publisher.PreparedPost{
		Title: "标题",
		Body:  "正文",
		PlatformPayload: json.RawMessage(`{
			"noteTitle":"标题",
			"caption":"描述",
			"topics":[],
			"templateIntent":"auto",
			"cover":{"showAuthor":false,"authorName":"","showReadingInfo":false},
			"contentDeclaration":{"type":"none"},
			"visibility":"specific",
			"allowRemix":true,
			"allowCopy":true
		}`),
	})
	if err == nil {
		t.Fatal("expected unsupported visibility error")
	}
}
