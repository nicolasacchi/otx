package commands

import (
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

// A blank identifier must not return the receipts of everybody, nor a blank
// filter every row: they fail before any request.
func TestBlankValuesAreRefused(t *testing.T) {
	for _, tt := range []struct {
		want string
		args []string
	}{
		{"argument 1", []string{"consent", "receipt", "get", ""}},
		{"argument 1", []string{"consent", "receipt", "get", " "}},
		{"--data-subject-id", []string{"consent", "receipt", "list", "--data-subject-id", ""}},
		{"argument 1", []string{"consent", "subject", "get", ""}},
		{"argument 1", []string{"ucpm", "preference", "get", ""}},
		{"argument 1", []string{"user", "get", ""}},
		{"argument 1", []string{"user", "delete", "", "--yes"}},
		{"--user", []string{"auditlog", "login-history", "--user", ""}},
		{"--filter", []string{"user", "list", "--filter", ""}},
		{"--status", []string{"dsar", "request", "list", "--status", ""}},
		{"--vendor", []string{"tprm", "assessment", "list", "--vendor", ""}},
		{"--assignee", []string{"workflow", "task", "list", "--assignee", ""}},
		{"--project", []string{"consent", "purpose", "list", "--project", ""}},
	} {
		_, _, err := runServer(t, func(_ http.ResponseWriter, r *http.Request) {
			t.Errorf("%q: sent %s %s", tt.args, r.Method, r.URL)
		}, tt.args...)
		if !isValidation(err) || !strings.Contains(err.Error(), tt.want+" is blank") || !strings.Contains(err.Error(), "shell variable") {
			t.Errorf("%q: err = %v", tt.args, err)
		}
	}
}

func TestBlankValuesThatStayValid(t *testing.T) {
	if err := refuseBlank(&cobra.Command{Use: cobra.ShellCompRequestCmd}, []string{""}); err != nil {
		t.Errorf("shell completion: err = %v", err)
	}
	args := []string{"consent", "receipt", "list", "--jq", "", "--client-id", ""}
	if _, _, err := runServer(t, func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"content":[]}`)
	}, args...); err != nil {
		t.Errorf("%q: err = %v", args, err)
	}
}
