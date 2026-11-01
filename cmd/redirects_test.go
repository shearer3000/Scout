package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRedirectCheckCLI(t *testing.T) {
	t.Chdir(t.TempDir())
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/old":
			http.Redirect(w, r, "/new", 301)
		case "/temporary":
			http.Redirect(w, r, "/new", 302)
		default:
			w.WriteHeader(200)
		}
	}))
	defer server.Close()
	path := filepath.Join(t.TempDir(), "redirects.txt")
	if err := os.WriteFile(path, []byte(`["`+server.URL+`/old"]`), 0600); err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name  string
		args  []string
		input string
		code  int
		rows  int
	}{
		{"stdin-pass", []string{"--progress=false"}, server.URL + "/old", 0, 1},
		{"file-pass", []string{"--file", path, "--progress=false"}, "", 0, 1},
		{"mixed", []string{"--progress=false"}, server.URL + "/old\n" + server.URL + "/temporary\ninvalid\tentry", 1, 3},
		{"no-redirect", []string{"--progress=false"}, server.URL + "/new", 1, 1},
		{"invalid-only", nil, "invalid", 2, 0},
		{"missing-file", []string{"--file", "missing.txt"}, "", 2, 0},
		{"usage", []string{"unexpected"}, "", 2, 0},
		{"help", []string{"--help"}, "", 0, 0},
	} {
		t.Run(test.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			code := runRedirectCheckCLI(context.Background(), test.args, strings.NewReader(test.input), &stdout, &stderr)
			if code != test.code {
				t.Fatalf("exit=%d want=%d stdout=%s stderr=%s", code, test.code, stdout.String(), stderr.String())
			}
			if test.rows == 0 {
				if stdout.Len() != 0 {
					t.Fatalf("unexpected report: %s", stdout.String())
				}
				return
			}
			lines := strings.Split(strings.TrimSuffix(stdout.String(), "\n"), "\n")
			if len(lines) != test.rows+1 {
				t.Fatalf("incorrect report rows: %s", stdout.String())
			}
			for _, line := range lines {
				if len(strings.Split(line, "\t")) != 4 {
					t.Fatalf("report must have four columns: %q", line)
				}
			}
		})
	}
}

func TestRedirectCheckCLIDispatch(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "scoutcli.exe")
	build := exec.Command("go", "build", "-o", binary, ".")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build: %v\n%s", err, output)
	}
	command := exec.Command(binary, "check-redirects", "--help")
	output, err := command.CombinedOutput()
	if err != nil || !strings.Contains(string(output), "initial 301 and a final 200") {
		t.Fatalf("subcommand dispatch: %v\n%s", err, output)
	}
}
