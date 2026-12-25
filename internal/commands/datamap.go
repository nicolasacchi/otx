package commands

import (
	"context"
	"net/url"
	"strings"

	"github.com/spf13/cobra"
)

var datamapCmd = &cobra.Command{
	Use:   "datamap",
	Short: "Data mapping / RoPA / inventory (vendors, assets, processing activities, entities)",
}

// -------- inventory --------

var dmInvCmd = &cobra.Command{
	Use:   "inventory",
	Short: "Inventory CRUD across all types (--type)",
}

var (
	invType       string
	invCreateFile string
	invUpdateFile string
)

// inventorySchema returns the documented inventory type that --type names.
func inventorySchema() (string, error) {
	if invType == "" {
		return "", validationErr("--type is required: %s", strings.Join(inventorySchemas, ", "))
	}
	if plural, ok := map[string]string{
		"vendor": "vendors", "asset": "assets", "entity": "entities",
		"processing-activity": "processing-activities", "processingactivity": "processing-activities",
	}[strings.ToLower(invType)]; ok {
		return plural, nil
	}
	return oneOf("--type", invType, inventorySchemas...)
}

var inventorySchemas = []string{"vendors", "assets", "processing-activities", "entities"}

var dmInvListCmd = &cobra.Command{
	Use:   "list",
	Short: "List inventory items of a given type",
	RunE: func(cmd *cobra.Command, args []string) error {
		schema, err := inventorySchema()
		if err != nil {
			return err
		}
		c, _, err := getClient()
		if err != nil {
			return err
		}
		limit := resolvedLimit()
		items, rest, err := c.PaginatePage(context.Background(), "/api/inventory/v2/inventories/"+schema, nil, clientPageOpts{Size: 50, MaxItems: limit})
		if err != nil {
			return err
		}
		return printList("datamap.inventory.list", items, rest)
	},
}

var dmInvGetCmd = &cobra.Command{
	Use:   "get <inventory-id>",
	Short: "Get an inventory item",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		schema, err := inventorySchema()
		if err != nil {
			return err
		}
		c, _, err := getClient()
		if err != nil {
			return err
		}
		body, err := c.Get(context.Background(), "/api/inventory/v2/inventories/"+schema+"/"+url.PathEscape(args[0]), nil)
		if err != nil {
			return err
		}
		return printJSONValue(body)
	},
}

var dmInvCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create an inventory item (POST)",
	RunE: func(cmd *cobra.Command, args []string) error {
		schema, err := inventorySchema()
		if err != nil {
			return err
		}
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		body, err := readJSONFile(invCreateFile)
		if err != nil {
			return err
		}
		resp, err := c.Post(context.Background(), "/api/inventory/v2/inventories/"+schema, body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

var dmInvUpdateCmd = &cobra.Command{
	Use:   "update <inventory-id>",
	Short: "Update an inventory item (PUT)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		schema, err := inventorySchema()
		if err != nil {
			return err
		}
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		body, err := readJSONFile(invUpdateFile)
		if err != nil {
			return err
		}
		resp, err := c.Put(context.Background(), "/api/inventory/v2/inventories/"+schema+"/"+url.PathEscape(args[0]), body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

var dmInvDeleteCmd = &cobra.Command{
	Use:   "delete <inventory-id>",
	Short: "Delete an inventory item",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		schema, err := inventorySchema()
		if err != nil {
			return err
		}
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		if err := c.Delete(context.Background(), "/api/inventory/v2/inventories/"+schema+"/"+url.PathEscape(args[0])); err != nil {
			return err
		}
		return printJSONValue(map[string]any{"deleted": true, "id": args[0]})
	},
}

var dmInvUpsertCmd = &cobra.Command{
	Use:   "upsert-by-ref",
	Short: "Create an inventory item, or update the one with the same business key (PUT)",
	Long: `Create an inventory item, or update the one with the same business key (PUT
/api/inventory/v2/inventories/{type}/business-key). OneTrust finds the item from
the body, not from an external id: name and organization, plus location for
assets, type for vendors and primaryOperatingLocation for entities.`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) == 1 {
			return validationErr("OneTrust documents no upsert by external id: it matches the name, the organization and the other key fields of --file. Run the command without the id")
		}
		schema, err := inventorySchema()
		if err != nil {
			return err
		}
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		body, err := readJSONFile(invCreateFile)
		if err != nil {
			return err
		}
		resp, err := c.Put(context.Background(), "/api/inventory/v2/inventories/"+schema+"/business-key", body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

// -------- link --------

var dmLinkCmd = &cobra.Command{
	Use:   "link",
	Short: "Inventory relations (link/unlink)",
}

var dmLinkListCmd = &cobra.Command{
	Use:   "list <inventory-id>",
	Short: "List the items of a given type that are linked to an inventory item",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		schema, err := inventorySchema()
		if err != nil {
			return err
		}
		return listPages("datamap.link.list", relationsPath(args[0])+"/"+schema, nil)
	},
}

func relationsPath(inventoryID string) string {
	return "/api/inventory/v2/inventories/" + url.PathEscape(inventoryID) + "/relations"
}

var dmLinkAddFile string

var dmLinkAddCmd = &cobra.Command{
	Use:   "add <inventory-id>",
	Short: "Link an inventory item to others",
	Long: `Link an inventory item to others (POST
/api/inventory/v2/inventories/{id}/relations). The body is an array of the items
to link: [{"id": "<inventory uuid>", "relation": "RelatedLinkType"}].`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		path := relationsPath(args[0])
		if invType != "" {
			schema, err := inventorySchema()
			if err != nil {
				return err
			}
			path += "?" + paramsWith("entityType", schema).Encode()
		}
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		body, err := readJSONFile(dmLinkAddFile)
		if err != nil {
			return err
		}
		if _, ok := body.([]any); !ok {
			body = []any{body}
		}
		resp, err := c.Post(context.Background(), path, body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

var dmLinkRemoveCmd = &cobra.Command{
	Use:   "remove <inventory-id> <link-id>",
	Short: "Remove a link (<link-id> is the inventoryAssociationId of 'link list')",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		if err := c.DeleteWithBody(context.Background(), relationsPath(args[0]),
			[]map[string]string{{"inventoryAssociationId": args[1]}}); err != nil {
			return err
		}
		return printJSONValue(map[string]any{"deleted": true})
	},
}

// -------- ropa --------

var dmRopaCmd = &cobra.Command{
	Use:   "ropa",
	Short: "Record of Processing Activities (RoPA)",
}

var dmRopaGenerateCmd = &cobra.Command{
	Use:   "generate",
	Short: "Trigger a RoPA regeneration",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		resp, err := c.Post(context.Background(), "/api/inventory/v2/ropa/generate", map[string]any{})
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

var dmRopaExportCmd = &cobra.Command{
	Use:   "export",
	Short: "Export the current RoPA",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		body, err := c.Get(context.Background(), "/api/inventory/v2/ropa/export", nil)
		if err != nil {
			return err
		}
		return printJSONValue(body)
	},
}

// -------- classification + category --------

var dmClassCmd = &cobra.Command{
	Use:   "classification",
	Short: "Data classifications",
}

var dmClassFile string

var dmClassListCmd = &cobra.Command{
	Use:   "list",
	Short: "List data classifications",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		body, err := c.Get(context.Background(), "/api/inventory/v2/data-classifications", nil)
		if err != nil {
			return err
		}
		return printItems("datamap.classification.list", body)
	},
}

var dmClassCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a data classification",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		body, err := readJSONFile(dmClassFile)
		if err != nil {
			return err
		}
		resp, err := c.Post(context.Background(), "/api/inventory/v2/data-classifications", body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

var dmCatCmd = &cobra.Command{
	Use:   "category",
	Short: "Data categories",
}

var dmCatCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a data category",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		body, err := readJSONFile(dmClassFile)
		if err != nil {
			return err
		}
		resp, err := c.Post(context.Background(), "/api/inventory/v2/data-categories", body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

// -------- schema --------

var dmSchemaCmd = &cobra.Command{
	Use:   "schema",
	Short: "Inventory schemas + custom attribute management",
}

var dmSchemaGetCmd = &cobra.Command{
	Use:   "get",
	Short: "Get schema for an inventory type (--type)",
	RunE: func(cmd *cobra.Command, args []string) error {
		schema, err := inventorySchema()
		if err != nil {
			return err
		}
		c, _, err := getClient()
		if err != nil {
			return err
		}
		body, err := c.Get(context.Background(), "/api/inventory/v2/schemas/"+schema, nil)
		if err != nil {
			return err
		}
		return printJSONValue(body)
	},
}

var dmSchemaAttrListCmd = &cobra.Command{
	Use:   "attributes-list",
	Short: "List the attributes of the schema (as 'schema get', which is that list)",
	RunE: func(cmd *cobra.Command, args []string) error {
		schema, err := inventorySchema()
		if err != nil {
			return err
		}
		c, _, err := getClient()
		if err != nil {
			return err
		}
		body, err := c.Get(context.Background(), "/api/inventory/v2/schemas/"+schema, nil)
		if err != nil {
			return err
		}
		return printJSONValue(body)
	},
}

var dmSchemaAttrAddFile string

var dmSchemaAttrAddCmd = &cobra.Command{
	Use:   "attribute-add",
	Short: "Add a custom attribute to a schema",
	RunE: func(cmd *cobra.Command, args []string) error {
		schema, err := inventorySchema()
		if err != nil {
			return err
		}
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		body, err := readJSONFile(dmSchemaAttrAddFile)
		if err != nil {
			return err
		}
		resp, err := c.Post(context.Background(), "/api/inventory/v2/schemas/"+schema+"/attributes/", body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

var dmSchemaAttrActFile string

var dmSchemaAttrActivateCmd = &cobra.Command{
	Use:   "attribute-activate",
	Short: "Activate attributes by field name",
	RunE: func(cmd *cobra.Command, args []string) error {
		schema, err := inventorySchema()
		if err != nil {
			return err
		}
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		body, err := readJSONFile(dmSchemaAttrActFile)
		if err != nil {
			return err
		}
		resp, err := c.Put(context.Background(), "/api/inventory/v2/schemas/"+schema+"/attributes/activate", body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

func init() {
	dmInvCmd.PersistentFlags().StringVar(&invType, "type", "", "Inventory type: "+strings.Join(inventorySchemas, ", "))
	dmLinkCmd.PersistentFlags().StringVar(&invType, "type", "", "Type of the linked items: "+strings.Join(inventorySchemas, ", ")+" (list: required; add: sent as entityType; remove: not used)")
	dmSchemaCmd.PersistentFlags().StringVar(&invType, "type", "", "Inventory type: "+strings.Join(inventorySchemas, ", "))
	dmInvCreateCmd.Flags().StringVar(&invCreateFile, "file", "", "Path to JSON body")
	dmInvUpdateCmd.Flags().StringVar(&invUpdateFile, "file", "", "Path to JSON body")
	dmInvUpsertCmd.Flags().StringVar(&invCreateFile, "file", "", "Path to JSON body")
	dmLinkAddCmd.Flags().StringVar(&dmLinkAddFile, "file", "", "Path to JSON body")
	dmClassCreateCmd.Flags().StringVar(&dmClassFile, "file", "", "Path to JSON body")
	dmCatCreateCmd.Flags().StringVar(&dmClassFile, "file", "", "Path to JSON body")
	dmSchemaAttrAddCmd.Flags().StringVar(&dmSchemaAttrAddFile, "file", "", "Path to JSON body")
	dmSchemaAttrActivateCmd.Flags().StringVar(&dmSchemaAttrActFile, "file", "", "Path to JSON body")

	dmInvCmd.AddCommand(dmInvListCmd, dmInvGetCmd, dmInvCreateCmd, dmInvUpdateCmd, dmInvDeleteCmd, dmInvUpsertCmd)
	dmLinkCmd.AddCommand(dmLinkListCmd, dmLinkAddCmd, dmLinkRemoveCmd)
	dmRopaCmd.AddCommand(dmRopaGenerateCmd, dmRopaExportCmd)
	dmClassCmd.AddCommand(dmClassListCmd, dmClassCreateCmd)
	dmCatCmd.AddCommand(dmCatCreateCmd)
	dmSchemaCmd.AddCommand(dmSchemaGetCmd, dmSchemaAttrListCmd, dmSchemaAttrAddCmd, dmSchemaAttrActivateCmd)
	datamapCmd.AddCommand(dmInvCmd, dmLinkCmd, dmRopaCmd, dmClassCmd, dmCatCmd, dmSchemaCmd)
	rootCmd.AddCommand(datamapCmd)
}
