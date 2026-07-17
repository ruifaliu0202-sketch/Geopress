package matrixintelligence

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"sort"
	"strings"
	"time"
)

type Service struct {
	store Store
	now   func() time.Time
}

func NewService(store Store) *Service {
	return &Service{store: store, now: func() time.Time { return time.Now().UTC() }}
}

func (s *Service) ListWatchlists(ctx context.Context, workspaceID string, filter WatchlistFilter) ([]Watchlist, error) {
	filter.Limit = boundedLimit(filter.Limit)
	if filter.WatchType != "" && !validWatchType(filter.WatchType) || filter.Status != "" && filter.Status != "active" && filter.Status != "paused" {
		return nil, ErrInvalidInput
	}
	return s.store.ListWatchlists(ctx, workspaceID, filter)
}

func (s *Service) CreateWatchlist(ctx context.Context, workspaceID, userID, name string, watchType WatchType) (Watchlist, error) {
	name = strings.TrimSpace(name)
	if workspaceID == "" || name == "" || len(name) > 120 || !validWatchType(watchType) {
		return Watchlist{}, ErrInvalidInput
	}
	now := s.now()
	return s.store.CreateWatchlist(ctx, Watchlist{ID: newID("miw"), WorkspaceID: workspaceID, Name: name, WatchType: watchType, Status: "active", CreatedByUserID: userID, CreatedAt: now, UpdatedAt: now})
}

func (s *Service) CreateTarget(ctx context.Context, workspaceID, watchlistID string, input Target) (Target, error) {
	watchlist, err := s.store.GetWatchlist(ctx, workspaceID, watchlistID)
	if err != nil {
		return Target{}, err
	}
	input.Label = strings.TrimSpace(input.Label)
	input.ExternalReference = normalizeExternalReference(input.ExternalReference)
	if input.TargetType == "" {
		input.TargetType = watchlist.WatchType
	}
	if input.TargetType != watchlist.WatchType || input.Label == "" || len(input.Label) > 160 || input.ExternalReference == "" || len(input.ExternalReference) > 240 {
		return Target{}, ErrInvalidInput
	}
	now := s.now()
	input.ID, input.WorkspaceID, input.WatchlistID = newID("mit"), workspaceID, watchlistID
	input.ExternalReferenceHash = hashString(input.ExternalReference)
	input.Status, input.CreatedAt, input.UpdatedAt = "active", now, now
	return s.store.CreateTarget(ctx, input)
}

func (s *Service) ListTargets(ctx context.Context, workspaceID string, filter TargetFilter) ([]Target, error) {
	filter.Limit = boundedLimit(filter.Limit)
	if filter.Status != "" && filter.Status != "active" && filter.Status != "paused" {
		return nil, ErrInvalidInput
	}
	return s.store.ListTargets(ctx, workspaceID, filter)
}

func (s *Service) Import(ctx context.Context, command ImportCommand) (ImportResult, error) {
	if _, err := s.store.GetWatchlist(ctx, command.WorkspaceID, command.WatchlistID); err != nil {
		return ImportResult{}, err
	}
	command.Source = strings.TrimSpace(command.Source)
	command.IdempotencyKey = strings.TrimSpace(command.IdempotencyKey)
	if command.Source == "" || len(command.Source) > 80 || command.IdempotencyKey == "" || len(command.IdempotencyKey) > 180 || !validCaptureMethod(command.CaptureMethod) || len(command.Observations) == 0 || len(command.Observations) > MaxLimit {
		return ImportResult{}, ErrInvalidInput
	}
	now := s.now()
	requestHash, err := canonicalHash(command)
	if err != nil {
		return ImportResult{}, ErrInvalidInput
	}
	run := CollectionRun{ID: newID("mir"), WorkspaceID: command.WorkspaceID, WatchlistID: command.WatchlistID, Source: command.Source, CaptureMethod: command.CaptureMethod,
		Status: "succeeded", IdempotencyKey: command.IdempotencyKey, RequestHash: requestHash, ObservationCount: len(command.Observations),
		ResultSummary: map[string]any{"accepted": len(command.Observations)}, RequestedByUserID: command.RequestedByUserID, StartedAt: now, FinishedAt: now, CreatedAt: now}
	observations := make([]Observation, 0, len(command.Observations))
	for _, input := range command.Observations {
		target, targetErr := s.store.GetTarget(ctx, command.WorkspaceID, input.TargetID)
		if targetErr != nil || target.WatchlistID != command.WatchlistID {
			return ImportResult{}, ErrNotFound
		}
		if input.PlatformID == "" {
			input.PlatformID = target.PlatformID
		}
		if target.PlatformID != "" && input.PlatformID != target.PlatformID {
			return ImportResult{}, ErrInvalidInput
		}
		item, validationErr := normalizeObservation(command, run, input, now)
		if validationErr != nil {
			return ImportResult{}, validationErr
		}
		observations = append(observations, item)
	}
	result, err := s.store.Import(ctx, run, observations)
	if err != nil {
		return ImportResult{}, err
	}
	evaluatedAt := s.now()
	for index := range result.Observations {
		result.Observations[index].Freshness = freshness(result.Observations[index].ObservedAt, evaluatedAt)
		result.Observations[index].FreshnessEvaluatedAt = evaluatedAt
	}
	return result, nil
}

