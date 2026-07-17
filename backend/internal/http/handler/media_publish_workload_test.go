package handler

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"
	"time"

	"geopress/backend/internal/database"
	publishing "geopress/backend/internal/integration/publisher"
	"geopress/backend/internal/model"
)

func TestMediaAccountPublishWorkloadScopesJoinsAndPaginates(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	now := time.Date(2026, 7, 17, 12, 0, 0, 0, time.UTC)
	handler.mu.Lock()
	handler.schedules = append(handler.schedules, model.PublishSchedule{ID: "schedule-workload", WorkspaceID: "wks_personal", Name: "矩阵发布", ContentID: "cnt_2001", MediaAccountID: "acc_xhs_personal", NextRunAt: now})
	handler.contentVariants = append(handler.contentVariants, model.ContentVariant{ID: "variant-workload", WorkspaceID: "wks_personal", MasterContentID: "cnt_2001", Title: "渠道稿"})
	handler.jobs = append(handler.jobs,
		model.PublishJob{ID: "job-workload-new", WorkspaceID: "wks_personal", ScheduleID: "schedule-workload", ContentID: "cnt_2001", ContentVariantID: "variant-workload", MediaAccountID: "acc_xhs_personal", Status: model.PublishJobFailed, ScheduledAt: now},
		model.PublishJob{ID: "job-workload-old", WorkspaceID: "wks_personal", ContentID: "cnt_2001", MediaAccountID: "acc_xhs_personal", Status: model.PublishJobSucceeded, ScheduledAt: now.Add(-time.Minute), ExternalURL: "https://example.test/workload-old"},
		model.PublishJob{ID: "job-workload-cross", WorkspaceID: "wks_acme", ContentID: "cnt_1001", MediaAccountID: "acc_xhs_acme", Status: model.PublishJobQueued, ScheduledAt: now.Add(time.Minute)},
	)
	handler.publishResults = append(handler.publishResults,
		model.PublishResultRecord{ID: "result-workload-old", WorkspaceID: "wks_personal", JobID: "job-workload-new", MediaAccountID: "acc_xhs_personal", Status: "failed", CreatedAt: now.Add(-time.Minute)},
		model.PublishResultRecord{ID: "result-workload-new", WorkspaceID: "wks_personal", JobID: "job-workload-new", MediaAccountID: "acc_xhs_personal", Status: "failed", ErrorMessage: "publish failed", CreatedAt: now},
	)
	handler.publishJobRuns = append(handler.publishJobRuns,
		model.PublishJobRun{ID: "run-workload-1", WorkspaceID: "wks_personal", JobID: "job-workload-new", Attempt: 1, Status: model.PublishJobRunFailed, CreatedAt: now.Add(-time.Minute)},
		model.PublishJobRun{ID: "run-workload-2", WorkspaceID: "wks_personal", JobID: "job-workload-new", Attempt: 2, Status: model.PublishJobRunFailed, CreatedAt: now},
	)
	handler.mu.Unlock()

	first := publishWorkloadRequest(t, router, "/api/media-account-matrix/acc_xhs_personal/publish-workload?limit=1", "wks_personal")
	if first.Code != http.StatusOK {
		t.Fatalf("first page status=%d body=%s", first.Code, first.Body.String())
	}
	var page model.MediaAccountPublishWorkloadPage
	if err := json.Unmarshal(first.Body.Bytes(), &page); err != nil {
		t.Fatalf("decode first page: %v", err)
	}
	if len(page.Items) != 1 || page.Items[0].Job.ID != "job-workload-new" || !page.HasMore || page.NextCursor == "" {
		t.Fatalf("first page=%#v", page)
	}
	item := page.Items[0]
	if item.Schedule == nil || item.Content == nil || item.Variant == nil || item.LatestResult == nil || item.LatestResult.ID != "result-workload-new" || item.LatestRun == nil || item.LatestRun.ID != "run-workload-2" {
		t.Fatalf("joined item=%#v", item)
	}
	if page.Summary.Total != 2 || page.Summary.Failed != 1 || page.Summary.Succeeded != 1 {
		t.Fatalf("summary=%#v", page.Summary)
	}

	second := publishWorkloadRequest(t, router, "/api/media-account-matrix/acc_xhs_personal/publish-workload?limit=1&cursor="+url.QueryEscape(page.NextCursor), "wks_personal")
	var next model.MediaAccountPublishWorkloadPage
	if second.Code != http.StatusOK || json.Unmarshal(second.Body.Bytes(), &next) != nil || len(next.Items) != 1 || next.Items[0].Job.ID != "job-workload-old" || next.HasMore {
		t.Fatalf("second page status=%d body=%s decoded=%#v", second.Code, second.Body.String(), next)
	}

	failedOnly := publishWorkloadRequest(t, router, "/api/media-account-matrix/publish-workload?accountId=acc_xhs_personal&status=failed", "wks_personal")
	var filtered model.MediaAccountPublishWorkloadPage
	if failedOnly.Code != http.StatusOK || json.Unmarshal(failedOnly.Body.Bytes(), &filtered) != nil || len(filtered.Items) != 1 || filtered.Items[0].Job.ID != "job-workload-new" {
		t.Fatalf("filtered status=%d body=%s", failedOnly.Code, failedOnly.Body.String())
	}

	crossTenant := publishWorkloadRequest(t, router, "/api/media-account-matrix/acc_xhs_acme/publish-workload", "wks_personal")
	if crossTenant.Code != http.StatusNotFound {
		t.Fatalf("cross-tenant status=%d body=%s", crossTenant.Code, crossTenant.Body.String())
	}
}

