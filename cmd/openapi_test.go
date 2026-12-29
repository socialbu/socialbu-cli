package cmd

import (
	"go/scanner"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"
)

func TestCLIPathsInOpenAPI(t *testing.T) {
	spec, err := os.ReadFile("../openapi.yaml")
	if err != nil {
		t.Fatal(err)
	}
	id := regexp.MustCompile(`^(?:\{[^}]+\}|[0-9]+|%[sd])$`)
	normalize := func(path string) string {
		parts := strings.Split(path, "/")
		for i, part := range parts {
			if id.MatchString(part) {
				parts[i] = "{id}"
			}
		}
		return strings.Join(parts, "/")
	}
	// whoami and the legacy AI routes are absent from the published spec.
	known := map[string]bool{
		"/user":                                true,
		"/generated_content":                   true,
		"/generated_content/generate_by_post":  true,
		"/generated_content/autocomplete_post": true,
	}
	keys := regexp.MustCompile(`(?m)^ +['"]?(/[^'":\s]*)['"]?:`)
	for _, match := range keys.FindAllSubmatch(spec, -1) {
		known[normalize(string(match[1]))] = true
	}
	files, err := filepath.Glob("*.go")
	if err != nil {
		t.Fatal(err)
	}
	for _, file := range files {
		if strings.HasSuffix(file, "_test.go") {
			continue
		}
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		var scan scanner.Scanner
		f := token.NewFileSet().AddFile(file, -1, len(src))
		scan.Init(f, src, nil, 0)
		for {
			pos, tok, lit := scan.Scan()
			if tok == token.EOF {
				break
			}
			if tok != token.STRING {
				continue
			}
			path, _ := strconv.Unquote(lit)
			if strings.HasPrefix(path, "/") && !known[normalize(path)] {
				t.Errorf("%s: %s missing from openapi.yaml", f.Position(pos), path)
			}
		}
	}
}
