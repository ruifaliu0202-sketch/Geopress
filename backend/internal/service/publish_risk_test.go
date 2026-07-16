package service

import (
	"testing"
	"time"

	"geopress/backend/internal/model"
)

func TestPublishRiskTransitions(t *testing.T) {
	now := time.Date(2026, 7, 15, 8, 0, 0, 0, time.UTC)
	tests := []struct {
		name    string
		signals PublishRiskSignals
		want    PublishRiskStatus
	}{
		{name: "pending", signals: PublishRiskSignals{CollectorStatus: "pending_reconcile", ObservedAt: now}, want: PublishRiskPending},
		{name: "healthy", signals: PublishRiskSignals{ContentStatus: "published_visible", ContentVisible: true, ObservedAt: now}, want: PublishRiskHealthy},
		{name: "restricted", signals: PublishRiskSignals{ContentStatus: "warning", StatusText: "账号异常，限制发布", ObservedAt: now}, want: PublishRiskRestricted},
		{name: "indeterminate warning", signals: PublishRiskSignals{ContentStatus: "warning", StatusText: "作品仅自己可见", ObservedAt: now}, want: PublishRiskIndeterminate},
		{name: "indeterminate empty", signals: PublishRiskSignals{CollectorStatus: "completed", ObservedAt: now}, want: PublishRiskIndeterminate},
	}
	for _, item := range tests {
		t.Run(item.name, func(t *testing.T) {
			if got := EvaluatePublishRisk(item.signals); got.Status != item.want {
				t.Fatalf("status = %q, want %q", got.Status, item.want)
			}
		})
	}
}

func TestPendingRiskRetainsOnlySafeBrowserRuntimeProvenance(t *testing.T) {
	now := time.Date(2026, 7, 15, 8, 0, 0, 0, time.UTC)
	observation := PendingPublishRiskObservation("xiaohongshu", now, map[string]any{
		"engine":           "fingerprint_desktop_chromium",
		"identityRevision": "v2",
		"adapter":          "local_direct",
		"networkClass":     "local",
		"networkRegion":    "cn-east",
		"routeGeneration":  1,
		"routeSession":     "route-session-1",
		"artifactSha256":   "abc123",
		"fingerprintSeed":  1234,
		"executablePath":   "/secret/chrome",
		"proxyPassword":    "secret",
		"viewport":         map[string]any{"width": 1536, "height": 864, "token": "secret"},
	})
	metadata := observation.Metadata()
	runtime := metadata["browserRuntime"].(map[string]any)
	if runtime["engine"] != "fingerprint_desktop_chromium" || runtime["identityRevision"] != "v2" || runtime["networkClass"] != "local" || runtime["routeSession"] != "route-session-1" {
		t.Fatalf("safe provenance missing: %#v", runtime)
	}
	for _, key := range []string{"fingerprintSeed", "executablePath", "proxyPassword"} {
		if _, exists := runtime[key]; exists {
			t.Fatalf("unsafe runtime key retained: %s", key)
		}
	}
	viewport := runtime["viewport"].(map[string]any)
	if _, exists := viewport["token"]; exists {
		t.Fatal("non-numeric viewport field retained")
	}
}

func TestRestrictedObservationSuspendsAutomaticPublishWithoutMutatingOtherOutcomes(t *testing.T) {
	now := time.Date(2026, 7, 15, 8, 0, 0, 0, time.UTC)
	observation := EvaluatePublishRisk(PublishRiskSignals{
		Platform: "xiaohongshu", ContentStatus: "warning", StatusText: "账号已被限制发布",
		EvidenceSource: "content_metadata_sync", ObservedAt: now,
	})
	account, changed := ApplyPublishRiskToAccount(model.MediaAccount{
		ID: "acc_1", HealthStatus: "healthy", CredentialMeta: map[string]string{"browserIdentityRevision": "v2"},
	}, "job_1", observation)
	if !changed || account.HealthStatus != "restricted" {
		t.Fatalf("account was not restricted: %#v", account)
	}
	if account.CredentialMeta["browserIdentityRevision"] != "v2" || account.CredentialMeta["publishRiskJobId"] != "job_1" {
		t.Fatalf("account provenance was not retained: %#v", account.CredentialMeta)
	}
	if AutomaticPublishBlockReason(account) == "" {
		t.Fatal("restricted account should be excluded from automatic publish")
	}
	restored := account
	restored.HealthStatus = "healthy"
	if AutomaticPublishBlockReason(restored) != "" {
		t.Fatal("an explicit operator health restoration should re-enable automatic publish")
	}

	healthy := EvaluatePublishRisk(PublishRiskSignals{ContentVisible: true, ObservedAt: now})
	unchanged, changed := ApplyPublishRiskToAccount(account, "job_2", healthy)
	if changed || unchanged.CredentialMeta["publishRiskJobId"] != "job_1" {
		t.Fatal("healthy content observation should not silently restore a restricted account")
	}
}

func TestRiskObservationIsCopiedToJobAndResult(t *testing.T) {
	observation := PendingPublishRiskObservation("toutiao", time.Date(2026, 7, 15, 8, 0, 0, 0, time.UTC), nil)
	job := ApplyPublishRiskToJob(model.PublishJob{AttributionMetadata: map[string]any{"source": "publish"}}, observation)
	result := ApplyPublishRiskToResult(model.PublishResultRecord{Response: map[string]any{"message": "ok"}}, observation)
	if job.AttributionMetadata["source"] != "publish" || result.Response["message"] != "ok" {
		t.Fatal("existing publish metadata was not retained")
	}
	if job.AttributionMetadata[publishRiskMetadataKey].(map[string]any)["status"] != "pending" {
		t.Fatalf("job risk metadata missing: %#v", job.AttributionMetadata)
	}
	if result.Response[publishRiskMetadataKey].(map[string]any)["status"] != "pending" {
		t.Fatalf("result risk metadata missing: %#v", result.Response)
	}
}
