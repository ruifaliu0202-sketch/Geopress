package matrixanalysis

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"geopress/backend/internal/mediametrics"
	"geopress/backend/internal/model"
)

type followerFact struct {
	account          Account
	assignment       model.MediaAccountAssignment
	startAssignment  model.MediaAccountAssignment
	start            *float64
	end              *float64
	delta            *float64
	reason           string
	assignmentReason string
	freshness        string
	startFreshness   string
	evidence         []string
	startEvidence    string
	endEvidence      string
}

type contentFact struct {
	account    Account
	assignment model.MediaAccountAssignment
	metric     model.NormalizedContentMetrics
	evidenceID string
	freshness  string
}

type accumulator struct {
	key, label       string
	accounts         map[string]struct{}
	publications     int
	followerStart    float64
	followerEnd      float64
	followerDelta    float64
	followerSamples  int
	followerStarts   int
	followerEnds     int
	metrics          map[string]*metricSum
	metricModes      map[string]string
	invalidMetrics   map[string]struct{}
	rates            map[string]*metricSum
	unifiedNumerator float64
	unifiedView      float64
	unifiedSamples   int
	unifiedMode      string
	unifiedInvalid   bool
	freshViewSamples int
	coverage         Coverage
	reasons          map[string]struct{}
}

type metricSum struct {
	value float64
	count int
}

func Build(input Input, query Query) Result {
	result := Result{WorkspaceID: query.WorkspaceID, From: query.From, To: query.To, EvaluatedAt: query.EvaluatedAt,
		SchemaVersion: SchemaVersion, DimensionBasis: "assignment_at_metric_time", EvidenceIDs: []string{}}
	accounts := map[string]Account{}
	for _, account := range input.Accounts {
		if account.WorkspaceID != query.WorkspaceID || query.PlatformID != "" && account.PlatformID != query.PlatformID || query.MediaAccountID != "" && account.ID != query.MediaAccountID {
			continue
		}
		accounts[account.ID] = account
	}
	followers := buildFollowerFacts(input, accounts, query)
	contents := buildContentFacts(input, accounts, query)
	result.ExcludedEvidence = excludedEvidence(input, accounts, query, contents)
	dimensions := []struct {
		name     string
		temporal bool
		key      func(Account, model.MediaAccountAssignment) (string, string)
	}{
		{"summary", false, func(Account, model.MediaAccountAssignment) (string, string) { return "summary", "全部账号" }},
		{"platform", false, func(a Account, _ model.MediaAccountAssignment) (string, string) {
			return a.PlatformID, fallback(a.PlatformName, a.PlatformID)
		}},
		{"account", false, func(a Account, _ model.MediaAccountAssignment) (string, string) { return a.ID, fallback(a.Name, a.ID) }},
		{"group", true, func(_ Account, a model.MediaAccountAssignment) (string, string) {
			return fallback(a.AccountGroup, "ungrouped"), fallback(a.AccountGroup, "未分组")
		}},
		{"role", true, func(_ Account, a model.MediaAccountAssignment) (string, string) {
			return fallback(a.OperatingRole, "unassigned"), fallback(a.OperatingRole, "未设置角色")
		}},
		{"region", true, func(_ Account, a model.MediaAccountAssignment) (string, string) {
			return fallback(a.Region, "unassigned"), fallback(a.Region, "未设置区域")
		}},
		{"owner", true, func(_ Account, a model.MediaAccountAssignment) (string, string) {
			return fallback(a.ResponsibleUserID, "unassigned"), fallback(a.ResponsibleUserName, fallback(a.ResponsibleUserID, "未分配负责人"))
		}},
	}
	outputs := map[string][]Aggregate{}
	for _, dimension := range dimensions {
		groups := map[string]*accumulator{}
		for _, fact := range followers {
			addFollowerDimension(groups, dimension.temporal, dimension.key, query, fact)
			result.EvidenceIDs = appendEvidence(result.EvidenceIDs, fact.evidence...)
		}
		for _, fact := range contents {
			if !matchesAssignmentFilter(query, fact.assignment) {
				continue
			}
			key, label := dimension.key(fact.account, fact.assignment)
			addContent(group(groups, key, label), fact)
			result.EvidenceIDs = appendEvidence(result.EvidenceIDs, fact.evidenceID)
		}
		outputs[dimension.name] = finalizeGroups(groups, dimension.name == "platform")
	}
	if len(outputs["summary"]) > 0 {
		result.Summary = outputs["summary"][0]
	} else {
		result.Summary = emptyAggregate("summary", "全部账号")
	}
	result.ByPlatform, result.ByAccount, result.ByGroup = outputs["platform"], outputs["account"], outputs["group"]
	result.ByRole, result.ByRegion, result.ByOwner = outputs["role"], outputs["region"], outputs["owner"]
	sort.Strings(result.EvidenceIDs)
	return result
}

