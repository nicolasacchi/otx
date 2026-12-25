package commands

import (
	"errors"

	"github.com/nicolasacchi/otx/internal/client"
	"github.com/spf13/cobra"
)

const undocumentedNote = `The endpoint of this command is not in the public OneTrust API reference
(developer.onetrust.com, checked in December 2026), so it can be missing. If the
tenant has no such route, the command fails with kind not_publicly_documented
(exit 6).`

// markUndocumented says in the help of the commands that OneTrust does not
// document their endpoint, and in their error when the tenant does not have it.
func markUndocumented(instead string, cmds ...*cobra.Command) {
	for _, c := range cmds {
		if c.Long == "" {
			c.Long = c.Short + "."
		}
		c.Long += "\n\n" + undocumentedNote
		if instead != "" {
			c.Long += "\n\n" + instead
		}
		run := c.RunE
		c.RunE = func(cmd *cobra.Command, args []string) error {
			err := run(cmd, args)
			var apiErr *client.APIError
			if !errors.As(err, &apiErr) || !apiErr.NoRoute() {
				return err
			}
			hint := "the route is missing or its module is not active; OneTrust does not document this endpoint, so another ID or scope does not help"
			if instead != "" {
				hint += ". " + instead
			}
			return &client.APIError{
				Status: apiErr.Status,
				Kind:   "not_publicly_documented",
				Detail: apiErr.Detail,
				Hint:   hint,
			}
		}
	}
}

func init() {
	markUndocumented("Client credentials and API keys are managed in the OneTrust UI, under Global Settings.",
		credClientListCmd, credClientCreateCmd, credClientDeleteCmd,
		credAPIKeyListCmd, credAPIKeyCreateCmd, credAPIKeyDeleteCmd)
	markUndocumented("OAuth scopes belong to client credentials, not to roles: set them in the OneTrust UI.",
		scopeGrantCmd, scopeRevokeCmd)
	markUndocumented("Webhook triggers are managed in the Integrations menu of the OneTrust UI.",
		webhookListCmd, webhookGetCmd, webhookSubscribeCmd, webhookDeleteCmd, webhookEventListCmd, webhookEventReplayCmd)
	markUndocumented("Only 'export' and 'import' of a workflow are documented.",
		wfDefListCmd, wfDefGetCmd, wfDefCreateCmd)
	markUndocumented("", wfTaskListCmd, wfApprovalListCmd, wfApprovalApproveCmd, wfApprovalRejectCmd,
		dmRopaGenerateCmd, dmRopaExportCmd, tprmQQRACmd, auditWPCreateCmd, policyTemplateListCmd)
	markUndocumented("OneTrust documents an Issues Management API, but does not say that audit findings are issues.",
		auditFindingListCmd, auditFindingGetCmd, auditFindingCreateCmd, auditFindingUpdateCmd)
	markUndocumented("OneTrust documents how to create a new version of a policy, not how to change its fields.",
		policyUpdateCmd)
	markUndocumented("", discScanResultsCmd, discClassifyResultsCmd)
	markUndocumented("OneTrust documents classify-data only on the customer's own worker node, which otx does not call.",
		discClassifySubmitCmd)
	markUndocumented("", esgMetricGetCmd, esgFrameworkListCmd, esgReportGenerateCmd, esgReportExportCmd)
	markUndocumented("Ethics cases and the hotline are managed in the OneTrust UI.",
		ethicsCaseListCmd, ethicsCaseGetCmd, ethicsCaseUpdateCmd, ethicsHotlineGetCmd)
	markUndocumented("Disclosures are managed in the OneTrust UI.",
		coiDisclosureSubmitCmd, coiDisclosureListCmd, coiDisclosureGetCmd, coiApprovalListCmd, coiApprovalApproveCmd)
}
