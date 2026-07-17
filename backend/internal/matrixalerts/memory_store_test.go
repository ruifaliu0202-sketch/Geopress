package matrixalerts

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestMemoryStoreConcurrentEvaluationDeduplicates(t *testing.T) {
	store := NewMemoryStore()
	now := time.Now().UTC()
	decision := Decision{WorkspaceID: "wks", RuleType: RuleSyncExhausted, ResourceType: "media_account", ResourceID: "acc",
		State: DecisionActive, Severity: SeverityCritical, DedupeKey: "sync:acc", Fingerprint: "same", Evidence: map[string]any{"attempt": 3}}
	decision.RuleState = newRuleState(decision, now)
	decision.RuleState.LastDecision = DecisionActive
	decision.RuleState.LastFingerprint = decision.Fingerprint
	var wg sync.WaitGroup
	for range 20 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if err := store.ApplyDecisions(context.Background(), []Decision{decision}, now); err != nil {
				t.Errorf("apply decision: %v", err)
			}
		}()
	}
	wg.Wait()
	page, err := store.List(context.Background(), "wks", Filter{})
	if err != nil || len(page.Items) != 1 || page.Items[0].OccurrenceCount != 1 || page.Items[0].Version != 1 {
		t.Fatalf("page=%#v err=%v", page, err)
	}
	events, err := store.Events(context.Background(), "wks", page.Items[0].ID)
	if err != nil || len(events) != 1 {
		t.Fatalf("events=%#v err=%v", events, err)
	}
}
