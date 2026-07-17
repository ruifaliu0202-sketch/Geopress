package matrixalerts

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strings"
	"time"
)

const (
	DefaultPageLimit = 25
	MaxPageLimit     = 100
)

type cursorEnvelope struct {
	Version int    `json:"v"`
	Filter  string `json:"filter"`
	At      string `json:"at"`
	ID      string `json:"id"`
}

func Paginate(items []Alert, filter Filter) (Page, error) {
	if filter.Limit < 1 {
		filter.Limit = DefaultPageLimit
	}
	if filter.Limit > MaxPageLimit {
		filter.Limit = MaxPageLimit
	}
	filtered := make([]Alert, 0, len(items))
	for _, item := range items {
		if filter.Status != "" && item.Status != filter.Status || filter.Severity != "" && item.Severity != filter.Severity ||
			filter.RuleType != "" && item.RuleType != filter.RuleType || filter.MediaAccountID != "" && item.MediaAccountID != filter.MediaAccountID ||
			filter.AssigneeUserID != "" && item.AssigneeUserID != filter.AssigneeUserID {
			continue
		}
		filtered = append(filtered, item)
	}
	sort.Slice(filtered, func(i, j int) bool {
		if filtered[i].LastObservedAt.Equal(filtered[j].LastObservedAt) {
			return filtered[i].ID > filtered[j].ID
		}
		return filtered[i].LastObservedAt.After(filtered[j].LastObservedAt)
	})
	page := Page{Items: []Alert{}, Summary: summarize(filtered)}
	start := 0
	if strings.TrimSpace(filter.Cursor) != "" {
		cursor, err := decodeCursor(filter.Cursor, filterDigest(filter))
		if err != nil {
			return Page{}, err
		}
		start = len(filtered)
		for index, item := range filtered {
			if item.LastObservedAt.Before(cursor.At) || item.LastObservedAt.Equal(cursor.At) && item.ID < cursor.ID {
				start = index
				break
			}
		}
	}
	end := start + filter.Limit
	if end > len(filtered) {
		end = len(filtered)
	}
	page.Items = append(page.Items, filtered[start:end]...)
	page.HasMore = end < len(filtered)
	if page.HasMore && len(page.Items) > 0 {
		last := page.Items[len(page.Items)-1]
		page.NextCursor = encodeCursor(filterDigest(filter), last.LastObservedAt, last.ID)
	}
	return page, nil
}

func summarize(items []Alert) Summary {
	result := Summary{Total: len(items)}
	for _, item := range items {
		switch item.Status {
		case StatusOpen:
			result.Open++
		case StatusAcknowledged:
			result.Acknowledged++
		case StatusResolved:
			result.Resolved++
		}
		if item.Severity == SeverityCritical && item.Status != StatusResolved {
			result.Critical++
		}
	}
	return result
}

type decodedCursor struct {
	At time.Time
	ID string
}

func encodeCursor(filter string, at time.Time, id string) string {
	payload, _ := json.Marshal(cursorEnvelope{Version: 1, Filter: filter, At: at.UTC().Format(time.RFC3339Nano), ID: id})
	return base64.RawURLEncoding.EncodeToString(payload)
}

func decodeCursor(raw, filter string) (decodedCursor, error) {
	payload, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil || len(payload) > 4096 {
		return decodedCursor{}, ErrInvalidCursor
	}
	var envelope cursorEnvelope
	if json.Unmarshal(payload, &envelope) != nil || envelope.Version != 1 || envelope.Filter != filter || strings.TrimSpace(envelope.ID) == "" {
		return decodedCursor{}, ErrInvalidCursor
	}
	at, err := time.Parse(time.RFC3339Nano, envelope.At)
	if err != nil {
		return decodedCursor{}, ErrInvalidCursor
	}
	return decodedCursor{At: at.UTC(), ID: envelope.ID}, nil
}

func filterDigest(filter Filter) string {
	payload, _ := json.Marshal(struct {
		Status, Severity, RuleType, AccountID, Assignee string
	}{string(filter.Status), string(filter.Severity), string(filter.RuleType), filter.MediaAccountID, filter.AssigneeUserID})
	digest := sha256.Sum256(payload)
	return hex.EncodeToString(digest[:])
}