func buildFollowerFacts(input Input, accounts map[string]Account, query Query) []followerFact {
	byAccount := map[string][]model.MediaAccountMetricSnapshot{}
	for _, item := range input.Snapshots {
		if _, ok := accounts[item.MediaAccountID]; !ok || item.WorkspaceID != query.WorkspaceID || item.CapturedAt.Before(query.From) || item.CapturedAt.After(query.To) {
			continue
		}
		metric := mediametrics.NormalizeAccountSnapshot(item).FollowerCount
		if metric.Value == nil || metric.Status != mediametrics.StatusObserved || metric.AggregationMode != mediametrics.AggregationPoint {
			continue
		}
		byAccount[item.MediaAccountID] = append(byAccount[item.MediaAccountID], item)
	}
	facts := make([]followerFact, 0, len(accounts))
	for id, account := range accounts {
		items := byAccount[id]
		sort.Slice(items, func(i, j int) bool { return items[i].CapturedAt.Before(items[j].CapturedAt) })
		fact := followerFact{account: account, freshness: "missing", assignment: assignmentAt(input.Assignments, query.WorkspaceID, id, query.To)}
		fact.startAssignment = fact.assignment
		if len(items) > 0 {
			last := items[len(items)-1]
			end := *mediametrics.NormalizeAccountSnapshot(last).FollowerCount.Value
			fact.end, fact.freshness, fact.evidence = &end, freshness(last.CapturedAt, query.EvaluatedAt), []string{last.ID}
			fact.endEvidence = last.ID
			fact.assignment = assignmentAt(input.Assignments, query.WorkspaceID, id, last.CapturedAt)
		}
		if len(items) >= 2 {
			first, last := items[0], items[len(items)-1]
			startMetric, endMetric := mediametrics.NormalizeAccountSnapshot(first).FollowerCount, mediametrics.NormalizeAccountSnapshot(last).FollowerCount
			start, end := *startMetric.Value, *endMetric.Value
			fact.start, fact.end = &start, &end
			fact.startFreshness = freshness(first.CapturedAt, query.EvaluatedAt)
			fact.startEvidence, fact.endEvidence = first.ID, last.ID
			fact.startAssignment = assignmentAt(input.Assignments, query.WorkspaceID, id, first.CapturedAt)
			fact.evidence = appendEvidence(fact.evidence, first.ID, last.ID)
			switch {
			case resetDetected(first.RawMetrics) || resetDetected(last.RawMetrics):
				fact.reason = "follower_counter_reset"
			case startMetric.SourceKey != endMetric.SourceKey || startMetric.AggregationMode != endMetric.AggregationMode:
				fact.reason = "follower_endpoints_incompatible"
			default:
				delta := end - start
				fact.delta = &delta
			}
		} else if len(items) == 1 {
			fact.reason = "insufficient_follower_endpoints"
		} else {
			fact.reason = "follower_metric_missing"
		}
		facts = append(facts, fact)
	}
	sort.Slice(facts, func(i, j int) bool { return facts[i].account.ID < facts[j].account.ID })
	return facts
}

