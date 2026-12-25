package commands

import (
	"context"
	"net/url"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

var policyCmd = &cobra.Command{
	Use:   "policy",
	Short: "Policy & compliance management (policies, privacy notices, templates)",
}

// -------- policy --------

var policyPolicyCmd = &cobra.Command{
	Use:   "policy",
	Short: "Policies",
}

var (
	policyListType   string
	policyCreateFile string
	policyUpdateFile string
)

var policyListCmd = &cobra.Command{
	Use:   "list",
	Short: "List policies, or other documents (--compliance-type)",
	RunE: func(cmd *cobra.Command, args []string) error {
		base, err := policyPath()
		if err != nil {
			return err
		}
		return listPages("policy.policy.list", base+"/list", nil)
	},
}

// policyPath returns the base path of the document type of --compliance-type.
func policyPath() (string, error) {
	kind, err := oneOf("--compliance-type", policyListType, policyTypes...)
	return "/api/enterprise-policy/v1/" + kind, err
}

var policyTypes = []string{"policies", "standards", "procedures", "privacynotices"}

var policyGetCmd = &cobra.Command{
	Use:   "get <policy-id>",
	Short: "Get a policy, or another document (--compliance-type), by ID",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		base, err := policyPath()
		if err != nil {
			return err
		}
		return getDetails(base+"/"+url.PathEscape(args[0])+"/details", nil)
	},
}

var policyCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a policy, or another document (--compliance-type)",
	RunE: func(cmd *cobra.Command, args []string) error {
		base, err := policyPath()
		if err != nil {
			return err
		}
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		body, err := readJSONFile(policyCreateFile)
		if err != nil {
			return err
		}
		resp, err := c.Post(context.Background(), base+"/create", body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

var policyUpdateCmd = &cobra.Command{
	Use:   "update <policy-id>",
	Short: "Update a policy",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		body, err := readJSONFile(policyUpdateFile)
		if err != nil {
			return err
		}
		resp, err := c.Put(context.Background(), "/api/policy/v2/policies/"+url.PathEscape(args[0]), body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

// -------- notice --------

var policyNoticeCmd = &cobra.Command{
	Use:   "notice",
	Short: "Privacy notices",
}

var policyNoticeListCmd = &cobra.Command{
	Use:   "list",
	Short: "List privacy notices (paged)",
	RunE: func(cmd *cobra.Command, args []string) error {
		return listPages("policy.notice.list", noticesPath, nil)
	},
}

const noticesPath = "/api/privacynotice/v2/privacynotices"

var policyNoticeDate string

var policyNoticeGetCmd = &cobra.Command{
	Use:   "get <notice-id>",
	Short: "Get the published version of a privacy notice, now or at a time (--date)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		date := policyNoticeDate
		if date == "" {
			date = time.Now().UTC().Format("2006-01-02T15:04:05")
		}
		return getDetails(noticesPath+"/"+url.PathEscape(args[0]), paramsWith("date", date))
	},
}

// -------- template --------

var policyTemplateCmd = &cobra.Command{
	Use:   "template",
	Short: "Policy templates (50+ compliance frameworks)",
}

var policyTemplateListCmd = &cobra.Command{
	Use:   "list",
	Short: "List policy templates",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		body, err := c.Get(context.Background(), "/api/policy/v2/templates", nil)
		if err != nil {
			return err
		}
		return printItems("policy.template.list", body)
	},
}

func init() {
	for _, cmd := range []*cobra.Command{policyListCmd, policyGetCmd, policyCreateCmd} {
		cmd.Flags().StringVar(&policyListType, "compliance-type", "policies", "Document type: "+strings.Join(policyTypes, ", "))
	}
	policyNoticeGetCmd.Flags().StringVar(&policyNoticeDate, "date", "", "Version that was published last before this time (YYYY-MM-DDTHH:MM:SS, UTC; default: now)")
	policyCreateCmd.Flags().StringVar(&policyCreateFile, "file", "", "Path to JSON body")
	policyUpdateCmd.Flags().StringVar(&policyUpdateFile, "file", "", "Path to JSON body")

	policyPolicyCmd.AddCommand(policyListCmd, policyGetCmd, policyCreateCmd, policyUpdateCmd)
	policyNoticeCmd.AddCommand(policyNoticeListCmd, policyNoticeGetCmd)
	policyTemplateCmd.AddCommand(policyTemplateListCmd)
	policyCmd.AddCommand(policyPolicyCmd, policyNoticeCmd, policyTemplateCmd)
	rootCmd.AddCommand(policyCmd)
}
