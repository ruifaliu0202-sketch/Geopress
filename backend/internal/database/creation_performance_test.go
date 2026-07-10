package database

import (
	"context"
	"os"
	"testing"
	"time"

	"geopress/backend/internal/model"
)

func TestCreationPerformanceEvidenceIntegrationLatestMetricAndTenantIsolation(t *testing.T) {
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
	workspaceID := "wks_performance_" + suffix
	otherWorkspaceID := "wks_performance_other_" + suffix
	platformID := "plt_performance_" + suffix
	accountID := "acc_performance_" + suffix
	otherAccountID := "acc_performance_other_" + suffix
	contentID := "cnt_performance_" + suffix
	otherContentID := "cnt_performance_other_" + suffix
	sourceGenerationID := "gen_performance_source_" + suffix
	variantGenerationID := "gen_performance_variant_" + suffix
	variantID := "ctv_performance_" + suffix
	now := time.Now().UTC()

	if _, err := db.SQL().ExecContext(ctx, `INSERT INTO workspaces (id, name, type) VALUES ($1, 'Performance', 'personal'), ($2, 'Other Performance', 'personal')`, workspaceID, otherWorkspaceID); err != nil {
		t.Fatalf("insert workspaces: %v", err)
	}
	t.Cleanup(func() {
		_, _ = db.SQL().ExecContext(context.Background(), `DELETE FROM workspaces WHERE id IN ($1, $2)`, workspaceID, otherWorkspaceID)
		_, _ = db.SQL().ExecContext(context.Background(), `DELETE FROM media_platforms WHERE id = $1`, platformID)
	})
	if _, err := db.SQL().ExecContext(ctx, `INSERT INTO media_platforms (id, name, type, supports_article) VALUES ($1, 'Performance Platform', $1, true)`, platformID); err != nil {
		t.Fatalf("insert platform: %v", err)
	}
	if _, err := db.SQL().ExecContext(ctx, `
		INSERT INTO media_accounts (id, workspace_id, platform_id, name)
		VALUES ($1, $2, $3, 'Performance Account'), ($4, $5, $3, 'Other Performance Account')
	`, accountID, workspaceID, platformID, otherAccountID, otherWorkspaceID); err != nil {
		t.Fatalf("insert accounts: %v", err)
	}
	if _, err := db.SQL().ExecContext(ctx, `
		INSERT INTO contents (id, workspace_id, title, summary, body, keywords, status, source)
		VALUES ($1, $2, 'Master', '', 'Body', '{}', 'published', 'test'),
		       ($3, $4, 'Other Master', '', 'Body', '{}', 'published', 'test')
	`, contentID, workspaceID, otherContentID, otherWorkspaceID); err != nil {
		t.Fatalf("insert contents: %v", err)
	}
	if _, err := db.SQL().ExecContext(ctx, `
		INSERT INTO generation_requests (
			id, workspace_id, content_id, provider, model, content_type, keywords, prompt, status,
			prompt_version, skill_id, skill_version, retrieved_knowledge_ids, raw_output, parsed_output, attribution_metadata, created_at
		) VALUES
			($1, $2, $3, 'mock', 'mock', 'article', '{}', '{}'::jsonb, 'succeeded', 'prompt-source', 'skill-source', 'v1', '["chunk-db"]'::jsonb, '{}'::jsonb, '{}'::jsonb, '{}'::jsonb, $4),
			($5, $2, $3, 'mock', 'mock', 'article', '{}', '{}'::jsonb, 'succeeded', 'prompt-variant', 'skill-variant', 'v2', '[]'::jsonb, '{}'::jsonb, '{}'::jsonb, '{"generationMode":"channel_variant"}'::jsonb, $6)
	`, sourceGenerationID, workspaceID, contentID, now.AddDate(0, 0, -3), variantGenerationID, now.AddDate(0, 0, -2)); err != nil {
		t.Fatalf("insert generations: %v", err)
	}
	if _, err := db.SQL().ExecContext(ctx, `
		INSERT INTO content_variants (
			id, workspace_id, master_content_id, platform_id, publish_format_id, media_account_id,
			title, summary, body, keywords, status, source, generation_request_id, provenance, created_at, updated_at
		) VALUES ($1, $2, $3, $4, 'article', $5, 'Variant', '', 'Variant body', '{}', 'published', 'ai_channel_variant', $6, jsonb_build_object('sourceGenerationRequestId', $7::text), $8, $8)
	`, variantID, workspaceID, contentID, platformID, accountID, variantGenerationID, sourceGenerationID, now.AddDate(0, 0, -2)); err != nil {
		t.Fatalf("insert variant: %v", err)
	}
	if _, err := db.SQL().ExecContext(ctx, `
		INSERT INTO publish_jobs (
			id, workspace_id, content_id, content_variant_id, media_account_id, status, scheduled_at, idempotency_key, attribution_metadata
		) VALUES
			($1, $2, $3, $4, $5, 'succeeded', $6, $1, '{}'::jsonb),
			($7, $2, $3, $4, $5, 'succeeded', $8, $7, '{}'::jsonb),
			($9, $10, $11, NULL, $12, 'succeeded', $6, $9, '{"publishFormatId":"legacy"}'::jsonb)
	`, "job_performance_1_"+suffix, workspaceID, contentID, variantID, accountID, now.Add(-2*time.Hour), "job_performance_2_"+suffix, now.Add(-time.Hour), "job_performance_other_"+suffix, otherWorkspaceID, otherContentID, otherAccountID); err != nil {
		t.Fatalf("insert jobs: %v", err)
	}
	jobOneID := "job_performance_1_" + suffix
	jobTwoID := "job_performance_2_" + suffix
	completionResult := model.PublishResultRecord{
		ID: "result_performance_" + suffix, WorkspaceID: workspaceID, JobID: jobOneID, MediaAccountID: accountID,
		Status: "succeeded", ExternalURL: "https://example.test/published/first", Response: map[string]any{"source": "integration_test"}, CreatedAt: now.Add(-90 * time.Minute),
	}
	if err := db.SavePublishCompletion(ctx,
		model.PublishJob{ID: jobOneID, WorkspaceID: workspaceID, ContentID: contentID, ContentVariantID: variantID, MediaAccountID: accountID, Status: model.PublishJobSucceeded, ScheduledAt: now.Add(-2 * time.Hour)},
		model.Content{ID: contentID, WorkspaceID: workspaceID, Title: "Master", Body: "Body", Status: model.ContentPublished, Source: "test", UpdatedAt: now},
		model.ContentVariant{ID: variantID, WorkspaceID: workspaceID, Status: model.ContentVariantPublished, UpdatedAt: now},
		completionResult,
	); err != nil {
		t.Fatalf("save publish completion: %v", err)
	}
	completionResult.ExternalURL = "https://example.test/published/final"
	completionResult.CreatedAt = now.Add(-30 * time.Minute)
	if err := db.SavePublishCompletion(ctx,
		model.PublishJob{ID: jobOneID, WorkspaceID: workspaceID, ContentID: contentID, ContentVariantID: variantID, MediaAccountID: accountID, Status: model.PublishJobSucceeded, ScheduledAt: now.Add(-2 * time.Hour)},
		model.Content{ID: contentID, WorkspaceID: workspaceID, Title: "Master", Body: "Body", Status: model.ContentPublished, Source: "test", UpdatedAt: now},
		model.ContentVariant{ID: variantID, WorkspaceID: workspaceID, Status: model.ContentVariantPublished, UpdatedAt: now},
		completionResult,
	); err != nil {
		t.Fatalf("update publish completion: %v", err)
	}
	var publishResultCount int
	if err := db.SQL().QueryRowContext(ctx, `SELECT count(*) FROM publish_results WHERE workspace_id = $1 AND job_id = $2`, workspaceID, jobOneID).Scan(&publishResultCount); err != nil || publishResultCount != 1 {
		t.Fatalf("publish result count=%d err=%v, want one idempotent final result", publishResultCount, err)
	}
	if _, err := db.SQL().ExecContext(ctx, `
		INSERT INTO content_metrics (
			id, workspace_id, content_id, publish_job_id, media_account_id, platform_id, metric_date, captured_at,
			impression_count, view_count, like_count, engagement_rate, created_at, updated_at
		) VALUES
			($1, $2, $3, $4, $5, $6, $7, $8, 100, 10, 1, 0.1, $8, $8),
			($9, $2, $3, $4, $5, $6, $7, $10, 300, 30, 3, 0.1, $10, $10)
	`, "metric_performance_old_"+suffix, workspaceID, contentID, jobOneID, accountID, platformID, now.Format("2006-01-02"), now.Add(-2*time.Hour), "metric_performance_latest_"+suffix, now.Add(-time.Hour)); err != nil {
		t.Fatalf("insert metrics: %v", err)
	}

	evidence, err := db.CreationPerformanceEvidence(ctx, workspaceID, model.CreationPerformanceQuery{
		VariantID: variantID,
		From:      now.AddDate(0, 0, -30),
		To:        now.Add(time.Hour),
	})
	if err != nil {
		t.Fatalf("query evidence: %v", err)
	}
	if len(evidence) != 2 {
		t.Fatalf("evidence count = %d, want 2: %#v", len(evidence), evidence)
	}
	byJobID := make(map[string]model.CreationPerformanceEvidence, len(evidence))
	for _, item := range evidence {
		byJobID[item.Lineage.PublishJobID] = item
	}
	jobOne, jobOneFound := byJobID[jobOneID]
	jobTwo, jobTwoFound := byJobID[jobTwoID]
	if !jobOneFound || !jobTwoFound {
		t.Fatalf("expected job evidence missing: %#v", byJobID)
	}
	if jobOne.Metric == nil || jobOne.Metric.ID != "metric_performance_latest_"+suffix || jobOne.Metric.ViewCount != 30 {
		t.Fatalf("latest metric/result ordering mismatch: %#v", jobOne)
	}
	if jobOne.Lineage.SourceGenerationRequestID != sourceGenerationID || jobOne.Lineage.VariantGenerationRequestID != variantGenerationID || jobOne.Lineage.PromptVersion != "prompt-source" {
		t.Fatalf("generation lineage mismatch: %#v", jobOne.Lineage)
	}
	if len(jobOne.Lineage.RetrievedKnowledgeIDs) != 1 || jobOne.Lineage.RetrievedKnowledgeIDs[0] != "chunk-db" {
		t.Fatalf("knowledge evidence lineage mismatch: %#v", jobOne.Lineage.RetrievedKnowledgeIDs)
	}
	if jobTwo.Metric != nil {
		t.Fatalf("missing metric should remain explicit: %#v", jobTwo)
	}
}
