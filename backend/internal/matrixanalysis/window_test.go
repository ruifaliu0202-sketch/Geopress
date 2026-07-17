package matrixanalysis

import (
	"errors"
	"testing"
	"time"
)

func TestParseWindowRequiresRFC3339AndAtMost365Days(t *testing.T) {
	now := time.Date(2026, 7, 17, 12, 0, 0, 0, time.UTC)
	if _, _, err := ParseWindow("2026-07-01", now.Format(time.RFC3339), now); !errors.Is(err, ErrInvalidWindow) {
		t.Fatalf("date-only error = %v", err)
	}
	if _, _, err := ParseWindow(now.Add(-366*24*time.Hour).Format(time.RFC3339), now.Format(time.RFC3339), now); !errors.Is(err, ErrInvalidWindow) {
		t.Fatalf("366d error = %v", err)
	}
	from, to, err := ParseWindow(now.Add(-24*time.Hour).Format(time.RFC3339), now.Format(time.RFC3339), now)
	if err != nil || to.Sub(from) != 24*time.Hour {
		t.Fatalf("valid window = %v..%v, %v", from, to, err)
	}
}
