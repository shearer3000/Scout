package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"scout/crawler"
)

func TestStatusCheckCLI(t *testing.T) {
	t.Chdir(t.TempDir())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/old":
			http.Redirect(w, r, "/new", http.StatusMovedPermanently)
		case "/missing":
			http.NotFound(w, r)
		case "/created":
			w.WriteHeader(http.StatusCreated)
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer server.Close()
	path := filepath.Join(t.TempDir(), "urls.txt")
	if err := os.WriteFile(path, []byte(server.URL+"/new\n"), 0600); err != nil {
		t.Fatal(err)
	}
	many := strings.Repeat(server.URL+"/new\n", crawler.MaxRedirectEntries+50)
	for _, test := range []struct {
		name  string
		args  []string
		input string
		code  int
		want  []string
	}{
		{"stdin-pass", []string{"--progress=false"}, server.URL + "/new\n" + server.URL + "/created", 0,
			[]string{server.URL + "/new", server.URL + "/created"}},
		{"file-pass", []string{"--file", path, "--progress=false"}, "", 0, []string{server.URL + "/new"}},
		{"mixed-in-order", []string{"--progress=false"}, server.URL + "/missing\n" + server.URL + "/old\ninvalid entry", 1,
			[]string{server.URL + "/missing", server.URL + "/old", "invalid entry"}},
		{"no-entry-limit", []string{"--progress=false"}, many, 0, nil},
		{"invalid-only", nil, "invalid", 2, nil},
		{"missing-file", []string{"--file", "missing.txt"}, "", 2, nil},
		{"usage", []string{"unexpected"}, "", 2, nil},
		{"help", []string{"--help"}, "", 0, nil},
	} {
		t.Run(test.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := runStatusCheckCLI(context.Background(), test.args, strings.NewReader(test.input), &stdout, &stderr)
			if code != test.code {
				t.Fatalf("exit=%d want=%d stdout=%s stderr=%s", code, test.code, stdout.String(), stderr.String())
			}
			if strings.Contains(stdout.String(), "\033[") {
				t.Fatalf("non-terminal output must not be coloured: %q", stdout.String())
			}
			lines := strings.Split(strings.TrimSuffix(stdout.String(), "\n"), "\n")
			if test.name == "no-entry-limit" {
				if len(lines) != crawler.MaxRedirectEntries+50 {
					t.Fatalf("got %d lines, want every entry", len(lines))
				}
				return
			}
			if test.want == nil {
				if test.code == 2 && stdout.Len() != 0 {
					t.Fatalf("unexpected report: %s", stdout.String())
				}
				return
			}
			if stdout.String() != strings.Join(test.want, "\n")+"\n" {
				t.Fatalf("report:\n%s\nwant:\n%s", stdout.String(), strings.Join(test.want, "\n"))
			}
		})
	}
}

func TestFormatStatusRowColour(t *testing.T) {
	for _, test := range []struct {
		row  crawler.StatusResult
		want string
	}{
		{crawler.StatusResult{RedirectInput: crawler.RedirectInput{URL: "https://example.com/a"}, Status: 204}, ansiGreen},
		{crawler.StatusResult{RedirectInput: crawler.RedirectInput{URL: "https://example.com/a"}, Status: 302, Location: "https://example.com/"}, ansiYellow},
		{crawler.StatusResult{RedirectInput: crawler.RedirectInput{URL: "https://example.com/a"}, Status: 404}, ansiRed},
		{crawler.StatusResult{RedirectInput: crawler.RedirectInput{URL: "https://example.com/a"}, Status: 503}, ansiRed},
		{crawler.StatusResult{RedirectInput: crawler.RedirectInput{URL: "https://example.com/a"}, Error: "Request failed"}, ansiRed},
	} {
		line := formatStatusRow(test.row, true)
		if line != test.want+"https://example.com/a"+ansiReset {
			t.Errorf("status %d error %q: got %q, want URL only in colour %q", test.row.Status, test.row.Error, line, test.want)
		}
	}
}

func TestUseColourRespectsNoColor(t *testing.T) {
	t.Setenv("NO_COLOR", "")
	if useColour(os.Stdout) {
		t.Fatal("NO_COLOR must disable colour")
	}
}
