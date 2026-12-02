package main

import (
	"encoding/csv"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"scout/crawler"
)

func TestScrapePages(t *testing.T) {
	got, err := scrapePages([]crawler.Page{
		{URL: "https://example.com/z/", Name: "Z"},
		{URL: "https://example.com"},
		{URL: "https://example.com?sub-range=root"},
		{URL: "https://example.com/a%20b/?q=hello%20world#section", Name: "Encoded"},
		{URL: "https://example.com/z/", Name: "Z"},
		{URL: "https://example.com/z/?sub-range=first", Name: "First"},
		{URL: "https://example.com/z/?sub-range=second", Name: "Second"},
		{URL: "https://example.com/z/?", Name: "Z"},
		{URL: "https://example.com/z/#fragment"},
	})
	if err != nil {
		t.Fatal(err)
	}
	want := []crawler.Page{
		{URL: "/"},
		{URL: "/a%20b/", Name: "Encoded"},
		{URL: "/z/", Name: "Z"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("scrapePages() = %#v, want %#v", got, want)
	}
}

func TestScrapeCLI(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.URL.RawQuery != "" {
			t.Errorf("scrape fetched query variant: %s", request.URL)
			writer.WriteHeader(http.StatusNotFound)
			return
		}
		writer.Header().Set("Content-Type", "text/html")
		switch request.URL.Path {
		case "/scope/":
			writer.Write([]byte(`<meta name="title" content="Home title"><meta name="description" content="Home description"><h1>Home <span>&amp; friends</span></h1><a href="child/">Child</a><a href="child/">Duplicate</a><a href="child/#section">Fragment</a><a href="child/?sub-range=first">First variant</a><a href="child/?sub-range=second">Second variant</a><a href="image.jpg">Image</a><a href="/outside/">Outside</a>`))
		case "/scope/child/":
			writer.Write([]byte(`<title>No fallback</title><h1>Child</h1><a href="deep/">Deep</a>`))
		case "/scope/child/deep/":
			writer.Write([]byte(`<p>No metadata</p>`))
		default:
			t.Errorf("unexpected request: %s", request.URL.Path)
			writer.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	binary := filepath.Join(t.TempDir(), "scout.exe")
	build := exec.Command("go", "build", "-o", binary, ".")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build failed: %v\n%s", err, output)
	}
	for _, single := range []bool{false, true} {
		name := "recursive"
		if single {
			name = "single"
		}
		t.Run(name, func(t *testing.T) {
			args := []string{"--scrape", "--media", "--list", "--progress=false"}
			if single {
				args = append(args, "--single")
			}
			args = append(args, server.URL+"/scope?sub-range=seed#section")
			command := exec.Command(binary, args...)
			command.Dir = t.TempDir()
			var stdout, stderr strings.Builder
			command.Stdout = &stdout
			command.Stderr = &stderr
			before := time.Now().Format("2006-Jan-02T1504") + "-scrape.json"
			if err := command.Run(); err != nil {
				t.Fatalf("scrape failed: %v\n%s", err, stderr.String())
			}
			after := time.Now().Format("2006-Jan-02T1504") + "-scrape.json"
			filename := strings.TrimSpace(stdout.String())
			if filename != before && filename != after {
				t.Fatalf("filename = %q, want %q or %q", filename, before, after)
			}
			if stderr.Len() != 0 {
				t.Fatalf("stderr = %q, want no crawl logs", stderr.String())
			}
			assertLifecycleLogs(t, command.Dir)
			data, err := os.ReadFile(filepath.Join(command.Dir, filename))
			if err != nil {
				t.Fatal(err)
			}
			var got []crawler.Page
			decoder := json.NewDecoder(strings.NewReader(string(data)))
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(&got); err != nil {
				t.Fatal(err)
			}
			want := []crawler.Page{
				{URL: "/scope/", Name: "Home & friends", Title: "Home title", Description: "Home description"},
			}
			if !single {
				want = append(want, crawler.Page{URL: "/scope/child/", Name: "Child"}, crawler.Page{URL: "/scope/child/deep/"})
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("scraped pages = %#v, want %#v", got, want)
			}
			var records []map[string]string
			if err := json.Unmarshal(data, &records); err != nil {
				t.Fatal(err)
			}
			for _, record := range records {
				if len(record) != 4 {
					t.Fatalf("record = %v, want exactly four fields", record)
				}
			}
		})
	}
	t.Run("conflicting output flags", func(t *testing.T) {
		command := exec.Command(binary, "--scrape", "--sitemap", server.URL+"/scope/")
		output, err := command.CombinedOutput()
		if err == nil || !strings.Contains(string(output), "cannot be combined") {
			t.Fatalf("error = %v, output = %s, want conflicting flag error", err, output)
		}
	})
}

func TestSitemapURLs(t *testing.T) {
	result := crawler.CrawlResult{
		PageURL: "https://example.com/",
		Links: []crawler.LinkResult{
			{URL: "https://example.com/z/", StatusCode: 404},
			{URL: "https://example.com/a/deeper/", StatusCode: 200},
			{URL: "https://example.com/a/", StatusCode: 200},
			{URL: "https://example.com/", StatusCode: 200},
			{URL: "https://example.com/a/", StatusCode: 200},
			{URL: "https://example.com/search/?q=test", StatusCode: 200},
			{URL: "https://example.com/jump/#section", StatusCode: 200},
			{URL: "https://example.com/both/?q=test#section", StatusCode: 200},
			{URL: "https://example.com/empty-query/?", StatusCode: 200},
			{URL: "https://example.com/empty-fragment/#", StatusCode: 200},
		},
	}

	got := strings.Join(sitemapURLs(result), "\n")
	want := "https://example.com/\nhttps://example.com/a/\nhttps://example.com/a/deeper/\nhttps://example.com/z/"
	if got != want {
		t.Fatalf("sitemapURLs() = %q, want %q", got, want)
	}
}

func TestSitemapURLsIncludesSeedWithoutLinks(t *testing.T) {
	got := sitemapURLs(crawler.CrawlResult{PageURL: "https://example.com/"})
	if len(got) != 1 || got[0] != "https://example.com/" {
		t.Fatalf("sitemapURLs() = %v, want only the seed URL", got)
	}
}

func TestSitemapURLsFiltersSeedSuffixes(t *testing.T) {
	for _, suffix := range []string{"?q=test", "#section", "?q=test#section", "?", "#"} {
		t.Run(suffix, func(t *testing.T) {
			got := sitemapURLs(crawler.CrawlResult{PageURL: "https://example.com/" + suffix})
			if len(got) != 0 {
				t.Fatalf("sitemapURLs() = %v, want no URLs", got)
			}
		})
	}
}

func TestSitemapURLsPreservesEncodedPathCharacters(t *testing.T) {
	pageURL := "https://example.com/encoded%3Fand%23/"
	got := sitemapURLs(crawler.CrawlResult{PageURL: pageURL})
	if len(got) != 1 || got[0] != pageURL {
		t.Fatalf("sitemapURLs() = %v, want %s", got, pageURL)
	}
}

func TestWriteScrapeFilename(t *testing.T) {
	t.Chdir(t.TempDir())
	date := time.Date(2026, time.October, 8, 0, 7, 0, 0, time.Local)
	filename, err := writeScrape(nil, date)
	if err != nil {
		t.Fatal(err)
	}
	if filename != "2026-Oct-08T0007-scrape.json" {
		t.Fatalf("filename = %q, want zero-padded 24-hour scrape filename", filename)
	}
	if _, err := os.Stat(filename); err != nil {
		t.Fatal(err)
	}
}

func TestWriteSitemap(t *testing.T) {
	t.Chdir(t.TempDir())
	date := time.Date(2026, time.October, 8, 17, 5, 0, 0, time.Local)
	result := crawler.CrawlResult{
		PageURL: "https://example.com/",
		Links: []crawler.LinkResult{
			{URL: "https://example.com/z/"},
			{URL: "https://example.com/a/"},
			{URL: "https://example.com/a/"},
			{URL: "https://example.com/a/?q=variant"},
		},
	}
	filename, err := writeSitemap(result, date)
	if err != nil {
		t.Fatal(err)
	}
	if filename != "2026-Oct-08T1705-sitemap.txt" {
		t.Fatalf("filename = %q, want zero-padded 24-hour sitemap filename", filename)
	}
	data, err := os.ReadFile(filename)
	if err != nil {
		t.Fatal(err)
	}
	want := "https://example.com/\nhttps://example.com/a/\nhttps://example.com/z/\n"
	if string(data) != want {
		t.Fatalf("sitemap file = %q, want %q", data, want)
	}
	nextDate := date.AddDate(0, 0, 1)
	if err := os.Mkdir("2026-Oct-09T1705-sitemap.txt", 0755); err != nil {
		t.Fatal(err)
	}
	if filename, err := writeSitemap(result, nextDate); err == nil || filename != "" {
		t.Fatalf("filename = %q, error = %v, want write failure", filename, err)
	}
}

func TestSitemapCLI(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Content-Type", "text/html")
		switch request.URL.Path {
		case "/scope/":
			writer.Write([]byte(`<a href="/scope/z/">Z</a><a href="/scope/about/">About</a><a href="/scope/about/">About again</a><a href="/outside/">Outside</a><a href="/scope/photo.jpg">Photo</a><img src="/scope/image.png"><a href="/scope/search/?q=test">Search</a><a href="/scope/jump/#section">Jump</a><a href="/scope/about/#section">About section</a>`))
		case "/scope/about/":
			writer.Write([]byte(`<a href="/scope/about/team/">Team</a>`))
		case "/scope/z/":
			writer.WriteHeader(http.StatusNotFound)
		}
	}))
	defer server.Close()

	binary := filepath.Join(t.TempDir(), "scout.exe")
	build := exec.Command("go", "build", "-o", binary, ".")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build failed: %v\n%s", err, output)
	}
	command := exec.Command(binary, "--sitemap", "--media", "--list", "--progress=false", server.URL+"/scope")
	command.Dir = t.TempDir()
	var stdout, stderr strings.Builder
	command.Stdout = &stdout
	command.Stderr = &stderr
	before := time.Now().Format("2006-Jan-02T1504") + "-sitemap.txt"
	if err := command.Run(); err != nil {
		t.Fatalf("sitemap command failed: %v\n%s", err, stderr.String())
	}
	after := time.Now().Format("2006-Jan-02T1504") + "-sitemap.txt"
	filename := strings.TrimSpace(stdout.String())
	if filename != before && filename != after {
		t.Fatalf("sitemap output = %q, want dated filename", stdout.String())
	}
	data, err := os.ReadFile(filepath.Join(command.Dir, filename))
	if err != nil {
		t.Fatal(err)
	}
	want := server.URL + "/scope/\n" + server.URL + "/scope/about/\n" + server.URL + "/scope/about/team/\n" + server.URL + "/scope/z/\n"
	if string(data) != want {
		t.Fatalf("sitemap file = %q, want %q", data, want)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want no crawl logs", stderr.String())
	}
	assertLifecycleLogs(t, command.Dir)

	t.Run("logs coexist with default progress", func(t *testing.T) {
		command := exec.Command(binary, "--single", server.URL+"/scope/")
		command.Dir = t.TempDir()
		var stdout, stderr strings.Builder
		command.Stdout = &stdout
		command.Stderr = &stderr
		if err := command.Run(); err != nil {
			t.Fatalf("CLI failed: %v\n%s", err, stderr.String())
		}
		if strings.Contains(stderr.String(), "crawl_started") || strings.Contains(stderr.String(), "crawl_finished") ||
			!strings.Contains(stderr.String(), "checked") {
			t.Fatalf("stderr = %q, want progress without crawl logs", stderr.String())
		}
		assertLifecycleLogs(t, command.Dir)
		if !strings.Contains(stdout.String(), "====[ link status ]====") || strings.Contains(stdout.String(), "crawl_started") {
			t.Fatalf("stdout = %q, want report without logs", stdout.String())
		}
	})
	t.Run("log file errors are reported", func(t *testing.T) {
		command := exec.Command(binary, "--progress=false", server.URL+"/scope/")
		command.Dir = t.TempDir()
		if err := os.WriteFile(filepath.Join(command.Dir, "logs"), []byte("not a directory"), 0640); err != nil {
			t.Fatal(err)
		}
		var stdout, stderr strings.Builder
		command.Stdout = &stdout
		command.Stderr = &stderr
		if err := command.Run(); err == nil {
			t.Fatal("CLI succeeded despite an unusable log directory")
		}
		if stdout.Len() != 0 || !strings.Contains(stderr.String(), "create crawl log directory") {
			t.Fatalf("stdout = %q, stderr = %q; want explicit logging error", stdout.String(), stderr.String())
		}
	})
}

