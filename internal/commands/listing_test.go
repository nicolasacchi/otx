package commands

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// runServer drives the real root command against h and returns stdout, stderr
// and the command error.
func runServer(t *testing.T, h http.HandlerFunc, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	return runServerAs(t, "test-key", h, args...)
}

// runServerAs is runServer with another API key; "" makes otx ask for a token.
func runServerAs(t *testing.T, apiKey string, h http.HandlerFunc, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	srv := httptest.NewServer(h)
	defer srv.Close()
	t.Setenv("OTX_API_KEY", apiKey)
	dir := t.TempDir()
	oldOut, oldErr := os.Stdout, os.Stderr
	os.Stdout, _ = os.Create(filepath.Join(dir, "out"))
	os.Stderr, _ = os.Create(filepath.Join(dir, "err"))
	resetFlags(rootCmd)
	rootCmd.SetArgs(append(args, "--base-url", srv.URL))
	err = rootCmd.Execute()
	_ = os.Stdout.Close()
	_ = os.Stderr.Close()
	os.Stdout, os.Stderr = oldOut, oldErr
	o, _ := os.ReadFile(filepath.Join(dir, "out"))
	e, _ := os.ReadFile(filepath.Join(dir, "err"))
	return string(o), string(e), err
}

func rowCount(t *testing.T, stdout string) int {
	t.Helper()
	var rows []json.RawMessage
	if err := json.Unmarshal([]byte(stdout), &rows); err != nil {
		t.Fatalf("stdout is not an array: %v: %q", err, stdout)
	}
	return len(rows)
}

func writeRows(w http.ResponseWriter, envelope, key string, from, to int) {
	rows := []string{}
	for i := from; i < to; i++ {
		rows = append(rows, fmt.Sprintf(`{"id":"%d"}`, i))
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = fmt.Fprintf(w, `{%s,%q:[%s]}`, envelope, key, strings.Join(rows, ","))
}

func scimServer(total int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		start, _ := strconv.Atoi(r.URL.Query().Get("startIndex"))
		count, _ := strconv.Atoi(r.URL.Query().Get("count"))
		writeRows(w, fmt.Sprintf(`"totalResults":%d`, total), "Resources", start-1, min(start-1+count, total))
	}
}

// pageServer pages with its own size, whatever the caller asks for.
func pageServer(total, size int) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		writeRows(w, fmt.Sprintf(`"totalElements":%d,"totalPages":%d,"number":%d`, total, (total+size-1)/size, page),
			"content", page*size, min((page+1)*size, total))
	}
}

func TestListLimits(t *testing.T) {
	for _, agent := range []string{"", "1"} {
		t.Setenv("CLAUDECODE", agent)
		for _, tc := range []struct {
			flags string
			rows  int
			note  string
		}{
			{"", 50, "showing 50 of 300 rows"},
			{"--limit 5", 5, "showing 5 of 300 rows"},
			{"--limit 5 --quiet", 5, ""},
			{"--limit 200", 200, "showing 200 of 300 rows"},
			{"--limit 500", 300, ""},
			{"--limit 0", 300, ""},
			{"--rows 0", 300, ""},
			{"--rows 120", 120, "showing 120 of 300 rows"},
			{"--limit 300", 300, ""},
		} {
			for cmd, h := range map[string]http.HandlerFunc{
				"user list":         scimServer(300),
				"risk it-risk list": pageServer(300, 50),
				"export bulk list":  pageServer(300, 20),
			} {
				stdout, stderr, err := runServer(t, h, append(strings.Fields(cmd), strings.Fields(tc.flags)...)...)
				if err != nil {
					t.Fatalf("%s %s: %v", cmd, tc.flags, err)
				}
				if got := rowCount(t, stdout); got != tc.rows {
					t.Errorf("agent=%q %s %s: %d rows, want %d", agent, cmd, tc.flags, got, tc.rows)
				}
				if tc.note == "" && stderr != "" || !strings.Contains(stderr, tc.note) {
					t.Errorf("agent=%q %s %s: stderr = %q, want %q", agent, cmd, tc.flags, stderr, tc.note)
				}
			}
		}
	}
}

