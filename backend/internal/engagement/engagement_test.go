package engagement

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"geopress/backend/internal/domain"
)

func validImport(key string) ImportRequest {
	return ImportRequest{WorkspaceID: "wks_1", UserID: "usr_1", MediaAccountID: "acc_1", PlatformID: "plt_1", PlatformType: "fixture",
		IdempotencyKey: key, SourceDigest: "sha256:fixture", CheckpointCursor: "cursor-1", Conversations: []ImportConversation{{
			SourceKey: "thread-1", Channel: ChannelCommentThread,
			Participants: []ImportedParticipant{{SourceKey: "participant-1", Role: "external", DisplayName: "客户"}},
			Messages:     []ImportedMessage{{SourceKey: "message-1", ParticipantKey: "participant-1", Body: "请问还有库存吗？", OccurredAt: time.Now().UTC()}},
		}}}
}

func TestImportIsIdempotentAndUnreadIsPerUser(t *testing.T) {
	store := NewMemoryStore()
	service := NewService(store, NewDefaultRegistry())
	ctx := context.Background()
	request := validImport("import-key")
	first, err := service.Import(ctx, "owner", request)
	if err != nil || first.ImportedCount != 1 || first.DuplicateCount != 0 {
		t.Fatalf("first import=%#v err=%v", first, err)
	}
	second, err := service.Import(ctx, "owner", request)
	if err != nil || !second.Replayed || second.ImportedCount != 1 {
		t.Fatalf("replay=%#v err=%v", second, err)
	}
	page, err := service.List(ctx, "viewer", Query{WorkspaceID: "wks_1", UserID: "usr_1", UnreadOnly: true})
	if err != nil || len(page.Items) != 1 || page.Items[0].UnreadCount != 1 {
		t.Fatalf("page=%#v err=%v", page, err)
	}
	if _, err = service.MarkRead(ctx, "viewer", "wks_1", "usr_1", page.Items[0].ID, 1); !errors.Is(err, ErrForbidden) {
		t.Fatalf("viewer mutation err=%v", err)
	}
	read, err := service.MarkRead(ctx, "owner", "wks_1", "usr_1", page.Items[0].ID, 1)
	if err != nil || read.UnreadCount != 0 {
		t.Fatalf("read=%#v err=%v", read, err)
	}
	other, _ := service.List(ctx, "viewer", Query{WorkspaceID: "wks_1", UserID: "usr_2", UnreadOnly: true})
	if len(other.Items) != 1 || other.Items[0].UnreadCount != 1 {
		t.Fatalf("other reader=%#v", other)
	}
}

func TestImportRejectsConflictingReplayAndBounds(t *testing.T) {
	service := NewService(NewMemoryStore(), nil)
	request := validImport("same")
	if _, err := service.Import(context.Background(), "owner", request); err != nil {
		t.Fatal(err)
	}
	request.Conversations[0].Messages[0].Body = "changed"
	if _, err := service.Import(context.Background(), "owner", request); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("conflict err=%v", err)
	}
	invalid := validImport("empty-digest")
	invalid.SourceDigest = ""
	if _, err := service.Import(context.Background(), "owner", invalid); !errors.Is(err, ErrInvalid) {
		t.Fatalf("empty digest err=%v", err)
	}
	invalid = validImport("long-cursor")
	invalid.CheckpointCursor = strings.Repeat("x", 2001)
	if _, err := service.Import(context.Background(), "owner", invalid); !errors.Is(err, ErrInvalid) {
		t.Fatalf("long cursor err=%v", err)
	}
}

func TestSanitizeEvidenceDropsSensitiveKeysAndBoundsText(t *testing.T) {
	result := SanitizeEvidence(map[string]any{"token": "secret", "Cookie": "session", "safe": strings.Repeat("界", 3000), "nested": map[string]any{"authorization": "secret", "count": 3}})
	if _, ok := result["token"]; ok {
		t.Fatal("token retained")
	}
	if _, ok := result["Cookie"]; ok {
		t.Fatal("cookie retained")
	}
	if len([]rune(result["safe"].(string))) != maxEvidenceText {
		t.Fatalf("safe length=%d", len([]rune(result["safe"].(string))))
	}
	if _, ok := result["nested"].(map[string]any)["authorization"]; ok {
		t.Fatal("nested secret retained")
	}
}

func TestSanitizeEvidenceBoundsNestedDepth(t *testing.T) {
	result := SanitizeEvidence(map[string]any{"one": map[string]any{"two": map[string]any{"three": map[string]any{"four": map[string]any{"five": "hidden"}}}}})
	four := result["one"].(map[string]any)["two"].(map[string]any)["three"].(map[string]any)["four"]
	if four != "[truncated]" {
		t.Fatalf("deep evidence=%#v", result)
	}
}

type fixtureConnector struct{}

func (fixtureConnector) PlatformType() string  { return "fixture" }
func (fixtureConnector) Supports(Channel) bool { return true }
func (fixtureConnector) Reply(context.Context, Conversation, Message) (string, map[string]any, error) {
	return "external-1", map[string]any{}, nil
}
func (fixtureConnector) SupportsIngestion(Channel) bool { return true }
func (fixtureConnector) Pull(context.Context, PullRequest) (PullResult, error) {
	return PullResult{NextCheckpoint: "next"}, nil
}

func TestConnectorCapabilitiesMustBeRegisteredAndEnabled(t *testing.T) {
	registry := NewRegistry(fixtureConnector{})
	registry.RegisterIngestion(fixtureConnector{})
	if _, ok := registry.ResolveIngestion("fixture", ChannelDirectMessage); !ok {
		t.Fatal("ingestion connector missing")
	}
	store := NewMemoryStore()
	service := NewService(store, registry)
	if _, err := service.Import(context.Background(), "owner", validImport("seed")); err != nil {
		t.Fatal(err)
	}
	page, _ := service.List(context.Background(), "viewer", Query{WorkspaceID: "wks_1", UserID: "usr_1"})
	caps := domain.MediaPlatformCapabilities{Capabilities: []domain.ConnectorCapabilityContract{{Name: domain.ConnectorCapabilityCommentReply, Mode: domain.ConnectorCapabilityModeAPI, Enabled: true}}}.WithDefaults()
	command, err := service.CreateReply(context.Background(), "owner", caps, ReplyRequest{WorkspaceID: "wks_1", UserID: "usr_1", ConversationID: page.Items[0].ID, Body: "有库存", IdempotencyKey: "reply-1"})
	if err != nil || command.Mode != "connector" || command.Status != "queued" {
		t.Fatalf("command=%#v err=%v", command, err)
	}
	manual, err := service.CreateReply(context.Background(), "owner", domain.MediaPlatformCapabilities{}.WithDefaults(), ReplyRequest{WorkspaceID: "wks_1", UserID: "usr_1", ConversationID: page.Items[0].ID, Body: "人工回复", IdempotencyKey: "reply-2"})
	if err != nil || manual.Status != "manual_required" {
		t.Fatalf("manual=%#v err=%v", manual, err)
	}
}

func TestConversationTransitionsAndConfirmationBounds(t *testing.T) {
	if !CanTransition(ConversationOpen, ConversationResolved) || CanTransition(ConversationResolved, ConversationPending) {
		t.Fatal("transition graph invalid")
	}
	service := NewService(NewMemoryStore(), nil)
	_, err := service.ConfirmManual(context.Background(), "owner", ManualConfirmation{WorkspaceID: "wks", UserID: "usr", CommandID: "cmd", EvidenceNote: strings.Repeat("x", 2001)})
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("long evidence err=%v", err)
	}
}