func TestWriteMedia(t *testing.T) {
	t.Chdir(t.TempDir())
	date := time.Date(2026, time.November, 30, 15, 50, 0, 0, time.Local)
	result := crawler.CrawlResult{
		PageURL: "https://example.com/",
		Links: []crawler.LinkResult{
			{URL: "https://example.com/z.pdf", StatusCode: 404, Backlinks: []string{"https://example.com/z/", "https://example.com/a/", "https://example.com/a/"}},
			{URL: "https://example.com/about/", StatusCode: 200},
			{URL: "https://example.com/a.PDF?v=2", StatusCode: 200, Backlinks: []string{"https://example.com/"}},
			{URL: "https://example.com/z.pdf", StatusCode: 404, Backlinks: []string{"https://example.com/a/"}},
			{URL: "https://example.com/quoted.pdf?tags=a,b", Backlinks: []string{`https://example.com/products/?name="catalog",v=1`}},
			{URL: "https://example.com/image.jpg", StatusCode: 200},
		},
	}
	for _, test := range []struct {
		name       string
		extensions []string
		want       [][]string
	}{
		{
			name:       "sorted unique media and page pairs including warnings and CSV escaping",
			extensions: []string{".pdf"},
			want: [][]string{
				{"media_url", "page_url"},
				{"https://example.com/a.PDF?v=2", "https://example.com/"},
				{"https://example.com/quoted.pdf?tags=a,b", `https://example.com/products/?name="catalog",v=1`},
				{"https://example.com/z.pdf", "https://example.com/a/"},
				{"https://example.com/z.pdf", "https://example.com/z/"},
			},
		},
		{name: "no matches creates a header-only file", extensions: []string{".docx"}, want: [][]string{{"media_url", "page_url"}}},
		{
			name:       "media without referring pages keeps an empty page field",
			extensions: []string{".jpg"},
			want:       [][]string{{"media_url", "page_url"}, {"https://example.com/image.jpg", ""}},
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			filename, err := writeMedia(result, test.extensions, date)
			if err != nil {
				t.Fatal(err)
			}
			if filename != "2026-Nov-30T1550-media.csv" {
				t.Fatalf("filename = %q, want dated media filename", filename)
			}
			data, err := os.ReadFile(filename)
			if err != nil {
				t.Fatal(err)
			}
			got, err := csv.NewReader(strings.NewReader(string(data))).ReadAll()
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, test.want) {
				t.Fatalf("media records = %#v, want %#v", got, test.want)
			}
		})
	}
	nextDate := date.AddDate(0, 0, 1)
	if err := os.Mkdir("2026-Dec-01T1550-media.csv", 0755); err != nil {
		t.Fatal(err)
	}
	if filename, err := writeMedia(result, []string{".pdf"}, nextDate); err == nil || filename != "" {
		t.Fatalf("filename = %q, error = %v, want write failure", filename, err)
	}
}