func buildContentFacts(input Input, accounts map[string]Account, query Query) []contentFact {
	latest := map[string]model.ContentMetric{}
	for _, item := range input.Content {
		if _, ok := accounts[item.MediaAccountID]; !ok || item.WorkspaceID != query.WorkspaceID || item.CapturedAt.Before(query.From) || item.CapturedAt.After(query.To) {
			continue
		}
		identity := publicationIdentity(item)
		current, found := latest[identity]
		if !found || item.CapturedAt.After(current.CapturedAt) || item.CapturedAt.Equal(current.CapturedAt) && item.ID > current.ID {
			latest[identity] = item
		}
	}
	identities := make([]string, 0, len(latest))
	for identity := range latest {
		identities = append(identities, identity)
	}
	sort.Strings(identities)
	facts := make([]contentFact, 0, len(latest))
	for _, identity := range identities {
		item := latest[identity]
		facts = append(facts, contentFact{account: accounts[item.MediaAccountID], assignment: assignmentAt(input.Assignments, query.WorkspaceID, item.MediaAccountID, item.CapturedAt), metric: mediametrics.NormalizeContentMetric(item), evidenceID: item.ID, freshness: freshness(item.CapturedAt, query.EvaluatedAt)})
	}
	return facts
}

func excludedEvidence(input Input, accounts map[string]Account, query Query, facts []contentFact) []ExcludedEvidence {
	items := []ExcludedEvidence{}
	observations := map[string][]ExcludedEvidence{}
	modes := map[string]map[string]struct{}{}
	for _, fact := range facts {
		metrics := []struct {
			name   string
			metric model.NormalizedMetricValue
		}{
			{"impressionCount", fact.metric.ImpressionCount}, {"viewCount", fact.metric.ViewCount},
			{"likeCount", fact.metric.LikeCount}, {"commentCount", fact.metric.CommentCount},
			{"shareCount", fact.metric.ShareCount}, {"favoriteCount", fact.metric.FavoriteCount},
			{"clickCount", fact.metric.ClickCount},
		}
		for _, candidate := range metrics {
			metric := candidate.metric
			if metric.Value == nil || metric.Status != mediametrics.StatusObserved {
				continue
			}
			evidence := normalizedEvidence(fact, candidate.name, metric, "")
			observations[candidate.name] = append(observations[candidate.name], evidence)
			if modes[candidate.name] == nil {
				modes[candidate.name] = map[string]struct{}{}
			}
			modes[candidate.name][metric.AggregationMode] = struct{}{}
			if metric.AggregationMode != mediametrics.AggregationLifetime {
				evidence.Reason = "non_comparable_interval"
				if metric.AggregationMode == "" || metric.AggregationMode == mediametrics.AggregationUnknown {
					evidence.Reason = "aggregation_unknown"
				}
				items = append(items, evidence)
			}
		}
		rate := fact.metric.EngagementRate
		if rate.Value != nil && rate.Status == mediametrics.StatusObserved && (!normalizedRateBasis(rate.Basis) || rate.AggregationMode != mediametrics.AggregationLifetime) {
			reason := "non_comparable_interval"
			if rate.Basis == "" || rate.Basis == "unknown" {
				reason = "rate_basis_unknown"
			} else if !normalizedRateBasis(rate.Basis) {
				reason = "platform_reported_basis_not_normalized"
			}
			items = append(items, normalizedEvidence(fact, "engagementRate", rate, reason))
		}
	}
	for metric, seenModes := range modes {
		if len(seenModes) < 2 {
			continue
		}
		for _, evidence := range observations[metric] {
			evidence.Reason = "mixed_aggregation_modes"
			items = append(items, evidence)
		}
	}
	for _, snapshot := range input.Snapshots {
		account, ok := accounts[snapshot.MediaAccountID]
		if !ok || snapshot.WorkspaceID != query.WorkspaceID || snapshot.CapturedAt.Before(query.From) || snapshot.CapturedAt.After(query.To) {
			continue
		}
		metric := mediametrics.NormalizeAccountSnapshot(snapshot).FollowerCount
		if metric.Value == nil || metric.Status != mediametrics.StatusObserved || metric.AggregationMode == mediametrics.AggregationPoint {
			continue
		}
		items = append(items, ExcludedEvidence{EvidenceID: snapshot.ID, PlatformID: account.PlatformID, MediaAccountID: account.ID,
			Metric: "followerCount", ObservedValue: metric.Value, SourceKey: safeEvidenceString(metric.SourceKey),
			AggregationMode: metric.AggregationMode, Reason: "follower_not_point_in_time"})
	}
	sort.Slice(items, func(i, j int) bool {
		left := items[i].EvidenceID + "\x00" + items[i].Metric + "\x00" + items[i].Reason
		right := items[j].EvidenceID + "\x00" + items[j].Metric + "\x00" + items[j].Reason
		return left < right
	})
	result := make([]ExcludedEvidence, 0, min(len(items), 100))
	seen := map[string]struct{}{}
	for _, item := range items {
		key := item.EvidenceID + "\x00" + item.Metric + "\x00" + item.Reason
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		result = append(result, item)
		if len(result) == 100 {
			break
		}
	}
	return result
}

