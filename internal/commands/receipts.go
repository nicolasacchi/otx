package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"time"

	"github.com/nicolasacchi/otx/internal/client"
	"github.com/tidwall/gjson"
)

const (
	receiptsPath = "/api/consent/v2/receipts"
	// receiptTime is the documented form of fromDate and toDate: no time zone.
	receiptTime = "2006-01-02T15:04:05"
	// receiptSpan is the longest range that one request accepts, and
	// receiptAge the age after which this API no longer returns a receipt.
	receiptSpan = 24 * time.Hour
	receiptAge  = 90 * 24 * time.Hour
)

// readReceipts returns up to limit receipts (0 = all), newest first. A range
// above receiptSpan is read in several requests.
func readReceipts(ctx context.Context, c *client.Client, dataSubject string, from, to time.Time, limit int) ([]json.RawMessage, client.Rest, error) {
	if dataSubject != "" {
		c = c.WithHeader("identifier", dataSubject)
	}
	if oldest := time.Now().Add(-receiptAge - receiptSpan); !from.IsZero() && from.Before(oldest) {
		if !quietFlag {
			fmt.Fprintln(os.Stderr, "note: this API returns the receipts of the last 90 days only; use 'otx export bulk create' for older ones")
		}
		from = oldest
		if !to.After(from) {
			return []json.RawMessage{}, client.Rest{}, nil
		}
	}
	items := []json.RawMessage{}
	seen := map[string]bool{} // two ranges share their boundary second
	for {
		start := from
		if !from.IsZero() && to.Sub(from) > receiptSpan {
			start = to.Add(-receiptSpan)
		}
		params := paramsWith("size", "50")
		if !start.IsZero() {
			params.Set("fromDate", start.UTC().Format(receiptTime))
		}
		if !to.IsZero() {
			params.Set("toDate", to.UTC().Format(receiptTime))
		}
		body, token := map[string]any{}, ""
		for {
			resp, err := c.Query(ctx, receiptsPath+"?"+params.Encode(), body)
			if err != nil {
				return nil, client.Rest{}, err
			}
			for _, row := range gjson.ParseBytes(flattenItems(resp)).Array() {
				if !row.IsObject() || seen[row.Raw] {
					continue
				}
				if limit > 0 && len(items) == limit {
					return items, client.Rest{More: true}, nil
				}
				seen[row.Raw] = true
				items = append(items, json.RawMessage(row.Raw))
			}
			next := gjson.GetBytes(resp, "pageable.requestContinuation")
			if !next.Exists() {
				next = gjson.GetBytes(resp, "requestContinuation")
			}
			if next.Type == gjson.Null || next.String() == "" || gjson.GetBytes(resp, "last").Bool() {
				if client.HasNextPage(resp) {
					return items, client.Rest{More: true, Ended: true}, nil
				}
				break
			}
			if next.Raw == token {
				return items, client.Rest{More: true, Ended: true}, nil
			}
			token = next.Raw
			body["requestContinuation"] = json.RawMessage(next.Raw)
		}
		if !start.After(from) {
			return items, client.Rest{}, nil
		}
		to = start
	}
}