func TestInventoryURLs(t *testing.T) {
	result := crawler.CrawlResult{
		PageURL: "https://example.com/",
		Links: []crawler.LinkResult{
			{URL: "https://example.com/z/", StatusCode: 404},
			{URL: "https://example.com/files/b.pdf", StatusCode: 500},
			{URL: "https://example.com/a/", StatusCode: 200},
			{URL: "https://example.com/a/", StatusCode: 200},
			{URL: "https://example.com/files/a.PDF?v=1", StatusCode: 200},
			{URL: "https://example.com/files/a.PDF", StatusCode: 200},
			{URL: "https://example.com/search/?q=test", StatusCode: 200},
			{URL: "https://example.com/jump/#section", StatusCode: 200},
			{URL: "https://example.com/broken/", Err: os.ErrNotExist},
		},
	}

	got := inventoryURLs(result, []string{".pdf"})
	want := []string{
		"https://example.com/",
		"https://example.com/a/",
		"https://example.com/broken/",
		"https://example.com/files/a.PDF",
		"https://example.com/files/a.PDF?v=1",
		"https://example.com/files/b.pdf",
		"https://example.com/z/",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("inventoryURLs() = %#v, want %#v", got, want)
	}
}

func TestInventoryCLI(t *testing.T) {
	var requested []string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requested = append(requested, request.URL.Path)
		switch request.URL.Path {
		case "/":
			writer.Header().Set("Content-Type", "text/html")
			_, _ = writer.Write([]byte(`<a href="/docs/">Docs</a><a href="/missing/">Missing</a><a href="/files/zebra.pdf">Zebra</a><a href="/files/manual.docx">Manual</a><img src="/img/banner.jpg"><a href="/search/?q=test">Search</a>`))
		case "/docs/":
			writer.Header().Set("Content-Type", "text/html")
			_, _ = writer.Write([]byte(`<a href="/files/alpha.PDF?v=1">Alpha</a><a href="/files/gone.pdf">Gone</a>`))
		case "/missing/", "/files/gone.pdf":
			writer.WriteHeader(http.StatusNotFound)
		default:
			writer.WriteHeader(http.StatusOK)
		}
	}))
	defer server.Close()

	binary := filepath.Join(t.TempDir(), "scout.exe")
	build := exec.Command("go", "build", "-o", binary, ".")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build failed: %v\n%s", err, output)
	}

	t.Run("writes sorted pages and matching media to a dated text file", func(t *testing.T) {
		requested = nil
		command := exec.Command(binary, "--inventory", "pdf", "--progress=false", server.URL)
		command.Dir = t.TempDir()
		var stdout, stderr strings.Builder
		command.Stdout = &stdout
		command.Stderr = &stderr
		before := time.Now().Format("2006-Jan-02T1504") + "-inventory.txt"
		if err := command.Run(); err != nil {
			t.Fatalf("command failed: %v\n%s", err, stderr.String())
		}
		after := time.Now().Format("2006-Jan-02T1504") + "-inventory.txt"
		filename := strings.TrimSpace(stdout.String())
		if filename != before && filename != after {
			t.Fatalf("stdout = %q, want dated inventory filename", stdout.String())
		}
		data, err := os.ReadFile(filepath.Join(command.Dir, filename))
		if err != nil {
			t.Fatal(err)
		}
		want := strings.Join([]string{
			server.URL + "/",
			server.URL + "/docs/",
			server.URL + "/files/alpha.PDF?v=1",
			server.URL + "/files/gone.pdf",
			server.URL + "/files/zebra.pdf",
			server.URL + "/missing/",
		}, "\n") + "\n"
		if string(data) != want {
			t.Fatalf("inventory file = %q, want %q", data, want)
		}
		for _, path := range requested {
			if path == "/files/manual.docx" || path == "/img/banner.jpg" {
				t.Fatalf("unexpected request for excluded asset %q", path)
			}
		}
	})

	for _, args := range [][]string{
		{"--inventory", "pdf", "--single"},
		{"--inventory", "pdf", "--list"},
		{"--inventory", "pdf", "--media"},
		{"--inventory", "pdf", "--sitemap"},
		{"--inventory", "pdf", "--scrape"},
		{"--inventory", "pdf", "--media-ext", "pdf"},
		{"--inventory", ""},
		{"--inventory", "a/b"},
	} {
		t.Run("rejects "+strings.Join(args, " "), func(t *testing.T) {
			command := exec.Command(binary, append(args, "--progress=false", server.URL)...)
			command.Dir = t.TempDir()
			output, err := command.CombinedOutput()
			if err == nil || !strings.Contains(string(output), "--inventory") {
				t.Fatalf("error = %v, output = %s, want --inventory error", err, output)
			}
			if matches, _ := filepath.Glob(filepath.Join(command.Dir, "*-inventory.txt")); len(matches) != 0 {
				t.Fatalf("inventory file written despite error: %v", matches)
			}
		})
	}
}

