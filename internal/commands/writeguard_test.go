package commands

import (
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/nicolasacchi/otx/internal/client"
	"github.com/nicolasacchi/otx/internal/config"
	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// readOnlyPosts lists the commands that legitimately POST without being
// writes (search / aggregate / query endpoints). Keyed by command path.
var readOnlyPosts = map[string][]string{
	"otx esg metric list":      {"/api/esg-management/v1/metrics/metric-details"},
	"otx consent receipt list": {"/api/consent/v2/receipts"},
	"otx consent receipt get":  {"/api/consent/v2/receipts"},
	"otx overview":             {"/api/consent/v2/receipts", "/api/incident/v1/incidents/search"},
	"otx incident list":        {"/api/incident/v1/incidents/search"},
	"otx risk it-risk list":    {"/api/risk/v2/risks/pages"},
	"otx assessment risk list": {"/api/risk/v2/risks/ASSESSMENT/x/risks"},
	"otx audit workpaper list": {"/api/audit-management/v1/audit-workpapers/pages"},
	"otx audit plan list":      {"/api/audit-management/v1/audits/pages"},
}

// flagHints supplies the minimum input a command needs to get as far as its
// write call (files, required flags).
var flagHints = map[string][]string{
	"otx dsar stage update":            {"--stage", "COMPLETE"},
	"otx incident workflow-advance":    {"--to", "CLOSED"},
	"otx user group add-user":          {"--user-ids", "a,b"},
	"otx user group remove-user":       {"--user-ids", "a,b"},
	"otx role assign":                  {"--user", "u", "--org", "o"},
	"otx role revoke":                  {"--user", "u", "--org", "o"},
	"otx org delete":                   {"--target", "t"},
	"otx attach upload":                {"--ref", "r"},
	"otx assessment link add":          {"--to", "a"},
	"otx assessment link list":         {"--reference-type", "INVENTORY"},
	"otx assessment attachment upload": {"--section", "s", "--question", "q"},
	"otx dsar request create":          {"--template", "t"},
	"otx ucpm preference update":       {"--preference-center", "p", "--data-subject-id", "d"},
	"otx ucpm subject create":          {"--data-subject-id", "d"},
	"otx auditlog activity search":     {"--user", "u"},
	"otx export bulk create":           {"--type", "CONSENT_RECEIPTS", "--from", "2026-11-01", "--to", "2026-11-10"},
}

type recordedReq struct{ method, path string }

type fakeRT struct {
	mu   sync.Mutex
	reqs []recordedReq
}

func (f *fakeRT) RoundTrip(r *http.Request) (*http.Response, error) {
	f.mu.Lock()
	f.reqs = append(f.reqs, recordedReq{r.Method, r.URL.Path})
	f.mu.Unlock()
	return &http.Response{
		StatusCode: 200,
		Header:     http.Header{"Content-Type": []string{"application/json"}},
		Body:       io.NopCloser(strings.NewReader(`{"status":"COMPLETED","stage":"COMPLETED","state":"COMPLETED","taskName":"t"}`)),
		Request:    r,
	}, nil
}

func leafCommands(c *cobra.Command, out *[]*cobra.Command) {
	subs := c.Commands()
	if len(subs) == 0 {
		if c.RunE != nil || c.Run != nil {
			*out = append(*out, c)
		}
		return
	}
	for _, s := range subs {
		if s.Name() == "help" || s.Name() == "completion" {
			continue
		}
		leafCommands(s, out)
	}
}

func resetFlags(c *cobra.Command) {
	reset := func(f *pflag.Flag) {
		if f.Value.Type() == "stringSlice" || f.Value.Type() == "stringArray" {
			_ = f.Value.(pflag.SliceValue).Replace(nil)
		} else {
			_ = f.Value.Set(f.DefValue)
		}
		f.Changed = false
	}
	c.Flags().VisitAll(reset)
	c.PersistentFlags().VisitAll(reset)
	for _, s := range c.Commands() {
		resetFlags(s)
	}
}

type runResult struct {
	err  error
	reqs []recordedReq
}

// runLeaf executes one leaf command through the real cobra tree against a fake
// transport, so nothing leaves the process.
func runLeaf(t *testing.T, leaf *cobra.Command, extra ...string) runResult {
	t.Helper()
	rt := &fakeRT{}
	client.Transport = rt
	defer func() { client.Transport = nil }()

	argv := strings.Fields(leaf.CommandPath())[1:]
	for n := 0; n <= 4; n++ {
		args := make([]string, n)
		for i := range args {
			args[i] = "x"
		}
		if leaf.ValidateArgs(args) == nil {
			argv = append(argv, args...)
			break
		}
	}
	file := filepath.Join(t.TempDir(), "body.json")
	if err := os.WriteFile(file, []byte(`{}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if leaf.Flag("file") != nil {
		argv = append(argv, "--file", file)
	}
	if hint, ok := flagHints[leaf.CommandPath()]; ok {
		argv = append(argv, hint...)
	} else if strings.HasPrefix(leaf.CommandPath(), "otx datamap ") && leaf.Flag("type") != nil {
		argv = append(argv, "--type", "vendor")
	}
	argv = append(argv, "--base-url", "https://otx.invalid", "--json")
	argv = append(argv, extra...)

	resetFlags(rootCmd)
	rootCmd.SetArgs(argv)
	rootCmd.SetOut(io.Discard)
	rootCmd.SetErr(io.Discard)
	err := rootCmd.Execute()
	rt.mu.Lock()
	defer rt.mu.Unlock()
	return runResult{err: err, reqs: append([]recordedReq(nil), rt.reqs...)}
}

func treeEnv(t *testing.T) {
	t.Helper()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("OTX_API_KEY", "test-key")
	t.Setenv("OTX_CLIENT_ID", "")
	t.Setenv("OTX_CLIENT_SECRET", "")
	t.Setenv("OTX_BASE_URL", "")
	t.Chdir(t.TempDir())
	devnull, err := os.OpenFile(os.DevNull, os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	orig := os.Stdout
	os.Stdout = devnull
	t.Cleanup(func() { os.Stdout = orig; devnull.Close() })
}

func isStateChanging(cmdPath string, r recordedReq) bool {
	switch r.method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	}
	return r.method != http.MethodPost || !slices.Contains(readOnlyPosts[cmdPath], r.path)
}

func writeLocked(err error) bool {
	var apiErr *client.APIError
	return errors.As(err, &apiErr) && apiErr.Kind == "write_locked" && apiErr.ExitCode() == 6
}

func TestWriteGuardAcrossCommandTree(t *testing.T) {
	treeEnv(t)
	var leaves []*cobra.Command
	leafCommands(rootCmd, &leaves)
	if len(leaves) < 80 {
		t.Fatalf("only %d leaf commands found; tree walk is broken", len(leaves))
	}

	var attempted []string // commands that tried a write under --confirm --dry-run
	var mu sync.Mutex
	var current string
	client.OnDryRunWrite = func(method, rawURL string) {
		mu.Lock()
		attempted = append(attempted, current)
		mu.Unlock()
	}
	defer func() { client.OnDryRunWrite = nil }()

	writeSet := map[string]bool{}
	for _, leaf := range leaves {
		path := leaf.CommandPath()

		// Pass 1: --confirm --dry-run must never send a state-changing request.
		mu.Lock()
		current, attempted = path, nil
		mu.Unlock()
		res := runLeaf(t, leaf, "--confirm", "--dry-run")
		for _, r := range res.reqs {
			if isStateChanging(path, r) {
				t.Errorf("%s: --dry-run sent %s %s", path, r.method, r.path)
			}
		}
		mu.Lock()
		if len(attempted) > 0 {
			writeSet[path] = true
			if res.err != nil && !errors.Is(res.err, client.ErrDryRun) {
				t.Errorf("%s: dry-run write returned %v, want ErrDryRun", path, res.err)
			}
		}
		mu.Unlock()

		// Pass 2: without --confirm no state-changing request may be sent, and
		// a command that writes must fail with write_locked before any request.
		res = runLeaf(t, leaf)
		for _, r := range res.reqs {
			if isStateChanging(path, r) {
				t.Errorf("%s: sent %s %s without --confirm", path, r.method, r.path)
			}
		}
		if writeSet[path] {
			if !writeLocked(res.err) {
				t.Errorf("%s: want write_locked (exit 6) without --confirm, got %v", path, res.err)
			}
			if len(res.reqs) != 0 {
				t.Errorf("%s: %d request(s) sent without --confirm", path, len(res.reqs))
			}
		} else if writeLocked(res.err) {
			t.Errorf("%s: write_locked but no write seen under --dry-run; add a flagHints entry", path)
		}

		// --dry-run alone must preview (ErrDryRun, nothing sent), not write_locked.
		if writeSet[path] {
			res = runLeaf(t, leaf, "--dry-run")
			if !errors.Is(res.err, client.ErrDryRun) {
				t.Errorf("%s: --dry-run alone: err=%v, want ErrDryRun", path, res.err)
			}
			for _, r := range res.reqs {
				if isStateChanging(path, r) {
					t.Errorf("%s: --dry-run alone sent %s %s", path, r.method, r.path)
				}
			}
		}

		// --yes must behave exactly like --confirm.
		if writeSet[path] {
			res = runLeaf(t, leaf, "--yes", "--dry-run")
			if !errors.Is(res.err, client.ErrDryRun) || slices.ContainsFunc(res.reqs, func(r recordedReq) bool { return isStateChanging(path, r) }) {
				t.Errorf("%s: --yes --dry-run: err=%v reqs=%v", path, res.err, res.reqs)
			}
		}
	}

	names := make([]string, 0, len(writeSet))
	for n := range writeSet {
		names = append(names, n)
	}
	sort.Strings(names)
	t.Logf("%d leaf commands, %d write commands verified", len(leaves), len(names))
	if len(names) < 40 {
		t.Errorf("only %d write commands reached their write: %v", len(names), names)
	}
}

func TestReadOnlyPostsStillRunUnderDryRun(t *testing.T) {
	treeEnv(t)
	var leaves []*cobra.Command
	leafCommands(rootCmd, &leaves)
	seen := 0
	for _, leaf := range leaves {
		want, ok := readOnlyPosts[leaf.CommandPath()]
		if !ok {
			continue
		}
		res := runLeaf(t, leaf, "--dry-run")
		for _, path := range want {
			if !slices.Contains(res.reqs, recordedReq{http.MethodPost, path}) {
				t.Errorf("%s: read-only POST %s was not sent under --dry-run (err=%v reqs=%v)", leaf.CommandPath(), path, res.err, res.reqs)
			}
		}
		seen++
	}
	if seen != len(readOnlyPosts) {
		t.Errorf("exercised %d of %d read-only POST commands", seen, len(readOnlyPosts))
	}
}

func TestAuditWorkpaperListRejectsNonObjectFile(t *testing.T) {
	treeEnv(t)
	file := filepath.Join(t.TempDir(), "arr.json")
	if err := os.WriteFile(file, []byte(`[1,2]`), 0o600); err != nil {
		t.Fatal(err)
	}
	resetFlags(rootCmd)
	rootCmd.SetArgs([]string{"audit", "workpaper", "list", "--file", file, "--dry-run", "--base-url", "https://otx.invalid"})
	rootCmd.SetOut(io.Discard)
	rootCmd.SetErr(io.Discard)
	rt := &fakeRT{}
	client.Transport = rt
	defer func() { client.Transport = nil }()
	err := rootCmd.Execute()
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) || apiErr.Kind != "validation" {
		t.Fatalf("err = %v, want validation APIError (not a panic)", err)
	}
	if len(rt.reqs) != 0 {
		t.Fatalf("sent %d requests for an invalid filter file", len(rt.reqs))
	}
}

func TestConfigWritesHonourDryRun(t *testing.T) {
	treeEnv(t)
	cfgPath := config.ConfigPath()
	cases := [][]string{
		{"config", "add", "demo", "--api-key", "secret-value", "--base-url", "https://otx.invalid", "--dry-run"},
		{"config", "remove", "demo", "--dry-run"},
		{"config", "use", "demo", "--dry-run"},
	}
	for _, args := range cases {
		resetFlags(rootCmd)
		rootCmd.SetArgs(args)
		rootCmd.SetOut(io.Discard)
		rootCmd.SetErr(io.Discard)
		err := Execute()
		if err != nil {
			t.Errorf("%v: err = %v, want nil (dry-run exits 0)", args, err)
		}
		if _, statErr := os.Stat(cfgPath); !os.IsNotExist(statErr) {
			t.Fatalf("%v: config file exists after dry-run (stat err=%v)", args, statErr)
		}
	}
}

func TestESGMetricListRejectsNonObjectFile(t *testing.T) {
	treeEnv(t)
	file := filepath.Join(t.TempDir(), "arr.json")
	if err := os.WriteFile(file, []byte(`[1,2]`), 0o600); err != nil {
		t.Fatal(err)
	}
	resetFlags(rootCmd)
	rootCmd.SetArgs([]string{"esg", "metric", "list", "--file", file, "--base-url", "https://otx.invalid"})
	rootCmd.SetOut(io.Discard)
	rootCmd.SetErr(io.Discard)
	rt := &fakeRT{}
	client.Transport = rt
	defer func() { client.Transport = nil }()
	err := rootCmd.Execute()
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) || apiErr.Kind != "validation" {
		t.Fatalf("err = %v, want validation APIError (not a panic)", err)
	}
	if len(rt.reqs) != 0 {
		t.Fatalf("sent %d requests for an invalid filter file", len(rt.reqs))
	}
}
