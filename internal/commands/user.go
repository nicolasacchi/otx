package commands

import (
	"context"
	"net/url"

	"github.com/spf13/cobra"
)

var userCmd = &cobra.Command{
	Use:   "user",
	Short: "SCIM 2.0 user management (/api/scim/v2/Users)",
}

var (
	userListFilter  string
	userCreateFile  string
	userPatchFile   string
	groupListFilter string
	groupAddUserIDs string
)

var userListCmd = &cobra.Command{
	Use:   "list",
	Short: "List users (SCIM startIndex/count pagination)",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		params := paramsWith("filter", userListFilter)
		limit := resolvedLimit()
		items, rest, err := c.PaginateSCIM(context.Background(), "/api/scim/v2/Users", params, scimPaginateOpts(limit))
		if err != nil {
			return err
		}
		return printList("user.list", items, rest)
	},
}

var userGetCmd = &cobra.Command{
	Use:   "get <user-id>",
	Short: "Get a user by ID",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		body, err := c.Get(context.Background(), "/api/scim/v2/Users/"+url.PathEscape(args[0]), nil)
		if err != nil {
			return err
		}
		return printJSONValue(body)
	},
}

var userCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a SCIM user",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		body, err := readJSONFile(userCreateFile)
		if err != nil {
			return err
		}
		resp, err := c.Post(context.Background(), "/api/scim/v2/Users", body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

var userUpdateCmd = &cobra.Command{
	Use:   "update <user-id>",
	Short: "Patch a user (SCIM patch operations)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		body, err := readJSONFile(userPatchFile)
		if err != nil {
			return err
		}
		resp, err := c.Patch(context.Background(), "/api/scim/v2/Users/"+url.PathEscape(args[0]), body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

var userDeleteCmd = &cobra.Command{
	Use:   "delete <user-id>",
	Short: "Delete a user (OneTrust says that this is not available at this time)",
	Long: `Delete a user (DELETE /api/scim/v2/Users/{id}).

The OneTrust reference says of this endpoint: "The Delete User feature is not
available at this time". To deactivate a user instead, set active to false with
'otx user update'.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		if err := c.Delete(context.Background(), "/api/scim/v2/Users/"+url.PathEscape(args[0])); err != nil {
			return err
		}
		return printJSONValue(map[string]any{"deleted": true, "id": args[0]})
	},
}

// -------- group --------

var userGroupCmd = &cobra.Command{
	Use:   "group",
	Short: "SCIM groups",
}

var userGroupListCmd = &cobra.Command{
	Use:   "list",
	Short: "List groups",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		params := paramsWith("filter", groupListFilter)
		limit := resolvedLimit()
		items, rest, err := c.PaginateSCIM(context.Background(), "/api/scim/v2/Groups", params, scimPaginateOpts(limit))
		if err != nil {
			return err
		}
		return printList("user.group.list", items, rest)
	},
}

var userGroupGetCmd = &cobra.Command{
	Use:   "get <group-id>",
	Short: "Get a group by ID",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		body, err := c.Get(context.Background(), "/api/scim/v2/Groups/"+url.PathEscape(args[0]), nil)
		if err != nil {
			return err
		}
		return printJSONValue(body)
	},
}

var userGroupAddCmd = &cobra.Command{
	Use:   "add-user <group-id>",
	Short: "Add one or more users to a group (--user-ids, comma-separated)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		if groupAddUserIDs == "" {
			return validationErr("--user-ids is required")
		}
		ids := splitCSV(groupAddUserIDs)
		body := memberPatch("add", ids)
		resp, err := c.Patch(context.Background(), "/api/scim/v2/Groups/"+url.PathEscape(args[0]), body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

var userGroupRemoveCmd = &cobra.Command{
	Use:   "remove-user <group-id>",
	Short: "Remove one or more users from a group",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		if groupAddUserIDs == "" {
			return validationErr("--user-ids is required")
		}
		ids := splitCSV(groupAddUserIDs)
		body := memberPatch("remove", ids)
		resp, err := c.Patch(context.Background(), "/api/scim/v2/Groups/"+url.PathEscape(args[0]), body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

// -------- schema --------

var userSchemaCmd = &cobra.Command{
	Use:   "schema",
	Short: "SCIM schema discovery (/api/scim/v3/Schemas, /ResourceTypes)",
}

var userSchemaListCmd = &cobra.Command{
	Use:   "list",
	Short: "List supported SCIM schemas",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		body, err := c.Get(context.Background(), "/api/scim/v3/Schemas", nil)
		if err != nil {
			return err
		}
		return printJSONValue(body)
	},
}

var userSchemaGetCmd = &cobra.Command{
	Use:   "get <schema-urn>",
	Short: "Get a specific schema by its full URN (see 'user schema list')",
	Example: `  otx user schema get urn:ietf:params:scim:schemas:core:2.0:User
  otx user schema get urn:ietf:params:scim:schemas:core:2.0:Group`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		body, err := c.Get(context.Background(), "/api/scim/v3/Schemas/"+url.PathEscape(args[0]), nil)
		if err != nil {
			return err
		}
		return printJSONValue(body)
	},
}

var userResourceTypesCmd = &cobra.Command{
	Use:   "resource-types",
	Short: "List supported SCIM ResourceTypes",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		body, err := c.Get(context.Background(), "/api/scim/v3/ResourceTypes", nil)
		if err != nil {
			return err
		}
		return printJSONValue(body)
	},
}

func init() {
	userListCmd.Flags().StringVar(&userListFilter, "filter", "", "SCIM filter expression (e.g. 'userName eq \"alice\"')")
	userCreateCmd.Flags().StringVar(&userCreateFile, "file", "", "Path to SCIM user JSON (or '-')")
	userUpdateCmd.Flags().StringVar(&userPatchFile, "file", "", "Path to SCIM patch JSON (or '-')")
	userGroupListCmd.Flags().StringVar(&groupListFilter, "filter", "", "SCIM filter expression")
	userGroupAddCmd.Flags().StringVar(&groupAddUserIDs, "user-ids", "", "Comma-separated user IDs to add")
	userGroupRemoveCmd.Flags().StringVar(&groupAddUserIDs, "user-ids", "", "Comma-separated user IDs to remove")

	userGroupCmd.AddCommand(userGroupListCmd, userGroupGetCmd, userGroupAddCmd, userGroupRemoveCmd)
	userSchemaCmd.AddCommand(userSchemaListCmd, userSchemaGetCmd, userResourceTypesCmd)
	userCmd.AddCommand(userListCmd, userGetCmd, userCreateCmd, userUpdateCmd, userDeleteCmd, userGroupCmd, userSchemaCmd)
	rootCmd.AddCommand(userCmd)
}

// memberPatch builds the body that adds users to a group or removes them, as
// OneTrust documents it. It differs from the SCIM standard: the schema is the
// one of a group, and the users are in "members" instead of "value".
func memberPatch(op string, ids []string) map[string]any {
	members := make([]map[string]any, len(ids))
	for i, id := range ids {
		members[i] = map[string]any{"value": id, "type": "User"}
	}
	return map[string]any{
		"schemas":    []string{"urn:ietf:params:scim:schemas:core:2.0:Group"},
		"Operations": []map[string]any{{"op": op, "path": "members", "members": members}},
	}
}

func splitCSV(s string) []string {
	out := []string{}
	cur := ""
	for _, r := range s {
		if r == ',' {
			if cur != "" {
				out = append(out, cur)
				cur = ""
			}
			continue
		}
		if r == ' ' && cur == "" {
			continue
		}
		cur += string(r)
	}
	if cur != "" {
		out = append(out, cur)
	}
	return out
}
