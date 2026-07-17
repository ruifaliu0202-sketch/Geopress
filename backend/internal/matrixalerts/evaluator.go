package matrixalerts

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"sort"
	"strings"
	"time"

	"geopress/backend/internal/mediametrics"
	"geopress/backend/internal/model"
)

const (
	metricsStaleAfter      = 72 * time.Hour
	followerChangeRatio    = 0.20
	followerChangeAbsolute = 100.0
)

func Evaluate(input EvaluationInput, now time.Time) []Decision {
	if now.IsZero() {
		now = time.Now().UTC()
	}
	decisions := make([]Decision, 0, len(input.Accounts)*5+len(input.PublishJobs))
	for _, account := range input.Accounts {
		decisions = append(decisions,
			evaluateAuthorization(account, input.RuleStates, now),
			evaluateHealth(account, input.RuleStates, now),
			evaluateMetrics(account, input.Platforms[account.PlatformID], input.Snapshots[account.ID], input.RuleStates, now),
			evaluateSync(account, input.SyncJobs[account.ID], input.RuleStates, now),
			evaluateFollower(account, input.Snapshots[account.ID], input.RuleStates, now),
		)
	}
	for _, job := range input.PublishJobs {
		decisions = append(decisions, evaluatePublish(job, input.PublishRuns[job.ID], input.RuleStates, now))
	}
	return decisions
}

func evaluateAuthorization(account model.MediaAccount, states map[string]RuleState, now time.Time) Decision {
	decision := accountDecision(account, RuleAuthorizationExpired, SeverityCritical, "账号授权已过期", "账号需要重新完成平台授权。")
	expiredByTime := account.ExpiresAt != nil && !account.ExpiresAt.After(now)
	expiredByStatus := strings.EqualFold(strings.TrimSpace(account.Status), "expired")
	switch {
	case expiredByTime || expiredByStatus:
		decision.State = DecisionActive
		decision.Evidence = map[string]any{"accountStatus": account.Status, "expiresAt": formatTime(account.ExpiresAt)}
		cycleAnchor := ""
		if state, ok := states[RuleStateKey(account.WorkspaceID, decision.RuleType, decision.ResourceType, decision.ResourceID)]; ok && state.LastDecision == DecisionInactive && state.LastFingerprint != "" {
			cycleAnchor = state.EvaluatedAt.UTC().Format(time.RFC3339Nano)
		}
		decision.Fingerprint = fingerprint(decision.RuleType, account.Status, formatTime(account.ExpiresAt), cycleAnchor)
	case account.ExpiresAt != nil || strings.TrimSpace(account.Status) != "":
		decision.State = DecisionInactive
	default:
		decision.State = DecisionIndeterminate
	}
	return attachRuleState(decision, states, now)
}

func evaluateHealth(account model.MediaAccount, states map[string]RuleState, now time.Time) Decision {
	decision := accountDecision(account, RuleHealthChanged, SeverityWarning, "账号健康状态发生变化", "账号健康状态与已建立的基线不同。")
	current := strings.ToLower(strings.TrimSpace(account.HealthStatus))
	state, found := states[RuleStateKey(account.WorkspaceID, decision.RuleType, decision.ResourceType, decision.ResourceID)]
	if current == "" || current == "unknown" {
		decision.State = DecisionIndeterminate
		return attachRuleState(decision, states, now)
	}
	if !found || state.LastFingerprint == "" {
		decision.State = DecisionInactive
		decision.RuleState = newRuleState(decision, now)
		decision.RuleState.BaselineFingerprint = current
		decision.RuleState.LastFingerprint = current
		decision.RuleState.LastDecision = DecisionInactive
		decision.RuleState.StateData = map[string]any{"healthStatus": current}
		return decision
	}
	if current == state.BaselineFingerprint {
		decision.State = DecisionInactive
		decision.RuleState = state
		decision.RuleState.LastFingerprint = current
		decision.RuleState.LastDecision = DecisionInactive
		decision.RuleState.StateData = map[string]any{"healthStatus": current}
		decision.RuleState.EvaluatedAt = now
		return decision
	}
	if state.LastFingerprint == current {
		if state.LastDecision == DecisionActive {
			activeFingerprint, _ := state.StateData["activeFingerprint"].(string)
			decision.State = DecisionActive
			decision.Fingerprint = activeFingerprint
			decision.Evidence = cloneMap(state.StateData)
		} else {
			decision.State = DecisionInactive
		}
		decision.RuleState = state
		decision.RuleState.LastDecision = decision.State
		decision.RuleState.EvaluatedAt = now
		return decision
	}
	decision.State = DecisionActive
	// 从基线恢复后再次进入同一健康状态属于新周期，恢复时的 evaluated_at 参与指纹以触发 recurrence。
	decision.Fingerprint = fingerprint(decision.RuleType, state.LastFingerprint, current, state.EvaluatedAt.UTC())
	decision.Evidence = map[string]any{"previousHealthStatus": state.LastFingerprint, "healthStatus": current, "healthNotes": account.HealthNotes}
	decision.RuleState = state
	decision.RuleState.LastFingerprint = current
	decision.RuleState.LastDecision = DecisionActive
	decision.RuleState.StateData = cloneMap(decision.Evidence)
	decision.RuleState.StateData["activeFingerprint"] = decision.Fingerprint
	decision.RuleState.EvaluatedAt = now
	return decision
}

