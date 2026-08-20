package main

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"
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
	got := formatLinkStatus("https://example.com/missing", 404, 250*time.Millisecond)
	want := "https://example.com/missing\t404\t250ms"
	if got != want {
		t.Fatalf("formatLinkStatus() = %q, want %q", got, want)
	}
}

func TestGetResponseInfoIncludesNonSuccessResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		response.WriteHeader(http.StatusNotFound)
	}))
	defer server.Close()

	statusCode, responseTime, err := getResponseInfo(server.URL)
	if err != nil {
		t.Fatal(err)
	}

	if statusCode != http.StatusNotFound {
		t.Fatalf("statusCode = %d, want %d", statusCode, http.StatusNotFound)
	}
	if responseTime <= 0 {
		t.Fatalf("responseTime = %s, want positive duration", responseTime)
	}
}

func TestGetPageSendsCrawlerUserAgent(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if got := request.UserAgent(); got != crawlerUserAgent {
			t.Fatalf("User-Agent = %q, want %q", got, crawlerUserAgent)
		}
	}))
	defer server.Close()

	response, err := getPage(server.URL)
	if err != nil {
		t.Fatal(err)
	}
	defer response.Body.Close()
}
