package service

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"geopress/backend/internal/model"
)

type CreationPerformanceService struct{}

type CreationPerformanceSnapshot struct {
	Jobs        []model.PublishJob
	Results     []model.PublishResultRecord
	Metrics     []model.ContentMetric
	Variants    []model.ContentVariant
	Generations []model.GenerationRequest
	Accounts    []model.MediaAccount
	Platforms   []model.MediaPlatform
}

func (CreationPerformanceService) EvidenceFromSnapshot(workspaceID string, query model.CreationPerformanceQuery, snapshot CreationPerformanceSnapshot) []model.CreationPerformanceEvidence {
	variants := make(map[string]model.ContentVariant, len(snapshot.Variants))
	for _, item := range snapshot.Variants {
		if item.WorkspaceID == workspaceID {
			variants[item.ID] = item
		}
	}
	generations := make(map[string]model.GenerationRequest, len(snapshot.Generations))
	masterGeneration := make(map[string]model.GenerationRequest)
	for _, item := range snapshot.Generations {
		if item.WorkspaceID != workspaceID {
			continue
		}
		generations[item.ID] = item
		if generationMode(item) == "channel_variant" || item.ContentID == "" || item.Status != "succeeded" {
			continue
		}
		if current, ok := masterGeneration[item.ContentID]; !ok || item.CreatedAt.After(current.CreatedAt) {
			masterGeneration[item.ContentID] = item
		}
	}
	accounts := make(map[string]model.MediaAccount, len(snapshot.Accounts))
	for _, item := range snapshot.Accounts {
		if item.WorkspaceID == workspaceID {
			accounts[item.ID] = item
		}
	}
	platforms := make(map[string]model.MediaPlatform, len(snapshot.Platforms))
	for _, item := range snapshot.Platforms {
		platforms[item.ID] = item
	}
	latestMetrics := latestMetricsByJob(workspaceID, snapshot.Metrics)
	latestResults := latestResultsByJob(workspaceID, snapshot.Results)

	evidence := make([]model.CreationPerformanceEvidence, 0)
	for _, job := range snapshot.Jobs {
		if job.WorkspaceID != workspaceID || job.Status != model.PublishJobSucceeded {
			continue
		}
		variant, hasVariant := variants[job.ContentVariantID]
		if query.VariantID != "" && (!hasVariant || variant.ID != query.VariantID) {
			continue
		}
		result := latestResults[job.ID]
		publishedAt := job.ScheduledAt
		if !result.CreatedAt.IsZero() {
			publishedAt = result.CreatedAt
		} else if attributedAt := attributionTime(job.AttributionMetadata, "attributedAt"); !attributedAt.IsZero() {
			publishedAt = attributedAt
		}
		if publishedAt.Before(query.From) || publishedAt.After(query.To) {
			continue
		}

		contentID := job.ContentID
		if contentID == "" && hasVariant {
			contentID = variant.MasterContentID
		}
		variantGeneration := generations[variant.GenerationRequestID]
		sourceGenerationID := provenanceString(variant.Provenance, "sourceGenerationRequestId")
		sourceGeneration, hasSourceGeneration := generations[sourceGenerationID]
		if !hasSourceGeneration {
			sourceGeneration = masterGeneration[contentID]
			sourceGenerationID = sourceGeneration.ID
		}
		attributionGeneration := sourceGeneration
		if attributionGeneration.ID == "" {
			attributionGeneration = variantGeneration
		}
		account := accounts[job.MediaAccountID]
		platformID := account.PlatformID
		if platformID == "" && hasVariant {
			platformID = variant.PlatformID
		}
		metric, hasMetric := latestMetrics[job.ID]
		var metricPointer *model.ContentMetric
		if hasMetric {
			metricCopy := metric
			metricPointer = &metricCopy
		}
		lineage := model.CreationPerformanceLineage{
			PublishJobID:               job.ID,
			PublishResultID:            result.ID,
			PublishedAt:                publishedAt,
			ContentID:                  contentID,
			ContentVariantID:           variant.ID,
			VariantGenerationRequestID: variant.GenerationRequestID,
			SourceGenerationRequestID:  sourceGenerationID,
			GenerationRunID:            variant.GenerationRunID,
			SkillPackageVersionID:      attributionGeneration.SkillPackageVersionID,
			SkillID:                    attributionGeneration.SkillID,
			SkillVersion:               attributionGeneration.SkillVersion,
			PromptVersion:              attributionGeneration.PromptVersion,
			RetrievedKnowledgeIDs:      nonNilStrings(attributionGeneration.RetrievedKnowledgeIDs),
			MediaAccountID:             job.MediaAccountID,
			MediaAccountLabel:          account.Name,
			PlatformID:                 platformID,
			PlatformLabel:              platforms[platformID].Name,
			PublishFormatID:            firstNonEmpty(variant.PublishFormatID, attributionString(job.AttributionMetadata, "publishFormatId")),
		}
		if hasMetric {
			lineage.MetricID = metric.ID
			capturedAt := metric.CapturedAt
			lineage.MetricCapturedAt = &capturedAt
			lineage.MetricSnapshot = metricSnapshot(metric)
		}
		evidence = append(evidence, model.CreationPerformanceEvidence{
			WorkspaceID:  workspaceID,
			Lineage:      lineage,
			Metric:       metricPointer,
			VariantLabel: variant.Title,
		})
	}
	sort.Slice(evidence, func(i, j int) bool {
		if evidence[i].Lineage.PublishedAt.Equal(evidence[j].Lineage.PublishedAt) {
			return evidence[i].Lineage.PublishJobID < evidence[j].Lineage.PublishJobID
		}
		return evidence[i].Lineage.PublishedAt.After(evidence[j].Lineage.PublishedAt)
	})
	return evidence
}

