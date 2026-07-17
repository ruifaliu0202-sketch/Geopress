package service

import (
	"testing"
	"time"

	"geopress/backend/internal/model"
)

func TestBuildMediaAccountPublishWorkloadScopesAssociationsAndPaginates(t *testing.T) {
	now := time.Date(2026, 7, 17, 10, 0, 0, 0, time.UTC)
	jobs := []model.PublishJob{
		{ID: "job-new", WorkspaceID: "wks-a", MediaAccountID: "acc-a", ContentID: "content-a", ContentVariantID: "variant-a", ScheduleID: "schedule-a", Status: model.PublishJobFailed, ScheduledAt: now.Add(-time.Minute)},
		{ID: "job-old", WorkspaceID: "wks-a", MediaAccountID: "acc-a", ContentID: "content-a", Status: model.PublishJobSucceeded, ScheduledAt: now.Add(-2 * time.Minute), ExternalURL: "https://example.test/old"},
		{ID: "job-other-account", WorkspaceID: "wks-a", MediaAccountID: "acc-b", Status: model.PublishJobQueued, ScheduledAt: now},
		{ID: "job-other-workspace", WorkspaceID: "wks-b", MediaAccountID: "acc-a", Status: model.PublishJobQueued, ScheduledAt: now},
	}
	result := model.PublishResultRecord{ID: "result-a", WorkspaceID: "wks-a", JobID: "job-new", MediaAccountID: "acc-a", Status: "failed", CreatedAt: now}
	run := model.PublishJobRun{ID: "run-a", WorkspaceID: "wks-a", JobID: "job-new", Attempt: 2, Status: model.PublishJobRunFailed, CreatedAt: now}
	page, err := BuildMediaAccountPublishWorkload(PublishWorkloadInput{
		Jobs:      jobs,
		Schedules: []model.PublishSchedule{{ID: "schedule-a", WorkspaceID: "wks-a", Name: "daily", ContentID: "content-a", MediaAccountID: "acc-a", NextRunAt: now}},
		Contents:  []model.Content{{ID: "content-a", WorkspaceID: "wks-a", Title: "内容"}},
		Variants:  []model.ContentVariant{{ID: "variant-a", WorkspaceID: "wks-a", MasterContentID: "content-a", Title: "渠道稿"}},
		Results:   []model.PublishResultRecord{result, {ID: "cross-result", WorkspaceID: "wks-b", JobID: "job-new", CreatedAt: now.Add(time.Hour)}},
		Runs:      []model.PublishJobRun{run},
	}, PublishWorkloadQuery{WorkspaceID: "wks-a", AccountID: "acc-a", Limit: 1})
	if err != nil {
		t.Fatalf("build workload: %v", err)
	}
	if len(page.Items) != 1 || !page.HasMore || page.NextCursor == "" {
		t.Fatalf("page = %#v", page)
	}
	item := page.Items[0]
	if item.Job.ID != "job-new" || item.Schedule == nil || item.Content == nil || item.Variant == nil || item.LatestResult == nil || item.LatestRun == nil {
		t.Fatalf("associations = %#v", item)
	}
	if page.Summary.Total != 2 || page.Summary.Failed != 1 || page.Summary.Succeeded != 1 {
		t.Fatalf("summary = %#v", page.Summary)
	}

	next, err := BuildMediaAccountPublishWorkload(PublishWorkloadInput{Jobs: jobs}, PublishWorkloadQuery{WorkspaceID: "wks-a", AccountID: "acc-a", Limit: 1, Cursor: page.NextCursor})
	if err != nil {
		t.Fatalf("build cursor page: %v", err)
	}
	if len(next.Items) != 1 || next.Items[0].Job.ID != "job-old" || next.HasMore {
		t.Fatalf("cursor page = %#v", next)
	}
	if _, err := BuildMediaAccountPublishWorkload(PublishWorkloadInput{Jobs: jobs}, PublishWorkloadQuery{WorkspaceID: "wks-a", AccountID: "acc-b", Limit: 1, Cursor: page.NextCursor}); err == nil {
		t.Fatal("expected filter-mismatched cursor error")
	}
}

func TestValidatePublishWorkloadStatus(t *testing.T) {
	for _, status := range []string{"", "all", "failed", "queued,running", "manual_pending,succeeded"} {
		if !ValidatePublishWorkloadStatus(status) {
			t.Fatalf("status %q should be valid", status)
		}
	}
	if ValidatePublishWorkloadStatus("unknown") || ValidatePublishWorkloadStatus("failed,unknown") {
		t.Fatal("unknown status should be rejected")
	}
}