func TestConfirmPublishJobEnforcesManualPendingStateAndReplay(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	now := time.Now().UTC()
	handler.mu.Lock()
	for _, status := range []model.PublishJobStatus{model.PublishJobQueued, model.PublishJobRunning, model.PublishJobFailed} {
		handler.jobs = append(handler.jobs, model.PublishJob{ID: "job-confirm-" + string(status), WorkspaceID: "wks_personal", ContentID: "cnt_2001", MediaAccountID: "acc_xhs_personal", Status: status, ScheduledAt: now})
	}
	handler.jobs = append(handler.jobs,
		model.PublishJob{ID: "job-confirm-manual", WorkspaceID: "wks_personal", ContentID: "cnt_2001", MediaAccountID: "acc_xhs_personal", Status: model.PublishJobManual, ScheduledAt: now},
		model.PublishJob{ID: "job-confirm-succeeded", WorkspaceID: "wks_personal", ContentID: "cnt_2001", MediaAccountID: "acc_xhs_personal", Status: model.PublishJobSucceeded, ScheduledAt: now, ExternalURL: "https://example.test/existing"},
	)
	initialResults := len(handler.publishResults)
	handler.mu.Unlock()

	for _, status := range []model.PublishJobStatus{model.PublishJobQueued, model.PublishJobRunning, model.PublishJobFailed} {
		rec := sendConfirmPublishRequest(t, router, "job-confirm-"+string(status), "https://example.test/rejected")
		if rec.Code != http.StatusConflict {
			t.Fatalf("status %s confirm=%d body=%s", status, rec.Code, rec.Body.String())
		}
		var body map[string]any
		if json.Unmarshal(rec.Body.Bytes(), &body) != nil || body["code"] != "publish_confirmation_invalid_status" || body["status"] != string(status) {
			t.Fatalf("typed conflict for %s=%s", status, rec.Body.String())
		}
	}

	replay := sendConfirmPublishRequest(t, router, "job-confirm-succeeded", "https://example.test/existing")
	if replay.Code != http.StatusOK {
		t.Fatalf("succeeded replay=%d body=%s", replay.Code, replay.Body.String())
	}
	conflict := sendConfirmPublishRequest(t, router, "job-confirm-succeeded", "https://example.test/different")
	if conflict.Code != http.StatusConflict || !bytes.Contains(conflict.Body.Bytes(), []byte("publish_confirmation_url_conflict")) {
		t.Fatalf("succeeded url conflict=%d body=%s", conflict.Code, conflict.Body.String())
	}

	manual := sendConfirmPublishRequest(t, router, "job-confirm-manual", "https://example.test/manual")
	if manual.Code != http.StatusOK {
		t.Fatalf("manual confirm=%d body=%s", manual.Code, manual.Body.String())
	}
	manualReplay := sendConfirmPublishRequest(t, router, "job-confirm-manual", "https://example.test/manual")
	if manualReplay.Code != http.StatusOK {
		t.Fatalf("manual replay=%d body=%s", manualReplay.Code, manualReplay.Body.String())
	}
	handler.mu.RLock()
	defer handler.mu.RUnlock()
	if len(handler.publishResults) != initialResults+1 {
		t.Fatalf("publish results=%d want=%d", len(handler.publishResults), initialResults+1)
	}
}