func TestParseMediaExtensions(t *testing.T) {
	got, err := parseMediaExtensions(" pdf, .PDF , .docx ")
	if err != nil {
		t.Fatalf("parseMediaExtensions() error = %v", err)
	}
	want := []string{".pdf", ".docx"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseMediaExtensions() = %#v, want %#v", got, want)
	}

	empty, err := parseMediaExtensions("  ")
	if err != nil || empty != nil {
		t.Fatalf("parseMediaExtensions(empty) = %#v, %v; want nil, nil", empty, err)
	}

	for _, invalid := range []string{".", "pdf,", ",pdf", "a/b", "pdf docx"} {
		if _, err := parseMediaExtensions(invalid); err == nil {
			t.Fatalf("parseMediaExtensions(%q) succeeded, want error", invalid)
		}
	}
}

func TestMediaExtCLI(t *testing.T) {
	var requested []string
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requested = append(requested, request.URL.Path)
		switch request.URL.Path {
		case "/":
			writer.Header().Set("Content-Type", "text/html")
			_, _ = writer.Write([]byte(`<html><body>
				<a href="/docs/">Docs</a>
				<a href="/files/zebra.pdf">Zebra</a>
				<a href="/files/zebra.pdf">Zebra duplicate</a>
				<a href="/files/manual.docx">Manual</a>
				<img src="/img/banner.jpg">
			</body></html>`))
		case "/docs/":
			writer.Header().Set("Content-Type", "text/html")
			_, _ = writer.Write([]byte(`<html><body>
				<a href="/files/alpha.PDF?v=1">Alpha</a>
				<a href="/files/zebra.pdf">Zebra</a>
			</body></html>`))
		default:
			writer.WriteHeader(http.StatusOK)
		}
	}))
	defer server.Close()

	binary := filepath.Join(t.TempDir(), "scout.exe")
	build := exec.Command("go", "build", "-o", binary, ".")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build failed: %v\n%s", err, output)
	}

	t.Run("media-ext saves sorted media and page pairs to a dated CSV", func(t *testing.T) {
		requested = nil
		command := exec.Command(binary, "--media-ext", "pdf", "--progress=false", server.URL)
		command.Dir = t.TempDir()
		var stdout, stderr strings.Builder
		command.Stdout = &stdout
		command.Stderr = &stderr
		before := time.Now().Format("2006-Jan-02T1504") + "-media.csv"
		if err := command.Run(); err != nil {
			t.Fatalf("command failed: %v\n%s", err, stderr.String())
		}
		after := time.Now().Format("2006-Jan-02T1504") + "-media.csv"
		filename := strings.TrimSpace(stdout.String())
		if filename != before && filename != after {
			t.Fatalf("stdout = %q, want dated media filename", stdout.String())
		}
		data, err := os.ReadFile(filepath.Join(command.Dir, filename))
		if err != nil {
			t.Fatal(err)
		}
		want := "media_url,page_url\n" +
			server.URL + "/files/alpha.PDF?v=1," + server.URL + "/docs/\n" +
			server.URL + "/files/zebra.pdf," + server.URL + "/\n" +
			server.URL + "/files/zebra.pdf," + server.URL + "/docs/\n"
		if string(data) != want {
			t.Fatalf("media file = %q, want %q", data, want)
		}
		if stderr.Len() != 0 {
			t.Fatalf("stderr = %q, want empty", stderr.String())
		}
		for _, path := range requested {
			if path == "/files/manual.docx" || path == "/img/banner.jpg" {
				t.Fatalf("unexpected request for excluded asset %q", path)
			}
		}
	})

	t.Run("media-ext supports multiple comma-separated extensions", func(t *testing.T) {
		command := exec.Command(binary, "--media-ext", "pdf,docx", "--progress=false", server.URL)
		command.Dir = t.TempDir()
		var stdout, stderr strings.Builder
		command.Stdout = &stdout
		command.Stderr = &stderr
		before := time.Now().Format("2006-Jan-02T1504") + "-media.csv"
		if err := command.Run(); err != nil {
			t.Fatalf("command failed: %v\n%s", err, stderr.String())
		}
		after := time.Now().Format("2006-Jan-02T1504") + "-media.csv"
		filename := strings.TrimSpace(stdout.String())
		if filename != before && filename != after {
			t.Fatalf("stdout = %q, want dated media filename", stdout.String())
		}
		data, err := os.ReadFile(filepath.Join(command.Dir, filename))
		if err != nil {
			t.Fatal(err)
		}
		want := strings.Join([]string{
			"media_url,page_url",
			server.URL + "/files/alpha.PDF?v=1," + server.URL + "/docs/",
			server.URL + "/files/manual.docx," + server.URL + "/",
			server.URL + "/files/zebra.pdf," + server.URL + "/",
			server.URL + "/files/zebra.pdf," + server.URL + "/docs/",
		}, "\n") + "\n"
		if string(data) != want {
			t.Fatalf("media file = %q, want %q", data, want)
		}
	})

	for _, test := range []struct {
		name      string
		extension string
		path      string
	}{
		{name: "direct pdf seed", extension: "pdf", path: "/files/zebra.pdf"},
		{name: "direct uppercase pdf seed with query", extension: "pdf", path: "/files/alpha.PDF?v=1"},
		{name: "direct custom media seed", extension: "epub", path: "/files/book.epub"},
	} {
		t.Run(test.name, func(t *testing.T) {
			requested = nil
			mediaURL := server.URL + test.path
			command := exec.Command(binary, "--media-ext", test.extension, "--progress=false", mediaURL+"#page=1")
			command.Dir = t.TempDir()
			var stdout, stderr strings.Builder
			command.Stdout = &stdout
			command.Stderr = &stderr
			if err := command.Run(); err != nil {
				t.Fatalf("command failed: %v\n%s", err, stderr.String())
			}
			data, err := os.ReadFile(filepath.Join(command.Dir, strings.TrimSpace(stdout.String())))
			if err != nil {
				t.Fatal(err)
			}
			want := "media_url,page_url\n" + mediaURL + ",\n"
			if string(data) != want {
				t.Fatalf("media file = %q, want %q", data, want)
			}
			wantPath, _, _ := strings.Cut(test.path, "?")
			if !reflect.DeepEqual(requested, []string{wantPath}) {
				t.Fatalf("requested paths = %v, want [%s]", requested, wantPath)
			}
			if stderr.Len() != 0 {
				t.Fatalf("stderr = %q, want empty", stderr.String())
			}
		})
	}

	t.Run("conflicting output flags and invalid media-ext", func(t *testing.T) {
		command := exec.Command(binary, "--media-ext", "pdf", "--sitemap", server.URL)
		output, err := command.CombinedOutput()
		if err == nil || !strings.Contains(string(output), "cannot be combined") {
			t.Fatalf("error = %v, output = %s, want conflicting flag error", err, output)
		}

		command = exec.Command(binary, "--media-ext", ".", server.URL)
		output, err = command.CombinedOutput()
		if err == nil || !strings.Contains(string(output), "invalid --media-ext") {
			t.Fatalf("error = %v, output = %s, want invalid --media-ext error", err, output)
		}
	})
}

