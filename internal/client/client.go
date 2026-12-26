package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/nicolasacchi/clicore/redact"
)

const (
	MaxRetries = 3
	Timeout    = 60 * time.Second

	maxRetryBackoff = 20 * time.Second
	// maxRetryAfter caps how long a server-supplied Retry-After may make us wait.
	maxRetryAfter = 60 * time.Second
)

// Transport is an optional http.RoundTripper used by every client created with
// New. It is nil in production (net/http default) and exists so tests can
// inject a fake transport without touching the network.
var Transport http.RoundTripper

// ErrDryRun is returned by a write request intercepted by --dry-run. The client
// has already printed the intended mutation; the CLI entry point treats it as
// success (exit 0).
var ErrDryRun = errors.New("dry-run: write request not sent")

// OnDryRunWrite, when non-nil, is called for every write intercepted by
// --dry-run. Test hook.
var OnDryRunWrite func(method, rawURL string)

// Client is the OneTrust REST client. It uses an injected TokenProvider for
// OAuth 2.0 client-credentials bearer tokens, refreshes on 401, and retries on
// 429 / 5xx with exponential backoff + jitter (honoring Retry-After).
type Client struct {
	http       *http.Client
	tokens     *TokenProvider
	baseURL    string
	verbose    bool
	maxRetries int
	header     http.Header // extra headers, see WithHeader
	dryRun     bool
}

// New constructs a client. baseURL is the OneTrust tenant origin
// (e.g. "https://app-eu.onetrust.com").
func New(baseURL string, tokens *TokenProvider, verbose bool) *Client {
	return &Client{
		http:       &http.Client{Timeout: Timeout, Transport: Timed(Transport)},
		tokens:     tokens,
		baseURL:    strings.TrimRight(baseURL, "/"),
		verbose:    verbose,
		maxRetries: MaxRetries,
	}
}

// BaseURL exposes the configured origin (used by commands that need to build
// extra-tenant URLs, e.g. /pdf export links).
func (c *Client) BaseURL() string { return c.baseURL }

// Tokens exposes the underlying provider (used by `otx auth token`).
func (c *Client) Tokens() *TokenProvider { return c.tokens }

// Get performs a GET request and returns the response body as raw JSON.
func (c *Client) Get(ctx context.Context, path string, params url.Values) (json.RawMessage, error) {
	return c.doRequest(ctx, http.MethodGet, c.buildURL(path, params), nil)
}

// SetDryRun makes the client print and skip every write request (see isWrite).
func (c *Client) SetDryRun(v bool) { c.dryRun = v }

// Query performs a read-only POST (search / aggregate / query endpoints that
// use POST only to carry a body). Unlike Post it is not a write: it is retried
// on network errors and 5xx, and it is sent under --dry-run.
func (c *Client) Query(ctx context.Context, path string, body any) (json.RawMessage, error) {
	return c.doJSON(ctx, http.MethodPost, c.buildURL(path, nil), body, true)
}

// Post performs a POST request with a JSON body. It is a WRITE: not retried on
// network errors or 5xx, and intercepted by --dry-run. Use Query for read-only
// POST endpoints.
func (c *Client) Post(ctx context.Context, path string, body any) (json.RawMessage, error) {
	return c.doJSON(ctx, http.MethodPost, c.buildURL(path, nil), body, false)
}

// Put performs a PUT request with a JSON body.
func (c *Client) Put(ctx context.Context, path string, body any) (json.RawMessage, error) {
	return c.doJSON(ctx, http.MethodPut, c.buildURL(path, nil), body, false)
}

// Patch performs a PATCH request with a JSON body.
func (c *Client) Patch(ctx context.Context, path string, body any) (json.RawMessage, error) {
	return c.doJSON(ctx, http.MethodPatch, c.buildURL(path, nil), body, false)
}

// Delete performs a DELETE request.
func (c *Client) Delete(ctx context.Context, path string) error {
	_, err := c.doRequest(ctx, http.MethodDelete, c.buildURL(path, nil), nil)
	return err
}

