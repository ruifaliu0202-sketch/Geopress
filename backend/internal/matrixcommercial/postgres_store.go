package matrixcommercial

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"geopress/backend/internal/database"
	"geopress/backend/internal/model"

	"github.com/jackc/pgx/v5/pgconn"
)

type PostgresStore struct{ db *sql.DB }

func NewPostgresStore(db *database.DB) *PostgresStore { return &PostgresStore{db: db.SQL()} }

func EnsureStore(db *database.DB, input ReferenceInput) Store {
	if db != nil && db.SQL() != nil {
		return NewPostgresStore(db)
	}
	return NewMemoryStore(input)
}

func (s *PostgresStore) CommandResult(ctx context.Context, workspaceID, userID, key, hash string) ([]Event, bool, bool, error) {
	var storedHash, rawIDs string
	err := s.db.QueryRowContext(ctx, `SELECT request_hash,result_event_ids::text FROM matrix_commercial_commands WHERE workspace_id=$1 AND user_id=$2 AND idempotency_key=$3`, workspaceID, userID, key).Scan(&storedHash, &rawIDs)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, false, nil
	}
	if err != nil {
		return nil, false, false, err
	}
	if storedHash != hash {
		return nil, false, true, nil
	}
	var ids []string
	_ = json.Unmarshal([]byte(rawIDs), &ids)
	items := []Event{}
	for _, id := range ids {
		item, found, err := s.Get(ctx, workspaceID, id)
		if err != nil {
			return nil, false, false, err
		}
		if found {
			items = append(items, item)
		}
	}
	return items, true, false, nil
}

