package views

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"scout/crawler"
	"scout/web/job"
)

func TestRedirectPanelColors(t *testing.T) {
	var rendered bytes.Buffer
	if err := RedirectPanel().Render(context.Background(), &rendered); err != nil {
		t.Fatal(err)
	}
	body := rendered.String()
	if !strings.Contains(body, "border-line bg-white p-0") ||
		!strings.Contains(body, "rounded-md bg-white px-4 py-3 type-meta") {
		t.Fatal("redirect panel and textarea must use white backgrounds")
	}
}

func TestRedirectTableHasFourColumnsAndSafeErrors(t *testing.T) {
	var rendered bytes.Buffer
	if err := RedirectTable([]crawler.RedirectResult{
		{RedirectInput: crawler.RedirectInput{URL: "https://example.com/old"}, InitialStatus: 301, FinalURL: "https://example.com/new", FinalStatus: 200},
		{RedirectInput: crawler.RedirectInput{URL: `<script>alert("bad")</script>`, Error: "Line 2: invalid"}, Error: "Line 2: invalid"},
		{RedirectInput: crawler.RedirectInput{URL: "https://example.com/loop"}, InitialStatus: 301, Error: "Redirect loop detected."},
	}).Render(context.Background(), &rendered); err != nil {
		t.Fatal(err)
	}
	body := rendered.String()
	if strings.Count(body, "<th ") != 4 || strings.Count(body, "<td ") != 12 ||
		strings.Count(body, `data-warning="true"`) != 2 || strings.Contains(body, `<script>`) ||
		!strings.Contains(body, "Not checked") || !strings.Contains(body, "Redirect loop detected.") {
		t.Fatalf("incorrect table: %s", body)
	}
}

func TestRedirectActivityAndRecentSuggestions(t *testing.T) {
	check := job.Crawl{ID: "check", Kind: job.KindRedirectCheck, Status: job.StatusCompleted,
		RedirectInputs: []crawler.RedirectInput{{URL: "https://example.com/old"}}}
	var rendered bytes.Buffer
	if err := Page([]job.Crawl{check}).Render(context.Background(), &rendered); err != nil {
		t.Fatal(err)
	}
	body := rendered.String()
	for _, want := range []string{"Redirect check: 1 URLs", "Replay redirect check", `id="redirect-panel"`, `id="redirect-form" hx-post="/redirect-checks"`} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q", want)
		}
	}
	if strings.Contains(body, `<option value=""></option>`) {
		t.Fatal("redirect job leaked into crawl URL suggestions")
	}
}
