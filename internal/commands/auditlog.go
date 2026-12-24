package commands

import (
	"context"

	"github.com/spf13/cobra"
)

var auditlogCmd = &cobra.Command{
	Use:   "auditlog",
	Short: "Login history + activity / change logs",
}

var (
	auditUser   string
	auditAction string
)

var auditLoginCmd = &cobra.Command{
	Use:   "login-history",
	Short: "Login history (GET /api/access/v1/login-history)",
	Long: `Login history. Without --from and --to OneTrust returns the last 7 days, or the
last 365 days with --user. It refuses a range older than 365 days.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		from, to, err := timeRange()
		if err != nil {
			return err
		}
		c, _, err := getClient()
		if err != nil {
			return err
		}
		params := paramsWith("userId", auditUser, "startDate", apiTime(from), "endDate", apiTime(to))
		items, rest, err := c.PaginatePage(context.Background(), "/api/access/v1/login-history", params, paginateOpts(resolvedLimit()))
		if err != nil {
			return err
		}
		return printList("auditlog.login-history", items, rest)
	},
}

var auditActivityCmd = &cobra.Command{
	Use:   "activity",
	Short: "Entity change/activity log",
}

var auditActivitySearchCmd = &cobra.Command{
	Use:   "search",
	Short: "Search the activity log",
	RunE: func(cmd *cobra.Command, args []string) error {
		from, to, err := timeRange()
		if err != nil {
			return err
		}
		c, _, err := getClient()
		if err != nil {
			return err
		}
		body := map[string]any{}
		if auditUser != "" {
			body["userId"] = auditUser
		}
		if auditAction != "" {
			body["action"] = auditAction
		}
		if !from.IsZero() {
			body["from"] = apiTime(from)
		}
		if !to.IsZero() {
			body["to"] = apiTime(to)
		}
		resp, err := c.Query(context.Background(), "/api/audit/v1/activity/search", body)
		if err != nil {
			return err
		}
		return printItems("auditlog.activity.search", resp)
	},
}

func init() {
	addTimeRangeFlags(auditLoginCmd, auditActivitySearchCmd)
	auditLoginCmd.Flags().StringVar(&auditUser, "user", "", "Filter by user ID")
	auditActivitySearchCmd.Flags().StringVar(&auditUser, "user", "", "Filter by user ID")
	auditActivitySearchCmd.Flags().StringVar(&auditAction, "action", "", "Filter by action verb (e.g. 'modified')")

	auditActivityCmd.AddCommand(auditActivitySearchCmd)
	auditlogCmd.AddCommand(auditLoginCmd, auditActivityCmd)
	rootCmd.AddCommand(auditlogCmd)
}
