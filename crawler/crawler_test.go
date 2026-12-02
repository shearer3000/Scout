package crawler

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestExtractPageMetadata(t *testing.T) {
	for _, test := range []struct {
		name string
		body string
		want Page
	}{
		{
			name: "metadata and nested heading",
			body: `<title>Not the meta title</title><meta content=" Meta &amp; Title " name="TITLE"><meta name="description" content=" A description "><h1> Hello <span>world &amp; friends</span> </h1><h1>Ignored</h1><meta name="title" content="Ignored">`,
			want: Page{URL: "https://example.com/", Name: "Hello world & friends", Title: "Meta & Title", Description: "A description"},
		},
		{
			name: "missing metadata",
			body: `<title>No fallback</title><p>No heading</p>`,
			want: Page{URL: "https://example.com/"},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			got, err := extractPageMetadata(strings.NewReader(test.body), test.want.URL)
			if err != nil {
				t.Fatal(err)
			}
			if got != test.want {
				t.Fatalf("metadata = %#v, want %#v", got, test.want)
			}
		})
	}
}

func TestCrawlPageMetadata(t *testing.T) {
	requests := make(map[string]int)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requests[request.URL.Path]++
		writer.Header().Set("Content-Type", "text/html")
		switch request.URL.Path {
		case "/scope/":
			writer.Write([]byte(`<h1>Home</h1><a href="child/">Child</a><a href="child/">Duplicate</a><a href="/outside/">Outside</a><a href="image.jpg">Image</a>`))
		case "/scope/child/":
			writer.Write([]byte(`<h1>Child</h1><a href="deep/">Deep</a>`))
		case "/scope/child/deep/":
			writer.Write([]byte(`<h1>Deep</h1><a href="missing/">Missing</a>`))
		default:
			writer.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()
	var pages []Page
	_, err := (Crawler{OnPage: func(page Page) { pages = append(pages, page) }}).Crawl(context.Background(), server.URL+"/scope/")
	if err != nil {
		t.Fatal(err)
	}
	want := []Page{
		{URL: server.URL + "/scope/", Name: "Home"},
		{URL: server.URL + "/scope/child/", Name: "Child"},
		{URL: server.URL + "/scope/child/deep/", Name: "Deep"},
		{URL: server.URL + "/scope/child/deep/missing/"},
	}
	if !reflect.DeepEqual(pages, want) {
		t.Fatalf("pages = %#v, want %#v", pages, want)
	}
	if len(requests) != len(want) {
		t.Fatalf("requests = %v, want only page URLs", requests)
	}
	for pageURL, count := range requests {
		if count != 1 {
			t.Fatalf("%s requested %d times, want once", pageURL, count)
		}
	}
}

func TestCrawlURLIdentity(t *testing.T) {
	for _, test := range []struct {
		name        string
		ignoreQuery bool
		wantLinks   int
	}{
		{name: "ordinary crawl", wantLinks: 5},
		{name: "path-only scrape", ignoreQuery: true, wantLinks: 1},
	} {
		t.Run(test.name, func(t *testing.T) {
			requests := make(map[string]int)
			server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				requests[request.URL.String()]++
				writer.Header().Set("Content-Type", "text/html")
				if request.URL.Path == "/" {
					writer.Write([]byte(`<a href="child/">Child</a><a href="child/#one">One</a><a href="child/#two">Two</a><a href="child/?q=one">Query</a><a href="child/?q=two#three">Query fragment</a>`))
				}
			}))
			defer server.Close()
			var pages []Page
			result, err := (Crawler{
				IgnoreQuery: test.ignoreQuery,
				OnPage:      func(page Page) { pages = append(pages, page) },
			}).Crawl(context.Background(), server.URL+"/#seed")
			if err != nil {
				t.Fatal(err)
			}
			want := map[string]int{"/": 1, "/child/": 1}
			if !test.ignoreQuery {
				want["/child/?q=one"] = 1
				want["/child/?q=two"] = 1
			}
			if !reflect.DeepEqual(requests, want) {
				t.Fatalf("requests = %v, want %v", requests, want)
			}
			if result.PageURL != server.URL+"/" || len(result.Links) != test.wantLinks || len(pages) != len(want) {
				t.Fatalf("result = %#v, pages = %#v, want normalized seed, %d report URLs, and %d metadata records", result, pages, test.wantLinks, len(want))
			}
			for _, link := range result.Links {
				if link.StatusCode != http.StatusOK {
					t.Fatalf("link = %#v, want shared successful fetch metadata", link)
				}
			}
		})
	}
}

func TestCrawlFragmentAliasesReuseFetchedMetadata(t *testing.T) {
	requests := make(map[string]int)
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requests[request.URL.Path]++
		writer.Header().Set("Content-Type", "text/html")
		switch request.URL.Path {
		case "/":
			writer.Write([]byte(`<a href="missing/#one">One</a><a href="missing/#two">Two</a><a href="sibling/">Sibling</a>`))
		case "/sibling/":
			writer.Write([]byte(`<a href="/missing/#later">Later</a>`))
		default:
			writer.WriteHeader(http.StatusNotFound)
			writer.Write([]byte("missing"))
		}
	}))
	defer server.Close()
	result, err := Crawl(context.Background(), server.URL)
	if err != nil {
		t.Fatal(err)
	}
	if requests["/missing/"] != 1 || len(result.Links) != 4 {
		t.Fatalf("requests = %v, links = %#v, want one fetch per path and original report URLs", requests, result.Links)
	}
	byURL := result.ByURL()
	for _, fragment := range []string{"one", "two", "later"} {
		link := byURL[server.URL+"/missing/#"+fragment]
		if link.StatusCode != http.StatusNotFound || link.ResponseType != "text/html" || link.ResponseSize != 7 || !link.HasWarning() {
			t.Fatalf("link = %#v, want reused 404 response metadata", link)
		}
	}
}

