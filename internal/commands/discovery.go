package commands

import (
	"context"
	"encoding/json"
	"net/url"
	"time"

	"github.com/nicolasacchi/otx/internal/async"
	"github.com/nicolasacchi/otx/internal/client"
	"github.com/spf13/cobra"
	"github.com/tidwall/gjson"
)

var discoveryCmd = &cobra.Command{
	Use:   "discovery",
	Short: "Data discovery + classification (scan jobs of the connected data sources)",
}

// -------- scan --------

var discScanCmd = &cobra.Command{
	Use:   "scan",
	Short: "Custom scan jobs",
}

var (
	discScanFile     string
	discScanSource   string
	discScanInterval time.Duration
	discScanTimeout  time.Duration
)

var discScanCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a scan job for a data source (body: dataSourceId, scanProfileId, ...)",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		body, err := readJSONFile(discScanFile)
		if err != nil {
			return err
		}
		resp, err := c.Post(context.Background(), scanJobsPath, body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

var discScanListCmd = &cobra.Command{
	Use:   "list",
	Short: "List scan jobs, of one data source or of all",
	Long: `List scan jobs. OneTrust lists them per data source (GET
/api/discovery-scan-config/v2/scan-job/datasource/{id}): without --data-source otx
reads the data sources first, then the jobs of each one.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if discScanSource != "" {
			return listPages("discovery.scan.list", scanJobsPath+"/datasource/"+url.PathEscape(discScanSource), nil)
		}
		c, _, err := getClient()
		if err != nil {
			return err
		}
		ctx, limit := context.Background(), resolvedLimit()
		sources, _, err := c.PaginatePage(ctx, "/api/discovery-scan-config/v3/system", nil, paginateOpts(0))
		if err != nil {
			return err
		}
		jobs, rest := []json.RawMessage{}, client.Rest{}
		for _, source := range sources {
			opts := paginateOpts(0)
			if limit > 0 {
				// One more than needed tells whether rows are left behind.
				opts.MaxItems = limit - len(jobs) + 1
			}
			rows, _, err := c.PaginatePage(ctx, scanJobsPath+"/datasource/"+url.PathEscape(gjson.GetBytes(source, "id").String()), nil, opts)
			if err != nil {
				return err
			}
			jobs = append(jobs, rows...)
			if limit > 0 && len(jobs) > limit {
				jobs, rest.More = jobs[:limit], true
				break
			}
		}
		return printList("discovery.scan.list", jobs, rest)
	},
}

const scanJobsPath = "/api/discovery-scan-config/v2/scan-job"

var discScanStatusCmd = &cobra.Command{
	Use:   "status <job-id>",
	Short: "Get a scan job's status",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		body, err := c.Get(context.Background(), scanJobsPath+"/"+url.PathEscape(args[0]), nil)
		if err != nil {
			return err
		}
		return printJSONValue(body)
	},
}

var discScanResultsCmd = &cobra.Command{
	Use:   "results <job-id>",
	Short: "Get scan job results",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		body, err := c.Get(context.Background(), "/api/data-discovery/v1/jobs/"+url.PathEscape(args[0])+"/results", nil)
		if err != nil {
			return err
		}
		return printJSONValue(body)
	},
}

// -------- classify --------

var discClassifyCmd = &cobra.Command{
	Use:   "classify",
	Short: "Submit content for classification",
}

var discClassifyFile string

var discClassifySubmitCmd = &cobra.Command{
	Use:   "submit <job-id>",
	Short: "Submit data for classification within a job",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		body, err := readJSONFile(discClassifyFile)
		if err != nil {
			return err
		}
		resp, err := c.Post(context.Background(), "/api/data-discovery/v1/jobs/"+url.PathEscape(args[0])+"/classify-data", body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

var discClassifyResultsCmd = &cobra.Command{
	Use:   "results <job-id>",
	Short: "Get classification results for a job",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		body, err := c.Get(context.Background(), "/api/data-discovery/v1/jobs/"+url.PathEscape(args[0])+"/classify-data/results", nil)
		if err != nil {
			return err
		}
		return printJSONValue(body)
	},
}

// -------- detector --------

var discDetectorCmd = &cobra.Command{
	Use:   "detector",
	Short: "Custom classifiers (formerly detectors)",
}

var discDetectorListCmd = &cobra.Command{
	Use:   "list",
	Short: "List detectors",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		body, err := c.Get(context.Background(), "/api/label-manager/v2/custom-classifiers", nil)
		if err != nil {
			return err
		}
		return printItems("discovery.detector.list", body)
	},
}

var discDetectorFile string

var discDetectorCreateCmd = &cobra.Command{
	Use:   "create",
	Short: "Create a custom detector",
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		body, err := readJSONFile(discDetectorFile)
		if err != nil {
			return err
		}
		resp, err := c.Post(context.Background(), "/api/label-manager/v2/custom-classifiers", body)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

// -------- poll --------

var discPollCmd = &cobra.Command{
	Use:   "poll <job-id>",
	Short: "Wait for a discovery scan job to reach a terminal state",
	Long: `Wait for a discovery scan job to reach a terminal state, and print it. The exit
code is 0 only when the job completed; it is 1 for a failed or cancelled job.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		body, err := async.Wait(context.Background(), c,
			scanJobsPath+"/"+url.PathEscape(args[0]),
			async.Options{
				Interval:       discScanInterval,
				Timeout:        discScanTimeout,
				TerminalStates: []string{"COMPLETED", "FAILED", "ABORTED", "STOPPED_AS_LOAD_ABORTED", "CANCELLED", "CANCELED", "ERROR", "EXPIRED"},
			})
		if err != nil {
			return printFailedJob(body, err)
		}
		return printJSONValue(body)
	},
}

func init() {
	discScanCreateCmd.Flags().StringVar(&discScanFile, "file", "", "Path to JSON scan-job body")
	discScanListCmd.Flags().StringVar(&discScanSource, "data-source", "", "Only the jobs of this data source id (default: all data sources)")
	discClassifySubmitCmd.Flags().StringVar(&discClassifyFile, "file", "", "Path to JSON classify-data body")
	discDetectorCreateCmd.Flags().StringVar(&discDetectorFile, "file", "", "Path to JSON detector body")
	discPollCmd.Flags().DurationVar(&discScanInterval, "interval", 10*time.Second, "Poll cadence")
	discPollCmd.Flags().DurationVar(&discScanTimeout, "timeout", 60*time.Minute, "Hard timeout")

	discScanCmd.AddCommand(discScanCreateCmd, discScanListCmd, discScanStatusCmd, discScanResultsCmd)
	discClassifyCmd.AddCommand(discClassifySubmitCmd, discClassifyResultsCmd)
	discDetectorCmd.AddCommand(discDetectorListCmd, discDetectorCreateCmd)
	discoveryCmd.AddCommand(discScanCmd, discClassifyCmd, discDetectorCmd, discPollCmd)
	rootCmd.AddCommand(discoveryCmd)
}
