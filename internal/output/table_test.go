package output

import (
	"io"
	"os"
	"strings"
	"testing"
)

// tableOf returns what PrintTable writes to stdout.
func tableOf(t *testing.T, command, rows string) string {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	err = PrintTable(command, []byte(rows))
	_ = w.Close()
	os.Stdout = old
	if err != nil {
		t.Fatal(err)
	}
	out, _ := io.ReadAll(r)
	return string(out)
}

func TestLoginHistoryTable(t *testing.T) {
	out := tableOf(t, "auditlog.login-history", `[{"userId":"u1","userName":"user@example.com",
		"ipAddress":"192.0.2.1","userAgentString":"test","status":"Success","createDT":"2026-01-02T03:04:05Z"}]`)
	for _, want := range []string{"STATUS", "Success", "TIMESTAMP", "2026-01-02T03:04:05Z"} {
		if !strings.Contains(out, want) {
			t.Errorf("the table lacks %q:\n%s", want, out)
		}
	}
	if strings.Contains(out, "LOCATION") {
		t.Errorf("the API gives no location:\n%s", out)
	}
}

func TestBulkExportTable(t *testing.T) {
	out := tableOf(t, "export.bulk.list", `[{"runId":"run-1","exportType":"Report","status":"Done","createdDate":"2026-01-02"}]`)
	for _, want := range []string{"run-1", "Report", "Done", "2026-01-02"} {
		if !strings.Contains(out, want) {
			t.Errorf("the table lacks %q:\n%s", want, out)
		}
	}
}
