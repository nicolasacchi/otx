package client

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/nicolasacchi/clicore/cierrors"
	"github.com/nicolasacchi/clicore/redact"
)

// APIError represents a structured error from the OneTrust API or from otx
// internals (auth failures, write-locked operations, etc).
//
// Kind is a stable symbolic identifier suitable for agent dispatch. Status
// is the HTTP status code when the error originated from a remote call (0 for
// local errors). Hint is an actionable single-line suggestion shown to humans
// on stderr.
type APIError struct {
	Status int
	Kind   string
	Detail string
	Hint   string
	// Code is the vendor error code (e.g. OneTrust's errors[0].code) and
	// TraceID the vendor trace id, when the response carried them.
	Code    string
	TraceID string
	// Printed says that stdout already holds the answer (e.g. a failed job), so
	// the error belongs on stderr only.
	Printed bool
}

func (e *APIError) Error() string {
	if e.Detail != "" {
		if e.Status > 0 {
			return fmt.Sprintf("%d: %s", e.Status, e.Detail)
		}
		return e.Detail
	}
	if e.Status > 0 {
		return fmt.Sprintf("API error %d", e.Status)
	}
	return "error"
}

// ExitCode maps the error to the documented otx exit-code table.
//
//	0 ok
//	1 generic
//	2 auth          (401, 403)
//	3 validation    (400, 409, 422)
//	4 not-found     (404)
//	5 rate-limit    (429)
//	6 deprecated / unsupported / write-locked
//	7 async-timeout
func (e *APIError) ExitCode() int {
	// otx-specific kinds first — these carry semantics the fleet-canonical table
	// doesn't know about (forbidden_scope, the OneTrust SPA-shell
	// non_json_response, the local validation guard with Status 0).
	switch e.Kind {
	case "auth_failed", "forbidden_scope":
		return 2
	case "validation":
		return 3
	case "not_found", "no_endpoint", "non_json_response":
		return 4
	case "rate_limited":
		return 5
	}
	// Everything else — the shared guard kinds (write_locked / deprecated_endpoint
	// / not_publicly_documented → 6, async_timeout → 7) and the HTTP-status
	// fallback (401/403→2, 400/409/422→3, 404→4, 429→5, else 1) — delegates to the single
	// fleet source of truth.
	return cierrors.ExitCodeFor(e.Status, e.Kind)
}

// NoRoute reports whether the tenant has no such API route, whatever the ID.
func (e *APIError) NoRoute() bool {
	return e.Kind == "no_endpoint" || e.Kind == "non_json_response"
}

// noRouteError is the error for a path that the tenant does not serve. OneTrust
// says so in two ways: a 404 that names no endpoint (kind no_endpoint), or 200
// with its web page (kind non_json_response).
func noRouteError(status int, kind, method, rawURL, answer string) *APIError {
	path := redact.Marker
	if u, err := url.Parse(rawURL); err == nil {
		path = maskedPath(u)
	}
	return &APIError{
		Status: status,
		Kind:   kind,
		Detail: fmt.Sprintf("this tenant has no API route %s %s (OneTrust answered %s)", method, path, answer),
		Hint:   "the ID and the credentials are not the cause: either the module is not active on this tenant, or OneTrust does not serve this path",
	}
}

// isNoRouteBody tells the 404 of a missing route from the 404 of a missing record.
func isNoRouteBody(body []byte) bool {
	s := strings.ToLower(string(body))
	return strings.Contains(s, "no endpoint") || strings.Contains(s, "no static resource") || isNonJSONBody("", body)
}

// hintForCode returns a specific hint for known OneTrust error codes, or "".
func hintForCode(code string) string {
	switch {
	case strings.Contains(code, "MAX_BULK_EXPORT_CONCURRENT_RUNS_PER_TENANT"):
		return "OneTrust allows one running bulk-export job per export type — wait for the current one to finish (otx export bulk list / status) and retry"
	case strings.Contains(code, "FEATURE_NOT_ENABLED"):
		return "this feature is gated on the tenant, not a credentials problem — ask OneTrust to enable it for your tenant"
	}
	return ""
}

func kindForStatus(status int) string {
	switch status {
	case 400, 409, 422:
		return "validation"
	case 401:
		return "auth_failed"
	case 403:
		return "forbidden_scope"
	case 404:
		return "not_found"
	case 429:
		return "rate_limited"
	}
	if status >= 500 {
		return "server_error"
	}
	return "api_error"
}

func hintForStatus(status int) string {
	switch status {
	case 400, 422:
		return "request body or query rejected — check field shapes and required params"
	case 409:
		return "request conflicts with the current state of the resource — re-read it and retry"
	case 401:
		return "auth failed — check client_id/client_secret or run 'otx config doctor'"
	case 403:
		return "missing OAuth scope — check 'otx auth scopes list' against this endpoint's requirement"
	case 404:
		return "resource not found — verify the ID and that your tenant has the module enabled"
	case 429:
		return "rate limited — backoff or contact OneTrust support for limits"
	}
	if status >= 500 {
		return "OneTrust server error — retry after a brief delay; check https://status.onetrust.com/"
	}
	return ""
}