func TestExtractLinks(t *testing.T) {
	baseURL, err := url.Parse("https://example.com/docs/index.html")
	if err != nil {
		t.Fatal(err)
	}

	links, err := extractLinks(strings.NewReader(`
		<html>
			<body>
				<a href="/about">About</a>
				<a href="/brochure.pdf">Brochure</a>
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
	`), baseURL, false)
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

func TestExtractLinksIncludesAnchorMediaWhenEnabled(t *testing.T) {
	baseURL, err := url.Parse("https://example.com/docs/index.html")
	if err != nil {
		t.Fatal(err)
	}

	links, err := extractLinks(strings.NewReader(`
		<html>
			<body>
				<a href="/brochure.pdf">Brochure</a>
				<a href="/image.jpg">Image</a>
			</body>
		</html>
	`), baseURL, true)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"https://example.com/brochure.pdf",
		"https://example.com/image.jpg",
	}
	if !reflect.DeepEqual(links, want) {
		t.Fatalf("links = %#v, want %#v", links, want)
	}
}

func TestExtractLinksIncludesImageURLsAndIgnoresSourceSetsWhenEnabled(t *testing.T) {
	baseURL, err := url.Parse("https://example.com/gallery/index.html")
	if err != nil {
		t.Fatal(err)
	}

	links, err := extractLinks(strings.NewReader(`
		<!doctype html>
		<html lang="en">
			<head>
				<meta charset="utf-8">
				<title>Media assets</title>
			</head>
			<body>
				<picture>
					<source type="image/webp" srcset="omarchy.png?format=webp&quality=85&width=200 200w,omarchy.png?format=webp&quality=85&width=400 400w" sizes="100cqw"/>
					<source srcset="omarchy.png?width=200 200w,omarchy.png?width=400 400w" sizes="100cqw"/>
					<img src="omarchy.png" alt="" class="o-fit__image" loading="lazy"/>
				</picture>
				<img src="quattro.png?width=1000" alt=""/>
			</body>
		</html>
	`), baseURL, true)
	if err != nil {
		t.Fatal(err)
	}

	want := []string{
		"https://example.com/gallery/omarchy.png",
		"https://example.com/gallery/quattro.png?width=1000",
	}

	if !reflect.DeepEqual(links, want) {
		t.Fatalf("links = %#v, want %#v", links, want)
	}
}

func TestExtractLinksIncludesAudioVideoURLsWhenEnabled(t *testing.T) {
	baseURL, err := url.Parse("https://example.com/gallery/index.html")
	if err != nil {
		t.Fatal(err)
	}

	document := `<html><body>
		<video><source src="/media/oidfpw1u/websiteheader_1080p.mp4#t=1" type="video/mp4"></video>
		<video src="clip.webm"></video>
		<audio><source src="sound.mp3" type="audio/mpeg"></audio>
		<audio src="/media/sound.wav"></audio>
		<picture><source srcset="ignored.webp 200w"><img src="poster.jpg"></picture>
	</body></html>`
	for _, includeMedia := range []bool{false, true} {
		links, err := extractLinks(strings.NewReader(document), baseURL, includeMedia)
		if err != nil {
			t.Fatal(err)
		}
		var want []string
		if includeMedia {
			want = []string{
				"https://example.com/media/oidfpw1u/websiteheader_1080p.mp4#t=1",
				"https://example.com/gallery/clip.webm",
				"https://example.com/gallery/sound.mp3",
				"https://example.com/media/sound.wav",
				"https://example.com/gallery/poster.jpg",
			}
		}
		if len(links) != len(want) || (includeMedia && !reflect.DeepEqual(links, want)) {
			t.Fatalf("includeMedia = %t: links = %#v, want %#v", includeMedia, links, want)
		}
	}
}

func TestExtractLinksSkipsImageURLsWhenMediaExcluded(t *testing.T) {
	baseURL, err := url.Parse("https://example.com/gallery/index.html")
	if err != nil {
		t.Fatal(err)
	}

	links, err := extractLinks(strings.NewReader(`
		<!doctype html>
		<html lang="en">
			<head>
				<meta charset="utf-8">
				<title>Media assets</title>
			</head>
			<body>
				<picture>
					<source srcset="omarchy.png?width=200 200w,omarchy.png?width=400 400w" sizes="100cqw"/>
					<img src="omarchy.png" alt="" class="o-fit__image" loading="lazy"/>
				</picture>
			</body>
		</html>
	`), baseURL, false)
	if err != nil {
		t.Fatal(err)
	}

	if len(links) != 0 {
		t.Fatalf("links = %#v, want no links when media is disabled", links)
	}
}

func TestLinkResultHasWarningForNonSuccessStatusCode(t *testing.T) {
	link := LinkResult{StatusCode: 404, ResponseTime: 10 * time.Millisecond}
	if !link.HasWarning() {
		t.Fatal("HasWarning() = false, want true for non-success status code")
	}
}

func TestLinkResultHasWarningForSlowResponse(t *testing.T) {
	link := LinkResult{StatusCode: 200, ResponseTime: defaultTimeThreshold + time.Millisecond}
	setLinkWarningFlags(&link)
	if !link.HasWarning() {
		t.Fatal("HasWarning() = false, want true for slow response")
	}
}

