package commands

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/nicolasacchi/otx/internal/timeparse"
	"github.com/spf13/cobra"
	"github.com/tidwall/gjson"
)

// addTimeRangeFlags adds --from and --to. Only the commands that send them have
// them, so the others refuse them instead of ignoring them.
func addTimeRangeFlags(cmds ...*cobra.Command) {
	for _, c := range cmds {
		c.Flags().StringVar(&fromFlag, "from", "", "Time range start (e.g. 1h, 7d, now-2h, 2026-05-19 = 00:00 UTC, RFC3339, epoch)")
		c.Flags().StringVar(&toFlag, "to", "", "Time range end, same forms (default: now)")
	}
}

// timeRange reads --from and --to. A bound that was not given is zero, but
// --from alone ends now.
func timeRange() (from, to time.Time, err error) {
	now := time.Now()
	if fromFlag != "" {
		if from, err = timeparse.Parse(fromFlag, now); err != nil {
			return from, to, validationErr("--from: %v", err)
		}
		to = now.UTC()
	}
	if toFlag != "" {
		if to, err = timeparse.Parse(toFlag, now); err != nil {
			return from, to, validationErr("--to: %v", err)
		}
	}
	if from.After(to) {
		return from, to, validationErr("--from (%s) is after --to (%s)", apiTime(from), apiTime(to))
	}
	return from, to, nil
}

// apiTime formats a time as OneTrust documents it (YYYY-MM-DDTHH:MM:SSZ); the
// zero time gives "".
func apiTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	return t.UTC().Format("2006-01-02T15:04:05Z")
}

// rowTime reads a time of an API row. OneTrust writes some without a time zone:
// they are UTC.
func rowTime(row json.RawMessage, field string) (time.Time, error) {
	s := gjson.GetBytes(row, field).String()
	for _, layout := range []string{time.RFC3339, "2006-01-02T15:04:05"} {
		if t, err := time.Parse(layout, s); err == nil {
			return t, nil
		}
	}
	return time.Time{}, fmt.Errorf("the API gave a row without a readable %s (%q), so the time range cannot be applied", field, s)
}
