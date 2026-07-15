package service

import (
	"fmt"
	"strings"
	"time"

	"geopress/backend/internal/ai"
	"geopress/backend/internal/model"
)

type VariantPublishBatchTargetCommand struct {
	model.VariantPublishBatchTarget
	ScheduleID string
	JobID      string
}

type VariantPublishBatchCommand struct {
	ID              string
	WorkspaceID     string
	UserID          string
	IdempotencyKey  string
	RequestHash     string
	RequestSnapshot []byte
	Targets         []VariantPublishBatchTargetCommand
	CreatedAt       time.Time
}

type VariantPublishBatchDependencies struct {
	Variants  []model.ContentVariant
	Contents  []model.Content
	Platforms []model.MediaPlatform
	Accounts  []model.MediaAccount
	Schedules []model.PublishSchedule
}

type VariantPublishBatchBuild struct {
	Batch     model.VariantPublishBatch
	Schedules []model.PublishSchedule
	Jobs      []model.PublishJob
	Variants  []model.ContentVariant
}

type VariantPublishBatchService struct{}

func (VariantPublishBatchService) Build(command VariantPublishBatchCommand, dependencies VariantPublishBatchDependencies) (VariantPublishBatchBuild, error) {
	command.ID = strings.TrimSpace(command.ID)
	command.WorkspaceID = strings.TrimSpace(command.WorkspaceID)
	command.UserID = strings.TrimSpace(command.UserID)
	command.IdempotencyKey = strings.TrimSpace(command.IdempotencyKey)
	command.RequestHash = strings.TrimSpace(command.RequestHash)
	if command.ID == "" || command.WorkspaceID == "" || command.UserID == "" || command.IdempotencyKey == "" || command.RequestHash == "" {
		return VariantPublishBatchBuild{}, NewError(ErrorCodeValidation, "batch id, workspace, user, idempotency key, and request hash are required")
	}
	if len(command.Targets) == 0 {
		return VariantPublishBatchBuild{}, NewError(ErrorCodeValidation, "at least one publish target is required")
	}
	if len(command.Targets) > 50 {
		return VariantPublishBatchBuild{}, NewError(ErrorCodeValidation, "publish target limit is 50")
	}

	now := command.CreatedAt.UTC()
	if now.IsZero() {
		now = time.Now().UTC()
	}
	build := VariantPublishBatchBuild{
		Schedules: []model.PublishSchedule{},
		Jobs:      []model.PublishJob{},
		Variants:  []model.ContentVariant{},
	}
	outcomes := make([]model.VariantPublishBatchOutcome, 0, len(command.Targets))
	seen := map[string]bool{}
	updatedVariants := map[string]bool{}
	for _, rawTarget := range command.Targets {
		target := NormalizeVariantPublishBatchTarget(rawTarget.VariantPublishBatchTarget)
		outcome, schedule, job, variant := buildVariantPublishTarget(command, rawTarget, target, dependencies, now, seen)
		outcomes = append(outcomes, outcome)
		if schedule == nil || job == nil || variant == nil {
			continue
		}
		build.Schedules = append(build.Schedules, *schedule)
		build.Jobs = append(build.Jobs, *job)
		if !updatedVariants[variant.ID] {
			updatedVariants[variant.ID] = true
			build.Variants = append(build.Variants, *variant)
		}
	}
	build.Batch = model.VariantPublishBatch{
		ID:              command.ID,
		WorkspaceID:     command.WorkspaceID,
		UserID:          command.UserID,
		IdempotencyKey:  command.IdempotencyKey,
		RequestHash:     command.RequestHash,
		RequestSnapshot: append([]byte(nil), command.RequestSnapshot...),
		Outcomes:        outcomes,
		CreatedAt:       now,
		UpdatedAt:       now,
	}
	return build, nil
}

func NormalizeVariantPublishBatchTarget(target model.VariantPublishBatchTarget) model.VariantPublishBatchTarget {
	target.VariantID = strings.TrimSpace(target.VariantID)
	target.MediaAccountID = strings.TrimSpace(target.MediaAccountID)
	target.Name = strings.TrimSpace(target.Name)
	if target.Frequency == "" {
		target.Frequency = model.PublishScheduleOnce
	}
	if !target.NextRunAt.IsZero() {
		target.NextRunAt = target.NextRunAt.UTC()
	}
	return target
}

