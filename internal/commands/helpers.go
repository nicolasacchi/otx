package commands

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/nicolasacchi/otx/internal/async"
	"github.com/nicolasacchi/otx/internal/client"
	"github.com/tidwall/gjson"
)

// printScopes prints the OAuth scopes granted to the active credentials. They
// come with the token: OneTrust has no endpoint that lists scopes.
func printScopes(c *client.Client) error {
	scopes, err := c.Tokens().Scopes(context.Background())
	if err != nil {
		return err
	}
	if len(scopes) == 0 {
		return printJSONValue(map[string]any{
			"ok":        false,
			"available": false,
			"detail":    scopesUnknown(c),
			"hint":      scopesHint,
		})
	}
	rows := make([]map[string]string, len(scopes))
	for i, s := range scopes {
		rows[i] = map[string]string{"scope": s}
	}
	body, err := json.Marshal(rows)
	if err != nil {
		return err
	}
	return printData("auth.scopes.list", body)
}

const scopesHint = "inspect granted scopes in the OneTrust UI: Global Settings → Access Management → Client Credentials"

// scopesUnknown says why the scopes of the active credentials are not known.
func scopesUnknown(c *client.Client) string {
	if c.Tokens().IsStatic() {
		return "OneTrust tells the scopes only when it issues an OAuth token, and an API key needs no token"
	}
	return "the token response of this tenant does not name the granted scopes"
}

// probeToken calls a small endpoint to prove that the service accepts the
// token. A missing scope proves it too: only a refused token gives a 401.
func probeToken(c *client.Client) error {
	_, err := c.Get(context.Background(), "/api/scim/v3/ResourceTypes", nil)
	var apiErr *client.APIError
	if errors.As(err, &apiErr) && apiErr.Status == http.StatusForbidden {
		return nil
	}
	return err
}

// getDetails prints the answer to a GET as it is.
func getDetails(path string, params url.Values) error {
	c, _, err := getClient()
	if err != nil {
		return err
	}
	body, err := c.Get(context.Background(), path, params)
	if err != nil {
		return err
	}
	return printJSONValue(body)
}

// listPages prints a list that OneTrust serves page by page to GET requests.
func listPages(command, path string, params url.Values) error {
	c, _, err := getClient()
	if err != nil {
		return err
	}
	items, rest, err := c.PaginatePage(context.Background(), path, params, paginateOpts(resolvedLimit()))
	if err != nil {
		return err
	}
	return printList(command, items, rest)
}

// queryPages prints a list that OneTrust serves page by page to read-only POST
// requests with a filter body.
func queryPages(command, path string, filter any) error {
	c, _, err := getClient()
	if err != nil {
		return err
	}
	items, rest, err := c.PaginateQuery(context.Background(), path, nil, filter, paginateOpts(resolvedLimit()))
	if err != nil {
		return err
	}
	return printList(command, items, rest)
}

// oneOf returns the documented value that s names in any case, or a validation
// error: OneTrust may ignore a wrong filter value and return every row.
func oneOf(flag, s string, allowed ...string) (string, error) {
	for _, a := range allowed {
		if strings.EqualFold(s, a) {
			return a, nil
		}
	}
	return "", validationErr("%s %q is not one of %s", flag, s, strings.Join(allowed, ", "))
}

// readJSONObject reads a request body that must be a JSON object.
func readJSONObject(path string) (map[string]any, error) {
	body, err := readJSONFile(path)
	if err != nil {
		return nil, err
	}
	obj, ok := body.(map[string]any)
	if !ok {
		return nil, validationErr("--file %s must contain a JSON object, got %T", path, body)
	}
	return obj, nil
}

// printFailedJob prints a job that ended without completing, and returns err so
// that the exit code is not 0. Any other error is returned as it is.
func printFailedJob(job json.RawMessage, err error) error {
	var apiErr *client.APIError
	if !errors.As(err, &apiErr) || apiErr.Kind != async.KindJobFailed {
		return err
	}
	if perr := printJSONValue(job); perr != nil {
		return perr
	}
	apiErr.Printed = true
	return apiErr
}

// flattenItems normalizes a OneTrust paged response (which may use
// "content"/"data"/"Resources"/"items") into a JSON array. When the body is
// already an array it is returned unchanged.
func flattenItems(body json.RawMessage) json.RawMessage {
	root := gjson.ParseBytes(body)
	if root.IsArray() {
		return body
	}
	for _, k := range []string{"content", "data", "Resources", "items", "value"} {
		v := root.Get(k)
		if v.IsArray() {
			return json.RawMessage(v.Raw)
		}
	}
	return body
}

// paramsWith builds a url.Values seeded with optional key/value string pairs;
// empty values are skipped.
func paramsWith(kv ...string) url.Values {
	p := url.Values{}
	for i := 0; i+1 < len(kv); i += 2 {
		if kv[i+1] == "" {
			continue
		}
		p.Set(kv[i], kv[i+1])
	}
	return p
}

// scimPaginateOpts builds a SCIM pagination options struct from a limit value.
func scimPaginateOpts(limit int) clientSCIMOpts {
	return clientSCIMOpts{Count: 50, MaxItems: limit}
}

// buildMultipart packages the file at path ("-" is stdin) as the "file" part of
// a multipart/form-data body, after a JSON part for each entry of parts. It
// returns the body and its Content-Type, for client.Raw.
func buildMultipart(path string, parts map[string]any) ([]byte, string, error) {
	var content []byte
	var err error
	name := filepath.Base(path)
	if path == "-" {
		name = "stdin.json"
		content, err = io.ReadAll(os.Stdin)
	} else {
		content, err = os.ReadFile(path)
	}
	if err != nil {
		return nil, "", err
	}

	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	for field, value := range parts {
		part, err := w.CreatePart(textproto.MIMEHeader{
			"Content-Disposition": {fmt.Sprintf(`form-data; name=%q`, field)},
			"Content-Type":        {"application/json"},
		})
		if err != nil {
			return nil, "", err
		}
		if err := json.NewEncoder(part).Encode(value); err != nil {
			return nil, "", err
		}
	}
	part, err := w.CreateFormFile("file", name)
	if err != nil {
		return nil, "", err
	}
	if _, err := part.Write(content); err != nil {
		return nil, "", err
	}
	if err := w.Close(); err != nil {
		return nil, "", err
	}
	return buf.Bytes(), w.FormDataContentType(), nil
}
