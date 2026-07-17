package leads

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"
)

func TestStageGraphAndConversionEvidence(t *testing.T) {
	if !CanTransition(StageNew, StageQualified) || CanTransition(StageNew, StageConverted) {
		t.Fatal("stage graph")
	}
	store := NewMemoryStore()
	service := NewService(store)
	source := DeriveRequest{WorkspaceID: "w", UserID: "u", IdempotencyKey: "k", SourceType: "manual", SourceKey: "s", OccurredAt: time.Now(), Title: "Lead"}
	lead, err := service.Derive(context.Background(), "owner", source)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = service.Transition(context.Background(), "owner", "w", "u", lead.ID, TransitionRequest{Stage: StageConverted, ExpectedVersion: 1}); !errors.Is(err, ErrInvalid) {
		t.Fatalf("conversion err=%v", err)
	}
	if lead.Stage != StageNew {
		t.Fatal("derive must not auto-convert")
	}
}
func TestDeriveIdempotencyAndSourceDedupe(t *testing.T) {
	service := NewService(NewMemoryStore())
	r := DeriveRequest{WorkspaceID: "w", UserID: "u", IdempotencyKey: "one", SourceType: "engagement_conversation", SourceKey: "c", EngagementConversationID: "c", OccurredAt: time.Now()}
	a, err := service.Derive(context.Background(), "admin", r)
	if err != nil {
		t.Fatal(err)
	}
	r.IdempotencyKey = "two"
	b, err := service.Derive(context.Background(), "admin", r)
	if err != nil || a.ID != b.ID {
		t.Fatalf("dedupe a=%#v b=%#v err=%v", a, b, err)
	}
}
func TestContactEncryptionKeyBoundary(t *testing.T) {
	cipher := NewCipher("")
	if cipher.Available() {
		t.Fatal("empty key available")
	}
	if _, err := cipher.Seal("mail@example.test"); !errors.Is(err, ErrContactKeyRequired) {
		t.Fatalf("err=%v", err)
	}
	cipher = NewCipher(strings.Repeat("k", 32))
	sealed, err := cipher.Seal("mail@example.test")
	if err != nil {
		t.Fatal(err)
	}
	plain, err := cipher.Open(sealed)
	if err != nil || plain != "mail@example.test" {
		t.Fatalf("plain=%q err=%v", plain, err)
	}
}

func TestMaskedContactDoesNotRequireKeyAndRawContactDoes(t *testing.T) {
	t.Setenv("GEOPRESS_CRM_DATA_KEY", "")
	service := NewService(NewMemoryStore())
	r := DeriveRequest{WorkspaceID: "w", UserID: "u", IdempotencyKey: "lead", SourceType: "manual", SourceKey: "manual-1", OccurredAt: time.Now()}
	lead, err := service.Derive(context.Background(), "owner", r)
	if err != nil {
		t.Fatal(err)
	}
	contact, err := service.AddContact(context.Background(), "owner", "w", "u", lead.ID, ContactInput{Kind: "email", MaskedValue: "m***@example.test", ConsentStatus: "unknown", ContactStatus: "active"})
	if err != nil || contact.MaskedValue != "m***@example.test" {
		t.Fatalf("masked contact=%#v err=%v", contact, err)
	}
	detail, err := service.Get(context.Background(), "viewer", "w", lead.ID)
	if err != nil || !hasEvent(detail.Events, "contact_added") {
		t.Fatalf("contact audit events=%#v err=%v", detail.Events, err)
	}
	if _, err = service.AddContact(context.Background(), "owner", "w", "u", lead.ID, ContactInput{Kind: "email", Value: "mail@example.test", MaskedValue: "m***@example.test", ConsentStatus: "unknown", ContactStatus: "active"}); !errors.Is(err, ErrContactKeyRequired) {
		t.Fatalf("raw contact err=%v", err)
	}
}

