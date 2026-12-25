package client

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"

	"github.com/tidwall/gjson"
)

// pages answers with the page of rows 0..total-1 that the request asks for, in
// pages of at most size rows, inside envelope ("%s" is the array).
func pages(total, size int, envelope string) roundTrip {
	return func(r *http.Request) (*http.Response, error) {
		page := 0
		_, _ = fmt.Sscan(r.URL.Query().Get("page"), &page)
		rows := []string{}
		for i := page * size; i < min(total, (page+1)*size); i++ {
			rows = append(rows, fmt.Sprintf(`{"n":%d}`, i))
		}
		body := fmt.Sprintf(envelope, "["+strings.Join(rows, ",")+"]")
		body = strings.ReplaceAll(body, "LAST", fmt.Sprint((page+1)*size >= total))
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: io.NopCloser(strings.NewReader(body)), Request: r}, nil
	}
}

func TestPaginateEnds(t *testing.T) {
	below := func(n int64) func(json.RawMessage) bool {
		return func(row json.RawMessage) bool { return gjson.GetBytes(row, "n").Int() < n }
	}
	from := func(n int64) func(json.RawMessage) bool {
		return func(row json.RawMessage) bool { return !below(n)(row) }
	}
	for _, tc := range []struct {
		name, envelope string
		opts           PageOptions
		rows           int
		more           bool
	}{
		{"bare array, pages smaller than asked", "%s", PageOptions{}, 45, false},
		{"bare array, limit", "%s", PageOptions{MaxItems: 20}, 20, true},
		{"bare array, limit is the total", "%s", PageOptions{MaxItems: 45}, 45, false},
		{"last flag", `{"content":%s,"last":LAST}`, PageOptions{}, 45, false},
		{"last flag, limit", `{"content":%s,"last":LAST}`, PageOptions{MaxItems: 40}, 40, true},
		{"keep", `{"content":%s,"totalElements":45}`, PageOptions{Keep: from(30)}, 15, false},
		{"keep, limit", `{"content":%s,"totalElements":45}`, PageOptions{Keep: from(30), MaxItems: 10}, 10, true},
		{"keep, limit is all that matches", `{"content":%s,"totalElements":45}`, PageOptions{Keep: below(10), MaxItems: 10}, 10, false},
		{"until", "%s", PageOptions{Until: from(25)}, 25, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := clientOver(pages(45, 20, tc.envelope))
			rows, rest, err := c.PaginatePage(context.Background(), "/api/x", nil, tc.opts)
			if err != nil || len(rows) != tc.rows || rest.More != tc.more {
				t.Errorf("%d rows, more = %v, err = %v; want %d, %v", len(rows), rest.More, err, tc.rows, tc.more)
			}
		})
	}
}

func TestPaginateQueryPostsTheFilter(t *testing.T) {
	c := clientOver(func(r *http.Request) (*http.Response, error) {
		body, _ := io.ReadAll(r.Body)
		if r.Method != http.MethodPost || strings.TrimSpace(string(body)) != `{"a":1}` {
			t.Errorf("%s %s", r.Method, body)
		}
		return pages(45, 20, "%s")(r)
	})
	c.dryRun = true // a query is a read
	rows, _, err := c.PaginateQuery(context.Background(), "/api/x", nil, map[string]int{"a": 1}, PageOptions{})
	if err != nil || len(rows) != 45 {
		t.Errorf("%d rows, err = %v", len(rows), err)
	}
}

func TestAcceptHeaderCanBeReplaced(t *testing.T) {
	want := "application/json"
	c := clientOver(func(r *http.Request) (*http.Response, error) {
		if got := r.Header.Values("Accept"); len(got) != 1 || got[0] != want {
			t.Errorf("Accept = %q, want %q", got, want)
		}
		return pages(0, 1, "%s")(r)
	})
	_, _ = c.Get(context.Background(), "/api/x", nil)
	want = "application/zip"
	_, _ = c.WithHeader("Accept", want).Get(context.Background(), "/api/x", nil)
}
