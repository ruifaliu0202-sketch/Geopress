package engagement

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

type PostgresStore struct{ db *sql.DB }

func NewPostgresStore(db *sql.DB) *PostgresStore { return &PostgresStore{db: db} }

type rowScanner interface{ Scan(...any) error }

const conversationSelect = `
	c.id, c.workspace_id, c.media_account_id, c.platform_id, COALESCE(p.type, ''), c.channel, c.source_key,
	c.external_conversation_id, COALESCE(c.content_id, ''), COALESCE(c.publish_job_id, ''), COALESCE(c.campaign_id, ''),
	c.external_content_id, c.status, c.priority, COALESCE(c.assigned_user_id, ''), to_json(c.tags)::text,
	c.last_sequence, COALESCE(r.last_read_sequence, 0), GREATEST(c.last_sequence - COALESCE(r.last_read_sequence, 0), 0),
	c.last_message_at, c.last_inbound_at, c.last_outbound_at, c.version, c.metadata::text, c.created_at, c.updated_at`

func (s *PostgresStore) List(ctx context.Context, query Query) (Page, error) {
	if s == nil || s.db == nil {
		return Page{Items: []Conversation{}}, nil
	}
	cursorAt, cursorID, err := DecodeCursor(query.Cursor)
	if err != nil {
		return Page{}, err
	}
	limit := NormalizeLimit(query.Limit)
	rows, err := s.db.QueryContext(ctx, `SELECT `+conversationSelect+`
		FROM engagement_conversations c
		JOIN media_platforms p ON p.id = c.platform_id
		LEFT JOIN engagement_conversation_reads r ON r.workspace_id = c.workspace_id AND r.conversation_id = c.id AND r.user_id = $2
		WHERE c.workspace_id = $1
		  AND ($3 = '' OR c.platform_id = $3) AND ($4 = '' OR c.media_account_id = $4)
		  AND ($5 = '' OR c.channel = $5) AND ($6 = '' OR c.status = $6)
		  AND ($7 = '' OR COALESCE(c.assigned_user_id, '') = $7) AND ($8 = '' OR $8 = ANY(c.tags))
		  AND (NOT $9 OR c.last_sequence > COALESCE(r.last_read_sequence, 0))
		  AND ($10::timestamptz IS NULL OR (c.last_message_at, c.id) < ($10, $11))
		ORDER BY c.last_message_at DESC, c.id DESC LIMIT $12`, query.WorkspaceID, query.UserID, query.PlatformID, query.AccountID,
		string(query.Channel), string(query.Status), query.AssigneeID, query.Tag, query.UnreadOnly, nullableTime(cursorAt), cursorID, limit+1)
	if err != nil {
		return Page{}, err
	}
	defer rows.Close()
	items := make([]Conversation, 0, limit+1)
	for rows.Next() {
		item, scanErr := scanConversation(rows)
		if scanErr != nil {
			return Page{}, scanErr
		}
		items = append(items, item)
	}
	if err = rows.Err(); err != nil {
		return Page{}, err
	}
	hasMore := len(items) > limit
	if hasMore {
		items = items[:limit]
	}
	next := ""
	if hasMore && len(items) > 0 {
		last := items[len(items)-1]
		next = EncodeCursor(last.LastMessageAt, last.ID)
	}
	return Page{Items: items, NextCursor: next, HasMore: hasMore}, nil
}

