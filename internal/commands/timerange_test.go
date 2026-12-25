package commands

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/nicolasacchi/otx/internal/client"
	"github.com/tidwall/gjson"
)

func isValidation(err error) bool {
	var apiErr *client.APIError
	return errors.As(err, &apiErr) && apiErr.ExitCode() == 3
}

// near reports whether an API time is within a minute of want.
func near(got string, want time.Time) bool {
	t, err := time.Parse("2006-01-02T15:04:05Z", strings.TrimSuffix(got, "Z")+"Z")
	return err == nil && t.Sub(want).Abs() < time.Minute
}

func TestLoginHistorySendsDocumentedTimes(t *testing.T) {
	var q url.Values
	h := func(w http.ResponseWriter, r *http.Request) {
		if q == nil {
			q = r.URL.Query()
		}
		pageServer(120, 50)(w, r)
	}
	stdout, stderr, err := runServer(t, h, "auditlog", "login-history", "--from", "now-7d", "--user", "u1", "--limit", "70")
	if err != nil {
		t.Fatal(err)
	}
	if !near(q.Get("startDate"), time.Now().Add(-7*24*time.Hour)) || !near(q.Get("endDate"), time.Now()) ||
		!strings.HasSuffix(q.Get("startDate"), "Z") || q.Get("userId") != "u1" || q.Has("from") {
		t.Errorf("query = %v", q)
	}
	if rowCount(t, stdout) != 70 || !strings.Contains(stderr, "showing 70 of 120 rows") {
		t.Errorf("%d rows, stderr %q", rowCount(t, stdout), stderr)
	}
}

// The API has no filter: otx applies the action and the time range.
func TestActivitySearchFiltersTheRows(t *testing.T) {
	at := func(ago time.Duration) string {
		return time.Now().Add(-ago).UTC().Format("2006-01-02T15:04:05.999999Z")
	}
	h := func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || r.URL.Path != "/api/audit/v1/users/u1/activities" {
			t.Errorf("%s %s", r.Method, r.URL.Path)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = fmt.Fprintf(w, `{"content":[{"event":"User Edit","date":%q},{"event":"Role Added","date":%q},{"event":"User Edit","date":%q}],"totalElements":3,"totalPages":1}`,
			at(2*time.Hour), at(3*time.Hour), at(48*time.Hour))
	}
	for args, want := range map[string]int{
		"":                                      3,
		"--action edit":                         2,
		"--from 24h --to 1h":                    2,
		"--from 24h --action edit":              1,
		"--from 24h --to 150m --action 'added'": 0,
	} {
		stdout, _, err := runServer(t, h, append([]string{"auditlog", "activity", "search", "--user", "u1"}, strings.Fields(args)...)...)
		if err != nil || rowCount(t, stdout) != want {
			t.Errorf("%q: %d rows, want %d; err = %v", args, rowCount(t, stdout), want, err)
		}
	}
	_, _, err := runServer(t, func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, `{"content":[{"event":"User Edit"}],"totalElements":1,"totalPages":1}`)
	}, "auditlog", "activity", "search", "--user", "u1", "--from", "24h")
	if err == nil {
		t.Error("a row without a date passed the time filter in silence")
	}
}

func TestInvalidTimeRangeSendsNothing(t *testing.T) {
	for _, args := range []string{
		"auditlog login-history --from yesterday",
		"auditlog activity search --user u1 --to soon",
		"auditlog activity search --action edit",
		"consent receipt list --from 1h --to 2h",
		"consent receipt list --from 1h --data-subject-id s1",
		"consent receipt list --query x",
		"overview --window soon",
		"overview --window now+1h",
	} {
		called := false
		_, _, err := runServer(t, func(w http.ResponseWriter, r *http.Request) { called = true }, strings.Fields(args)...)
		if !isValidation(err) || called {
			t.Errorf("%s: err = %v, request sent = %v", args, err, called)
		}
	}
	// A command that does not send the range refuses it.
	if _, _, err := runServer(t, func(http.ResponseWriter, *http.Request) {}, "user", "list", "--from", "1h"); err == nil {
		t.Error("user list accepts --from")
	}
}

// receiptAPI follows the documented contract: at most 24 hours per request, 20
// rows per page and a continuation token in the body. One receipt per hour.
type receiptAPI struct {
	mu       sync.Mutex
	newest   time.Time
	hours    int
	requests int
	header   string
	bad      []string
}

func (a *receiptAPI) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.requests++
	a.header = r.Header.Get("identifier")
	q := r.URL.Query()
	from, to := time.Time{}, a.newest
	if q.Has("fromDate") {
		var err1, err2 error
		from, err1 = time.Parse("2006-01-02T15:04:05", q.Get("fromDate"))
		to, err2 = time.Parse("2006-01-02T15:04:05", q.Get("toDate"))
		if err1 != nil || err2 != nil || to.Sub(from) > 24*time.Hour {
			a.bad = append(a.bad, r.URL.RawQuery)
		}
	}
	body, _ := io.ReadAll(r.Body)
	offset := int(gjson.GetBytes(body, "requestContinuation.offset").Int())
	rows, skipped, more := []string{}, 0, false
	for i := range a.hours {
		at := a.newest.Add(-time.Duration(i) * time.Hour)
		if at.Before(from) || at.After(to) {
			continue
		}
		if skipped < offset {
			skipped++
			continue
		}
		if len(rows) == 20 {
			more = true
			break
		}
		rows = append(rows, fmt.Sprintf(`{"id":"%d"}`, i))
	}
	token := "null"
	if more {
		token = fmt.Sprintf(`{"offset":%d}`, offset+20)
	}
	w.Header().Set("Content-Type", "application/json")
	_, _ = fmt.Fprintf(w, `{"content":[%s],"last":%v,"pageable":{"requestContinuation":%s}}`, strings.Join(rows, ","), !more, token)
}