func assertLifecycleLogs(t *testing.T, directory string) {
	t.Helper()
	files, err := filepath.Glob(filepath.Join(directory, "logs", "scout-*.log"))
	if err != nil || len(files) != 1 {
		t.Fatalf("log files = %v, error = %v; want one daily file", files, err)
	}
	if _, err := time.Parse("scout-2006-01-02.log", filepath.Base(files[0])); err != nil {
		t.Fatalf("invalid log filename: %v", err)
	}
	data, err := os.ReadFile(files[0])
	if err != nil {
		t.Fatal(err)
	}
	output := string(data)
	lines := strings.Split(strings.TrimSpace(output), "\n")
	if len(lines) != 2 || !strings.Contains(lines[0], "msg=crawl_started") ||
		!strings.Contains(lines[1], "msg=crawl_finished") ||
		!strings.Contains(lines[1], "outcome=completed") || strings.Contains(output, "\033") {
		t.Fatalf("log file = %q, want exactly two lifecycle events without progress escapes", output)
	}
}

func TestFormatLinkStatusHeader(t *testing.T) {
	got := formatLinkStatusHeader()
	want := "====[ link status ]====\nURL\tStatus\tResponse Type\tResponse Time\tResponse Size (KB)\tSlow\tOversize"
	if got != want {
		t.Fatalf("formatLinkStatusHeader() = %q, want %q", got, want)
	}
}

