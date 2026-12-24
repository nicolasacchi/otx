package commands

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"

	"github.com/nicolasacchi/otx/internal/client"
	"github.com/nicolasacchi/otx/internal/config"
	"github.com/spf13/cobra"
)

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Manage OneTrust tenant credentials and the local profile file",
}

var (
	cfgAddClientID     string
	cfgAddClientSecret string
	cfgAddAPIKey       string
	cfgAddBaseURL      string
	cfgAddWriteID      string
	cfgAddWriteSecret  string
)

// configDryRun prints the intended change to the local config file (no
// secrets) and returns client.ErrDryRun, which Execute reports as success.
func configDryRun(action, name string, extra map[string]any) error {
	out := map[string]any{"dry_run": true, "action": action, "file": config.ConfigPath(), "project": name}
	for k, v := range extra {
		out[k] = v
	}
	b, _ := json.MarshalIndent(out, "", "  ")
	fmt.Println(string(b))
	return client.ErrDryRun
}

var configAddCmd = &cobra.Command{
	Use:   "add <name>",
	Short: "Add or replace a named project profile",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if cfgAddAPIKey == "" && (cfgAddClientID == "" || cfgAddClientSecret == "") {
			return validationErr("provide --api-key, or both --client-id and --client-secret")
		}
		if cfgAddBaseURL == "" {
			cfgAddBaseURL = "https://app-eu.onetrust.com"
		}
		if dryRunFlag {
			mode := "oauth"
			if cfgAddAPIKey != "" {
				mode = "api_key"
			}
			return configDryRun("config.add", args[0], map[string]any{"base_url": cfgAddBaseURL, "auth_mode": mode, "write_credentials": cfgAddWriteID != ""})
		}
		p := &config.Project{
			ClientID:          cfgAddClientID,
			ClientSecret:      cfgAddClientSecret,
			APIKey:            cfgAddAPIKey,
			BaseURL:           cfgAddBaseURL,
			WriteClientID:     cfgAddWriteID,
			WriteClientSecret: cfgAddWriteSecret,
		}
		if err := config.AddProject(args[0], p); err != nil {
			return err
		}
		fmt.Fprintf(os.Stderr, "added project %q at %s\n", args[0], config.ConfigPath())
		return nil
	},
}

var configRemoveCmd = &cobra.Command{
	Use:   "remove <name>",
	Short: "Remove a named project profile",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if dryRunFlag {
			return configDryRun("config.remove", args[0], nil)
		}
		return config.RemoveProject(args[0])
	},
}

var configUseCmd = &cobra.Command{
	Use:   "use <name>",
	Short: "Set the default project",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if dryRunFlag {
			return configDryRun("config.use", args[0], nil)
		}
		return config.SetDefaultProject(args[0])
	},
}

var configListCmd = &cobra.Command{
	Use:   "list",
	Short: "List configured projects (secrets masked)",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.ListProjects()
		if errors.Is(err, config.ErrNoConfig) {
			return &client.APIError{Kind: "not_found", Detail: "no config file at " + config.ConfigPath(), Hint: "run 'otx config add <name>' to create one"}
		}
		if err != nil {
			return err
		}
		rows := make([]map[string]any, 0, len(cfg.Projects))
		for name, p := range cfg.Projects {
			row := map[string]any{
				"name":     name,
				"write":    p.WriteClientID != "",
				"base_url": p.BaseURL,
				"default":  name == cfg.DefaultProject,
			}
			if p.APIKey != "" {
				row["auth_mode"] = "api_key"
				row["api_key"] = config.MaskSecret(p.APIKey)
			} else {
				row["auth_mode"] = "oauth"
				row["client_id"] = config.MaskSecret(p.ClientID)
			}
			rows = append(rows, row)
		}
		body, _ := json.Marshal(rows)
		return printData("config.list", body)
	},
}