func TestFollowUpEventsAppearInTimeline(t *testing.T) {
	service := NewService(NewMemoryStore())
	lead, err := service.Derive(context.Background(), "owner", DeriveRequest{WorkspaceID: "w", UserID: "u", IdempotencyKey: "follow-lead", SourceType: "manual", SourceKey: "follow-source", OccurredAt: time.Now()})
	if err != nil {
		t.Fatal(err)
	}
	followUp, err := service.AddFollowUp(context.Background(), "owner", "w", "u", lead.ID, FollowUpInput{FollowUpType: "task", DueAt: time.Now().Add(time.Hour), Note: "联系客户", IdempotencyKey: "follow-command"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = service.CompleteFollowUp(context.Background(), "owner", "w", "u", followUp.ID, followUp.Version, "已完成"); err != nil {
		t.Fatal(err)
	}
	detail, err := service.Get(context.Background(), "viewer", "w", lead.ID)
	if err != nil || !hasEvent(detail.Events, "follow_up_created") || !hasEvent(detail.Events, "follow_up_completed") {
		t.Fatalf("follow-up audit events=%#v err=%v", detail.Events, err)
	}
}

func hasEvent(items []Event, eventType string) bool {
	for _, item := range items {
		if item.EventType == eventType {
			return true
		}
	}
	return false
}

func TestDeriveIdempotencyConflictAndNestedEvidenceSanitization(t *testing.T) {
	service := NewService(NewMemoryStore())
	base := DeriveRequest{WorkspaceID: "w", UserID: "u", IdempotencyKey: "same", SourceType: "manual", SourceKey: "stable", OccurredAt: time.Now(), Title: "first", Evidence: map[string]any{"nested": map[string]any{"token": "hidden", "ok": "visible"}}}
	if _, err := service.Derive(context.Background(), "owner", base); err != nil {
		t.Fatal(err)
	}
	base.Title = "changed"
	if _, err := service.Derive(context.Background(), "owner", base); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("expected idempotency conflict, got %v", err)
	}
	base.IdempotencyKey = "new"
	lead, err := service.Derive(context.Background(), "owner", base)
	if err != nil {
		t.Fatal(err)
	}
	detail, err := service.Get(context.Background(), "viewer", "w", lead.ID)
	if err != nil || detail.Sources[0].Evidence["nested"].(map[string]any)["token"] != nil {
		t.Fatalf("evidence was not sanitized: %#v err=%v", detail.Sources, err)
	}
}

func TestSourceEventReplayAndConflict(t *testing.T) {
	service := NewService(NewMemoryStore())
	input := SourceEventInput{EventType: "form_submission", SourceKey: "form-1", OccurredAt: time.Now(), ConsentStatus: "unknown", Payload: map[string]any{"email": "masked"}}
	first, err := service.CreateSourceEvent(context.Background(), "owner", "w", "u", input)
	if err != nil || first.Replayed {
		t.Fatalf("first event=%#v err=%v", first, err)
	}
	second, err := service.CreateSourceEvent(context.Background(), "owner", "w", "u", input)
	if err != nil || !second.Replayed || first.ID != second.ID {
		t.Fatalf("replay event=%#v err=%v", second, err)
	}
	input.Payload = map[string]any{"email": "different"}
	if _, err = service.CreateSourceEvent(context.Background(), "owner", "w", "u", input); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("expected source event conflict, got %v", err)
	}
}

func TestMemoryDeriveRequiresMatchingSourceEvent(t *testing.T) {
	service := NewService(NewMemoryStore())
	request := DeriveRequest{WorkspaceID: "w", UserID: "u", IdempotencyKey: "derive", SourceType: "form_submission", SourceKey: "form-1", SourceEventID: "missing", OccurredAt: time.Now()}
	if _, err := service.Derive(context.Background(), "owner", request); !errors.Is(err, ErrNotFound) {
		t.Fatalf("expected missing source event, got %v", err)
	}
}
