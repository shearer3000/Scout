package views

import (
	"bytes"
	"context"
	"strings"
	"testing"
	"time"

	"scout/crawler"
	"scout/web/job"
)

func TestFormatMilliseconds(t *testing.T) {
	tests := []struct {
		name     string
		duration time.Duration
		want     string
	}{
		{name: "sub-second", duration: 246 * time.Millisecond, want: "246ms"},
		{name: "multiple seconds", duration: 2*time.Second + 15*time.Millisecond, want: "2015ms"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := formatMilliseconds(test.duration); got != test.want {
				t.Fatalf("formatMilliseconds(%s) = %q, want %q", test.duration, got, test.want)
			}
		})
	}
}

func TestIsWarningResult(t *testing.T) {
	tests := []struct {
		name string
		link crawler.LinkResult
		want bool
	}{
		{name: "success", link: crawler.LinkResult{StatusCode: 200}},
		{name: "redirect", link: crawler.LinkResult{StatusCode: 301}},
		{name: "client error", link: crawler.LinkResult{StatusCode: 404}, want: true},
		{name: "server error", link: crawler.LinkResult{StatusCode: 503}, want: true},
		{name: "outside HTTP status range", link: crawler.LinkResult{StatusCode: 600}},
		{name: "slow", link: crawler.LinkResult{StatusCode: 200, Slow: true}, want: true},
		{name: "oversize", link: crawler.LinkResult{StatusCode: 200, Oversize: true}, want: true},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if got := isWarningResult(test.link); got != test.want {
				t.Fatalf("isWarningResult(%#v) = %t, want %t", test.link, got, test.want)
			}
		})
	}
}

func TestCrawlResultsRendersClientSideWarningFilter(t *testing.T) {
	result := crawler.CrawlResult{Links: []crawler.LinkResult{
		{URL: "https://example.com/ok", StatusCode: 200},
		{URL: "https://example.com/missing", StatusCode: 404},
	}}
	crawl := job.Crawl{
		ID:     "123e4567-e89b-12d3-a456-426614174000",
		URL:    "https://example.com/",
		Status: job.StatusCompleted,
		Result: &result,
	}

	var output bytes.Buffer
	if err := CrawlResults(crawl).Render(context.Background(), &output); err != nil {
		t.Fatalf("Render() error = %v", err)
	}

	html := output.String()
	for _, want := range []string{
		`id="filter-all"`,
		`id="filter-warnings"`,
		`data-warning="false"`,
		`data-warning="true"`,
	} {
		if !strings.Contains(html, want) {
			t.Errorf("rendered results do not contain %q", want)
		}
	}
}

func TestPageRendersBinControl(t *testing.T) {
	var output bytes.Buffer
	if err := Page(nil).Render(context.Background(), &output); err != nil {
		t.Fatalf("Render() error = %v", err)
	}

	html := output.String()
	for _, want := range []string{">Bin</span>", `hx-delete="/crawls"`, `hx-target="#crawl-list"`} {
		if !strings.Contains(html, want) {
			t.Errorf("rendered page does not contain %q", want)
		}
	}
	if strings.Contains(html, "hx-confirm") {
		t.Error("rendered Bin control contains a confirmation dialog")
	}
}