func TestLinkResultHasSlowWarning(t *testing.T) {
	link := LinkResult{Slow: true}
	if !link.HasSlowWarning() {
		t.Fatal("HasSlowWarning() = false, want true when flagged slow")
	}

	link = LinkResult{}
	if link.HasSlowWarning() {
		t.Fatal("HasSlowWarning() = true, want false when not flagged slow")
	}
}

func TestLinkResultHasWarningForOversizeResponse(t *testing.T) {
	link := LinkResult{URL: "https://example.com/video.mp4", StatusCode: 200, ResponseSize: defaultSizeThresholdKB*10240 + 1}
	setLinkWarningFlags(&link)
	if !link.HasWarning() {
		t.Fatal("HasWarning() = false, want true for response over extension size threshold")
	}
}

func TestLinkResultHasOversizeWarning(t *testing.T) {
	link := LinkResult{Oversize: true}
	if !link.HasOversizeWarning() {
		t.Fatal("HasOversizeWarning() = false, want true when flagged oversize")
	}

	link = LinkResult{}
	if link.HasOversizeWarning() {
		t.Fatal("HasOversizeWarning() = true, want false when not flagged oversize")
	}
}

func TestLinkResultHasWarningForOversizeSourceSetWidthResponse(t *testing.T) {
	link := LinkResult{URL: "https://example.com/image.png?width=200", SourceSetWidth: 200, StatusCode: 200, ResponseSize: 100*1024 + 1}
	setLinkWarningFlags(&link)
	if !link.HasWarning() {
		t.Fatal("HasWarning() = false, want true for response over image breakpoint size threshold")
	}
}

func TestLinkResultHasWarningIgnoresSourceSetWidthResponseAtSizeThreshold(t *testing.T) {
	link := LinkResult{URL: "https://example.com/image.png?width=400", SourceSetWidth: 400, StatusCode: 200, ResponseSize: 150 * 1024}
	setLinkWarningFlags(&link)
	if link.HasWarning() {
		t.Fatal("HasWarning() = true, want false for source set response at width size threshold")
	}
}

func TestLinkResultHasWarningForOversizeImageBreakpointWidthResponse(t *testing.T) {
	link := LinkResult{URL: "https://example.com/image.png?width=200", StatusCode: 200, ResponseSize: 100*1024 + 1}
	setLinkWarningFlags(&link)
	if !link.HasWarning() {
		t.Fatal("HasWarning() = false, want true for image response over breakpoint width size threshold")
	}
}

func TestLinkResultHasWarningIgnoresNonImageBreakpointWidthResponse(t *testing.T) {
	link := LinkResult{URL: "https://example.com/video.mp4?width=200", StatusCode: 200, ResponseSize: 100*1024 + 1}
	setLinkWarningFlags(&link)
	if link.HasWarning() {
		t.Fatal("HasWarning() = true, want false when width query is not on an image URL")
	}
}

func TestLinkResultHasWarningIgnoresResponseAtSizeThreshold(t *testing.T) {
	link := LinkResult{URL: "https://example.com/video.mp4", StatusCode: 200, ResponseSize: defaultSizeThresholdKB * 1024}
	setLinkWarningFlags(&link)
	if link.HasWarning() {
		t.Fatal("HasWarning() = true, want false for response at extension size threshold")
	}
}

func TestLinkResultHasWarningIgnoresFastSuccess(t *testing.T) {
	link := LinkResult{StatusCode: 204, ResponseTime: defaultTimeThreshold}
	if link.HasWarning() {
		t.Fatal("HasWarning() = true, want false for success at threshold")
	}
}

func TestLinkResultHasWarningForError(t *testing.T) {
	link := LinkResult{Err: errors.New("boom")}
	if !link.HasWarning() {
		t.Fatal("HasWarning() = false, want true for link error")
	}
}

func TestCrawlResultWarnings(t *testing.T) {
	result := CrawlResult{Links: []LinkResult{
		{URL: "https://example.com/ok", StatusCode: 200, ResponseTime: 10 * time.Millisecond},
		{URL: "https://example.com/missing", StatusCode: 404, ResponseTime: 10 * time.Millisecond},
		{URL: "https://example.com/slow", StatusCode: 200, ResponseTime: defaultTimeThreshold + time.Millisecond, Slow: true},
	}}

	warnings := result.Warnings()
	wantURLs := []string{"https://example.com/missing", "https://example.com/slow"}
	if len(warnings) != len(wantURLs) {
		t.Fatalf("len(Warnings()) = %d, want %d", len(warnings), len(wantURLs))
	}
	for index, wantURL := range wantURLs {
		if warnings[index].URL != wantURL {
			t.Fatalf("Warnings()[%d].URL = %q, want %q", index, warnings[index].URL, wantURL)
		}
	}
}

func TestSummarizeStatusCodes(t *testing.T) {
	links := []LinkResult{
		{StatusCode: 200},
		{StatusCode: 204},
		{StatusCode: 301},
		{StatusCode: 404},
		{StatusCode: 418},
		{StatusCode: 500},
		{StatusCode: 0, Err: errors.New("boom")},
	}

	got := SummarizeStatusCodes(links)
	want := StatusSummary{TwoXX: 2, ThreeXX: 1, FourXX: 2, FiveXX: 1, Other: 1}
	if got != want {
		t.Fatalf("SummarizeStatusCodes() = %#v, want %#v", got, want)
	}
}

func TestCrawlResultStatusSummary(t *testing.T) {
	result := CrawlResult{Links: []LinkResult{
		{StatusCode: 200},
		{StatusCode: 404},
	}}

	got := result.StatusSummary()
	want := StatusSummary{TwoXX: 1, FourXX: 1}
	if got != want {
		t.Fatalf("StatusSummary() = %#v, want %#v", got, want)
	}
}

