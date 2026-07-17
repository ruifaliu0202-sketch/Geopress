package matrixalerts

import (
	"testing"
	"time"

	"geopress/backend/internal/model"
)

func TestEvaluatorEvidenceRules(t *testing.T) {
	now := time.Date(2026, 7, 17, 12, 0, 0, 0, time.UTC)
	base := model.MediaAccount{ID: "acc", WorkspaceID: "wks", PlatformID: "plt", Status: "connected", HealthStatus: "healthy"}

	t.Run("authorization requires explicit expiry", func(t *testing.T) {
		active := base
		active.Status = "expired"
		if got := evaluateAuthorization(active, nil, now).State; got != DecisionActive {
			t.Fatalf("expired state=%s", got)
		}
		if got := evaluateAuthorization(base, nil, now).State; got != DecisionInactive {
			t.Fatalf("connected state=%s", got)
		}
		unknown := base
		unknown.Status = ""
		unknown.ExpiresAt = nil
		if got := evaluateAuthorization(unknown, nil, now).State; got != DecisionIndeterminate {
			t.Fatalf("unknown state=%s", got)
		}
	})

	t.Run("health establishes baseline before change", func(t *testing.T) {
		baseline := evaluateHealth(base, nil, now)
		if baseline.State != DecisionInactive || baseline.RuleState.LastFingerprint != "healthy" {
			t.Fatalf("baseline=%#v", baseline)
		}
		states := map[string]RuleState{RuleStateKey("wks", RuleHealthChanged, "media_account", "acc"): baseline.RuleState}
		changed := base
		changed.HealthStatus = "restricted"
		active := evaluateHealth(changed, states, now.Add(time.Minute))
		if active.State != DecisionActive || active.Evidence["healthStatus"] != "restricted" {
			t.Fatalf("changed=%#v", active)
		}
		states[RuleStateKey("wks", RuleHealthChanged, "media_account", "acc")] = active.RuleState
		unknown := changed
		unknown.HealthStatus = "unknown"
		indeterminate := evaluateHealth(unknown, states, now.Add(90*time.Second))
		if indeterminate.State != DecisionIndeterminate || indeterminate.RuleState.LastDecision != DecisionActive {
			t.Fatalf("indeterminate=%#v", indeterminate)
		}
		states[RuleStateKey("wks", RuleHealthChanged, "media_account", "acc")] = indeterminate.RuleState
		repeated := evaluateHealth(changed, states, now.Add(2*time.Minute))
		if repeated.State != DecisionActive || repeated.Fingerprint != active.Fingerprint {
			t.Fatalf("repeated=%#v", repeated)
		}
		states[RuleStateKey("wks", RuleHealthChanged, "media_account", "acc")] = repeated.RuleState
		recovered := evaluateHealth(base, states, now.Add(3*time.Minute))
		if recovered.State != DecisionInactive || recovered.RuleState.LastFingerprint != "healthy" {
			t.Fatalf("recovered=%#v", recovered)
		}
		states[RuleStateKey("wks", RuleHealthChanged, "media_account", "acc")] = recovered.RuleState
		recurred := evaluateHealth(changed, states, now.Add(4*time.Minute))
		if recurred.State != DecisionActive || recurred.Fingerprint == active.Fingerprint {
			t.Fatalf("recurred=%#v", recurred)
		}
	})

	t.Run("stale metrics require support and an observed snapshot", func(t *testing.T) {
		oldZero := observedSnapshot("old", now.Add(-96*time.Hour), 0)
		if got := evaluateMetrics(base, PlatformEvidence{}, []model.MediaAccountMetricSnapshot{oldZero}, nil, now).State; got != DecisionIndeterminate {
			t.Fatalf("unsupported state=%s", got)
		}
		platform := PlatformEvidence{MetricIngestionEnabled: true}
		if got := evaluateMetrics(base, platform, nil, nil, now).State; got != DecisionIndeterminate {
			t.Fatalf("missing state=%s", got)
		}
		if got := evaluateMetrics(base, platform, []model.MediaAccountMetricSnapshot{oldZero}, nil, now).State; got != DecisionActive {
			t.Fatalf("observed zero stale state=%s", got)
		}
		freshZero := observedSnapshot("fresh", now.Add(-time.Hour), 0)
		if got := evaluateMetrics(base, platform, []model.MediaAccountMetricSnapshot{freshZero}, nil, now).State; got != DecisionInactive {
			t.Fatalf("fresh state=%s", got)
		}
	})

	t.Run("sync exhaustion requires terminal attempts", func(t *testing.T) {
		failed := model.MediaAccountSyncJob{ID: "sync", Status: "failed", AttemptCount: 3, MaxAttempts: 3, RequestedAt: now}
		if got := evaluateSync(base, []model.MediaAccountSyncJob{failed}, nil, now).State; got != DecisionActive {
			t.Fatalf("failed state=%s", got)
		}
		failed.AttemptCount = 2
		if got := evaluateSync(base, []model.MediaAccountSyncJob{failed}, nil, now).State; got != DecisionIndeterminate {
			t.Fatalf("remaining state=%s", got)
		}
		failed.Status = "succeeded"
		if got := evaluateSync(base, []model.MediaAccountSyncJob{failed}, nil, now).State; got != DecisionInactive {
			t.Fatalf("succeeded state=%s", got)
		}
	})

	t.Run("follower anomaly needs point observations and two confirmations", func(t *testing.T) {
		points := []model.MediaAccountMetricSnapshot{
			observedSnapshot("p1", now.Add(-4*time.Hour), 1000),
			observedSnapshot("p2", now.Add(-3*time.Hour), 700),
			observedSnapshot("p3", now.Add(-2*time.Hour), 690),
			observedSnapshot("p4", now.Add(-time.Hour), 680),
		}
		if got := evaluateFollower(base, points[:3], nil, now).State; got != DecisionIndeterminate {
			t.Fatalf("unconfirmed state=%s", got)
		}
		active := evaluateFollower(base, points, nil, now)
		if active.State != DecisionActive || active.Evidence["confirmationCount"] != 2 {
			t.Fatalf("active=%#v", active)
		}
		unavailable := points
		unavailable[0].RawMetrics = map[string]any{}
		if got := evaluateFollower(base, unavailable, nil, now).State; got != DecisionIndeterminate {
			t.Fatalf("unavailable state=%s", got)
		}
	})

	t.Run("publish failure excludes manual handoff and resolves on success", func(t *testing.T) {
		job := model.PublishJob{ID: "job", WorkspaceID: "wks", MediaAccountID: "acc", Status: model.PublishJobFailed}
		if got := evaluatePublish(job, nil, nil, now).State; got != DecisionActive {
			t.Fatalf("failed state=%s", got)
		}
		job.Status = model.PublishJobManual
		if got := evaluatePublish(job, nil, nil, now).State; got != DecisionIndeterminate {
			t.Fatalf("manual state=%s", got)
		}
		job.Status = model.PublishJobSucceeded
		if got := evaluatePublish(job, nil, nil, now).State; got != DecisionInactive {
			t.Fatalf("succeeded state=%s", got)
		}
	})
}

