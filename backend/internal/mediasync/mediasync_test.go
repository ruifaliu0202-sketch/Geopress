package mediasync

import (
	"context"
	"errors"
	"testing"
	"time"

	"geopress/backend/internal/integration/sohu"
	"geopress/backend/internal/integration/toutiao"
	"geopress/backend/internal/integration/xiaohongshu"
	"geopress/backend/internal/model"
)

func TestStateTransitionsAndErrorClassification(t *testing.T) {
	for from, valid := range map[Status][]Status{
		StatusQueued:    {StatusRunning},
		StatusRetryWait: {StatusRunning},
		StatusRunning:   {StatusCompleted, StatusRetryWait, StatusFailed, StatusUnsupported, StatusPendingReconcile},
	} {
		for _, to := range valid {
			if !CanTransition(from, to) {
				t.Fatalf("transition %s -> %s should be legal", from, to)
			}
		}
	}
	if CanTransition(StatusCompleted, StatusRunning) || !IsTerminal(StatusPendingReconcile) {
		t.Fatal("terminal state transition rules are incorrect")
	}
	if got := ClassifyError(context.Canceled); got.Class != ErrorRetryable {
		t.Fatalf("context cancellation class = %s, want retryable", got.Class)
	}
	if got := ClassifyError(errors.New("media account is not logged in")); got.Class != ErrorTerminal {
		t.Fatalf("not-logged-in class = %s, want terminal", got.Class)
	}
	if got := ClassifyError(NewError("sync_unsupported", ErrorUnsupported, "not available", nil)); got.Class != ErrorUnsupported {
		t.Fatalf("unsupported class = %s, want unsupported", got.Class)
	}
}

func TestDefaultRegistryCapabilityMatrix(t *testing.T) {
	registry := NewDefaultRegistry()
	cases := []struct {
		platform string
		typeName SyncType
		want     bool
	}{
		{xiaohongshu.PlatformType, SyncProfile, true}, {xiaohongshu.PlatformType, SyncMetrics, true}, {xiaohongshu.PlatformType, SyncContentMetrics, true}, {xiaohongshu.PlatformType, SyncFull, true},
		{toutiao.PlatformType, SyncProfile, true}, {toutiao.PlatformType, SyncMetrics, true}, {toutiao.PlatformType, SyncContentMetrics, false}, {toutiao.PlatformType, SyncFull, true},
		{sohu.PlatformType, SyncProfile, true}, {sohu.PlatformType, SyncMetrics, false}, {sohu.PlatformType, SyncContentMetrics, false}, {sohu.PlatformType, SyncFull, true},
		{"netease", SyncFull, false},
	}
	for _, test := range cases {
		_, err := registry.Resolve(test.platform, test.typeName)
		if (err == nil) != test.want {
			t.Fatalf("%s/%s supported = %v, want %v (err=%v)", test.platform, test.typeName, err == nil, test.want, err)
		}
	}
}

func TestAccountMappersPreserveCoverageSemantics(t *testing.T) {
	now := time.Date(2026, 7, 17, 1, 2, 3, 0, time.UTC)
	account := model.MediaAccount{ID: "acc", WorkspaceID: "wks", PlatformID: "plt", Name: "原名", MatrixMetadata: map[string]any{"operatorNote": "keep"}}
	xhs := MapXiaohongshuAccount(account, xiaohongshu.AccountMetadataCollectResult{
		CapturedAt: now,
		DataSource: "browser_visible_dom",
		Metadata: xiaohongshu.AccountMetadataSnapshot{
			DisplayName: "新名", RedAccountID: "red-1", FollowerCount: 10,
			AccountStats: map[string]xiaohongshu.CollectedMetric{"粉丝数": {Value: float64Ptr(10)}, "获赞与收藏": {Value: float64Ptr(20)}},
		},
	}, "/profiles/acc", now)
	if xhs.Snapshot.TotalLikeCount != 0 || xhs.Snapshot.TotalFavoriteCount != 0 {
		t.Fatal("combined liked/favorited value must not be split into independent totals")
	}
	normalization := xhs.Snapshot.RawMetrics["normalization"].(map[string]any)
	coverage := normalization["metricCoverage"].(map[string]any)
	if coverage["followerCount"] != CoverageObserved || coverage["followingCount"] != CoverageUnavailable {
		t.Fatalf("unexpected xiaohongshu coverage: %#v", coverage)
	}
	if normalization["engagementRateBasis"] != "unknown" {
		t.Fatalf("account engagement rate basis = %#v, want unknown", normalization["engagementRateBasis"])
	}

	toutiaoResult := toutiao.AccountMetadataCollectResult{CapturedAt: now, Metadata: toutiao.AccountMetadataSnapshot{FollowerCount: 2, UserInfo: map[string]any{"total_fans_count": 2}}}
	toutiaoObservation := MapToutiaoAccount(account, toutiaoResult, "/profiles/acc", now)
	if toutiaoObservation.Snapshot.RawMetrics["normalization"] == nil {
		t.Fatal("toutiao mapper must include normalization metadata")
	}

	sohuObservation := MapSohuAccount(account, sohu.AccountMetadataCollectResult{CapturedAt: now, Metadata: sohu.AccountMetadataSnapshot{StatusName: "账号新手期"}}, "/profiles/acc", now)
	sohuNormalization := sohuObservation.Snapshot.RawMetrics["normalization"].(map[string]any)
	sohuCoverage := sohuNormalization["metricCoverage"].(map[string]any)
	if sohuCoverage["followerCount"] != CoverageUnavailable || sohuObservation.Patch.LastMetricsSyncedAt != nil {
		t.Fatal("sohu mapper must remain profile-only with unavailable numeric metrics")
	}
}

func TestXiaohongshuContentMapperAddsCoverageAndRiskSummary(t *testing.T) {
	now := time.Date(2026, 7, 17, 1, 2, 3, 0, time.UTC)
	result := xiaohongshu.ContentMetadataCollectResult{CapturedAt: now, Status: "matched", DataSource: "browser_dom", ExternalContentID: "note-1", Metadata: &xiaohongshu.ContentMetadataSnapshot{ExternalContentID: "note-1", CapturedAt: now, Confidence: "high", MatchStrategy: "id", Metrics: xiaohongshu.ContentMetricValues{ViewCount: 8, EngagementRate: .25}}}
	observation := MapXiaohongshuContent(model.MediaAccount{ID: "acc", WorkspaceID: "wks", PlatformID: "plt"}, model.MediaPlatform{ID: "plt", Type: xiaohongshu.PlatformType}, model.Content{ID: "cnt"}, model.PublishJob{ID: "job", MediaAccountID: "acc"}, result, now)
	if observation.Metric.ID == "" || observation.Summary["status"] != "matched" {
		t.Fatalf("unexpected content observation: %#v", observation)
	}
	normalization := observation.Metric.AttributionMetadata["normalization"].(map[string]any)
	if normalization["engagementRateBasis"] != "platform_reported" {
		t.Fatalf("content engagement rate basis = %#v", normalization["engagementRateBasis"])
	}
}

func float64Ptr(value float64) *float64 { return &value }