func normalizedEvidence(fact contentFact, name string, metric model.NormalizedMetricValue, reason string) ExcludedEvidence {
	return ExcludedEvidence{EvidenceID: fact.evidenceID, PlatformID: fact.account.PlatformID, MediaAccountID: fact.account.ID,
		Metric: name, ObservedValue: metric.Value, SourceKey: safeEvidenceString(metric.SourceKey),
		AggregationMode: safeEvidenceString(metric.AggregationMode), Basis: safeEvidenceString(metric.Basis), Reason: reason}
}

func safeEvidenceString(value string) string {
	value = strings.TrimSpace(value)
	if len(value) > 96 {
		return value[:96]
	}
	return value
}

func normalizedRateBasis(value string) bool { return value == "view" || value == "impression" }

func group(groups map[string]*accumulator, key, label string) *accumulator {
	if item, ok := groups[key]; ok {
		return item
	}
	item := &accumulator{key: key, label: label, accounts: map[string]struct{}{}, metrics: map[string]*metricSum{}, metricModes: map[string]string{}, invalidMetrics: map[string]struct{}{}, rates: map[string]*metricSum{}, reasons: map[string]struct{}{}}
	groups[key] = item
	return item
}

func addFollowerDimension(
	groups map[string]*accumulator,
	temporal bool,
	keyFor func(Account, model.MediaAccountAssignment) (string, string),
	query Query,
	fact followerFact,
) {
	startKey, startLabel := keyFor(fact.account, fact.startAssignment)
	endKey, endLabel := keyFor(fact.account, fact.assignment)
	startMatches := fact.start != nil && matchesAssignmentFilter(query, fact.startAssignment)
	endMatches := matchesAssignmentFilter(query, fact.assignment)
	paired := startMatches && endMatches && (!temporal || startKey == endKey)
	if fact.start == nil {
		if endMatches {
			addFollower(group(groups, endKey, endLabel), fact)
		}
		return
	}
	if paired {
		addFollower(group(groups, endKey, endLabel), fact)
		return
	}
	if startMatches {
		startFact := fact
		startFact.assignment = fact.startAssignment
		startFact.end, startFact.delta = nil, nil
		startFact.freshness = fact.startFreshness
		startFact.evidence = []string{fact.startEvidence}
		startFact.assignmentReason = "follower_assignment_changed"
		addFollower(group(groups, startKey, startLabel), startFact)
	}
	if endMatches {
		endFact := fact
		endFact.start, endFact.delta = nil, nil
		endFact.evidence = []string{fact.endEvidence}
		endFact.assignmentReason = "follower_assignment_changed"
		addFollower(group(groups, endKey, endLabel), endFact)
	}
}