// DeleteWithBody performs a DELETE request with a JSON body, which some
// endpoints use to name what they remove.
func (c *Client) DeleteWithBody(ctx context.Context, path string, body any) error {
	_, err := c.doJSON(ctx, http.MethodDelete, c.buildURL(path, nil), body, false)
	return err
}

// Raw performs a request with an explicit method and an optional raw body. The
// content-type header is set when contentType != "".
func (c *Client) Raw(ctx context.Context, method, path string, contentType string, body []byte) (json.RawMessage, error) {
	rawURL := c.buildURL(path, nil)
	return c.doRequestWithBody(ctx, method, rawURL, body, contentType, false)
}

// WithMaxRetries returns a shallow copy of the client that retries transient
// failures (network errors, 429, 5xx) up to n times instead of MaxRetries.
func (c *Client) WithMaxRetries(n int) *Client {
	cp := *c
	cp.maxRetries = n
	return &cp
}

// WithHeader returns a copy of the client that adds a header to each request.
// "Accept" replaces the default one. The value of any other header is taken for
// personal data (a data subject identifier) and is never printed.
func (c *Client) WithHeader(name, value string) *Client {
	cp := *c
	cp.header = c.header.Clone()
	if cp.header == nil {
		cp.header = http.Header{}
	}
	cp.header.Set(name, value)
	return &cp
}

func (c *Client) buildURL(path string, params url.Values) string {
	if strings.HasPrefix(path, "http://") || strings.HasPrefix(path, "https://") {
		if len(params) > 0 {
			sep := "?"
			if strings.Contains(path, "?") {
				sep = "&"
			}
			return path + sep + params.Encode()
		}
		return path
	}
	u := c.baseURL + "/" + strings.TrimLeft(path, "/")
	if len(params) > 0 {
		u += "?" + params.Encode()
	}
	return u
}

func (c *Client) doJSON(ctx context.Context, method, rawURL string, body any, readOnly bool) (json.RawMessage, error) {
	var bodyBytes []byte
	if body != nil {
		var buf bytes.Buffer
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			return nil, fmt.Errorf("encode request body: %w", err)
		}
		bodyBytes = buf.Bytes()
	}
	return c.doRequestWithBody(ctx, method, rawURL, bodyBytes, "application/json", readOnly)
}

func (c *Client) doRequest(ctx context.Context, method, rawURL string, body io.Reader) (json.RawMessage, error) {
	var bodyBytes []byte
	if body != nil {
		var err error
		bodyBytes, err = io.ReadAll(body)
		if err != nil {
			return nil, fmt.Errorf("read request body: %w", err)
		}
	}
	return c.doRequestWithBody(ctx, method, rawURL, bodyBytes, "", false)
}