func TestFormatLinkStatus(t *testing.T) {
	got := formatLinkStatus(crawler.LinkResult{
		URL:          "https://example.com/missing",
		StatusCode:   404,
		ResponseType: "text/html; charset=utf-8",
		ResponseTime: 1234 * time.Microsecond,
		ResponseSize: 2048,
		Slow:         true,
		Oversize:     true,
	})
	want := "https://example.com/missing\t404\ttext/html; charset=utf-8\t1ms\t2.0\ttrue\ttrue"
	if got != want {
		t.Fatalf("formatLinkStatus() = %q, want %q", got, want)
	}
}

func TestFormatLinkStatusDisplaysUnicode(t *testing.T) {
	rawURL := "https://www.buddlefindlay.com/%E4%B8%AD%E6%96%87/#%E5%B7%A5%E4%BD%9C%E4%BA%AE%E7%82%B9"
	link := crawler.LinkResult{URL: rawURL, StatusCode: 200}
	want := "https://www.buddlefindlay.com/\u4e2d\u6587/#\u5de5\u4f5c\u4eae\u70b9\t200\tunknown\t0ms\t0.0\tfalse\tfalse"
	if got := formatLinkStatus(link); got != want {
		t.Fatalf("formatLinkStatus() = %q, want %q", got, want)
	}
	if link.URL != rawURL {
		t.Fatal("display formatting changed the original URL")
	}
}

