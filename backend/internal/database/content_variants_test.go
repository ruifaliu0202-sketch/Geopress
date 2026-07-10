package database

import (
	"context"
	"errors"
	"os"
	"testing"
	"time"

	"geopress/backend/internal/model"
)

func TestContentVariantPersistenceIntegration(t *testing.T) {
	databaseURL := os.Getenv("GEOPRESS_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("GEOPRESS_TEST_DATABASE_URL is not configured")
	}
	db, err := Open(databaseURL)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	defer func() { _ = db.Close() }()

	ctx := context.Background()
	suffix := time.Now().UTC().Format("20060102150405.000000000")
	workspaceID := "wks_variant_" + suffix
	otherWorkspaceID := "wks_variant_other_" + suffix
	platformID := "plt_variant_" + suffix
	accountID := "acc_variant_" + suffix
	otherAccountID := "acc_variant_other_" + suffix
	contentID := "cnt_variant_" + suffix
	if _, err := db.SQL().ExecContext(ctx, `INSERT INTO workspaces (id, name, type) VALUES ($1, 'Variant Test', 'personal'), ($2, 'Other Variant Test', 'personal')`, workspaceID, otherWorkspaceID); err != nil {
		t.Fatalf("insert workspace fixtures: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.SQL().ExecContext(context.Background(), `DELETE FROM workspaces WHERE id IN ($1, $2)`, workspaceID, otherWorkspaceID)
		_, _ = db.SQL().ExecContext(context.Background(), `DELETE FROM media_platforms WHERE id = $1`, platformID)
	})
	if _, err := db.SQL().ExecContext(ctx, `INSERT INTO media_platforms (id, name, type, supports_article, supports_image) VALUES ($1, 'Variant Platform', $1, true, true)`, platformID); err != nil {
		t.Fatalf("insert platform fixture: %v", err)
	}
	if _, err := db.SQL().ExecContext(ctx, `INSERT INTO media_accounts (id, workspace_id, platform_id, name) VALUES ($1, $2, $3, 'Variant Account'), ($4, $5, $3, 'Other Variant Account')`, accountID, workspaceID, platformID, otherAccountID, otherWorkspaceID); err != nil {
		t.Fatalf("insert account fixtures: %v", err)
	}
	if _, err := db.SQL().ExecContext(ctx, `INSERT INTO contents (id, workspace_id, title, summary, body, keywords, status, source) VALUES ($1, $2, 'Master', 'Summary', 'Body', ARRAY['variant'], 'draft', 'test')`, contentID, workspaceID); err != nil {
		t.Fatalf("insert content fixture: %v", err)
	}

	now := time.Now().UTC()
	item := model.ContentVariant{
		ID: "ctv_" + suffix, WorkspaceID: workspaceID, MasterContentID: contentID,
		PlatformID: platformID, PublishFormatID: "article", MediaAccountID: accountID,
		Title: "Channel title", Summary: "Channel summary", Body: "Channel body", Keywords: []string{"channel", "variant"},
		Status: model.ContentVariantReady, Source: "manual_variant", Provenance: map[string]any{"source": "integration_test"},
		CreatedAt: now, UpdatedAt: now,
	}
	if err := db.SaveContentVariant(ctx, item); err != nil {
		t.Fatalf("save content variant: %v", err)
	}
	loaded, found, err := db.ContentVariantByID(ctx, workspaceID, item.ID)
	if err != nil || !found || loaded.MasterContentID != contentID || loaded.MediaAccountID != accountID || loaded.Provenance["source"] != "integration_test" {
		t.Fatalf("load variant found=%v err=%v item=%#v", found, err, loaded)
	}
	items, err := db.ContentVariantsByMaster(ctx, workspaceID, contentID)
	if err != nil || len(items) != 1 || items[0].ID != item.ID {
		t.Fatalf("list variants err=%v items=%#v", err, items)
	}
	if _, found, err := db.ContentVariantByID(ctx, otherWorkspaceID, item.ID); err != nil || found {
		t.Fatalf("cross-workspace detail found=%v err=%v", found, err)
	}
	if items, err := db.ContentVariantsByMaster(ctx, otherWorkspaceID, contentID); err != nil || len(items) != 0 {
		t.Fatalf("cross-workspace list err=%v items=%#v", err, items)
	}

	duplicate := item
	duplicate.ID = "ctv_duplicate_" + suffix
	if err := db.SaveContentVariant(ctx, duplicate); !errors.Is(err, ErrContentVariantTargetExists) {
		t.Fatalf("duplicate target error = %v, want ErrContentVariantTargetExists", err)
	}
	mismatched := item
	mismatched.ID = "ctv_mismatch_" + suffix
	mismatched.PublishFormatID = "image_note"
	mismatched.MediaAccountID = otherAccountID
	if err := db.SaveContentVariant(ctx, mismatched); err == nil {
		t.Fatal("cross-workspace account foreign key should reject variant")
	}
	blockers, err := db.MediaAccountDeleteBlockers(ctx, workspaceID, accountID)
	if err != nil || len(blockers) != 1 || blockers[0] != "content_variants=1" {
		t.Fatalf("variant account blockers err=%v blockers=%#v", err, blockers)
	}
	if deleted, err := db.DeleteMediaAccount(ctx, workspaceID, accountID); deleted || !errors.Is(err, ErrMediaAccountDeleteBlocked) {
		t.Fatalf("delete variant account deleted=%v err=%v", deleted, err)
	}
}