func TestStatusSummaryIncludesSlowAndOversize(t *testing.T) {
	result := CrawlResult{Links: []LinkResult{
		{URL: "https://example.com/ok", StatusCode: 200, ResponseTime: time.Millisecond},
		{URL: "https://example.com/slow", StatusCode: 200, ResponseTime: defaultTimeThreshold + time.Millisecond, Slow: true},
		{URL: "https://example.com/video.mp4", StatusCode: 200, ResponseSize: defaultSizeThresholdKB*10240 + 1, Oversize: true},
	}}

	got := result.StatusSummary()
	want := StatusSummary{TwoXX: 3, TotalSlow: 1, TotalOversize: 1}
	if got != want {
		t.Fatalf("StatusSummary() = %#v, want %#v", got, want)
	}
}

func TestCrawlReturnsStructuredResults(t *testing.T) {
	server := newSampleServer(t, "structured", DefaultUserAgent)
	defer server.Close()

	result, err := Crawler{}.Crawl(context.Background(), server.URL)
	if err != nil {
		t.Fatal(err)
	}

	if result.PageURL != server.URL+"/" {
		t.Fatalf("PageURL = %q, want %q", result.PageURL, server.URL+"/")
	}
	if result.Duration <= 0 {
		t.Fatalf("Duration = %s, want positive duration", result.Duration)
	}

	wantStatusCodes := map[string]int{
		server.URL + "/ok":      200,
		server.URL + "/missing": 404,
	}
	wantResponseTypes := map[string]string{
		server.URL + "/ok":      "text/html",
		server.URL + "/missing": "text/plain",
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
		if link.ResponseSize <= 0 {
			t.Fatalf("ResponseSize for %s = %d, want positive size", link.URL, link.ResponseSize)
		}
	}

	byURL := result.ByURL()
	if len(byURL) != len(result.Links) {
		t.Fatalf("len(ByURL()) = %d, want %d", len(byURL), len(result.Links))
	}
	if _, ok := byURL[server.URL+"/cdn-cgi/challenge-platform/h/g/example"]; ok {
		t.Fatalf("ignored /cdn-cgi link was included in crawl results")
	}
	if _, ok := byURL[server.URL+"/brochure.pdf"]; ok {
		t.Fatalf("asset link was included in crawl results by default")
	}
}

func TestCrawlReportsForbiddenSeedResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, _ *http.Request) {
		http.Error(response, "Forbidden", http.StatusForbidden)
	}))
	defer server.Close()

	result, err := Crawl(context.Background(), server.URL)
	if err != nil {
		t.Fatal(err)
	}

	warnings := result.Warnings()
	if len(warnings) != 1 {
		t.Fatalf("len(Warnings()) = %d, want 1", len(warnings))
	}
	if warnings[0].URL != server.URL+"/" {
		t.Fatalf("warning URL = %q, want %q", warnings[0].URL, server.URL+"/")
	}
	if warnings[0].StatusCode != http.StatusForbidden {
		t.Fatalf("warning StatusCode = %d, want %d", warnings[0].StatusCode, http.StatusForbidden)
	}
}

func TestResponseMediaType(t *testing.T) {
	tests := []struct {
		name        string
		contentType string
		want        string
	}{
		{name: "parameters", contentType: "text/html; charset=utf-8", want: "text/html"},
		{name: "case", contentType: "IMAGE/PNG", want: "image/png"},
		{name: "missing", want: ""},
		{name: "malformed", contentType: "text/html; charset", want: ""},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			response := &http.Response{Header: make(http.Header)}
			response.Header.Set("Content-Type", test.contentType)

			if got := responseMediaType(response); got != test.want {
				t.Fatalf("responseMediaType() = %q, want %q", got, test.want)
			}
		})
	}
}

func TestCrawlReportsProgress(t *testing.T) {
	server := newSampleServer(t, "structured", "")
	defer server.Close()

	var progressEvents []Progress
	_, err := Crawler{
		Media: true,
		OnProgress: func(progress Progress) {
			progressEvents = append(progressEvents, progress)
		},
	}.Crawl(context.Background(), server.URL)
	if err != nil {
		t.Fatal(err)
	}

	if len(progressEvents) == 0 {
		t.Fatal("no progress events reported")
	}

	foundQueuedLinks := false
	for _, progress := range progressEvents {
		if progress.Found == 3 && progress.Queued == 3 {
			foundQueuedLinks = true
		}
	}
	if !foundQueuedLinks {
		t.Fatalf("progress events = %#v, want event with discovered queued links", progressEvents)
	}

	last := progressEvents[len(progressEvents)-1]
	if last.Checked != 4 {
		t.Fatalf("last Checked = %d, want 4", last.Checked)
	}
	if last.Queued != 0 {
		t.Fatalf("last Queued = %d, want 0", last.Queued)
	}
	if last.Found != 3 {
		t.Fatalf("last Found = %d, want 3", last.Found)
	}
}