func TestFormatLinkStatusUsesUnknownResponseType(t *testing.T) {
	got := formatLinkStatus(crawler.LinkResult{
		URL:          "https://example.com/missing",
		StatusCode:   404,
		ResponseTime: time.Millisecond,
	})
	want := "https://example.com/missing\t404\tunknown\t1ms\t0.0\tfalse\tfalse"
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

func TestFormatOverallTimeRoundsToOneDecimalPlace(t *testing.T) {
	got := formatOverallTime(1234 * time.Millisecond)
	want := "1.2s"
	if got != want {
		t.Fatalf("formatOverallTime() = %q, want %q", got, want)
	}
}

func TestFormatCrawlSummaryCountsAllLinks(t *testing.T) {
	result := crawler.CrawlResult{
		Duration: 1234 * time.Millisecond,
		Links: []crawler.LinkResult{
			{URL: "https://example.com/ok", StatusCode: 200, ResponseTime: time.Millisecond},
			{URL: "https://example.com/missing", StatusCode: 404, ResponseTime: time.Millisecond},
			{URL: "https://example.com/slow", StatusCode: 200, ResponseTime: time.Second, Slow: true},
			{URL: "https://example.com/video.mp4", StatusCode: 200, ResponseSize: 10240*1024 + 1, Oversize: true},
		},
	}

	got := formatCrawlSummary(result)
	want := "====[ crawl finished in 1.2s ]====\n2xx\t3\n3xx\t0\n4xx\t1\n5xx\t0\nOther\t0\nSlow\t1\nOversize\t1"
	if got != want {
		t.Fatalf("formatCrawlSummary() = %q, want %q", got, want)
	}
}

func TestFormatStatusSummary(t *testing.T) {
	got := formatStatusSummary(crawler.StatusSummary{TwoXX: 3, ThreeXX: 4, FourXX: 1, FiveXX: 2, Other: 5, TotalSlow: 2, TotalOversize: 1})
	want := "2xx\t3\n3xx\t4\n4xx\t1\n5xx\t2\nOther\t5\nSlow\t2\nOversize\t1"
	if got != want {
		t.Fatalf("formatStatusSummary() = %q, want %q", got, want)
	}
}

func TestMediaCLIOnlyListsSuccessfulAssetsWithList(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/scope/":
			writer.Header().Set("Content-Type", "text/html")
			_, _ = writer.Write([]byte(`<video><source src="/media/ok.mp4#t=1"><source src="/media/missing.mp4"></video>`))
		case "/media/ok.mp4":
			writer.Header().Set("Content-Type", "video/mp4")
			_, _ = writer.Write([]byte("video"))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	binary := filepath.Join(t.TempDir(), "scout.exe")
	build := exec.Command("go", "build", "-o", binary, ".")
	if output, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build failed: %v\n%s", err, output)
	}
	for _, test := range []struct {
		name   string
		single bool
		list   bool
	}{
		{name: "recursive warnings"},
		{name: "single warnings", single: true},
		{name: "recursive list", list: true},
		{name: "single list", single: true, list: true},
	} {
		t.Run(test.name, func(t *testing.T) {
			args := []string{"--media", "--progress=false"}
			if test.single {
				args = append(args, "--single")
			}
			if test.list {
				args = append(args, "--list")
			}
			args = append(args, server.URL+"/scope/")
			output, err := exec.Command(binary, args...).CombinedOutput()
			if err != nil {
				t.Fatalf("crawl failed: %v\n%s", err, output)
			}
			if found := strings.Contains(string(output), server.URL+"/media/ok.mp4#t=1\t"); found != test.list {
				t.Fatalf("successful media listed = %t, want %t\n%s", found, test.list, output)
			}
			if !strings.Contains(string(output), server.URL+"/media/missing.mp4\t") {
				t.Fatalf("missing media warning not listed\n%s", output)
			}
		})
	}
}

