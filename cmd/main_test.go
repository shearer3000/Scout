package main

import (
	"reflect"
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
	want := "crawling 3 checked, 2 queued, 5 found"
	if got != want {
		t.Fatalf("formatProgressLine() = %q, want %q", got, want)
	}
}

func TestProgressLineWritesStatusAndClearsLine(t *testing.T) {
	var output strings.Builder
	progress := newProgressLine(&output, true)

	progress.Update(crawler.Progress{Checked: 1, Queued: 0, Found: 0})
	progress.Done()

	want := "\rcrawling 1 checked, 0 queued, 0 found\033[K\r\033[K"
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

func TestExpandCombinedShortFlags(t *testing.T) {
	testCases := []struct {
		name string
		args []string
		want []string
	}{
		{
			name: "combined assets warning",
			args: []string{"-aw", "https://example.com"},
			want: []string{"-a", "-w", "https://example.com"},
		},
		{
			name: "combined warning assets",
			args: []string{"-wa", "https://example.com"},
			want: []string{"-w", "-a", "https://example.com"},
		},
		{
			name: "already separate",
			args: []string{"-a", "-w", "https://example.com"},
			want: []string{"-a", "-w", "https://example.com"},
		},
		{
			name: "long flags unchanged",
			args: []string{"--assets", "--warning", "https://example.com"},
			want: []string{"--assets", "--warning", "https://example.com"},
		},
		{
			name: "unknown short cluster unchanged",
			args: []string{"-ax", "https://example.com"},
			want: []string{"-ax", "https://example.com"},
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			got := expandCombinedShortFlags(testCase.args)
			if !reflect.DeepEqual(got, testCase.want) {
				t.Fatalf("expandCombinedShortFlags() = %v, want %v", got, testCase.want)
			}
		})
	}
}
