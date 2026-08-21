package crawler

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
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
				<a href="/cdn-cgi/challenge-platform/h/g/example">CDN CGI</a>
				<a href="/ignore?#section">Ignore hash-prefixed query</a>
				<a href="/faqs/#mailto:info@example.com">Ignore mailto fragment</a>
				<a href="/faqs/#MailTo:team@example.com">Ignore mixed-case mailto fragment</a>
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
	server := newSampleServer(t, "structured", DefaultUserAgent)
	defer server.Close()

	result, err := Crawl(context.Background(), server.URL)
	if err != nil {
		t.Fatal(err)
	}

	if result.PageURL != server.URL+"/" {
		t.Fatalf("PageURL = %q, want %q", result.PageURL, server.URL+"/")
	}

	wantStatusCodes := map[string]int{
		server.URL + "/ok":      200,
		server.URL + "/missing": 404,
	}
	wantResponseTypes := map[string]string{
		server.URL + "/ok":      "text/html; charset=utf-8",
		server.URL + "/missing": "text/plain; charset=utf-8",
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
	if _, ok := byURL[server.URL+"/cdn-cgi/challenge-platform/h/g/example"]; ok {
		t.Fatalf("ignored /cdn-cgi link was included in crawl results")
	}
}

func TestCrawlTraversesDescendantLinksAndRecordsUniqueBacklinks(t *testing.T) {
	server := newSampleServer(t, "traversal", "")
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
		server.URL + "/a":          {server.URL + "/", server.URL + "/c"},
		server.URL + "/b":          {server.URL + "/", server.URL + "/a"},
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
}

func TestCrawlNormalizesSeedURLTrailingSlash(t *testing.T) {
	server := newSampleServer(t, "structured", "")
	defer server.Close()

	withoutSlash, err := Crawl(context.Background(), server.URL)
	if err != nil {
		t.Fatal(err)
	}

	withSlash, err := Crawl(context.Background(), server.URL+"/")
	if err != nil {
		t.Fatal(err)
	}

	if withoutSlash.PageURL != withSlash.PageURL {
		t.Fatalf("PageURL mismatch: without slash = %q, with slash = %q", withoutSlash.PageURL, withSlash.PageURL)
	}
	if withoutSlash.PageURL != server.URL+"/" {
		t.Fatalf("PageURL = %q, want %q", withoutSlash.PageURL, server.URL+"/")
	}

	withoutByURL := withoutSlash.ByURL()
	withByURL := withSlash.ByURL()
	if len(withoutByURL) != len(withByURL) {
		t.Fatalf("link count mismatch: without slash = %d, with slash = %d", len(withoutByURL), len(withByURL))
	}

	for link, without := range withoutByURL {
		with, ok := withByURL[link]
		if !ok {
			t.Fatalf("missing link in with-slash crawl: %s", link)
		}

		if without.StatusCode != with.StatusCode {
			t.Fatalf("StatusCode mismatch for %s: without slash = %d, with slash = %d", link, without.StatusCode, with.StatusCode)
		}
		if without.ResponseType != with.ResponseType {
			t.Fatalf("ResponseType mismatch for %s: without slash = %q, with slash = %q", link, without.ResponseType, with.ResponseType)
		}
		if !reflect.DeepEqual(without.Backlinks, with.Backlinks) {
			t.Fatalf("Backlinks mismatch for %s: without slash = %#v, with slash = %#v", link, without.Backlinks, with.Backlinks)
		}
		if (without.Err == nil) != (with.Err == nil) {
			t.Fatalf("Err mismatch for %s", link)
		}
	}
}

func TestCrawlerCanUseCustomUserAgent(t *testing.T) {
	const userAgent = "Custom Scout"

	server := newSampleServer(t, "user-agent", userAgent)
	defer server.Close()

	_, err := Crawler{UserAgent: userAgent}.Crawl(context.Background(), server.URL)
	if err != nil {
		t.Fatal(err)
	}
}

func newSampleServer(t *testing.T, fixtureName string, expectedUserAgent string) *httptest.Server {
	t.Helper()

	fixturePath := filepath.Join("..", "sample", fixtureName)
	if _, err := os.Stat(fixturePath); err != nil {
		t.Fatalf("missing fixture directory %q: %v", fixturePath, err)
	}

	handler := http.FileServer(http.Dir(fixturePath))
	if expectedUserAgent == "" {
		return httptest.NewServer(handler)
	}

	return httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		if got := request.UserAgent(); got != expectedUserAgent {
			t.Fatalf("User-Agent = %q, want %q", got, expectedUserAgent)
		}

		handler.ServeHTTP(response, request)
	}))
}
