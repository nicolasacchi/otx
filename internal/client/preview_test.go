package client

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"

	"github.com/nicolasacchi/clicore/redact"
)

// captureOutput returns what fn writes to os.Stdout and os.Stderr.
func captureOutput(t *testing.T, fn func()) (stdout, stderr string) {
	t.Helper()
	var files [2]*os.File
	for i := range files {
		f, err := os.CreateTemp(t.TempDir(), "out")
		if err != nil {
			t.Fatal(err)
		}
		defer f.Close()
		files[i] = f
	}
	origOut, origErr := os.Stdout, os.Stderr
	os.Stdout, os.Stderr = files[0], files[1]
	defer func() { os.Stdout, os.Stderr = origOut, origErr }()
	fn()
	var out [2]string
	for i, f := range files {
		b, err := os.ReadFile(f.Name())
		if err != nil {
			t.Fatal(err)
		}
		out[i] = string(b)
	}
	return out[0], out[1]
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

// clientOver returns a client without retries whose requests go to rt.
func clientOver(rt roundTrip) *Client {
	const base = "https://api.example.com"
	c := New(base, NewStaticTokenProvider(base, "k", false), false)
	c.maxRetries = 0
	c.http = &http.Client{Transport: rt}
	return c
}

func TestDryRunPreviewOfALongBody(t *testing.T) {
	for _, tc := range []struct {
		name      string
		items     int
		truncated bool
	}{
		{"short", 2, false},
		{"over the cap", 500, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := clientOver(func(*http.Request) (*http.Response, error) {
				t.Error("a request was sent under --dry-run")
				return nil, io.EOF
			})
			c.dryRun = true
			body := map[string]any{"items": strings.Split(strings.Repeat("item-value ", tc.items), " ")}
			var err error
			stdout, _ := captureOutput(t, func() { _, err = c.Post(context.Background(), "/api/x", body) })
			if !errors.Is(err, ErrDryRun) {
				t.Fatalf("err = %v, want ErrDryRun", err)
			}
			var got struct {
				Method    string `json:"method"`
				URL       string `json:"url"`
				Body      any    `json:"body"`
				Truncated bool   `json:"body_truncated"`
				Bytes     int    `json:"body_bytes"`
			}
			if err := json.Unmarshal([]byte(stdout), &got); err != nil {
				t.Fatalf("stdout is not JSON: %v: %q", err, stdout)
			}
			if got.Method != "POST" || got.URL != "https://api.example.com/api/x" {
				t.Errorf("method = %q, url = %q", got.Method, got.URL)
			}
			_, isText := got.Body.(string)
			if got.Body == nil || isText != tc.truncated || got.Truncated != tc.truncated || (got.Bytes > 4096) != tc.truncated {
				t.Errorf("body = %.60v, body_truncated = %v, body_bytes = %d", got.Body, got.Truncated, got.Bytes)
			}
		})
	}
}

// The identifier of a data subject is in the path, which redact.URL leaves as is.
func TestURLsArePrintedWithoutPersonalData(t *testing.T) {
	for _, id := range []string{"jane@example.com", "+390000000000"} {
		path := "/api/consentmanager/v4/datasubjects/" + url.PathEscape(id) + "/preferences"
		want := "https://api.example.com/api/consentmanager/v4/datasubjects/" + redact.Marker + "/preferences"
		check := func(t *testing.T, got string) {
			t.Helper()
			if !strings.Contains(got, want) || strings.Contains(got, id) || strings.Contains(got, url.PathEscape(id)) {
				t.Errorf("got %q, want it to hold %q and not %q", got, want, id)
			}
		}
		ok := func(r *http.Request) (*http.Response, error) {
			return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(`{}`)), Request: r}, nil
		}

		t.Run("verbose "+id, func(t *testing.T) {
			c := clientOver(ok)
			c.verbose = true
			_, stderr := captureOutput(t, func() { _, _ = c.Get(context.Background(), path, nil) })
			check(t, stderr)
		})
		t.Run("dry-run "+id, func(t *testing.T) {
			c := clientOver(ok)
			c.dryRun = true
			stdout, _ := captureOutput(t, func() { _ = c.Delete(context.Background(), path) })
			check(t, stdout)
		})
		t.Run("network error "+id, func(t *testing.T) {
			c := clientOver(func(*http.Request) (*http.Response, error) { return nil, io.ErrUnexpectedEOF })
			_, err := c.Get(context.Background(), path, nil)
			var ue *url.Error
			if !errors.Is(err, io.ErrUnexpectedEOF) || !errors.As(err, &ue) {
				t.Fatalf("err = %v, want the error chain kept", err)
			}
			check(t, err.Error())
		})
	}
}

func TestMaskedURL(t *testing.T) {
	for in, want := range map[string]string{
		"https://h.example.com/a/b":                        "https://h.example.com/a/b",
		"https://h.example.com/a?page=1&size=2":            "https://h.example.com/a?page=1&size=2",
		"https://h.example.com/a?email=jane%40example.com": "https://h.example.com/a?email=" + redact.Marker,
		"https://h.example.com/%zz":                        redact.Marker,
	} {
		if got := maskedURL(in); got != want {
			t.Errorf("maskedURL(%q) = %q, want %q", in, got, want)
		}
	}
}

// The preview of a write has to show which record it changes.
func TestDryRunShowsANumericRecordID(t *testing.T) {
	for _, tc := range []struct{ path, want string }{
		{"/api/inventory/v2/inventories/vendor/12345678", "/vendor/12345678"},
		{"/api/x/v1/datasubjects/390000000000", "/datasubjects/" + redact.Marker},
		{"/api/x/v1/records/" + url.PathEscape("+390000000000"), "/records/" + redact.Marker},
		{"/api/x/v1/records/" + url.PathEscape("jane@example.com"), "/records/" + redact.Marker},
	} {
		c := clientOver(nil)
		c.dryRun = true
		stdout, _ := captureOutput(t, func() {
			_, _ = c.Put(context.Background(), tc.path, map[string]any{"id": 12345678})
		})
		var got struct {
			URL       string         `json:"url"`
			Body      map[string]any `json:"body"`
			Truncated bool           `json:"body_truncated"`
		}
		if err := json.Unmarshal([]byte(stdout), &got); err != nil {
			t.Fatalf("%s: %v: %q", tc.path, err, stdout)
		}
		if !strings.HasSuffix(got.URL, tc.want) || got.Body["id"] != 12345678.0 || got.Truncated {
			t.Errorf("%s: got %+v, want the URL to end in %q and the whole body", tc.path, got, tc.want)
		}
	}
}

func TestCreateRequestErrorHidesTheIdentifier(t *testing.T) {
	c := clientOver(nil)
	c.baseURL = "http://127.0.0.1 x"
	_, err := c.Get(context.Background(), "/api/x/v1/datasubjects/jane@example.com", nil)
	if err == nil || !strings.Contains(err.Error(), "create request") || strings.Contains(err.Error(), "jane") {
		t.Errorf("err = %v, want a create request error without the identifier", err)
	}
}
