package main

import (
	"strings"
	"testing"
	"time"

	"scout/crawler"
)

func TestFormatLinkStatusHeader(t *testing.T) {
	got := formatLinkStatusHeader()
	want := "====[ link status ]====\nURL\tStatus\tResponse Type\tResponse Time\tResponse Size (bytes)\tSlow\tOversize"
	if got != want {
		t.Fatalf("formatLinkStatusHeader() = %q, want %q", got, want)
	}
}

func TestFormatLinkStatus(t *testing.T) {
	got := formatLinkStatus(crawler.LinkResult{
		URL:          "https://example.com/missing",
		StatusCode:   404,
		ResponseType: "text/html; charset=utf-8",
		ResponseTime: 1234 * time.Microsecond,
		ResponseSize: 2048,
		Slow:         true,
		Oversize:     true,
	})
	want := "https://example.com/missing\t404\ttext/html; charset=utf-8\t1ms\t2048\ttrue\ttrue"
	if got != want {
		t.Fatalf("formatLinkStatus() = %q, want %q", got, want)
	}
}

func TestFormatLinkStatusUsesUnknownResponseType(t *testing.T) {
	got := formatLinkStatus(crawler.LinkResult{
		URL:          "https://example.com/missing",
		StatusCode:   404,
		ResponseTime: time.Millisecond,
	})
	want := "https://example.com/missing\t404\tunknown\t1ms\t0\tfalse\tfalse"
	if got != want {
		t.Fatalf("formatLinkStatus() = %q, want %q", got, want)
	}
}

func TestFormatResponseTimeRoundsToNearestMillisecond(t *testing.T) {
	got := formatResponseTime(1500 * time.Microsecond)
	want := "2ms"
	if got != want {
		t.Fatalf("formatResponseTime() = %q, want %q", got, want)
	}
}

func TestFormatOverallTimeRoundsToOneDecimalPlace(t *testing.T) {
	got := formatOverallTime(1234 * time.Millisecond)
	want := "1.2s"
	if got != want {
		t.Fatalf("formatOverallTime() = %q, want %q", got, want)
	}
}

func TestFormatCrawlSummaryCountsAllLinks(t *testing.T) {
	result := crawler.CrawlResult{
		Duration: 1234 * time.Millisecond,
		Links: []crawler.LinkResult{
			{URL: "https://example.com/ok", StatusCode: 200, ResponseTime: time.Millisecond},
			{URL: "https://example.com/missing", StatusCode: 404, ResponseTime: time.Millisecond},
			{URL: "https://example.com/slow", StatusCode: 200, ResponseTime: time.Second, Slow: true},
			{URL: "https://example.com/video.mp4", StatusCode: 200, ResponseSize: 10240*1024 + 1, Oversize: true},
		},
	}

	got := formatCrawlSummary(result)
	want := "====[ crawl finished in 1.2s ]====\n2xx\t3\n3xx\t0\n4xx\t1\n5xx\t0\nOther\t0\nSlow\t1\nOversize\t1"
	if got != want {
		t.Fatalf("formatCrawlSummary() = %q, want %q", got, want)
	}
}

func TestFormatStatusSummary(t *testing.T) {
	got := formatStatusSummary(crawler.StatusSummary{TwoXX: 3, ThreeXX: 4, FourXX: 1, FiveXX: 2, Other: 5, TotalSlow: 2, TotalOversize: 1})
	want := "2xx\t3\n3xx\t4\n4xx\t1\n5xx\t2\nOther\t5\nSlow\t2\nOversize\t1"
	if got != want {
		t.Fatalf("formatStatusSummary() = %q, want %q", got, want)
	}
}

func TestReportLinksDefaultsToWarnings(t *testing.T) {
	result := crawler.CrawlResult{
		Links: []crawler.LinkResult{
			{URL: "https://example.com/ok", StatusCode: 200, ResponseTime: time.Millisecond},
			{URL: "https://example.com/missing", StatusCode: 404, ResponseTime: time.Millisecond},
		},
	}

	links := reportLinks(result, false)

	if len(links) != 1 {
		t.Fatalf("len(reportLinks()) = %d, want 1", len(links))
	}
	if links[0].URL != "https://example.com/missing" {
		t.Fatalf("reportLinks()[0].URL = %q, want missing URL", links[0].URL)
	}
}

func TestReportLinksIncludesAllLinksWhenListEnabled(t *testing.T) {
	result := crawler.CrawlResult{
		Links: []crawler.LinkResult{
			{URL: "https://example.com/ok", StatusCode: 200, ResponseTime: time.Millisecond},
			{URL: "https://example.com/missing", StatusCode: 404, ResponseTime: time.Millisecond},
		},
	}

	links := reportLinks(result, true)

	if len(links) != 2 {
		t.Fatalf("len(reportLinks()) = %d, want 2", len(links))
	}
}

func TestFormatProgressLine(t *testing.T) {
	got := formatProgressLine(crawler.Progress{
		Checked: 3,
		Queued:  2,
		Found:   5,
	})
	want := "[60%] checked 3/5"
	if got != want {
		t.Fatalf("formatProgressLine() = %q, want %q", got, want)
	}
}

func TestProgressPercent(t *testing.T) {
	testCases := []struct {
		name     string
		progress crawler.Progress
		want     int
	}{
		{
			name:     "no known work",
			progress: crawler.Progress{},
			want:     0,
		},
		{
			name:     "some complete",
			progress: crawler.Progress{Checked: 1, Queued: 2},
			want:     33,
		},
		{
			name:     "complete",
			progress: crawler.Progress{Checked: 3, Queued: 0},
			want:     100,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			got := progressPercent(testCase.progress)
			if got != testCase.want {
				t.Fatalf("progressPercent() = %d, want %d", got, testCase.want)
			}
		})
	}
}

func TestProgressLineWritesStatusAndClearsLine(t *testing.T) {
	var output strings.Builder
	progress := newProgressLine(&output, true)

	progress.Update(crawler.Progress{Checked: 1, Queued: 0, Found: 0})
	progress.Done()

	want := "\r[100%] checked 1/1\033[K\r\033[K"
	if output.String() != want {
		t.Fatalf("progress output = %q, want %q", output.String(), want)
	}
}

func TestProgressLineDoesNotWriteWhenDisabled(t *testing.T) {
	var output strings.Builder
	progress := newProgressLine(&output, false)

	progress.Update(crawler.Progress{Checked: 1})
	progress.Done()

	if output.String() != "" {
		t.Fatalf("progress output = %q, want empty", output.String())
	}
}