func TestGeneratedContentVariantTransactionIntegration(t *testing.T) {
	databaseURL := os.Getenv("GEOPRESS_TEST_DATABASE_URL")
	if databaseURL == "" {
		t.Skip("GEOPRESS_TEST_DATABASE_URL is not configured")
	}
	db, err := Open(databaseURL)
	if err != nil {
		t.Fatalf("open test database: %v", err)
	}
	defer func() { _ = db.Close() }()

	ctx := context.Background()
	suffix := time.Now().UTC().Format("20060102150405.000000000")
	userID := "usr_variant_tx_" + suffix
	workspaceID := "wks_variant_tx_" + suffix
	platformID := "plt_variant_tx_" + suffix
	contentID := "cnt_variant_tx_" + suffix
	if _, err := db.SQL().ExecContext(ctx, `INSERT INTO users (id, name, email, password_hash, status) VALUES ($1, 'Variant Tx User', $2, 'test-password-disabled', 'active')`, userID, userID+"@example.test"); err != nil {
		t.Fatalf("insert user fixture: %v", err)
	}
	if _, err := db.SQL().ExecContext(ctx, `INSERT INTO workspaces (id, name, type) VALUES ($1, 'Variant Tx Workspace', 'personal')`, workspaceID); err != nil {
		t.Fatalf("insert workspace fixture: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.SQL().ExecContext(context.Background(), `DELETE FROM workspaces WHERE id = $1`, workspaceID)
		_, _ = db.SQL().ExecContext(context.Background(), `DELETE FROM media_platforms WHERE id = $1`, platformID)
		_, _ = db.SQL().ExecContext(context.Background(), `DELETE FROM users WHERE id = $1`, userID)
	})
	if _, err := db.SQL().ExecContext(ctx, `INSERT INTO media_platforms (id, name, type, supports_article) VALUES ($1, 'Variant Tx Platform', $1, true)`, platformID); err != nil {
		t.Fatalf("insert platform fixture: %v", err)
	}
	if _, err := db.SQL().ExecContext(ctx, `INSERT INTO contents (id, workspace_id, title, summary, body, keywords, status, source) VALUES ($1, $2, 'Master', 'Summary', 'Canonical body', ARRAY['variant'], 'draft', 'test')`, contentID, workspaceID); err != nil {
		t.Fatalf("insert content fixture: %v", err)
	}

	now := time.Now().UTC()
	generation := model.GenerationRequest{
		ID: "gen_variant_tx_" + suffix, WorkspaceID: workspaceID, UserID: userID, ContentID: contentID,
		Provider: "mock", Model: "mock", ContentType: "article", Keywords: []string{"variant"}, Prompt: `{}`, PromptVersion: "test-v1",
		SkillID: "article-structured", SkillVersion: "test", RawOutput: `{}`, ParsedOutput: `{}`, Status: "succeeded",
		AttributionMetadata: map[string]any{"generationMode": "channel_variant"}, CreatedAt: now,
	}
	variant := model.ContentVariant{
		ID: "ctv_variant_tx_" + suffix, WorkspaceID: workspaceID, MasterContentID: contentID, PlatformID: platformID, PublishFormatID: "article",
		Title: "Channel title", Summary: "Channel summary", Body: "Adapted channel body", Keywords: []string{"variant"},
		Status: model.ContentVariantReview, Source: "ai_channel_variant", GenerationRequestID: generation.ID,
		Provenance: map[string]any{"generationRequestId": generation.ID}, CreatedAt: now, UpdatedAt: now,
	}
	if err := db.SaveGeneratedContentVariant(ctx, generation, variant); err != nil {
		t.Fatalf("save generated variant transaction: %v", err)
	}
	loaded, found, err := db.ContentVariantByTarget(ctx, workspaceID, contentID, platformID, "article", "")
	if err != nil || !found || loaded.ID != variant.ID || loaded.GenerationRequestID != generation.ID {
		t.Fatalf("load generated target found=%v err=%v item=%#v", found, err, loaded)
	}
	var generationCount int
	if err := db.SQL().QueryRowContext(ctx, `SELECT count(*) FROM generation_requests WHERE workspace_id = $1 AND id = $2`, workspaceID, generation.ID).Scan(&generationCount); err != nil || generationCount != 1 {
		t.Fatalf("generation request count=%d err=%v", generationCount, err)
	}

	duplicateGeneration := generation
	duplicateGeneration.ID = "gen_variant_tx_duplicate_" + suffix
	duplicateVariant := variant
	duplicateVariant.ID = "ctv_variant_tx_duplicate_" + suffix
	duplicateVariant.GenerationRequestID = duplicateGeneration.ID
	if err := db.SaveGeneratedContentVariant(ctx, duplicateGeneration, duplicateVariant); !errors.Is(err, ErrContentVariantTargetExists) {
		t.Fatalf("duplicate generated target error = %v", err)
	}
	if err := db.SQL().QueryRowContext(ctx, `SELECT count(*) FROM generation_requests WHERE workspace_id = $1 AND id = $2`, workspaceID, duplicateGeneration.ID).Scan(&generationCount); err != nil || generationCount != 0 {
		t.Fatalf("duplicate transaction left generation request count=%d err=%v", generationCount, err)
	}

	brokenGeneration := generation
	brokenGeneration.ID = "gen_variant_tx_broken_" + suffix
	brokenVariant := variant
	brokenVariant.ID = "ctv_variant_tx_broken_" + suffix
	brokenVariant.MasterContentID = "cnt_missing_" + suffix
	brokenVariant.PublishFormatID = "image_note"
	brokenVariant.GenerationRequestID = brokenGeneration.ID
	if err := db.SaveGeneratedContentVariant(ctx, brokenGeneration, brokenVariant); err == nil {
		t.Fatal("broken generated target should fail transaction")
	}
	if err := db.SQL().QueryRowContext(ctx, `SELECT count(*) FROM generation_requests WHERE workspace_id = $1 AND id = $2`, workspaceID, brokenGeneration.ID).Scan(&generationCount); err != nil || generationCount != 0 {
		t.Fatalf("failed transaction left generation request count=%d err=%v", generationCount, err)
	}
}
