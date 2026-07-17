package service

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"geopress/backend/internal/model"
)

const (
	DefaultPublishWorkloadLimit = 25
	MaxPublishWorkloadLimit     = 100
)

var ErrPublishWorkloadCursor = errors.New("publish workload cursor is invalid or does not match filters")

var validPublishWorkloadStatuses = map[string]struct{}{
	string(model.PublishJobQueued):    {},
	string(model.PublishJobRunning):   {},
	string(model.PublishJobManual):    {},
	string(model.PublishJobSucceeded): {},
	string(model.PublishJobFailed):    {},
	string(model.PublishJobRetrying):  {},
}

// ValidatePublishWorkloadStatus accepts a comma-separated status filter used by
// the matrix read model. Empty and "all" are intentionally treated as no-op.
func ValidatePublishWorkloadStatus(filter string) bool {
	for _, value := range strings.Split(strings.TrimSpace(filter), ",") {
		value = strings.TrimSpace(value)
		if value == "" || value == "all" {
			continue
		}
		if _, ok := validPublishWorkloadStatuses[value]; !ok {
			return false
		}
	}
	return true
}

type PublishWorkloadQuery struct {
	WorkspaceID string
	AccountID   string
	Status      string
	Limit       int
	Cursor      string
}

type PublishWorkloadInput struct {
	Jobs      []model.PublishJob
	Schedules []model.PublishSchedule
	Contents  []model.Content
	Variants  []model.ContentVariant
	Results   []model.PublishResultRecord
	Runs      []model.PublishJobRun
}

func BuildMediaAccountPublishWorkload(input PublishWorkloadInput, query PublishWorkloadQuery) (model.MediaAccountPublishWorkloadPage, error) {
	query.WorkspaceID = strings.TrimSpace(query.WorkspaceID)
	query.AccountID = strings.TrimSpace(query.AccountID)
	query.Status = strings.TrimSpace(query.Status)
	if query.WorkspaceID == "" {
		return model.MediaAccountPublishWorkloadPage{}, errors.New("workspace id is required")
	}
	if query.Limit < 1 {
		query.Limit = DefaultPublishWorkloadLimit
	}
	if query.Limit > MaxPublishWorkloadLimit {
		return model.MediaAccountPublishWorkloadPage{}, fmt.Errorf("limit must not exceed %d", MaxPublishWorkloadLimit)
	}
	filterDigest := publishWorkloadFilterDigest(query)
	var cursor *model.MediaAccountPublishWorkloadCursor
	if strings.TrimSpace(query.Cursor) != "" {
		decoded, err := DecodePublishWorkloadCursor(query.Cursor, filterDigest)
		if err != nil {
			return model.MediaAccountPublishWorkloadPage{}, err
		}
		cursor = &decoded
	}

	schedules := make(map[string]model.PublishSchedule, len(input.Schedules))
	for _, schedule := range input.Schedules {
		if schedule.WorkspaceID == query.WorkspaceID {
			schedules[schedule.ID] = schedule
		}
	}
	contents := make(map[string]model.Content, len(input.Contents))
	for _, content := range input.Contents {
		if content.WorkspaceID == query.WorkspaceID {
			contents[content.ID] = content
		}
	}
	variants := make(map[string]model.ContentVariant, len(input.Variants))
	for _, variant := range input.Variants {
		if variant.WorkspaceID == query.WorkspaceID {
			variants[variant.ID] = variant
		}
	}
	latestResults := latestPublishResults(input.Results, query.WorkspaceID)
	latestRuns := latestPublishRuns(input.Runs, query.WorkspaceID)
	jobs := make([]model.PublishJob, 0, len(input.Jobs))
	for _, job := range input.Jobs {
		if job.WorkspaceID != query.WorkspaceID || (query.AccountID != "" && job.MediaAccountID != query.AccountID) || !publishStatusMatches(job.Status, query.Status) {
			continue
		}
		jobs = append(jobs, job)
	}
	sort.Slice(jobs, func(left, right int) bool {
		if jobs[left].ScheduledAt.Equal(jobs[right].ScheduledAt) {
			return jobs[left].ID > jobs[right].ID
		}
		return jobs[left].ScheduledAt.After(jobs[right].ScheduledAt)
	})
	page := model.MediaAccountPublishWorkloadPage{Items: []model.MediaAccountPublishWorkload{}, Summary: summarizePublishJobs(jobs)}
	start := 0
	if cursor != nil {
		for index, job := range jobs {
			if job.ScheduledAt.Before(cursor.ScheduledAt) || (job.ScheduledAt.Equal(cursor.ScheduledAt) && job.ID < cursor.ID) {
				start = index
				break
			}
			start = len(jobs)
		}
	}
	end := start + query.Limit
	if end > len(jobs) {
		end = len(jobs)
	}
	page.HasMore = end < len(jobs)
	for _, job := range jobs[start:end] {
		item := model.MediaAccountPublishWorkload{Job: job}
		if schedule, ok := schedules[job.ScheduleID]; ok {
			scheduleCopy := schedule
			item.Schedule = &scheduleCopy
		}
		if content, ok := contents[job.ContentID]; ok {
			contentCopy := content
			item.Content = &contentCopy
		}
		if variant, ok := variants[job.ContentVariantID]; ok {
			variantCopy := variant
			item.Variant = &variantCopy
		}
		if result, ok := latestResults[job.ID]; ok {
			resultCopy := result
			item.LatestResult = &resultCopy
		}
		if run, ok := latestRuns[job.ID]; ok {
			runCopy := run
			item.LatestRun = &runCopy
		}
		page.Items = append(page.Items, item)
	}
	if page.HasMore && len(page.Items) > 0 {
		last := page.Items[len(page.Items)-1].Job
		page.NextCursor = EncodePublishWorkloadCursor(filterDigest, model.MediaAccountPublishWorkloadCursor{ScheduledAt: last.ScheduledAt, ID: last.ID})
	}
	return page, nil
}

