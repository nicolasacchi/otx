package commands

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"time"

	"github.com/nicolasacchi/otx/internal/async"
	"github.com/spf13/cobra"
	"github.com/tidwall/gjson"
)

var dsarCmd = &cobra.Command{
	Use:   "dsar",
	Short: "Data Subject Access Requests (right-to-access / right-to-erasure)",
}

// -------- request --------

var dsarReqCmd = &cobra.Command{
	Use:   "request",
	Short: "DSAR request lifecycle",
}

var (
	dsarListStatus   string
	dsarListType     string
	dsarListAll      bool
	dsarCreateFile   string
	dsarCancelReason string
	dsarCancelStage  string
	dsarTemplate     string
	dsarLanguage     string
	dsarStageValue   string
	dsarFieldsFile   string
)

var dsarReqListCmd = &cobra.Command{
	Use:   "list",
	Short: "List DSAR requests",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		params := paramsWith("status", dsarListStatus)
		limit := resolvedLimit()
		opts := clientPageOpts{Size: 50, MaxItems: limit}
		if dsarListAll {
			opts.MaxItems = 0
		}
		if dsarListType != "" {
			opts.Keep = func(row json.RawMessage) bool {
				for _, t := range gjson.GetBytes(row, "requestTypes").Array() {
					if strings.EqualFold(t.String(), dsarListType) {
						return true
					}
				}
				return false
			}
		}
		items, rest, err := c.PaginatePage(context.Background(), dsarPath+"/"+url.PathEscape(dsarLanguage), params, opts)
		if err != nil {
			return err
		}
		return printList("dsar.request.list", items, rest)
	},
}

var dsarReqGetCmd = &cobra.Command{
	Use:   "get <request-id>",
	Short: "Get a DSAR request by ID",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		body, err := c.Get(context.Background(), dsarRequestPath(args[0], "language"), nil)
		if err != nil {
			return err
		}
		return printJSONValue(body)
	},
}

var dsarReqCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a DSAR request for a web form (--template)",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		if dsarTemplate == "" {
			return validationErr("--template is required: the UUID of the web form template")
		}
		body, err := readJSONFile(dsarCreateFile)
		if err != nil {
			return err
		}
		resp, err := c.Post(context.Background(), dsarPath+"/"+url.PathEscape(dsarTemplate), body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

var dsarReqCancelCmd = &cobra.Command{
	Use:   "cancel <request-id>",
	Short: "Cancel a DSAR request (moves it to the stage of --stage)",
	Long: `Cancel a DSAR request: move it to the CANCELLED stage, or to the one of --stage.

CANCELLED is not a default stage of OneTrust (NEW, VERIFYING_IDENTITY,
IN_PROGRESS, REJECTED, COMPLETE), so it works only when your workflow has it. The
closest default is --stage REJECTED, the only stage for which OneTrust says that
it records the comment of --reason.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		body := map[string]any{"nextStage": dsarCancelStage}
		if dsarCancelReason != "" {
			body["comments"] = dsarCancelReason
		}
		return moveRequest(args[0], body)
	},
}

// moveRequest moves a request to the stage named in body.
func moveRequest(id string, body map[string]any) error {
	c, err := getWriteClient()
	if err != nil {
		return err
	}
	resp, err := c.Put(context.Background(), dsarRequestPath(id, "movestages"), body)
	if err != nil {
		return err
	}
	return printJSONValue(resp)
}

const dsarPath = "/api/datasubject/v2/requestqueues"

// dsarRequestPath returns the path of an action on a request. OneTrust puts the
// language of the request data at the end.
func dsarRequestPath(id, action string) string {
	return dsarPath + "/" + url.PathEscape(id) + "/" + action + "/" + url.PathEscape(dsarLanguage)
}

var dsarReqFieldsCmd = &cobra.Command{
	Use:   "custom-fields <request-id>",
	Short: "Update custom fields on a request",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		body, err := readJSONFile(dsarFieldsFile)
		if err != nil {
			return err
		}
		resp, err := c.Put(context.Background(), dsarRequestPath(args[0], "customfields"), body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

// -------- stage --------

var dsarStageCmd = &cobra.Command{
	Use:   "stage",
	Short: "Advance / update DSAR request stages",
}

var dsarStageUpdateCmd = &cobra.Command{
	Use:   "update <request-id>",
	Short: "Update the request stage (NEW/VERIFYING_IDENTITY/IN_PROGRESS/REJECTED/COMPLETE)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if dsarStageValue == "" {
			return validationErr("--stage is required (NEW/VERIFYING_IDENTITY/IN_PROGRESS/REJECTED/COMPLETE, or a stage of your workflow)")
		}
		return moveRequest(args[0], map[string]any{"nextStage": dsarStageValue})
	},
}

// -------- subtask --------

var dsarSubtaskCmd = &cobra.Command{
	Use:   "subtask",
	Short: "DSAR subtasks (per-system fulfilment steps)",
}

var dsarSubtaskListCmd = &cobra.Command{
	Use:   "list <request-id>",
	Short: "List subtasks for a request",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return listPages("dsar.subtask.list", dsarPath+"/"+url.PathEscape(args[0])+"/subtasks", nil)
	},
}

var dsarSubtaskCompleteCmd = &cobra.Command{
	Use:   "complete [request-id] <subtask-id>",
	Short: "Mark a subtask as completed (the request id is accepted but not used)",
	Args:  cobra.RangeArgs(1, 2),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		resp, err := c.Put(context.Background(),
			"/api/datasubject/v2/subtasks/"+url.PathEscape(args[len(args)-1])+"/status",
			map[string]any{"status": "COMPLETED"})
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

// -------- poll --------

var (
	dsarPollInterval time.Duration
	dsarPollTimeout  time.Duration
)

var dsarPollCmd = &cobra.Command{
	Use:   "poll <request-id>",
	Short: "Wait for a DSAR request to reach a terminal stage",
	Long: `Wait for a DSAR request to reach a terminal stage, and print it. The exit code
is 0 only when the request was completed; it is 1 when it was rejected,
cancelled or failed.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		body, err := async.Wait(context.Background(), c,
			dsarRequestPath(args[0], "language"),
			async.Options{
				Interval:       dsarPollInterval,
				Timeout:        dsarPollTimeout,
				TerminalStates: []string{"COMPLETE", "COMPLETED", "REJECTED", "CANCELLED", "CANCELED", "FAILED"},
			})
		if err != nil {
			return printFailedJob(body, err)
		}
		return printJSONValue(body)
	},
}

