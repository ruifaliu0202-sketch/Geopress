package database

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"geopress/backend/internal/model"

	"github.com/jackc/pgx/v5/pgconn"
)

var ErrContentVariantTargetExists = errors.New("content variant target already exists")

type contentVariantScanner interface {
	Scan(dest ...any) error
}

func (db *DB) SaveContentVariant(ctx context.Context, item model.ContentVariant) error {
	if db == nil || db.conn == nil {
		return nil
	}
	now := time.Now().UTC()
	if item.CreatedAt.IsZero() {
		item.CreatedAt = now
	}
	if item.UpdatedAt.IsZero() {
		item.UpdatedAt = item.CreatedAt
	}
	provenance, err := json.Marshal(nonNilAnyMap(item.Provenance))
	if err != nil {
		return fmt.Errorf("marshal content variant provenance: %w", err)
	}
	_, err = db.conn.ExecContext(ctx, `
		INSERT INTO content_variants (
			id, workspace_id, master_content_id, platform_id, publish_format_id, media_account_id,
			title, summary, body, keywords, status, source,
			generation_request_id, generation_run_id, provenance, created_at, updated_at
		)
		VALUES ($1, $2, $3, $4, $5, nullif($6, ''), $7, $8, $9, $10::text[], $11, $12,
		        nullif($13, ''), nullif($14, ''), $15::jsonb, $16, $17)
	`, item.ID, item.WorkspaceID, item.MasterContentID, item.PlatformID, item.PublishFormatID, item.MediaAccountID,
		item.Title, item.Summary, item.Body, pgTextArray(item.Keywords), item.Status, item.Source,
		item.GenerationRequestID, item.GenerationRunID, string(provenance), item.CreatedAt, item.UpdatedAt)
	if err != nil {
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.ConstraintName == "uq_content_variants_target" {
			return ErrContentVariantTargetExists
		}
		return fmt.Errorf("save content variant: %w", err)
	}
	return nil
}

func (db *DB) ContentVariantsByMaster(ctx context.Context, workspaceID string, masterContentID string) ([]model.ContentVariant, error) {
	if db == nil || db.conn == nil {
		return []model.ContentVariant{}, nil
	}
	return queryContentVariants(ctx, db.conn, `
		SELECT id, workspace_id, master_content_id, platform_id, publish_format_id,
		       COALESCE(media_account_id, ''), title, summary, body, to_json(keywords)::text,
		       status, source, COALESCE(generation_request_id, ''), COALESCE(generation_run_id, ''),
		       provenance::text, created_at, updated_at
		FROM content_variants
		WHERE workspace_id = $1 AND master_content_id = $2
		ORDER BY created_at ASC, id ASC
	`, workspaceID, masterContentID)
}

func (db *DB) ContentVariantByID(ctx context.Context, workspaceID string, variantID string) (model.ContentVariant, bool, error) {
	if db == nil || db.conn == nil {
		return model.ContentVariant{}, false, nil
	}
	item, err := scanContentVariant(db.conn.QueryRowContext(ctx, `
		SELECT id, workspace_id, master_content_id, platform_id, publish_format_id,
		       COALESCE(media_account_id, ''), title, summary, body, to_json(keywords)::text,
		       status, source, COALESCE(generation_request_id, ''), COALESCE(generation_run_id, ''),
		       provenance::text, created_at, updated_at
		FROM content_variants
		WHERE workspace_id = $1 AND id = $2
	`, workspaceID, variantID))
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.ContentVariant{}, false, nil
		}
		return model.ContentVariant{}, false, fmt.Errorf("get content variant: %w", err)
	}
	return item, true, nil
}

func (db *DB) loadContentVariants(ctx context.Context) ([]model.ContentVariant, error) {
	if db == nil || db.conn == nil {
		return []model.ContentVariant{}, nil
	}
	return queryContentVariants(ctx, db.conn, `
		SELECT id, workspace_id, master_content_id, platform_id, publish_format_id,
		       COALESCE(media_account_id, ''), title, summary, body, to_json(keywords)::text,
		       status, source, COALESCE(generation_request_id, ''), COALESCE(generation_run_id, ''),
		       provenance::text, created_at, updated_at
		FROM content_variants
		ORDER BY created_at ASC, id ASC
	`)
}

type contentVariantQueryer interface {
	QueryContext(ctx context.Context, query string, args ...any) (*sql.Rows, error)
}

func queryContentVariants(ctx context.Context, queryer contentVariantQueryer, query string, args ...any) ([]model.ContentVariant, error) {
	rows, err := queryer.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("list content variants: %w", err)
	}
	defer rows.Close()
	items := []model.ContentVariant{}
	for rows.Next() {
		item, err := scanContentVariant(rows)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list content variants rows: %w", err)
	}
	return items, nil
}

func scanContentVariant(scanner contentVariantScanner) (model.ContentVariant, error) {
	var item model.ContentVariant
	var keywords string
	var status string
	var provenance string
	if err := scanner.Scan(
		&item.ID, &item.WorkspaceID, &item.MasterContentID, &item.PlatformID, &item.PublishFormatID,
		&item.MediaAccountID, &item.Title, &item.Summary, &item.Body, &keywords,
		&status, &item.Source, &item.GenerationRequestID, &item.GenerationRunID,
		&provenance, &item.CreatedAt, &item.UpdatedAt,
	); err != nil {
		return model.ContentVariant{}, fmt.Errorf("scan content variant: %w", err)
	}
	item.Keywords = decodeStringSlice(keywords)
	item.Status = model.ContentVariantStatus(status)
	item.Provenance = decodeAnyMap(provenance)
	return item, nil
}
