package commands

import (
	"context"
	"encoding/json"
	"net/url"

	"github.com/nicolasacchi/otx/internal/client"
	"github.com/spf13/cobra"
	"github.com/tidwall/gjson"
)

var orgCmd = &cobra.Command{
	Use:   "org",
	Short: "Organizations (multi-tenant hierarchy, data segregation)",
}

const orgPath = "/api/access/v1/external/organizations"

var (
	orgCreateFile   string
	orgDeleteTarget string
)

var orgListCmd = &cobra.Command{
	Use:   "list",
	Short: "List organizations",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		body, err := c.Get(context.Background(), orgPath, nil)
		if err != nil {
			return err
		}
		if !isJSONMode() { // the answer is a tree, a table needs rows
			rows := []json.RawMessage{}
			walkOrgs(gjson.ParseBytes(body), func(org gjson.Result) bool {
				rows = append(rows, json.RawMessage(org.Raw))
				return true
			})
			return printList("org.list", rows, client.Rest{})
		}
		return printItems("org.list", body)
	},
}

var orgGetCmd = &cobra.Command{
	Use:   "get <org-id>",
	Short: "Get an organization by organizationId or externalId (read from the organization tree)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		body, err := c.Get(context.Background(), orgPath, nil)
		if err != nil {
			return err
		}
		var found json.RawMessage
		walkOrgs(gjson.ParseBytes(body), func(org gjson.Result) bool {
			if org.Get("organizationId").String() == args[0] || org.Get("externalId").String() == args[0] {
				found = json.RawMessage(org.Raw)
			}
			return found == nil
		})
		if found == nil {
			return &client.APIError{
				Kind:   "not_found",
				Detail: "no organization has this organizationId or externalId",
				Hint:   "see 'otx org list'",
			}
		}
		return printJSONValue(found)
	},
}

// walkOrgs calls visit for every organization of the tree (or list of trees),
// parents first, until visit returns false.
func walkOrgs(node gjson.Result, visit func(gjson.Result) bool) bool {
	if node.IsArray() {
		for _, org := range node.Array() {
			if !walkOrgs(org, visit) {
				return false
			}
		}
		return true
	}
	if !node.IsObject() { // an organization without children
		return true
	}
	return visit(node) && walkOrgs(node.Get("children"), visit)
}

var orgCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create an organization",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		body, err := readJSONFile(orgCreateFile)
		if err != nil {
			return err
		}
		resp, err := c.Post(context.Background(), orgPath, body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

var orgDeleteCmd = &cobra.Command{
	Use:   "delete <external-id>",
	Short: "Delete an organization and move its objects to another one (--target)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		if orgDeleteTarget == "" {
			return validationErr("--target is required: the external id of the organization that receives the objects of the deleted one")
		}
		path := orgPath + "/" + url.PathEscape(args[0]) + "?" + paramsWith("targetExternalId", orgDeleteTarget).Encode()
		if err := c.Delete(context.Background(), path); err != nil {
			return err
		}
		return printJSONValue(map[string]any{"deleted": true, "id": args[0]})
	},
}

func init() {
	orgCreateCmd.Flags().StringVar(&orgCreateFile, "file", "", "Path to JSON body (or '-')")
	orgDeleteCmd.Flags().StringVar(&orgDeleteTarget, "target", "", "External id of the organization that receives the objects (required)")
	orgCmd.AddCommand(orgListCmd, orgGetCmd, orgCreateCmd, orgDeleteCmd)
	rootCmd.AddCommand(orgCmd)
}
