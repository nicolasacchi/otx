package commands

import (
	"context"
	"encoding/json"
	"errors"
	"sync"
	"time"

	"github.com/nicolasacchi/otx/internal/client"
	"github.com/nicolasacchi/otx/internal/timeparse"
	"github.com/spf13/cobra"
)

var overviewCmd = &cobra.Command{
	Use:   "overview",
	Short: "Parallel fan-out across modules — single-call OneTrust health snapshot",
	Long: `overview fans out parallel calls across every product surface otx covers and
returns a single rolled-up JSON object. Useful as a "is anything on fire?"
snapshot or a daily-changelog data source.

Sections (each runs concurrently with its own error envelope on failure):
  consent_receipts        — receipts over the last --window
  dsar_open               — requests in the stage IN_PROGRESS
  assessment_under_review — assessments under review
  incidents_recent        — incidents created over the last --window
  vendors                 — vendors in the inventory
  auth                    — current token's expires_in_seconds
  scopes                  — number of granted OAuth scopes

Receipts, requests and incidents are counted up to 1000, then "more": true.

Failures in any single section do NOT abort the call — each goroutine
captures its own error and surfaces it in the result map as an error
envelope under the section name (e.g. "dsar_open_error": {...}).`,
}

var overviewWindow string

func init() {
	overviewCmd.Flags().StringVar(&overviewWindow, "window", "24h", "Time window of the consent and incident sections (e.g. 24h, 7d)")
	overviewCmd.RunE = runOverview
	rootCmd.AddCommand(overviewCmd)
}

// overviewMaxRows bounds the rows read to count them, where the API gives no
// total.
const overviewMaxRows = 1000

// overviewCount reports n rows under key, and whether there are more.
func overviewCount(key string, n int, rest client.Rest) map[string]any {
	out := map[string]any{key: n}
	if rest.More {
		out["more"] = true
	}
	return out
}

func runOverview(cmd *cobra.Command, args []string) error {
	now := time.Now()
	from, err := timeparse.Parse(overviewWindow, now)
	if err != nil || !from.Before(now) {
		return validationErr("--window %q is not a past time range (use for example 24h or 7d)", overviewWindow)
	}
	c, creds, err := getClient()
	if err != nil {
		return err
	}

	result := map[string]any{
		"project":  creds.ProjectName,
		"base_url": creds.BaseURL,
		"window":   overviewWindow,
		"at":       now.UTC().Format(time.RFC3339),
	}
	var mu sync.Mutex
	var wg sync.WaitGroup

	probe := func(key string, fn func() (any, error)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			v, err := fn()
			mu.Lock()
			defer mu.Unlock()
			if err != nil {
				result[key+"_error"] = sanitizeError(err)
				return
			}
			result[key] = v
		}()
	}

	ctx := context.Background()

	probe("consent_receipts", func() (any, error) {
		items, rest, err := readReceipts(ctx, c, "", from, now, overviewMaxRows)
		out := overviewCount("total", len(items), rest)
		out["window"] = overviewWindow
		return out, err
	})

	probe("dsar_open", func() (any, error) {
		// The answer is an array without a total.
		items, rest, err := c.PaginatePage(ctx, dsarPath+"/en-us", paramsWith("status", "IN_PROGRESS"), paginateOpts(overviewMaxRows))
		return overviewCount("count", len(items), rest), err
	})

	probe("assessment_under_review", func() (any, error) {
		body, err := c.Get(ctx, assessmentsPath, paramsWith("assessmentStatuses", "UNDER_REVIEW", "size", "1"))
		if err != nil {
			return nil, err
		}
		return map[string]any{"count": client.TotalRows(body)}, nil
	})

	probe("incidents_recent", func() (any, error) {
		opts := paginateOpts(overviewMaxRows)
		var badDate error
		opts.Until = func(row json.RawMessage) bool {
			at, err := rowTime(row, "createdDate")
			if err != nil {
				badDate = err
			}
			return err != nil || at.Before(from)
		}
		items, rest, err := c.PaginateQuery(ctx, incidentSearchPath, incidentsNewestFirst, map[string]any{}, opts)
		if err == nil {
			err = badDate
		}
		return overviewCount("count", len(items), rest), err
	})

	probe("vendors", func() (any, error) {
		body, err := c.Get(ctx, "/api/inventory/v2/inventories/vendors", paramsWith("size", "1"))
		if err != nil {
			return nil, err
		}
		return map[string]any{"total": client.TotalRows(body)}, nil
	})

	probe("auth", func() (any, error) {
		info, err := c.Tokens().PeekToken(ctx)
		if err != nil {
			return nil, err
		}
		return map[string]any{"expires_in_seconds": info.ExpiresIn}, nil
	})

	probe("scopes", func() (any, error) {
		scopes, err := c.Tokens().Scopes(ctx)
		if err != nil {
			return nil, err
		}
		if len(scopes) == 0 {
			return nil, errors.New(scopesUnknown(c))
		}
		return map[string]any{"granted": len(scopes)}, nil
	})

	wg.Wait()
	return printJSONValue(result)
}

// sanitizeError converts an APIError into a small map suitable for embedding
// inside the overview response.
func sanitizeError(err error) map[string]any {
	if apiErr, ok := err.(interface{ Error() string }); ok {
		return map[string]any{"detail": apiErr.Error()}
	}
	return map[string]any{"detail": err.Error()}
}
