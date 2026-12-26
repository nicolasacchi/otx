package client

import (
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/nicolasacchi/clicore/redact"
)

// Timing makes every HTTP request print its duration on stderr (--timing). Set
// it before the first request.
var Timing bool

// Timed wraps an HTTP transport (nil is the default one) so that it honours
// Timing. Every http.Client of otx uses it, so token requests, retries and
// file downloads are timed too.
func Timed(base http.RoundTripper) http.RoundTripper {
	return timedTransport{base}
}

type timedTransport struct{ base http.RoundTripper }

func (t timedTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	base := t.base
	if base == nil {
		base = http.DefaultTransport
	}
	if !Timing {
		return base.RoundTrip(req)
	}
	start := time.Now()
	resp, err := base.RoundTrip(req)
	if err != nil {
		printTiming(req, "failed", start)
		return resp, err
	}
	// The request is over when the body has been read, not at the headers.
	resp.Body = &timedBody{ReadCloser: resp.Body, done: func() {
		printTiming(req, fmt.Sprint(resp.StatusCode), start)
	}}
	return resp, nil
}

type timedBody struct {
	io.ReadCloser
	once sync.Once
	done func()
}

func (b *timedBody) Close() error {
	err := b.ReadCloser.Close()
	b.once.Do(b.done)
	return err
}

// printTiming leaves the query out: it can hold personal data or a signature.
func printTiming(req *http.Request, result string, start time.Time) {
	fmt.Fprintf(os.Stderr, "timing: %s %s://%s%s %s %s\n",
		req.Method, req.URL.Scheme, req.URL.Host, maskedPath(req.URL), result, time.Since(start).Round(time.Millisecond))
}

// phoneLike matches a path segment that is only a phone number, with or without
// "+" and separators. A long numeric id looks the same and is masked too.
var phoneLike = regexp.MustCompile(`^\+?[0-9(][0-9 ().-]{6,}[0-9]$`)

// subjectRoutes are the fixed words that follow "datasubjects" in the paths
// that take the identifier in a header.
var subjectRoutes = map[string]bool{
	"details": true, "ds-profiles": true, "dataelements": true, "preferences": true,
}

// maskedPath returns the path of u without personal data, which redact.URL
// masks only in the query. The segment after "datasubjects" is masked unless it
// is part of the route: a data subject identifier can have any form.
func maskedPath(u *url.URL) string {
	segments := strings.Split(u.EscapedPath(), "/")
	for _, i := range personalIndexes(segments) {
		segments[i] = redact.Marker
	}
	return strings.Join(segments, "/")
}

// personalIndexes returns the positions of the escaped path segments that hold
// personal data.
func personalIndexes(segments []string) (found []int) {
	for i, s := range segments {
		text, err := url.PathUnescape(s)
		if err != nil || strings.Contains(text, "@") || phoneLike.MatchString(text) ||
			i > 0 && segments[i-1] == "datasubjects" && !subjectRoutes[s] {
			found = append(found, i)
		}
	}
	return found
}

// personalSegments returns the path segments of raw that previewURL hides, both
// decoded and as they are in the URL.
func personalSegments(raw string) (values []string) {
	u, err := url.Parse(raw)
	if err != nil {
		return nil
	}
	segments := strings.Split(u.EscapedPath(), "/")
	for _, i := range personalIndexes(segments) {
		if isRecordID(segments, i) {
			continue
		}
		values = append(values, segments[i])
		if text, err := url.PathUnescape(segments[i]); err == nil {
			values = append(values, text)
		}
	}
	return values
}

// maskedURL returns raw without personal data in the path or in the query.
func maskedURL(raw string) string {
	return maskURL(raw, maskedPath)
}

func maskURL(raw string, maskPath func(*url.URL) string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return redact.Marker
	}
	s := u.Scheme + "://" + u.Host + maskPath(u)
	if u.RawQuery != "" {
		s += "?" + u.RawQuery
	}
	return redact.URL(s)
}

var allDigits = regexp.MustCompile(`^[0-9]+$`)

// isRecordID reports whether segment i is only digits and does not name a data
// subject: the id of a record, which looks like a phone number when it is long.
func isRecordID(segments []string, i int) bool {
	return allDigits.MatchString(segments[i]) && (i == 0 || segments[i-1] != "datasubjects")
}

// previewURL is maskedURL for the preview of a write, which has to show the
// record that the write changes: its numeric id stays readable.
func previewURL(raw string) string {
	return maskURL(raw, func(u *url.URL) string {
		segments := strings.Split(u.EscapedPath(), "/")
		for _, i := range personalIndexes(segments) {
			if !isRecordID(segments, i) {
				segments[i] = redact.Marker
			}
		}
		return strings.Join(segments, "/")
	})
}

// MaskDownloadError hides the URL that an error of the HTTP client repeats, but
// for its host. The path and the query of a presigned URL can hold personal
// data, and its signature gives access to the file.
func MaskDownloadError(err error) error {
	var ue *url.Error
	if errors.As(err, &ue) {
		masked := redact.Marker
		if u, perr := url.Parse(ue.URL); perr == nil && u.Host != "" {
			masked = u.Scheme + "://" + u.Host + "/" + redact.Marker
		}
		ue.URL = masked
	}
	return err
}