func (s *Service) ListObservations(ctx context.Context, workspaceID string, filter ObservationFilter) ([]Observation, error) {
	filter.Limit = boundedLimit(filter.Limit)
	if filter.From != nil && filter.To != nil && filter.To.Before(*filter.From) {
		return nil, ErrInvalidInput
	}
	items, err := s.store.ListObservations(ctx, workspaceID, filter)
	evaluatedAt := s.now()
	// 观察事实保持不可变，新鲜度按每次读取时点重新计算，避免历史快照永久显示为 fresh。
	for index := range items {
		items[index].Freshness = freshness(items[index].ObservedAt, evaluatedAt)
		items[index].FreshnessEvaluatedAt = evaluatedAt
	}
	return items, err
}

func (s *Service) ListRuns(ctx context.Context, workspaceID string, filter RunFilter) ([]CollectionRun, error) {
	filter.Limit = boundedLimit(filter.Limit)
	if filter.Status != "" && filter.Status != "succeeded" && filter.Status != "partial" && filter.Status != "failed" {
		return nil, ErrInvalidInput
	}
	return s.store.ListRuns(ctx, workspaceID, filter)
}

func (s *Service) Compare(ctx context.Context, workspaceID, userID, leftID, rightID string) (Insight, error) {
	left, err := s.store.GetObservation(ctx, workspaceID, leftID)
	if err != nil {
		return Insight{}, err
	}
	right, err := s.store.GetObservation(ctx, workspaceID, rightID)
	if err != nil {
		return Insight{}, err
	}
	evaluatedAt := s.now()
	left.Freshness, right.Freshness = freshness(left.ObservedAt, evaluatedAt), freshness(right.ObservedAt, evaluatedAt)
	leftWatchlist, leftWatchlistErr := s.store.GetWatchlist(ctx, workspaceID, left.WatchlistID)
	rightWatchlist, rightWatchlistErr := s.store.GetWatchlist(ctx, workspaceID, right.WatchlistID)
	if leftWatchlistErr != nil || rightWatchlistErr != nil {
		return Insight{}, ErrNotFound
	}
	reasons := comparisonReasons(left, right)
	if left.WatchlistID != right.WatchlistID {
		reasons = append(reasons, "watchlist_context_mismatch")
	}
	if leftWatchlist.WatchType != rightWatchlist.WatchType {
		reasons = append(reasons, "watch_type_mismatch")
	}
	reasons = sortedUnique(reasons)
	// 指纹包含新鲜度状态；证据从 fresh 变 stale 后会形成新的历史洞察，而不是覆盖旧结论。
	comparisonFingerprint := hashString(strings.Join([]string{left.ID, right.ID, left.Freshness, right.Freshness, left.Confidence, right.Confidence, strings.Join(reasons, ",")}, "\x00"))
	eligible := len(reasons) == 0
	var score *float64
	if eligible {
		if right.MetricValue == 0 {
			reasons = append(reasons, "zero_comparison_baseline")
			eligible = false
		} else {
			value := (left.MetricValue - right.MetricValue) / math.Abs(right.MetricValue)
			score = &value
		}
	}
	insightType := leftWatchlist.WatchType
	now := evaluatedAt
	insight := Insight{ID: newID("mii"), WorkspaceID: workspaceID, InsightType: insightType, LeftObservationID: left.ID, RightObservationID: right.ID,
		ComparisonEligible: eligible, ComparisonScore: score, ComparisonFingerprint: comparisonFingerprint, ComparisonReasons: reasons, Title: "外部观察对比", EvidenceIDs: []string{left.ID, right.ID},
		CreatedByUserID: userID, EvaluatedAt: now, CreatedAt: now}
	if eligible {
		insight.Summary = fmt.Sprintf("%s 相对对照变化 %.2f%%", left.MetricKey, *score*100)
	} else {
		insight.Summary = "证据口径不兼容，已保留结构化原因且未生成比较分数"
	}
	insight.HandoffReference = InsightReference{InsightID: insight.ID}
	return s.store.CreateInsight(ctx, insight)
}

