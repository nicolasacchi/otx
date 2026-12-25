package commands

import (
	"context"
	"net/url"

	"github.com/spf13/cobra"
)

var auditCmd = &cobra.Command{
	Use:   "audit",
	Short: "Internal audit — workpapers, findings, audit plans",
}

// -------- workpaper --------

var auditWPCmd = &cobra.Command{
	Use:   "workpaper",
	Short: "Audit workpapers",
}

var (
	wpListFile   string
	wpCreateFile string
)

var auditWPListCmd = &cobra.Command{
	Use:   "list",
	Short: "List workpapers (POST /api/audit-management/v1/audit-workpapers/pages)",
	RunE: func(cmd *cobra.Command, args []string) error {
		filter := map[string]any{}
		if wpListFile != "" {
			var err error
			if filter, err = readJSONObject(wpListFile); err != nil {
				return err
			}
		}
		return queryPages("audit.workpaper.list", workpapersPath+"/pages", filter)
	},
}

const workpapersPath = "/api/audit-management/v1/audit-workpapers"

var auditWPGetCmd = &cobra.Command{
	Use:   "get <workpaper-id>",
	Short: "Get the control details and the results of a workpaper",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		control, err := c.Get(context.Background(), workpapersPath+"/"+url.PathEscape(args[0])+"/control-details", nil)
		if err != nil {
			return err
		}
		results, err := c.Get(context.Background(), workpapersPath+"/"+url.PathEscape(args[0])+"/attribute-details", nil)
		if err != nil {
			return err
		}
		return printJSONValue(map[string]any{"controlDetails": control, "attributeDetails": results})
	},
}

var auditWPCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a workpaper",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		body, err := readJSONFile(wpCreateFile)
		if err != nil {
			return err
		}
		resp, err := c.Post(context.Background(), "/api/audit/v2/workpapers", body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

// -------- finding --------

var auditFindingCmd = &cobra.Command{
	Use:   "finding",
	Short: "Audit findings",
}

var (
	findingCreateFile string
	findingUpdateFile string
)

var auditFindingListCmd = &cobra.Command{
	Use:   "list",
	Short: "List findings",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		limit := resolvedLimit()
		items, rest, err := c.PaginatePage(context.Background(), "/api/audit/v2/findings", nil, clientPageOpts{Size: 50, MaxItems: limit})
		if err != nil {
			return err
		}
		return printList("audit.finding.list", items, rest)
	},
}

var auditFindingGetCmd = &cobra.Command{
	Use:   "get <finding-id>",
	Short: "Get a finding",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		body, err := c.Get(context.Background(), "/api/audit/v2/findings/"+url.PathEscape(args[0]), nil)
		if err != nil {
			return err
		}
		return printJSONValue(body)
	},
}

var auditFindingCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a finding",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		body, err := readJSONFile(findingCreateFile)
		if err != nil {
			return err
		}
		resp, err := c.Post(context.Background(), "/api/audit/v2/findings", body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

var auditFindingUpdateCmd = &cobra.Command{
	Use:   "update <finding-id>",
	Short: "Update a finding",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		body, err := readJSONFile(findingUpdateFile)
		if err != nil {
			return err
		}
		resp, err := c.Patch(context.Background(), "/api/audit/v2/findings/"+url.PathEscape(args[0]), body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

// -------- plan --------

var auditPlanCmd = &cobra.Command{
	Use:   "plan",
	Short: "Audits",
}

var auditPlanListCmd = &cobra.Command{
	Use:   "list",
	Short: "List audits (POST /api/audit-management/v1/audits/pages)",
	RunE: func(cmd *cobra.Command, args []string) error {
		return queryPages("audit.plan.list", "/api/audit-management/v1/audits/pages", map[string]any{})
	},
}

var auditPlanGetCmd = &cobra.Command{
	Use:   "get <plan-id>",
	Short: "Get an audit",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return getDetails("/api/audit-management/v1/audits/"+url.PathEscape(args[0]), nil)
	},
}

func init() {
	auditWPListCmd.Flags().StringVar(&wpListFile, "file", "", "Optional JSON filter body: {\"filters\": [...], \"fullText\": \"...\"}")
	auditWPCreateCmd.Flags().StringVar(&wpCreateFile, "file", "", "Path to JSON body")
	auditFindingCreateCmd.Flags().StringVar(&findingCreateFile, "file", "", "Path to JSON body")
	auditFindingUpdateCmd.Flags().StringVar(&findingUpdateFile, "file", "", "Path to JSON body")

	auditWPCmd.AddCommand(auditWPListCmd, auditWPGetCmd, auditWPCreateCmd)
	auditFindingCmd.AddCommand(auditFindingListCmd, auditFindingGetCmd, auditFindingCreateCmd, auditFindingUpdateCmd)
	auditPlanCmd.AddCommand(auditPlanListCmd, auditPlanGetCmd)
	auditCmd.AddCommand(auditWPCmd, auditFindingCmd, auditPlanCmd)
	rootCmd.AddCommand(auditCmd)
}
