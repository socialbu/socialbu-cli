package cmd

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func postFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "image.png")
	if err := os.WriteFile(path, []byte("file data\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func checkJSON(t *testing.T, got, want string) {
	t.Helper()
	var a, b any
	if json.Unmarshal([]byte(got), &a) != nil || json.Unmarshal([]byte(want), &b) != nil || !reflect.DeepEqual(a, b) {
		t.Errorf("got %s, want %s", got, want)
	}
}

func TestPostAttachments(t *testing.T) {
	file := postFile(t)
	var calls []string
	withTestAPI(t, func(w http.ResponseWriter, r *http.Request) {
		call := r.Method + " " + r.URL.RequestURI()
		calls = append(calls, call)
		body, _ := io.ReadAll(r.Body)
		switch call {
		case "POST /upload_media":
			fmt.Fprintf(w, `{"signed_url":"http://%s/signed","key":"abc"}`, r.Host)
		case "PUT /signed":
			if string(body) != "file data\n" {
				t.Errorf("uploaded %q", body)
			}
		case "GET /upload_media/status?key=abc":
			io.WriteString(w, `{"success":true,"upload_token":"local"}`)
		case "POST /upload_media_by_url":
			checkJSON(t, string(body), `{"url":"https://example.com/a.jpg"}`)
			io.WriteString(w, `{"upload_token":"remote"}`)
		case "POST /posts":
			checkJSON(t, string(body), `{"accounts":[7],"content":"","publish_at":"2099-01-01 05:00:00","draft":false,"require_future":true,
 "options":{"x":{"made_with_ai":true}},"existing_attachments":[{"upload_token":"first"},{"upload_token":"local"},{"upload_token":"remote"},{"upload_token":"last"}]}`)
			io.WriteString(w, `{"id":9}`)
		default:
			t.Errorf("unexpected call %s", call)
		}
	})
	out, err := executeRoot(t, "post", "create", "--accounts", "7", "--upload-token", "first", "--media", file, "--media-url", "https://example.com/a.jpg", "--upload-token", "last", "--publish-at", "2099-01-01T10:00:00+05:00", "--require-future", "--options", `{"x":{"made_with_ai":true}}`)
	if err != nil {
		t.Fatal(err)
	}
	checkJSON(t, out, `{"id":9}`)
	if !slices.Equal(calls, []string{"POST /upload_media", "PUT /signed", "GET /upload_media/status?key=abc", "POST /upload_media_by_url", "POST /posts"}) {
		t.Errorf("calls = %v", calls)
	}
}

func TestPostUploadFailure(t *testing.T) {
	file := postFile(t)
	for _, response := range []string{`{"success":false,"upload_token":"bad","message":"processing"}`, `{"success":true,"upload_token":null,"message":"processing"}`} {
		t.Run(response, func(t *testing.T) {
			withTestAPI(t, func(w http.ResponseWriter, r *http.Request) {
				switch r.URL.Path {
				case "/upload_media":
					fmt.Fprintf(w, `{"signed_url":"http://%s/signed","key":"abc"}`, r.Host)
				case "/signed":
					w.WriteHeader(200)
				case "/upload_media/status":
					io.WriteString(w, response)
				default:
					t.Errorf("unexpected request %v", r.URL)
				}
			})
			_, err := executeRoot(t, "post", "create", "--accounts", "1", "--draft", "--media", file, "--media-url", "https://example.com/a")
			if err == nil || !strings.Contains(err.Error(), file) || !strings.Contains(err.Error(), "processing") {
				t.Errorf("error = %v", err)
			}
		})
	}
	withTestAPI(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/upload_media_by_url" {
			t.Errorf("unexpected request %v", r.URL)
		}
		http.Error(w, "download failed", 400)
	})
	_, err := executeRoot(t, "post", "create", "--accounts", "1", "--draft", "--media-url", "https://example.com/a", "--media", file)
	if err == nil || !strings.Contains(err.Error(), "https://example.com/a") {
		t.Errorf("error = %v", err)
	}
}

func TestPostDryRun(t *testing.T) {
	withTestAPI(t, func(w http.ResponseWriter, r *http.Request) { t.Errorf("unexpected request %v", r.URL) })
	cfg.APIKey = ""
	file := postFile(t)
	out, err := executeRoot(t, "post", "create", "--accounts", "1", "--draft", "--content-file", file, "--media-url", "https://example.com/a", "--upload-token", "existing", "--media", file, "--publish-at", "2027-01-05 10:00:00", "--timezone", "Asia/Karachi", "--dry-run")
	if err != nil {
		t.Fatal(err)
	}
	checkJSON(t, out, fmt.Sprintf(`{"dry_run":true,"request":{"method":"POST","path":"/posts","body":{
 "accounts":[1],"draft":true,"content":"file data\n","publish_at":"2027-01-05 05:00:00",
 "existing_attachments":[{"upload_token":"<pending upload: https://example.com/a>"},{"upload_token":"existing"},{"upload_token":%q}]}},
 "uploads":[{"source":"url","value":"https://example.com/a"},{"source":"file","value":%q}]}`, "<pending upload: "+file+">", file))
}

