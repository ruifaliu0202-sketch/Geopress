package service

import (
	"context"
	"testing"
	"time"

	"geopress/backend/internal/ai"
	"geopress/backend/internal/model"
)

func TestContentVariantGenerationResolvesValidReusedAndFailedTargets(t *testing.T) {
	command, dependencies := contentVariantGenerationFixture()
	existing := model.ContentVariant{
		ID: "ctv_existing", WorkspaceID: command.WorkspaceID, MasterContentID: command.MasterContentID,
		PlatformID: "plt_xhs", PublishFormatID: ai.FormatXiaohongshuLongArticle, MediaAccountID: "acc_xhs",
	}
	dependencies.ExistingVariants = []model.ContentVariant{existing}
	command.Targets = []ContentVariantGenerationTarget{
		{PlatformID: "plt_xhs", PublishFormatID: ai.FormatXiaohongshuLongArticle, MediaAccountID: "acc_xhs"},
		{PlatformID: "plt_xhs", PublishFormatID: ai.FormatXiaohongshuImageNote},
		{PlatformID: "plt_netease", PublishFormatID: ai.FormatGenericArticle, MediaAccountID: "acc_xhs"},
		{PlatformID: "plt_xhs", PublishFormatID: ai.FormatXiaohongshuImageNote},
	}

	resolutions, err := (ContentVariantGenerationService{}).ResolveTargets(command, dependencies)
	if err != nil {
		t.Fatalf("resolve targets: %v", err)
	}
	if len(resolutions) != 4 {
		t.Fatalf("resolution count = %d, want 4", len(resolutions))
	}
	if resolutions[0].ExistingVariant == nil || resolutions[0].ExistingVariant.ID != existing.ID {
		t.Fatalf("first target should reuse existing variant: %#v", resolutions[0])
	}
	if resolutions[1].Error != nil || resolutions[1].PublishFormat.ID != ai.FormatXiaohongshuImageNote {
		t.Fatalf("second target should be generation-ready: %#v", resolutions[1])
	}
	if Code(resolutions[2].Error) != ErrorCodeValidation {
		t.Fatalf("account mismatch code = %s error = %v", Code(resolutions[2].Error), resolutions[2].Error)
	}
	if Code(resolutions[3].Error) != ErrorCodeConflict {
		t.Fatalf("duplicate code = %s error = %v", Code(resolutions[3].Error), resolutions[3].Error)
	}
}

func TestContentVariantGenerationBuildsDistinctChannelCopiesAndProvenance(t *testing.T) {
	command, dependencies := contentVariantGenerationFixture()
	command.Targets = []ContentVariantGenerationTarget{
		{PlatformID: "plt_xhs", PublishFormatID: ai.FormatXiaohongshuLongArticle, MediaAccountID: "acc_xhs"},
		{PlatformID: "plt_xhs", PublishFormatID: ai.FormatXiaohongshuImageNote},
	}
	service := ContentVariantGenerationService{}
	resolutions, err := service.ResolveTargets(command, dependencies)
	if err != nil {
		t.Fatalf("resolve targets: %v", err)
	}
	provider := ai.NewMockProvider()
	var bodies []string
	for index, resolution := range resolutions {
		request, err := service.BuildAIRequest(command, dependencies, resolution)
		if err != nil {
			t.Fatalf("build request %d: %v", index, err)
		}
		if request.MasterContent == nil || request.MasterContent.ID != command.MasterContentID || request.VariantTarget == nil {
			t.Fatalf("request %d lost canonical or target context: %#v", index, request)
		}
		response, err := provider.Generate(context.Background(), request)
		if err != nil {
			t.Fatalf("generate target %d: %v", index, err)
		}
		records, err := service.BuildRecords(command, dependencies, resolution, "gen_"+string(rune('a'+index)), "ctv_"+string(rune('a'+index)), response, time.Now().UTC())
		if err != nil {
			t.Fatalf("build records %d: %v", index, err)
		}
		bodies = append(bodies, records.Variant.Body)
		if records.Variant.Body == dependencies.MasterContent.Body {
			t.Fatalf("target %d copied canonical body verbatim", index)
		}
		if records.Variant.GenerationRequestID != records.GenerationRequest.ID || records.Variant.Status != model.ContentVariantReview {
			t.Fatalf("target %d lost generation link: %#v", index, records)
		}
		if records.GenerationRequest.ContentID != command.MasterContentID || records.GenerationRequest.SkillID == "" || records.GenerationRequest.TotalTokens == 0 {
			t.Fatalf("target %d generation provenance incomplete: %#v", index, records.GenerationRequest)
		}
		if records.Variant.Provenance["masterContentId"] != command.MasterContentID || records.Variant.Provenance["publishFormatId"] != resolution.Target.PublishFormatID {
			t.Fatalf("target %d variant provenance incomplete: %#v", index, records.Variant.Provenance)
		}
	}
	if bodies[0] == bodies[1] {
		t.Fatal("long article and image note variants must have distinct bodies")
	}
}

