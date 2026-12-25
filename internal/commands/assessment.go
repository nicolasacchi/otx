package commands

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/nicolasacchi/otx/internal/client"
	"github.com/spf13/cobra"
	"github.com/tidwall/gjson"
)

var assessmentCmd = &cobra.Command{
	Use:   "assessment",
	Short: "Assessment lifecycle (PIA/DPIA/TIA/TPRM questionnaires/etc — workflow Draft→Under Review→Completed)",
}

var (
	assessLaunchFile   string
	assessListApprover string
	assessListRespond  string
	assessListTemplate string
	assessListStage    string
	assessLinkFile     string
	assessRiskFile     string
	assessLinkTo       string
	assessLinkRefType  string
	assessAttachPath   string

	assessAttachSection  string
	assessAttachQuestion string
)

const assessmentsPath = "/api/assessment/v2/assessments"

var assessListCmd = &cobra.Command{
	Use:   "list",
	Short: "List assessments (filter by stage or template)",
	RunE: func(cmd *cobra.Command, args []string) error {
		if assessListApprover != "" || assessListRespond != "" {
			return validationErr("--approver and --respondent are not available: OneTrust documents no parameter for them, and could answer with every assessment")
		}
		params, err := assessmentStage(assessListStage)
		if err != nil {
			return err
		}
		c, _, err := getClient()
		if err != nil {
			return err
		}
		opts := paginateOpts(resolvedLimit())
		if assessListTemplate != "" {
			ids := splitCSV(assessListTemplate)
			opts.Keep = func(row json.RawMessage) bool {
				return slices.Contains(ids, gjson.GetBytes(row, "templateId").String()) ||
					slices.Contains(ids, gjson.GetBytes(row, "templateRootVersionId").String())
			}
		}
		items, rest, err := c.PaginatePage(context.Background(), assessmentsPath, params, opts)
		if err != nil {
			return err
		}
		return printList("assessment.list", items, rest)
	},
}

// assessmentStage turns --stage into the filter of the assessment list.
func assessmentStage(stage string) (url.Values, error) {
	params := url.Values{}
	for _, s := range splitCSV(stage) {
		status, err := oneOf("--stage", strings.ReplaceAll(s, " ", "_"), "NOT_STARTED", "IN_PROGRESS", "UNDER_REVIEW", "COMPLETED")
		if err != nil {
			return nil, err
		}
		params.Add("assessmentStatuses", status)
	}
	return params, nil
}

// getAssessment prints an assessment with its sections, questions and responses.
func getAssessment(id string) error {
	return getDetails(assessmentsPath+"/"+url.PathEscape(id)+"/export", nil)
}

var assessCompletion struct{ result, comment string }

// completeAssessment closes the review of a submitted assessment.
func completeAssessment(id string) error {
	c, err := getWriteClient()
	if err != nil {
		return err
	}
	body := map[string]any{}
	if assessCompletion.result != "" {
		body["resultId"] = assessCompletion.result
	}
	if assessCompletion.comment != "" {
		body["closureComment"] = assessCompletion.comment
	}
	resp, err := c.Post(context.Background(), "/api/assessment/v1/assessments/"+url.PathEscape(id)+"/review", body)
	if err != nil {
		return err
	}
	return printJSONValue(resp)
}

func addCompletionFlags(cmd *cobra.Command) {
	cmd.Flags().StringVar(&assessCompletion.result, "result", "", "Result id (see 'otx assessment result list')")
	cmd.Flags().StringVar(&assessCompletion.comment, "comment", "", "Closure comment")
}

var assessGetCmd = &cobra.Command{
	Use:   "get <assessment-id>",
	Short: "Get an assessment by ID, with its questions and responses (as 'export')",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return getAssessment(args[0])
	},
}

var assessLaunchCmd = &cobra.Command{
	Use:   "launch",
	Short: "Launch an assessment (POST /api/assessment/v2/assessments)",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		body, err := readJSONFile(assessLaunchFile)
		if err != nil {
			return err
		}
		resp, err := c.Post(context.Background(), assessmentsPath, body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

var assessExportCmd = &cobra.Command{
	Use:   "export <assessment-id>",
	Short: "Export an assessment (returns the response body verbatim)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return getAssessment(args[0])
	},
}

// -------- workflow --------

var assessWorkflowCmd = &cobra.Command{
	Use:   "workflow",
	Short: "Assessment workflow stage transitions",
}

var assessWFGetCmd = &cobra.Command{
	Use:   "get <assessment-id>",
	Short: "Get workflow stages for an assessment",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		body, err := c.Get(context.Background(), assessmentsPath+"/"+url.PathEscape(args[0])+"/workflows", nil)
		if err != nil {
			return err
		}
		return printJSONValue(body)
	},
}