func (s *PostgresStore) Get(ctx context.Context, workspaceID, userID, id string) (Detail, error) {
	if s == nil || s.db == nil {
		return Detail{}, ErrNotFound
	}
	conversation, err := scanConversation(s.db.QueryRowContext(ctx, `SELECT `+conversationSelect+`
		FROM engagement_conversations c JOIN media_platforms p ON p.id = c.platform_id
		LEFT JOIN engagement_conversation_reads r ON r.workspace_id = c.workspace_id AND r.conversation_id = c.id AND r.user_id = $2
		WHERE c.workspace_id = $1 AND c.id = $3`, workspaceID, userID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Detail{}, ErrNotFound
	}
	if err != nil {
		return Detail{}, err
	}
	participants, err := s.listParticipants(ctx, workspaceID, id)
	if err != nil {
		return Detail{}, err
	}
	messages, err := s.listMessages(ctx, workspaceID, id)
	if err != nil {
		return Detail{}, err
	}
	events, err := s.listEvents(ctx, workspaceID, id)
	if err != nil {
		return Detail{}, err
	}
	replies, err := s.listReplies(ctx, workspaceID, id)
	if err != nil {
		return Detail{}, err
	}
	return Detail{Conversation: conversation, Participants: participants, Messages: messages, Events: events, Replies: replies, ReplyMode: "manual"}, nil
}

func (s *PostgresStore) Patch(ctx context.Context, workspaceID, userID, id string, patch ConversationPatch, now time.Time) (Conversation, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Conversation{}, err
	}
	defer func() { _ = tx.Rollback() }()
	current, err := scanConversation(tx.QueryRowContext(ctx, `SELECT `+conversationSelect+`
		FROM engagement_conversations c JOIN media_platforms p ON p.id = c.platform_id
		LEFT JOIN engagement_conversation_reads r ON r.workspace_id = c.workspace_id AND r.conversation_id = c.id AND r.user_id = $2
		WHERE c.workspace_id = $1 AND c.id = $3 FOR UPDATE OF c`, workspaceID, userID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Conversation{}, ErrNotFound
	}
	if err != nil {
		return Conversation{}, err
	}
	if current.Version != patch.ExpectedVersion {
		return Conversation{}, ErrVersionConflict
	}
	next := current
	if patch.Status != nil {
		if !CanTransition(current.Status, *patch.Status) {
			return Conversation{}, ErrInvalidTransition
		}
		next.Status = *patch.Status
	}
	if patch.AssignedUserID != nil {
		next.AssignedUserID = strings.TrimSpace(*patch.AssignedUserID)
	}
	if patch.Tags != nil {
		next.Tags = NormalizeTags(*patch.Tags)
	}
	tags, _ := json.Marshal(next.Tags)
	result, err := tx.ExecContext(ctx, `UPDATE engagement_conversations
		SET status = $4, assigned_user_id = NULLIF($5, ''), tags = ARRAY(SELECT jsonb_array_elements_text($6::jsonb)),
			version = version + 1, updated_at = $7 WHERE workspace_id = $1 AND id = $2 AND version = $3`,
		workspaceID, id, patch.ExpectedVersion, next.Status, next.AssignedUserID, string(tags), now)
	if err != nil {
		return Conversation{}, mapForeignKeyError(err)
	}
	if affected, _ := result.RowsAffected(); affected != 1 {
		return Conversation{}, ErrVersionConflict
	}
	next.Version++
	next.UpdatedAt = now
	if err = insertEvent(ctx, tx, Event{ID: eventID(now, id), WorkspaceID: workspaceID, ConversationID: id, ActorUserID: userID,
		EventType: "conversation_updated", BeforeState: conversationState(current), AfterState: conversationState(next), OccurredAt: now}); err != nil {
		return Conversation{}, err
	}
	if err = insertAudit(ctx, tx, workspaceID, userID, "engagement.conversation_updated", id,
		map[string]any{"before": conversationState(current), "after": conversationState(next)}, now); err != nil {
		return Conversation{}, err
	}
	if err = tx.Commit(); err != nil {
		return Conversation{}, err
	}
	next.LastReadSequence, next.UnreadCount = current.LastReadSequence, current.UnreadCount
	return next, nil
}

func (s *PostgresStore) MarkRead(ctx context.Context, workspaceID, userID, id string, sequence int64, now time.Time) (Conversation, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return Conversation{}, err
	}
	defer func() { _ = tx.Rollback() }()
	var lastSequence int64
	err = tx.QueryRowContext(ctx, `SELECT last_sequence FROM engagement_conversations WHERE workspace_id = $1 AND id = $2 FOR UPDATE`, workspaceID, id).Scan(&lastSequence)
	if errors.Is(err, sql.ErrNoRows) {
		return Conversation{}, ErrNotFound
	}
	if err != nil {
		return Conversation{}, err
	}
	if sequence < 0 || sequence > lastSequence {
		return Conversation{}, ErrInvalid
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO engagement_conversation_reads(workspace_id, conversation_id, user_id, last_read_sequence, last_read_at)
		VALUES($1,$2,$3,$4,$5) ON CONFLICT(workspace_id, conversation_id, user_id) DO UPDATE
		SET last_read_sequence = GREATEST(engagement_conversation_reads.last_read_sequence, EXCLUDED.last_read_sequence),
			last_read_at = CASE WHEN EXCLUDED.last_read_sequence >= engagement_conversation_reads.last_read_sequence THEN EXCLUDED.last_read_at ELSE engagement_conversation_reads.last_read_at END`,
		workspaceID, id, userID, sequence, now)
	if err != nil {
		return Conversation{}, mapForeignKeyError(err)
	}
	if err = tx.Commit(); err != nil {
		return Conversation{}, err
	}
	return s.getConversation(ctx, workspaceID, userID, id)
}

func (s *PostgresStore) getConversation(ctx context.Context, workspaceID, userID, id string) (Conversation, error) {
	item, err := scanConversation(s.db.QueryRowContext(ctx, `SELECT `+conversationSelect+`
		FROM engagement_conversations c JOIN media_platforms p ON p.id = c.platform_id
		LEFT JOIN engagement_conversation_reads r ON r.workspace_id = c.workspace_id AND r.conversation_id = c.id AND r.user_id = $2
		WHERE c.workspace_id = $1 AND c.id = $3`, workspaceID, userID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return Conversation{}, ErrNotFound
	}
	return item, err
}

func scanConversation(row rowScanner) (Conversation, error) {
	var item Conversation
	var tags, metadata string
	var channel, status string
	err := row.Scan(&item.ID, &item.WorkspaceID, &item.MediaAccountID, &item.PlatformID, &item.PlatformType, &channel, &item.SourceKey,
		&item.ExternalConversationID, &item.ContentID, &item.PublishJobID, &item.CampaignID, &item.ExternalContentID, &status,
		&item.Priority, &item.AssignedUserID, &tags, &item.LastSequence, &item.LastReadSequence, &item.UnreadCount,
		&item.LastMessageAt, &item.LastInboundAt, &item.LastOutboundAt, &item.Version, &metadata, &item.CreatedAt, &item.UpdatedAt)
	if err != nil {
		return Conversation{}, err
	}
	item.Channel, item.Status = Channel(channel), ConversationStatus(status)
	item.Tags = decodeStrings(tags)
	item.Metadata = decodeMap(metadata)
	return item, nil
}

func nullableTime(value time.Time) any {
	if value.IsZero() {
		return nil
	}
	return value
}

func mapForeignKeyError(err error) error {
	if err == nil {
		return nil
	}
	text := strings.ToLower(err.Error())
	if strings.Contains(text, "foreign key") {
		return ErrInvalid
	}
	return err
}

func (s *PostgresStore) Import(ctx context.Context, request ImportRequest, now time.Time) (ImportResult, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return ImportResult{}, err
	}
	defer func() { _ = tx.Rollback() }()
	var existingHash string
	var existing ImportResult
	err = tx.QueryRowContext(ctx, `SELECT id, request_hash, imported_count, duplicate_count FROM engagement_import_batches
		WHERE workspace_id=$1 AND requested_by_user_id=$2 AND idempotency_key=$3 FOR UPDATE`,
		request.WorkspaceID, request.UserID, request.IdempotencyKey).Scan(&existing.BatchID, &existingHash, &existing.ImportedCount, &existing.DuplicateCount)
	if err == nil {
		if existingHash != request.RequestHash {
			return ImportResult{}, ErrIdempotencyConflict
		}
		if err = tx.Commit(); err != nil {
			return ImportResult{}, err
		}
		existing.Replayed = true
		return existing, nil
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return ImportResult{}, err
	}
	// 每个账号的采集游标单写入推进，保证一批消息与 checkpoint 原子可见。
	if _, err = tx.ExecContext(ctx, `SELECT pg_advisory_xact_lock(hashtext('engagement_import:' || $1 || ':' || $2))`, request.WorkspaceID, request.MediaAccountID); err != nil {
		return ImportResult{}, err
	}
	var platformID string
	err = tx.QueryRowContext(ctx, `SELECT platform_id FROM media_accounts WHERE workspace_id=$1 AND id=$2`, request.WorkspaceID, request.MediaAccountID).Scan(&platformID)
	if errors.Is(err, sql.ErrNoRows) || platformID != request.PlatformID {
		return ImportResult{}, ErrInvalid
	}
	if err != nil {
		return ImportResult{}, err
	}
	result := ImportResult{BatchID: fmt.Sprintf("eib_%d", now.UnixNano())}
	streams := map[Channel]bool{}
	for conversationIndex, input := range request.Conversations {
		streams[input.Channel] = true
		conversationID, lastSequence, status, err := upsertConversation(ctx, tx, request, input, conversationIndex, now)
		if err != nil {
			return ImportResult{}, err
		}
		participantIDs, err := upsertParticipants(ctx, tx, request.WorkspaceID, conversationID, input.Participants, conversationIndex, now)
		if err != nil {
			return ImportResult{}, err
		}
		messageIDs, err := loadMessageSourceIDs(ctx, tx, request.WorkspaceID, conversationID)
		if err != nil {
			return ImportResult{}, err
		}
		added := 0
		latest := now
		for messageIndex, message := range input.Messages {
			if messageIDs[message.SourceKey] != "" {
				result.DuplicateCount++
				continue
			}
			lastSequence++
			occurredAt := message.OccurredAt
			if occurredAt.IsZero() {
				occurredAt = now
			}
			if occurredAt.After(latest) {
				latest = occurredAt
			}
			id := fmt.Sprintf("em_%d_%d_%d", now.UnixNano(), conversationIndex, messageIndex)
			attachments, _ := json.Marshal(sanitizeAttachments(message.Attachments))
			evidence, _ := json.Marshal(SanitizeEvidence(message.Evidence))
			_, err = tx.ExecContext(ctx, `INSERT INTO engagement_messages(id,workspace_id,conversation_id,participant_id,parent_message_id,
				sequence,kind,direction,source,source_key,external_message_id,body,attachments,evidence,delivery_status,occurred_at,observed_at,created_at,updated_at)
				VALUES($1,$2,$3,NULLIF($4,''),NULLIF($5,''),$6,$7,'inbound','manual_import',$8,$9,$10,$11::jsonb,$12::jsonb,'received',$13,$14,$14,$14)`,
				id, request.WorkspaceID, conversationID, participantIDs[message.ParticipantKey], messageIDs[message.ParentSourceKey], lastSequence,
				messageKind(input.Channel), message.SourceKey, message.ExternalMessageID, message.Body, string(attachments), string(evidence), occurredAt, now)
			if err != nil {
				return ImportResult{}, mapForeignKeyError(err)
			}
			messageIDs[message.SourceKey] = id
			added++
			result.ImportedCount++
		}
		if added > 0 {
			nextStatus := status
			if status == ConversationResolved || status == ConversationArchived {
				nextStatus = ConversationOpen
			}
			_, err = tx.ExecContext(ctx, `UPDATE engagement_conversations SET last_sequence=$3,last_message_at=$4,last_inbound_at=$4,
				status=$5,version=version+1,updated_at=$6 WHERE workspace_id=$1 AND id=$2`, request.WorkspaceID, conversationID, lastSequence, latest, nextStatus, now)
			if err != nil {
				return ImportResult{}, err
			}
			if nextStatus != status {
				if err = insertEvent(ctx, tx, Event{ID: fmt.Sprintf("ee_%d_%d", now.UnixNano(), conversationIndex), WorkspaceID: request.WorkspaceID,
					ConversationID: conversationID, EventType: "reopened_by_inbound", BeforeState: map[string]any{"status": status},
					AfterState: map[string]any{"status": nextStatus}, OccurredAt: now}); err != nil {
					return ImportResult{}, err
				}
			}
		}
	}
	for stream := range streams {
		_, err = tx.ExecContext(ctx, `INSERT INTO engagement_connector_checkpoints(workspace_id,media_account_id,stream_type,cursor_value,watermark_at,last_success_at,version,updated_at)
			VALUES($1,$2,$3,$4,$5,$6,1,$6) ON CONFLICT(workspace_id,media_account_id,stream_type) DO UPDATE SET
			cursor_value=EXCLUDED.cursor_value,watermark_at=EXCLUDED.watermark_at,last_success_at=EXCLUDED.last_success_at,last_error_code='',
			version=engagement_connector_checkpoints.version+1,updated_at=EXCLUDED.updated_at`, request.WorkspaceID, request.MediaAccountID, stream, request.CheckpointCursor, request.WatermarkAt, now)
		if err != nil {
			return ImportResult{}, err
		}
	}
	summary, _ := json.Marshal(map[string]any{"importedCount": result.ImportedCount, "duplicateCount": result.DuplicateCount})
	_, err = tx.ExecContext(ctx, `INSERT INTO engagement_import_batches(id,workspace_id,requested_by_user_id,idempotency_key,request_hash,source_digest,status,imported_count,duplicate_count,result_summary,created_at,updated_at)
		VALUES($1,$2,$3,$4,$5,$6,'completed',$7,$8,$9::jsonb,$10,$10)`, result.BatchID, request.WorkspaceID, request.UserID,
		request.IdempotencyKey, request.RequestHash, request.SourceDigest, result.ImportedCount, result.DuplicateCount, string(summary), now)
	if err != nil {
		return ImportResult{}, err
	}
	if err = insertAudit(ctx, tx, request.WorkspaceID, request.UserID, "engagement.import_completed", result.BatchID,
		map[string]any{"accountId": request.MediaAccountID, "importedCount": result.ImportedCount, "duplicateCount": result.DuplicateCount}, now); err != nil {
		return ImportResult{}, err
	}
	if err = tx.Commit(); err != nil {
		return ImportResult{}, err
	}
	return result, nil
}

func upsertConversation(ctx context.Context, tx *sql.Tx, request ImportRequest, input ImportConversation, index int, now time.Time) (string, int64, ConversationStatus, error) {
	id := fmt.Sprintf("econ_%d_%d", now.UnixNano(), index)
	metadata, _ := json.Marshal(SanitizeEvidence(input.Metadata))
	var savedID, status string
	var lastSequence int64
	err := tx.QueryRowContext(ctx, `INSERT INTO engagement_conversations(id,workspace_id,media_account_id,platform_id,channel,source_key,
		external_conversation_id,content_id,publish_job_id,campaign_id,external_content_id,status,priority,tags,last_sequence,last_message_at,version,metadata,created_at,updated_at)
		VALUES($1,$2,$3,$4,$5,$6,$7,NULLIF($8,''),NULLIF($9,''),NULLIF($10,''),$11,'open','normal','{}',0,$12,1,$13::jsonb,$12,$12)
		ON CONFLICT(workspace_id,media_account_id,channel,source_key) DO UPDATE SET
		external_conversation_id=COALESCE(NULLIF(EXCLUDED.external_conversation_id,''),engagement_conversations.external_conversation_id),
		content_id=COALESCE(EXCLUDED.content_id,engagement_conversations.content_id),publish_job_id=COALESCE(EXCLUDED.publish_job_id,engagement_conversations.publish_job_id),
		campaign_id=COALESCE(EXCLUDED.campaign_id,engagement_conversations.campaign_id),external_content_id=COALESCE(NULLIF(EXCLUDED.external_content_id,''),engagement_conversations.external_content_id),
		metadata=engagement_conversations.metadata || EXCLUDED.metadata,updated_at=EXCLUDED.updated_at
		RETURNING id,last_sequence,status`, id, request.WorkspaceID, request.MediaAccountID, request.PlatformID, input.Channel, input.SourceKey,
		input.ExternalConversationID, input.ContentID, input.PublishJobID, input.CampaignID, input.ExternalContentID, now, string(metadata)).Scan(&savedID, &lastSequence, &status)
	if err != nil {
		return "", 0, "", mapForeignKeyError(err)
	}
	return savedID, lastSequence, ConversationStatus(status), nil
}

func upsertParticipants(ctx context.Context, tx *sql.Tx, workspaceID, conversationID string, inputs []ImportedParticipant, conversationIndex int, now time.Time) (map[string]string, error) {
	result := map[string]string{}
	for index, input := range inputs {
		id := fmt.Sprintf("ep_%d_%d_%d", now.UnixNano(), conversationIndex, index)
		metadata, _ := json.Marshal(SanitizeEvidence(input.Metadata))
		err := tx.QueryRowContext(ctx, `INSERT INTO engagement_participants(id,workspace_id,conversation_id,role,source_key,external_participant_id,
			display_name,avatar_url,profile_url,metadata,created_at,updated_at) VALUES($1,$2,$3,$4,$5,$6,$7,$8,$9,$10::jsonb,$11,$11)
			ON CONFLICT(workspace_id,conversation_id,source_key) DO UPDATE SET display_name=EXCLUDED.display_name,avatar_url=EXCLUDED.avatar_url,
			profile_url=EXCLUDED.profile_url,metadata=engagement_participants.metadata || EXCLUDED.metadata,updated_at=EXCLUDED.updated_at RETURNING id`,
			id, workspaceID, conversationID, input.Role, input.SourceKey, input.ExternalParticipantID, input.DisplayName, input.AvatarURL, input.ProfileURL, string(metadata), now).Scan(&id)
		if err != nil {
			return nil, err
		}
		result[input.SourceKey] = id
	}
	return result, nil
}

func loadMessageSourceIDs(ctx context.Context, tx *sql.Tx, workspaceID, conversationID string) (map[string]string, error) {
	rows, err := tx.QueryContext(ctx, `SELECT source_key,id FROM engagement_messages WHERE workspace_id=$1 AND conversation_id=$2`, workspaceID, conversationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	result := map[string]string{}
	for rows.Next() {
		var key, id string
		if err = rows.Scan(&key, &id); err != nil {
			return nil, err
		}
		result[key] = id
	}
	return result, rows.Err()
}

func (s *PostgresStore) CreateReply(ctx context.Context, request ReplyRequest, now time.Time) (ReplyCommand, error) {
	tx, err := s.db.BeginTx(ctx, &sql.TxOptions{Isolation: sql.LevelSerializable})
	if err != nil {
		return ReplyCommand{}, err
	}
	defer func() { _ = tx.Rollback() }()
	existing, found, err := replyByIdempotency(ctx, tx, request.WorkspaceID, request.UserID, request.IdempotencyKey)
	if err != nil {
		return ReplyCommand{}, err
	}
	if found {
		if existing.RequestHash != request.RequestHash {
			return ReplyCommand{}, ErrIdempotencyConflict
		}
		if err = tx.Commit(); err != nil {
			return ReplyCommand{}, err
		}
		existing.Replayed = true
		return existing, nil
	}
	var sequence int64
	err = tx.QueryRowContext(ctx, `UPDATE engagement_conversations SET last_sequence=last_sequence+1,last_message_at=$3,last_outbound_at=$3,
		version=version+1,updated_at=$3 WHERE workspace_id=$1 AND id=$2 RETURNING last_sequence`, request.WorkspaceID, request.ConversationID, now).Scan(&sequence)
	if errors.Is(err, sql.ErrNoRows) {
		return ReplyCommand{}, ErrNotFound
	}
	if err != nil {
		return ReplyCommand{}, err
	}
	messageID, commandID := fmt.Sprintf("em_reply_%d", now.UnixNano()), fmt.Sprintf("erc_%d", now.UnixNano())
	delivery, status, mode, eventType := "manual_required", "manual_required", "manual", "reply_manual_required"
	if request.Mode == "connector" {
		delivery, status, mode, eventType = "queued", "queued", "connector", "reply_queued"
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO engagement_messages(id,workspace_id,conversation_id,parent_message_id,sequence,kind,direction,source,source_key,body,
		attachments,evidence,delivery_status,occurred_at,observed_at,created_at,updated_at) VALUES($1,$2,$3,NULLIF($4,''),$5,'reply','outbound','operator',$6,$7,'[]','{}',$8,$9,$9,$9,$9)`,
		messageID, request.WorkspaceID, request.ConversationID, request.ReplyToMessageID, sequence, "reply:"+request.IdempotencyKey, request.Body, delivery, now)
	if err != nil {
		return ReplyCommand{}, mapForeignKeyError(err)
	}
	result, _ := json.Marshal(map[string]any{"handoff": map[bool]string{true: "connector_queue", false: "copy_to_platform"}[mode == "connector"]})
	_, err = tx.ExecContext(ctx, `INSERT INTO engagement_reply_commands(id,workspace_id,conversation_id,reply_to_message_id,outbound_message_id,requested_by_user_id,
		idempotency_key,request_hash,mode,status,max_attempts,result_summary,created_at,updated_at) VALUES($1,$2,$3,NULLIF($4,''),$5,$6,$7,$8,$9,$10,3,$11::jsonb,$12,$12)`,
		commandID, request.WorkspaceID, request.ConversationID, request.ReplyToMessageID, messageID, request.UserID, request.IdempotencyKey, request.RequestHash, mode, status, string(result), now)
	if err != nil {
		return ReplyCommand{}, mapForeignKeyError(err)
	}
	if err = insertEvent(ctx, tx, Event{ID: eventID(now, request.ConversationID), WorkspaceID: request.WorkspaceID, ConversationID: request.ConversationID,
		ActorUserID: request.UserID, EventType: eventType, BeforeState: map[string]any{}, AfterState: map[string]any{"commandId": commandID, "status": status}, OccurredAt: now}); err != nil {
		return ReplyCommand{}, err
	}
	if err = insertAudit(ctx, tx, request.WorkspaceID, request.UserID, "engagement.reply_created", commandID,
		map[string]any{"conversationId": request.ConversationID, "mode": mode, "status": status}, now); err != nil {
		return ReplyCommand{}, err
	}
	if err = tx.Commit(); err != nil {
		return ReplyCommand{}, err
	}
	return ReplyCommand{ID: commandID, WorkspaceID: request.WorkspaceID, ConversationID: request.ConversationID, ReplyToMessageID: request.ReplyToMessageID,
		OutboundMessageID: messageID, RequestedByUserID: request.UserID, IdempotencyKey: request.IdempotencyKey, RequestHash: request.RequestHash,
		Mode: mode, Status: status, MaxAttempts: 3, ResultSummary: decodeMap(string(result)), CreatedAt: now, UpdatedAt: now}, nil
}

