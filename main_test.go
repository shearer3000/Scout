package main

import (
	"net/http"
	"net/http/httptest"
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
				<a href="https://example.com/contact">Contact</a>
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
		"https://example.com/contact",
		"https://example.com/docs/guide.html",
	}
	if !reflect.DeepEqual(links, want) {
		t.Fatalf("links = %#v, want %#v", links, want)
	}
}

func TestFormatLinkStatus(t *testing.T) {
	got := formatLinkStatus("https://example.com/missing", 404)
	want := "https://example.com/missing\t404"
	if got != want {
		t.Fatalf("formatLinkStatus() = %q, want %q", got, want)
	}
}

func TestGetStatusCodeIncludesNonSuccessResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		response.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	statusCode, err := getStatusCode(server.URL)
	if err != nil {
		t.Fatal(err)
	}

	if statusCode != http.StatusNotFound {
		t.Fatalf("statusCode = %d, want %d", statusCode, http.StatusNotFound)
	}
}