func init() {
	dsarReqListCmd.Flags().StringVar(&dsarListStatus, "status", "", "Filter by stage (e.g. NEW, IN_PROGRESS)")
	dsarReqListCmd.Flags().StringVar(&dsarListType, "type", "", "Only this request type, by name (otx filters the answer)")
	dsarReqListCmd.Flags().BoolVar(&dsarListAll, "all", false, "Fetch all pages")
	dsarReqCreateCmd.Flags().StringVar(&dsarCreateFile, "file", "", "Path to JSON request body (or '-' for stdin)")
	dsarReqCancelCmd.Flags().StringVar(&dsarCancelReason, "reason", "", "Comment, which OneTrust records only for the stage REJECTED")
	dsarReqCancelCmd.Flags().StringVar(&dsarCancelStage, "stage", "CANCELLED", "Stage to move the request to")
	dsarReqCreateCmd.Flags().StringVar(&dsarTemplate, "template", "", "UUID of the web form template (required)")
	dsarCmd.PersistentFlags().StringVar(&dsarLanguage, "language", "en-us", "Language of the request data")
	dsarReqFieldsCmd.Flags().StringVar(&dsarFieldsFile, "file", "", "Path to JSON custom-fields body (or '-' for stdin)")
	dsarStageUpdateCmd.Flags().StringVar(&dsarStageValue, "stage", "", "Target stage (required)")
	dsarPollCmd.Flags().DurationVar(&dsarPollInterval, "interval", 5*time.Second, "Poll cadence")
	dsarPollCmd.Flags().DurationVar(&dsarPollTimeout, "timeout", 10*time.Minute, "Hard timeout")

	dsarReqCmd.AddCommand(dsarReqListCmd, dsarReqGetCmd, dsarReqCreateCmd, dsarReqCancelCmd, dsarReqFieldsCmd)
	dsarStageCmd.AddCommand(dsarStageUpdateCmd)
	dsarSubtaskCmd.AddCommand(dsarSubtaskListCmd, dsarSubtaskCompleteCmd)
	dsarCmd.AddCommand(dsarReqCmd, dsarStageCmd, dsarSubtaskCmd, dsarPollCmd)
	rootCmd.AddCommand(dsarCmd)
}
