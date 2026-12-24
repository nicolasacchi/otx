package timeparse

import (
	"testing"
	"time"
)

func TestParse(t *testing.T) {
	now := time.Date(2026, 5, 19, 12, 0, 0, 0, time.FixedZone("CEST", 7200))
	for in, want := range map[string]string{
		"":                          "2026-05-19T10:00:00Z",
		"now":                       "2026-05-19T10:00:00Z",
		"90m":                       "2026-05-19T08:30:00Z",
		"7d":                        "2026-05-12T10:00:00Z",
		"now-2h":                    "2026-05-19T08:00:00Z",
		"now-7d":                    "2026-05-12T10:00:00Z",
		"now+1d":                    "2026-05-20T10:00:00Z",
		"2026-05-01":                "2026-05-01T00:00:00Z",
		"2026-05-01T10:00:00+02:00": "2026-05-01T08:00:00Z",
		"1747652400":                "2025-05-19T11:00:00Z",
		"1747652400000":             "2025-05-19T11:00:00Z",
	} {
		got, err := Parse(in, now)
		if err != nil || got.Format(time.RFC3339) != want {
			t.Errorf("Parse(%q) = %s, %v; want %s", in, got.Format(time.RFC3339), err, want)
		}
	}
	for _, in := range []string{"yesterday", "now-", "now-xd", "2026-13-01", "12"} {
		if got, err := Parse(in, now); err == nil {
			t.Errorf("Parse(%q) = %s, want an error", in, got)
		}
	}
}
