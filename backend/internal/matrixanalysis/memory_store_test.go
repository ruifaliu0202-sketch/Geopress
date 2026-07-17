package matrixanalysis

import (
	"context"
	"errors"
	"testing"
	"time"

	"geopress/backend/internal/model"
)

func TestMemoryReportSnapshotsAreIdempotentArchivedAndImmutable(t *testing.T) {
	ctx := context.Background()
	now := time.Date(2026, 7, 17, 12, 0, 0, 0, time.UTC)
	store := NewMemoryStore(baseInput())
	definition, err := store.CreateDefinition(ctx, ReportDefinition{ID: "def-1", WorkspaceID: "w1", Name: "周报", Cadence: "weekly", Status: "active", Filters: map[string]any{}, Version: 1, CreatedAt: now, UpdatedAt: now})
	if err != nil {
		t.Fatal(err)
	}
	command := SnapshotCommand{WorkspaceID: "w1", DefinitionID: definition.ID, IdempotencyKey: "once", From: now.Add(-time.Hour), To: now, EvaluatedAt: now}
	first, replayed, err := store.GenerateSnapshot(ctx, command)
	if err != nil || replayed {
		t.Fatalf("first snapshot replayed=%v err=%v", replayed, err)
	}
	first.DefinitionSnapshot.Name = "mutated"
	first.AnalysisSnapshot.WorkspaceID = "other"
	second, replayed, err := store.GenerateSnapshot(ctx, command)
	if err != nil || !replayed {
		t.Fatalf("replay replayed=%v err=%v", replayed, err)
	}
	if second.DefinitionSnapshot.Name != "周报" || second.AnalysisSnapshot.WorkspaceID != "w1" {
		t.Fatalf("stored snapshot mutated: %#v", second)
	}
	changed := command
	changed.To = now.Add(-time.Minute)
	if _, _, err := store.GenerateSnapshot(ctx, changed); !errors.Is(err, ErrIdempotencyConflict) {
		t.Fatalf("changed replay error = %v", err)
	}
	archived, err := store.ArchiveDefinition(ctx, "w1", definition.ID, 1, now.Add(time.Minute))
	if err != nil || archived.Status != "archived" || archived.Version != 2 {
		t.Fatalf("archive = %#v, %v", archived, err)
	}
	if _, err := store.ArchiveDefinition(ctx, "w1", definition.ID, 1, now); !errors.Is(err, ErrVersionConflict) {
		t.Fatalf("stale archive error = %v", err)
	}
}

func TestMemoryStoreRejectsCrossWorkspaceAndUnknownDimensionFilters(t *testing.T) {
	now := time.Date(2026, 7, 17, 12, 0, 0, 0, time.UTC)
	input := baseInput()
	input.Assignments = []model.MediaAccountAssignment{{ID: "as-1", WorkspaceID: "w1", MediaAccountID: "a1", AccountGroup: "north", EffectiveFrom: now.Add(-time.Hour)}}
	store := NewMemoryStore(input)
	query := testQuery(now)
	query.MediaAccountID = "foreign"
	if _, err := store.Analyze(context.Background(), query); !errors.Is(err, ErrFilterNotFound) {
		t.Fatalf("foreign account error = %v", err)
	}
	query = testQuery(now)
	query.Group = "south"
	if _, err := store.Analyze(context.Background(), query); !errors.Is(err, ErrFilterNotFound) {
		t.Fatalf("unknown group error = %v", err)
	}
}