func (c *Client) doRequestWithBody(ctx context.Context, method, rawURL string, bodyBytes []byte, contentType string, readOnly bool) (json.RawMessage, error) {
	// Single chokepoint for --dry-run: every client request goes through here.
	if c.dryRun && isWrite(method, readOnly) {
		return nil, c.dryRunIntercept(method, rawURL, bodyBytes, contentType)
	}
	if c.verbose {
		fmt.Fprintf(os.Stderr, "> %s %s\n", method, maskedURL(rawURL))
		for name, value := range c.maskedHeaders() {
			fmt.Fprintf(os.Stderr, "> %s: %s\n", name, value)
		}
		if len(bodyBytes) > 0 {
			// redact.Body masks sensitive fields and caps length, superseding
			// the previous manual 4096-byte truncation.
			fmt.Fprintf(os.Stderr, "> Body: %s\n", c.scrub(rawURL, bodyBytes))
		}
	}

	start := time.Now()
	resp, err := c.doWithRetry(ctx, method, rawURL, bodyBytes, contentType, readOnly)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	elapsed := time.Since(start)

	respBody, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}

	if c.verbose {
		fmt.Fprintf(os.Stderr, "< %d %s (%s, %s)\n", resp.StatusCode, http.StatusText(resp.StatusCode), elapsed.Round(time.Millisecond), humanBytes(len(respBody)))
	}

	if resp.StatusCode == http.StatusNoContent {
		return json.RawMessage("{}"), nil
	}

	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		if c.verbose && len(respBody) > 0 {
			fmt.Fprintf(os.Stderr, "< Body: %s\n", c.scrub(rawURL, respBody))
		}
		if resp.StatusCode == http.StatusNotFound && isNoRouteBody(respBody) {
			return nil, noRouteError(resp.StatusCode, "no_endpoint", method, rawURL, "404, no such endpoint")
		}
		apiErr := parseAPIError(respBody, resp.StatusCode)
		// The service can repeat the identifier that it did not find.
		apiErr.Detail = c.scrub(rawURL, []byte(apiErr.Detail))
		return nil, apiErr
	}

	if len(respBody) == 0 {
		return json.RawMessage("{}"), nil
	}

	// Guard against non-JSON 2xx bodies. OneTrust (behind Cloudflare) serves its
	// single-page web-app shell — `200 text/html` — for any API route that does
	// not exist on the tenant, instead of a 404. Without this check the body
	// would surface later as a cryptic "json: invalid character '<'" failure.
	if isNonJSONBody(resp.Header.Get("Content-Type"), respBody) {
		return nil, noRouteError(resp.StatusCode, "non_json_response", method, rawURL, "with its web page instead of JSON")
	}
	return json.RawMessage(respBody), nil
}

// isNonJSONBody reports whether a successful response body is not JSON. It keys
// off an explicit html/xml Content-Type and falls back to sniffing the first
// non-whitespace byte ('<' ⇒ HTML/XML). It deliberately does NOT reject bodies
// that merely fail strict JSON parsing, so unusual-but-valid JSON still passes
// through to the caller untouched.
func isNonJSONBody(contentType string, body []byte) bool {
	ct := strings.ToLower(contentType)
	if strings.Contains(ct, "text/html") || strings.Contains(ct, "application/xml") || strings.Contains(ct, "text/xml") {
		return true
	}
	trimmed := bytes.TrimLeft(body, " \t\r\n")
	return len(trimmed) > 0 && trimmed[0] == '<'
}

// maskedHeaders returns the headers added with WithHeader, without their values.
func (c *Client) maskedHeaders() map[string]string {
	out := map[string]string{}
	for name := range c.header {
		if name != "Accept" {
			out[name] = redact.Marker
		}
	}
	return out
}

// scrub masks personal data in a body or message that belongs to a request: what
// redact.Body finds, plus the identifiers that the request itself carries in a
// header or in the path, which can have any form.
func (c *Client) scrub(rawURL string, b []byte) string {
	s := redact.Body(b)
	values := personalSegments(rawURL)
	for name := range c.maskedHeaders() {
		values = append(values, c.header[name]...)
	}
	for _, v := range values {
		if v == "" {
			continue
		}
		s = strings.ReplaceAll(s, v, redact.Marker)
		if q, err := json.Marshal(v); err == nil {
			s = strings.ReplaceAll(s, string(q[1:len(q)-1]), redact.Marker)
		}
	}
	return s
}

// maskErrorURL masks personal data in the URL that an error of net/http repeats.
func maskErrorURL(err error, rawURL string) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		ue.URL = maskedURL(rawURL)
	}
	return err
}

