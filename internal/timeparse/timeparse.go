// Package timeparse converts user-supplied time strings into a UTC time.
// Accepted forms:
//
//	"" / "now"      → current time
//	"5m" / "1h" / "7d" → relative past offset
//	"now-2h" / "now-7d" → relative past offset (explicit form)
//	date             → "2026-05-19", 00:00 UTC
//	RFC3339          → "2026-05-19T10:00:00Z"
//	epoch (seconds)  → "1747652400"
//	epoch (millis)   → "1747652400000"
package timeparse

import (
	"fmt"
	"strconv"
	"strings"
	"time"
)

// duration is time.ParseDuration plus whole days ("7d").
func duration(s string) (time.Duration, error) {
	if n, ok := strings.CutSuffix(s, "d"); ok {
		if days, err := strconv.Atoi(n); err == nil {
			return time.Duration(days) * 24 * time.Hour, nil
		}
	}
	return time.ParseDuration(s)
}

// Parse returns the UTC time for the given expression, relative to now.
func Parse(expr string, now time.Time) (time.Time, error) {
	now = now.UTC()
	s := strings.TrimSpace(expr)
	if s == "" || s == "now" {
		return now, nil
	}
	if strings.HasPrefix(s, "now-") {
		d, err := duration(strings.TrimPrefix(s, "now-"))
		if err != nil {
			return time.Time{}, fmt.Errorf("invalid duration in %q: %w", s, err)
		}
		return now.Add(-d), nil
	}
	if strings.HasPrefix(s, "now+") {
		d, err := duration(strings.TrimPrefix(s, "now+"))
		if err != nil {
			return time.Time{}, fmt.Errorf("invalid duration in %q: %w", s, err)
		}
		return now.Add(d), nil
	}
	// Bare durations interpreted as past offset.
	if d, err := duration(s); err == nil {
		return now.Add(-d), nil
	}
	// Try RFC3339 (with and without sub-second).
	for _, layout := range []string{time.RFC3339Nano, time.RFC3339, "2006-01-02"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t.UTC(), nil
		}
	}
	// Epoch.
	if v, err := strconv.ParseInt(s, 10, 64); err == nil {
		switch {
		case v > 1e12: // millis
			return time.UnixMilli(v).UTC(), nil
		case v > 1e9: // seconds
			return time.Unix(v, 0).UTC(), nil
		}
	}
	return time.Time{}, fmt.Errorf("unrecognized time expression: %q", expr)
}
