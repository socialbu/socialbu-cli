package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/url"
	"os"
	"strings"
	"time"

	"github.com/socialbu/socialbu-cli/internal/client"
	"github.com/socialbu/socialbu-cli/internal/output"
	"github.com/spf13/cobra"
)

type postUpload struct {
	Source string `json:"source"`
	Value  string `json:"value"`
	index  int
	size   int64
}

func (u postUpload) upload(ctx context.Context, cli *client.Client) (string, error) {
	var status map[string]any
	var err error
	if u.Source == "file" {
		_, status, err = uploadMedia(ctx, cli, u.Value, "", u.size)
	} else {
		err = cli.Request(ctx, "POST", "/upload_media_by_url", nil, map[string]string{"url": u.Value}, &status)
	}
	if err != nil {
		return "", err
	}
	token, _ := status["upload_token"].(string)
	if status["success"] == false || token == "" {
		return "", fmt.Errorf("no usable upload_token: %s", output.StringFromMap(status, "message"))
	}
	return token, nil
}

func newPostsCreateCmd() *cobra.Command {
	var accounts []int
	var publishAt, zone, content, contentFile, options string
	var draft, dryRun, requireFuture bool
	var attachments []map[string]string
	uploads := []postUpload{}
	cmd := &cobra.Command{
		Use:   "create",
		Short: "Create a post",
		Example: `  # Draft with an image in Karachi time
  socialbu post create --accounts 12 --content "Launch day" --media ./launch.png \
    --publish-at "2027-01-05 10:00:00" --timezone Asia/Karachi --draft

  # Preview without sending anything
  socialbu post create --accounts 12 --content-file post.txt --media-url https://example.com/a.jpg \
    --publish-at 2027-01-05T10:00:00+05:00 --dry-run

  # Schedule using a token from an earlier upload
  socialbu post create --accounts 12,15 --content "Hi" --upload-token TOKEN \
    --publish-at "2027-01-05 05:00:00"`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(accounts) == 0 {
				return fmt.Errorf("at least one --accounts is required")
			}
			if err := validatePositiveInts(accounts, "--accounts"); err != nil {
				return err
			}
			at, err := publishTime(publishAt, zone, draft, time.Now())
			if err != nil {
				return err
			}
			if cmd.Flags().Changed("content-file") || content == "-" {
				var data []byte
				if content == "-" || contentFile == "-" {
					data, err = io.ReadAll(cmd.InOrStdin())
				} else {
					data, err = os.ReadFile(contentFile)
				}
				if err != nil {
					return err
				}
				content = string(data)
			}
			if strings.TrimSpace(content) == "" && len(attachments) == 0 {
				return fmt.Errorf("--content is required unless media is attached")
			}
			payload := map[string]any{"accounts": accounts, "publish_at": at, "content": content, "draft": draft}
			if cmd.Flags().Changed("options") {
				var obj map[string]json.RawMessage
				if json.Unmarshal([]byte(options), &obj) != nil || obj == nil {
					return fmt.Errorf("--options must be a JSON object")
				}
				payload["options"] = obj
			}
			if requireFuture {
				payload["require_future"] = true
			}
			if len(attachments) > 0 {
				payload["existing_attachments"] = attachments
			}
			if dryRun {
				return output.JSON(map[string]any{
					"dry_run": true,
					"request": map[string]any{"method": "POST", "path": "/posts", "body": payload},
					"uploads": uploads,
				})
			}
			cli, err := apiClient()
			if err != nil {
				return err
			}
			for _, u := range uploads {
				token, err := u.upload(cmd.Context(), cli)
				if err != nil {
					return fmt.Errorf("upload %s: %w", u.Value, err)
				}
				attachments[u.index]["upload_token"] = token
			}
			var resp any
			if err := cli.Request(cmd.Context(), "POST", "/posts", nil, payload, &resp); err != nil {
				return err
			}
			return output.JSON(resp)
		},
	}
	f := cmd.Flags()
	f.IntSliceVar(&accounts, "accounts", nil, "account IDs")
	f.StringVar(&publishAt, "publish-at", "", "UTC YYYY-MM-DD HH:MM:SS, YYYY-MM-DDTHH:MM:SS, or RFC 3339 (drafts default to now)")
	f.StringVar(&zone, "timezone", "", "IANA time zone for times without an offset")
	f.StringVar(&content, "content", "", "post content or - for stdin")
	f.StringVar(&contentFile, "content-file", "", "read content from a file or - for stdin")
	cmd.MarkFlagsMutuallyExclusive("content", "content-file")
	f.StringVar(&options, "options", "", "network options as a JSON object")
	f.BoolVar(&draft, "draft", false, "save as draft")
	f.BoolVar(&requireFuture, "require-future", false, "ask the API to reject elapsed publish times")
	f.BoolVar(&dryRun, "dry-run", false, "preview the request without uploading or posting")

	// Flag callbacks run in command-line order, including across different flags.
	addUpload := func(source, value string, size int64) {
		uploads = append(uploads, postUpload{Source: source, Value: value, index: len(attachments), size: size})
		attachments = append(attachments, map[string]string{"upload_token": "<pending upload: " + value + ">"})
	}
	f.Func("media", "local `file` to upload (repeatable)", func(path string) error {
		size, err := mediaFileSize(path)
		if err != nil {
			return err
		}
		addUpload("file", path, size)
		return nil
	})
	f.Func("media-url", "HTTP(S) `url` to upload (repeatable)", func(value string) error {
		parsed, err := url.Parse(value)
		if err != nil || parsed.Hostname() == "" || (parsed.Scheme != "http" && parsed.Scheme != "https") {
			return fmt.Errorf("expected an HTTP(S) URL")
		}
		addUpload("url", value, 0)
		return nil
	})
	f.Func("upload-token", "existing upload `token` (repeatable)", func(token string) error {
		if strings.TrimSpace(token) == "" {
			return fmt.Errorf("empty upload token")
		}
		attachments = append(attachments, map[string]string{"upload_token": token})
		return nil
	})
	return cmd
}