func TestAlertLifecycleDeduplicationAndRecurrence(t *testing.T) {
	now := time.Date(2026, 7, 17, 12, 0, 0, 0, time.UTC)
	decision := Decision{WorkspaceID: "wks", RuleType: RuleSyncExhausted, ResourceType: "media_account", ResourceID: "acc", DedupeKey: "sync:acc", Fingerprint: "one", State: DecisionActive, Severity: SeverityCritical, Evidence: map[string]any{"job": "one"}}
	created := ApplyDecision(nil, decision, now)
	if !created.CreateAlert || created.Alert.OccurrenceCount != 1 || created.EventType != "detected" {
		t.Fatalf("created=%#v", created)
	}
	repeated := ApplyDecision(&created.Alert, decision, now.Add(time.Minute))
	if repeated.Changed || repeated.Alert.Version != 1 || !repeated.Alert.EvaluatedAt.Equal(now.Add(time.Minute)) || !repeated.Alert.LastObservedAt.Equal(now.Add(time.Minute)) {
		t.Fatalf("repeated=%#v", repeated)
	}

	resolved := created.Alert
	resolved.Status = StatusResolved
	resolved.ResolvedAt = timePtr(now)
	sameResolved := ApplyDecision(&resolved, decision, now.Add(2*time.Minute))
	if sameResolved.Alert.Status != StatusResolved || sameResolved.Changed {
		t.Fatalf("same resolved=%#v", sameResolved)
	}
	decision.Fingerprint = "two"
	reopened := ApplyDecision(&resolved, decision, now.Add(3*time.Minute))
	if reopened.Alert.Status != StatusOpen || reopened.Alert.OccurrenceCount != 2 || reopened.Alert.RecurrenceCount != 1 || reopened.EventType != "reopened" {
		t.Fatalf("reopened=%#v", reopened)
	}
}

func observedSnapshot(id string, capturedAt time.Time, followers int) model.MediaAccountMetricSnapshot {
	return model.MediaAccountMetricSnapshot{ID: id, WorkspaceID: "wks", MediaAccountID: "acc", CapturedAt: capturedAt, FollowerCount: followers,
		RawMetrics: map[string]any{"normalization": map[string]any{
			"metricCoverage":  map[string]any{"followerCount": "observed"},
			"aggregationMode": map[string]any{"followerCount": "point_in_time"},
		}}}
}
