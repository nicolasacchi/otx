package commands

import (
	"context"
	"net/url"

	"github.com/spf13/cobra"
)

var roleCmd = &cobra.Command{
	Use:   "role",
	Short: "Roles, and who has them",
}

var (
	roleUser       string
	roleOrg        string
	roleAssignFile string
)

// -------- role --------

var roleListCmd = &cobra.Command{
	Use:   "list",
	Short: "List roles",
	RunE: func(cmd *cobra.Command, args []string) error {
		return listPages("role.list", "/api/access/v3/roles", nil)
	},
}

var roleAssignCmd = &cobra.Command{
	Use:   "assign <role-id>",
	Short: "Give a user a role in an organization (--user, --org)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		path, body, err := accessLevel(args[0], roleAssignFile)
		if err != nil {
			return err
		}
		resp, err := c.Post(context.Background(), path, body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

var roleRevokeCmd = &cobra.Command{
	Use:   "revoke <role-id>",
	Short: "Take a role in an organization from a user (--user, --org)",
	Args:  cobra.RangeArgs(1, 2),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		if len(args) == 2 {
			return validationErr("OneTrust has no role assignment ids: name the assignment with --user and --org")
		}
		path, body, err := accessLevel(args[0], "")
		if err != nil {
			return err
		}
		if err := c.DeleteWithBody(context.Background(), path, body); err != nil {
			return err
		}
		return printJSONValue(map[string]any{"revoked": true})
	},
}

// accessLevel returns the path and the body that name one role of a user in an
// organization. A file can give the organization, instead of --org.
func accessLevel(roleID, file string) (string, map[string]any, error) {
	if roleUser == "" {
		return "", nil, validationErr("--user is required")
	}
	body := map[string]any{}
	if file != "" {
		var err error
		if body, err = readJSONObject(file); err != nil {
			return "", nil, err
		}
	}
	body["roleId"] = roleID
	if roleOrg != "" {
		body["organizationId"] = roleOrg
	}
	if body["organizationId"] == nil {
		return "", nil, validationErr("--org is required (organizationId of 'otx org list')")
	}
	return "/api/access/v2/users/" + url.PathEscape(roleUser) + "/access-levels", body, nil
}

// -------- scope --------

var scopeCmd = &cobra.Command{
	Use:   "scope",
	Short: "OAuth scopes granted to the active credentials + grant/revoke on roles",
}

var scopeListCmd = &cobra.Command{
	Use:   "list",
	Short: "List the OAuth scopes granted to the active credentials (as 'otx auth scopes list')",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		return printScopes(c)
	},
}

var scopeGrantCmd = &cobra.Command{
	Use:   "grant <role-id> <scope>",
	Short: "Grant a scope to a role",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		resp, err := c.Post(context.Background(),
			"/api/access/v1/roles/"+url.PathEscape(args[0])+"/scopes",
			map[string]any{"scope": args[1]})
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

var scopeRevokeCmd = &cobra.Command{
	Use:   "revoke <role-id> <scope>",
	Short: "Revoke a scope from a role",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		if err := c.Delete(context.Background(),
			"/api/access/v1/roles/"+url.PathEscape(args[0])+"/scopes/"+url.PathEscape(args[1])); err != nil {
			return err
		}
		return printJSONValue(map[string]any{"revoked": true})
	},
}

func init() {
	for _, cmd := range []*cobra.Command{roleAssignCmd, roleRevokeCmd} {
		cmd.Flags().StringVar(&roleUser, "user", "", "User ID (required)")
		cmd.Flags().StringVar(&roleOrg, "org", "", "Organization ID that the role applies to (organizationId of 'otx org list')")
	}
	roleAssignCmd.Flags().StringVar(&roleAssignFile, "file", "", "Path to a JSON body (or '-') with organizationId, instead of --org")

	scopeCmd.AddCommand(scopeListCmd, scopeGrantCmd, scopeRevokeCmd)
	roleCmd.AddCommand(roleListCmd, roleAssignCmd, roleRevokeCmd, scopeCmd)
	rootCmd.AddCommand(roleCmd)
}
