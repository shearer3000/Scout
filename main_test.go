package main

import (
	"testing"
	"time"
)

func TestFormatLinkStatus(t *testing.T) {
	got := formatLinkStatus("https://example.com/missing", 404, 250*time.Millisecond)
	want := "https://example.com/missing\t404\t250ms"
	if got != want {
		t.Fatalf("formatLinkStatus() = %q, want %q", got, want)
	}
}
