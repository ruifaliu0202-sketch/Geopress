package engagement

import (
	"encoding/base64"
	"fmt"
	"strings"
	"time"
)

func EncodeCursor(at time.Time, id string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf("%d|%s", at.UTC().UnixNano(), id)))
}

func DecodeCursor(value string) (time.Time, string, error) {
	if strings.TrimSpace(value) == "" {
		return time.Time{}, "", nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil {
		return time.Time{}, "", ErrInvalid
	}
	var nanos int64
	var id string
	if _, err = fmt.Sscanf(string(raw), "%d|%s", &nanos, &id); err != nil || nanos <= 0 || id == "" {
		return time.Time{}, "", ErrInvalid
	}
	return time.Unix(0, nanos).UTC(), id, nil
}

func NormalizeLimit(limit int) int {
	if limit <= 0 {
		return 20
	}
	if limit > 100 {
		return 100
	}
	return limit
}
