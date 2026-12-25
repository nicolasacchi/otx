package commands

import (
	"context"
	"encoding/json"
	"net/url"
	"strconv"

	"github.com/nicolasacchi/otx/internal/client"
	"github.com/spf13/cobra"
	"github.com/tidwall/gjson"
)

var ucpmCmd = &cobra.Command{
	Use:   "ucpm",
	Short: "Universal Consent & Preference Management (preference center, marketing/email consents)",
}

// -------- preference --------

var ucpmPrefCmd = &cobra.Command{
	Use:   "preference",
	Short: "Data-subject preference get/update",
}

const dataSubjectProfiles = "/rest/api/consent/v4/datasubjects/ds-profiles"

var ucpmPrefGetCmd = &cobra.Command{
	Use:   "get <identifier>",
	Short: "Get the purposes and preferences of a data subject",
	Long: `Get the purposes that a data subject interacted with, each with its status and
preferences (GET /rest/api/consent/v4/datasubjects/ds-profiles). <identifier> is
the identifier of the data subject, for example an e-mail address, not a UUID.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		items, rest, err := readProfiles(c.WithHeader("identifier", args[0]), resolvedLimit())
		if err != nil {
			return err
		}
		return printList("ucpm.preference.get", items, rest)
	},
}

// readProfiles returns up to limit purposes (0 = all) of the data subject that c
// names in its header. The next page follows a token when the API gives one.
func readProfiles(c *client.Client, limit int) ([]json.RawMessage, client.Rest, error) {
	items := []json.RawMessage{}
	token := ""
	for page := 0; ; {
		params := paramsWith("page", strconv.Itoa(page), "size", "50")
		body, err := c.Get(context.Background(), dataSubjectProfiles, params)
		if err != nil {
			return nil, client.Rest{}, err
		}
		rows := gjson.ParseBytes(flattenItems(body)).Array()
		for _, row := range rows {
			if limit > 0 && len(items) == limit {
				return items, client.Rest{More: true}, nil
			}
			items = append(items, json.RawMessage(row.Raw))
		}
		switch next := gjson.GetBytes(body, "requestContinuation").String(); {
		case next != "" && next != token:
			token = next
			c = c.WithHeader("requestContinuation", next)
		case client.HasNextPage(body) && len(rows) > 0 && next == "":
			page++
		default:
			return items, client.Rest{More: client.HasNextPage(body), Ended: true}, nil
		}
	}
}

var (
	ucpmPrefUpdateFile   string
	ucpmPrefUpdateCenter string
	ucpmIdentifier       string
)

var ucpmPrefUpdateCmd = &cobra.Command{
	Use:   "update",
	Short: "Update the preferences of a data subject in a preference center",
	Long: `Update the preferences of a data subject in a preference center (PUT
/api/consentmanager/v1/preferencecenters/{id}/datasubjects/preferences). The keys
of the body are in Pascal case: {"Purposes": [{"Id": "<purpose uuid>", "Topics":
[...], "CustomPreferences": [...]}], "DsDataElements": {...}, "Language": "en"}.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		if ucpmPrefUpdateCenter == "" || ucpmIdentifier == "" {
			return validationErr("--preference-center and --data-subject-id are required")
		}
		body, err := readJSONFile(ucpmPrefUpdateFile)
		if err != nil {
			return err
		}
		resp, err := c.WithHeader("identifier", ucpmIdentifier).Put(context.Background(),
			"/api/consentmanager/v1/preferencecenters/"+url.PathEscape(ucpmPrefUpdateCenter)+"/datasubjects/preferences", body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

// -------- subject --------

var ucpmSubjectCmd = &cobra.Command{
	Use:   "subject",
	Short: "UCPM data subjects",
}

var ucpmSubjectGetCmd = &cobra.Command{
	Use:   "get <identifier>",
	Short: "Get a data subject (as 'otx consent subject get')",
	Long:  dataSubjectLong,
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return getDataSubject(args[0])
	},
}

var ucpmSubjectCreateFile string

var ucpmSubjectCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create or update a data subject (--data-subject-id)",
	Long: `Create a data subject, or update its data elements (POST
/api/consentmanager/v1/datasubjects/dataelements). The identifier is not in the
body: {"dataElements": [{"name": "...", "value": "..."}], "language": "en"}.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		if ucpmIdentifier == "" {
			return validationErr("--data-subject-id is required")
		}
		body, err := readJSONFile(ucpmSubjectCreateFile)
		if err != nil {
			return err
		}
		resp, err := c.WithHeader("dataSubjectIdentifier", ucpmIdentifier).Post(context.Background(),
			"/api/consentmanager/v1/datasubjects/dataelements", body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

var ucpmSubjectListCmd = &cobra.Command{
	Use:   "list",
	Short: "List UCPM data subjects (paginated)",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		limit := resolvedLimit()
		items, rest, err := c.PaginatePage(context.Background(), "/api/consentmanager/v2/datasubjects", nil, paginateOpts(limit))
		if err != nil {
			return err
		}
		return printList("ucpm.subject.list", items, rest)
	},
}

// -------- consent-group (UCPM-specific alias) --------

var ucpmGroupCmd = &cobra.Command{
	Use:   "consent-group",
	Short: "UCPM consent groups (same API as 'otx consent group')",
}

var ucpmGroupListCmd = &cobra.Command{
	Use:   "list",
	Short: "List consent groups",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		return listConsentGroups(c)
	},
}

func init() {
	ucpmPrefUpdateCmd.Flags().StringVar(&ucpmPrefUpdateFile, "file", "", "Path to JSON request body (or '-' for stdin)")
	ucpmPrefUpdateCmd.Flags().StringVar(&ucpmPrefUpdateCenter, "preference-center", "", "Preference center UUID (required)")
	for _, cmd := range []*cobra.Command{ucpmPrefUpdateCmd, ucpmSubjectCreateCmd} {
		cmd.Flags().StringVar(&ucpmIdentifier, "data-subject-id", "", "Identifier of the data subject, e.g. an e-mail address (required)")
	}
	ucpmSubjectCreateCmd.Flags().StringVar(&ucpmSubjectCreateFile, "file", "", "Path to JSON request body (or '-' for stdin)")

	ucpmPrefCmd.AddCommand(ucpmPrefGetCmd, ucpmPrefUpdateCmd)
	ucpmSubjectCmd.AddCommand(ucpmSubjectGetCmd, ucpmSubjectCreateCmd, ucpmSubjectListCmd)
	ucpmGroupCmd.AddCommand(ucpmGroupListCmd)
	ucpmCmd.AddCommand(ucpmPrefCmd, ucpmSubjectCmd, ucpmGroupCmd)
	rootCmd.AddCommand(ucpmCmd)
}