func buildVariantPublishTarget(
	command VariantPublishBatchCommand,
	rawTarget VariantPublishBatchTargetCommand,
	target model.VariantPublishBatchTarget,
	dependencies VariantPublishBatchDependencies,
	now time.Time,
	seen map[string]bool,
) (model.VariantPublishBatchOutcome, *model.PublishSchedule, *model.PublishJob, *model.ContentVariant) {
	fail := func(code, message string) (model.VariantPublishBatchOutcome, *model.PublishSchedule, *model.PublishJob, *model.ContentVariant) {
		return model.VariantPublishBatchOutcome{Target: target, Status: model.VariantPublishBatchFailed, Code: code, Error: message}, nil, nil, nil
	}
	if target.VariantID == "" || target.MediaAccountID == "" || target.NextRunAt.IsZero() {
		return fail("invalid_target", "variantId, mediaAccountId, and nextRunAt are required")
	}
	if strings.TrimSpace(rawTarget.ScheduleID) == "" || strings.TrimSpace(rawTarget.JobID) == "" {
		return fail("invalid_target", "schedule and job ids are required")
	}
	if !validPublishFrequency(target.Frequency) {
		return fail("invalid_frequency", "publish frequency is not supported")
	}
	if target.NextRunAt.Before(now) {
		return fail("invalid_schedule_time", "nextRunAt must not be in the past")
	}
	if len([]rune(target.Name)) > 160 {
		return fail("invalid_name", "publish schedule name must not exceed 160 characters")
	}
	key := target.VariantID + "\x00" + target.MediaAccountID + "\x00" + target.NextRunAt.Format(time.RFC3339Nano)
	if seen[key] {
		return fail("duplicate_target", "publish target is duplicated in this batch")
	}
	seen[key] = true

	variant, found := variantPublishVariant(dependencies.Variants, command.WorkspaceID, target.VariantID)
	if !found {
		return fail("variant_not_found", "content variant not found")
	}
	if variant.Status == model.ContentVariantPublished || variant.Status == model.ContentVariantFailed || variant.Status == model.ContentVariantArchived {
		return fail("variant_not_publishable", "content variant is not publishable in its current status")
	}
	master, found := variantPublishContent(dependencies.Contents, command.WorkspaceID, variant.MasterContentID)
	if !found {
		return fail("master_not_found", "master content not found")
	}
	platform, found := variantPublishPlatform(dependencies.Platforms, variant.PlatformID)
	if !found || !platform.Enabled {
		return fail("platform_unavailable", "media platform is not available")
	}
	account, found := variantPublishAccount(dependencies.Accounts, command.WorkspaceID, target.MediaAccountID)
	if !found {
		return fail("account_not_found", "media account not found")
	}
	if account.PlatformID != variant.PlatformID {
		return fail("platform_mismatch", "media account does not belong to the variant platform")
	}
	if variant.MediaAccountID != "" && variant.MediaAccountID != account.ID {
		return fail("account_mismatch", "content variant is bound to a different media account")
	}
	if strings.TrimSpace(account.Status) != "connected" {
		return fail("account_not_connected", "media account is not connected")
	}
	if account.ExpiresAt != nil && !account.ExpiresAt.After(now) {
		return fail("account_authorization_expired", "media account authorization has expired")
	}
	_, format, err := validateContentVariantFormat(variant.PublishFormatID, platform)
	if err != nil {
		return fail("format_incompatible", err.Error())
	}
	if existingVariantSchedule(dependencies.Schedules, command.WorkspaceID, variant.ID, account.ID, target.NextRunAt) {
		return fail("schedule_conflict", "the variant is already scheduled for this account and time")
	}

	manual := publishTargetRequiresManualHandoff(format, platform)
	if !manual {
		if reason := AutomaticPublishBlockReason(account); reason != "" {
			return fail("account_publish_restricted", reason)
		}
	}
	jobStatus := model.PublishJobQueued
	outcomeStatus := model.VariantPublishBatchQueued
	lastMessage := "Waiting for scheduled publish window."
	if manual {
		jobStatus = model.PublishJobManual
		outcomeStatus = model.VariantPublishBatchManualPending
		lastMessage = "Manual publishing handoff is required for this format or platform."
	}
	name := target.Name
	if name == "" {
		name = fmt.Sprintf("%s / %s", variant.Title, account.Name)
	}
	schedule := model.PublishSchedule{
		ID:                    strings.TrimSpace(rawTarget.ScheduleID),
		WorkspaceID:           command.WorkspaceID,
		Name:                  name,
		ContentID:             master.ID,
		ContentVariantID:      variant.ID,
		VariantPublishBatchID: command.ID,
		MediaAccountID:        account.ID,
		Frequency:             target.Frequency,
		NextRunAt:             target.NextRunAt,
		Enabled:               true,
		CreatedAt:             now,
	}
	job := model.PublishJob{
		ID:                    strings.TrimSpace(rawTarget.JobID),
		WorkspaceID:           command.WorkspaceID,
		ScheduleID:            schedule.ID,
		ContentID:             master.ID,
		ContentVariantID:      variant.ID,
		VariantPublishBatchID: command.ID,
		MediaAccountID:        account.ID,
		Status:                jobStatus,
		ScheduledAt:           target.NextRunAt,
		LastMessage:           lastMessage,
		AttributionMetadata: map[string]any{
			"source":                "content_variant_batch",
			"variantPublishBatchId": command.ID,
			"contentId":             master.ID,
			"contentVariantId":      variant.ID,
			"generationRequestId":   variant.GenerationRequestID,
			"generationRunId":       variant.GenerationRunID,
			"platformId":            platform.ID,
			"publishFormatId":       variant.PublishFormatID,
			"mediaAccountId":        account.ID,
			"manualHandoff":         manual,
		},
	}
	variant.Status = model.ContentVariantScheduled
	variant.UpdatedAt = now
	outcome := model.VariantPublishBatchOutcome{Target: target, Status: outcomeStatus, Schedule: &schedule, Job: &job}
	return outcome, &schedule, &job, &variant
}

