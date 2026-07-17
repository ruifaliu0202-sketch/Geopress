package mediametrics

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"time"
)

const cursorVersion = 1

type cursorEnvelope struct {
	Version      int    `json:"v"`
	Kind         string `json:"kind"`
	FilterDigest string `json:"filter"`
	MetricDate   string `json:"metricDate,omitempty"`
	CapturedAt   string `json:"capturedAt"`
	CreatedAt    string `json:"createdAt,omitempty"`
	ID           string `json:"id"`
}

func EncodeSnapshotCursor(filterDigest string, position SnapshotPosition) string {
	return encodeCursor(cursorEnvelope{
		Version: cursorVersion, Kind: "account_snapshots", FilterDigest: filterDigest,
		CapturedAt: position.CapturedAt.UTC().Format(time.RFC3339Nano), CreatedAt: position.CreatedAt.UTC().Format(time.RFC3339Nano), ID: position.ID,
	})
}

func DecodeSnapshotCursor(raw, filterDigest string) (SnapshotPosition, error) {
	envelope, err := decodeCursor(raw, "account_snapshots", filterDigest)
	if err != nil {
		return SnapshotPosition{}, err
	}
	capturedAt, err := time.Parse(time.RFC3339Nano, envelope.CapturedAt)
	if err != nil {
		return SnapshotPosition{}, queryError("cursor", "invalid_cursor", "cursor capturedAt is invalid")
	}
	createdAt, err := time.Parse(time.RFC3339Nano, envelope.CreatedAt)
	if err != nil {
		return SnapshotPosition{}, queryError("cursor", "invalid_cursor", "cursor createdAt is invalid")
	}
	return SnapshotPosition{CapturedAt: capturedAt.UTC(), CreatedAt: createdAt.UTC(), ID: envelope.ID}, nil
}

func EncodeContentCursor(filterDigest string, position ContentPosition) string {
	return encodeCursor(cursorEnvelope{
		Version: cursorVersion, Kind: "content_metrics", FilterDigest: filterDigest, MetricDate: position.MetricDate,
		CapturedAt: position.CapturedAt.UTC().Format(time.RFC3339Nano), ID: position.ID,
	})
}

func DecodeContentCursor(raw, filterDigest string) (ContentPosition, error) {
	envelope, err := decodeCursor(raw, "content_metrics", filterDigest)
	if err != nil {
		return ContentPosition{}, err
	}
	if _, err := time.Parse("2006-01-02", envelope.MetricDate); err != nil {
		return ContentPosition{}, queryError("cursor", "invalid_cursor", "cursor metricDate is invalid")
	}
	capturedAt, err := time.Parse(time.RFC3339Nano, envelope.CapturedAt)
	if err != nil {
		return ContentPosition{}, queryError("cursor", "invalid_cursor", "cursor capturedAt is invalid")
	}
	return ContentPosition{MetricDate: envelope.MetricDate, CapturedAt: capturedAt.UTC(), ID: envelope.ID}, nil
}

func encodeCursor(envelope cursorEnvelope) string {
	encoded, _ := json.Marshal(envelope)
	return base64.RawURLEncoding.EncodeToString(encoded)
}

func decodeCursor(raw, kind, filterDigest string) (cursorEnvelope, error) {
	if len(raw) > 4096 {
		return cursorEnvelope{}, queryError("cursor", "invalid_cursor", "cursor is too long")
	}
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return cursorEnvelope{}, queryError("cursor", "invalid_cursor", "cursor is malformed")
	}
	var envelope cursorEnvelope
	if err = json.Unmarshal(decoded, &envelope); err != nil || envelope.Version != cursorVersion || envelope.Kind != kind || strings.TrimSpace(envelope.ID) == "" {
		return cursorEnvelope{}, queryError("cursor", "invalid_cursor", "cursor payload is invalid")
	}
	if envelope.FilterDigest != filterDigest {
		return cursorEnvelope{}, queryError("cursor", "cursor_filter_mismatch", "cursor does not match the requested filters")
	}
	return envelope, nil
}