func evaluateMetrics(account model.MediaAccount, platform PlatformEvidence, snapshots []model.MediaAccountMetricSnapshot, states map[string]RuleState, now time.Time) Decision {
	decision := accountDecision(account, RuleMetricsStale, SeverityWarning, "账号指标长时间未更新", "该账号曾成功采集指标，但最近一次可观测指标已超过 72 小时。")
	if !platform.MetricIngestionEnabled {
		decision.State = DecisionIndeterminate
		return attachRuleState(decision, states, now)
	}
	latest, found := latestObservedSnapshot(snapshots)
	if !found {
		decision.State = DecisionIndeterminate
		return attachRuleState(decision, states, now)
	}
	age := now.Sub(latest.CapturedAt.UTC())
	if age > metricsStaleAfter {
		decision.State = DecisionActive
		decision.Evidence = map[string]any{"snapshotId": latest.ID, "capturedAt": latest.CapturedAt.UTC().Format(time.RFC3339), "ageHours": int(age.Hours())}
		decision.Fingerprint = fingerprint(decision.RuleType, latest.ID, latest.CapturedAt.UTC())
	} else {
		decision.State = DecisionInactive
	}
	return attachRuleState(decision, states, now)
}

func evaluateSync(account model.MediaAccount, jobs []model.MediaAccountSyncJob, states map[string]RuleState, now time.Time) Decision {
	decision := accountDecision(account, RuleSyncExhausted, SeverityCritical, "账号同步重试已耗尽", "最近一次同步任务已失败且达到最大尝试次数。")
	if len(jobs) == 0 {
		decision.State = DecisionIndeterminate
		return attachRuleState(decision, states, now)
	}
	sort.Slice(jobs, func(i, j int) bool { return jobs[i].RequestedAt.After(jobs[j].RequestedAt) })
	job := jobs[0]
	switch {
	case job.Status == "failed" && job.MaxAttempts > 0 && job.AttemptCount >= job.MaxAttempts:
		decision.State = DecisionActive
		decision.Evidence = map[string]any{"syncJobId": job.ID, "attemptCount": job.AttemptCount, "maxAttempts": job.MaxAttempts, "errorCode": job.LastErrorCode, "errorMessage": job.ErrorMessage}
		decision.Fingerprint = fingerprint(decision.RuleType, job.ID, job.AttemptCount, job.LastErrorCode)
	case job.Status == "succeeded":
		decision.State = DecisionInactive
	default:
		decision.State = DecisionIndeterminate
	}
	return attachRuleState(decision, states, now)
}

