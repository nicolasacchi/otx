package commands

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/nicolasacchi/otx/internal/client"
)

// A presigned URL gives access to the file, so an error must not repeat it.
func TestDownloadErrorsHideThePresignedURL(t *testing.T) {
	closed := httptest.NewServer(http.NotFoundHandler())
	host := closed.Listener.Addr().String()
	closed.Close()

	const secret = "/bucket/jane%40example.com.pdf?X-Amz-Signature=SECRETSIG"
	for name, download := range map[string]func(string) error{
		"attachment": func(u string) error { return streamToOutput(&client.Client{}, u, "") },
		"export part": func(u string) error {
			_, _, err := fetchPresigned(u, nil)
			return err
		},
	} {
		for base, want := range map[string]string{
			"http://" + host:     "http://" + host + "/***REDACTED***",
			"http://127.0.0.1 x": "***REDACTED***",
		} {
			t.Run(name+" "+base, func(t *testing.T) {
				err := download(base + secret)
				if err == nil {
					t.Fatal("no error")
				}
				if s := err.Error(); !strings.Contains(s, want) || strings.Contains(s, "SECRETSIG") || strings.Contains(s, "jane") {
					t.Errorf("err = %q, want %q and nothing else of the URL", s, want)
				}
			})
		}
	}
}