func (c *Client) doWithRetry(ctx context.Context, method, rawURL string, bodyBytes []byte, contentType string, readOnly bool) (*http.Response, error) {
	var lastErr error
	retriedAuth := false
	// RETRY RULE: network errors and 5xx are retried only when replaying the
	// request is safe (idempotent method or read-only POST); a 502/504 can
	// follow a committed write. 429 is retried for any method.
	safe := isIdempotent(method) || readOnly

	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		var bodyReader io.Reader
		if len(bodyBytes) > 0 {
			bodyReader = bytes.NewReader(bodyBytes)
		}
		req, err := http.NewRequestWithContext(ctx, method, rawURL, bodyReader)
		if err != nil {
			return nil, fmt.Errorf("create request: %w", maskErrorURL(err, rawURL))
		}

		token, err := c.tokens.Get(ctx)
		if err != nil {
			return nil, err
		}
		for name, values := range c.header {
			req.Header[name] = values
		}
		req.Header.Set("Authorization", "Bearer "+token)
		if req.Header.Get("Accept") == "" {
			req.Header.Set("Accept", "application/json")
		}
		if contentType != "" && len(bodyBytes) > 0 {
			req.Header.Set("Content-Type", contentType)
		}

		resp, err := c.http.Do(req)
		if err != nil {
			lastErr = fmt.Errorf("request failed: %w", maskErrorURL(err, rawURL))
			if !safe || attempt == c.maxRetries {
				return nil, lastErr
			}
			delay := retryDelay(attempt, "")
			if c.verbose {
				fmt.Fprintf(os.Stderr, "! request error, retrying in %s (attempt %d/%d)\n", delay, attempt+1, c.maxRetries)
			}
			if err := sleepCtx(ctx, delay); err != nil {
				return nil, err
			}
			continue
		}

		// Refresh-once on 401 in case the cached bearer is stale.
		if resp.StatusCode == http.StatusUnauthorized && !retriedAuth {
			_ = resp.Body.Close()
			retriedAuth = true
			// The refresh happens once and is not a retry: without this, a 401
			// on the last attempt would end the loop with no response.
			attempt--
			c.tokens.Invalidate()
			if c.verbose {
				fmt.Fprintln(os.Stderr, "! 401 — refreshing token and retrying once")
			}
			continue
		}

		if resp.StatusCode == http.StatusTooManyRequests || (resp.StatusCode >= 500 && safe) {
			_ = resp.Body.Close()
			if attempt == c.maxRetries {
				return nil, &APIError{
					Status: resp.StatusCode,
					Kind:   kindForStatus(resp.StatusCode),
					Detail: fmt.Sprintf("failed after %d retries", c.maxRetries),
					Hint:   hintForStatus(resp.StatusCode),
				}
			}
			delay := retryDelay(attempt, resp.Header.Get("Retry-After"))
			if c.verbose {
				fmt.Fprintf(os.Stderr, "! %d %s, retrying in %s (attempt %d/%d)\n",
					resp.StatusCode, http.StatusText(resp.StatusCode), delay, attempt+1, c.maxRetries)
			}
			if err := sleepCtx(ctx, delay); err != nil {
				return nil, err
			}
			continue
		}

		return resp, nil
	}
	return nil, lastErr
}

// isIdempotent reports whether replaying a request with this method is safe.
func isIdempotent(method string) bool {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPut, http.MethodDelete, http.MethodOptions:
		return true
	}
	return false
}

// isWrite reports whether a request changes server state. It is keyed on an
// explicit read-only mark, not on the HTTP verb, because some reads are POSTs.
func isWrite(method string, readOnly bool) bool {
	if readOnly {
		return false
	}
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodOptions:
		return false
	}
	return true
}

