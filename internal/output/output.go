package output

import (
	"encoding/json"
	"fmt"
	"os"
	"strconv"

	"golang.org/x/term"
)

// IsJSON returns true if output should be JSON (non-TTY, --json flag, or --jq set).
func IsJSON(jsonFlag bool, jqFilter string) bool {
	if jsonFlag || jqFilter != "" {
		return true
	}
	return !term.IsTerminal(int(os.Stdout.Fd()))
}

// PrintData outputs data as JSON or table depending on context.
func PrintData(command string, data json.RawMessage, jsonMode bool, jqFilter string) error {
	if !jsonMode {
		if err := PrintTable(command, data); err == nil {
			return nil
		}
	}

	if jqFilter != "" {
		filtered, err := ApplyFilter(data, jqFilter)
		if err != nil {
			return err
		}
		data = filtered
	}

	return printJSON(data)
}

// PrintError outputs the structured error envelope to stdout. Stderr lines
// (human message + hint) are written separately by main.go.
func PrintError(detail string, kind string, status int, hint string) {
	PrintErrorFull(detail, kind, status, hint, "", "")
}

// PrintErrorFull is PrintError plus the vendor error code and trace id.
func PrintErrorFull(detail string, kind string, status int, hint, code, traceID string) {
	envelope := map[string]any{
		"ok": false,
		"error": map[string]any{
			"kind":   kind,
			"status": status,
			"detail": detail,
		},
	}
	if hint != "" {
		envelope["error"].(map[string]any)["hint"] = hint
	}
	if code != "" {
		envelope["error"].(map[string]any)["code"] = code
	}
	if traceID != "" {
		envelope["error"].(map[string]any)["traceId"] = traceID
	}
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(envelope)
}

func printJSON(data json.RawMessage) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(data); err != nil {
		return fmt.Errorf("json encode: %w", err)
	}
	return nil
}

// PrintJSONValue prints any Go value as formatted JSON.
func PrintJSONValue(v any) error {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		return fmt.Errorf("json encode: %w", err)
	}
	return nil
}

// Itoa is a tiny strconv wrapper used by command files to keep imports lean.
func Itoa(n int) string { return strconv.Itoa(n) }