func TestCrawlReportsUniqueQueuedProgress(t *testing.T) {
	server := newSampleServer(t, "traversal", "")
	defer server.Close()

	var progressEvents []Progress
	result, err := Crawler{
		OnProgress: func(progress Progress) {
			progressEvents = append(progressEvents, progress)
		},
	}.Crawl(context.Background(), server.URL)
	if err != nil {
		t.Fatal(err)
	}

	if len(progressEvents) == 0 {
		t.Fatal("no progress events reported")
	}

	for _, progress := range progressEvents {
		uniqueUnvisitedLinks := progress.Found - progress.Checked + 1
		if progress.Queued > uniqueUnvisitedLinks {
			t.Fatalf("progress Queued = %d, want at most %d for event %#v", progress.Queued, uniqueUnvisitedLinks, progress)
		}
	}

	last := progressEvents[len(progressEvents)-1]
	if last.Checked != len(result.Links)+1 {
		t.Fatalf("last Checked = %d, want %d", last.Checked, len(result.Links)+1)
	}
	if last.Queued != 0 {
		t.Fatalf("last Queued = %d, want 0", last.Queued)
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
		server.URL + "/a/a2",
		server.URL + "/a/a2/a3",
		server.URL + "/b",
		server.URL + "/b/b2",
		server.URL + "/b/b2/b3",
		server.URL + "/b/b2/b3/b4",
		server.URL + "/c",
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

func TestCrawlStaysAtOrBelowSeedPath(t *testing.T) {
	server := newSampleServer(t, "traversal", "")
	defer server.Close()

	result, err := Crawl(context.Background(), server.URL+"/a")
	if err != nil {
		t.Fatal(err)
	}

	if result.PageURL != server.URL+"/a/" {
		t.Fatalf("PageURL = %q, want %q", result.PageURL, server.URL+"/a/")
	}

	gotLinks := result.ByURL()
	wantLinks := []string{
		server.URL + "/a/a2",
		server.URL + "/a/a2/a3",
	}

	if len(gotLinks) != len(wantLinks) {
		t.Fatalf("len(Links) = %d, want %d", len(gotLinks), len(wantLinks))
	}

	for _, want := range wantLinks {
		if _, ok := gotLinks[want]; !ok {
			t.Fatalf("missing in-scope link %q", want)
		}
	}

	outsideScopeLinks := []string{
		server.URL + "/",
		server.URL + "/b",
		server.URL + "/c",
	}
	for _, outside := range outsideScopeLinks {
		if _, ok := gotLinks[outside]; ok {
			t.Fatalf("out-of-scope link %q was included", outside)
		}
	}
}

func TestCrawlSeedPathScopeAppliesOnlyToAnchorLinks(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/about/":
			response.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = response.Write([]byte(`<html><body><a href="/media/brochure.pdf">Brochure</a><picture><img src="/media/hero.jpg" alt="Hero"></picture><img src="/media/logo.svg" alt="Logo"></body></html>`))
		case "/media/hero.jpg":
			response.Header().Set("Content-Type", "image/jpeg")
			_, _ = response.Write([]byte("jpg"))
		case "/media/logo.svg":
			response.Header().Set("Content-Type", "image/svg+xml")
			_, _ = response.Write([]byte("svg"))
		default:
			http.NotFound(response, request)
		}
	}))
	defer server.Close()

	result, err := Crawler{Media: true}.Crawl(context.Background(), server.URL+"/about/")
	if err != nil {
		t.Fatal(err)
	}

	byURL := result.ByURL()
	anchorURL := server.URL + "/media/brochure.pdf"
	pictureImageURL := server.URL + "/media/hero.jpg"
	imageURL := server.URL + "/media/logo.svg"

	if _, ok := byURL[anchorURL]; ok {
		t.Fatalf("out-of-scope anchor URL %q was included", anchorURL)
	}
	if _, ok := byURL[pictureImageURL]; !ok {
		t.Fatalf("out-of-seed-path picture image URL %q was not included", pictureImageURL)
	}
	if _, ok := byURL[imageURL]; !ok {
		t.Fatalf("out-of-seed-path image URL %q was not included", imageURL)
	}
}

func TestIsInScope(t *testing.T) {
	scopeURL, err := url.Parse("https://example.com/nzreo/")
	if err != nil {
		t.Fatal(err)
	}

	testCases := []struct {
		name   string
		rawURL string
		wantIn bool
	}{
		{name: "same path", rawURL: "https://example.com/nzreo", wantIn: true},
		{name: "descendant path", rawURL: "https://example.com/nzreo/listings", wantIn: true},
		{name: "query under path", rawURL: "https://example.com/nzreo/?page=2", wantIn: true},
		{name: "parent path", rawURL: "https://example.com/", wantIn: false},
		{name: "sibling path", rawURL: "https://example.com/nzreo-archive", wantIn: false},
		{name: "different host", rawURL: "https://other.example.com/nzreo/", wantIn: false},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			linkURL, err := url.Parse(testCase.rawURL)
			if err != nil {
				t.Fatalf("url.Parse(%q) returned error: %v", testCase.rawURL, err)
			}

			gotInScope := isInScope(linkURL, scopeURL)
			if gotInScope != testCase.wantIn {
				t.Fatalf("isInScope(%q) = %t, want %t", testCase.rawURL, gotInScope, testCase.wantIn)
			}
		})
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

func TestCrawlAdoptsFinalURLAsScopeAfterSeedRedirect(t *testing.T) {
	childRequests := 0
	canonicalServer := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/":
			response.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = response.Write([]byte(`<html><body><a href="/child">Child</a></body></html>`))
		case "/child":
			childRequests++
			response.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = response.Write([]byte(`<html><body>Child</body></html>`))
		default:
			http.NotFound(response, request)
		}
	}))
	defer canonicalServer.Close()

	seedServer := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		http.Redirect(response, request, canonicalServer.URL+"/", http.StatusMovedPermanently)
	}))
	defer seedServer.Close()

	result, err := Crawler{}.Crawl(context.Background(), seedServer.URL)
	if err != nil {
		t.Fatal(err)
	}

	childURL := canonicalServer.URL + "/child"
	if _, ok := result.ByURL()[childURL]; !ok {
		t.Fatalf("canonical child URL %q was not included", childURL)
	}
	if childRequests != 1 {
		t.Fatalf("canonical child request count = %d, want 1", childRequests)
	}
}

