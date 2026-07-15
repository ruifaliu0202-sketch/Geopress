package service

import (
	"testing"
	"time"

	"geopress/backend/internal/ai"
	"geopress/backend/internal/domain"
	"geopress/backend/internal/model"
)

func TestVariantPublishBatchBuildsAutomaticAndManualTargetsWithPartialFailures(t *testing.T) {
	now := time.Date(2026, 7, 10, 8, 0, 0, 0, time.UTC)
	platform := model.MediaPlatform{
		ID: "plt_xhs", Name: "XHS", Type: "xiaohongshu", Enabled: true,
		SupportsArticle: true, SupportsImage: true,
		Capabilities: domain.MediaPlatformCapabilities{ContentFormats: []string{"article", "image"}},
	}
	dependencies := VariantPublishBatchDependencies{
		Variants: []model.ContentVariant{
			{ID: "ctv_article", WorkspaceID: "wks_1", MasterContentID: "cnt_1", PlatformID: platform.ID, PublishFormatID: ai.FormatXiaohongshuLongArticle, Status: model.ContentVariantReview, Title: "Article"},
			{ID: "ctv_image", WorkspaceID: "wks_1", MasterContentID: "cnt_1", PlatformID: platform.ID, PublishFormatID: ai.FormatXiaohongshuImageNote, Status: model.ContentVariantReady, Title: "Image"},
		},
		Contents:  []model.Content{{ID: "cnt_1", WorkspaceID: "wks_1"}},
		Platforms: []model.MediaPlatform{platform},
		Accounts: []model.MediaAccount{
			{ID: "acc_ready", WorkspaceID: "wks_1", PlatformID: platform.ID, Name: "Ready", Status: "connected"},
			{ID: "acc_offline", WorkspaceID: "wks_1", PlatformID: platform.ID, Name: "Offline", Status: "pending_login"},
			{ID: "acc_expired", WorkspaceID: "wks_1", PlatformID: platform.ID, Name: "Expired", Status: "connected", ExpiresAt: pointerTime(now.Add(-time.Minute))},
		},
	}
	command := VariantPublishBatchCommand{
		ID: "vpb_1", WorkspaceID: "wks_1", UserID: "usr_1", IdempotencyKey: "key_1", RequestHash: "hash_1", RequestSnapshot: []byte(`{"targets":[]}`), CreatedAt: now,
		Targets: []VariantPublishBatchTargetCommand{
			{VariantPublishBatchTarget: model.VariantPublishBatchTarget{VariantID: "ctv_article", MediaAccountID: "acc_ready", NextRunAt: now.Add(time.Hour)}, ScheduleID: "sch_1", JobID: "job_1"},
			{VariantPublishBatchTarget: model.VariantPublishBatchTarget{VariantID: "ctv_image", MediaAccountID: "acc_ready", NextRunAt: now.Add(2 * time.Hour)}, ScheduleID: "sch_2", JobID: "job_2"},
			{VariantPublishBatchTarget: model.VariantPublishBatchTarget{VariantID: "ctv_article", MediaAccountID: "acc_offline", NextRunAt: now.Add(3 * time.Hour)}, ScheduleID: "sch_3", JobID: "job_3"},
			{VariantPublishBatchTarget: model.VariantPublishBatchTarget{VariantID: "ctv_missing", MediaAccountID: "acc_ready", NextRunAt: now.Add(4 * time.Hour)}, ScheduleID: "sch_4", JobID: "job_4"},
			{VariantPublishBatchTarget: model.VariantPublishBatchTarget{VariantID: "ctv_article", MediaAccountID: "acc_expired", NextRunAt: now.Add(5 * time.Hour)}, ScheduleID: "sch_5", JobID: "job_5"},
		},
	}

	build, err := (VariantPublishBatchService{}).Build(command, dependencies)
	if err != nil {
		t.Fatalf("build batch: %v", err)
	}
	if len(build.Schedules) != 2 || len(build.Jobs) != 2 || len(build.Variants) != 2 || len(build.Batch.Outcomes) != 5 {
		t.Fatalf("unexpected build sizes: schedules=%d jobs=%d variants=%d outcomes=%d", len(build.Schedules), len(build.Jobs), len(build.Variants), len(build.Batch.Outcomes))
	}
	if build.Batch.Outcomes[0].Status != model.VariantPublishBatchQueued || build.Jobs[0].Status != model.PublishJobQueued {
		t.Fatalf("automatic outcome = %#v job=%#v", build.Batch.Outcomes[0], build.Jobs[0])
	}
	if build.Batch.Outcomes[1].Status != model.VariantPublishBatchManualPending || build.Jobs[1].Status != model.PublishJobManual {
		t.Fatalf("manual outcome = %#v job=%#v", build.Batch.Outcomes[1], build.Jobs[1])
	}
	if build.Batch.Outcomes[2].Code != "account_not_connected" || build.Batch.Outcomes[3].Code != "variant_not_found" {
		t.Fatalf("failure outcomes = %#v", build.Batch.Outcomes)
	}
	if build.Batch.Outcomes[4].Code != "account_authorization_expired" {
		t.Fatalf("expired account outcome = %#v", build.Batch.Outcomes[4])
	}
	for _, schedule := range build.Schedules {
		if schedule.ContentID != "cnt_1" || schedule.ContentVariantID == "" || schedule.VariantPublishBatchID != command.ID {
			t.Fatalf("schedule attribution = %#v", schedule)
		}
	}
}

func pointerTime(value time.Time) *time.Time {
	return &value
}

