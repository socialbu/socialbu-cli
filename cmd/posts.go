package cmd

import (
	"fmt"
	"net/url"
	"strconv"
	"strings"

	"github.com/socialbu/socialbu-cli/internal/output"
	"github.com/spf13/cobra"
)

type post struct {
	ID        int    `json:"id"`
	Content   string `json:"content"`
	Status    string `json:"status"`
	PublishAt string `json:"publish_at"`
}

func newPostsCmd() *cobra.Command {
	cmd := &cobra.Command{Use: "post", Aliases: []string{"posts"}, Short: "Manage posts"}
	cmd.AddCommand(newPostsListCmd())
	cmd.AddCommand(newPostsGetCmd())
	cmd.AddCommand(newPostsCreateCmd())
	return cmd
}

func newPostsListCmd() *cobra.Command {
	var postType, start, end, tags, source, query string
	var accounts []int
	var page, perPage, team, user int
	var all bool
	cmd := &cobra.Command{
		Use:     "list",
		Short:   "List posts",
		Example: "  socialbu post list --type draft --page 2 --per-page 25\n  socialbu post list --accounts 12,15 --all --json",
		Args:    cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if postType != "" {
				if err := validateChoice(postType, "--type", "scheduled", "awaiting_approval", "scheduled_or_awaiting_approval", "draft", "published"); err != nil {
					return err
				}
			}
			if page < 1 || cmd.Flags().Changed("per-page") && (perPage < 1 || perPage > 100) {
				return fmt.Errorf("--page must be positive and --per-page must be between 1 and 100")
			}
			if team < 0 || (cmd.Flags().Changed("user") && user <= 0) {
				return fmt.Errorf("--team-id must be nonnegative and --user must be positive")
			}
			if err := validatePositiveInts(accounts, "--accounts"); err != nil {
				return err
			}
			if err := validateDateBounds(start, end); err != nil {
				return err
			}
			q := url.Values{}
			addOptionalString(q, "type", postType)
			addOptionalString(q, "start", start)
			addOptionalString(q, "end", end)
			addOptionalString(q, "tags", tags)
			addOptionalString(q, "source", source)
			addOptionalString(q, "q", query)
			addIntSlice(q, "accounts", accounts)
			addOptionalInt(q, "user", user)
			if cmd.Flags().Changed("team-id") {
				q.Set("team_id", strconv.Itoa(team))
			}
			if cmd.Flags().Changed("page") {
				q.Set("page", strconv.Itoa(page))
			}
			if cmd.Flags().Changed("per-page") {
				q.Set("perPage", strconv.Itoa(perPage))
			}
			cli, err := apiClient()
			if err != nil {
				return err
			}
			var resp any
			merged := []any{}
			for {
				if err := cli.Request(cmd.Context(), "GET", "/posts", q, nil, &resp); err != nil {
					return err
				}
				if !all {
					break
				}
				data, _ := resp.(map[string]any)
				items, _ := data["items"].([]any)
				merged = append(merged, items...)
				if data["nextPage"] == nil {
					resp = map[string]any{"items": merged, "total": len(merged)}
					break
				}
				next := output.IntFromMap(data, "nextPage")
				if next <= page {
					return fmt.Errorf("invalid nextPage %d after page %d", next, page)
				}
				page = next
				q.Set("page", strconv.Itoa(page))
			}
			if jsonOutput {
				return output.JSON(resp)
			}
			posts := postsFromAny(resp)
			rows := make([][]string, 0, len(posts))
			for _, p := range posts {
				rows = append(rows, []string{strconv.Itoa(p.ID), p.Status, p.PublishAt, truncate(p.Content, 60)})
			}
			output.Table([]string{"ID", "Status", "Publish At", "Content"}, rows)
			data, _ := resp.(map[string]any)
			if data["currentPage"] != nil && data["lastPage"] != nil && data["total"] != nil {
				fmt.Printf("page %v of %v, %v total\n", data["currentPage"], data["lastPage"], data["total"])
			}
			if data["nextPage"] != nil {
				fmt.Printf("use --page %v for more\n", data["nextPage"])
			}
			return nil
		},
	}
	f := cmd.Flags()
	f.StringVar(&postType, "type", "", "filter by type: scheduled, awaiting_approval, scheduled_or_awaiting_approval, draft, or published (API default: scheduled_or_awaiting_approval)")
	f.IntVar(&page, "page", 1, "page number")
	f.IntVar(&perPage, "per-page", 0, "posts per page (1-100)")
	f.IntSliceVar(&accounts, "accounts", nil, "account IDs")
	addDateRangeFlags(cmd, &start, &end)
	f.IntVar(&team, "team-id", 0, "team ID (0 for personal accounts)")
	f.IntVar(&user, "user", 0, "creator user ID")
	f.StringVar(&tags, "tags", "", "comma-separated tag IDs")
	f.StringVar(&source, "source", "", "post source")
	f.StringVar(&query, "query", "", "search text")
	f.BoolVar(&all, "all", false, "fetch all remaining pages")
	return cmd
}

func newPostsGetCmd() *cobra.Command {
	return &cobra.Command{
		Use:   "get <id>",
		Short: "Get post details",
		Args:  exactPositiveIDArg("post ID"),
		RunE: func(cmd *cobra.Command, args []string) error {
			cli, err := apiClient()
			if err != nil {
				return err
			}
			var resp map[string]any
			if err := cli.Request(cmd.Context(), "GET", fmt.Sprintf("/posts/%s", args[0]), nil, nil, &resp); err != nil {
				return err
			}
			return output.JSON(resp)
		},
	}
}

func truncate(s string, n int) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
	runes := []rune(s)
	if len(runes) <= n {
		return s
	}
	if n <= 1 {
		return "…"
	}
	return string(runes[:n-1]) + "…"
}

func postsFromAny(resp any) []post {
	var items []map[string]any
	switch value := resp.(type) {
	case []any:
		items = make([]map[string]any, 0, len(value))
		for _, item := range value {
			if entry, ok := item.(map[string]any); ok {
				items = append(items, entry)
			}
		}
	case map[string]any:
		items = output.SliceFromMap(value, "items", "data", "posts")
	}

	posts := make([]post, 0, len(items))
	for _, item := range items {
		posts = append(posts, post{
			ID:        output.IntFromMap(item, "id"),
			Content:   output.StringFromMap(item, "content", "text"),
			Status:    output.StringFromMap(item, "status"),
			PublishAt: output.StringFromMap(item, "publish_at", "published_at"),
		})
	}
	return posts
}
