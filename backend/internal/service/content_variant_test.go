package service

import (
	"testing"
	"time"

	"geopress/backend/internal/ai"
	"geopress/backend/internal/model"
)

func TestContentVariantServiceBuildsChannelTarget(t *testing.T) {
	command, dependencies := validContentVariantFixture()
	item, err := (ContentVariantService{}).Build(command, dependencies)
	if err != nil {
		t.Fatalf("build variant: %v", err)
	}
	if item.MasterContentID != command.MasterContentID || item.PlatformID != command.PlatformID || item.MediaAccountID != command.MediaAccountID {
		t.Fatalf("unexpected target: %#v", item)
	}
	if item.PublishFormatID != ai.FormatXiaohongshuLongArticle || item.Status != model.ContentVariantReady || item.Source != "manual_variant" {
		t.Fatalf("unexpected variant contract: %#v", item)
	}
}

func TestContentVariantServiceRejectsInvalidDependenciesAndTargets(t *testing.T) {
	tests := []struct {
		name     string
		mutate   func(*CreateContentVariantCommand, *ContentVariantDependencies)
		wantCode ErrorCode
	}{
		{name: "publish format required", mutate: func(command *CreateContentVariantCommand, _ *ContentVariantDependencies) {
			command.PublishFormatID = ""
		}, wantCode: ErrorCodeValidation},
		{name: "account platform mismatch", mutate: func(_ *CreateContentVariantCommand, deps *ContentVariantDependencies) {
			deps.MediaAccount.PlatformID = "plt_netease"
		}, wantCode: ErrorCodeValidation},
		{name: "format platform mismatch", mutate: func(command *CreateContentVariantCommand, deps *ContentVariantDependencies) {
			command.PlatformID = "plt_netease"
			deps.Platform = browserArticlePlatformFixture("plt_netease", "netease")
			command.MediaAccountID = ""
			deps.MediaAccount = nil
		}, wantCode: ErrorCodeValidation},
		{name: "copy missing summary", mutate: func(command *CreateContentVariantCommand, _ *ContentVariantDependencies) { command.Summary = "" }, wantCode: ErrorCodeValidation},
		{name: "duplicate target", mutate: func(command *CreateContentVariantCommand, deps *ContentVariantDependencies) {
			deps.ExistingVariants = []model.ContentVariant{{PlatformID: command.PlatformID, PublishFormatID: command.PublishFormatID, MediaAccountID: command.MediaAccountID}}
		}, wantCode: ErrorCodeConflict},
		{name: "generation request wrong master", mutate: func(command *CreateContentVariantCommand, deps *ContentVariantDependencies) {
			command.GenerationRequestID = "gen_1"
			deps.GenerationRequest = &model.GenerationRequest{ID: "gen_1", WorkspaceID: command.WorkspaceID, ContentID: "cnt_other"}
		}, wantCode: ErrorCodeValidation},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			command, dependencies := validContentVariantFixture()
			test.mutate(&command, &dependencies)
			_, err := (ContentVariantService{}).Build(command, dependencies)
			if Code(err) != test.wantCode {
				t.Fatalf("error = %v code = %s, want %s", err, Code(err), test.wantCode)
			}
		})
	}
}

func validContentVariantFixture() (CreateContentVariantCommand, ContentVariantDependencies) {
	now := time.Now().UTC()
	platform := model.MediaPlatform{ID: "plt_xiaohongshu", Type: "xiaohongshu", Enabled: true, SupportsArticle: true, SupportsImage: true}
	platform.EnsureCapabilities()
	command := CreateContentVariantCommand{
		ID: "ctv_1", WorkspaceID: "wks_1", MasterContentID: "cnt_1",
		PlatformID: platform.ID, PublishFormatID: ai.FormatXiaohongshuLongArticle, MediaAccountID: "acc_1",
		Title: "渠道标题", Summary: "渠道摘要", Body: "渠道正文", Keywords: []string{"渠道", "内容"},
		Status: model.ContentVariantReady, CreatedAt: now,
	}
	return command, ContentVariantDependencies{
		MasterContent:    model.Content{ID: "cnt_1", WorkspaceID: "wks_1"},
		Platform:         platform,
		MediaAccount:     &model.MediaAccount{ID: "acc_1", WorkspaceID: "wks_1", PlatformID: platform.ID},
		ExistingVariants: []model.ContentVariant{},
	}
}

func browserArticlePlatformFixture(id string, platformType string) model.MediaPlatform {
	platform := model.MediaPlatform{ID: id, Type: platformType, Enabled: true, SupportsArticle: true}
	platform.EnsureCapabilities()
	return platform
}