func (s *Service) ListInsights(ctx context.Context, workspaceID string, filter InsightFilter) ([]Insight, error) {
	filter.Limit = boundedLimit(filter.Limit)
	if filter.InsightType != "" && !validWatchType(filter.InsightType) {
		return nil, ErrInvalidInput
	}
	items, err := s.store.ListInsights(ctx, workspaceID, filter)
	for index := range items {
		items[index].HandoffReference = InsightReference{InsightID: items[index].ID}
	}
	return items, err
}

func comparisonReasons(left, right Observation) []string {
	reasons := make([]string, 0)
	if left.PlatformID != right.PlatformID {
		reasons = append(reasons, "platform_mismatch")
	}
	if left.ID == right.ID {
		reasons = append(reasons, "same_observation")
	}
	if left.MetricKey != right.MetricKey {
		reasons = append(reasons, "metric_mismatch")
	}
	if left.MetricUnit != right.MetricUnit {
		reasons = append(reasons, "unit_mismatch")
	}
	if !left.WindowFrom.Equal(right.WindowFrom) || !left.WindowTo.Equal(right.WindowTo) {
		reasons = append(reasons, "time_window_mismatch")
	}
	if left.AggregationSemantics != right.AggregationSemantics {
		reasons = append(reasons, "aggregation_semantics_mismatch")
	}
	if left.EngagementRateBasis != right.EngagementRateBasis {
		reasons = append(reasons, "engagement_rate_basis_mismatch")
	}
	if isRateObservation(left) && (left.EngagementRateBasis == "" || right.EngagementRateBasis == "") {
		reasons = append(reasons, "engagement_rate_basis_missing")
	}
	if left.Freshness != "fresh" || right.Freshness != "fresh" {
		reasons = append(reasons, "evidence_not_fresh")
	}
	if left.Confidence == "low" || right.Confidence == "low" {
		reasons = append(reasons, "confidence_too_low")
	}
	return reasons
}

func isRateObservation(item Observation) bool {
	metric, unit := strings.ToLower(item.MetricKey), strings.ToLower(item.MetricUnit)
	return strings.Contains(metric, "rate") || strings.Contains(metric, "率") || unit == "percent" || unit == "percentage" || unit == "%" || unit == "ratio"
}

