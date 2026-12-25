package commands

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"

	"github.com/spf13/cobra"
	"github.com/tidwall/gjson"
)

var incidentCmd = &cobra.Command{
	Use:   "incident",
	Short: "Incident management (breach/privacy/security incident workflow)",
}

var (
	incCreateFile string
	incUpdateFile string
	incListStage  string
	incAdvanceTo  string
)

const incidentSearchPath = "/api/incident/v1/incidents/search"

var incidentsNewestFirst = url.Values{"sort": {"createdDate,desc"}}

var incListCmd = &cobra.Command{
	Use:   "list",
	Short: "List incidents, newest first (POST /api/incident/v1/incidents/search)",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		opts := paginateOpts(resolvedLimit())
		if incListStage != "" {
			opts.Keep = func(row json.RawMessage) bool {
				return strings.EqualFold(gjson.GetBytes(row, "incidentStageName").String(), incListStage)
			}
		}
		items, rest, err := c.PaginateQuery(context.Background(), incidentSearchPath, incidentsNewestFirst, map[string]any{}, opts)
		if err != nil {
			return err
		}
		return printList("incident.list", items, rest)
	},
}

var incGetCmd = &cobra.Command{
	Use:   "get <incident-id>",
	Short: "Get an incident by ID",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		body, err := c.Get(context.Background(), "/api/incident/v1/incidents/"+url.PathEscape(args[0]), nil)
		if err != nil {
			return err
		}
		return printJSONValue(body)
	},
}

var incCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create an incident",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		body, err := readJSONFile(incCreateFile)
		if err != nil {
			return err
		}
		resp, err := c.Post(context.Background(), "/api/incident/v1/incidents", body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

var incUpdateCmd = &cobra.Command{
	Use:   "update <incident-id>",
	Short: "Update an incident (PUT: the body needs name, incidentTypeName and orgGroupId)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		body, err := readJSONFile(incUpdateFile)
		if err != nil {
			return err
		}
		resp, err := c.Put(context.Background(), "/api/incident/v1/incidents/"+url.PathEscape(args[0]), body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

var incAdvanceCmd = &cobra.Command{
	Use:   "workflow-advance <incident-id>",
	Short: "Advance the incident workflow to a new stage (--to)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		if incAdvanceTo == "" {
			return validationErr("--to is required (target stage)")
		}
		resp, err := c.Post(context.Background(),
			"/api/incident/v1/assignments/entities/"+url.PathEscape(args[0])+"/stage",
			map[string]any{"nextStageName": incAdvanceTo})
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

func init() {
	incListCmd.Flags().StringVar(&incListStage, "stage", "", "Only the incidents in this stage, by name (otx filters the answer)")
	incCreateCmd.Flags().StringVar(&incCreateFile, "file", "", "Path to JSON body")
	incUpdateCmd.Flags().StringVar(&incUpdateFile, "file", "", "Path to JSON body")
	incAdvanceCmd.Flags().StringVar(&incAdvanceTo, "to", "", "Name of the target workflow stage")

	incidentCmd.AddCommand(incListCmd, incGetCmd, incCreateCmd, incUpdateCmd, incAdvanceCmd)
	rootCmd.AddCommand(incidentCmd)
}