// A server page smaller than the size asked for is not the end of the list.
func TestListFollowsSmallerServerPages(t *testing.T) {
	stdout, stderr, err := runServer(t, pageServer(45, 20), "risk", "it-risk", "list")
	if err != nil || rowCount(t, stdout) != 45 || stderr != "" {
		t.Errorf("rows = %d, stderr = %q, err = %v; want 45 rows and no note", rowCount(t, stdout), stderr, err)
	}
}

// envelopeServer pages with its own size and puts the paging data where
// envelope says; envelope gets the number of rows and of pages.
func envelopeServer(total, size int, envelope func(rows, pages int) string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		page, _ := strconv.Atoi(r.URL.Query().Get("page"))
		writeRows(w, envelope(total, (total+size-1)/size), "data", min(page*size, total), min((page+1)*size, total))
	}
}

func TestListPagingEnvelopes(t *testing.T) {
	resultsOnly := func(rows, _ int) string { return fmt.Sprintf(`"page":0,"size":20,"totalResults":%d`, rows) }
	metaPage := func(rows, pages int) string {
		return fmt.Sprintf(`"meta":{"page":{"number":0,"size":50,"totalElements":%d,"totalPages":%d}}`, rows, pages)
	}
	nestedPage := func(rows, pages int) string {
		return fmt.Sprintf(`"page":{"totalElements":%d,"totalPages":%d}`, rows, pages)
	}
	const inventory = "datamap inventory list --type vendor"
	for _, tc := range []struct {
		name string
		h    http.HandlerFunc
		args string
		rows int
		note string // the whole of stderr when empty, else a part
	}{
		{"total without totalPages, all rows", envelopeServer(120, 20, resultsOnly), "risk it-risk list --rows 0", 120, ""},
		{"total without totalPages, default limit", envelopeServer(120, 20, resultsOnly), "risk it-risk list", 50, "showing 50 of 120 rows, more exist; use --limit N"},
		{"meta.page, exactly one page", envelopeServer(50, 50, metaPage), inventory, 50, ""},
		{"meta.page, default limit", envelopeServer(120, 50, metaPage), inventory, 50, "showing 50 of 120 rows"},
		{"meta.page, vendors", envelopeServer(120, 50, metaPage), "tprm vendor list", 50, "showing 50 of 120 rows"},
		{"meta.page, smaller server page", envelopeServer(120, 20, metaPage), inventory + " --rows 0", 120, ""},
		{"page object, smaller server page", envelopeServer(120, 20, nestedPage), "risk it-risk list --rows 0", 120, ""},
		{"meta.page, one request", envelopeServer(120, 20, metaPage), "webhook list", 20, "showing 20 of 120 rows; this command reads only the first page"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stdout, stderr, err := runServer(t, tc.h, strings.Fields(tc.args)...)
			if err != nil {
				t.Fatal(err)
			}
			if got := rowCount(t, stdout); got != tc.rows {
				t.Errorf("%d rows, want %d", got, tc.rows)
			}
			if tc.note == "" && stderr != "" || !strings.Contains(stderr, tc.note) {
				t.Errorf("stderr = %q, want %q", stderr, tc.note)
			}
		})
	}
}

// A slice response has no total, only whether this is the last page.
func TestSliceListReportsOtherPages(t *testing.T) {
	for last, note := range map[string]string{
		"false": "note: showing 20 rows, more exist; this command reads only the first page\n",
		"true":  "",
	} {
		stdout, stderr, err := runServer(t, func(w http.ResponseWriter, _ *http.Request) {
			writeRows(w, `"number":0,"size":20,"last":`+last, "content", 0, 20)
		}, "webhook", "list")
		if err != nil || rowCount(t, stdout) != 20 || stderr != note {
			t.Errorf("last=%s: rows = %d, stderr = %q, err = %v; want note %q", last, rowCount(t, stdout), stderr, err, note)
		}
	}
}