func addFollower(item *accumulator, fact followerFact) {
	item.accounts[fact.account.ID] = struct{}{}
	switch fact.freshness {
	case "fresh":
		item.coverage.Fresh++
	case "stale":
		item.coverage.Stale++
	case "expired":
		item.coverage.Expired++
	default:
		item.coverage.Missing++
	}
	item.coverage.SampleCount++
	if fact.start != nil {
		item.followerStart += *fact.start
		item.followerStarts++
	}
	if fact.end != nil {
		item.followerEnd += *fact.end
		item.followerEnds++
	}
	if fact.delta != nil {
		item.followerDelta += *fact.delta
		item.followerSamples++
	}
	if fact.reason != "" {
		item.reasons[fact.reason] = struct{}{}
	}
	if fact.assignmentReason != "" {
		item.reasons[fact.assignmentReason] = struct{}{}
	}
}

func addContent(item *accumulator, fact contentFact) {
	item.accounts[fact.account.ID] = struct{}{}
	item.publications++
	item.coverage.SampleCount++
	switch fact.freshness {
	case "fresh":
		item.coverage.Fresh++
	case "stale":
		item.coverage.Stale++
	case "expired":
		item.coverage.Expired++
	default:
		item.coverage.Missing++
	}
	metrics := map[string]model.NormalizedMetricValue{"impression": fact.metric.ImpressionCount, "view": fact.metric.ViewCount, "like": fact.metric.LikeCount, "comment": fact.metric.CommentCount, "share": fact.metric.ShareCount, "favorite": fact.metric.FavoriteCount, "click": fact.metric.ClickCount}
	for key, metric := range metrics {
		if metric.Value == nil || metric.Status != mediametrics.StatusObserved {
			continue
		}
		mode := metric.AggregationMode
		if mode != mediametrics.AggregationLifetime {
			item.reasons["non_comparable_"+key+"_aggregation"] = struct{}{}
			item.invalidMetrics[key] = struct{}{}
			delete(item.metrics, key)
			continue
		}
		if existing := item.metricModes[key]; existing != "" && existing != mode {
			item.reasons["mixed_"+key+"_aggregation"] = struct{}{}
			item.invalidMetrics[key] = struct{}{}
			delete(item.metrics, key)
			continue
		}
		if _, invalid := item.invalidMetrics[key]; invalid {
			continue
		}
		item.metricModes[key] = mode
		if item.metrics[key] == nil {
			item.metrics[key] = &metricSum{}
		}
		item.metrics[key].value += *metric.Value
		item.metrics[key].count++
		if key == "view" && fact.freshness == "fresh" {
			item.freshViewSamples++
		}
	}
	rate := fact.metric.EngagementRate
	if rate.Value != nil && rate.Status == mediametrics.StatusObserved && rate.AggregationMode == mediametrics.AggregationLifetime && normalizedRateBasis(rate.Basis) {
		if item.rates[rate.Basis] == nil {
			item.rates[rate.Basis] = &metricSum{}
		}
		item.rates[rate.Basis].value += *rate.Value
		item.rates[rate.Basis].count++
	}
	interactions := []model.NormalizedMetricValue{fact.metric.LikeCount, fact.metric.CommentCount, fact.metric.ShareCount, fact.metric.FavoriteCount, fact.metric.ClickCount}
	complete, numerator := fact.metric.ViewCount.Value != nil && fact.metric.ViewCount.Status == mediametrics.StatusObserved && fact.metric.ViewCount.AggregationMode == mediametrics.AggregationLifetime && *fact.metric.ViewCount.Value > 0, 0.0
	sharedMode := fact.metric.ViewCount.AggregationMode
	for _, metric := range interactions {
		if metric.Value == nil || metric.Status != mediametrics.StatusObserved || metric.AggregationMode != mediametrics.AggregationLifetime || metric.AggregationMode != sharedMode {
			complete = false
			break
		}
		numerator += *metric.Value
	}
	if complete {
		if item.unifiedMode != "" && item.unifiedMode != sharedMode {
			item.unifiedInvalid = true
			item.reasons["mixed_unified_engagement_aggregation"] = struct{}{}
		}
		item.unifiedMode = sharedMode
		if !item.unifiedInvalid {
			item.unifiedNumerator += numerator
			item.unifiedView += *fact.metric.ViewCount.Value
			item.unifiedSamples++
		}
	}
}

