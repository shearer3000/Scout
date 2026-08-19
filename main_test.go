package main

import (
	"net/url"
	"reflect"
	"strings"
	"testing"
)

func TestExtractLinks(t *testing.T) {
	baseURL, err := url.Parse("https://example.com/docs/index.html")
	if err != nil {
		t.Fatal(err)
	}

	links, err := extractLinks(strings.NewReader(`
		<html>
			<body>
				<a href="/about">About</a>
				<a href="https://golang.org">Go</a>
				<a>No href</a>
				<a href="guide.html">Guide</a>
			</body>
		</html>
	`), baseURL)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"https://example.com/about",
		"https://golang.org",
		"https://example.com/docs/guide.html",
	}
	if !reflect.DeepEqual(links, want) {
		t.Fatalf("links = %#v, want %#v", links, want)
	}
}