func TestVariantPublishBatchRejectsDuplicateExistingAndBoundAccountTargets(t *testing.T) {
	now := time.Date(2026, 7, 10, 8, 0, 0, 0, time.UTC)
	platform := model.MediaPlatform{ID: "plt_tt", Type: "toutiao", Enabled: true, SupportsArticle: true}
	targetTime := now.Add(time.Hour)
	dependencies := VariantPublishBatchDependencies{
		Variants: []model.ContentVariant{{
			ID: "ctv_1", WorkspaceID: "wks_1", MasterContentID: "cnt_1", PlatformID: platform.ID,
			PublishFormatID: ai.FormatGenericArticle, MediaAccountID: "acc_bound", Status: model.ContentVariantScheduled, Title: "Variant",
		}},
		Contents:  []model.Content{{ID: "cnt_1", WorkspaceID: "wks_1"}},
		Platforms: []model.MediaPlatform{platform},
		Accounts: []model.MediaAccount{
			{ID: "acc_bound", WorkspaceID: "wks_1", PlatformID: platform.ID, Status: "connected"},
			{ID: "acc_other", WorkspaceID: "wks_1", PlatformID: platform.ID, Status: "connected"},
		},
		Schedules: []model.PublishSchedule{{WorkspaceID: "wks_1", ContentVariantID: "ctv_1", MediaAccountID: "acc_bound", NextRunAt: targetTime}},
	}
	command := VariantPublishBatchCommand{
		ID: "vpb_1", WorkspaceID: "wks_1", UserID: "usr_1", IdempotencyKey: "key_1", RequestHash: "hash_1", CreatedAt: now,
		Targets: []VariantPublishBatchTargetCommand{
			{VariantPublishBatchTarget: model.VariantPublishBatchTarget{VariantID: "ctv_1", MediaAccountID: "acc_bound", NextRunAt: targetTime}, ScheduleID: "sch_1", JobID: "job_1"},
			{VariantPublishBatchTarget: model.VariantPublishBatchTarget{VariantID: "ctv_1", MediaAccountID: "acc_other", NextRunAt: targetTime.Add(time.Hour)}, ScheduleID: "sch_2", JobID: "job_2"},
			{VariantPublishBatchTarget: model.VariantPublishBatchTarget{VariantID: "ctv_1", MediaAccountID: "acc_other", NextRunAt: targetTime.Add(time.Hour)}, ScheduleID: "sch_3", JobID: "job_3"},
		},
	}
	build, err := (VariantPublishBatchService{}).Build(command, dependencies)
	if err != nil {
		t.Fatalf("build batch: %v", err)
	}
	if len(build.Schedules) != 0 {
		t.Fatalf("unexpected schedules: %#v", build.Schedules)
	}
	if build.Batch.Outcomes[0].Code != "schedule_conflict" || build.Batch.Outcomes[1].Code != "account_mismatch" || build.Batch.Outcomes[2].Code != "duplicate_target" {
		t.Fatalf("outcomes = %#v", build.Batch.Outcomes)
	}
}

func TestVariantPublishBatchKeepsManualHandoffButRejectsAutomaticRestrictedTarget(t *testing.T) {
	now := time.Date(2026, 7, 10, 8, 0, 0, 0, time.UTC)
	platform := model.MediaPlatform{
		ID: "plt_xhs", Type: "xiaohongshu", Enabled: true, SupportsArticle: true, SupportsImage: true,
		Capabilities: domain.MediaPlatformCapabilities{ContentFormats: []string{"article", "image"}},
	}
	dependencies := VariantPublishBatchDependencies{
		Variants: []model.ContentVariant{
			{ID: "ctv_auto", WorkspaceID: "wks_1", MasterContentID: "cnt_1", PlatformID: platform.ID, PublishFormatID: ai.FormatXiaohongshuLongArticle, Status: model.ContentVariantReady},
			{ID: "ctv_manual", WorkspaceID: "wks_1", MasterContentID: "cnt_1", PlatformID: platform.ID, PublishFormatID: ai.FormatXiaohongshuImageNote, Status: model.ContentVariantReady},
		},
		Contents:  []model.Content{{ID: "cnt_1", WorkspaceID: "wks_1"}},
		Platforms: []model.MediaPlatform{platform},
		Accounts: []model.MediaAccount{{
			ID: "acc_restricted", WorkspaceID: "wks_1", PlatformID: platform.ID, Status: "connected", HealthStatus: "restricted",
		}},
	}
	command := VariantPublishBatchCommand{
		ID: "vpb_restricted", WorkspaceID: "wks_1", UserID: "usr_1", IdempotencyKey: "key", RequestHash: "hash", CreatedAt: now,
		Targets: []VariantPublishBatchTargetCommand{
			{VariantPublishBatchTarget: model.VariantPublishBatchTarget{VariantID: "ctv_auto", MediaAccountID: "acc_restricted", NextRunAt: now.Add(time.Hour)}, ScheduleID: "sch_auto", JobID: "job_auto"},
			{VariantPublishBatchTarget: model.VariantPublishBatchTarget{VariantID: "ctv_manual", MediaAccountID: "acc_restricted", NextRunAt: now.Add(2 * time.Hour)}, ScheduleID: "sch_manual", JobID: "job_manual"},
		},
	}
	build, err := (VariantPublishBatchService{}).Build(command, dependencies)
	if err != nil {
		t.Fatal(err)
	}
	if build.Batch.Outcomes[0].Code != "account_publish_restricted" {
		t.Fatalf("automatic outcome = %#v", build.Batch.Outcomes[0])
	}
	if build.Batch.Outcomes[1].Status != model.VariantPublishBatchManualPending || len(build.Jobs) != 1 {
		t.Fatalf("manual handoff should remain available: %#v", build)
	}
}
