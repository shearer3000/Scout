package crawler

import (
	"fmt"
	"strings"
	"testing"
)

func TestParseRedirectInput(t *testing.T) {
	for _, test := range []struct {
		name  string
		input string
		urls  []string
		bad   int
	}{
		{"plain", "https://example.com/a\r\nhttps://other.example/b", []string{"https://example.com/a", "https://other.example/b"}, 0},
		{"JSON", `["https:\/\/example.com/a?x=1\u0026y=2","https://example.com/b"]`, []string{"https://example.com/a?x=1&y=2", "https://example.com/b"}, 0},
		{"copied list", "\t\"https://example.com/a\",sheeting/\",\n \"https://example.com/b\",", []string{"https://example.com/a", `sheeting/"`, "https://example.com/b"}, 1},
		{"commas", "\"https://example.com/a,b?q=1,2,\",\nhttps://example.com/c,d?q=3,4", []string{"https://example.com/a,b?q=1,2,", "https://example.com/c,d?q=3,4"}, 0},
		{"identity", "https://example.com/a%2Fb?x=%2F#section\nhttps://example.com/a%2Fb?x=%2F#section", []string{"https://example.com/a%2Fb?x=%2F#section", "https://example.com/a%2Fb?x=%2F#section"}, 0},
		{"array trailing comma", "[\n\"https://example.com/\",\n]", []string{"https://example.com/"}, 0},
		{"IPv6", "\ufeffhttp://[::1]:8080/a", []string{"http://[::1]:8080/a"}, 0},
		{"unclosed quote", "\"broken\nhttps://example.com/a", []string{`"broken`, "https://example.com/a"}, 1},
		{"unexpected suffix", "\"https://example.com/a\"oops\nhttps://example.com/b", []string{`"https://example.com/a"oops`, "https://example.com/b"}, 1},
		{"invalid scheme", "ftp://example.com\nhttps://example.com", []string{"ftp://example.com", "https://example.com"}, 1},
		{"empty entry", "[\"\", \"https://example.com\"]", []string{"", "https://example.com"}, 1},
		{"credentials", "https://user:pass@example.com\nhttps://example.com", []string{"https://user:pass@example.com", "https://example.com"}, 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			entries, err := ParseRedirectInput(test.input)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != len(test.urls) {
				t.Fatalf("got %d entries, want %d: %+v", len(entries), len(test.urls), entries)
			}
			bad := 0
			for index, entry := range entries {
				if entry.URL != test.urls[index] {
					t.Errorf("entry %d = %q, want %q", index, entry.URL, test.urls[index])
				}
				if entry.Error != "" {
					bad++
					if !strings.HasPrefix(entry.Error, fmt.Sprintf("Line %d:", entry.Line)) {
						t.Errorf("missing line number: %+v", entry)
					}
				}
			}
			if bad != test.bad {
				t.Errorf("invalid entries = %d, want %d", bad, test.bad)
			}
		})
	}
}

func TestParseRedirectInputLimits(t *testing.T) {
	for _, input := range []string{"", "[]", "not a URL", "example.com", "https://", strings.Repeat("x", MaxRedirectInputBytes+1), strings.Repeat("https://example.com\n", MaxRedirectEntries+1)} {
		if _, err := ParseRedirectInput(input); err == nil {
			t.Errorf("expected input error for %.100q", input)
		}
	}
	entries, err := ParseRedirectInput(strings.Repeat("https://example.com\n", MaxRedirectEntries))
	if err != nil || len(entries) != MaxRedirectEntries {
		t.Fatalf("100 entries rejected: %d, %v", len(entries), err)
	}
}

func TestParseURLListHasNoLimits(t *testing.T) {
	input := strings.Repeat("https://example.com/"+strings.Repeat("a", 500)+"\n", MaxRedirectEntries*2)
	entries, err := ParseURLList(input)
	if err != nil || len(entries) != MaxRedirectEntries*2 {
		t.Fatalf("large list rejected: %d, %v", len(entries), err)
	}
}