var configCurrentCmd = &cobra.Command{
	Use:   "current",
	Short: "Show the active project and its config path",
	RunE: func(cmd *cobra.Command, args []string) error {
		cfg, err := config.ListProjects()
		if errors.Is(err, config.ErrNoConfig) {
			return &client.APIError{Kind: "not_found", Detail: "no config file at " + config.ConfigPath()}
		}
		if err != nil {
			return err
		}
		name := projectFlag
		if name == "" {
			name = cfg.DefaultProject
		}
		p := cfg.Projects[name]
		out := map[string]any{
			"path":            config.ConfigPath(),
			"project":         name,
			"default_project": cfg.DefaultProject,
		}
		if p != nil {
			out["base_url"] = p.BaseURL
			out["has_write_credentials"] = p.WriteClientID != ""
			if p.APIKey != "" {
				out["auth_mode"] = "api_key"
				out["api_key"] = config.MaskSecret(p.APIKey)
			} else {
				out["auth_mode"] = "oauth"
				out["client_id"] = config.MaskSecret(p.ClientID)
			}
		}
		return printJSONValue(out)
	},
}

var configDoctorCmd = &cobra.Command{
	Use:   "doctor",
	Short: "Probe the configured tenant: OAuth token exchange + scope discovery",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, creds, err := getClient()
		if err != nil {
			return err
		}
		report := map[string]any{
			"project":   creds.ProjectName,
			"base_url":  creds.BaseURL,
			"auth_mode": creds.AuthMode(),
		}

		// Token exchange (or static API-key validation).
		tokInfo, err := c.Tokens().PeekToken(context.Background())
		if err != nil {
			report["oauth_token"] = map[string]any{"ok": false, "error": err.Error()}
			return printJSONValue(report)
		}
		if c.Tokens().IsStatic() {
			// A static API key has no OAuth expiry; prove it works by hitting a
			// lightweight authenticated endpoint below (the scopes probe).
			report["api_key"] = map[string]any{"ok": true, "static": true}
		} else {
			report["oauth_token"] = map[string]any{
				"ok":                 true,
				"expires_in_seconds": tokInfo.ExpiresIn,
				"expires_at":         tokInfo.ExpiresAt,
			}
		}

		// Scope discovery — best-effort. Many tenants don't expose the endpoint;
		// that's not a setup failure, so report it as "unavailable" rather than
		// an error (the OAuth token exchange above already proves auth works).
		scopes, scopeErr := c.Get(context.Background(), "/api/access/v1/oauth/scopes", nil)
		switch {
		case scopeErr == nil:
			report["scopes"] = map[string]any{"ok": true, "raw": scopes}
		case scopesUnavailable(scopeErr):
			report["scopes"] = map[string]any{
				"ok":        false,
				"available": false,
				"note":      "scope-discovery endpoint not present on this tenant; inspect scopes in the OneTrust UI",
			}
		default:
			report["scopes"] = map[string]any{"ok": false, "error": scopeErr.Error()}
		}

		return printJSONValue(report)
	},
}

func init() {
	configAddCmd.Flags().StringVar(&cfgAddClientID, "client-id", "", "OAuth client_id (required unless --api-key)")
	configAddCmd.Flags().StringVar(&cfgAddClientSecret, "client-secret", "", "OAuth client_secret (required unless --api-key)")
	configAddCmd.Flags().StringVar(&cfgAddAPIKey, "api-key", "", "OneTrust API key as a direct bearer token (alternative to --client-id/--client-secret)")
	configAddCmd.Flags().StringVar(&cfgAddBaseURL, "base-url", "", "Tenant origin (default https://app-eu.onetrust.com)")
	configAddCmd.Flags().StringVar(&cfgAddWriteID, "write-client-id", "", "Write-scoped OAuth client_id (optional)")
	configAddCmd.Flags().StringVar(&cfgAddWriteSecret, "write-client-secret", "", "Write-scoped OAuth client_secret (optional)")

	configCmd.AddCommand(configAddCmd, configRemoveCmd, configUseCmd, configListCmd, configCurrentCmd, configDoctorCmd)
	rootCmd.AddCommand(configCmd)
}
