package matrixanalysis

import (
	"strings"
	"time"
)

func ParseWindow(rawFrom, rawTo string, evaluatedAt time.Time) (time.Time, time.Time, error) {
	from, err := time.Parse(time.RFC3339, strings.TrimSpace(rawFrom))
	if err != nil {
		return time.Time{}, time.Time{}, ErrInvalidWindow
	}
	to, err := time.Parse(time.RFC3339, strings.TrimSpace(rawTo))
	if err != nil || from.After(to) || to.Sub(from) > 365*24*time.Hour {
		return time.Time{}, time.Time{}, ErrInvalidWindow
	}
	if !evaluatedAt.IsZero() && to.After(evaluatedAt.Add(time.Minute)) {
		return time.Time{}, time.Time{}, ErrInvalidWindow
	}
	return from.UTC(), to.UTC(), nil
}