func TestCrawlResolvesLinksAgainstFinalURLAfterCrossDomainRedirect(t *testing.T) {
	foreignChildRequests := 0
	externalServer := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		response.Header().Set("Content-Type", "text/html; charset=utf-8")
		_, _ = response.Write([]byte(`<html><body><a href="/foreign-child">Foreign child</a></body></html>`))
	}))
	defer externalServer.Close()

	internalServer := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/":
			response.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = response.Write([]byte(`<html><body><a href="/redirect">Redirect</a></body></html>`))
		case "/redirect":
			http.Redirect(response, request, externalServer.URL+"/destination", http.StatusFound)
		case "/foreign-child":
			foreignChildRequests++
			http.NotFound(response, request)
		default:
			http.NotFound(response, request)
		}
	}))
	defer internalServer.Close()

	result, err := Crawler{}.Crawl(context.Background(), internalServer.URL)
	if err != nil {
		t.Fatal(err)
	}

	if _, ok := result.ByURL()[internalServer.URL+"/foreign-child"]; ok {
		t.Fatal("cross-domain redirect body produced a link on the crawl domain")
	}
	if foreignChildRequests != 0 {
		t.Fatalf("foreign child path requested on crawl domain %d times, want 0", foreignChildRequests)
	}
}

func TestCrawlDoesNotExtractLinksFromNotFoundResponses(t *testing.T) {
	childRequests := 0
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/":
			response.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = response.Write([]byte(`<html><body><a href="/missing">Missing</a><a href="/redirect-missing">Redirect missing</a></body></html>`))
		case "/missing":
			response.Header().Set("Content-Type", "text/html; charset=utf-8")
			response.WriteHeader(http.StatusNotFound)
			_, _ = response.Write([]byte(`<html><body><a href="/missing-child">Missing child</a></body></html>`))
		case "/redirect-missing":
			http.Redirect(response, request, "/final-missing", http.StatusFound)
		case "/final-missing":
			response.Header().Set("Content-Type", "text/html; charset=utf-8")
			response.WriteHeader(http.StatusNotFound)
			_, _ = response.Write([]byte(`<html><body><a href="/redirect-child">Redirect child</a></body></html>`))
		case "/missing-child", "/redirect-child":
			childRequests++
			response.WriteHeader(http.StatusOK)
		default:
			http.NotFound(response, request)
		}
	}))
	defer server.Close()

	result, err := Crawler{}.Crawl(context.Background(), server.URL)
	if err != nil {
		t.Fatal(err)
	}

	byURL := result.ByURL()
	for _, failedURL := range []string{server.URL + "/missing", server.URL + "/redirect-missing"} {
		link, ok := byURL[failedURL]
		if !ok {
			t.Fatalf("failed URL %q was not included in crawl results", failedURL)
		}
		if link.StatusCode != http.StatusNotFound {
			t.Fatalf("status for %q = %d, want %d", failedURL, link.StatusCode, http.StatusNotFound)
		}
	}
	for _, childURL := range []string{server.URL + "/missing-child", server.URL + "/redirect-child"} {
		if _, ok := byURL[childURL]; ok {
			t.Fatalf("non-2xx response body produced child link %q", childURL)
		}
	}
	if childRequests != 0 {
		t.Fatalf("child request count = %d, want 0", childRequests)
	}
}

func TestCrawlIncludesMediaWithoutDeepCrawlingMedia(t *testing.T) {
	assetRequests := 0
	childRequests := 0

	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/":
			response.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = response.Write([]byte(`<html><body><a href="/asset.pdf">Asset</a></body></html>`))
		case "/asset.pdf":
			assetRequests++
			// This intentionally returns HTML to ensure crawler logic, not content type, prevents deep crawling.
			response.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = response.Write([]byte(`<html><body><a href="/asset-child">Child</a></body></html>`))
		case "/asset-child":
			childRequests++
			response.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = response.Write([]byte(`<html><body>child</body></html>`))
		default:
			http.NotFound(response, request)
		}
	}))
	defer server.Close()

	result, err := Crawler{Media: true}.Crawl(context.Background(), server.URL)
	if err != nil {
		t.Fatal(err)
	}

	byURL := result.ByURL()
	assetURL := server.URL + "/asset.pdf"
	if _, ok := byURL[assetURL]; !ok {
		t.Fatalf("asset URL %q was not included in crawl results", assetURL)
	}
	if _, ok := byURL[server.URL+"/asset-child"]; ok {
		t.Fatalf("asset child URL was discovered, asset links should not be deep crawled")
	}
	if assetRequests != 1 {
		t.Fatalf("asset request count = %d, want 1", assetRequests)
	}
	if childRequests != 0 {
		t.Fatalf("asset child request count = %d, want 0", childRequests)
	}
}