var assessSubmitCmd = &cobra.Command{
	Use:   "submit <assessment-id>",
	Short: "Submit assessment for review (Draft → Under Review)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		resp, err := c.Post(context.Background(), assessmentsPath+"/"+url.PathEscape(args[0])+"/submit", nil)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

var assessCompleteCmd = &cobra.Command{
	Use:   "complete <assessment-id>",
	Short: "Complete review (Under Review → Completed)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return completeAssessment(args[0])
	},
}

// -------- result options --------

var assessResultCmd = &cobra.Command{
	Use:   "result",
	Short: "Assessment result options",
}

var assessResultListCmd = &cobra.Command{
	Use:   "list",
	Short: "List the result options that can complete an assessment",
	Long: `List the result options that can complete an assessment (GET
/api/assessment/v2/assessments/assessment-results). They are the same for every
assessment, so an assessment id is accepted but not used. The result of one
assessment is in 'otx assessment get'.`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		body, err := c.Get(context.Background(), assessmentsPath+"/assessment-results", nil)
		if err != nil {
			return err
		}
		return printItems("assessment.result.list", body)
	},
}

// -------- linked-assessments --------

var assessLinkCmd = &cobra.Command{
	Use:   "link",
	Short: "Link / list linked assessments",
}

var assessLinkListCmd = &cobra.Command{
	Use:   "list <record-id>",
	Short: "List the assessments linked to a record (--reference-type)",
	Long: `List the assessments linked to a record: an inventory item (vendor, asset, ...),
an engagement, an incident, a control implementation or a custom object (GET
/api/assessment/v2/assessments/reference-objects/{id}/assessments). OneTrust
documents no list of the assessments linked to another assessment.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		if assessLinkRefType == "" {
			return validationErr("--reference-type is required (%s): the id is the one of a record, not of an assessment", strings.Join(assessRefTypes, ", "))
		}
		refType, err := oneOf("--reference-type", assessLinkRefType, assessRefTypes...)
		if err != nil {
			return err
		}
		return listLinkedAssessments(args[0], refType)
	},
}

var assessRefTypes = []string{"INVENTORY", "CONTROL_IMPLEMENTATION", "ENGAGEMENT", "INCIDENT", "CUSTOM_ENTITY", "DYNAMIC"}

func listLinkedAssessments(recordID, refType string) error {
	return listPages("assessment.link.list", assessmentsPath+"/reference-objects/"+url.PathEscape(recordID)+"/assessments",
		paramsWith("referenceType", refType))
}

var assessLinkAddCmd = &cobra.Command{
	Use:   "add <assessment-id>",
	Short: "Link an assessment to others (--to)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		body := map[string]any{}
		if assessLinkFile != "" {
			if body, err = readJSONObject(assessLinkFile); err != nil {
				return err
			}
		}
		if assessLinkTo != "" {
			body["toIds"] = splitCSV(assessLinkTo)
		}
		if body["toIds"] == nil {
			return validationErr("--to is required, or a --file with toIds")
		}
		body["fromId"] = args[0]
		resp, err := c.Post(context.Background(), assessmentsPath+"/assessment-links", body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

// -------- risk on assessment --------

var assessRiskCmd = &cobra.Command{
	Use:   "risk",
	Short: "Risks attached to an assessment",
}

var assessRiskListCmd = &cobra.Command{
	Use:   "list <assessment-id>",
	Short: "List the risks of an assessment (needs a RISK scope)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return queryPages("risk.list", "/api/risk/v2/risks/ASSESSMENT/"+url.PathEscape(args[0])+"/risks", map[string]any{})
	},
}

var assessRiskCreateCmd = &cobra.Command{
	Use:   "create <assessment-id>",
	Short: "Create a risk on this assessment",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		body, err := readJSONFile(assessRiskFile)
		if err != nil {
			return err
		}
		resp, err := c.Post(context.Background(), assessmentsPath+"/"+url.PathEscape(args[0])+"/risks", body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

// -------- attachment --------

var assessAttachCmd = &cobra.Command{
	Use:   "attachment",
	Short: "Attach a file (PDF/etc) to an assessment",
}

var assessAttachUploadCmd = &cobra.Command{
	Use:   "upload <assessment-id>",
	Short: "Attach a file (max 64MB) to a question (--section, --question)",
	Long: `Attach a file to a question of an assessment. OneTrust documents attachments
only for questions; the section and question ids are in 'otx assessment get'.

It takes two writes: the file goes to the document service (POST
/api/document/v2/attachments), and its id to the question (POST .../sections/{id}/
questions/{id}/attachments/manage). --dry-run previews the first one, because the
second needs the id that the first returns.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		if assessAttachPath == "" || assessAttachSection == "" || assessAttachQuestion == "" {
			return validationErr("--file, --section and --question are required")
		}
		uploaded, err := uploadAttachment(c, assessAttachPath, args[0], attachTypeQuestion)
		if err != nil {
			return err
		}
		id := gjson.GetBytes(uploaded, "Id").String()
		if id == "" {
			return &client.APIError{Kind: "unexpected_response", Detail: "the upload returned no Id, so the file was not attached to the question"}
		}
		resp, err := c.Post(context.Background(),
			assessmentsPath+"/"+url.PathEscape(args[0])+"/sections/"+url.PathEscape(assessAttachSection)+
				"/questions/"+url.PathEscape(assessAttachQuestion)+"/attachments/manage",
			map[string]any{"assessmentAttachmentCreateRequests": []map[string]any{
				{"attachmentId": id, "fileName": filepath.Base(assessAttachPath)},
			}})
		if err != nil {
			fmt.Fprintf(os.Stderr, "note: the file was uploaded (attachment %s) but not attached to the question\n", id)
			return err
		}
		return printJSONValue(resp)
	},
}

