package main

import (
	"strings"
	"testing"
	"time"

	"scout/crawler"
)

func TestFormatLinkStatus(t *testing.T) {
	got := formatLinkStatus("https://example.com/missing", 404, "text/html; charset=utf-8", 1234*time.Microsecond)
	want := "https://example.com/missing\t404\ttext/html; charset=utf-8\t1ms"
	if got != want {
		t.Fatalf("formatLinkStatus() = %q, want %q", got, want)
	}
}

func TestFormatLinkStatusUsesUnknownResponseType(t *testing.T) {
	got := formatLinkStatus("https://example.com/missing", 404, "", time.Millisecond)
	want := "https://example.com/missing\t404\tunknown\t1ms"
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

func TestNormalizeOutputFilter(t *testing.T) {
	testCases := []struct {
		name    string
		raw     string
		want    string
		wantErr bool
	}{
		{
			name: "all",
			raw:  "all",
			want: "all",
		},
		{
			name: "warnings",
			raw:  "warnings",
			want: "warnings",
		},
		{
			name: "trimmed and case-insensitive",
			raw:  "  WaRnInGs ",
			want: "warnings",
		},
		{
			name:    "invalid",
			raw:     "problems",
			wantErr: true,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			got, err := normalizeOutputFilter(testCase.raw)
			if (err != nil) != testCase.wantErr {
				t.Fatalf("normalizeOutputFilter() error = %v, wantErr %v", err, testCase.wantErr)
			}

			if got != testCase.want {
				t.Fatalf("normalizeOutputFilter() = %q, want %q", got, testCase.want)
			}
		})
	}
}