func TestCreatePublishJobRunReusesActiveRun(t *testing.T) {
	router, handler := testWorkspaceRouterWithHandler()
	now := time.Now().UTC()
	prepared := publishing.PreparedPost{
		Mode: "browser_automation", PlatformType: "xiaohongshu", PlatformName: "小红书",
		PublishFormatID: "xiaohongshu_long_article", PublishMode: "long_article",
		Title: "冻结标题", Body: "冻结正文", PreparedAt: now,
	}
	snapshot := preparedPostAnyMap(prepared)
	digest, err := database.PublishPackageDigest(snapshot)
	if err != nil {
		t.Fatalf("publish package digest: %v", err)
	}
	job := model.PublishJob{
		ID: "job-active-run", WorkspaceID: "wks_personal", ContentID: "cnt_2001", MediaAccountID: "acc_xhs_personal",
		Status: model.PublishJobRunning, ScheduledAt: now, PackageSnapshot: snapshot,
		PackageVersion: model.PublishPackageVersionCurrent, PackageDigest: digest,
	}
	active := model.PublishJobRun{
		ID: "run-active", WorkspaceID: "wks_personal", JobID: job.ID, Attempt: 2, Status: model.PublishJobRunRunning,
		PreparedPost: snapshot, CreatedAt: now, UpdatedAt: now,
	}
	handler.mu.Lock()
	handler.jobs = append(handler.jobs, job)
	handler.publishJobRuns = append(handler.publishJobRuns, active)
	initialRunCount := len(handler.publishJobRuns)
	handler.mu.Unlock()

	req := httptest.NewRequest(http.MethodPost, "/api/publish-jobs/"+job.ID+"/runs", bytes.NewBufferString(`{}`))
	setWorkspaceJSONHeaders(req)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusAccepted {
		t.Fatalf("active run replay status=%d body=%s", rec.Code, rec.Body.String())
	}
	var response publishJobRunResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &response); err != nil || response.Run.ID != active.ID {
		t.Fatalf("active run replay response=%#v err=%v", response, err)
	}
	handler.mu.RLock()
	defer handler.mu.RUnlock()
	if len(handler.publishJobRuns) != initialRunCount {
		t.Fatalf("active run replay created a duplicate run: %d -> %d", initialRunCount, len(handler.publishJobRuns))
	}
}

func publishWorkloadRequest(t *testing.T, router http.Handler, path, workspaceID string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("Authorization", "Bearer demo-token")
	req.Header.Set("X-Workspace-ID", workspaceID)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func sendConfirmPublishRequest(t *testing.T, router http.Handler, jobID, externalURL string) *httptest.ResponseRecorder {
	t.Helper()
	body := fmt.Sprintf(`{"externalUrl":%q}`, externalURL)
	req := httptest.NewRequest(http.MethodPost, "/api/publish-jobs/"+jobID+"/confirm", bytes.NewBufferString(body))
	setWorkspaceJSONHeaders(req)
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}
