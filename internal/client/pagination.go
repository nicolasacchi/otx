package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"

	"github.com/tidwall/gjson"
)

// Rest tells what a paginator left on the server when it stopped.
type Rest struct {
	More  bool // rows exist beyond the returned ones
	Total int  // rows on the server; 0 when the API did not say
	Ended bool // the API gave no further rows, so a higher limit does not help
}

// restAtLimit builds the Rest of a listing that stopped at its row limit with
// shown rows. guess is used only when the API gave no total.
func restAtLimit(shown, total int, guess bool) Rest {
	if total > 0 {
		return Rest{More: shown < total, Total: total}
	}
	return Rest{More: guess}
}

// restAtEnd builds the Rest of a listing that ran until the API gave no
// further rows.
func restAtEnd(shown, total int) Rest {
	return Rest{More: shown < total, Total: total, Ended: true}
}

// PageOptions controls page/size pagination over standard OneTrust v1/v2 list
// endpoints. Most OneTrust list endpoints return JSON of the shape:
//
//	{ "content": [...], "totalElements": N, "totalPages": M, "page": 0, "size": 50 }
//
// or:
//
//	{ "data": [...], "page": 0, "size": 50, "totalResults": N }
//
// or, for inventories:
//
//	{ "data": [...], "meta": { "page": { "totalElements": N, "totalPages": M, "number": 0, "size": 50 } } }
//
// PaginatePage normalizes these shapes into a flat []json.RawMessage by walking
// pages until the last one or until maxItems is hit. The last page is known from
// totalPages, else from the total number of rows, else from a short page.
type PageOptions struct {
	StartPage int    // default 0
	Size      int    // page size; default 50
	MaxItems  int    // hard cap (0 = unlimited)
	Param     string // override page param name (default "page")
	SizeParam string // override size param name (default "size")
	ItemsKey  string // override JSON key used to find the items array; if empty, "content" → "data" → "Resources" are tried
}

// PaginatePage walks page-based pagination on a GET endpoint. extraParams are
// merged into each page request. Rest says whether rows were left behind.
func (c *Client) PaginatePage(ctx context.Context, path string, extraParams url.Values, opts PageOptions) ([]json.RawMessage, Rest, error) {
	if opts.Size <= 0 {
		opts.Size = 50
	}
	if opts.Param == "" {
		opts.Param = "page"
	}
	if opts.SizeParam == "" {
		opts.SizeParam = "size"
	}

	out := make([]json.RawMessage, 0, opts.Size)
	page := opts.StartPage
	var firstRow json.RawMessage // of the previous page

	for {
		params := url.Values{}
		for k, v := range extraParams {
			params[k] = v
		}
		params.Set(opts.Param, strconv.Itoa(page))
		params.Set(opts.SizeParam, strconv.Itoa(opts.Size))

		body, err := c.Get(ctx, path, params)
		if err != nil {
			return out, Rest{}, err
		}

		items := extractItems(body, opts.ItemsKey)
		totalPages, total := pagingNumber(body, "totalPages"), TotalRows(body)
		// An endpoint without paging answers every request with the same rows.
		if len(items) > 0 {
			if bytes.Equal(items[0], firstRow) {
				return out, restAtEnd(len(out), total), nil
			}
			firstRow = items[0]
		}
		var lastPage bool
		switch {
		case len(items) == 0:
			lastPage = true
		case totalPages > 0:
			lastPage = page+1 >= totalPages
		case total > 0: // the server may cap the page size, so a short page is not the end
			lastPage = len(out)+len(items) >= total
		default:
			lastPage = len(items) < opts.Size
		}
		for i, it := range items {
			out = append(out, it)
			if opts.MaxItems > 0 && len(out) >= opts.MaxItems {
				return out, restAtLimit(len(out), total, i+1 < len(items) || !lastPage), nil
			}
		}
		if lastPage {
			return out, restAtEnd(len(out), total), nil
		}
		page++
	}
}

// SCIMOptions controls startIndex/count pagination for SCIM 2.0 endpoints
// (/api/scim/v2/Users, /Groups).
type SCIMOptions struct {
	StartIndex int // SCIM is 1-based; default 1
	Count      int // page size; default 50
	MaxItems   int // hard cap (0 = unlimited)
}

// PaginateSCIM walks SCIM startIndex/count pagination. Rest says whether rows
// were left behind.
func (c *Client) PaginateSCIM(ctx context.Context, path string, extraParams url.Values, opts SCIMOptions) ([]json.RawMessage, Rest, error) {
	if opts.StartIndex <= 0 {
		opts.StartIndex = 1
	}
	if opts.Count <= 0 {
		opts.Count = 50
	}

	out := make([]json.RawMessage, 0, opts.Count)
	idx := opts.StartIndex

	for {
		params := url.Values{}
		for k, v := range extraParams {
			params[k] = v
		}
		params.Set("startIndex", strconv.Itoa(idx))
		params.Set("count", strconv.Itoa(opts.Count))

		body, err := c.Get(ctx, path, params)
		if err != nil {
			return out, Rest{}, err
		}

		total := int(gjson.GetBytes(body, "totalResults").Int())
		resources := gjson.GetBytes(body, "Resources")
		if !resources.IsArray() {
			return out, Rest{}, fmt.Errorf("SCIM response missing Resources array")
		}
		rows := resources.Array()
		// The server may cap count, so the next index follows the rows received.
		idx += len(rows)
		lastPage := len(rows) == 0 || (total > 0 && idx > total) ||
			(total == 0 && len(rows) < opts.Count)
		for i, row := range rows {
			out = append(out, json.RawMessage(row.Raw))
			if opts.MaxItems > 0 && len(out) >= opts.MaxItems {
				return out, restAtLimit(opts.StartIndex-1+len(out), total, i+1 < len(rows) || !lastPage), nil
			}
		}
		if lastPage {
			return out, restAtEnd(opts.StartIndex-1+len(out), total), nil
		}
	}
}

// TotalRows reads the number of rows on the server from a list response, or 0
// when the response does not carry it.
func TotalRows(body json.RawMessage) int {
	if n := pagingNumber(body, "totalElements"); n > 0 {
		return n
	}
	return pagingNumber(body, "totalResults")
}

// HasNextPage reports whether a list response says that it is not the last page.
func HasNextPage(body json.RawMessage) bool {
	return gjson.GetBytes(body, "last").Type == gjson.False
}

// pagingNumber reads a paging field of a list response, or 0 when it is absent.
// Most endpoints put these fields at the top level, inventories in meta.page.
func pagingNumber(body json.RawMessage, name string) int {
	for _, prefix := range []string{"", "meta.page.", "page."} {
		if n := gjson.GetBytes(body, prefix+name); n.Type == gjson.Number {
			return int(n.Int())
		}
	}
	return 0
}

func extractItems(body json.RawMessage, key string) (items []json.RawMessage) {
	candidates := []string{key}
	if key == "" {
		candidates = []string{"content", "data", "Resources", "items"}
	}
	for _, k := range candidates {
		if k == "" {
			continue
		}
		arr := gjson.GetBytes(body, k)
		if arr.IsArray() {
			arr.ForEach(func(_, value gjson.Result) bool {
				items = append(items, json.RawMessage(value.Raw))
				return true
			})
			return items
		}
	}
	// Last resort: body itself is an array.
	if gjson.ParseBytes(body).IsArray() {
		gjson.ParseBytes(body).ForEach(func(_, value gjson.Result) bool {
			items = append(items, json.RawMessage(value.Raw))
			return true
		})
	}
	return items
}