// dryRunIntercept prints the intended mutation to stdout and returns ErrDryRun.
func (c *Client) dryRunIntercept(method, rawURL string, body []byte, contentType string) error {
	out := map[string]any{"dry_run": true, "method": method, "url": previewURL(rawURL)}
	if h := c.maskedHeaders(); len(h) > 0 {
		out["headers"] = h
	}
	switch {
	case len(body) == 0:
	case strings.HasPrefix(contentType, "application/json") && json.Valid(body):
		s := c.scrub(rawURL, body)
		if json.Valid([]byte(s)) {
			out["body"] = json.RawMessage(s)
		} else {
			// redact.Body cut a long body, so it is no longer JSON.
			out["body"] = s
			out["body_truncated"] = true
			out["body_bytes"] = len(body)
		}
	default:
		out["body"] = fmt.Sprintf("<%d bytes, %s>", len(body), contentType)
	}
	b, err := json.MarshalIndent(out, "", "  ")
	if err != nil {
		return fmt.Errorf("encode dry-run preview: %w", err)
	}
	fmt.Println(string(b))
	if OnDryRunWrite != nil {
		OnDryRunWrite(method, rawURL)
	}
	return ErrDryRun
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func parseAPIError(body []byte, statusCode int) *APIError {
	apiErr := &APIError{
		Status: statusCode,
		Kind:   kindForStatus(statusCode),
		Hint:   hintForStatus(statusCode),
	}

	var generic map[string]any
	if json.Unmarshal(body, &generic) == nil {
		// OneTrust returns several error shapes. Try the documented ones in order.
		// 1. {"message": "..."}
		if msg, ok := generic["message"].(string); ok && msg != "" {
			apiErr.Detail = msg
		}
		// 2. {"error": "...", "error_description": "..."} (OAuth-style)
		if desc, ok := generic["error_description"].(string); ok && desc != "" {
			apiErr.Detail = desc
		} else if ec, ok := generic["error"].(string); ok && ec != "" && apiErr.Detail == "" {
			apiErr.Detail = ec
		}
		// 3. {"detail": "..."}
		if d, ok := generic["detail"].(string); ok && d != "" && apiErr.Detail == "" {
			apiErr.Detail = d
		}
		// 4. {"errors": [{"message": "..."}]}
		if errs, ok := generic["errors"].([]any); ok && len(errs) > 0 {
			if obj, ok := errs[0].(map[string]any); ok {
				if code, ok := obj["code"].(string); ok && code != "" {
					apiErr.Code = code
				}
				if d, ok := obj["message"].(string); ok && d != "" && apiErr.Detail == "" {
					apiErr.Detail = d
				} else if d, ok := obj["detail"].(string); ok && d != "" && apiErr.Detail == "" {
					apiErr.Detail = d
				}
			} else if s, ok := errs[0].(string); ok && apiErr.Detail == "" {
				apiErr.Detail = s
			}
		}
		if tid, ok := generic["traceId"].(string); ok && tid != "" {
			apiErr.TraceID = tid
		}
		// 5. SCIM: {"schemas":["...:Error"], "detail": "...", "scimType": "..."}
		if scimType, ok := generic["scimType"].(string); ok && scimType != "" && apiErr.Detail == "" {
			apiErr.Detail = scimType
		}
	}

	if h := hintForCode(apiErr.Code); h != "" {
		apiErr.Hint = h
	}
	if strings.Contains(apiErr.Code, "FEATURE_NOT_ENABLED") {
		apiErr.Kind = "feature_not_enabled"
	}

	if apiErr.Detail == "" {
		trimmed := strings.TrimSpace(string(body))
		// Don't echo an HTML error page (e.g. a Cloudflare/SPA 4xx) verbatim.
		if len(trimmed) > 0 && trimmed[0] == '<' {
			trimmed = http.StatusText(statusCode)
		}
		apiErr.Detail = trimmed
		if apiErr.Detail == "" {
			apiErr.Detail = http.StatusText(statusCode)
		}
	}
	return apiErr
}

func retryDelay(attempt int, retryAfter string) time.Duration {
	if retryAfter != "" {
		if seconds, err := strconv.Atoi(retryAfter); err == nil && seconds > 0 {
			return min(time.Duration(seconds)*time.Second, maxRetryAfter)
		}
		if t, err := http.ParseTime(retryAfter); err == nil {
			d := time.Until(t)
			if d > 0 {
				return min(d, maxRetryAfter)
			}
		}
	}
	base := time.Duration(math.Pow(2, float64(attempt))) * time.Second
	jitter := time.Duration(rand.IntN(500)) * time.Millisecond
	if base > maxRetryBackoff {
		base = maxRetryBackoff
	}
	return base + jitter
}

func humanBytes(b int) string {
	if b < 1024 {
		return fmt.Sprintf("%dB", b)
	}
	kb := float64(b) / 1024
	if kb < 1024 {
		return fmt.Sprintf("%.1fKB", kb)
	}
	return fmt.Sprintf("%.1fMB", kb/1024)
}
