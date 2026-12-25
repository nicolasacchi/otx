package commands

import (
	"context"
	"net/url"

	"github.com/spf13/cobra"
	"github.com/tidwall/gjson"
)

var tprmCmd = &cobra.Command{
	Use:   "tprm",
	Short: "Third-Party Risk Management — vendor inventory, assessments, questionnaires, risk scores",
}

// -------- vendor --------

var tprmVendorCmd = &cobra.Command{
	Use:   "vendor",
	Short: "Vendor inventory CRUD (/api/inventory/v2/inventories/vendors)",
}

var (
	vendorCreateFile string
	vendorUpdateFile string
	vendorListAll    bool
)

var tprmVendorListCmd = &cobra.Command{
	Use:   "list",
	Short: "List vendors",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		limit := resolvedLimit()
		opts := clientPageOpts{Size: 50, MaxItems: limit}
		if vendorListAll {
			opts.MaxItems = 0
		}
		items, rest, err := c.PaginatePage(context.Background(), "/api/inventory/v2/inventories/vendors", nil, opts)
		if err != nil {
			return err
		}
		return printList("tprm.vendor.list", items, rest)
	},
}

var tprmVendorGetCmd = &cobra.Command{
	Use:   "get <vendor-id>",
	Short: "Get a vendor by ID",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		body, err := c.Get(context.Background(), "/api/inventory/v2/inventories/vendors/"+url.PathEscape(args[0]), nil)
		if err != nil {
			return err
		}
		return printJSONValue(body)
	},
}

var tprmVendorCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a vendor",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		body, err := readJSONFile(vendorCreateFile)
		if err != nil {
			return err
		}
		resp, err := c.Post(context.Background(), "/api/inventory/v2/inventories/vendors", body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

var tprmVendorUpdateCmd = &cobra.Command{
	Use:   "update <vendor-id>",
	Short: "Update a vendor (PUT)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		body, err := readJSONFile(vendorUpdateFile)
		if err != nil {
			return err
		}
		resp, err := c.Put(context.Background(), "/api/inventory/v2/inventories/vendors/"+url.PathEscape(args[0]), body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

var tprmVendorDeleteCmd = &cobra.Command{
	Use:   "delete <vendor-id>",
	Short: "Delete a vendor",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		if err := c.Delete(context.Background(), "/api/inventory/v2/inventories/vendors/"+url.PathEscape(args[0])); err != nil {
			return err
		}
		return printJSONValue(map[string]any{"deleted": true, "id": args[0]})
	},
}

var tprmVendorLinkChildCmd = &cobra.Command{
	Use:   "link-child <parent-id> <child-vendor-id>",
	Short: "Link a vendor as a child of another vendor",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		resp, err := c.Post(context.Background(),
			"/api/inventory/v2/inventories/"+url.PathEscape(args[0])+"/link-vendors", []string{args[1]})
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

// -------- assessment (TPRM-specific) --------

var tprmAssessCmd = &cobra.Command{
	Use:   "assessment",
	Short: "TPRM assessments (vendor-scoped wrappers over /api/assessment/v2)",
}

var tprmAssessLaunchFile string

var tprmAssessLaunchCmd = &cobra.Command{
	Use:   "launch",
	Short: "Launch a vendor assessment",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		body, err := readJSONFile(tprmAssessLaunchFile)
		if err != nil {
			return err
		}
		resp, err := c.Post(context.Background(), "/api/assessment/v2/assessments", body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

var (
	tprmAssessVendorID string
	tprmAssessStage    string
)

var tprmAssessListCmd = &cobra.Command{
	Use:   "list",
	Short: "List vendor assessments (of one vendor, or by stage)",
	RunE: func(cmd *cobra.Command, args []string) error {
		if tprmAssessVendorID != "" {
			if tprmAssessStage != "" {
				return validationErr("--vendor and --stage cannot be used together: OneTrust gives no stage in the list of one vendor")
			}
			return listLinkedAssessments(tprmAssessVendorID, "INVENTORY")
		}
		params, err := assessmentStage(tprmAssessStage)
		if err != nil {
			return err
		}
		params.Set("templateTypes", "VENDOR")
		return listPages("assessment.list", assessmentsPath, params)
	},
}

var tprmAssessGetCmd = &cobra.Command{
	Use:   "get <assessment-id>",
	Short: "Get a TPRM assessment by ID",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return getAssessment(args[0])
	},
}

var tprmAssessSubmitCmd = &cobra.Command{
	Use:   "submit <assessment-id>",
	Short: "Submit assessment (Draft → Under Review)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		resp, err := c.Post(context.Background(), "/api/assessment/v2/assessments/"+url.PathEscape(args[0])+"/submit", nil)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

var tprmAssessCompleteCmd = &cobra.Command{
	Use:   "complete <assessment-id>",
	Short: "Complete (Under Review → Completed)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return completeAssessment(args[0])
	},
}

// -------- questionnaire --------

var tprmQCmd = &cobra.Command{
	Use:   "questionnaire",
	Short: "Vendor questionnaires (distribution + responses + QRA suggestions)",
}

var tprmQSendFile string

var tprmQSendCmd = &cobra.Command{
	Use:   "send",
	Short: "Send a questionnaire (launches an assessment from a template)",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		body, err := readJSONFile(tprmQSendFile)
		if err != nil {
			return err
		}
		resp, err := c.Post(context.Background(), "/api/assessment/v2/assessments", body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

var tprmQResponsesCmd = &cobra.Command{
	Use:   "responses <assessment-id>",
	Short: "Get an assessment with its questions and responses (as 'otx assessment get')",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return getAssessment(args[0])
	},
}

var tprmQQRAFile string

var tprmQQRACmd = &cobra.Command{
	Use:   "qra-suggest",
	Short: "Request AI Questionnaire Response Automation suggestions",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		body, err := readJSONFile(tprmQQRAFile)
		if err != nil {
			return err
		}
		resp, err := c.Post(context.Background(), "/api/assessment/v2/qra/suggestions", body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

// -------- score --------

var tprmScoreCmd = &cobra.Command{
	Use:   "score",
	Short: "Vendor risk scores",
}

var tprmScoreGetCmd = &cobra.Command{
	Use:   "get <vendor-id>",
	Short: "Get the risk scores and levels of a vendor (from the vendor record)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		body, err := c.Get(context.Background(), "/api/inventory/v2/inventories/vendors/"+url.PathEscape(args[0]), nil)
		if err != nil {
			return err
		}
		vendor, out := gjson.GetBytes(body, "data"), map[string]any{}
		if !vendor.IsObject() {
			vendor = gjson.ParseBytes(body)
		}
		for _, field := range []string{"id", "name", "riskScore", "riskLevel", "inherentRiskScore", "inherentRiskLevel", "targetRiskScore", "targetRiskLevel"} {
			out[field] = vendor.Get(field).Value()
		}
		return printJSONValue(out)
	},
}

func init() {
	tprmVendorListCmd.Flags().BoolVar(&vendorListAll, "all", false, "Fetch all pages")
	tprmVendorCreateCmd.Flags().StringVar(&vendorCreateFile, "file", "", "Path to JSON body (or '-')")
	tprmVendorUpdateCmd.Flags().StringVar(&vendorUpdateFile, "file", "", "Path to JSON body (or '-')")
	tprmAssessLaunchCmd.Flags().StringVar(&tprmAssessLaunchFile, "file", "", "Path to JSON launch body (or '-')")
	tprmAssessListCmd.Flags().StringVar(&tprmAssessVendorID, "vendor", "", "Only the assessments linked to this vendor id")
	tprmAssessListCmd.Flags().StringVar(&tprmAssessStage, "stage", "", "Filter by stage: NOT_STARTED, IN_PROGRESS, UNDER_REVIEW, COMPLETED (not with --vendor)")
	addCompletionFlags(tprmAssessCompleteCmd)
	tprmQSendCmd.Flags().StringVar(&tprmQSendFile, "file", "", "Path to JSON questionnaire body")
	tprmQQRACmd.Flags().StringVar(&tprmQQRAFile, "file", "", "Path to JSON QRA body")

	tprmVendorCmd.AddCommand(tprmVendorListCmd, tprmVendorGetCmd, tprmVendorCreateCmd, tprmVendorUpdateCmd, tprmVendorDeleteCmd, tprmVendorLinkChildCmd)
	tprmAssessCmd.AddCommand(tprmAssessLaunchCmd, tprmAssessListCmd, tprmAssessGetCmd, tprmAssessSubmitCmd, tprmAssessCompleteCmd)
	tprmQCmd.AddCommand(tprmQSendCmd, tprmQResponsesCmd, tprmQQRACmd)
	tprmScoreCmd.AddCommand(tprmScoreGetCmd)
	tprmCmd.AddCommand(tprmVendorCmd, tprmAssessCmd, tprmQCmd, tprmScoreCmd)
	rootCmd.AddCommand(tprmCmd)
}
