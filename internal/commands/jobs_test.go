package commands

import (
	"cmp"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/nicolasacchi/otx/internal/client"
	"github.com/tidwall/gjson"
)

func TestJobsThatDoNotCompleteFail(t *testing.T) {
	out := filepath.Join(t.TempDir(), "out.csv")
	for _, args := range []string{
		"export poll j1",
		"discovery poll j1",
		"dsar poll j1",
		"export bulk create --type CONSENT_RECEIPTS --from 2026-05-01 --to 2026-05-19 --await --confirm --out " + out,
	} {
		for state, ok := range map[string]bool{
			"COMPLETED": true, "Completed": true,
			"FAILED": false, "Cancelled": false, "CANCELED": false, "REJECTED": false, "Expired": false,
		} {
			dsar := strings.HasPrefix(args, "dsar")
			if state == "REJECTED" && !dsar || state == "Expired" && dsar || ok && strings.Contains(args, "--out") {
				continue // not a final state there, or needs the download fixture
			}
			downloads := 0
			stdout, _, err := runServer(t, func(w http.ResponseWriter, r *http.Request) {
				if strings.Contains(r.URL.Path, "/download") {
					downloads++
				}
				w.Header().Set("Content-Type", "application/json")
				_, _ = w.Write([]byte(`{"runId":"j1","status":"` + state + `","stage":"` + state + `"}`))
			}, strings.Fields(args)...)
			if got := gjson.Get(stdout, "status").String(); got != state {
				t.Errorf("%s, %s: the job is not on stdout: %q", args, state, stdout)
			}
			var apiErr *client.APIError
			failed := errors.As(err, &apiErr) && apiErr.ExitCode() == 1 && apiErr.Printed
			if ok && err != nil || !ok && !failed {
				t.Errorf("%s, %s: err = %#v", args, state, err)
			}
			if downloads > 0 {
				t.Errorf("%s, %s: a failed job was downloaded", args, state)
			}
		}
	}
	if _, err := os.Stat(out); err == nil {
		t.Error("a failed export wrote its output file")
	}
}

func TestTimingFlag(t *testing.T) {
	calls := 0
	h := func(w http.ResponseWriter, r *http.Request) {
		if calls++; calls == 1 {
			w.WriteHeader(http.StatusUnauthorized) // retried once: two lines
			return
		}
		writeRows(w, `"totalElements":1`, "content", 0, 1)
	}
	_, stderr, err := runServer(t, h, "auditlog", "login-history", "--user", "secret-user", "--timing")
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(stderr, "timing: GET ") != 2 || !strings.Contains(stderr, "/api/access/v1/login-history 401 ") ||
		!strings.Contains(stderr, "/api/access/v1/login-history 200 ") || strings.Contains(stderr, "secret-user") {
		t.Errorf("stderr = %q", stderr)
	}
	if _, stderr, _ = runServer(t, h, "auditlog", "login-history"); stderr != "" {
		t.Errorf("without --timing stderr = %q", stderr)
	}
}

func TestPersonalIdentifiersAreNotPrinted(t *testing.T) {
	const zero = "00000000-0000-0000-0000-000000000000"
	t.Chdir(t.TempDir())
	if err := os.WriteFile("b.json", []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, args := range []string{
		"consent subject get jane@example.com",
		"consent receipt get customer-4711",
		"ucpm subject get customer-4711",
		"ucpm preference get customer-4711",
		"attach subject-zip customer-4711",
		"ucpm subject create --file b.json --data-subject-id customer-4711 --yes",
		"ucpm preference update --file b.json --data-subject-id customer-4711 --yes --preference-center " + zero,
		"ucpm subject create --file b.json --data-subject-id customer-4711 --dry-run",
		"ucpm preference update --file b.json --data-subject-id customer-4711 --dry-run --preference-center " + zero,
	} {
		stdout, stderr, err := runServer(t, func(w http.ResponseWriter, r *http.Request) {
			id := cmp.Or(r.Header.Get("identifier"), r.Header.Get("dataSubjectIdentifier"), filepath.Base(filepath.Dir(r.URL.Path)))
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadRequest)
			_, _ = fmt.Fprintf(w, `{"message":"unknown subject %s"}`, id)
		}, append(strings.Fields(args), "--timing", "--verbose")...)
		if err == nil {
			t.Fatalf("%s: no error", args)
		}
		all := stdout + stderr + err.Error()
		if strings.Contains(all, "jane") || strings.Contains(all, "4711") || !strings.Contains(all, "***REDACTED***") {
			t.Errorf("%s: %s", args, all)
		}
	}
}

func TestSubjectZipTakesTheIDFromEither(t *testing.T) {
	t.Chdir(t.TempDir())
	for args, want := range map[string]string{
		"s1":                        "s1",
		"--data-subject-id s2":      "s2",
		"s3 --data-subject-id s3":   "s3",
		"":                          "",
		"s4 --data-subject-id else": "",
	} {
		path := ""
		_, _, err := runServer(t, func(w http.ResponseWriter, r *http.Request) {
			path = r.URL.Path
			_, _ = w.Write([]byte("PK"))
		}, append([]string{"attach", "subject-zip"}, strings.Fields(args)...)...)
		if want == "" {
			if !isValidation(err) || path != "" {
				t.Errorf("%q: err = %v, path = %q", args, err, path)
			}
			continue
		}
		if err != nil || path != "/rest/api/preferences/v1/datasubjects/"+want+"/attachments" {
			t.Errorf("%q: err = %v, path = %q", args, err, path)
		}
		if _, err := os.Stat("subject-" + want + ".zip"); err != nil {
			t.Errorf("%q: %v", args, err)
		}
	}
}

func TestScopeGrantHasNoTargetFlag(t *testing.T) {
	if scopeGrantCmd.Flag("target") != nil {
		t.Error("--target was never sent; it must not be offered")
	}
}