func publishTargetRequiresManualHandoff(format ai.PublishFormat, platform model.MediaPlatform) bool {
	if format.PublishingCapability == ai.PublishingCapabilityManual {
		return true
	}
	if format.PublishingCapability == ai.PublishingCapabilityAutomatic {
		return false
	}
	if format.Mode != "article" {
		return true
	}
	switch strings.TrimSpace(platform.Type) {
	case "xiaohongshu", "netease", "toutiao", "sohu":
		return false
	default:
		return true
	}
}

func validPublishFrequency(value model.PublishScheduleFrequency) bool {
	switch value {
	case model.PublishScheduleOnce, model.PublishScheduleDaily, model.PublishScheduleWeekly, model.PublishScheduleMonthly:
		return true
	default:
		return false
	}
}

func variantPublishVariant(items []model.ContentVariant, workspaceID, variantID string) (model.ContentVariant, bool) {
	for _, item := range items {
		if item.WorkspaceID == workspaceID && item.ID == variantID {
			return item, true
		}
	}
	return model.ContentVariant{}, false
}

func variantPublishContent(items []model.Content, workspaceID, contentID string) (model.Content, bool) {
	for _, item := range items {
		if item.WorkspaceID == workspaceID && item.ID == contentID {
			return item, true
		}
	}
	return model.Content{}, false
}

func variantPublishPlatform(items []model.MediaPlatform, platformID string) (model.MediaPlatform, bool) {
	for _, item := range items {
		if item.ID == platformID {
			return item, true
		}
	}
	return model.MediaPlatform{}, false
}

func variantPublishAccount(items []model.MediaAccount, workspaceID, accountID string) (model.MediaAccount, bool) {
	for _, item := range items {
		if item.WorkspaceID == workspaceID && item.ID == accountID {
			return item, true
		}
	}
	return model.MediaAccount{}, false
}

func existingVariantSchedule(items []model.PublishSchedule, workspaceID, variantID, accountID string, nextRunAt time.Time) bool {
	for _, item := range items {
		if item.WorkspaceID == workspaceID && item.ContentVariantID == variantID && item.MediaAccountID == accountID && item.NextRunAt.Equal(nextRunAt) {
			return true
		}
	}
	return false
}