func evaluateFollower(account model.MediaAccount, snapshots []model.MediaAccountMetricSnapshot, states map[string]RuleState, now time.Time) Decision {
	decision := accountDecision(account, RuleFollowerAnomaly, SeverityCritical, "粉丝数量出现异常变动", "连续观测确认粉丝数量较基线发生大幅变化。")
	points := observedFollowerPoints(snapshots)
	state, found := states[RuleStateKey(account.WorkspaceID, decision.RuleType, decision.ResourceType, decision.ResourceID)]
	if found && state.LastDecision == DecisionActive {
		if active, ok := continueFollowerEpisode(points, state); ok {
			decision.State = DecisionActive
			decision.Fingerprint = active
			decision.Evidence = cloneMap(state.StateData)
			decision.Evidence["latestSnapshotId"] = points[len(points)-1].ID
			return attachRuleState(decision, states, now)
		}
	}
	if len(points) < 4 {
		decision.State = DecisionIndeterminate
		return attachRuleState(decision, states, now)
	}
	for candidateIndex := len(points) - 3; candidateIndex >= 1; candidateIndex-- {
		baseline := points[candidateIndex-1]
		candidate := points[candidateIndex]
		direction, threshold, anomalous := followerThreshold(baseline.Value, candidate.Value)
		if !anomalous || !followerContinues(points[candidateIndex+1:], direction, threshold) {
			continue
		}
		decision.State = DecisionActive
		decision.Fingerprint = fingerprint(decision.RuleType, baseline.ID, candidate.ID, direction)
		decision.Evidence = map[string]any{
			"baselineSnapshotId": baseline.ID, "baselineValue": baseline.Value,
			"candidateSnapshotId": candidate.ID, "candidateValue": candidate.Value,
			"confirmationCount": len(points) - candidateIndex - 1, "direction": direction, "threshold": threshold,
		}
		decision.RuleState = existingOrNewRuleState(decision, states, now)
		decision.RuleState.LastDecision = DecisionActive
		decision.RuleState.LastFingerprint = decision.Fingerprint
		decision.RuleState.StateData = cloneMap(decision.Evidence)
		decision.RuleState.StateData["activeFingerprint"] = decision.Fingerprint
		decision.RuleState.EvaluatedAt = now
		return decision
	}
	decision.State = DecisionInactive
	return attachRuleState(decision, states, now)
}

func evaluatePublish(job model.PublishJob, runs []model.PublishJobRun, states map[string]RuleState, now time.Time) Decision {
	decision := Decision{WorkspaceID: job.WorkspaceID, MediaAccountID: job.MediaAccountID, RuleType: RulePublishFailed,
		ResourceType: "publish_job", ResourceID: job.ID, Severity: SeverityCritical, Title: "发布任务最终失败",
		Message:   "发布任务已进入最终失败状态，请从发布工作负载查看并重试。",
		DedupeKey: string(RulePublishFailed) + ":publish_job:" + job.ID, Evidence: map[string]any{}}
	sort.Slice(runs, func(i, j int) bool {
		if runs[i].Attempt == runs[j].Attempt {
			return runs[i].CreatedAt.After(runs[j].CreatedAt)
		}
		return runs[i].Attempt > runs[j].Attempt
	})
	switch job.Status {
	case model.PublishJobFailed:
		decision.State = DecisionActive
		attempt, errorMessage := 0, ""
		if len(runs) > 0 {
			attempt, errorMessage = runs[0].Attempt, runs[0].ErrorMessage
		}
		decision.Evidence = map[string]any{"publishJobId": job.ID, "contentId": job.ContentID, "attempt": attempt, "errorMessage": errorMessage, "lastMessage": job.LastMessage}
		decision.Fingerprint = fingerprint(decision.RuleType, job.ID, attempt, errorMessage, job.LastMessage)
	case model.PublishJobSucceeded:
		decision.State = DecisionInactive
	default:
		// queued/running/retrying/manual_pending 都不是最终失败，不改变既有告警。
		decision.State = DecisionIndeterminate
	}
	return attachRuleState(decision, states, now)
}

func accountDecision(account model.MediaAccount, rule RuleType, severity Severity, title, message string) Decision {
	return Decision{WorkspaceID: account.WorkspaceID, MediaAccountID: account.ID, RuleType: rule,
		ResourceType: "media_account", ResourceID: account.ID, Severity: severity, Title: title, Message: message,
		DedupeKey: string(rule) + ":media_account:" + account.ID, Evidence: map[string]any{}}
}

func attachRuleState(decision Decision, states map[string]RuleState, now time.Time) Decision {
	state := existingOrNewRuleState(decision, states, now)
	// indeterminate 表示本轮没有足够证据，不能覆盖上次已知状态，否则短暂缺失会错误解决 active 告警。
	if decision.State != DecisionIndeterminate {
		state.LastDecision = decision.State
		if decision.Fingerprint != "" {
			state.LastFingerprint = decision.Fingerprint
		}
	}
	state.EvaluatedAt = now
	decision.RuleState = state
	return decision
}

