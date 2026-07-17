package leads

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

type PostgresStore struct {
	db *sql.DB
}

func NewPostgresStore(db *sql.DB) *PostgresStore {
	return &PostgresStore{db: db}
}

type scanner interface{ Scan(...any) error }

const leadSelect = `SELECT id,workspace_id,title,display_name,company,stage,COALESCE(owner_user_id,''),estimated_value_cents,currency,contactability,next_follow_up_at,converted_at,closed_at,version,created_by_user_id,created_at,updated_at FROM matrix_leads`

func (s *PostgresStore) List(ctx context.Context, q Query) (Page, error) {
	at, cursor, err := DecodeCursor(q.Cursor)
	if err != nil {
		return Page{}, err
	}
	limit := Limit(q.Limit)
	rows, err := s.db.QueryContext(ctx, leadSelect+` WHERE workspace_id=$1 AND ($2='' OR owner_user_id=$2) AND ($3='' OR stage=$3) AND ($4::timestamptz IS NULL OR (updated_at,id)<($4,$5)) ORDER BY updated_at DESC,id DESC LIMIT $6`, q.WorkspaceID, q.OwnerUserID, string(q.Stage), nullable(at), cursor, limit+1)
	if err != nil {
		return Page{}, err
	}
	defer rows.Close()
	items := []Lead{}
	for rows.Next() {
		item, e := scanLead(rows)
		if e != nil {
			return Page{}, e
		}
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		return Page{}, err
	}
	more := len(items) > limit
	if more {
		items = items[:limit]
	}
	next := ""
	if more {
		last := items[len(items)-1]
		next = EncodeCursor(last.UpdatedAt, last.ID)
	}
	return Page{Items: items, NextCursor: next, HasMore: more}, nil
}
func (s *PostgresStore) Get(ctx context.Context, w, id string) (Detail, error) {
	lead, err := scanLead(s.db.QueryRowContext(ctx, leadSelect+` WHERE workspace_id=$1 AND id=$2`, w, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Detail{}, ErrNotFound
	}
	if err != nil {
		return Detail{}, err
	}
	sources, e := s.sources(ctx, w, id)
	if e != nil {
		return Detail{}, e
	}
	contacts, e := s.contacts(ctx, w, id)
	if e != nil {
		return Detail{}, e
	}
	followups, e := s.followups(ctx, w, id)
	if e != nil {
		return Detail{}, e
	}
	events, e := s.events(ctx, w, id)
	if e != nil {
		return Detail{}, e
	}
	return Detail{Lead: lead, Sources: sources, Contacts: contacts, FollowUps: followups, Events: events}, nil
}
func (s *PostgresStore) Derive(ctx context.Context, r DeriveRequest, now time.Time) (Lead, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return Lead{}, err
	}
	defer tx.Rollback()
	if r.SourceType == "form_submission" || r.SourceType == "link_click" {
		var eventType, sourceKey string
		if err := tx.QueryRowContext(ctx, `SELECT event_type,source_key FROM matrix_lead_source_events WHERE workspace_id=$1 AND id=$2`, r.WorkspaceID, r.SourceEventID).Scan(&eventType, &sourceKey); errors.Is(err, sql.ErrNoRows) {
			return Lead{}, ErrNotFound
		} else if err != nil {
			return Lead{}, err
		} else if eventType != r.SourceType || sourceKey != r.SourceKey {
			return Lead{}, ErrInvalid
		}
	}
	hash := requestHash(r)
	var existingHash, existingID string
	err = tx.QueryRowContext(ctx, `SELECT request_hash,lead_id FROM matrix_lead_derivation_commands WHERE workspace_id=$1 AND user_id=$2 AND idempotency_key=$3 FOR UPDATE`, r.WorkspaceID, r.UserID, r.IdempotencyKey).Scan(&existingHash, &existingID)
	if err == nil {
		if existingHash != hash {
			return Lead{}, ErrIdempotencyConflict
		}
		lead, e := scanLead(tx.QueryRowContext(ctx, leadSelect+` WHERE workspace_id=$1 AND id=$2`, r.WorkspaceID, existingID))
		if e != nil {
			return Lead{}, e
		}
		if e = tx.Commit(); e != nil {
			return Lead{}, e
		}
		return lead, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Lead{}, err
	}
	var sourceID string
	err = tx.QueryRowContext(ctx, `SELECT lead_id FROM matrix_lead_sources WHERE workspace_id=$1 AND source_type=$2 AND source_key=$3`, r.WorkspaceID, r.SourceType, r.SourceKey).Scan(&sourceID)
	if err == nil {
		lead, e := scanLead(tx.QueryRowContext(ctx, leadSelect+` WHERE workspace_id=$1 AND id=$2`, r.WorkspaceID, sourceID))
		if e != nil {
			return Lead{}, e
		}
		if e = tx.Commit(); e != nil {
			return Lead{}, e
		}
		return lead, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return Lead{}, err
	}
	id := fmt.Sprintf("lead_%d", now.UnixNano())
	if _, err = tx.ExecContext(ctx, `INSERT INTO matrix_leads(id,workspace_id,title,display_name,company,created_by_user_id,created_at,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$7)`, id, r.WorkspaceID, r.Title, r.DisplayName, r.Company, r.UserID, now); err != nil {
		return Lead{}, mapErr(err)
	}
	evidence, _ := json.Marshal(sanitize(r.Evidence))
	sourceID = fmt.Sprintf("source_%d", now.UnixNano())
	_, err = tx.ExecContext(ctx, `INSERT INTO matrix_lead_sources(id,workspace_id,lead_id,source_type,source_key,platform_id,media_account_id,engagement_conversation_id,engagement_message_id,source_event_id,content_id,publish_job_id,campaign_id,occurred_at,evidence,created_by_user_id) VALUES($1,$2,$3,$4,$5,NULLIF($6,''),NULLIF($7,''),NULLIF($8,''),NULLIF($9,''),NULLIF($10,''),NULLIF($11,''),NULLIF($12,''),NULLIF($13,''),$14,$15::jsonb,$16)`, sourceID, r.WorkspaceID, id, r.SourceType, r.SourceKey, r.PlatformID, r.MediaAccountID, r.EngagementConversationID, r.EngagementMessageID, r.SourceEventID, r.ContentID, r.PublishJobID, r.CampaignID, r.OccurredAt, string(evidence), r.UserID)
	if err != nil {
		return Lead{}, mapErr(err)
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO matrix_lead_derivation_commands(id,workspace_id,user_id,idempotency_key,request_hash,source_type,source_key,lead_id) VALUES($1,$2,$3,$4,$5,$6,$7,$8)`, fmt.Sprintf("derive_%d", now.UnixNano()), r.WorkspaceID, r.UserID, r.IdempotencyKey, hash, r.SourceType, r.SourceKey, id)
	if err != nil {
		return Lead{}, mapErr(err)
	}
	if err = leadEvent(ctx, tx, r.WorkspaceID, id, r.UserID, "lead_created", map[string]any{}, map[string]any{"stage": "new"}, now); err != nil {
		return Lead{}, err
	}
	if err = tx.Commit(); err != nil {
		return Lead{}, err
	}
	return Lead{ID: id, WorkspaceID: r.WorkspaceID, Title: r.Title, DisplayName: r.DisplayName, Company: r.Company, Stage: StageNew, Currency: "CNY", Contactability: "unknown", Version: 1, CreatedByUserID: r.UserID, CreatedAt: now, UpdatedAt: now}, nil
}
func (s *PostgresStore) Patch(ctx context.Context, w, user, id string, p LeadPatch, now time.Time) (Lead, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Lead{}, err
	}
	defer tx.Rollback()
	item, err := scanLead(tx.QueryRowContext(ctx, leadSelect+` WHERE workspace_id=$1 AND id=$2 FOR UPDATE`, w, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Lead{}, ErrNotFound
	}
	if err != nil {
		return Lead{}, err
	}
	if item.Version != p.ExpectedVersion {
		return Lead{}, ErrVersionConflict
	}
	title, name, company, owner, value, currency, contact := item.Title, item.DisplayName, item.Company, item.OwnerUserID, item.EstimatedValueCents, item.Currency, item.Contactability
	if p.Title != nil {
		title = *p.Title
	}
	if p.DisplayName != nil {
		name = *p.DisplayName
	}
	if p.Company != nil {
		company = *p.Company
	}
	if p.OwnerUserID != nil {
		owner = *p.OwnerUserID
	}
	if p.EstimatedValueCents != nil {
		value = *p.EstimatedValueCents
	}
	if p.Currency != nil {
		currency = *p.Currency
	}
	if p.Contactability != nil {
		contact = *p.Contactability
	}
	if _, err = tx.ExecContext(ctx, `UPDATE matrix_leads SET title=$3,display_name=$4,company=$5,owner_user_id=NULLIF($6,''),estimated_value_cents=$7,currency=$8,contactability=$9,version=version+1,updated_at=$10 WHERE workspace_id=$1 AND id=$2 AND version=$11`, w, id, title, name, company, owner, value, currency, contact, now, p.ExpectedVersion); err != nil {
		return Lead{}, mapErr(err)
	}
	if err = leadEvent(ctx, tx, w, id, user, "lead_updated", leadState(item), map[string]any{"version": item.Version + 1}, now); err != nil {
		return Lead{}, err
	}
	if err = tx.Commit(); err != nil {
		return Lead{}, err
	}
	item.Title, item.DisplayName, item.Company, item.OwnerUserID, item.EstimatedValueCents, item.Currency, item.Contactability, item.Version, item.UpdatedAt = title, name, company, owner, value, currency, contact, item.Version+1, now
	return item, nil
}
func (s *PostgresStore) Transition(ctx context.Context, w, user, id string, r TransitionRequest, now time.Time) (Lead, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Lead{}, err
	}
	defer tx.Rollback()
	item, err := scanLead(tx.QueryRowContext(ctx, leadSelect+` WHERE workspace_id=$1 AND id=$2 FOR UPDATE`, w, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Lead{}, ErrNotFound
	}
	if err != nil {
		return Lead{}, err
	}
	if item.Version != r.ExpectedVersion {
		return Lead{}, ErrVersionConflict
	}
	if !CanTransition(item.Stage, r.Stage) {
		return Lead{}, ErrInvalidTransition
	}
	if r.Stage == StageConverted && len(r.ConversionEvidence) == 0 {
		return Lead{}, ErrInvalid
	}
	var converted, closed any
	if r.Stage == StageConverted {
		converted = now
	}
	if r.Stage == StageClosedLost || r.Stage == StageDisqualified {
		closed = now
	}
	if _, err = tx.ExecContext(ctx, `UPDATE matrix_leads SET stage=$3,converted_at=$4,closed_at=$5,version=version+1,updated_at=$6 WHERE workspace_id=$1 AND id=$2 AND version=$7`, w, id, r.Stage, converted, closed, now, r.ExpectedVersion); err != nil {
		return Lead{}, err
	}
	if err = leadEvent(ctx, tx, w, id, user, "stage_changed", leadState(item), map[string]any{"stage": r.Stage, "conversionEvidence": sanitize(r.ConversionEvidence)}, now); err != nil {
		return Lead{}, err
	}
	if err = tx.Commit(); err != nil {
		return Lead{}, err
	}
	item.Stage, item.Version, item.UpdatedAt = r.Stage, item.Version+1, now
	if r.Stage == StageConverted {
		item.ConvertedAt = &now
	}
	if r.Stage == StageClosedLost || r.Stage == StageDisqualified {
		item.ClosedAt = &now
	}
	return item, nil
}
func (s *PostgresStore) AddContact(ctx context.Context, w, user, id string, input ContactInput, ciphertext []byte, hash string, now time.Time) (ContactPoint, error) {
	if !NormalizeKind(input.Kind) || !NormalizeContactStatus(input.ContactStatus) {
		return ContactPoint{}, ErrInvalid
	}
	channels, _ := json.Marshal(nonNilStrings(input.PermittedChannels))
	purposes, _ := json.Marshal(nonNilStrings(input.PermittedPurposes))
	contactID := fmt.Sprintf("contact_%d", now.UnixNano())
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return ContactPoint{}, err
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(ctx, `INSERT INTO matrix_lead_contact_points(id,workspace_id,lead_id,kind,value_ciphertext,value_hash,masked_value,consent_status,contact_status,permitted_channels,permitted_purposes,consent_evidence,consent_expires_at,version,created_by_user_id,created_at,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,ARRAY(SELECT jsonb_array_elements_text($10::jsonb)),ARRAY(SELECT jsonb_array_elements_text($11::jsonb)),$12,$13,1,$14,$15,$15)`, contactID, w, id, input.Kind, nullableBytes(ciphertext), hash, input.MaskedValue, input.ConsentStatus, input.ContactStatus, string(channels), string(purposes), input.ConsentEvidence, input.ConsentExpiresAt, user, now)
	if err != nil {
		return ContactPoint{}, mapErr(err)
	}
	if err := leadEvent(ctx, tx, w, id, user, "contact_added", map[string]any{}, map[string]any{"kind": input.Kind, "maskedValue": input.MaskedValue}, now); err != nil {
		return ContactPoint{}, err
	}
	if err := tx.Commit(); err != nil {
		return ContactPoint{}, err
	}
	return ContactPoint{ID: contactID, Kind: input.Kind, MaskedValue: input.MaskedValue, ConsentStatus: input.ConsentStatus, ContactStatus: input.ContactStatus, PermittedChannels: input.PermittedChannels, PermittedPurposes: input.PermittedPurposes, ConsentEvidence: input.ConsentEvidence, ConsentExpiresAt: input.ConsentExpiresAt, Version: 1}, nil
}

func nonNilStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return values
}

func (s *PostgresStore) AddFollowUp(ctx context.Context, w, user, id string, input FollowUpInput, now time.Time) (FollowUp, error) {
	if input.FollowUpType == "" || input.DueAt.IsZero() || input.IdempotencyKey == "" {
		return FollowUp{}, ErrInvalid
	}
	itemID := fmt.Sprintf("follow_%d", now.UnixNano())
	hash := followUpRequestHash(input)
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return FollowUp{}, err
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, `INSERT INTO matrix_lead_follow_ups(id,workspace_id,lead_id,owner_user_id,follow_up_type,due_at,note,idempotency_key,request_hash,created_by_user_id,created_at,updated_at) VALUES($1,$2,$3,NULLIF($4,''),$5,$6,$7,$8,$9,$10,$11,$11) ON CONFLICT(workspace_id,created_by_user_id,idempotency_key) DO NOTHING`, itemID, w, id, input.OwnerUserID, input.FollowUpType, input.DueAt, input.Note, input.IdempotencyKey, hash, user, now)
	if err != nil {
		return FollowUp{}, mapErr(err)
	}
	var existingHash string
	if err := tx.QueryRowContext(ctx, `SELECT request_hash FROM matrix_lead_follow_ups WHERE workspace_id=$1 AND created_by_user_id=$2 AND idempotency_key=$3`, w, user, input.IdempotencyKey).Scan(&existingHash); err != nil {
		return FollowUp{}, err
	}
	if existingHash != hash {
		return FollowUp{}, ErrIdempotencyConflict
	}
	affected, _ := result.RowsAffected()
	if affected > 0 {
		if err := leadEvent(ctx, tx, w, id, user, "follow_up_created", map[string]any{}, map[string]any{"followUpType": input.FollowUpType, "dueAt": input.DueAt}, now); err != nil {
			return FollowUp{}, err
		}
	}
	if err := tx.Commit(); err != nil {
		return FollowUp{}, err
	}
	return s.followUpByIdempotency(ctx, w, user, input.IdempotencyKey)
}
func (s *PostgresStore) CompleteFollowUp(ctx context.Context, w, user, followID string, version int64, outcome string, now time.Time) (FollowUp, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return FollowUp{}, err
	}
	defer tx.Rollback()
	item, err := s.followUpByIDQuery(ctx, tx, w, followID)
	if errors.Is(err, sql.ErrNoRows) {
		return FollowUp{}, ErrVersionConflict
	}
	if err != nil {
		return FollowUp{}, err
	}
	if item.Version != version || item.Status != "pending" {
		return FollowUp{}, ErrVersionConflict
	}
	result, err := tx.ExecContext(ctx, `UPDATE matrix_lead_follow_ups SET status='completed',outcome=$3,completed_at=$4,version=version+1,updated_at=$4 WHERE workspace_id=$1 AND id=$2 AND version=$5 AND status='pending'`, w, followID, outcome, now, version)
	if err != nil {
		return FollowUp{}, err
	}
	affected, _ := result.RowsAffected()
	if affected == 0 {
		return FollowUp{}, ErrVersionConflict
	}
	if err := leadEvent(ctx, tx, w, item.LeadID, user, "follow_up_completed", map[string]any{"followUpId": followID}, map[string]any{"outcome": outcome}, now); err != nil {
		return FollowUp{}, err
	}
	if err := tx.Commit(); err != nil {
		return FollowUp{}, err
	}
	item.Status = "completed"
	item.Outcome = outcome
	item.CompletedAt = &now
	item.Version++
	return item, nil
}
func (s *PostgresStore) CreateSourceEvent(ctx context.Context, w, user string, input SourceEventInput, now time.Time) (SourceEvent, error) {
	raw, _ := json.Marshal(sanitize(input.Payload))
	id := fmt.Sprintf("lse_%d", now.UnixNano())
	hash := sourceEventRequestHash(input)
	result, err := s.db.ExecContext(ctx, `INSERT INTO matrix_lead_source_events(id,workspace_id,event_type,source_key,platform_id,media_account_id,content_id,publish_job_id,campaign_id,occurred_at,consent_status,payload,request_hash,imported_by_user_id) VALUES($1,$2,$3,$4,NULLIF($5,''),NULLIF($6,''),NULLIF($7,''),NULLIF($8,''),NULLIF($9,''),$10,$11,$12::jsonb,$13,$14) ON CONFLICT(workspace_id,event_type,source_key) DO NOTHING`, id, w, input.EventType, input.SourceKey, input.PlatformID, input.MediaAccountID, input.ContentID, input.PublishJobID, input.CampaignID, input.OccurredAt, input.ConsentStatus, string(raw), hash, user)
	if err != nil {
		return SourceEvent{}, mapErr(err)
	}
	item, err := s.sourceEventByKey(ctx, w, input.EventType, input.SourceKey)
	if err != nil {
		return SourceEvent{}, err
	}
	if item.RequestHash != hash {
		return SourceEvent{}, ErrIdempotencyConflict
	}
	affected, _ := result.RowsAffected()
	item.Replayed = affected == 0
	return item, nil
}
func (s *PostgresStore) GetSourceEvent(ctx context.Context, w, id string) (SourceEvent, error) {
	return s.scanSourceEvent(s.db.QueryRowContext(ctx, `SELECT id,workspace_id,event_type,source_key,COALESCE(platform_id,''),COALESCE(media_account_id,''),COALESCE(content_id,''),COALESCE(publish_job_id,''),COALESCE(campaign_id,''),occurred_at,consent_status,payload::text,request_hash FROM matrix_lead_source_events WHERE workspace_id=$1 AND id=$2`, w, id))
}
func (s *PostgresStore) sourceEventByKey(ctx context.Context, w, typ, key string) (SourceEvent, error) {
	return s.scanSourceEvent(s.db.QueryRowContext(ctx, `SELECT id,workspace_id,event_type,source_key,COALESCE(platform_id,''),COALESCE(media_account_id,''),COALESCE(content_id,''),COALESCE(publish_job_id,''),COALESCE(campaign_id,''),occurred_at,consent_status,payload::text,request_hash FROM matrix_lead_source_events WHERE workspace_id=$1 AND event_type=$2 AND source_key=$3`, w, typ, key))
}
func (s *PostgresStore) scanSourceEvent(row scanner) (SourceEvent, error) {
	var item SourceEvent
	var payload string
	err := row.Scan(&item.ID, &item.WorkspaceID, &item.EventType, &item.SourceKey, &item.PlatformID, &item.MediaAccountID, &item.ContentID, &item.PublishJobID, &item.CampaignID, &item.OccurredAt, &item.ConsentStatus, &payload, &item.RequestHash)
	if errors.Is(err, sql.ErrNoRows) {
		return SourceEvent{}, ErrNotFound
	}
	item.Payload = decode(payload)
	return item, err
}

func scanLead(row scanner) (Lead, error) {
	var item Lead
	var stage string
	if err := row.Scan(&item.ID, &item.WorkspaceID, &item.Title, &item.DisplayName, &item.Company, &stage, &item.OwnerUserID, &item.EstimatedValueCents, &item.Currency, &item.Contactability, &item.NextFollowUpAt, &item.ConvertedAt, &item.ClosedAt, &item.Version, &item.CreatedByUserID, &item.CreatedAt, &item.UpdatedAt); err != nil {
		return Lead{}, err
	}
	item.Stage = Stage(stage)
	return item, nil
}
func (s *PostgresStore) sources(ctx context.Context, w, id string) ([]Source, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,source_type,source_key,COALESCE(platform_id,''),COALESCE(media_account_id,''),COALESCE(engagement_conversation_id,''),COALESCE(engagement_message_id,''),COALESCE(source_event_id,''),COALESCE(content_id,''),COALESCE(publish_job_id,''),COALESCE(campaign_id,''),occurred_at,evidence::text FROM matrix_lead_sources WHERE workspace_id=$1 AND lead_id=$2 ORDER BY occurred_at,id`, w, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Source{}
	for rows.Next() {
		var x Source
		var evidence string
		if err = rows.Scan(&x.ID, &x.SourceType, &x.SourceKey, &x.PlatformID, &x.MediaAccountID, &x.EngagementConversationID, &x.EngagementMessageID, &x.SourceEventID, &x.ContentID, &x.PublishJobID, &x.CampaignID, &x.OccurredAt, &evidence); err != nil {
			return nil, err
		}
		x.Evidence = decode(evidence)
		items = append(items, x)
	}
	return items, rows.Err()
}
func (s *PostgresStore) contacts(ctx context.Context, w, id string) ([]ContactPoint, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,kind,masked_value,consent_status,contact_status,to_json(permitted_channels)::text,to_json(permitted_purposes)::text,consent_evidence,consent_expires_at,version FROM matrix_lead_contact_points WHERE workspace_id=$1 AND lead_id=$2 ORDER BY created_at,id`, w, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []ContactPoint{}
	for rows.Next() {
		var x ContactPoint
		var channels, purposes string
		if err = rows.Scan(&x.ID, &x.Kind, &x.MaskedValue, &x.ConsentStatus, &x.ContactStatus, &channels, &purposes, &x.ConsentEvidence, &x.ConsentExpiresAt, &x.Version); err != nil {
			return nil, err
		}
		x.PermittedChannels = decodeStrings(channels)
		x.PermittedPurposes = decodeStrings(purposes)
		items = append(items, x)
	}
	return items, rows.Err()
}
func (s *PostgresStore) followups(ctx context.Context, w, id string) ([]FollowUp, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,lead_id,COALESCE(owner_user_id,''),follow_up_type,status,due_at,completed_at,note,outcome,version,created_at FROM matrix_lead_follow_ups WHERE workspace_id=$1 AND lead_id=$2 ORDER BY due_at,id`, w, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []FollowUp{}
	for rows.Next() {
		var x FollowUp
		if err = rows.Scan(&x.ID, &x.LeadID, &x.OwnerUserID, &x.FollowUpType, &x.Status, &x.DueAt, &x.CompletedAt, &x.Note, &x.Outcome, &x.Version, &x.CreatedAt); err != nil {
			return nil, err
		}
		items = append(items, x)
	}
	return items, rows.Err()
}
func (s *PostgresStore) events(ctx context.Context, w, id string) ([]Event, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,lead_id,COALESCE(actor_user_id,''),event_type,before_state::text,after_state::text,occurred_at FROM matrix_lead_events WHERE workspace_id=$1 AND lead_id=$2 ORDER BY occurred_at,id`, w, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Event{}
	for rows.Next() {
		var x Event
		var before, after string
		if err = rows.Scan(&x.ID, &x.LeadID, &x.ActorUserID, &x.EventType, &before, &after, &x.OccurredAt); err != nil {
			return nil, err
		}
		x.BeforeState = decode(before)
		x.AfterState = decode(after)
		items = append(items, x)
	}
	return items, rows.Err()
}
func (s *PostgresStore) followUpByID(ctx context.Context, w, id string) (FollowUp, error) {
	return s.followUpByIDQuery(ctx, s.db, w, id)
}

type rowQueryer interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}

func (s *PostgresStore) followUpByIDQuery(ctx context.Context, queryer rowQueryer, w, id string) (FollowUp, error) {
	var x FollowUp
	err := queryer.QueryRowContext(ctx, `SELECT id,lead_id,COALESCE(owner_user_id,''),follow_up_type,status,due_at,completed_at,note,outcome,version,created_at FROM matrix_lead_follow_ups WHERE workspace_id=$1 AND id=$2`, w, id).Scan(&x.ID, &x.LeadID, &x.OwnerUserID, &x.FollowUpType, &x.Status, &x.DueAt, &x.CompletedAt, &x.Note, &x.Outcome, &x.Version, &x.CreatedAt)
	return x, err
}
func (s *PostgresStore) followUpByIdempotency(ctx context.Context, w, user, key string) (FollowUp, error) {
	var x FollowUp
	err := s.db.QueryRowContext(ctx, `SELECT id,lead_id,COALESCE(owner_user_id,''),follow_up_type,status,due_at,completed_at,note,outcome,version,created_at FROM matrix_lead_follow_ups WHERE workspace_id=$1 AND created_by_user_id=$2 AND idempotency_key=$3`, w, user, key).Scan(&x.ID, &x.LeadID, &x.OwnerUserID, &x.FollowUpType, &x.Status, &x.DueAt, &x.CompletedAt, &x.Note, &x.Outcome, &x.Version, &x.CreatedAt)
	return x, err
}

type eventExecutor interface {
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func leadEvent(ctx context.Context, tx eventExecutor, w, id, user, typ string, before, after map[string]any, now time.Time) error {
	b, _ := json.Marshal(sanitize(before))
	a, _ := json.Marshal(sanitize(after))
	_, err := tx.ExecContext(ctx, `INSERT INTO matrix_lead_events(id,workspace_id,lead_id,actor_user_id,event_type,before_state,after_state,occurred_at) VALUES($1,$2,$3,NULLIF($4,''),$5,$6::jsonb,$7::jsonb,$8)`, fmt.Sprintf("event_%d", now.UnixNano()), w, id, user, typ, string(b), string(a), now)
	return err
}
func requestHash(r DeriveRequest) string {
	payload, _ := json.Marshal(struct {
		SourceType               string         `json:"sourceType"`
		SourceKey                string         `json:"sourceKey"`
		PlatformID               string         `json:"platformId"`
		MediaAccountID           string         `json:"mediaAccountId"`
		EngagementConversationID string         `json:"conversationId"`
		EngagementMessageID      string         `json:"messageId"`
		SourceEventID            string         `json:"sourceEventId"`
		ContentID                string         `json:"contentId"`
		PublishJobID             string         `json:"publishJobId"`
		CampaignID               string         `json:"campaignId"`
		OccurredAt               time.Time      `json:"occurredAt"`
		Evidence                 map[string]any `json:"evidence"`
		Title                    string         `json:"title"`
		DisplayName              string         `json:"displayName"`
		Company                  string         `json:"company"`
	}{r.SourceType, r.SourceKey, r.PlatformID, r.MediaAccountID, r.EngagementConversationID, r.EngagementMessageID, r.SourceEventID, r.ContentID, r.PublishJobID, r.CampaignID, r.OccurredAt, sanitize(r.Evidence), r.Title, r.DisplayName, r.Company})
	return fmt.Sprintf("%x", sha256Bytes(string(payload)))
}

func followUpRequestHash(input FollowUpInput) string {
	payload, _ := json.Marshal(struct {
		OwnerUserID  string    `json:"ownerUserId"`
		FollowUpType string    `json:"followUpType"`
		DueAt        time.Time `json:"dueAt"`
		Note         string    `json:"note"`
	}{input.OwnerUserID, input.FollowUpType, input.DueAt, input.Note})
	return fmt.Sprintf("%x", sha256Bytes(string(payload)))
}

func sourceEventRequestHash(input SourceEventInput) string {
	payload, _ := json.Marshal(struct {
		EventType      string         `json:"eventType"`
		SourceKey      string         `json:"sourceKey"`
		PlatformID     string         `json:"platformId"`
		MediaAccountID string         `json:"mediaAccountId"`
		ContentID      string         `json:"contentId"`
		PublishJobID   string         `json:"publishJobId"`
		CampaignID     string         `json:"campaignId"`
		OccurredAt     time.Time      `json:"occurredAt"`
		ConsentStatus  string         `json:"consentStatus"`
		Payload        map[string]any `json:"payload"`
	}{input.EventType, input.SourceKey, input.PlatformID, input.MediaAccountID, input.ContentID, input.PublishJobID, input.CampaignID, input.OccurredAt, input.ConsentStatus, sanitize(input.Payload)})
	return fmt.Sprintf("%x", sha256Bytes(string(payload)))
}
func sha256Bytes(v string) []byte {
	sum := sha256.Sum256([]byte(v))
	return sum[:]
}
func sanitize(v map[string]any) map[string]any {
	value, ok := sanitizeValue(v).(map[string]any)
	if !ok {
		return map[string]any{}
	}
	return value
}

func sanitizeValue(value any) any {
	switch v := value.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, x := range v {
			lk := strings.ToLower(k)
			if strings.Contains(lk, "token") || strings.Contains(lk, "cookie") || strings.Contains(lk, "authorization") || strings.Contains(lk, "secret") || strings.Contains(lk, "password") {
				continue
			}
			out[k] = sanitizeValue(x)
		}
		return out
	case []any:
		out := make([]any, 0, len(v))
		for _, item := range v {
			out = append(out, sanitizeValue(item))
		}
		return out
	default:
		return value
	}
}
func decode(v string) map[string]any {
	out := map[string]any{}
	_ = json.Unmarshal([]byte(v), &out)
	return out
}
func decodeStrings(v string) []string {
	out := []string{}
	_ = json.Unmarshal([]byte(v), &out)
	return out
}
func nullable(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t
}
func nullableBytes(v []byte) any {
	if len(v) == 0 {
		return nil
	}
	return v
}
func mapErr(err error) error {
	if strings.Contains(strings.ToLower(err.Error()), "foreign key") {
		return ErrInvalid
	}
	return err
}