func (CreationPerformanceService) Build(query model.CreationPerformanceQuery, evidence []model.CreationPerformanceEvidence, now time.Time) model.CreationPerformanceResponse {
	for index := range evidence {
		evidence[index].Lineage.MetricFreshness = metricFreshness(evidence[index].Metric, now)
	}
	response := model.CreationPerformanceResponse{
		GeneratedAt:             now,
		Window:                  model.CreationPerformanceWindow{From: query.From, To: query.To},
		MinimumFreshSampleCount: model.CreationPerformanceMinimumFreshSamples,
		FreshnessThresholdDays:  model.CreationPerformanceFreshnessDays,
		ByVariant:               []model.CreationPerformanceAggregate{},
		ByAccount:               []model.CreationPerformanceAggregate{},
		ByPlatform:              []model.CreationPerformanceAggregate{},
		ByPublishFormat:         []model.CreationPerformanceAggregate{},
		BySkillPackage:          []model.CreationPerformanceAggregate{},
		ByKnowledgeEvidence:     []model.CreationPerformanceAggregate{},
		Lineage:                 []model.CreationPerformanceLineage{},
	}
	response.Summary = buildPerformanceAggregate("summary", "all", "全部成功发布", evidence, now)
	response.ByVariant = groupPerformanceEvidence("variant", evidence, func(item model.CreationPerformanceEvidence) []dimensionValue {
		return oneDimension(item.Lineage.ContentVariantID, firstNonEmpty(item.VariantLabel, item.Lineage.ContentVariantID))
	}, now)
	response.ByAccount = groupPerformanceEvidence("account", evidence, func(item model.CreationPerformanceEvidence) []dimensionValue {
		return oneDimension(item.Lineage.MediaAccountID, firstNonEmpty(item.Lineage.MediaAccountLabel, item.Lineage.MediaAccountID))
	}, now)
	response.ByPlatform = groupPerformanceEvidence("platform", evidence, func(item model.CreationPerformanceEvidence) []dimensionValue {
		return oneDimension(item.Lineage.PlatformID, firstNonEmpty(item.Lineage.PlatformLabel, item.Lineage.PlatformID))
	}, now)
	response.ByPublishFormat = groupPerformanceEvidence("publishFormat", evidence, func(item model.CreationPerformanceEvidence) []dimensionValue {
		return oneDimension(item.Lineage.PublishFormatID, item.Lineage.PublishFormatID)
	}, now)
	response.BySkillPackage = groupPerformanceEvidence("skillPackage", evidence, func(item model.CreationPerformanceEvidence) []dimensionValue {
		return oneDimension(item.Lineage.SkillPackageVersionID, item.Lineage.SkillPackageVersionID)
	}, now)
	response.ByKnowledgeEvidence = groupPerformanceEvidence("knowledgeEvidence", evidence, func(item model.CreationPerformanceEvidence) []dimensionValue {
		values := make([]dimensionValue, 0, len(item.Lineage.RetrievedKnowledgeIDs))
		for _, id := range item.Lineage.RetrievedKnowledgeIDs {
			if id != "" {
				values = append(values, dimensionValue{Key: id, Label: fmt.Sprintf("知识证据 %s", id)})
			}
		}
		return values
	}, now)
	for _, item := range evidence {
		response.Lineage = append(response.Lineage, item.Lineage)
	}
	return response
}

