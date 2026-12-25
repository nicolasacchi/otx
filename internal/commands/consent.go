package commands

import (
	"context"
	"encoding/json"
	"net/url"
	"os"
	"time"

	"github.com/nicolasacchi/otx/internal/client"
	"github.com/spf13/cobra"
)

var consentCmd = &cobra.Command{
	Use:   "consent",
	Short: "Cookie consent / CMP — receipts, purposes, collection points, data subjects",
}

// -------- receipt --------

var consentReceiptCmd = &cobra.Command{
	Use:   "receipt",
	Short: "Consent receipts (the audit trail of every consent capture)",
}

var (
	receiptListQuery string
	receiptListID    string
)

var consentReceiptListCmd = &cobra.Command{
	Use:   "list",
	Short: "List consent receipts, newest first (POST /api/consent/v2/receipts)",
	Long: `List consent receipts, newest first.

OneTrust keeps the last 90 days here (use 'otx export bulk' for older ones) and
accepts at most 24 hours per request, so otx reads a longer --from/--to range
day by day. The range is matched against the consent creation date.`,
	RunE: runE(func() error {
		if receiptListQuery != "" {
			return validationErr("--query is not a filter of the OneTrust receipts API; use --data-subject-id, or --jq on the output")
		}
		from, to, err := timeRange()
		if err != nil {
			return err
		}
		if receiptListID != "" && (!from.IsZero() || !to.IsZero()) {
			return validationErr("--data-subject-id cannot be used with --from/--to: OneTrust ignores every other filter when it searches by data subject")
		}
		c, _, err := getClient()
		if err != nil {
			return err
		}
		items, rest, err := readReceipts(context.Background(), c, receiptListID, from, to, resolvedLimit())
		if err != nil {
			return err
		}
		return printList("consent.receipt.list", items, rest)
	}),
}

var consentReceiptGetCmd = &cobra.Command{
	Use:   "get <identifier>",
	Short: "List the receipts of one data subject (as 'receipt list --data-subject-id')",
	Long: `List the receipts of one data subject, newest first (POST
/api/consent/v2/receipts). <identifier> is the identifier of the data subject,
for example an e-mail address, not a UUID.`,
	Args: cobra.ExactArgs(1),
	// RunE wired in init().
}

var receiptCreateFile string

var consentReceiptCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a consent receipt (POST /request/v1/consentreceipts/identified)",
	RunE: runE(func() error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		body, err := readJSONFile(receiptCreateFile)
		if err != nil {
			return err
		}
		resp, err := c.Post(context.Background(), "/request/v1/consentreceipts/identified", body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	}),
}

var receiptBulkFile string

var consentReceiptBulkCmd = &cobra.Command{
	Use:   "bulk",
	Short: "Bulk-import consent receipts (POST /request/v1/consentreceipts/bulk)",
	RunE: runE(func() error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		body, err := readJSONFile(receiptBulkFile)
		if err != nil {
			return err
		}
		resp, err := c.Post(context.Background(), "/request/v1/consentreceipts/bulk", body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	}),
}

// -------- group --------

var consentGroupCmd = &cobra.Command{
	Use:   "group",
	Short: "Consent groups / categories",
}

var consentGroupListCmd = &cobra.Command{
	Use:   "list",
	Short: "List consent groups",
	RunE: runE(func() error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		return listConsentGroups(c)
	}),
}

// listConsentGroups prints the consent groups of the tenant. The response is a
// page of {consentGroupId, name, externalName}.
func listConsentGroups(c *client.Client) error {
	items, rest, err := c.PaginatePage(context.Background(), "/api/consent/v2/consent-groups", nil, paginateOpts(resolvedLimit()))
	if err != nil {
		return err
	}
	return printList("consent.group.list", items, rest)
}

var consentGroupGetCmd = &cobra.Command{
	Use:   "get <group-id>",
	Short: "Get a consent group by ID",
	Args:  cobra.ExactArgs(1),
	// RunE wired in init() so it can access args.
}

var consentGroupSettingsCmd = &cobra.Command{
	Use:   "settings",
	Short: "Get consent group priority settings",
	RunE: runE(func() error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		body, err := c.Get(context.Background(), "/api/consent/v2/consent-groups/settings", nil)
		if err != nil {
			return err
		}
		return printJSONValue(body)
	}),
}

// -------- purpose --------

var consentPurposeCmd = &cobra.Command{
	Use:   "purpose",
	Short: "Consent purposes",
}

var consentPurposeListCmd = &cobra.Command{
	Use:   "list",
	Short: "List purposes, each with its versions (GET /api/consentmanager/v2/purposes)",
	RunE: runE(func() error {
		return listPages("consent.purpose.list", "/api/consentmanager/v2/purposes", nil)
	}),
}

var consentPurposeGetCmd = &cobra.Command{
	Use:   "get <purpose-id>",
	Short: "Get a purpose by ID",
	Args:  cobra.ExactArgs(1),
	// RunE wired in init().
}

// -------- collection-point --------

var consentCPCmd = &cobra.Command{
	Use:   "collection-point",
	Short: "Collection points (web forms, mobile, API endpoints capturing consent)",
}

var consentCPListCmd = &cobra.Command{
	Use:   "list",
	Short: "List collection points",
	RunE: runE(func() error {
		return listPages("consent.collection-point.list", "/api/consentmanager/v1/collectionpoints", nil)
	}),
}

// -------- subject --------

var consentSubjectCmd = &cobra.Command{
	Use:   "subject",
	Short: "Data subjects within the consent platform",
}