func TestReportLinksDefaultsToWarnings(t *testing.T) {
	result := crawler.CrawlResult{
		Links: []crawler.LinkResult{
			{URL: "https://example.com/ok", StatusCode: 200, ResponseTime: time.Millisecond},
			{URL: "https://example.com/missing", StatusCode: 404, ResponseTime: time.Millisecond},
		},
	}

	links := reportLinks(result, false)

	if len(links) != 1 {
		t.Fatalf("len(reportLinks()) = %d, want 1", len(links))
	}
	if links[0].URL != "https://example.com/missing" {
		t.Fatalf("reportLinks()[0].URL = %q, want missing URL", links[0].URL)
	}
}

func TestReportLinksIncludesAllLinksWhenListEnabled(t *testing.T) {
	result := crawler.CrawlResult{
		Links: []crawler.LinkResult{
			{URL: "https://example.com/ok", StatusCode: 200, ResponseTime: time.Millisecond},
			{URL: "https://example.com/missing", StatusCode: 404, ResponseTime: time.Millisecond},
		},
	}

	links := reportLinks(result, true)

	if len(links) != 2 {
		t.Fatalf("len(reportLinks()) = %d, want 2", len(links))
	}
}

func TestFormatProgressLine(t *testing.T) {
	got := formatProgressLine(crawler.Progress{
		Checked: 3,
		Queued:  2,
		Found:   5,
	})
	want := "[60%] checked 3/5"
	if got != want {
		t.Fatalf("formatProgressLine() = %q, want %q", got, want)
	}
}

func TestProgressPercent(t *testing.T) {
	testCases := []struct {
		name     string
		progress crawler.Progress
		want     int
	}{
		{
			name:     "no known work",
			progress: crawler.Progress{},
			want:     0,
		},
		{
			name:     "some complete",
			progress: crawler.Progress{Checked: 1, Queued: 2},
			want:     33,
		},
		{
			name:     "complete",
			progress: crawler.Progress{Checked: 3, Queued: 0},
			want:     100,
		},
	}

	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			got := progressPercent(testCase.progress)
			if got != testCase.want {
				t.Fatalf("progressPercent() = %d, want %d", got, testCase.want)
			}
		})
	}
}

func TestProgressLineWritesStatusAndClearsLine(t *testing.T) {
	var output strings.Builder
	progress := newProgressLine(&output, true)

	progress.Update(crawler.Progress{Checked: 1, Queued: 0, Found: 0})
	progress.Done()

	want := "\r[100%] checked 1/1\033[K\r\033[K"
	if output.String() != want {
		t.Fatalf("progress output = %q, want %q", output.String(), want)
	}
}

func TestProgressLineDoesNotWriteWhenDisabled(t *testing.T) {
	var output strings.Builder
	progress := newProgressLine(&output, false)

	progress.Update(crawler.Progress{Checked: 1})
	progress.Done()

	if output.String() != "" {
		t.Fatalf("progress output = %q, want empty", output.String())
	}

}