func finalizeGroups(groups map[string]*accumulator, platform bool) []Aggregate {
	items := make([]Aggregate, 0, len(groups))
	for _, item := range groups {
		items = append(items, finalize(item, platform))
	}
	sort.Slice(items, func(i, j int) bool {
		left, right := rankValue(items[i]), rankValue(items[j])
		if left == right {
			return items[i].Key < items[j].Key
		}
		return left > right
	})
	rank := 0
	for index := range items {
		if items[index].RankingEligible {
			rank++
			items[index].Rank = rank
		}
	}
	return items
}

func finalize(item *accumulator, platform bool) Aggregate {
	result := emptyAggregate(item.key, item.label)
	result.AccountCount, result.PublicationCount, result.Coverage = len(item.accounts), item.publications, item.coverage
	result.FollowerAggregation = "per_account_endpoint"
	if platform {
		result.FollowerAggregation = "account_sum"
	}
	if item.followerStarts > 0 {
		result.FollowerStart = floatPtr(item.followerStart)
	}
	if item.followerEnds > 0 {
		result.FollowerEnd = floatPtr(item.followerEnd)
	}
	if item.followerSamples > 0 {
		result.FollowerDelta = floatPtr(item.followerDelta)
		result.FollowerSampleCount = item.followerSamples
	}
	result.ImpressionCount, result.ViewCount = metricPtr(item.metrics["impression"]), metricPtr(item.metrics["view"])
	result.LikeCount, result.CommentCount = metricPtr(item.metrics["like"]), metricPtr(item.metrics["comment"])
	result.ShareCount, result.FavoriteCount, result.ClickCount = metricPtr(item.metrics["share"]), metricPtr(item.metrics["favorite"]), metricPtr(item.metrics["click"])
	for basis, rate := range item.rates {
		value := rate.value / float64(rate.count)
		result.EngagementRates = append(result.EngagementRates, RateAggregate{Basis: basis, Value: &value, SampleCount: rate.count})
	}
	sort.Slice(result.EngagementRates, func(i, j int) bool { return result.EngagementRates[i].Basis < result.EngagementRates[j].Basis })
	if item.unifiedSamples > 0 && item.unifiedView > 0 {
		result.UnifiedEngagementRate = floatPtr(item.unifiedNumerator / item.unifiedView)
	}
	for reason := range item.reasons {
		result.ComparisonReasons = append(result.ComparisonReasons, reason)
	}
	sort.Strings(result.ComparisonReasons)
	comparable := item.followerSamples + observedCount(item.metrics["view"])
	result.ComparisonEligible = comparable > 0
	if !result.ComparisonEligible {
		result.ComparisonReasons = append(result.ComparisonReasons, "no_comparable_observed_sample")
	}
	if result.ComparisonEligible && result.ViewCount == nil {
		result.ComparisonReasons = append(result.ComparisonReasons, "ranking_view_metric_missing")
	}
	result.RankingEligible = result.ComparisonEligible && result.ViewCount != nil && item.freshViewSamples >= 2 && observedCount(item.metrics["view"]) >= 2
	if result.ViewCount == nil {
		result.RankingReasons = append(result.RankingReasons, "ranking_view_metric_missing")
	} else if item.freshViewSamples < 2 || observedCount(item.metrics["view"]) < 2 {
		result.RankingReasons = append(result.RankingReasons, "ranking_requires_two_fresh_view_samples")
	}
	switch {
	case comparable >= 5 && item.coverage.Expired == 0 && item.coverage.Missing == 0:
		result.Confidence = "high"
	case comparable >= 2:
		result.Confidence = "medium"
	case comparable == 1:
		result.Confidence = "low"
	default:
		result.Confidence = "insufficient"
	}
	sort.Strings(result.ComparisonReasons)
	sort.Strings(result.RankingReasons)
	return result
}