var consentSubjectListCmd = &cobra.Command{
	Use:   "list",
	Short: "List data subjects (paginated)",
	RunE: runE(func() error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		limit := resolvedLimit()
		items, rest, err := c.PaginatePage(context.Background(), "/api/consentmanager/v2/datasubjects", nil, paginateOpts(limit))
		if err != nil {
			return err
		}
		return printList("consent.subject.list", items, rest)
	}),
}

var consentSubjectGetCmd = &cobra.Command{
	Use:   "get <identifier>",
	Short: "Get a data subject (GET /rest/api/consent/v4/datasubjects/details)",
	Long:  dataSubjectLong,
	Args:  cobra.ExactArgs(1),
	// RunE wired in init().
}

// -------- attachment --------

var consentAttachCmd = &cobra.Command{
	Use:   "attachment",
	Short: "Consent evidence attachments (PDF/JPEG/PNG ≤ 4MB)",
}

const dataSubjectLong = `Get the details and the purposes of a data subject (GET
/rest/api/consent/v4/datasubjects/details). <identifier> is the identifier of the
data subject, for example an e-mail address, not a UUID.`

// getDataSubject prints one data subject. Its identifier travels in a header.
func getDataSubject(identifier string) error {
	c, _, err := getClient()
	if err != nil {
		return err
	}
	body, err := c.WithHeader("identifier", identifier).Get(context.Background(), "/rest/api/consent/v4/datasubjects/details", nil)
	if err != nil {
		return err
	}
	return printJSONValue(body)
}

func init() {
	consentReceiptListCmd.Flags().StringVar(&receiptListQuery, "query", "", "Not supported by the OneTrust API")
	_ = consentReceiptListCmd.Flags().MarkHidden("query")
	addTimeRangeFlags(consentReceiptListCmd)
	consentReceiptListCmd.Flags().StringVar(&receiptListID, "data-subject-id", "", "Filter to a single data subject (its identifier)")
	consentReceiptCreateCmd.Flags().StringVar(&receiptCreateFile, "file", "", "Path to JSON request body (or '-' for stdin)")
	consentReceiptBulkCmd.Flags().StringVar(&receiptBulkFile, "file", "", "Path to JSON request body (or '-' for stdin)")

	// Wire the get-by-id handlers properly (the runE wrapper above doesn't get
	// access to args; we override Run on these specific commands).
	consentReceiptGetCmd.RunE = func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		items, rest, err := readReceipts(context.Background(), c, args[0], time.Time{}, time.Time{}, resolvedLimit())
		if err != nil {
			return err
		}
		return printList("consent.receipt.list", items, rest)
	}
	consentGroupGetCmd.RunE = func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		body, err := c.Get(context.Background(), "/api/consent/v2/consent-groups/"+url.PathEscape(args[0]), nil)
		if err != nil {
			return err
		}
		return printJSONValue(body)
	}
	consentPurposeGetCmd.RunE = func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		body, err := c.Get(context.Background(), "/api/consentmanager/v2/purposes/"+url.PathEscape(args[0]), nil)
		if err != nil {
			return err
		}
		return printJSONValue(body)
	}
	consentSubjectGetCmd.RunE = func(cmd *cobra.Command, args []string) error {
		return getDataSubject(args[0])
	}

	consentReceiptCmd.AddCommand(consentReceiptListCmd, consentReceiptGetCmd, consentReceiptCreateCmd, consentReceiptBulkCmd)
	consentGroupCmd.AddCommand(consentGroupListCmd, consentGroupGetCmd, consentGroupSettingsCmd)
	consentPurposeCmd.AddCommand(consentPurposeListCmd, consentPurposeGetCmd)
	consentCPCmd.AddCommand(consentCPListCmd)
	consentSubjectCmd.AddCommand(consentSubjectListCmd, consentSubjectGetCmd)
	consentCmd.AddCommand(consentReceiptCmd, consentGroupCmd, consentPurposeCmd, consentCPCmd, consentSubjectCmd, consentAttachCmd)
	rootCmd.AddCommand(consentCmd)
}

// readJSONFile reads a JSON request body from disk or stdin ("-").
func readJSONFile(path string) (any, error) {
	if path == "" {
		return nil, &client.APIError{Kind: "validation", Detail: "--file is required (path or '-' for stdin)"}
	}
	var raw []byte
	var err error
	if path == "-" {
		raw, err = readAll(os.Stdin)
	} else {
		raw, err = os.ReadFile(path)
	}
	if err != nil {
		return nil, err
	}
	var body any
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, &client.APIError{Kind: "validation", Detail: "invalid JSON: " + err.Error()}
	}
	return body, nil
}

func paginateOpts(limit int) clientPageOpts {
	return clientPageOpts{Size: 50, MaxItems: limit}
}

// clientPageOpts mirrors client.PageOptions but kept here as a lightweight
// alias so command files don't need a direct dependency on the client package
// for option construction.
type clientPageOpts = client.PageOptions

// clientSCIMOpts is the matching alias for SCIM 2.0 pagination.
type clientSCIMOpts = client.SCIMOptions

func readAll(r interface{ Read(p []byte) (int, error) }) ([]byte, error) {
	buf := make([]byte, 0, 4096)
	tmp := make([]byte, 4096)
	for {
		n, err := r.Read(tmp)
		if n > 0 {
			buf = append(buf, tmp[:n]...)
		}
		if err != nil {
			if err.Error() == "EOF" {
				return buf, nil
			}
			return buf, err
		}
	}
}