type dimensionValue struct {
	Key   string
	Label string
}

func groupPerformanceEvidence(dimension string, evidence []model.CreationPerformanceEvidence, values func(model.CreationPerformanceEvidence) []dimensionValue, now time.Time) []model.CreationPerformanceAggregate {
	groups := map[string][]model.CreationPerformanceEvidence{}
	labels := map[string]string{}
	for _, item := range evidence {
		seen := map[string]bool{}
		for _, value := range values(item) {
			if value.Key == "" || seen[value.Key] {
				continue
			}
			seen[value.Key] = true
			groups[value.Key] = append(groups[value.Key], item)
			labels[value.Key] = value.Label
		}
	}
	result := make([]model.CreationPerformanceAggregate, 0, len(groups))
	for key, items := range groups {
		result = append(result, buildPerformanceAggregate(dimension, key, labels[key], items, now))
	}
	sort.Slice(result, func(i, j int) bool {
		if result[i].SampleCount == result[j].SampleCount {
			return result[i].Key < result[j].Key
		}
		return result[i].SampleCount > result[j].SampleCount
	})
	return result
}

func buildPerformanceAggregate(dimension string, key string, label string, evidence []model.CreationPerformanceEvidence, now time.Time) model.CreationPerformanceAggregate {
	aggregate := model.CreationPerformanceAggregate{
		Dimension:         dimension,
		Key:               key,
		Label:             label,
		SampleCount:       len(evidence),
		FreshnessStatus:   "no_data",
		Confidence:        "none",
		EligibilityReason: "no_fresh_metrics",
		Diagnostics:       []string{},
		LineageIDs:        emptyLineageIDs(),
	}
	var totalViews int64
	var totalImpressions int64
	var totalEngagements int64
	var totalEngagementRate float64
	for _, item := range evidence {
		appendLineageIDs(&aggregate.LineageIDs, item.Lineage)
		if item.Metric == nil {
			aggregate.MissingCount++
			continue
		}
		aggregate.MeasuredCount++
		if aggregate.LatestCapturedAt == nil || item.Metric.CapturedAt.After(*aggregate.LatestCapturedAt) {
			capturedAt := item.Metric.CapturedAt
			aggregate.LatestCapturedAt = &capturedAt
		}
		if metricFreshness(item.Metric, now) == "stale" {
			aggregate.StaleCount++
			continue
		}
		aggregate.FreshMeasuredCount++
		engagements := item.Metric.LikeCount + item.Metric.CommentCount + item.Metric.ShareCount + item.Metric.FavoriteCount + item.Metric.ClickCount
		totalViews += int64(item.Metric.ViewCount)
		totalImpressions += int64(item.Metric.ImpressionCount)
		totalEngagements += int64(engagements)
		totalEngagementRate += item.Metric.EngagementRate
	}
	if aggregate.FreshMeasuredCount > 0 {
		count := float64(aggregate.FreshMeasuredCount)
		aggregate.Metrics = model.CreationPerformanceMetrics{
			FreshSampleCount:       aggregate.FreshMeasuredCount,
			AverageViewCount:       float64(totalViews) / count,
			AverageImpressionCount: float64(totalImpressions) / count,
			AverageEngagementCount: float64(totalEngagements) / count,
			AverageEngagementRate:  totalEngagementRate / count,
		}
		if totalViews > 0 {
			aggregate.Metrics.EngagementPerView = float64(totalEngagements) / float64(totalViews)
		}
	}
	switch {
	case aggregate.MeasuredCount == 0:
		aggregate.FreshnessStatus = "no_data"
	case aggregate.FreshMeasuredCount == 0:
		aggregate.FreshnessStatus = "stale"
	case aggregate.StaleCount > 0 || aggregate.MissingCount > 0:
		aggregate.FreshnessStatus = "mixed"
	default:
		aggregate.FreshnessStatus = "fresh"
	}
	switch {
	case aggregate.FreshMeasuredCount == 0:
		aggregate.Confidence = "none"
	case aggregate.FreshMeasuredCount < model.CreationPerformanceMinimumFreshSamples:
		aggregate.Confidence = "low"
	case aggregate.FreshMeasuredCount < 10:
		aggregate.Confidence = "medium"
	default:
		aggregate.Confidence = "high"
	}
	if aggregate.FreshMeasuredCount >= model.CreationPerformanceMinimumFreshSamples {
		aggregate.ComparisonEligible = true
		aggregate.EligibilityReason = "eligible"
	} else if aggregate.FreshMeasuredCount > 0 {
		aggregate.EligibilityReason = "insufficient_fresh_samples"
	}
	if aggregate.MissingCount > 0 {
		aggregate.Diagnostics = append(aggregate.Diagnostics, "missing_metrics_excluded_from_averages")
	}
	if aggregate.StaleCount > 0 {
		aggregate.Diagnostics = append(aggregate.Diagnostics, "stale_metrics_excluded_from_averages")
	}
	if dimension == "knowledgeEvidence" {
		aggregate.Diagnostics = append(aggregate.Diagnostics, "knowledge_identifier_is_lineage_evidence_not_causal_attribution")
	}
	sortLineageIDs(&aggregate.LineageIDs)
	return aggregate
}