func emptyAggregate(key, label string) Aggregate {
	return Aggregate{Key: key, Label: label, EngagementRates: []RateAggregate{}, ComparisonReasons: []string{}, FollowerAggregation: "per_account_endpoint"}
}
func metricPtr(metric *metricSum) *float64 {
	if metric == nil || metric.count == 0 {
		return nil
	}
	return floatPtr(metric.value)
}
func observedCount(metric *metricSum) int {
	if metric == nil {
		return 0
	}
	return metric.count
}
func rankValue(item Aggregate) float64 {
	if !item.RankingEligible || item.ViewCount == nil {
		return -1
	}
	return *item.ViewCount
}
func floatPtr(value float64) *float64 { return &value }

func assignmentAt(items []model.MediaAccountAssignment, workspaceID, accountID string, at time.Time) model.MediaAccountAssignment {
	var best model.MediaAccountAssignment
	for _, item := range items {
		if item.WorkspaceID != workspaceID || item.MediaAccountID != accountID || item.EffectiveFrom.After(at) || item.EffectiveTo != nil && !item.EffectiveTo.After(at) {
			continue
		}
		if best.ID == "" || item.EffectiveFrom.After(best.EffectiveFrom) {
			best = item
		}
	}
	return best
}

func matchesAssignmentFilter(query Query, item model.MediaAccountAssignment) bool {
	return (query.Group == "" || item.AccountGroup == query.Group) && (query.Role == "" || item.OperatingRole == query.Role) &&
		(query.Region == "" || item.Region == query.Region) && (query.OwnerID == "" || item.ResponsibleUserID == query.OwnerID)
}

func publicationIdentity(item model.ContentMetric) string {
	if strings.TrimSpace(item.PublishJobID) != "" {
		return "job:" + item.PublishJobID
	}
	if strings.TrimSpace(item.ExternalContentID) != "" {
		return "external:" + item.MediaAccountID + ":" + item.ExternalContentID
	}
	if strings.TrimSpace(item.ContentID) != "" {
		return "content:" + item.MediaAccountID + ":" + item.ContentID
	}
	return "metric:" + item.ID
}

func resetDetected(raw map[string]any) bool {
	normalization, _ := raw["normalization"].(map[string]any)
	for _, key := range []string{"resetDetected", "followerReset"} {
		if value, ok := normalization[key].(bool); ok && value {
			return true
		}
	}
	return false
}

func freshness(capturedAt, evaluatedAt time.Time) string {
	age := evaluatedAt.Sub(capturedAt)
	if age <= 24*time.Hour {
		return "fresh"
	}
	if age <= 72*time.Hour {
		return "stale"
	}
	return "expired"
}
func fallback(value, fallbackValue string) string {
	if strings.TrimSpace(value) == "" {
		return fallbackValue
	}
	return value
}
func appendEvidence(items []string, values ...string) []string {
	seen := map[string]struct{}{}
	for _, item := range items {
		seen[item] = struct{}{}
	}
	for _, value := range values {
		if value == "" {
			continue
		}
		if _, ok := seen[value]; !ok && len(items) < 500 {
			items = append(items, value)
			seen[value] = struct{}{}
		}
	}
	return items
}

func ValidateQuery(query Query) error {
	if strings.TrimSpace(query.WorkspaceID) == "" || query.From.After(query.To) || query.To.Sub(query.From) > 365*24*time.Hour {
		return fmt.Errorf("%w", ErrInvalidWindow)
	}
	return nil
}
