package crawler

import "testing"

func TestDisplayURL(t *testing.T) {
	for _, test := range []struct {
		name string
		raw  string
		want string
	}{
		{"Chinese path", "https://www.buddlefindlay.com/%E4%B8%AD%E6%96%87/", "https://www.buddlefindlay.com/\u4e2d\u6587/"},
		{"Chinese fragment", "https://www.buddlefindlay.com/%E4%B8%AD%E6%96%87/#%E5%B7%A5%E4%BD%9C%E4%BA%AE%E7%82%B9", "https://www.buddlefindlay.com/\u4e2d\u6587/#\u5de5\u4f5c\u4eae\u70b9"},
		{"query and lowercase escapes", "https://example.com/?q=caf%c3%a9+menu", "https://example.com/?q=caf\u00e9+menu"},
		{"four byte character", "https://example.com/%F0%9F%98%80", "https://example.com/\U0001f600"},
		{"reserved and whitespace", "https://example.com/%2F%3F%23%25%20%09%0A?q=a%26b%3Dc+z", "https://example.com/%2F%3F%23%25%20%09%0A?q=a%26b%3Dc+z"},
		{"double encoded", "https://example.com/%25E4%25B8%25AD", "https://example.com/%25E4%25B8%25AD"},
		{"invalid escapes", "https://example.com/%FF%C3%28%E4%B8%ZZ%", "https://example.com/%FF%C3%28%E4%B8%ZZ%"},
		{"invisible Unicode", "https://example.com/%E2%80%AE%C2%A0%E2%80%8B", "https://example.com/%E2%80%AE%C2%A0%E2%80%8B"},
		{"already readable", "https://example.com/\u4e2d\u6587/", "https://example.com/\u4e2d\u6587/"},
		{"empty", "", ""},
	} {
		t.Run(test.name, func(t *testing.T) {
			if got := DisplayURL(test.raw); got != test.want {
				t.Errorf("DisplayURL(%q) = %q, want %q", test.raw, got, test.want)
			}
		})
	}
}