func latestMetricsByJob(workspaceID string, items []model.ContentMetric) map[string]model.ContentMetric {
	result := map[string]model.ContentMetric{}
	for _, item := range items {
		if item.WorkspaceID != workspaceID || item.PublishJobID == "" {
			continue
		}
		current, ok := result[item.PublishJobID]
		if !ok || newerContentMetric(item, current) {
			result[item.PublishJobID] = item
		}
	}
	return result
}

func latestResultsByJob(workspaceID string, items []model.PublishResultRecord) map[string]model.PublishResultRecord {
	result := map[string]model.PublishResultRecord{}
	for _, item := range items {
		if item.WorkspaceID != workspaceID || item.JobID == "" {
			continue
		}
		current, ok := result[item.JobID]
		if !ok || item.CreatedAt.After(current.CreatedAt) || (item.CreatedAt.Equal(current.CreatedAt) && item.ID < current.ID) {
			result[item.JobID] = item
		}
	}
	return result
}

func newerContentMetric(candidate model.ContentMetric, current model.ContentMetric) bool {
	if !candidate.CapturedAt.Equal(current.CapturedAt) {
		return candidate.CapturedAt.After(current.CapturedAt)
	}
	if candidate.MetricDate != current.MetricDate {
		return candidate.MetricDate > current.MetricDate
	}
	if !candidate.CreatedAt.Equal(current.CreatedAt) {
		return candidate.CreatedAt.After(current.CreatedAt)
	}
	return candidate.ID < current.ID
}

func metricFreshness(item *model.ContentMetric, now time.Time) string {
	if item == nil {
		return "missing"
	}
	if item.CapturedAt.Before(now.AddDate(0, 0, -model.CreationPerformanceFreshnessDays)) {
		return "stale"
	}
	return "fresh"
}

func metricSnapshot(item model.ContentMetric) *model.CreationPerformanceMetricSnapshot {
	return &model.CreationPerformanceMetricSnapshot{
		ImpressionCount: item.ImpressionCount,
		ViewCount:       item.ViewCount,
		LikeCount:       item.LikeCount,
		CommentCount:    item.CommentCount,
		ShareCount:      item.ShareCount,
		FavoriteCount:   item.FavoriteCount,
		ClickCount:      item.ClickCount,
		EngagementRate:  item.EngagementRate,
	}
}

func generationMode(item model.GenerationRequest) string {
	value, _ := item.AttributionMetadata["generationMode"].(string)
	return strings.TrimSpace(value)
}

