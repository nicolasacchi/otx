package client

import (
	"net/url"
	"testing"

	"github.com/nicolasacchi/clicore/redact"
)

func TestMaskedPath(t *testing.T) {
	const id = "0a1b2c3d-1111-4222-8333-444455556666"
	for in, want := range map[string]string{
		"/api/consentmanager/v2/datasubjects":                            "/api/consentmanager/v2/datasubjects",
		"/api/consentmanager/v1/datasubjects/any%2Fid/receipts":          "/api/consentmanager/v1/datasubjects/" + redact.Marker + "/receipts",
		"/api/scim/v2/Users/" + url.PathEscape("jane@example.com"):       "/api/scim/v2/Users/" + redact.Marker,
		"/api/scim/v2/Users/jane%40example.com":                          "/api/scim/v2/Users/" + redact.Marker,
		"/api/dsar/requests/+390000000000/subtasks":                      "/api/dsar/requests/" + redact.Marker + "/subtasks",
		"/api/dsar/requests/" + url.PathEscape("000 000-0000"):           "/api/dsar/requests/" + redact.Marker,
		"/api/dsar/requests/0000000000":                                  "/api/dsar/requests/" + redact.Marker,
		"/api/ot-insights/v1/bulk-export-jobs/" + id + "/download/pages": "/api/ot-insights/v1/bulk-export-jobs/" + id + "/download/pages",
		"/api/dsar/requests/1234":                                        "/api/dsar/requests/1234",
	} {
		u, err := url.Parse("https://api.example.com" + in)
		if err != nil {
			t.Fatal(err)
		}
		if got := maskedPath(u); got != want {
			t.Errorf("maskedPath(%q) = %q, want %q", in, got, want)
		}
	}
}