func newReceiptAPI(hours int) *receiptAPI {
	return &receiptAPI{newest: time.Now().UTC().Truncate(time.Second).Add(-time.Second), hours: hours}
}

func TestReceiptListReadsTheWholeRange(t *testing.T) {
	for _, tc := range []struct {
		args string
		rows int
		note string
	}{
		{"--from 3d --limit 0", 72, ""},
		{"--from 24h", 24, ""},
		{"--from 3d", 50, "showing 50 rows, more exist"},
		{"--from 3d --limit 72", 72, ""},
		{"--limit 0", 200, ""},
		{"", 50, "showing 50 rows, more exist"},
	} {
		api := newReceiptAPI(200)
		stdout, stderr, err := runServer(t, api.ServeHTTP, append([]string{"consent", "receipt", "list"}, strings.Fields(tc.args)...)...)
		if err != nil {
			t.Fatalf("%s: %v", tc.args, err)
		}
		if len(api.bad) > 0 {
			t.Errorf("%s: requests outside the documented range or format: %v", tc.args, api.bad)
		}
		var rows []struct{ ID string }
		if err := json.Unmarshal([]byte(stdout), &rows); err != nil {
			t.Fatal(err)
		}
		if len(rows) != tc.rows || !strings.Contains(stderr, tc.note) || (tc.note == "") != (stderr == "") {
			t.Errorf("%s: %d rows, stderr %q; want %d, %q", tc.args, len(rows), stderr, tc.rows, tc.note)
		}
		for i, r := range rows {
			if r.ID != fmt.Sprint(i) {
				t.Errorf("%s: row %d is %s: repeated, missing or out of order", tc.args, i, r.ID)
				break
			}
		}
	}
}

func TestReceiptListBySubjectAndOldRange(t *testing.T) {
	api := newReceiptAPI(3)
	if _, _, err := runServer(t, api.ServeHTTP, "consent", "receipt", "list", "--data-subject-id", "subject-1"); err != nil || api.header != "subject-1" {
		t.Errorf("identifier header = %q, err = %v", api.header, err)
	}
	api = newReceiptAPI(3)
	stdout, stderr, err := runServer(t, api.ServeHTTP, "consent", "receipt", "list", "--from", "3000d", "--limit", "0")
	if err != nil || rowCount(t, stdout) != 3 || !strings.Contains(stderr, "last 90 days") || api.requests > 93 {
		t.Errorf("stdout %q, stderr %q, err %v, %d requests", stdout, stderr, err, api.requests)
	}
	api = newReceiptAPI(3)
	if stdout, _, err = runServer(t, api.ServeHTTP, "consent", "receipt", "list", "--from", "300d", "--to", "200d"); err != nil || rowCount(t, stdout) != 0 || api.requests != 0 {
		t.Errorf("stdout %q, err %v, %d requests", stdout, err, api.requests)
	}
}

func TestOverviewWindow(t *testing.T) {
	api := newReceiptAPI(200)
	h := func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case receiptsPath:
			api.ServeHTTP(w, r)
			return
		case "/api/incident/v1/incidents/search": // newest first, one every 10 hours
			if r.Method != http.MethodPost || r.URL.Query().Get("sort") != "createdDate,desc" {
				t.Errorf("incidents: %s %s", r.Method, r.URL)
			}
			rows := []string{}
			for i := range 50 {
				rows = append(rows, fmt.Sprintf(`{"createdDate":%q}`, time.Now().Add(-time.Duration(i)*10*time.Hour).UTC().Format(time.RFC3339)))
			}
			_, _ = io.WriteString(w, "["+strings.Join(rows, ",")+"]")
			return
		case "/api/datasubject/v2/requestqueues/en-us":
			if r.URL.Query().Get("page") == "0" {
				_, _ = io.WriteString(w, `[{"requestQueueRefId":"a"},{"requestQueueRefId":"b"}]`)
			} else {
				_, _ = io.WriteString(w, `[]`)
			}
			return
		case "/api/assessment/v2/assessments":
			writeRows(w, `"page":{"totalElements":7,"totalPages":7}`, "content", 0, 1)
			return
		case "/api/inventory/v2/inventories/vendors":
			writeRows(w, `"meta":{"page":{"totalElements":9,"totalPages":9}}`, "data", 0, 1)
			return
		}
		writeRows(w, `"totalElements":0`, "content", 0, 0)
	}
	stdout, _, err := runServer(t, h, "overview", "--window", "2d")
	if err != nil {
		t.Fatal(err)
	}
	if n := gjson.Get(stdout, "consent_receipts.total").Int(); n != 48 || len(api.bad) > 0 {
		t.Errorf("total = %d, want 48; bad requests %v", n, api.bad)
	}
	for path, want := range map[string]int64{"incidents_recent.count": 5, "dsar_open.count": 2, "assessment_under_review.count": 7, "vendors.total": 9} {
		if got := gjson.Get(stdout, path); !got.Exists() || got.Int() != want {
			t.Errorf("%s = %s, want %d", path, got, want)
		}
	}
	api.hours = 1500
	stdout, _, err = runServer(t, h, "overview", "--window", "80d")
	if err != nil || gjson.Get(stdout, "consent_receipts.total").Int() != 1000 || !gjson.Get(stdout, "consent_receipts.more").Bool() {
		t.Errorf("err %v, consent_receipts = %s", err, gjson.Get(stdout, "consent_receipts"))
	}
}
