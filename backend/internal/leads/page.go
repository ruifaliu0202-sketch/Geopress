package leads

import (
	"encoding/base64"
	"fmt"
	"strings"
	"time"
)

func EncodeCursor(at time.Time, id string) string {
	return base64.RawURLEncoding.EncodeToString([]byte(fmt.Sprintf("%d|%s", at.UnixNano(), id)))
}
func DecodeCursor(raw string) (time.Time, string, error) {
	if raw == "" {
		return time.Time{}, "", nil
	}
	decoded, err := base64.RawURLEncoding.DecodeString(raw)
	if err != nil {
		return time.Time{}, "", ErrInvalid
	}
	parts := strings.SplitN(string(decoded), "|", 2)
	if len(parts) != 2 {
		return time.Time{}, "", ErrInvalid
	}
	var n int64
	if _, err = fmt.Sscan(parts[0], &n); err != nil || n <= 0 || parts[1] == "" {
		return time.Time{}, "", ErrInvalid
	}
	return time.Unix(0, n).UTC(), parts[1], nil
}
func Limit(v int) int {
	if v <= 0 {
		return 20
	}
	if v > 100 {
		return 100
	}
	return v
}
