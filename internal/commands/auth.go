package commands

import (
	"context"
	"slices"
	"strings"

	"github.com/nicolasacchi/clicore/redact"
	"github.com/spf13/cobra"
)

// authRevealFlag, when set, prints the full bearer instead of a masked preview.
var authRevealFlag bool

// tokenField returns the full token only when --reveal is passed; otherwise a
// non-revealing preview (e.g. "eyJhbGci...abcd"). Without it, `auth token
// get/refresh` previously echoed the full bearer to stdout unconditionally.
func tokenField(full string) string {
	if authRevealFlag {
		return full
	}
	return redact.Token(full)
}

var authCmd = &cobra.Command{
	Use:   "auth",
	Short: "Inspect OAuth tokens and OneTrust scopes",
}

var authTokenCmd = &cobra.Command{
	Use:   "token",
	Short: "OAuth bearer token operations",
}

var authTokenGetCmd = &cobra.Command{
	Use:   "get",
	Short: "Fetch (and cache) a bearer token for the active tenant",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		info, err := c.Tokens().PeekToken(context.Background())
		if err != nil {
			return err
		}
		if c.Tokens().IsStatic() {
			return printJSONValue(map[string]any{
				"access_token": tokenField(info.AccessToken),
				"token_masked": !authRevealFlag,
				"mode":         "api_key",
				"note":         "static API key — no OAuth expiry",
			})
		}
		return printJSONValue(map[string]any{
			"access_token":       tokenField(info.AccessToken),
			"token_masked":       !authRevealFlag,
			"expires_at":         info.ExpiresAt,
			"expires_in_seconds": info.ExpiresIn,
		})
	},
}

var authTokenRefreshCmd = &cobra.Command{
	Use:   "refresh",
	Short: "Invalidate the cached token and fetch a fresh one",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		c.Tokens().Invalidate()
		info, err := c.Tokens().PeekToken(context.Background())
		if err != nil {
			return err
		}
		return printJSONValue(map[string]any{
			"refreshed":          true,
			"access_token":       tokenField(info.AccessToken),
			"token_masked":       !authRevealFlag,
			"expires_in_seconds": info.ExpiresIn,
		})
	},
}

var authTokenValidateCmd = &cobra.Command{
	Use:   "validate",
	Short: "Confirm that OneTrust accepts the token (GET /api/scim/v3/ResourceTypes)",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, creds, err := getClient()
		if err != nil {
			return err
		}
		if err := probeToken(c); err != nil {
			return err
		}
		return printJSONValue(map[string]any{
			"ok":             true,
			"project":        creds.ProjectName,
			"base_url":       creds.BaseURL,
			"token_accepted": true,
		})
	},
}

var authScopesCmd = &cobra.Command{
	Use:   "scopes",
	Short: "Inspect OAuth scopes",
}

var authScopesListCmd = &cobra.Command{
	Use:   "list",
	Short: "List the OAuth scopes granted to the active credentials (read from the token response)",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		return printScopes(c)
	},
}

var authScopesCheckCmd = &cobra.Command{
	Use:   "check <scope>",
	Short: "Check whether a specific scope is granted",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		scopes, err := c.Tokens().Scopes(context.Background())
		if err != nil {
			return err
		}
		if len(scopes) == 0 {
			return printJSONValue(map[string]any{
				"scope":   args[0],
				"granted": "unknown",
				"note":    scopesUnknown(c),
			})
		}
		return printJSONValue(map[string]any{
			"scope":   args[0],
			"granted": slices.ContainsFunc(scopes, func(s string) bool { return strings.EqualFold(s, args[0]) }),
		})
	},
}

func init() {
	authTokenGetCmd.Flags().BoolVar(&authRevealFlag, "reveal", false, "Print the full bearer token (default: masked preview)")
	authTokenRefreshCmd.Flags().BoolVar(&authRevealFlag, "reveal", false, "Print the full bearer token (default: masked preview)")
	authTokenCmd.AddCommand(authTokenGetCmd, authTokenRefreshCmd, authTokenValidateCmd)
	authScopesCmd.AddCommand(authScopesListCmd, authScopesCheckCmd)
	authCmd.AddCommand(authTokenCmd, authScopesCmd)
	rootCmd.AddCommand(authCmd)
}