func provenanceString(values map[string]any, key string) string {
	value, _ := values[key].(string)
	return strings.TrimSpace(value)
}

func attributionString(values map[string]any, key string) string {
	value, _ := values[key].(string)
	return strings.TrimSpace(value)
}

func attributionTime(values map[string]any, key string) time.Time {
	value := attributionString(values, key)
	if value == "" {
		return time.Time{}
	}
	parsed, err := time.Parse(time.RFC3339, value)
	if err != nil {
		return time.Time{}
	}
	return parsed
}

func oneDimension(key string, label string) []dimensionValue {
	if key == "" {
		return nil
	}
	return []dimensionValue{{Key: key, Label: label}}
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return value
		}
	}
	return ""
}

func nonNilStrings(values []string) []string {
	if values == nil {
		return []string{}
	}
	return append([]string(nil), values...)
}

func emptyLineageIDs() model.CreationPerformanceLineageIDs {
	return model.CreationPerformanceLineageIDs{
		PublishJobIDs:                 []string{},
		PublishResultIDs:              []string{},
		ContentIDs:                    []string{},
		ContentVariantIDs:             []string{},
		SourceGenerationRequestIDs:    []string{},
		VariantGenerationRequestIDs:   []string{},
		GenerationRunIDs:              []string{},
		SkillPackageVersionIDs:        []string{},
		RetrievedKnowledgeEvidenceIDs: []string{},
		MediaAccountIDs:               []string{},
		PlatformIDs:                   []string{},
		PublishFormatIDs:              []string{},
		MetricIDs:                     []string{},
	}
}

func appendLineageIDs(ids *model.CreationPerformanceLineageIDs, lineage model.CreationPerformanceLineage) {
	ids.PublishJobIDs = appendUnique(ids.PublishJobIDs, lineage.PublishJobID)
	ids.PublishResultIDs = appendUnique(ids.PublishResultIDs, lineage.PublishResultID)
	ids.ContentIDs = appendUnique(ids.ContentIDs, lineage.ContentID)
	ids.ContentVariantIDs = appendUnique(ids.ContentVariantIDs, lineage.ContentVariantID)
	ids.SourceGenerationRequestIDs = appendUnique(ids.SourceGenerationRequestIDs, lineage.SourceGenerationRequestID)
	ids.VariantGenerationRequestIDs = appendUnique(ids.VariantGenerationRequestIDs, lineage.VariantGenerationRequestID)
	ids.GenerationRunIDs = appendUnique(ids.GenerationRunIDs, lineage.GenerationRunID)
	ids.SkillPackageVersionIDs = appendUnique(ids.SkillPackageVersionIDs, lineage.SkillPackageVersionID)
	for _, id := range lineage.RetrievedKnowledgeIDs {
		ids.RetrievedKnowledgeEvidenceIDs = appendUnique(ids.RetrievedKnowledgeEvidenceIDs, id)
	}
	ids.MediaAccountIDs = appendUnique(ids.MediaAccountIDs, lineage.MediaAccountID)
	ids.PlatformIDs = appendUnique(ids.PlatformIDs, lineage.PlatformID)
	ids.PublishFormatIDs = appendUnique(ids.PublishFormatIDs, lineage.PublishFormatID)
	ids.MetricIDs = appendUnique(ids.MetricIDs, lineage.MetricID)
}

func appendUnique(items []string, value string) []string {
	if value == "" {
		return items
	}
	for _, item := range items {
		if item == value {
			return items
		}
	}
	return append(items, value)
}

func sortLineageIDs(ids *model.CreationPerformanceLineageIDs) {
	collections := [][]string{
		ids.PublishJobIDs, ids.PublishResultIDs, ids.ContentIDs, ids.ContentVariantIDs,
		ids.SourceGenerationRequestIDs, ids.VariantGenerationRequestIDs, ids.GenerationRunIDs,
		ids.SkillPackageVersionIDs, ids.RetrievedKnowledgeEvidenceIDs, ids.MediaAccountIDs,
		ids.PlatformIDs, ids.PublishFormatIDs, ids.MetricIDs,
	}
	for _, collection := range collections {
		sort.Strings(collection)
	}
}
