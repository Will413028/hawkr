package timeutil

import (
	"fmt"
	"time"
)

func FormatISO8601(t time.Time) string {
	return t.UTC().Format(time.RFC3339)
}

func ParseISO8601(s string) (time.Time, error) {
	if s == "" {
		return time.Time{}, fmt.Errorf("empty timestamp")
	}
	if t, err := time.Parse(time.RFC3339, s); err == nil {
		return t, nil
	}
	return time.Parse(time.RFC3339Nano, s)
}
