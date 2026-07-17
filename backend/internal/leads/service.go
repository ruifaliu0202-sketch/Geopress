package leads

import (
	"context"
	"geopress/backend/internal/mediaaccountops"
	"os"
	"strings"
	"time"
)

type Service struct {
	store  Store
	cipher *Cipher
	now    func() time.Time
}

func NewService(store Store) *Service {
	return &Service{store: store, cipher: NewCipher(os.Getenv("GEOPRESS_CRM_DATA_KEY")), now: func() time.Time { return time.Now().UTC() }}
}
func CanRead(role string) bool {
	return mediaaccountops.CanRead(role)
}

func CanMutate(role string) bool {
	return mediaaccountops.CanMutate(role)
}
func (s *Service) List(ctx context.Context, role string, q Query) (Page, error) {
	if !CanRead(role) {
		return Page{}, ErrForbidden
	}
	if q.WorkspaceID == "" || q.Limit > 100 || len(q.Cursor) > 2000 || !ValidStageOrEmpty(q.Stage) {
		return Page{}, ErrInvalid
	}
	return s.store.List(ctx, q)
}
func (s *Service) Get(ctx context.Context, role, workspaceID, id string) (Detail, error) {
	if !CanRead(role) {
		return Detail{}, ErrForbidden
	}
	return s.store.Get(ctx, workspaceID, id)
}
func ValidStageOrEmpty(v Stage) bool {
	return v == "" || ValidStage(v)
}
func (s *Service) Derive(ctx context.Context, role string, r DeriveRequest) (Lead, error) {
	if !CanMutate(role) {
		return Lead{}, ErrForbidden
	}
	if r.WorkspaceID == "" || r.UserID == "" || r.IdempotencyKey == "" || len(r.IdempotencyKey) > 200 || r.SourceKey == "" || len(r.SourceKey) > 500 || !validSourceShape(r) || r.OccurredAt.IsZero() {
		return Lead{}, ErrInvalid
	}
	r.Evidence = sanitize(r.Evidence)
	return s.store.Derive(ctx, r, s.now())
}
func (s *Service) Patch(ctx context.Context, role, w, u, id string, p LeadPatch) (Lead, error) {
	if !CanMutate(role) {
		return Lead{}, ErrForbidden
	}
	if p.ExpectedVersion < 1 {
		return Lead{}, ErrInvalid
	}
	if p.EstimatedValueCents != nil && *p.EstimatedValueCents < 0 {
		return Lead{}, ErrInvalid
	}
	if p.Contactability != nil && !validContactability(*p.Contactability) {
		return Lead{}, ErrInvalid
	}
	if p.Currency != nil && (len(*p.Currency) != 3 || strings.ToUpper(*p.Currency) != *p.Currency) {
		return Lead{}, ErrInvalid
	}
	return s.store.Patch(ctx, w, u, id, p, s.now())
}
func (s *Service) Transition(ctx context.Context, role, w, u, id string, r TransitionRequest) (Lead, error) {
	if !CanMutate(role) {
		return Lead{}, ErrForbidden
	}
	if r.ExpectedVersion < 1 || !ValidStage(r.Stage) {
		return Lead{}, ErrInvalid
	}
	if r.Stage == StageConverted && len(r.ConversionEvidence) == 0 {
		return Lead{}, ErrInvalid
	}
	r.ConversionEvidence = sanitize(r.ConversionEvidence)
	return s.store.Transition(ctx, w, u, id, r, s.now())
}
func (s *Service) AddContact(ctx context.Context, role, w, u, id string, input ContactInput) (ContactPoint, error) {
	if !CanMutate(role) {
		return ContactPoint{}, ErrForbidden
	}
	if !NormalizeKind(input.Kind) || !NormalizeContactStatus(input.ContactStatus) || !validConsent(input.ConsentStatus) || len(input.Value) > 5000 || len(input.MaskedValue) > 500 {
		return ContactPoint{}, ErrInvalid
	}
	if len(input.PermittedChannels) > 10 || len(input.PermittedPurposes) > 10 {
		return ContactPoint{}, ErrInvalid
	}
	for _, item := range append(append([]string{}, input.PermittedChannels...), input.PermittedPurposes...) {
		if strings.TrimSpace(item) == "" || len(item) > 80 {
			return ContactPoint{}, ErrInvalid
		}
	}
	if (input.Kind == "email" || input.Kind == "phone") && input.MaskedValue == "" {
		return ContactPoint{}, ErrInvalid
	}
	if input.Value != "" && (input.Kind == "email" || input.Kind == "phone") {
		if !s.cipher.Available() {
			return ContactPoint{}, ErrContactKeyRequired
		}
	}
	if input.Kind == "platform_identity" && input.Value == "" && input.MaskedValue == "" {
		return ContactPoint{}, ErrInvalid
	}
	ciphertext := []byte(nil)
	var err error
	if input.Value != "" && s.cipher.Available() {
		ciphertext, err = s.cipher.Seal(input.Value)
		if err != nil {
			return ContactPoint{}, err
		}
	}
	hashSource := input.Value
	if hashSource == "" {
		hashSource = "masked:" + input.MaskedValue
	}
	return s.store.AddContact(ctx, w, u, id, input, ciphertext, HashValue(hashSource), s.now())
}
func (s *Service) AddFollowUp(ctx context.Context, role, w, u, id string, input FollowUpInput) (FollowUp, error) {
	if !CanMutate(role) {
		return FollowUp{}, ErrForbidden
	}
	if !validFollowUpType(input.FollowUpType) || input.DueAt.IsZero() || input.IdempotencyKey == "" || len(input.Note) > 2000 {
		return FollowUp{}, ErrInvalid
	}
	return s.store.AddFollowUp(ctx, w, u, id, input, s.now())
}
func (s *Service) CompleteFollowUp(ctx context.Context, role, w, u, id string, version int64, outcome string) (FollowUp, error) {
	if !CanMutate(role) {
		return FollowUp{}, ErrForbidden
	}
	if version < 1 || len(outcome) > 2000 {
		return FollowUp{}, ErrInvalid
	}
	return s.store.CompleteFollowUp(ctx, w, u, id, version, outcome, s.now())
}
func validSource(v string) bool {
	switch strings.TrimSpace(v) {
	case "engagement_message", "engagement_conversation", "form_submission", "link_click", "manual":
		return true
	}
	return false
}
func validSourceShape(r DeriveRequest) bool {
	if !validSource(r.SourceType) {
		return false
	}
	switch r.SourceType {
	case "engagement_message":
		return r.EngagementConversationID != "" && r.EngagementMessageID != "" && r.SourceEventID == ""
	case "engagement_conversation":
		return r.EngagementConversationID != "" && r.EngagementMessageID == "" && r.SourceEventID == ""
	case "form_submission", "link_click":
		return r.SourceEventID != "" && r.EngagementConversationID == "" && r.EngagementMessageID == ""
	default:
		return true
	}
}
func validConsent(v string) bool {
	switch strings.TrimSpace(v) {
	case "unknown", "granted", "denied", "withdrawn":
		return true
	}
	return false
}
func validFollowUpType(v string) bool {
	switch strings.TrimSpace(v) {
	case "call", "message", "email", "task", "other":
		return true
	}
	return false
}
func validContactability(v string) bool {
	switch strings.TrimSpace(v) {
	case "unknown", "contactable", "restricted", "do_not_contact":
		return true
	}
	return false
}
func (s *Service) CreateSourceEvent(ctx context.Context, role, w, u string, input SourceEventInput) (SourceEvent, error) {
	if !CanMutate(role) {
		return SourceEvent{}, ErrForbidden
	}
	if (input.EventType != "form_submission" && input.EventType != "link_click") || input.SourceKey == "" || len(input.SourceKey) > 500 || input.OccurredAt.IsZero() || !validConsent(input.ConsentStatus) {
		return SourceEvent{}, ErrInvalid
	}
	input.Payload = sanitize(input.Payload)
	return s.store.CreateSourceEvent(ctx, w, u, input, s.now())
}
func (s *Service) GetSourceEvent(ctx context.Context, role, w, id string) (SourceEvent, error) {
	if !CanRead(role) {
		return SourceEvent{}, ErrForbidden
	}
	return s.store.GetSourceEvent(ctx, w, id)
}
