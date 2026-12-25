package commands

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"

	"github.com/spf13/cobra"
	"github.com/tidwall/gjson"
)

var auditlogCmd = &cobra.Command{
	Use:   "auditlog",
	Short: "Login history + changes made to a user",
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
	Short: "Changes made to a user",
}

var auditActivitySearchCmd = &cobra.Command{
	Use:   "search",
	Short: "List the changes made to a user's profile (--user)",
	Long: `List the changes made to the profile, the roles and the organizations of one
user (GET /api/audit/v1/users/{userId}/activities). OneTrust documents no search
over all users. --action, --from and --to are applied by otx to the answer.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if auditUser == "" {
			return validationErr("--user is required: OneTrust gives the activity of one user at a time")
		}
		from, to, err := timeRange()
		if err != nil {
			return err
		}
		c, _, err := getClient()
		if err != nil {
			return err
		}
		opts := paginateOpts(resolvedLimit())
		var badDate error
		if auditAction != "" || !from.IsZero() || !to.IsZero() {
			opts.Keep = func(row json.RawMessage) bool {
				what := gjson.GetBytes(row, "event").String() + "\n" + gjson.GetBytes(row, "method").String()
				if !strings.Contains(strings.ToLower(what), strings.ToLower(auditAction)) {
					return false
				}
				if from.IsZero() && to.IsZero() {
					return true
				}
				at, err := rowTime(row, "date")
				if err != nil {
					badDate = err
					return true
				}
				return !at.Before(from) && (to.IsZero() || !at.After(to))
			}
		}
		items, rest, err := c.PaginatePage(context.Background(), "/api/audit/v1/users/"+url.PathEscape(auditUser)+"/activities", nil, opts)
		if err != nil {
			return err
		}
		if badDate != nil {
			return badDate
		}
		return printList("auditlog.activity.search", items, rest)
	},
}

func init() {
	addTimeRangeFlags(auditLoginCmd, auditActivitySearchCmd)
	auditLoginCmd.Flags().StringVar(&auditUser, "user", "", "Filter by user ID")
	auditActivitySearchCmd.Flags().StringVar(&auditUser, "user", "", "User ID (required)")
	auditActivitySearchCmd.Flags().StringVar(&auditAction, "action", "", "Only the changes whose event or method contains this text (e.g. 'edit')")

	auditActivityCmd.AddCommand(auditActivitySearchCmd)
	auditlogCmd.AddCommand(auditLoginCmd, auditActivityCmd)
	rootCmd.AddCommand(auditlogCmd)
}
