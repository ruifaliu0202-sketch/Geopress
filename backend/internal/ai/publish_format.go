package ai

import (
	"fmt"
	"strings"
)

const (
	FormatGenericArticle         = "article"
	FormatGenericImageNote       = "image_note"
	FormatXiaohongshuLongArticle = "xiaohongshu_long_article"
	FormatXiaohongshuImageNote   = "xiaohongshu_image_note"
	FormatBrief                  = "brief"
	FormatCaseStudy              = "case_study"
	FormatProductIntro           = "product_intro"

	PublishingCapabilityAutomatic = "automatic"
	PublishingCapabilityManual    = "manual"
	PublishingCapabilityPlatform  = "platform_dependent"
)

type ContentTypeOption struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
}

func SupportedContentTypes() []ContentTypeOption {
	return []ContentTypeOption{
		{ID: FormatXiaohongshuLongArticle, Name: "小红书长文", Description: "小红书写长文发布格式和移动端阅读结构。"},
		{ID: FormatXiaohongshuImageNote, Name: "小红书图文笔记", Description: "小红书图文笔记文案和配图交接结构。"},
		{ID: FormatGenericArticle, Name: "通用长文章", Description: "结构化长文章草稿。"},
		{ID: FormatGenericImageNote, Name: "通用图文稿", Description: "适合配图发布的短文案和人工素材交接结构。"},
		{ID: FormatBrief, Name: "短文", Description: "社媒或短博客草稿。"},
		{ID: FormatCaseStudy, Name: "案例稿", Description: "背景、挑战、做法、结果和经验。"},
		{ID: FormatProductIntro, Name: "产品介绍", Description: "受众、场景、能力和价值表达。"},
	}
}

func NormalizeContentType(value string) (string, bool) {
	value = strings.TrimSpace(value)
	if value == "" {
		return FormatGenericArticle, true
	}
	for _, item := range SupportedContentTypes() {
		if item.ID == value {
			return item.ID, true
		}
	}
	return "", false
}

