package main

import (
	"testing"
	"time"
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