func normalizeObservation(command ImportCommand, run CollectionRun, input ObservationInput, now time.Time) (Observation, error) {
	input.TargetID, input.PlatformID = strings.TrimSpace(input.TargetID), strings.TrimSpace(input.PlatformID)
	input.MetricKey, input.MetricUnit = strings.ToLower(strings.TrimSpace(input.MetricKey)), strings.ToLower(strings.TrimSpace(input.MetricUnit))
	input.EngagementRateBasis, input.DedupeKey = strings.ToLower(strings.TrimSpace(input.EngagementRateBasis)), strings.TrimSpace(input.DedupeKey)
	if input.TargetID == "" || input.MetricKey == "" || len(input.MetricKey) > 80 || input.MetricUnit == "" || len(input.MetricUnit) > 40 || math.IsNaN(input.MetricValue) || math.IsInf(input.MetricValue, 0) ||
		!validAggregation(input.AggregationSemantics) || !validConfidence(input.Confidence) || input.WindowFrom.IsZero() || input.WindowTo.Before(input.WindowFrom) || input.WindowTo.Sub(input.WindowFrom) > 365*24*time.Hour || input.ObservedAt.IsZero() || input.ObservedAt.After(now.Add(5*time.Minute)) || input.WindowTo.After(input.ObservedAt.Add(5*time.Minute)) || input.DedupeKey == "" || len(input.DedupeKey) > 180 {
		return Observation{}, ErrInvalidInput
	}
	evidence, err := sanitizeEvidence(input.Evidence)
	if err != nil {
		return Observation{}, err
	}
	return Observation{ID: newID("mio"), WorkspaceID: command.WorkspaceID, WatchlistID: command.WatchlistID, TargetID: input.TargetID, CollectionRunID: run.ID,
		Source: command.Source, CaptureMethod: command.CaptureMethod, PlatformID: input.PlatformID, MetricKey: input.MetricKey, MetricUnit: input.MetricUnit,
		MetricValue: input.MetricValue, AggregationSemantics: input.AggregationSemantics, EngagementRateBasis: input.EngagementRateBasis,
		WindowFrom: input.WindowFrom.UTC(), WindowTo: input.WindowTo.UTC(), ObservedAt: input.ObservedAt.UTC(), CapturedAt: now,
		Freshness: freshness(input.ObservedAt, now), FreshnessEvaluatedAt: now, Confidence: input.Confidence, Evidence: evidence, DedupeKey: input.DedupeKey, CreatedAt: now}, nil
}

func sanitizeEvidence(input map[string]any) (map[string]any, error) {
	allowed := map[string]bool{"title": true, "excerpt": true, "sourceUrlHash": true, "sourceRecordId": true, "collectorVersion": true}
	result := map[string]any{}
	for key, raw := range input {
		if !allowed[key] {
			continue
		}
		value, ok := raw.(string)
		if !ok {
			return nil, ErrInvalidInput
		}
		value = strings.TrimSpace(value)
		if key == "sourceUrlHash" && (len(value) != 64 || !isLowerHex(value)) {
			return nil, ErrInvalidInput
		}
		runes := []rune(value)
		if len(runes) > 500 {
			value = string(runes[:500])
		}
		result[key] = value
	}
	return result, nil
}

func normalizeExternalReference(value string) string {
	value = strings.TrimSpace(value)
	lower := strings.ToLower(value)
	if !strings.HasPrefix(lower, "http://") && !strings.HasPrefix(lower, "https://") {
		return value
	}
	parsed, err := url.Parse(value)
	if err != nil || !parsed.IsAbs() {
		return ""
	}
	parsed.User, parsed.RawQuery, parsed.Fragment = nil, "", ""
	return parsed.String()
}

func isLowerHex(value string) bool {
	for _, char := range value {
		if char < '0' || char > '9' {
			if char < 'a' || char > 'f' {
				return false
			}
		}
	}
	return true
}

func freshness(observedAt, now time.Time) string {
	age := now.Sub(observedAt)
	if age <= 7*24*time.Hour {
		return "fresh"
	}
	if age <= 30*24*time.Hour {
		return "stale"
	}
	return "expired"
}

func validWatchType(value WatchType) bool {
	return value == WatchHotspot || value == WatchCompetitorAccount || value == WatchCompetitorContent || value == WatchIndustryBenchmark
}
func validCaptureMethod(value string) bool {
	return value == "manual_import" || value == "partner_api" || value == "public_feed"
}
func validAggregation(value string) bool {
	return value == "point_in_time" || value == "interval" || value == "cumulative"
}
func validConfidence(value string) bool {
	return value == "high" || value == "medium" || value == "low"
}
func boundedLimit(value int) int {
	if value <= 0 {
		return DefaultLimit
	}
	if value > MaxLimit {
		return MaxLimit
	}
	return value
}
func hashString(value string) string {
	sum := sha256.Sum256([]byte(value))
	return hex.EncodeToString(sum[:])
}
func canonicalHash(value any) (string, error) {
	raw, err := json.Marshal(value)
	if err != nil {
		return "", err
	}
	return hashString(string(raw)), nil
}
func newID(prefix string) string {
	raw := make([]byte, 10)
	_, _ = rand.Read(raw)
	return prefix + "_" + hex.EncodeToString(raw)
}

func sortedUnique(values []string) []string {
	sort.Strings(values)
	result := values[:0]
	for _, value := range values {
		if len(result) == 0 || result[len(result)-1] != value {
			result = append(result, value)
		}
	}
	return result
}