func init() {
	assessListCmd.Flags().StringVar(&assessListApprover, "approver", "", "Not supported by the OneTrust API")
	assessListCmd.Flags().StringVar(&assessListRespond, "respondent", "", "Not supported by the OneTrust API")
	assessListCmd.Flags().StringVar(&assessListTemplate, "template", "", "Only these template ids, comma-separated (otx filters the answer)")
	assessListCmd.Flags().StringVar(&assessListStage, "stage", "", "Filter by stage: NOT_STARTED, IN_PROGRESS, UNDER_REVIEW, COMPLETED (comma-separated)")
	_ = assessListCmd.Flags().MarkHidden("approver")
	_ = assessListCmd.Flags().MarkHidden("respondent")
	assessLaunchCmd.Flags().StringVar(&assessLaunchFile, "file", "", "Path to JSON launch body (or '-')")
	assessLinkAddCmd.Flags().StringVar(&assessLinkFile, "file", "", "Path to a JSON body with toIds (or '-'), instead of --to")
	assessLinkAddCmd.Flags().StringVar(&assessLinkTo, "to", "", "Ids of the assessments to link to, comma-separated")
	assessLinkListCmd.Flags().StringVar(&assessLinkRefType, "reference-type", "", "Type of the record: "+strings.Join(assessRefTypes, ", "))
	assessRiskCreateCmd.Flags().StringVar(&assessRiskFile, "file", "", "Path to JSON risk body (or '-')")
	assessAttachUploadCmd.Flags().StringVar(&assessAttachPath, "file", "", "Path to file to upload")
	assessAttachUploadCmd.Flags().StringVar(&assessAttachSection, "section", "", "Section id (required)")
	assessAttachUploadCmd.Flags().StringVar(&assessAttachQuestion, "question", "", "Question id (required)")
	addCompletionFlags(assessCompleteCmd)

	assessWorkflowCmd.AddCommand(assessWFGetCmd, assessSubmitCmd, assessCompleteCmd)
	assessResultCmd.AddCommand(assessResultListCmd)
	assessLinkCmd.AddCommand(assessLinkListCmd, assessLinkAddCmd)
	assessRiskCmd.AddCommand(assessRiskListCmd, assessRiskCreateCmd)
	assessAttachCmd.AddCommand(assessAttachUploadCmd)

	assessmentCmd.AddCommand(
		assessListCmd,
		assessGetCmd,
		assessLaunchCmd,
		assessExportCmd,
		assessWorkflowCmd,
		assessResultCmd,
		assessLinkCmd,
		assessRiskCmd,
		assessAttachCmd,
	)
	rootCmd.AddCommand(assessmentCmd)
}
