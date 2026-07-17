package engagement

import "strings"

const maxEvidenceText = 2048

var sensitiveKeyParts = []string{"authorization", "cookie", "credential", "csrf", "password", "secret", "session", "signature", "token", "x-s", "x-t"}

func SanitizeEvidence(value map[string]any) map[string]any {
	return sanitizeMap(value, 0)
}

func sanitizeMap(value map[string]any, depth int) map[string]any {
	result := map[string]any{}
	count := 0
	for key, raw := range value {
		if count >= 100 {
			break
		}
		lower := strings.ToLower(strings.TrimSpace(key))
		if lower == "" || sensitiveKey(lower) {
			continue
		}
		result[key] = sanitizeValue(raw, depth+1)
		count++
	}
	return result
}

func sensitiveKey(key string) bool {
	for _, part := range sensitiveKeyParts {
		if strings.Contains(key, part) {
			return true
		}
	}
	return false
}

func sanitizeValue(value any, depth int) any {
	if depth >= 4 {
		return "[truncated]"
	}
	switch typed := value.(type) {
	case string:
		runes := []rune(typed)
		if len(runes) > maxEvidenceText {
			return string(runes[:maxEvidenceText])
		}
		return typed
	case map[string]any:
		return sanitizeMap(typed, depth)
	case []any:
		if len(typed) > 50 {
			typed = typed[:50]
		}
		result := make([]any, 0, len(typed))
		for _, item := range typed {
			result = append(result, sanitizeValue(item, depth+1))
		}
		return result
	default:
		return value
	}
}