func (s *PostgresStore) ConfirmManual(ctx context.Context, request ManualConfirmation, now time.Time) (ReplyCommand, error) {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return ReplyCommand{}, err
	}
	defer func() { _ = tx.Rollback() }()
	command, found, err := replyByID(ctx, tx, request.WorkspaceID, request.CommandID, true)
	if err != nil {
		return ReplyCommand{}, err
	}
	if !found {
		return ReplyCommand{}, ErrNotFound
	}
	if command.Status == "succeeded" {
		command.Replayed = true
		_ = tx.Commit()
		return command, nil
	}
	if command.Status != "manual_required" {
		return ReplyCommand{}, ErrInvalidTransition
	}
	summary, _ := json.Marshal(SanitizeEvidence(map[string]any{"evidenceNote": request.EvidenceNote, "delivery": "operator_confirmed_sent"}))
	_, err = tx.ExecContext(ctx, `UPDATE engagement_reply_commands SET status='succeeded',external_message_id=$3,result_summary=$4::jsonb,
		updated_at=$5,finished_at=$5 WHERE workspace_id=$1 AND id=$2 AND status='manual_required'`, request.WorkspaceID, request.CommandID, request.ExternalMessageID, string(summary), now)
	if err != nil {
		return ReplyCommand{}, err
	}
	_, err = tx.ExecContext(ctx, `UPDATE engagement_messages SET delivery_status='sent',external_message_id=$3,sent_at=$4,updated_at=$4
		WHERE workspace_id=$1 AND id=$2`, request.WorkspaceID, command.OutboundMessageID, request.ExternalMessageID, now)
	if err != nil {
		return ReplyCommand{}, err
	}
	if err = insertEvent(ctx, tx, Event{ID: eventID(now, command.ConversationID), WorkspaceID: request.WorkspaceID, ConversationID: command.ConversationID,
		ActorUserID: request.UserID, EventType: "reply_manual_confirmed", BeforeState: map[string]any{"status": command.Status},
		AfterState: map[string]any{"status": "sent", "commandId": command.ID}, OccurredAt: now}); err != nil {
		return ReplyCommand{}, err
	}
	if err = insertAudit(ctx, tx, request.WorkspaceID, request.UserID, "engagement.reply_manual_confirmed", command.ID,
		map[string]any{"conversationId": command.ConversationID, "deliveryStatus": "sent"}, now); err != nil {
		return ReplyCommand{}, err
	}
	if err = tx.Commit(); err != nil {
		return ReplyCommand{}, err
	}
	command.Status, command.ExternalMessageID, command.ResultSummary, command.UpdatedAt, command.FinishedAt = "succeeded", request.ExternalMessageID, decodeMap(string(summary)), now, &now
	return command, nil
}

