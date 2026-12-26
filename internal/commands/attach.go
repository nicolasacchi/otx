package commands

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"

	"github.com/nicolasacchi/otx/internal/client"
	"github.com/spf13/cobra"
	"github.com/tidwall/gjson"
)

var attachCmd = &cobra.Command{
	Use:   "attach",
	Short: "File attachments (upload to /api/document/v2/, download from /api/document/v3/)",
}

var (
	attachUploadPath   string
	attachUploadRef    string
	attachUploadType   int
	attachDownloadOut  string
	attachSubjectZipID string
)

var attachUploadCmd = &cobra.Command{
	Use:   "upload",
	Short: "Upload a file (max 64MB) and link it to a record (--ref, --type)",
	Long: `Upload a file and link it to a record (POST /api/document/v2/attachments). The
answer has the Id of the attachment.

--type is the kind of the record, as OneTrust numbers it: 10 question, 20 logo,
30 DSAR, 50 inventory, 60 assessment question, 70 incident, 80 export control,
90 export engagement, 100 export assessment exchange request, 110 risk, 120
export vendor contract, 130 audit management, 140 WOPI EPM Office files, 150 data governance, 160
template question, 170 glossary, 180 attribute manager export, 190
investigation attachment, 200 custom object document. The Upload File page of
the OneTrust reference has the current list.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := getWriteClient()
		if err != nil {
			return err
		}
		if attachUploadPath == "" {
			return validationErr("--file is required")
		}
		if attachUploadRef == "" {
			return validationErr("--ref is required: the UUID of the record that the file belongs to")
		}
		resp, err := uploadAttachment(c, attachUploadPath, attachUploadRef, attachUploadType)
		if err != nil {
			return err
		}
		return printJSONValue(resp)
	},
}

// attachTypeQuestion is the attachment type of an assessment question.
const attachTypeQuestion = 60

// uploadAttachment sends a file to the document service, linked to the record ref.
func uploadAttachment(c *client.Client, path, ref string, kind int) (json.RawMessage, error) {
	info, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if info.Size() > 64*1024*1024 {
		return nil, validationErr("file exceeds 64MB upload limit")
	}
	body, contentType, err := buildMultipart(path, map[string]any{"attachment": map[string]any{
		"FileName": filepath.Base(path),
		"RefIds":   []string{ref},
		"Type":     kind,
	}})
	if err != nil {
		return nil, err
	}
	return c.Raw(context.Background(), http.MethodPost, "/api/document/v2/attachments", contentType, body)
}

var attachDownloadCmd = &cobra.Command{
	Use:   "download <attachment-id>",
	Short: "Download an attachment to --out (or stdout)",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, _, err := getClient()
		if err != nil {
			return err
		}
		raw, err := c.Get(context.Background(), "/api/document/v3/attachments/"+url.PathEscape(args[0])+"/content", nil)
		if err != nil {
			return err
		}
		// Some OneTrust deployments return the binary inline; others return a
		// presigned downloadUrl. Handle both.
		dl := gjson.GetBytes(raw, "downloadUrl").String()
		if dl != "" {
			return streamToOutput(c, dl, attachDownloadOut)
		}
		// Inline content fallback — bytes returned as-is.
		if attachDownloadOut == "" || attachDownloadOut == "-" {
			_, err := os.Stdout.Write(raw)
			return err
		}
		return os.WriteFile(attachDownloadOut, raw, 0644)
	},
}

var attachSubjectZipCmd = &cobra.Command{
	Use:   "subject-zip [identifier]",
	Short: "Download all consent attachments of a data subject as a zip",
	Long: `Download all consent attachments of a data subject as a zip (GET
/rest/api/preferences/v1/datasubjects/{identifier}/attachments). The identifier is
for example an e-mail address, not a UUID.`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id := attachSubjectZipID
		if len(args) == 1 {
			if id != "" && id != args[0] {
				return validationErr("the argument and --data-subject-id name two different data subjects; give one of them")
			}
			id = args[0]
		}
		if id == "" {
			return validationErr("the identifier of the data subject is required, as the argument or with --data-subject-id")
		}
		c, _, err := getClient()
		if err != nil {
			return err
		}
		raw, err := c.WithHeader("Accept", "application/zip, application/json").Get(context.Background(),
			"/rest/api/preferences/v1/datasubjects/"+url.PathEscape(id)+"/attachments", nil)
		if err != nil {
			return err
		}
		if !bytes.HasPrefix(raw, []byte("PK")) {
			return &client.APIError{Kind: "unexpected_response", Detail: "OneTrust did not answer with a zip file; nothing was written"}
		}
		if attachDownloadOut == "" {
			attachDownloadOut = fmt.Sprintf("subject-%s.zip", url.PathEscape(id))
		}
		return os.WriteFile(attachDownloadOut, raw, 0644)
	},
}

// streamToOutput downloads a presigned URL using a fresh request that bypasses
// the OAuth bearer (presigned URLs carry their own auth).
func streamToOutput(c *client.Client, presigned, outPath string) error {
	if !strings.HasPrefix(presigned, "http") {
		presigned = c.BaseURL() + presigned
	}
	req, err := http.NewRequest(http.MethodGet, presigned, nil)
	if err != nil {
		return client.MaskDownloadError(err)
	}
	resp, err := (&http.Client{Transport: client.Timed(nil)}).Do(req)
	if err != nil {
		return client.MaskDownloadError(err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= 300 {
		return &client.APIError{Status: resp.StatusCode, Kind: "api_error", Detail: "presigned download failed"}
	}
	var w io.Writer = os.Stdout
	if outPath != "" && outPath != "-" {
		f, err := os.Create(outPath)
		if err != nil {
			return err
		}
		defer func() { _ = f.Close() }()
		w = f
	}
	_, err = io.Copy(w, resp.Body)
	return err
}

func init() {
	attachUploadCmd.Flags().StringVar(&attachUploadPath, "file", "", "Path to file to upload")
	attachUploadCmd.Flags().StringVar(&attachUploadRef, "ref", "", "UUID of the record that the file belongs to (required)")
	attachUploadCmd.Flags().IntVar(&attachUploadType, "type", 30, "Kind of the record: 30 DSAR (the default of OneTrust), 50 inventory, 70 incident, ... (see above)")
	attachDownloadCmd.Flags().StringVar(&attachDownloadOut, "out", "", "Output path (default: stdout)")
	attachSubjectZipCmd.Flags().StringVar(&attachDownloadOut, "out", "", "Output zip path (default: subject-<id>.zip)")
	attachSubjectZipCmd.Flags().StringVar(&attachSubjectZipID, "data-subject-id", "", "Identifier of the data subject, instead of the argument")

	attachCmd.AddCommand(attachUploadCmd, attachDownloadCmd, attachSubjectZipCmd)
	rootCmd.AddCommand(attachCmd)
}