func SelectPublishFormat(contentType string) PublishFormat {
	switch strings.TrimSpace(contentType) {
	case FormatXiaohongshuLongArticle:
		return PublishFormat{
			ID:            FormatXiaohongshuLongArticle,
			PlatformType:  "xiaohongshu",
			PlatformName:  "小红书",
			Mode:          "long_article",
			Name:          "小红书长文",
			Description:   "适合小红书创作服务平台“写长文”的发布格式，产物为纯文本长文，不依赖图片素材。",
			TitleMaxRunes: 64,
			BodyMaxRunes:  8000,
			RequiredFields: []string{
				"title",
				"body",
				"keywords",
			},
			Structure: []string{
				"开头 1 段直接点题，说明读者为什么要继续看。",
				"正文使用 3 到 6 个短小小节，每节有清晰小标题。",
				"每节包含具体方法、判断标准、注意事项或示例，不写空泛口号。",
				"结尾给出可执行清单或下一步建议。",
				"最后自然附上 2 到 5 个相关话题标签。",
			},
			StyleGuidelines: []string{
				"中文表达，口语化但不夸张。",
				"段落短，适合移动端阅读。",
				"保留真实边界，不编造数据、客户案例、平台结果。",
				"标题不要超过 64 个中文字符。",
				"正文不要包含 Markdown 代码块。",
			},
			ValidationRules: []string{
				"标题不能为空且不超过 64 个字符。",
				"正文不能为空。",
				"正文长度建议控制在 8000 字以内。",
				"话题标签从关键词中提炼，不超过 5 个。",
				"知识库证据不足时必须在 warnings 里说明。",
			},
			MediaRequirements:    []string{},
			PublishingCapability: PublishingCapabilityAutomatic,
			AutomationChannel:    "playwright_xiaohongshu_long_article",
		}
	case FormatXiaohongshuImageNote:
		return PublishFormat{
			ID:            FormatXiaohongshuImageNote,
			PlatformType:  "xiaohongshu",
			PlatformName:  "小红书",
			Mode:          "image_note",
			Name:          "小红书图文笔记",
			Description:   "面向小红书图文笔记的短标题、短段落正文和图片交接合同；当前图片选择与发布需要人工完成。",
			TitleMaxRunes: 20,
			BodyMaxRunes:  1000,
			RequiredFields: []string{
				"title",
				"body",
				"keywords",
			},
			Structure: []string{
				"首段直接给出场景、痛点或结论，不使用长文式铺垫。",
				"正文用短段落或清单表达 3 到 5 个重点，每个重点可对应一张图片。",
				"需要图片承载的事实、步骤或对比必须写进人工配图说明，不能假设系统已经生成图片。",
				"结尾给出自然的互动问题或行动建议，并附不超过 5 个相关话题。",
			},
			StyleGuidelines: []string{
				"标题简短具体，避免长文章标题结构。",
				"正文口语化、短句化，适合与图片逐页配合阅读。",
				"不编造体验、数据、效果或图片中不存在的信息。",
				"图片未准备完成时只能生成草稿和人工发布包。",
			},
			ValidationRules: []string{
				"标题不能为空且不超过 20 个字符。",
				"正文不能为空且不超过 1000 个字符。",
				"至少准备 1 张与正文一致的图片，封面和图片顺序必须人工确认。",
				"话题从关键词中提炼，不超过 5 个。",
				"知识证据或图片素材不足时必须在 warnings 里说明。",
			},
			MediaRequirements: []string{
				"至少 1 张与正文内容一致的图片。",
				"人工确认封面、图片顺序和每张图片对应的正文重点。",
				"发布前检查图片版权、隐私和事实一致性。",
			},
			PublishingCapability: PublishingCapabilityManual,
			AutomationChannel:    "manual_xiaohongshu_image_note",
		}
	case FormatGenericImageNote:
		return PublishFormat{
			ID:            FormatGenericImageNote,
			PlatformName:  "通用",
			Mode:          "image_note",
			Name:          "通用图文稿",
			Description:   "面向图文渠道的短文案和配图交接合同；当前需要运营人员补齐图片并人工发布。",
			TitleMaxRunes: 40,
			BodyMaxRunes:  2000,
			RequiredFields: []string{
				"title",
				"body",
				"keywords",
			},
			Structure: []string{
				"开头直接说明场景、问题或结论。",
				"正文用短段落或清单拆分 3 到 5 个重点，并明确可对应的图片内容。",
				"结尾给出行动建议或互动问题。",
			},
			StyleGuidelines: []string{
				"短句、短段落，避免照搬长文章结构。",
				"不描述尚未提供的图片细节，不编造素材中的事实。",
			},
			ValidationRules: []string{
				"标题、正文和关键词不能为空。",
				"标题不超过 40 个字符，正文不超过 2000 个字符。",
				"至少准备 1 张配图，并人工确认封面、顺序、版权和隐私。",
			},
			MediaRequirements: []string{
				"至少 1 张与正文重点一致的图片。",
				"人工确认封面、图片顺序、版权和隐私。",
			},
			PublishingCapability: PublishingCapabilityManual,
			AutomationChannel:    "manual_image_note",
		}
	default:
		return PublishFormat{
			ID:            FormatGenericArticle,
			PlatformType:  "",
			PlatformName:  "通用",
			Mode:          "article",
			Name:          "通用长文章",
			Description:   "通用结构化长文章草稿。",
			TitleMaxRunes: 80,
			BodyMaxRunes:  12000,
			RequiredFields: []string{
				"title",
				"summary",
				"body",
				"keywords",
			},
			Structure: []string{
				"引入",
				"关键观点",
				"执行步骤",
				"总结",
			},
			StyleGuidelines: []string{
				"结构清晰，观点具体。",
				"避免编造事实。",
			},
			ValidationRules: []string{
				"标题、摘要、正文、关键词不能为空。",
			},
			MediaRequirements:    []string{},
			PublishingCapability: PublishingCapabilityPlatform,
			AutomationChannel:    "manual_or_platform_specific",
		}
	}
}

func (format PublishFormat) ValidateDraft(draft GeneratedDraft) error {
	if err := draft.Validate(); err != nil {
		return err
	}
	if format.TitleMaxRunes > 0 && len([]rune(strings.TrimSpace(draft.Title))) > format.TitleMaxRunes {
		return fmt.Errorf("generated title exceeds %s limit of %d characters", format.ID, format.TitleMaxRunes)
	}
	if format.BodyMaxRunes > 0 && len([]rune(strings.TrimSpace(draft.Body))) > format.BodyMaxRunes {
		return fmt.Errorf("generated body exceeds %s limit of %d characters", format.ID, format.BodyMaxRunes)
	}
	return nil
}