func (s *PostgresStore) listParticipants(ctx context.Context, workspaceID, conversationID string) ([]Participant, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,conversation_id,role,source_key,external_participant_id,display_name,
		avatar_url,profile_url,metadata::text,created_at,updated_at FROM engagement_participants WHERE workspace_id=$1 AND conversation_id=$2 ORDER BY created_at,id`, workspaceID, conversationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Participant{}
	for rows.Next() {
		var item Participant
		var metadata string
		if err = rows.Scan(&item.ID, &item.WorkspaceID, &item.ConversationID, &item.Role, &item.SourceKey, &item.ExternalParticipantID,
			&item.DisplayName, &item.AvatarURL, &item.ProfileURL, &metadata, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, err
		}
		item.Metadata = decodeMap(metadata)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *PostgresStore) listMessages(ctx context.Context, workspaceID, conversationID string) ([]Message, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,conversation_id,COALESCE(participant_id,''),COALESCE(parent_message_id,''),sequence,kind,
		direction,source,source_key,external_message_id,body,attachments::text,evidence::text,delivery_status,occurred_at,observed_at,sent_at,created_at,updated_at
		FROM engagement_messages WHERE workspace_id=$1 AND conversation_id=$2 ORDER BY sequence,id`, workspaceID, conversationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Message{}
	for rows.Next() {
		var item Message
		var attachments, evidence string
		if err = rows.Scan(&item.ID, &item.WorkspaceID, &item.ConversationID, &item.ParticipantID, &item.ParentMessageID, &item.Sequence, &item.Kind,
			&item.Direction, &item.Source, &item.SourceKey, &item.ExternalMessageID, &item.Body, &attachments, &evidence, &item.DeliveryStatus,
			&item.OccurredAt, &item.ObservedAt, &item.SentAt, &item.CreatedAt, &item.UpdatedAt); err != nil {
			return nil, err
		}
		item.Attachments = decodeMapSlice(attachments)
		item.Evidence = decodeMap(evidence)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *PostgresStore) listEvents(ctx context.Context, workspaceID, conversationID string) ([]Event, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id,workspace_id,conversation_id,COALESCE(actor_user_id,''),event_type,before_state::text,after_state::text,occurred_at
		FROM engagement_conversation_events WHERE workspace_id=$1 AND conversation_id=$2 ORDER BY occurred_at,id`, workspaceID, conversationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []Event{}
	for rows.Next() {
		var item Event
		var before, after string
		if err = rows.Scan(&item.ID, &item.WorkspaceID, &item.ConversationID, &item.ActorUserID, &item.EventType, &before, &after, &item.OccurredAt); err != nil {
			return nil, err
		}
		item.BeforeState = decodeMap(before)
		item.AfterState = decodeMap(after)
		items = append(items, item)
	}
	return items, rows.Err()
}

func (s *PostgresStore) listReplies(ctx context.Context, workspaceID, conversationID string) ([]ReplyCommand, error) {
	rows, err := s.db.QueryContext(ctx, replySelect+` WHERE workspace_id=$1 AND conversation_id=$2 ORDER BY created_at,id`, workspaceID, conversationID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	items := []ReplyCommand{}
	for rows.Next() {
		item, scanErr := scanReply(rows)
		if scanErr != nil {
			return nil, scanErr
		}
		items = append(items, item)
	}
	return items, rows.Err()
}

const replySelect = `SELECT id,workspace_id,conversation_id,COALESCE(reply_to_message_id,''),outbound_message_id,requested_by_user_id,
	idempotency_key,request_hash,mode,status,attempt_count,max_attempts,external_message_id,result_summary::text,error_code,error_message,
	created_at,updated_at,finished_at FROM engagement_reply_commands`

func replyByIdempotency(ctx context.Context, tx *sql.Tx, workspaceID, userID, key string) (ReplyCommand, bool, error) {
	item, err := scanReply(tx.QueryRowContext(ctx, replySelect+` WHERE workspace_id=$1 AND requested_by_user_id=$2 AND idempotency_key=$3 FOR UPDATE`, workspaceID, userID, key))
	if errors.Is(err, sql.ErrNoRows) {
		return ReplyCommand{}, false, nil
	}
	return item, err == nil, err
}
func replyByID(ctx context.Context, tx *sql.Tx, workspaceID, id string, lock bool) (ReplyCommand, bool, error) {
	query := replySelect + ` WHERE workspace_id=$1 AND id=$2`
	if lock {
		query += ` FOR UPDATE`
	}
	item, err := scanReply(tx.QueryRowContext(ctx, query, workspaceID, id))
	if errors.Is(err, sql.ErrNoRows) {
		return ReplyCommand{}, false, nil
	}
	return item, err == nil, err
}
func scanReply(row rowScanner) (ReplyCommand, error) {
	var item ReplyCommand
	var summary string
	err := row.Scan(&item.ID, &item.WorkspaceID, &item.ConversationID, &item.ReplyToMessageID, &item.OutboundMessageID, &item.RequestedByUserID,
		&item.IdempotencyKey, &item.RequestHash, &item.Mode, &item.Status, &item.AttemptCount, &item.MaxAttempts, &item.ExternalMessageID, &summary, &item.ErrorCode, &item.ErrorMessage,
		&item.CreatedAt, &item.UpdatedAt, &item.FinishedAt)
	item.ResultSummary = decodeMap(summary)
	return item, err
}

func insertEvent(ctx context.Context, tx *sql.Tx, item Event) error {
	before, _ := json.Marshal(SanitizeEvidence(item.BeforeState))
	after, _ := json.Marshal(SanitizeEvidence(item.AfterState))
	_, err := tx.ExecContext(ctx, `INSERT INTO engagement_conversation_events(id,workspace_id,conversation_id,actor_user_id,event_type,before_state,after_state,occurred_at)
		VALUES($1,$2,$3,NULLIF($4,''),$5,$6::jsonb,$7::jsonb,$8)`, item.ID, item.WorkspaceID, item.ConversationID, item.ActorUserID, item.EventType, string(before), string(after), item.OccurredAt)
	return err
}

func insertAudit(ctx context.Context, tx *sql.Tx, workspaceID, userID, action, resourceID string, metadata map[string]any, now time.Time) error {
	raw, _ := json.Marshal(SanitizeEvidence(metadata))
	_, err := tx.ExecContext(ctx, `INSERT INTO audit_logs(id,workspace_id,user_id,action,resource_type,resource_id,metadata,created_at)
		VALUES($1,$2,NULLIF($3,''),$4,'engagement',$5,$6::jsonb,$7)`, fmt.Sprintf("audit_eng_%d_%s", now.UnixNano(), resourceID), workspaceID, userID, action, resourceID, string(raw), now)
	return err
}

func decodeMap(value string) map[string]any {
	result := map[string]any{}
	_ = json.Unmarshal([]byte(value), &result)
	return result
}
func decodeStrings(value string) []string {
	result := []string{}
	_ = json.Unmarshal([]byte(value), &result)
	return result
}
func decodeMapSlice(value string) []map[string]any {
	result := []map[string]any{}
	_ = json.Unmarshal([]byte(value), &result)
	return result
}