func existingOrNewRuleState(decision Decision, states map[string]RuleState, now time.Time) RuleState {
	if state, ok := states[RuleStateKey(decision.WorkspaceID, decision.RuleType, decision.ResourceType, decision.ResourceID)]; ok {
		if state.StateData == nil {
			state.StateData = map[string]any{}
		}
		return state
	}
	return newRuleState(decision, now)
}

func newRuleState(decision Decision, now time.Time) RuleState {
	return RuleState{WorkspaceID: decision.WorkspaceID, RuleType: decision.RuleType, ResourceType: decision.ResourceType,
		ResourceID: decision.ResourceID, LastDecision: DecisionIndeterminate, StateData: map[string]any{}, EvaluatedAt: now, Version: 1}
}

type followerPoint struct {
	ID         string
	Value      float64
	CapturedAt time.Time
}

func observedFollowerPoints(snapshots []model.MediaAccountMetricSnapshot) []followerPoint {
	points := []followerPoint{}
	for _, snapshot := range snapshots {
		metric := mediametrics.NormalizeAccountSnapshot(snapshot).FollowerCount
		if metric.Value == nil || metric.Status != mediametrics.StatusObserved || metric.AggregationMode != mediametrics.AggregationPoint {
			continue
		}
		points = append(points, followerPoint{ID: snapshot.ID, Value: *metric.Value, CapturedAt: snapshot.CapturedAt})
	}
	sort.Slice(points, func(i, j int) bool { return points[i].CapturedAt.Before(points[j].CapturedAt) })
	return points
}

func latestObservedSnapshot(snapshots []model.MediaAccountMetricSnapshot) (model.MediaAccountMetricSnapshot, bool) {
	var latest model.MediaAccountMetricSnapshot
	found := false
	for _, snapshot := range snapshots {
		normalized := mediametrics.NormalizeAccountSnapshot(snapshot)
		metrics := []model.NormalizedMetricValue{normalized.FollowerCount, normalized.FollowingCount, normalized.ContentCount,
			normalized.TotalLikeCount, normalized.TotalFavoriteCount, normalized.TotalCommentCount, normalized.TotalShareCount}
		observed := false
		for _, metric := range metrics {
			if metric.Value != nil && metric.Status == mediametrics.StatusObserved {
				observed = true
				break
			}
		}
		if observed && (!found || snapshot.CapturedAt.After(latest.CapturedAt)) {
			latest, found = snapshot, true
		}
	}
	return latest, found
}

func followerThreshold(baseline, candidate float64) (string, float64, bool) {
	if baseline <= 0 {
		return "", 0, false
	}
	delta := candidate - baseline
	if math.Abs(delta) < followerChangeAbsolute || math.Abs(delta)/baseline < followerChangeRatio {
		return "", 0, false
	}
	if delta < 0 {
		return "down", baseline * (1 - followerChangeRatio), true
	}
	return "up", baseline * (1 + followerChangeRatio), true
}

func followerContinues(points []followerPoint, direction string, threshold float64) bool {
	if len(points) < 2 {
		return false
	}
	for _, point := range points {
		if (direction == "down" && point.Value > threshold) || (direction == "up" && point.Value < threshold) {
			return false
		}
	}
	return true
}

func continueFollowerEpisode(points []followerPoint, state RuleState) (string, bool) {
	if len(points) == 0 {
		return "", false
	}
	direction, _ := state.StateData["direction"].(string)
	threshold, ok := numericStateValue(state.StateData["threshold"])
	if !ok || !followerContinues(points[len(points)-1:], direction, threshold) {
		return "", false
	}
	active, _ := state.StateData["activeFingerprint"].(string)
	return active, active != ""
}

func numericStateValue(value any) (float64, bool) {
	switch typed := value.(type) {
	case float64:
		return typed, true
	case int:
		return float64(typed), true
	default:
		return 0, false
	}
}

func fingerprint(values ...any) string {
	encoded, _ := json.Marshal(values)
	digest := sha256.Sum256(encoded)
	return hex.EncodeToString(digest[:])
}

func formatTime(value *time.Time) string {
	if value == nil {
		return ""
	}
	return value.UTC().Format(time.RFC3339)
}
