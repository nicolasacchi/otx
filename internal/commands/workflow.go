package commands

import (
	"context"
	"net/http"
	"net/url"

	"github.com/nicolasacchi/otx/internal/client"
	"github.com/spf13/cobra"
	"github.com/tidwall/gjson"
)

var workflowCmd = &cobra.Command{
	Use:   "workflow",
	Short: "Workflow definitions, tasks, and approvals (cross-product automation)",
}

// -------- workflow definitions --------

var wfDefCmd = &cobra.Command{
	Use:   "workflow",
	Short: "Workflow definitions",
}

var wfDefListCmd = &cobra.Command{
	Use:   "list",
	Short: "List workflow definitions",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		limit := resolvedLimit()
		items, rest, err := c.PaginatePage(context.Background(), "/api/workflow/v1/workflows", nil, clientPageOpts{Size: 50, MaxItems: limit})
		if err != nil {
			return err
		}
		return printList("workflow.workflow.list", items, rest)
	},
}

var wfDefGetCmd = &cobra.Command{
	Use:   "get <workflow-id>",
	Short: "Get a workflow definition by ID",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		body, err := c.Get(context.Background(), "/api/workflow/v1/workflows/"+url.PathEscape(args[0]), nil)
		if err != nil {
			return err
		}
		return printJSONValue(body)
	},
}

var wfCreateFile string

var wfDefCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a workflow definition",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		body, err := readJSONFile(wfCreateFile)
		if err != nil {
			return err
		}
		resp, err := c.Post(context.Background(), "/api/workflow/v1/workflows", body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

var wfDefExportCmd = &cobra.Command{
	Use:   "export <workflow-name>",
	Short: "Export an integration workflow, by name, as JSON",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return getDetails("/api/integrationmanager/v2/workflows/export", paramsWith("workflowName", args[0]))
	},
}

var wfImportFile, wfImportName string

var wfDefImportCmd = &cobra.Command{
	Use:   "import",
	Short: "Import an integration workflow from a JSON file",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		if wfImportFile == "" {
			return validationErr("--file is required (path or '-' for stdin)")
		}
		body, contentType, err := buildMultipart(wfImportFile, nil)
		if err != nil {
			return err
		}
		path := "/api/integrationmanager/v2/workflows/import"
		if wfImportName != "" {
			path += "?" + paramsWith("name", wfImportName).Encode()
		}
		resp, err := c.Raw(context.Background(), http.MethodPost, path, contentType, body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

// -------- task --------

var wfTaskCmd = &cobra.Command{
	Use:   "task",
	Short: "Workflow tasks",
}

var (
	taskCreateFile string
	taskAssignee   string
)

var wfTaskListCmd = &cobra.Command{
	Use:   "list",
	Short: "List tasks",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		params := paramsWith("assigneeId", taskAssignee)
		limit := resolvedLimit()
		items, rest, err := c.PaginatePage(context.Background(), "/api/workflow/v1/tasks", params, clientPageOpts{Size: 50, MaxItems: limit})
		if err != nil {
			return err
		}
		return printList("workflow.task.list", items, rest)
	},
}

var wfTaskCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a task of an issue (body: parentEntityId, taskName, orgGroupId, taskTypeNameKey, ...)",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		body, err := readJSONFile(taskCreateFile)
		if err != nil {
			return err
		}
		resp, err := c.Post(context.Background(), "/api/task-management/v1/tasks", body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

var wfTaskCompleteCmd = &cobra.Command{
	Use:   "complete <task-id>",
	Short: "Close a task of an issue",
	Long: `Close a task of an issue (PUT /api/task-management/v1/tasks/{id}). OneTrust
replaces the task and serves only the tasks of issues, so otx reads the task
first and sends its fields back with the status Closed.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		path, params := "/api/task-management/v1/tasks/"+url.PathEscape(args[0]), paramsWith("taskTypeNameKey", "Issue")
		task, err := c.Get(context.Background(), path, params)
		if err != nil {
			return err
		}
		body := map[string]any{"status": "Closed"}
		for _, field := range []string{"taskName", "description", "assigneeId", "deadline", "priority", "isRequired", "sourceType", "sourceId"} {
			if v := gjson.GetBytes(task, field); v.Exists() && v.Type != gjson.Null {
				body[field] = v.Value()
			}
		}
		if body["taskName"] == nil {
			return &client.APIError{Kind: "unexpected_response", Detail: "the task has no taskName, which OneTrust needs to close it; nothing was changed"}
		}
		collaborators := []map[string]any{}
		for _, who := range gjson.GetBytes(task, "taskAssignmentInformations").Array() {
			if who.Get("isCollaborator").Bool() {
				collaborators = append(collaborators, map[string]any{
					"collaboratorId": who.Get("assigneeId").String(),
					"type":           who.Get("type").String(),
				})
			}
		}
		if len(collaborators) > 0 {
			body["collaborators"] = collaborators
		}
		resp, err := c.Put(context.Background(), path+"?"+params.Encode(), body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

// -------- approval --------

var wfApprovalCmd = &cobra.Command{
	Use:   "approval",
	Short: "Approval requests",
}

var wfApprovalListCmd = &cobra.Command{
	Use:   "list",
	Short: "List pending approvals",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		body, err := c.Get(context.Background(), "/api/workflow/v1/approvals", nil)
		if err != nil {
			return err
		}
		return printItems("workflow.approval.list", body)
	},
}

var wfApprovalApproveCmd = &cobra.Command{
	Use:   "approve <approval-id>",
	Short: "Approve a pending request",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		resp, err := c.Post(context.Background(),
			"/api/workflow/v1/approvals/"+url.PathEscape(args[0])+"/approve", nil)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

var wfApprovalRejectCmd = &cobra.Command{
	Use:   "reject <approval-id>",
	Short: "Reject a pending request",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		resp, err := c.Post(context.Background(),
			"/api/workflow/v1/approvals/"+url.PathEscape(args[0])+"/reject", nil)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

func init() {
	wfDefCreateCmd.Flags().StringVar(&wfCreateFile, "file", "", "Path to JSON body (or '-')")
	wfDefImportCmd.Flags().StringVar(&wfImportFile, "file", "", "Path to JSON definition (or '-')")
	wfDefImportCmd.Flags().StringVar(&wfImportName, "name", "", "Name of the imported workflow (default: the one in the file)")
	wfTaskCreateCmd.Flags().StringVar(&taskCreateFile, "file", "", "Path to JSON body (or '-')")
	wfTaskListCmd.Flags().StringVar(&taskAssignee, "assignee", "", "Filter by assignee ID")

	wfDefCmd.AddCommand(wfDefListCmd, wfDefGetCmd, wfDefCreateCmd, wfDefExportCmd, wfDefImportCmd)
	wfTaskCmd.AddCommand(wfTaskListCmd, wfTaskCreateCmd, wfTaskCompleteCmd)
	wfApprovalCmd.AddCommand(wfApprovalListCmd, wfApprovalApproveCmd, wfApprovalRejectCmd)
	workflowCmd.AddCommand(wfDefCmd, wfTaskCmd, wfApprovalCmd)
	rootCmd.AddCommand(workflowCmd)
}
