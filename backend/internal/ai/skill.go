package ai

import "strings"

type WritingSkill struct {
	ID          string `json:"id"`
	Version     string `json:"version"`
	Name        string `json:"name"`
	ContentType string `json:"contentType"`
	Contract    string `json:"contract"`
}

func SelectWritingSkill(contentType string) WritingSkill {
	switch strings.TrimSpace(contentType) {
	case FormatXiaohongshuLongArticle:
		return WritingSkill{
			ID:          "xiaohongshu-long-article-v1",
			Version:     "2026-06-13",
			Name:        "小红书长文创作",
			ContentType: FormatXiaohongshuLongArticle,
			Contract:    "输出适合小红书“写长文”的纯文本内容：标题不超过 64 字，正文短段落、强可读性、包含可执行建议，结尾自然附 2-5 个话题标签。",
		}
	case FormatXiaohongshuImageNote:
		return WritingSkill{
			ID:          "xiaohongshu-image-note-v1",
			Version:     "2026-07-10",
			Name:        "小红书图文笔记创作",
			ContentType: FormatXiaohongshuImageNote,
			Contract:    "输出适合小红书图文笔记的短标题和短段落正文：标题不超过 20 字，正文不超过 1000 字，内容重点能与至少 1 张图片逐项对应；图片由人工准备、检查并发布。",
		}
	case FormatGenericImageNote:
		return WritingSkill{
			ID:          "image-note-structured-v1",
			Version:     "2026-07-10",
			Name:        "通用图文稿创作",
			ContentType: FormatGenericImageNote,
			Contract:    "输出适合配图发布的短标题和短段落正文，正文重点可以与图片逐项对应；系统不假设图片已经生成，素材补齐和发布由人工完成。",
		}
	case FormatBrief:
		return WritingSkill{
			ID:          "brief-actionable",
			Version:     "2026-06-12",
			Name:        "短文创作",
			ContentType: FormatBrief,
			Contract:    "输出一篇适合社媒或短博客的中文短文，观点直接，段落紧凑，保留可执行建议。",
		}
	case FormatCaseStudy:
		return WritingSkill{
			ID:          "case-study-practical",
			Version:     "2026-06-12",
			Name:        "案例稿创作",
			ContentType: FormatCaseStudy,
			Contract:    "输出案例稿，包含背景、挑战、做法、结果和可复用经验，避免编造具体客户和数据。",
		}
	case FormatProductIntro:
		return WritingSkill{
			ID:          "product-intro-clear",
			Version:     "2026-06-12",
			Name:        "产品介绍创作",
			ContentType: FormatProductIntro,
			Contract:    "输出产品介绍稿，突出受众、场景、能力、价值和下一步行动，语气可信克制。",
		}
	default:
		return WritingSkill{
			ID:          "article-structured",
			Version:     "2026-06-12",
			Name:        "长文章创作",
			ContentType: "article",
			Contract:    "输出一篇结构清晰的中文长文章，包含引入、关键观点、执行步骤和总结。",
		}
	}
}