func TestPostStdin(t *testing.T) {
	withTestAPI(t, func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil || body["content"] != "two\nlines\n" {
			t.Errorf("body = %v, err = %v", body, err)
		}
		io.WriteString(w, `{}`)
	})
	for _, flag := range []string{"--content", "--content-file"} {
		cmd := newRootCmd()
		cmd.SetIn(strings.NewReader("two\nlines\n"))
		cmd.SetArgs([]string{"post", "create", "--accounts", "1", "--draft", flag, "-"})
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestInvalidPostInputs(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "missing")
	withTestAPI(t, func(w http.ResponseWriter, r *http.Request) { t.Errorf("unexpected request %v", r.URL) })
	for _, flags := range [][]string{
		{}, {"--media", t.TempDir()}, {"--media", missing}, {"--media-url", "ftp://example.com/a"}, {"--upload-token", ""},
		{"--content", "a", "--content-file", "-"}, {"--content-file", missing},
		{"--media-url", "https://example.com/a", "--options", "{"}, {"--content", "a", "--options", "[]"}, {"--content", "a", "--options", "null"},
	} {
		if _, err := executeRoot(t, append([]string{"post", "create", "--accounts", "1", "--draft"}, flags...)...); err == nil {
			t.Errorf("accepted %v", flags)
		}
	}
	for _, flags := range [][]string{{"--per-page", "0"}, {"--per-page", "101"}, {"--page", "0"}, {"--team-id", "-1"}, {"--start", "bad"}, {"--start", "2027-01-02", "--end", "2027-01-01"}} {
		if _, err := executeRoot(t, append([]string{"post", "list"}, flags...)...); err == nil {
			t.Errorf("accepted %v", flags)
		}
	}
}

func TestPostListAll(t *testing.T) {
	var pages []string
	withTestAPI(t, func(w http.ResponseWriter, r *http.Request) {
		q := r.URL.Query()
		page := q.Get("page")
		pages = append(pages, page)
		want := url.Values{"page": {page}, "perPage": {"100"}, "accounts[]": {"1", "2"}, "start": {"2027-01-01"}, "end": {"2027-01-01"}, "team_id": {"0"}, "user": {"7"}, "tags": {"8,9"}, "source": {"api"}, "q": {"two words"}}
		if r.Method != "GET" || r.URL.Path != "/posts" || !reflect.DeepEqual(q, want) {
			t.Errorf("request = %s %v", r.Method, r.URL)
		}
		switch page {
		case "2":
			io.WriteString(w, `{"items":[{"id":5,"extra":true}],"nextPage":4}`)
		case "4":
			io.WriteString(w, `{"items":[{"id":6}],"nextPage":null}`)
		default:
			t.Errorf("unexpected page %s", page)
		}
	})
	out, err := executeRoot(t, "post", "list", "--json", "--all", "--page", "2", "--per-page", "100", "--accounts", "1,2", "--start", "2027-01-01", "--end", "2027-01-01", "--team-id", "0", "--user", "7", "--tags", "8,9", "--source", "api", "--query", "two words")
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(pages, []string{"2", "4"}) {
		t.Errorf("pages = %v", pages)
	}
	checkJSON(t, out, `{"items":[{"id":5,"extra":true},{"id":6}],"total":2}`)
}

func TestPostListSinglePage(t *testing.T) {
	const page = `{"currentPage":12,"lastPage":17,"nextPage":13,"total":167,"items":[],"other":true}`
	withTestAPI(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery != "" {
			t.Errorf("unexpected query %s", r.URL.RawQuery)
		}
		io.WriteString(w, page)
	})
	out, err := executeRoot(t, "post", "list", "--json")
	if err != nil {
		t.Fatal(err)
	}
	checkJSON(t, out, page)
	out, err = executeRoot(t, "post", "list")
	if err != nil {
		t.Fatal(err)
	}
	for _, value := range []string{"12", "17", "167", "--page 13"} {
		if !strings.Contains(out, value) {
			t.Errorf("missing pagination value %s", value)
		}
	}
}
