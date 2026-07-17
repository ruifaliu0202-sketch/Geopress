package mediametrics

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

const (
	DefaultHistoryDays   = 90
	MaxHistoryDays       = 365
	SnapshotDefaultLimit = 90
	SnapshotMaxLimit     = 365
	ContentDefaultLimit  = 100
	ContentMaxLimit      = 500
)

type QueryError struct {
	Field   string
	Code    string
	Message string
}

func (e *QueryError) Error() string { return e.Message }

type SnapshotPosition struct {
	CapturedAt time.Time
	CreatedAt  time.Time
	ID         string
}

type ContentPosition struct {
	MetricDate string
	CapturedAt time.Time
	ID         string
}

type SnapshotQuery struct {
	AccountID    string
	From         time.Time
	To           time.Time
	Limit        int
	After        *SnapshotPosition
	FilterDigest string
}

type ContentQuery struct {
	PlatformID     string
	MediaAccountID string
	ContentID      string
	FromDate       string
	ToDate         string
	Limit          int
	After          *ContentPosition
	FilterDigest   string
}

type PageInfo struct {
	Limit      int    `json:"limit"`
	HasMore    bool   `json:"hasMore"`
	NextCursor string `json:"nextCursor,omitempty"`
}

type Window struct {
	From  string `json:"from"`
	To    string `json:"to"`
	Field string `json:"field"`
}

func ParseSnapshotQuery(values url.Values, accountID string, evaluatedAt time.Time) (SnapshotQuery, error) {
	from, to, err := parseTimeWindow(values.Get("from"), values.Get("to"), evaluatedAt)
	if err != nil {
		return SnapshotQuery{}, err
	}
	limit, err := parseLimit(values.Get("limit"), SnapshotDefaultLimit, SnapshotMaxLimit)
	if err != nil {
		return SnapshotQuery{}, err
	}
	filter := map[string]string{
		"accountId": strings.TrimSpace(accountID), "from": from.Format(time.RFC3339Nano),
		"to": to.Format(time.RFC3339Nano), "field": "capturedAt",
	}
	query := SnapshotQuery{AccountID: strings.TrimSpace(accountID), From: from, To: to, Limit: limit, FilterDigest: filterDigest(filter)}
	if raw := strings.TrimSpace(values.Get("cursor")); raw != "" {
		position, err := DecodeSnapshotCursor(raw, query.FilterDigest)
		if err != nil {
			return SnapshotQuery{}, err
		}
		if position.CapturedAt.Before(query.From) || position.CapturedAt.After(query.To) {
			return SnapshotQuery{}, queryError("cursor", "cursor_out_of_range", "cursor is outside the requested history window")
		}
		query.After = &position
	}
	return query, nil
}

func ParseContentQuery(values url.Values, evaluatedAt time.Time) (ContentQuery, error) {
	from, to, err := parseTimeWindow(values.Get("from"), values.Get("to"), evaluatedAt)
	if err != nil {
		return ContentQuery{}, err
	}
	limit, err := parseLimit(values.Get("limit"), ContentDefaultLimit, ContentMaxLimit)
	if err != nil {
		return ContentQuery{}, err
	}
	query := ContentQuery{
		PlatformID: strings.TrimSpace(values.Get("platformId")), MediaAccountID: strings.TrimSpace(values.Get("mediaAccountId")),
		ContentID: strings.TrimSpace(values.Get("contentId")), FromDate: from.Format("2006-01-02"), ToDate: to.Format("2006-01-02"), Limit: limit,
	}
	filter := map[string]string{
		"platformId": query.PlatformID, "mediaAccountId": query.MediaAccountID, "contentId": query.ContentID,
		"from": query.FromDate, "to": query.ToDate, "field": "metricDate",
	}
	query.FilterDigest = filterDigest(filter)
	if raw := strings.TrimSpace(values.Get("cursor")); raw != "" {
		position, err := DecodeContentCursor(raw, query.FilterDigest)
		if err != nil {
			return ContentQuery{}, err
		}
		if position.MetricDate < query.FromDate || position.MetricDate > query.ToDate {
			return ContentQuery{}, queryError("cursor", "cursor_out_of_range", "cursor is outside the requested history window")
		}
		query.After = &position
	}
	return query, nil
}

func SnapshotWindow(query SnapshotQuery) Window {
	return Window{From: query.From.Format(time.RFC3339Nano), To: query.To.Format(time.RFC3339Nano), Field: "capturedAt"}
}

func ContentWindow(query ContentQuery) Window {
	return Window{From: query.FromDate, To: query.ToDate, Field: "metricDate"}
}

func parseTimeWindow(rawFrom, rawTo string, evaluatedAt time.Time) (time.Time, time.Time, error) {
	evaluatedAt = evaluatedAt.UTC()
	to := time.Date(evaluatedAt.Year(), evaluatedAt.Month(), evaluatedAt.Day(), 0, 0, 0, 0, time.UTC).Add(24*time.Hour - time.Nanosecond)
	var err error
	if strings.TrimSpace(rawTo) != "" {
		to, err = parseBoundary(rawTo, true)
		if err != nil {
			return time.Time{}, time.Time{}, err
		}
	}
	from := time.Date(to.Year(), to.Month(), to.Day(), 0, 0, 0, 0, time.UTC).AddDate(0, 0, -DefaultHistoryDays+1)
	if strings.TrimSpace(rawFrom) != "" {
		from, err = parseBoundary(rawFrom, false)
		if err != nil {
			return time.Time{}, time.Time{}, err
		}
	}
	if from.After(to) {
		return time.Time{}, time.Time{}, queryError("from", "invalid_date_range", "from must not be after to")
	}
	if to.Sub(from) > MaxHistoryDays*24*time.Hour {
		return time.Time{}, time.Time{}, queryError("from", "date_range_too_large", "metric history window must not exceed 365 days")
	}
	return from.UTC(), to.UTC(), nil
}

func parseBoundary(raw string, endOfDay bool) (time.Time, error) {
	value := strings.TrimSpace(raw)
	if parsed, err := time.Parse(time.RFC3339, value); err == nil {
		return parsed.UTC(), nil
	}
	parsed, err := time.Parse("2006-01-02", value)
	if err != nil {
		return time.Time{}, queryError(map[bool]string{true: "to", false: "from"}[endOfDay], "invalid_date", "date must be RFC3339 or YYYY-MM-DD")
	}
	if endOfDay {
		return parsed.Add(24*time.Hour - time.Nanosecond).UTC(), nil
	}
	return parsed.UTC(), nil
}

func parseLimit(raw string, fallback, max int) (int, error) {
	value := strings.TrimSpace(raw)
	if value == "" {
		return fallback, nil
	}
	parsed, err := strconv.Atoi(value)
	if err != nil || parsed < 1 || parsed > max {
		return 0, queryError("limit", "invalid_limit", fmt.Sprintf("limit must be an integer between 1 and %d", max))
	}
	return parsed, nil
}

func filterDigest(filter map[string]string) string {
	encoded, _ := json.Marshal(filter)
	digest := sha256.Sum256(encoded)
	return hex.EncodeToString(digest[:])
}

func queryError(field, code, message string) error {
	return &QueryError{Field: field, Code: code, Message: message}
}