func TestCrawlIncludesVideoSourceWithoutDeepCrawlingMedia(t *testing.T) {
	assetRequests := 0
	childRequests := 0
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/about/":
			response.Header().Set("Content-Type", "text/html")
			_, _ = response.Write([]byte(`<html><body><video>
				<source src="/media/oidfpw1u/websiteheader_1080p.mp4#t=1" type="video/mp4">
				<source src="https://other.example.com/external.mp4" type="video/mp4">
			</video></body></html>`))
		case "/media/oidfpw1u/websiteheader_1080p.mp4":
			assetRequests++
			if request.URL.Fragment != "" || strings.Contains(request.RequestURI, "#") {
				t.Errorf("fragment was sent in request: %q", request.RequestURI)
			}
			response.Header().Set("Content-Type", "text/html")
			_, _ = response.Write([]byte(`<html><body><a href="/about/child">Child</a></body></html>`))
		case "/about/child":
			childRequests++
		default:
			http.NotFound(response, request)
		}
	}))
	defer server.Close()

	for _, includeMedia := range []bool{false, true} {
		result, err := (Crawler{Media: includeMedia}).Crawl(context.Background(), server.URL+"/about/")
		if err != nil {
			t.Fatal(err)
		}
		byURL := result.ByURL()
		assetURL := server.URL + "/media/oidfpw1u/websiteheader_1080p.mp4#t=1"
		asset, found := byURL[assetURL]
		if found != includeMedia {
			t.Fatalf("includeMedia = %t: video source found = %t", includeMedia, found)
		}
		if includeMedia && asset.StatusCode != http.StatusOK {
			t.Fatalf("video status = %d, want 200", asset.StatusCode)
		}
		if _, found := byURL["https://other.example.com/external.mp4"]; found {
			t.Fatal("external video source was included")
		}
		if _, found := byURL[server.URL+"/about/child"]; found {
			t.Fatal("video source was deep crawled")
		}
	}
	if assetRequests != 1 || childRequests != 0 {
		t.Fatalf("asset requests = %d, child requests = %d, want 1 and 0", assetRequests, childRequests)
	}
}

func TestCrawlRemembersImageWidthForWarnings(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/":
			response.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = response.Write([]byte(`<html><body><img src="/image.png?width=200" alt="Image"></body></html>`))
		case "/image.png":
			response.Header().Set("Content-Type", "image/png")
			_, _ = response.Write([]byte(strings.Repeat("x", 100*1024+1)))
		default:
			http.NotFound(response, request)
		}
	}))
	defer server.Close()

	result, err := Crawler{Media: true}.Crawl(context.Background(), server.URL)
	if err != nil {
		t.Fatal(err)
	}

	assetURL := server.URL + "/image.png?width=200"
	assetLink, ok := result.ByURL()[assetURL]
	if !ok {
		t.Fatalf("asset URL %q was not included in crawl results", assetURL)
	}
	if assetLink.SourceSetWidth != 200 {
		t.Fatalf("SourceSetWidth = %d, want 200", assetLink.SourceSetWidth)
	}
	if !assetLink.Oversize {
		t.Fatal("Oversize = false, want true for crawled image over breakpoint size threshold")
	}

	warnings := result.Warnings()
	if len(warnings) != 1 || warnings[0].URL != assetURL {
		t.Fatalf("Warnings() = %#v, want only %q", warnings, assetURL)
	}
}

func TestCrawlMultiSegmentSeedIncludesDeepTraversalWhenNotSingle(t *testing.T) {
	relatedRequests := 0
	grandchildRequests := 0
	heroRequests := 0

	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/articles/post/":
			response.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = response.Write([]byte(`<html><body><a href="/articles/post/related/">Related</a><img src="/articles/post/hero.jpg" alt="Hero"></body></html>`))
		case "/articles/post/related/":
			relatedRequests++
			response.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = response.Write([]byte(`<html><body><a href="/articles/post/related/grandchild/">Grandchild</a></body></html>`))
		case "/articles/post/related/grandchild/":
			grandchildRequests++
			response.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = response.Write([]byte(`<html><body>Grandchild</body></html>`))
		case "/articles/post/hero.jpg":
			heroRequests++
			response.Header().Set("Content-Type", "image/jpeg")
			_, _ = response.Write([]byte("jpg"))
		default:
			http.NotFound(response, request)
		}
	}))
	defer server.Close()

	result, err := Crawler{Media: true}.Crawl(context.Background(), server.URL+"/articles/post/")
	if err != nil {
		t.Fatal(err)
	}

	byURL := result.ByURL()
	relatedURL := server.URL + "/articles/post/related/"
	heroURL := server.URL + "/articles/post/hero.jpg"
	grandchildURL := server.URL + "/articles/post/related/grandchild/"

	if _, ok := byURL[relatedURL]; !ok {
		t.Fatalf("related URL %q was not included in crawl results", relatedURL)
	}
	if _, ok := byURL[heroURL]; !ok {
		t.Fatalf("hero URL %q was not included in crawl results", heroURL)
	}
	if _, ok := byURL[grandchildURL]; !ok {
		t.Fatalf("grandchild URL %q was not included in crawl results", grandchildURL)
	}

	if relatedRequests != 1 {
		t.Fatalf("related request count = %d, want 1", relatedRequests)
	}
	if heroRequests != 1 {
		t.Fatalf("hero request count = %d, want 1", heroRequests)
	}
	if grandchildRequests != 1 {
		t.Fatalf("grandchild request count = %d, want 1", grandchildRequests)
	}
}