// An endpoint that ignores the page parameter must not give duplicates or loop.
func TestListStopsWhenPageIsIgnored(t *testing.T) {
	stdout, stderr, err := runServer(t, func(w http.ResponseWriter, _ *http.Request) {
		writeRows(w, `"totalElements":45,"totalPages":3`, "content", 0, 20)
	}, "risk", "it-risk", "list", "--limit", "0")
	if err != nil || rowCount(t, stdout) != 20 || !strings.Contains(stderr, "showing 20 of 45 rows") || strings.Contains(stderr, "--rows 0") {
		t.Errorf("stdout = %d rows, stderr = %q, err = %v", rowCount(t, stdout), stderr, err)
	}
}

func TestSinglePageListReportsOtherPages(t *testing.T) {
	stdout, stderr, err := runServer(t, pageServer(45, 20), "webhook", "list")
	if err != nil || rowCount(t, stdout) != 20 || !strings.Contains(stderr, "showing 20 of 45 rows") {
		t.Errorf("stdout = %d rows, stderr = %q, err = %v", rowCount(t, stdout), stderr, err)
	}
}

func TestConsentGroupListEndpoint(t *testing.T) {
	for _, cmd := range []string{"consent group list", "ucpm consent-group list"} {
		stdout, _, err := runServer(t, func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			if r.Method != http.MethodGet || r.URL.Path != "/api/consent/v2/consent-groups" {
				w.WriteHeader(http.StatusNotFound)
				_, _ = io.WriteString(w, `{"message":"No endpoint"}`)
				return
			}
			_, _ = io.WriteString(w, `{"content":[{"consentGroupId":"g1","name":"Newsletter","externalName":"newsletter"}],"totalPages":1,"totalElements":1,"number":0}`)
		}, strings.Fields(cmd)...)
		if err != nil || !strings.Contains(stdout, `"consentGroupId": "g1"`) {
			t.Errorf("%s: stdout = %q, err = %v", cmd, stdout, err)
		}
	}
}

// A config file that exists but does not parse must never be replaced: it still
// holds the user's credentials.
func TestConfigRefusesUnparsableFile(t *testing.T) {
	const broken = "[projects.old]\nclient_id = \"id\"\nclient_secret = \"keep-this-secret\"\nbase_url = \"unclosed\n"
	for _, args := range [][]string{
		{"config", "add", "new", "--client-id", "a", "--client-secret", "b"},
		{"config", "use", "old"},
		{"config", "remove", "old"},
		{"config", "list"},
		{"config", "current"},
	} {
		home := t.TempDir()
		t.Setenv("HOME", home)
		path := filepath.Join(home, ".config", "otx", "config.toml")
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(broken), 0o600); err != nil {
			t.Fatal(err)
		}
		resetFlags(rootCmd)
		rootCmd.SetArgs(args)
		err := rootCmd.Execute()
		if err == nil || !strings.Contains(err.Error(), "cannot read "+path) {
			t.Errorf("%v: err = %v, want a parse error that names the file", args, err)
		} else if strings.Contains(err.Error(), "keep-this-secret") {
			t.Errorf("%v: the error shows a secret: %v", args, err)
		}
		if after, _ := os.ReadFile(path); string(after) != broken {
			t.Errorf("%v: the file was changed", args)
		}
	}
}

func TestConfigAddCreatesFirstFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	resetFlags(rootCmd)
	rootCmd.SetArgs([]string{"config", "add", "new", "--client-id", "a", "--client-secret", "b"})
	if err := rootCmd.Execute(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(home, ".config", "otx", "config.toml")); err != nil {
		t.Error(err)
	}
}