func (s *PostgresStore) Create(ctx context.Context, command PersistCommand) ([]Event, bool, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return nil, false, err
	}
	defer func() { _ = tx.Rollback() }()
	result, err := tx.ExecContext(ctx, `
		INSERT INTO matrix_commercial_commands(id,workspace_id,user_id,command_type,idempotency_key,request_hash,status,created_at)
		VALUES($1,$2,$3,$4,$5,$6,'pending',$7)
		ON CONFLICT (workspace_id,user_id,idempotency_key) DO NOTHING
	`, command.ID, command.WorkspaceID, command.UserID, command.CommandType, command.IdempotencyKey, command.RequestHash, command.CreatedAt)
	if err != nil {
		return nil, false, err
	}
	inserted, _ := result.RowsAffected()
	if inserted == 0 {
		var hash, rawIDs string
		if err := tx.QueryRowContext(ctx, `SELECT request_hash,result_event_ids::text FROM matrix_commercial_commands WHERE workspace_id=$1 AND user_id=$2 AND idempotency_key=$3`,
			command.WorkspaceID, command.UserID, command.IdempotencyKey).Scan(&hash, &rawIDs); err != nil {
			return nil, false, err
		}
		if hash != command.RequestHash {
			return nil, false, ErrIdempotencyConflict
		}
		var ids []string
		_ = json.Unmarshal([]byte(rawIDs), &ids)
		items, err := eventsByIDsTx(ctx, tx, command.WorkspaceID, ids)
		if err != nil {
			return nil, false, err
		}
		if err := tx.Commit(); err != nil {
			return nil, false, err
		}
		return items, true, nil
	}

	ids := make([]string, 0, len(command.Events))
	for _, event := range command.Events {
		if event.ReversesEventID != "" {
			var originalAmount, corrected int64
			if err := tx.QueryRowContext(ctx, `SELECT amount_minor FROM matrix_commercial_events WHERE workspace_id=$1 AND id=$2 FOR UPDATE`, command.WorkspaceID, event.ReversesEventID).Scan(&originalAmount); errors.Is(err, sql.ErrNoRows) {
				return nil, false, ErrEventNotFound
			} else if err != nil {
				return nil, false, err
			}
			if err := tx.QueryRowContext(ctx, `SELECT COALESCE(sum(amount_minor),0) FROM matrix_commercial_events WHERE workspace_id=$1 AND reverses_event_id=$2`, command.WorkspaceID, event.ReversesEventID).Scan(&corrected); err != nil {
				return nil, false, err
			}
			if corrected+event.AmountMinor > originalAmount {
				return nil, false, ErrCorrectionExceeded
			}
		}
		evidence, _ := json.Marshal(event.Evidence)
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO matrix_commercial_events(id,workspace_id,command_id,event_kind,category,amount_minor,effect,currency,recognition,
				occurred_at,source_type,source_external_id,fact_status,fact_confidence,evidence,reverses_event_id,created_by_user_id,created_at)
			VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15::jsonb,NULLIF($16,''),$17,$18)
		`, event.ID, event.WorkspaceID, event.CommandID, event.Kind, event.Category, event.AmountMinor, event.Effect, event.Currency,
			event.Recognition, event.OccurredAt, event.SourceType, event.SourceExternalID, event.FactStatus, event.FactConfidence,
			string(evidence), event.ReversesEventID, event.CreatedByUserID, event.CreatedAt); err != nil {
			return nil, false, mapPostgresError(err)
		}
		for _, link := range event.Links {
			if err := insertLinkTx(ctx, tx, link); err != nil {
				return nil, false, err
			}
		}
		ids = append(ids, event.ID)
	}
	rawIDs, _ := json.Marshal(ids)
	if _, err := tx.ExecContext(ctx, `UPDATE matrix_commercial_commands SET status='completed',result_event_ids=$3::jsonb,completed_at=$4 WHERE workspace_id=$1 AND id=$2`,
		command.WorkspaceID, command.ID, string(rawIDs), command.CreatedAt); err != nil {
		return nil, false, err
	}
	if err := tx.Commit(); err != nil {
		return nil, false, err
	}
	return cloneEvents(command.Events), false, nil
}

func insertLinkTx(ctx context.Context, tx *sql.Tx, link EvidenceLink) error {
	evidence, _ := json.Marshal(link.Evidence)
	targets := map[string]any{"campaign": nil, "media_account": nil, "content": nil, "publish_job": nil, "publish_result": nil,
		"creator_order": nil, "creator_deliverable": nil, "creator_settlement": nil}
	if _, found := targets[link.TargetType]; !found {
		return ErrInvalidCommand
	}
	targets[link.TargetType] = link.TargetID
	_, err := tx.ExecContext(ctx, `
		INSERT INTO matrix_commercial_event_links(id,workspace_id,event_id,link_role,relationship,allocation_bps,attribution_confidence,
			campaign_id,media_account_id,content_id,publish_job_id,publish_result_id,creator_order_id,creator_deliverable_id,creator_settlement_id,evidence,created_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13,$14,$15,$16::jsonb,$17)
	`, link.ID, link.WorkspaceID, link.EventID, link.LinkRole, link.Relationship, link.AllocationBPS, link.AttributionConfidence,
		targets["campaign"], targets["media_account"], targets["content"], targets["publish_job"], targets["publish_result"],
		targets["creator_order"], targets["creator_deliverable"], targets["creator_settlement"], string(evidence), link.CreatedAt)
	return mapPostgresError(err)
}

func mapPostgresError(err error) error {
	if err == nil {
		return nil
	}
	var pgErr *pgconn.PgError
	if !errors.As(err, &pgErr) {
		return err
	}
	switch pgErr.Code {
	case "23503":
		return ErrReferenceNotFound
	case "23505":
		return ErrIdempotencyConflict
	default:
		return err
	}
}

func (s *PostgresStore) Get(ctx context.Context, workspaceID, eventID string) (Event, bool, error) {
	item, err := scanEvent(s.db.QueryRowContext(ctx, eventSelect+` WHERE workspace_id=$1 AND id=$2`, workspaceID, eventID))
	if errors.Is(err, sql.ErrNoRows) {
		return Event{}, false, nil
	}
	if err != nil {
		return Event{}, false, err
	}
	links, err := loadLinks(ctx, s.db, workspaceID, []string{eventID})
	if err != nil {
		return Event{}, false, err
	}
	item.Links = links[eventID]
	return item, true, nil
}

func (s *PostgresStore) CorrectionTotal(ctx context.Context, workspaceID, eventID string) (int64, error) {
	var total int64
	err := s.db.QueryRowContext(ctx, `SELECT COALESCE(sum(amount_minor),0) FROM matrix_commercial_events WHERE workspace_id=$1 AND reverses_event_id=$2`, workspaceID, eventID).Scan(&total)
	return total, err
}

func (s *PostgresStore) List(ctx context.Context, query Query) ([]Event, error) {
	args := []any{query.WorkspaceID, query.From, query.To}
	where := []string{"e.workspace_id=$1", "e.occurred_at >= $2", "e.occurred_at <= $3"}
	add := func(expression string, value any) {
		args = append(args, value)
		where = append(where, fmt.Sprintf(expression, len(args)))
	}
	if query.Currency != "" {
		add("e.currency=$%d", query.Currency)
	}
	if query.Category != "" {
		add("e.category=$%d", query.Category)
	}
	if query.Recognition != "" {
		add("e.recognition=$%d", query.Recognition)
	}
	for _, filter := range []struct{ column, value string }{{"campaign_id", query.CampaignID}, {"media_account_id", query.MediaAccountID}, {"content_id", query.ContentID}, {"creator_order_id", query.CreatorOrderID}} {
		if filter.value != "" {
			args = append(args, filter.value)
			where = append(where, fmt.Sprintf("EXISTS(SELECT 1 FROM matrix_commercial_event_links l WHERE l.workspace_id=e.workspace_id AND l.event_id=e.id AND l.%s=$%d)", filter.column, len(args)))
		}
	}
	limit := query.Limit
	if limit != -1 {
		if limit <= 0 || limit > 200 {
			limit = 100
		}
		args = append(args, limit)
	}
	sqlQuery := eventSelect + ` WHERE ` + strings.Join(where, " AND ") + " ORDER BY e.occurred_at DESC,e.created_at DESC,e.id DESC"
	if limit != -1 {
		sqlQuery += fmt.Sprintf(" LIMIT $%d", len(args))
	}
	rows, err := s.db.QueryContext(ctx, sqlQuery, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items, ids := []Event{}, []string{}
	for rows.Next() {
		item, err := scanEvent(rows)
		if err != nil {
			return nil, err
		}
		items, ids = append(items, item), append(ids, item.ID)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	links, err := loadLinks(ctx, s.db, query.WorkspaceID, ids)
	if err != nil {
		return nil, err
	}
	for index := range items {
		items[index].Links = links[items[index].ID]
	}
	return items, nil
}

func (s *PostgresStore) CreatorEvidence(ctx context.Context, workspaceID, orderID string) ([]CreatorEvidence, error) {
	args := []any{workspaceID}
	where := "o.workspace_id=$1"
	if orderID != "" {
		args = append(args, orderID)
		where += " AND o.id=$2"
	}
	rows, err := s.db.QueryContext(ctx, `
		SELECT o.id,o.creator_id,o.status,o.price_cents,o.service_fee_cents,o.currency,
			COALESCE(s.id,''),COALESCE(s.status,''),COALESCE(s.price_cents,0),COALESCE(s.service_fee_cents,0),COALESCE(s.currency,''),s.paid_at,
			(SELECT count(*) FROM creator_deliverables d WHERE d.workspace_id=o.workspace_id AND d.order_id=o.id),
			(SELECT count(*) FROM (
				SELECT d.id AS proof_key FROM creator_deliverables d WHERE d.workspace_id=o.workspace_id AND d.order_id=o.id AND (d.publication_proof_url<>'' OR d.external_url<>'')
				UNION SELECT COALESCE(NULLIF(ce.deliverable_id,''),'evidence:'||ce.id) FROM creator_compliance_evidence ce WHERE ce.workspace_id=o.workspace_id AND ce.order_id=o.id AND ce.evidence_type='publication_proof'
			) proofs),
			(SELECT max(d.published_at) FROM creator_deliverables d WHERE d.workspace_id=o.workspace_id AND d.order_id=o.id)
		FROM creator_orders o LEFT JOIN creator_settlements s ON s.workspace_id=o.workspace_id AND s.order_id=o.id
		WHERE `+where+` ORDER BY o.updated_at DESC,o.id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []CreatorEvidence{}
	for rows.Next() {
		var item CreatorEvidence
		var orderPrice, orderFee, settlementPrice, settlementFee int
		var orderCurrency, settlementCurrency string
		var paidAt, publishedAt sql.NullTime
		if err := rows.Scan(&item.OrderID, &item.CreatorID, &item.OrderStatus, &orderPrice, &orderFee, &orderCurrency,
			&item.SettlementID, &item.SettlementStatus, &settlementPrice, &settlementFee, &settlementCurrency, &paidAt,
			&item.DeliverableCount, &item.PublicationProofCount, &publishedAt); err != nil {
			return nil, err
		}
		item.Recognition, item.AmountMinor, item.Currency, item.EvidenceStatus = RecognitionPlanned, int64(orderPrice+orderFee), strings.ToUpper(orderCurrency), "order_only"
		if item.SettlementID != "" {
			item.AmountMinor, item.Currency = int64(settlementPrice+settlementFee), strings.ToUpper(settlementCurrency)
			switch item.SettlementStatus {
			case string(model.CreatorSettlementPaid):
				if paidAt.Valid {
					item.Recognition, item.PaymentConfirmed, item.EvidenceStatus = RecognitionRealized, true, "payment_confirmed"
				} else {
					item.Recognition, item.EvidenceStatus = RecognitionAccrued, "payment_date_missing"
				}
			case string(model.CreatorSettlementInvoiced), string(model.CreatorSettlementPayable):
				item.Recognition, item.EvidenceStatus = RecognitionAccrued, "payment_pending"
			default:
				item.EvidenceStatus = "payment_unconfirmed"
			}
		}
		if publishedAt.Valid {
			value := publishedAt.Time.UTC()
			item.LatestPublishedAt = &value
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

const eventSelect = `SELECT e.id,e.workspace_id,e.command_id,e.event_kind,e.category,e.amount_minor,e.effect,e.currency,e.recognition,e.occurred_at,
	e.source_type,e.source_external_id,e.fact_status,e.fact_confidence::float8,e.evidence::text,COALESCE(e.reverses_event_id,''),e.created_by_user_id,e.created_at FROM matrix_commercial_events e`

type rowScanner interface{ Scan(...any) error }

func scanEvent(row rowScanner) (Event, error) {
	var item Event
	var evidence string
	err := row.Scan(&item.ID, &item.WorkspaceID, &item.CommandID, &item.Kind, &item.Category, &item.AmountMinor, &item.Effect, &item.Currency, &item.Recognition,
		&item.OccurredAt, &item.SourceType, &item.SourceExternalID, &item.FactStatus, &item.FactConfidence, &evidence, &item.ReversesEventID, &item.CreatedByUserID, &item.CreatedAt)
	_ = json.Unmarshal([]byte(evidence), &item.Evidence)
	if item.Evidence == nil {
		item.Evidence = map[string]any{}
	}
	item.Links = []EvidenceLink{}
	return item, err
}

func eventsByIDsTx(ctx context.Context, tx *sql.Tx, workspaceID string, ids []string) ([]Event, error) {
	items := []Event{}
	for _, id := range ids {
		item, err := scanEvent(tx.QueryRowContext(ctx, eventSelect+` WHERE workspace_id=$1 AND id=$2`, workspaceID, id))
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	links, err := loadLinks(ctx, tx, workspaceID, ids)
	if err != nil {
		return nil, err
	}
	for index := range items {
		items[index].Links = links[items[index].ID]
	}
	return items, nil
}

type queryer interface {
	QueryContext(context.Context, string, ...any) (*sql.Rows, error)
}

func loadLinks(ctx context.Context, db queryer, workspaceID string, eventIDs []string) (map[string][]EvidenceLink, error) {
	result := map[string][]EvidenceLink{}
	if len(eventIDs) == 0 {
		return result, nil
	}
	args := []any{workspaceID}
	placeholders := make([]string, 0, len(eventIDs))
	for _, eventID := range eventIDs {
		args = append(args, eventID)
		placeholders = append(placeholders, fmt.Sprintf("$%d", len(args)))
	}
	rows, err := db.QueryContext(ctx, `SELECT id,workspace_id,event_id,link_role,relationship,allocation_bps,attribution_confidence::float8,
			COALESCE(campaign_id,''),COALESCE(media_account_id,''),COALESCE(content_id,''),COALESCE(publish_job_id,''),COALESCE(publish_result_id,''),
			COALESCE(creator_order_id,''),COALESCE(creator_deliverable_id,''),COALESCE(creator_settlement_id,''),evidence::text,created_at
			FROM matrix_commercial_event_links WHERE workspace_id=$1 AND event_id IN (`+strings.Join(placeholders, ",")+`) ORDER BY created_at,id`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var item EvidenceLink
		var campaign, account, content, job, publishResult, order, deliverable, settlement, evidence string
		if err := rows.Scan(&item.ID, &item.WorkspaceID, &item.EventID, &item.LinkRole, &item.Relationship, &item.AllocationBPS, &item.AttributionConfidence,
			&campaign, &account, &content, &job, &publishResult, &order, &deliverable, &settlement, &evidence, &item.CreatedAt); err != nil {
			rows.Close()
			return nil, err
		}
		for targetType, targetID := range map[string]string{"campaign": campaign, "media_account": account, "content": content, "publish_job": job, "publish_result": publishResult,
			"creator_order": order, "creator_deliverable": deliverable, "creator_settlement": settlement} {
			if targetID != "" {
				item.TargetType, item.TargetID = targetType, targetID
			}
		}
		_ = json.Unmarshal([]byte(evidence), &item.Evidence)
		if item.Evidence == nil {
			item.Evidence = map[string]any{}
		}
		result[item.EventID] = append(result[item.EventID], item)
	}
	return result, rows.Err()
}

func cloneEvents(items []Event) []Event {
	result := make([]Event, len(items))
	for index, item := range items {
		result[index] = cloneEvent(item)
	}
	return result
}