func TestContentVariantGenerationRejectsCrossTenantMasterAndEmptyTargets(t *testing.T) {
	command, dependencies := contentVariantGenerationFixture()
	command.Targets = nil
	_, err := (ContentVariantGenerationService{}).ResolveTargets(command, dependencies)
	if Code(err) != ErrorCodeValidation {
		t.Fatalf("empty targets error = %v code = %s", err, Code(err))
	}
	command.Targets = []ContentVariantGenerationTarget{{PlatformID: "plt_xhs", PublishFormatID: ai.FormatXiaohongshuLongArticle}}
	dependencies.MasterContent.WorkspaceID = "wks_other"
	_, err = (ContentVariantGenerationService{}).ResolveTargets(command, dependencies)
	if Code(err) != ErrorCodeNotFound {
		t.Fatalf("cross tenant master error = %v code = %s", err, Code(err))
	}
}

func contentVariantGenerationFixture() (ContentVariantGenerationCommand, ContentVariantGenerationDependencies) {
	xhs := model.MediaPlatform{ID: "plt_xhs", Name: "小红书", Type: "xiaohongshu", Enabled: true, SupportsArticle: true, SupportsImage: true}
	xhs.EnsureCapabilities()
	netease := browserArticlePlatformFixture("plt_netease", "netease")
	netease.Name = "网易号"
	master := model.Content{
		ID: "cnt_master", WorkspaceID: "wks_1", Title: "内容飞轮方法", Summary: "从稳定输出到复盘沉淀。",
		Body: "先明确受众，再沉淀可复用素材，最后用指标复盘。", Keywords: []string{"内容飞轮", "复盘"}, Source: "manual",
	}
	sourceGeneration := &model.GenerationRequest{ID: "gen_master", WorkspaceID: "wks_1", ContentID: master.ID, Status: "succeeded", SkillPackageVersionID: "spv_1"}
	return ContentVariantGenerationCommand{WorkspaceID: "wks_1", UserID: "usr_1", MasterContentID: master.ID}, ContentVariantGenerationDependencies{
		Workspace:     model.Workspace{ID: "wks_1", Name: "工作区", Type: model.WorkspaceCompany, Industry: "SaaS", Language: "zh-CN", Tone: "克制"},
		MasterContent: master,
		Platforms:     []model.MediaPlatform{xhs, netease},
		MediaAccounts: []model.MediaAccount{
			{ID: "acc_xhs", WorkspaceID: "wks_1", PlatformID: "plt_xhs", Name: "品牌小红书"},
			{ID: "acc_other", WorkspaceID: "wks_other", PlatformID: "plt_xhs", Name: "其他租户账号"},
		},
		ExistingVariants:        []model.ContentVariant{},
		SourceGenerationRequest: sourceGeneration,
	}
}