func publishStatusMatches(status model.PublishJobStatus, filter string) bool {
	if filter == "" || filter == "all" {
		return true
	}
	for _, value := range strings.Split(filter, ",") {
		if strings.TrimSpace(value) == string(status) {
			return true
		}
	}
	return false
}

func summarizePublishJobs(jobs []model.PublishJob) model.MediaAccountPublishWorkloadSummary {
	summary := model.MediaAccountPublishWorkloadSummary{Total: len(jobs)}
	for _, job := range jobs {
		switch job.Status {
		case model.PublishJobQueued:
			summary.Queued++
		case model.PublishJobRunning:
			summary.Running++
		case model.PublishJobManual:
			summary.ManualPending++
		case model.PublishJobFailed:
			summary.Failed++
		case model.PublishJobSucceeded:
			summary.Succeeded++
		case model.PublishJobRetrying:
			summary.Retrying++
		}
	}
	return summary
}

func latestPublishResults(items []model.PublishResultRecord, workspaceID string) map[string]model.PublishResultRecord {
	latest := map[string]model.PublishResultRecord{}
	for _, item := range items {
		if item.WorkspaceID != workspaceID {
			continue
		}
		current, found := latest[item.JobID]
		if !found || item.CreatedAt.After(current.CreatedAt) || (item.CreatedAt.Equal(current.CreatedAt) && item.ID > current.ID) {
			latest[item.JobID] = item
		}
	}
	return latest
}

func latestPublishRuns(items []model.PublishJobRun, workspaceID string) map[string]model.PublishJobRun {
	latest := map[string]model.PublishJobRun{}
	for _, item := range items {
		if item.WorkspaceID != workspaceID {
			continue
		}
		current, found := latest[item.JobID]
		if !found || item.Attempt > current.Attempt ||
			(item.Attempt == current.Attempt && (item.CreatedAt.After(current.CreatedAt) || (item.CreatedAt.Equal(current.CreatedAt) && item.ID > current.ID))) {
			latest[item.JobID] = item
		}
	}
	return latest
}

type publishWorkloadCursorEnvelope struct {
	Version      int    `json:"v"`
	FilterDigest string `json:"filter"`
	ScheduledAt  string `json:"scheduledAt"`
	ID           string `json:"id"`
}

func EncodePublishWorkloadCursor(filterDigest string, cursor model.MediaAccountPublishWorkloadCursor) string {
	payload, _ := json.Marshal(publishWorkloadCursorEnvelope{Version: 1, FilterDigest: filterDigest, ScheduledAt: cursor.ScheduledAt.UTC().Format(time.RFC3339Nano), ID: cursor.ID})
	return base64.RawURLEncoding.EncodeToString(payload)
}

func DecodePublishWorkloadCursor(raw, filterDigest string) (model.MediaAccountPublishWorkloadCursor, error) {
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil || len(decoded) > 4096 {
		return model.MediaAccountPublishWorkloadCursor{}, ErrPublishWorkloadCursor
	}
	var envelope publishWorkloadCursorEnvelope
	if err = json.Unmarshal(decoded, &envelope); err != nil || envelope.Version != 1 || envelope.FilterDigest != filterDigest || strings.TrimSpace(envelope.ID) == "" {
		return model.MediaAccountPublishWorkloadCursor{}, ErrPublishWorkloadCursor
	}
	scheduledAt, err := time.Parse(time.RFC3339Nano, envelope.ScheduledAt)
	if err != nil {
		return model.MediaAccountPublishWorkloadCursor{}, ErrPublishWorkloadCursor
	}
	return model.MediaAccountPublishWorkloadCursor{ScheduledAt: scheduledAt.UTC(), ID: envelope.ID}, nil
}

func publishWorkloadFilterDigest(query PublishWorkloadQuery) string {
	payload, _ := json.Marshal(struct {
		WorkspaceID string `json:"workspaceId"`
		AccountID   string `json:"accountId"`
		Status      string `json:"status"`
	}{query.WorkspaceID, query.AccountID, query.Status})
	digest := sha256.Sum256(payload)
	return hex.EncodeToString(digest[:])
}
