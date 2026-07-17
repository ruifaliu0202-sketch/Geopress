package matrixalerts

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

type LifecycleResult struct {
	Alert       Alert
	CreateAlert bool
	Changed     bool
	EventType   string
	FromStatus  Status
	ToStatus    Status
}

func ApplyDecision(existing *Alert, decision Decision, now time.Time) LifecycleResult {
	if existing == nil {
		if decision.State != DecisionActive {
			return LifecycleResult{}
		}
		alert := Alert{
			ID: newID("mal"), WorkspaceID: decision.WorkspaceID, MediaAccountID: decision.MediaAccountID,
			RuleType: decision.RuleType, ResourceType: decision.ResourceType, ResourceID: decision.ResourceID,
			Status: StatusOpen, Severity: decision.Severity, Title: decision.Title, Message: decision.Message,
			DedupeKey: decision.DedupeKey, Fingerprint: decision.Fingerprint, Evidence: cloneMap(decision.Evidence),
			FirstObservedAt: now, LastObservedAt: now, CurrentCycleStartedAt: now, EvaluatedAt: now,
			OccurrenceCount: 1, Version: 1, CreatedAt: now, UpdatedAt: now,
		}
		return LifecycleResult{Alert: alert, CreateAlert: true, Changed: true, EventType: "detected", ToStatus: StatusOpen}
	}
	next := *existing
	next.EvaluatedAt = now
	if decision.State == DecisionIndeterminate {
		return LifecycleResult{Alert: next}
	}
	if decision.State == DecisionInactive {
		if next.Status == StatusResolved {
			return LifecycleResult{Alert: next}
		}
		from := next.Status
		next.Status = StatusResolved
		next.ResolvedByUserID = ""
		next.ResolvedAt = timePtr(now)
		next.Version++
		next.UpdatedAt = now
		return LifecycleResult{Alert: next, Changed: true, EventType: "auto_resolved", FromStatus: from, ToStatus: StatusResolved}
	}
	if next.Fingerprint == decision.Fingerprint {
		// 同一事实重复出现只推进观察时间，不新增 occurrence/event/version；人工解决状态不会被周期评估覆盖。
		next.LastObservedAt = now
		return LifecycleResult{Alert: next}
	}

	from := next.Status
	next.Severity = decision.Severity
	next.Title = decision.Title
	next.Message = decision.Message
	next.Fingerprint = decision.Fingerprint
	next.Evidence = cloneMap(decision.Evidence)
	next.LastObservedAt = now
	next.OccurrenceCount++
	next.Version++
	next.UpdatedAt = now
	eventType := "occurrence"
	if from == StatusResolved {
		next.RecurrenceCount++
		next.CurrentCycleStartedAt = now
		eventType = "reopened"
	}
	next.Status = StatusOpen
	next.AcknowledgedByUserID = ""
	next.AcknowledgedAt = nil
	next.ResolvedByUserID = ""
	next.ResolvedAt = nil
	return LifecycleResult{Alert: next, Changed: true, EventType: eventType, FromStatus: from, ToStatus: StatusOpen}
}

func ApplyOperatorMutation(current Alert, command Mutation, now time.Time) (Alert, string, error) {
	if command.ExpectedVersion != current.Version {
		return Alert{}, "", ErrVersionConflict
	}
	next := current
	switch command.Action {
	case "acknowledge":
		if current.Status == StatusResolved {
			return Alert{}, "", ErrInvalidTransition
		}
		if current.Status == StatusAcknowledged {
			return current, "", nil
		}
		next.Status = StatusAcknowledged
		next.AcknowledgedByUserID = command.ActorUserID
		next.AcknowledgedAt = timePtr(now)
	case "assign":
		if current.AssigneeUserID == command.AssigneeUserID {
			return current, "", nil
		}
		next.AssigneeUserID = strings.TrimSpace(command.AssigneeUserID)
	case "resolve":
		if current.Status == StatusResolved {
			return current, "", nil
		}
		next.Status = StatusResolved
		next.ResolvedByUserID = command.ActorUserID
		next.ResolvedAt = timePtr(now)
	default:
		return Alert{}, "", ErrInvalidTransition
	}
	next.Version++
	next.UpdatedAt = now
	return next, command.Action, nil
}

func EventForLifecycle(alert Alert, result LifecycleResult, now time.Time) Event {
	return Event{ID: newID("maev"), WorkspaceID: alert.WorkspaceID, AlertID: alert.ID, EventType: result.EventType,
		FromStatus: result.FromStatus, ToStatus: result.ToStatus, Evidence: cloneMap(alert.Evidence), CreatedAt: now}
}

func newID(prefix string) string {
	random := make([]byte, 6)
	_, _ = rand.Read(random)
	return fmt.Sprintf("%s_%d_%s", prefix, time.Now().UTC().UnixNano(), hex.EncodeToString(random))
}

func cloneMap(input map[string]any) map[string]any {
	result := make(map[string]any, len(input))
	for key, value := range input {
		result[key] = value
	}
	return result
}

func timePtr(value time.Time) *time.Time { return &value }
