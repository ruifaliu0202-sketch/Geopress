package mediametrics

import (
	"encoding/json"
	"sort"
	"strings"

	"geopress/backend/internal/model"
)

const EvidencePageBudgetBytes = 64 * 1024

const evidencePayloadBudgetBytes = EvidencePageBudgetBytes - 4*1024

type evidenceBudget struct {
	remainingBytes int
	remainingNodes int
}

func PrepareSnapshotPage(items []model.MediaAccountMetricSnapshot) []model.MediaAccountMetricSnapshot {
	result := make([]model.MediaAccountMetricSnapshot, len(items))
	budget := &evidenceBudget{remainingBytes: evidencePayloadBudgetBytes, remainingNodes: 4096}
	for index, item := range items {
		item.NormalizedMetrics = ptr(NormalizeAccountSnapshot(item))
		item.AudienceSignals = sanitizeMap(item.AudienceSignals, budget)
		item.Profile = sanitizeMap(item.Profile, budget)
		item.RawMetrics = sanitizeMap(item.RawMetrics, budget)
		result[index] = item
	}
	return result
}

func PrepareContentPage(items []model.ContentMetric) []model.ContentMetric {
	result := make([]model.ContentMetric, len(items))
	budget := &evidenceBudget{remainingBytes: evidencePayloadBudgetBytes, remainingNodes: 4096}
	for index, item := range items {
		item.NormalizedMetrics = ptr(NormalizeContentMetric(item))
		item.AttributionMetadata = sanitizeMap(item.AttributionMetadata, budget)
		item.RawMetrics = sanitizeMap(item.RawMetrics, budget)
		result[index] = item
	}
	return result
}

func sanitizeMap(input map[string]any, budget *evidenceBudget) map[string]any {
	if budget.remainingBytes < 2 || budget.remainingNodes <= 0 {
		return map[string]any{}
	}
	raw, _ := sanitizeValue(input, budget, 0).(map[string]any)
	if raw == nil {
		return map[string]any{}
	}
	keys := make([]string, 0, len(raw))
	for key := range raw {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	result := map[string]any{}
	for _, key := range keys {
		result[key] = raw[key]
		encoded, err := json.Marshal(result)
		if err != nil || len(encoded) > budget.remainingBytes {
			delete(result, key)
		}
	}
	encoded, _ := json.Marshal(result)
	budget.remainingBytes -= len(encoded)
	return result
}

func sanitizeValue(value any, budget *evidenceBudget, depth int) any {
	if budget.remainingNodes <= 0 || depth > 5 {
		return nil
	}
	budget.remainingNodes--
	switch typed := value.(type) {
	case map[string]any:
		keys := make([]string, 0, len(typed))
		for key := range typed {
			if !sensitiveEvidenceKey(key) {
				keys = append(keys, key)
			}
		}
		sort.Strings(keys)
		if len(keys) > 64 {
			keys = keys[:64]
		}
		result := map[string]any{}
		for _, originalKey := range keys {
			if budget.remainingNodes <= 0 {
				break
			}
			key := truncateRunes(originalKey, 128)
			if item := sanitizeValue(typed[originalKey], budget, depth+1); item != nil {
				result[key] = item
			}
		}
		return result
	case []any:
		limit := len(typed)
		if limit > 64 {
			limit = 64
		}
		result := make([]any, 0, limit)
		for index := 0; index < limit && budget.remainingNodes > 0; index++ {
			if item := sanitizeValue(typed[index], budget, depth+1); item != nil {
				result = append(result, item)
			}
		}
		return result
	case string:
		return truncateRunes(typed, 512)
	case bool, float64, float32, int, int32, int64, uint, uint32, uint64:
		return typed
	case nil:
		return nil
	default:
		return nil
	}
}

func sensitiveEvidenceKey(value string) bool {
	normalized := strings.ToLower(strings.NewReplacer("_", "", "-", "", " ", "").Replace(value))
	for _, marker := range []string{"token", "cookie", "authorization", "credential", "password", "secret", "session", "csrf", "signature", "xscommon"} {
		if strings.Contains(normalized, marker) {
			return true
		}
	}
	return normalized == "xs" || normalized == "xt"
}

func truncateRunes(value string, limit int) string {
	runes := []rune(value)
	if len(runes) <= limit {
		return value
	}
	return string(runes[:limit])
}

func ptr[T any](value T) *T { return &value }
