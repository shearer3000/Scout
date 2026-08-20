package crawler

import (
	"context"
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
				<a href="/ignore?#section">Ignore hash-prefixed query</a>
				<a href="https://golang.org">Go</a>
				<a href="https://example.com/contact">Contact</a>
				<a href="/about">Duplicate</a>
				<a href="/private" rel="nofollow">Private</a>
				<a href="/legacy-private" rel="external no-follow">Legacy private</a>
				<a href="/caps-private" rel="NOFOLLOW">Caps private</a>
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

func TestCrawlReturnsStructuredResults(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if got := request.UserAgent(); got != DefaultUserAgent {
			t.Fatalf("User-Agent = %q, want %q", got, DefaultUserAgent)
		}

		switch request.URL.Path {
		case "/":
			response.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = response.Write([]byte(`<a href="/ok">OK</a><a href="/missing">Missing</a><a href="https://example.com/external">External</a>`))
		case "/ok":
			response.Header().Set("Content-Type", "text/html; charset=utf-8")
			response.WriteHeader(http.StatusOK)
		case "/missing":
			response.Header().Set("Content-Type", "application/json")
			response.WriteHeader(http.StatusNotFound)
		default:
			response.WriteHeader(http.StatusInternalServerError)
		}
	}))
	defer server.Close()

	result, err := Crawl(context.Background(), server.URL)
	if err != nil {
		t.Fatal(err)
	}

	if result.PageURL != server.URL {
		t.Fatalf("PageURL = %q, want %q", result.PageURL, server.URL)
	}

	wantStatusCodes := map[string]int{
		server.URL + "/ok":      http.StatusOK,
		server.URL + "/missing": http.StatusNotFound,
	}
	wantResponseTypes := map[string]string{
		server.URL + "/ok":      "text/html; charset=utf-8",
		server.URL + "/missing": "application/json",
	}
	if len(result.Links) != len(wantStatusCodes) {
		t.Fatalf("len(Links) = %d, want %d", len(result.Links), len(wantStatusCodes))
	}

	for _, link := range result.Links {
		if link.Err != nil {
			t.Fatalf("link.Err for %s = %v", link.URL, link.Err)
		}
		if link.StatusCode != wantStatusCodes[link.URL] {
			t.Fatalf("StatusCode for %s = %d, want %d", link.URL, link.StatusCode, wantStatusCodes[link.URL])
		}
		if link.ResponseType != wantResponseTypes[link.URL] {
			t.Fatalf("ResponseType for %s = %q, want %q", link.URL, link.ResponseType, wantResponseTypes[link.URL])
		}
		if link.ResponseTime <= 0 {
			t.Fatalf("ResponseTime for %s = %s, want positive duration", link.URL, link.ResponseTime)
		}
	}

	byURL := result.ByURL()
	if len(byURL) != len(result.Links) {
		t.Fatalf("len(ByURL()) = %d, want %d", len(byURL), len(result.Links))
	}
}

func TestCrawlTraversesDescendantLinksAndRecordsUniqueBacklinks(t *testing.T) {
	requestedPaths := make(map[string]int)

	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		requestedPaths[request.URL.Path]++
		response.Header().Set("Content-Type", "text/html; charset=utf-8")

		switch request.URL.Path {
		case "/":
			_, _ = response.Write([]byte(`<a href="/a">A</a><a href="/a">A again</a><a href="/b">B</a><a href="/blocked" rel="nofollow">Blocked</a>`))
		case "/a":
			_, _ = response.Write([]byte(`<a href="/b">B</a><a href="/b">B again</a><a href="/c">C</a><a href="/a/a2">A2</a>`))
		case "/a/a2":
			_, _ = response.Write([]byte(`<a href="/a/a2/a3">A3</a><a href="/c">C from A2</a>`))
		case "/a/a2/a3":
			_, _ = response.Write([]byte(`<a href="/c">C from A3</a>`))
		case "/b":
			_, _ = response.Write([]byte(`<a href="/c">C</a><a href="/b/b2">B2</a><a href="https://external.example/c">External</a>`))
		case "/b/b2":
			_, _ = response.Write([]byte(`<a href="/b/b2/b3">B3</a>`))
		case "/b/b2/b3":
			_, _ = response.Write([]byte(`<a href="/b/b2/b3/b4">B4</a><a href="/c">C from B3</a>`))
		case "/b/b2/b3/b4":
			_, _ = response.Write([]byte(`<a href="/c">C from B4</a>`))
		case "/c":
			_, _ = response.Write([]byte(`<p>Done</p>`))
		default:
			response.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	result, err := Crawl(context.Background(), server.URL)
	if err != nil {
		t.Fatal(err)
	}

	wantLinks := []string{
		server.URL + "/a",
		server.URL + "/b",
		server.URL + "/c",
		server.URL + "/a/a2",
		server.URL + "/b/b2",
		server.URL + "/a/a2/a3",
		server.URL + "/b/b2/b3",
		server.URL + "/b/b2/b3/b4",
	}
	if len(result.Links) != len(wantLinks) {
		t.Fatalf("len(Links) = %d, want %d", len(result.Links), len(wantLinks))
	}
	for index, want := range wantLinks {
		if result.Links[index].URL != want {
			t.Fatalf("Links[%d].URL = %q, want %q", index, result.Links[index].URL, want)
		}
	}

	byURL := result.ByURL()
	wantBacklinks := map[string][]string{
		server.URL + "/a":          {server.URL},
		server.URL + "/b":          {server.URL, server.URL + "/a"},
		server.URL + "/c":          {server.URL + "/a", server.URL + "/b", server.URL + "/a/a2", server.URL + "/a/a2/a3", server.URL + "/b/b2/b3", server.URL + "/b/b2/b3/b4"},
		server.URL + "/a/a2":       {server.URL + "/a"},
		server.URL + "/a/a2/a3":    {server.URL + "/a/a2"},
		server.URL + "/b/b2":       {server.URL + "/b"},
		server.URL + "/b/b2/b3":    {server.URL + "/b/b2"},
		server.URL + "/b/b2/b3/b4": {server.URL + "/b/b2/b3"},
	}
	for link, backlinks := range wantBacklinks {
		if !reflect.DeepEqual(byURL[link].Backlinks, backlinks) {
			t.Fatalf("Backlinks for %s = %#v, want %#v", link, byURL[link].Backlinks, backlinks)
		}
	}
	if _, ok := byURL[server.URL+"/blocked"]; ok {
		t.Fatalf("nofollow link was included in crawl results")
	}
	if requestedPaths["/blocked"] != 0 {
		t.Fatalf("nofollow link was requested %d times, want 0", requestedPaths["/blocked"])
	}
}

func TestCrawlerCanUseCustomUserAgent(t *testing.T) {
	const userAgent = "Custom Scout"

	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if got := request.UserAgent(); got != userAgent {
			t.Fatalf("User-Agent = %q, want %q", got, userAgent)
		}

		_, _ = response.Write([]byte(`<a href="/ok">OK</a>`))
	}))
	defer server.Close()

	_, err := Crawler{UserAgent: userAgent}.Crawl(context.Background(), server.URL)
	if err != nil {
		t.Fatal(err)
	}
}
