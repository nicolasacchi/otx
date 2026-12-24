package client

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

func retryServer(t *testing.T, status int, hits *atomic.Int32) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("Retry-After", "0")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, `{"message":"x"}`)
	}))
}

func fastClient(base string) *Client {
	c := New(base, NewStaticTokenProvider(base, "k", false), false)
	c.maxRetries = 1
	return c
}

func TestRetry5xxOnlyForSafeMethods(t *testing.T) {
	cases := []struct {
		name string
		call func(c *Client) error
		want int32
	}{
		{"GET retried", func(c *Client) error { _, e := c.Get(context.Background(), "/x", nil); return e }, 2},
		{"PUT retried", func(c *Client) error { _, e := c.Put(context.Background(), "/x", map[string]any{}); return e }, 2},
		{"DELETE retried", func(c *Client) error { return c.Delete(context.Background(), "/x") }, 2},
		{"read-only POST retried", func(c *Client) error { _, e := c.Query(context.Background(), "/x", map[string]any{}); return e }, 2},
		{"POST not retried", func(c *Client) error { _, e := c.Post(context.Background(), "/x", map[string]any{}); return e }, 1},
		{"PATCH not retried", func(c *Client) error { _, e := c.Patch(context.Background(), "/x", map[string]any{}); return e }, 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var hits atomic.Int32
			srv := retryServer(t, http.StatusBadGateway, &hits)
			defer srv.Close()
			// sleep is Retry-After: 0 -> falls back to base backoff (~1s); keep it short via context-free small cap
			if err := tc.call(fastClient(srv.URL)); err == nil {
				t.Fatal("expected error")
			}
			if hits.Load() != tc.want {
				t.Fatalf("hits = %d, want %d", hits.Load(), tc.want)
			}
		})
	}
}

func TestRetry429AnyMethod(t *testing.T) {
	var hits atomic.Int32
	srv := retryServer(t, http.StatusTooManyRequests, &hits)
	defer srv.Close()
	if _, err := fastClient(srv.URL).Post(context.Background(), "/x", map[string]any{}); err == nil {
		t.Fatal("expected error")
	}
	if hits.Load() != 2 {
		t.Fatalf("hits = %d, want 2 (429 is retried for POST)", hits.Load())
	}
}

func TestNetworkErrorRetriedOnlyForSafeMethods(t *testing.T) {
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		hj, _ := w.(http.Hijacker)
		conn, _, _ := hj.Hijack()
		conn.Close() // drop the connection: transport error
	}))
	defer srv.Close()
	c := fastClient(srv.URL)
	if _, err := c.Post(context.Background(), "/x", map[string]any{}); err == nil {
		t.Fatal("expected error")
	}
	if hits.Load() != 1 {
		t.Fatalf("POST hits = %d, want 1 (no replay after a transport error)", hits.Load())
	}
	hits.Store(0)
	if _, err := c.Get(context.Background(), "/x", nil); err == nil {
		t.Fatal("expected error")
	}
	if hits.Load() != 2 {
		t.Fatalf("GET hits = %d, want 2", hits.Load())
	}
}

func TestRetryAfterCapped(t *testing.T) {
	if d := retryDelay(0, "3600"); d != 60*time.Second {
		t.Fatalf("Retry-After 3600 -> %s, want 60s", d)
	}
	if d := retryDelay(0, "5"); d != 5*time.Second {
		t.Fatalf("Retry-After 5 -> %s, want 5s", d)
	}
}

func TestDryRunChokepoint(t *testing.T) {
	var hits atomic.Int32
	srv := retryServer(t, http.StatusOK, &hits)
	defer srv.Close()
	c := fastClient(srv.URL)
	c.SetDryRun(true)
	for name, call := range map[string]func() error{
		"post":   func() error { _, e := c.Post(context.Background(), "/x", map[string]any{"a": 1}); return e },
		"put":    func() error { _, e := c.Put(context.Background(), "/x", nil); return e },
		"patch":  func() error { _, e := c.Patch(context.Background(), "/x", nil); return e },
		"delete": func() error { return c.Delete(context.Background(), "/x") },
		"raw": func() error {
			_, e := c.Raw(context.Background(), "POST", "/x", "multipart/form-data", []byte("abc"))
			return e
		},
	} {
		if err := call(); err != ErrDryRun {
			t.Fatalf("%s: err = %v, want ErrDryRun", name, err)
		}
	}
	if hits.Load() != 0 {
		t.Fatalf("server saw %d requests under dry-run, want 0", hits.Load())
	}
	if _, err := c.Get(context.Background(), "/x", nil); err != nil {
		t.Fatalf("GET under dry-run: %v", err)
	}
	if _, err := c.Query(context.Background(), "/x", map[string]any{}); err != nil {
		t.Fatalf("Query under dry-run: %v", err)
	}
	if hits.Load() != 2 {
		t.Fatalf("reads under dry-run: hits = %d, want 2", hits.Load())
	}
}

// The one-time token refresh is not a retry: a 401 on the last attempt used to
// end the loop without a response and crash the caller.
func TestUnauthorizedOnLastAttempt(t *testing.T) {
	for name, last := range map[string]int{"token accepted after refresh": http.StatusOK, "token rejected again": http.StatusUnauthorized} {
		t.Run(name, func(t *testing.T) {
			statuses := []int{http.StatusServiceUnavailable, http.StatusUnauthorized, last}
			var hits atomic.Int32
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.Header().Set("Content-Type", "application/json")
				w.WriteHeader(statuses[min(int(hits.Add(1)), len(statuses))-1])
				_, _ = io.WriteString(w, `{}`)
			}))
			defer srv.Close()
			_, err := fastClient(srv.URL).Get(context.Background(), "/x", nil)
			var apiErr *APIError
			switch {
			case last == http.StatusOK && err != nil:
				t.Errorf("err = %v, want success", err)
			case last != http.StatusOK && (!errors.As(err, &apiErr) || apiErr.ExitCode() != 2):
				t.Errorf("err = %v, want an auth error (exit 2)", err)
			}
			if hits.Load() != 3 {
				t.Errorf("hits = %d, want 3", hits.Load())
			}
		})
	}
}