func TestCrawlSingleReportsSeedAndDiscoveredLinksWithoutFollowing(t *testing.T) {
	directRequests := 0
	heroRequests := 0
	grandchildRequests := 0

	server := httptest.NewServer(http.HandlerFunc(func(response http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/landing/":
			response.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = response.Write([]byte(`<html><body><a href="/landing/direct/">Direct</a><img src="/landing/hero.jpg" alt="Hero"></body></html>`))
		case "/landing/direct/":
			directRequests++
			response.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = response.Write([]byte(`<html><body><a href="/landing/direct/deeper/">Deeper</a>Direct</body></html>`))
		case "/landing/direct/deeper/":
			grandchildRequests++
			response.Header().Set("Content-Type", "text/html; charset=utf-8")
			_, _ = response.Write([]byte(`<html><body>Deeper</body></html>`))
		case "/landing/hero.jpg":
			heroRequests++
			response.Header().Set("Content-Type", "image/jpeg")
			_, _ = response.Write([]byte("jpg"))
		default:
			http.NotFound(response, request)
		}
	}))
	defer server.Close()

	var processedPages []string
	result, err := (Crawler{Media: true, Single: true, OnPage: func(page Page) {
		processedPages = append(processedPages, page.URL)
	}}).Crawl(context.Background(), server.URL+"/landing/")
	if err != nil {
		t.Fatal(err)
	}

	seedURL := server.URL + "/landing/"
	if !reflect.DeepEqual(processedPages, []string{seedURL}) {
		t.Fatalf("processed pages = %#v, want only %q", processedPages, seedURL)
	}
	if result.PageURL != seedURL {
		t.Fatalf("PageURL = %q, want %q", result.PageURL, seedURL)
	}
	if len(result.Links) != 3 {
		t.Fatalf("len(Links) = %d, want 3", len(result.Links))
	}
	if result.Links[0].URL != seedURL {
		t.Fatalf("Links[0].URL = %q, want %q", result.Links[0].URL, seedURL)
	}
	if result.Links[0].StatusCode != http.StatusOK {
		t.Fatalf("Links[0].StatusCode = %d, want %d", result.Links[0].StatusCode, http.StatusOK)
	}

	byURL := result.ByURL()
	directURL := server.URL + "/landing/direct/"
	heroURL := server.URL + "/landing/hero.jpg"

	if _, ok := byURL[directURL]; !ok {
		t.Fatalf("direct URL %q was not included in single crawl results", directURL)
	}
	if _, ok := byURL[heroURL]; !ok {
		t.Fatalf("hero URL %q was not included in single crawl results", heroURL)
	}
	if byURL[directURL].StatusCode != http.StatusOK {
		t.Fatalf("direct URL status = %d, want %d", byURL[directURL].StatusCode, http.StatusOK)
	}
	if byURL[heroURL].StatusCode != http.StatusOK {
		t.Fatalf("hero URL status = %d, want %d", byURL[heroURL].StatusCode, http.StatusOK)
	}

	if directRequests != 1 {
		t.Fatalf("direct request count = %d, want 1", directRequests)
	}
	if heroRequests != 1 {
		t.Fatalf("hero request count = %d, want 1", heroRequests)
	}
	if grandchildRequests != 0 {
		t.Fatalf("grandchild request count = %d, want 0", grandchildRequests)
	}
}

func TestCrawlFiltersMediaByExtensions(t *testing.T) {
	var requested []string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requested = append(requested, request.URL.Path)
		switch request.URL.Path {
		case "/":
			writer.Header().Set("Content-Type", "text/html")
			_, _ = writer.Write([]byte(`<html><body>
				<a href="/products/">Products</a>
				<a href="/files/spec.pdf">Spec</a>
				<a href="/files/brochure.docx">Brochure</a>
				<img src="/images/logo.png">
				<img src="/images/hero.jpg">
				<video><source src="/video/intro.mp4"></video>
			</body></html>`))
		case "/products/":
			writer.Header().Set("Content-Type", "text/html")
			_, _ = writer.Write([]byte(`<html><body>
				<a href="/files/CATALOG.PDF?v=2">Catalog</a>
				<a href="/files/sheet.xlsx">Sheet</a>
			</body></html>`))
		case "/files/spec.pdf", "/files/CATALOG.PDF":
			writer.Header().Set("Content-Type", "application/pdf")
			_, _ = writer.Write([]byte("%PDF-1.4"))
		case "/images/logo.png":
			writer.Header().Set("Content-Type", "image/png")
			_, _ = writer.Write([]byte("png"))
		default:
			writer.WriteHeader(http.StatusOK)
		}
	}))
	defer server.Close()

	t.Run("pdf extension filter skips non-pdf assets while crawling html pages", func(t *testing.T) {
		requested = nil
		result, err := (Crawler{
			MediaExtensions: []string{"pdf"},
		}).Crawl(context.Background(), server.URL)
		if err != nil {
			t.Fatalf("Crawl() error = %v", err)
		}

		byURL := result.ByURL()
		for _, want := range []string{
			server.URL + "/products/",
			server.URL + "/files/spec.pdf",
			server.URL + "/files/CATALOG.PDF?v=2",
		} {
			if _, ok := byURL[want]; !ok {
				t.Fatalf("missing expected URL %q in %v", want, byURL)
			}
		}
		for _, skipped := range []string{"/files/brochure.docx", "/files/sheet.xlsx", "/images/logo.png", "/images/hero.jpg", "/video/intro.mp4"} {
			for _, reqPath := range requested {
				if reqPath == skipped {
					t.Fatalf("unexpected request for filtered asset %q", skipped)
				}
			}
		}
	})

	t.Run("image extension filter applies to media tags", func(t *testing.T) {
		requested = nil
		result, err := (Crawler{
			MediaExtensions: []string{".PNG"},
		}).Crawl(context.Background(), server.URL)
		if err != nil {
			t.Fatalf("Crawl() error = %v", err)
		}

		byURL := result.ByURL()
		if _, ok := byURL[server.URL+"/images/logo.png"]; !ok {
			t.Fatalf("missing expected png URL in %v", byURL)
		}
		for _, skipped := range []string{"/images/hero.jpg", "/files/spec.pdf", "/files/CATALOG.PDF", "/video/intro.mp4"} {
			for _, reqPath := range requested {
				if reqPath == skipped {
					t.Fatalf("unexpected request for filtered asset %q", skipped)
				}
			}
		}
	})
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
