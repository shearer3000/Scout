package crawler

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strings"
	"time"

	"golang.org/x/net/html"
)

const (
	DefaultUserAgent = "Scout Crawler"
	// DefaultResponseTimeWarningThreshold controls warning behavior based on request/response duration.
	DefaultResponseTimeWarningThreshold = 500 * time.Millisecond
	defaultSizeThresholdKB              = 1024
)

var ignoredHrefPrefixes = []string{
	"/cdn-cgi",
}

var mediaExtensions = map[string]int64{
	".jpg":  defaultSizeThresholdKB,
	".jpeg": defaultSizeThresholdKB,
	".png":  defaultSizeThresholdKB,
	".gif":  defaultSizeThresholdKB,
	".webp": defaultSizeThresholdKB,
	".avif": defaultSizeThresholdKB,
	".svg":  defaultSizeThresholdKB,
	".bmp":  defaultSizeThresholdKB,
	".ico":  defaultSizeThresholdKB,
	".tif":  defaultSizeThresholdKB,
	".tiff": defaultSizeThresholdKB,
	".mp3":  10240,
	".wav":  10240,
	".mp4":  10240,
	".webm": 10240,
	".mov":  10240,
}

var docExtensions = map[string]int64{
	".pdf":  25600,
	".doc":  25600,
	".docx": 25600,
	".xls":  25600,
	".xlsx": 25600,
	".ppt":  25600,
	".pptx": 25600,
	".csv":  defaultSizeThresholdKB,
	".txt":  defaultSizeThresholdKB,
	".rtf":  defaultSizeThresholdKB,
	".odt":  defaultSizeThresholdKB,
	".ods":  defaultSizeThresholdKB,
	".odp":  defaultSizeThresholdKB,
	".zip":  25600,
}

var assetExtensions = mergeExtensionGroups(mediaExtensions, docExtensions)

type Crawler struct {
	Client        *http.Client
	UserAgent     string
	IncludeAssets bool
	OnProgress    func(Progress)
}

type CrawlResult struct {
	PageURL  string
	Links    []LinkResult
	Duration time.Duration
}

type Progress struct {
	Checked int
	Queued  int
	Found   int
}

type LinkResult struct {
	URL          string
	StatusCode   int
	ResponseType string
	ResponseTime time.Duration
	ResponseSize int64
	Backlinks    []string
	Err          error
}

func Crawl(ctx context.Context, rawURL string) (CrawlResult, error) {
	return Crawler{}.Crawl(ctx, rawURL)
}

func (crawler Crawler) Crawl(ctx context.Context, rawURL string) (CrawlResult, error) {
	pageURL, err := url.Parse(rawURL)
	if err != nil || pageURL.Scheme == "" || pageURL.Host == "" {
		return CrawlResult{}, errInvalidURL
	}
	start := time.Now()

	normalizeURLPathTrailingSlash(pageURL)

	seedURL := pageURL.String()
	fetched := make(map[string]LinkResult)
	visited := make(map[string]bool)
	linksByURL := make(map[string]*LinkResult)
	var linkOrder []string
	queue := []string{seedURL}
	queued := map[string]bool{seedURL: true}

	for len(queue) > 0 {
		currentURL := queue[0]
		queue = queue[1:]
		delete(queued, currentURL)

		if visited[currentURL] {
			continue
		}
		visited[currentURL] = true
		crawler.reportProgress(len(fetched), len(queue)+1, len(linksByURL))

		pageResult, links := crawler.getPageResult(ctx, currentURL, pageURL.Host)
		fetched[currentURL] = pageResult
		if currentLink, ok := linksByURL[currentURL]; ok {
			mergeLinkMetadata(currentLink, pageResult)
		}

		if pageResult.Err != nil {
			if currentURL == seedURL {
				return CrawlResult{}, pageResult.Err
			}

			continue
		}

		for _, link := range links {
			linkResult, ok := linksByURL[link]
			if !ok {
				linkResult = &LinkResult{URL: link}
				if fetchedResult, ok := fetched[link]; ok {
					mergeLinkMetadata(linkResult, fetchedResult)
				}

				linksByURL[link] = linkResult
				linkOrder = append(linkOrder, link)
			}

			addBacklink(linkResult, currentURL)
			if !visited[link] && !queued[link] {
				queue = append(queue, link)
				queued[link] = true
			}
		}
		crawler.reportProgress(len(fetched), len(queue), len(linksByURL))
	}

	result := CrawlResult{
		PageURL: seedURL,
		Links:   make([]LinkResult, 0, len(linkOrder)),
	}
	sort.Strings(linkOrder)
	for _, link := range linkOrder {
		result.Links = append(result.Links, *linksByURL[link])
	}
	result.Duration = time.Since(start)

	return result, nil
}

func (crawler Crawler) reportProgress(checked int, queued int, found int) {
	if crawler.OnProgress == nil {
		return
	}

	crawler.OnProgress(Progress{
		Checked: checked,
		Queued:  queued,
		Found:   found,
	})
}

func (result CrawlResult) ByURL() map[string]LinkResult {
	byURL := make(map[string]LinkResult, len(result.Links))
	for _, link := range result.Links {
		byURL[link.URL] = link
	}

	return byURL
}

func (result CrawlResult) Warnings(threshold time.Duration) []LinkResult {
	warnings := make([]LinkResult, 0)
	for _, link := range result.Links {
		if link.HasWarning(threshold) {
			warnings = append(warnings, link)
		}
	}

	return warnings
}

func (link LinkResult) HasWarning(threshold time.Duration) bool {
	if link.Err != nil {
		return true
	}

	return !isSuccessStatusCode(link.StatusCode) || link.ResponseTime > threshold || link.hasOversizeResponse()
}

func isSuccessStatusCode(statusCode int) bool {
	return statusCode >= 200 && statusCode <= 299
}

func mergeExtensionGroups(groups ...map[string]int64) map[string]int64 {
	merged := make(map[string]int64)
	for _, group := range groups {
		for extension, thresholdKB := range group {
			merged[extension] = thresholdKB
		}
	}

	return merged
}

func extractLinks(reader io.Reader, baseURL *url.URL, includeAssets bool) ([]string, error) {
	document, err := html.Parse(reader)
	if err != nil {
		return nil, err
	}

	seen := make(map[string]bool)
	var links []string
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode && node.Data == "a" {
			var href string
			var rel string
			for _, attribute := range node.Attr {
				switch attribute.Key {
				case "href":
					href = attribute.Val
				case "rel":
					rel = attribute.Val
				}
			}

			if href == "" || hasNoFollow(rel) {
				return
			}

			if shouldExcludeHref(href, includeAssets) {
				return
			}

			linkURL, err := url.Parse(href)
			if err != nil {
				return
			}

			resolvedURL := baseURL.ResolveReference(linkURL)
			if resolvedURL.Host != baseURL.Host || seen[resolvedURL.String()] {
				return
			}

			seen[resolvedURL.String()] = true
			links = append(links, resolvedURL.String())
		}

		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(document)

	if includeAssets {
		for _, sourceLink := range extractSourceLinks(document, baseURL) {
			if seen[sourceLink] {
				continue
			}

			seen[sourceLink] = true
			links = append(links, sourceLink)
		}
	}

	return links, nil
}

func extractSourceLinks(document *html.Node, baseURL *url.URL) []string {
	var links []string
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode && node.Data == "source" {
			for _, rawSourceURL := range extractSourceElementURLs(node) {
				sourceURL, err := url.Parse(rawSourceURL)
				if err != nil {
					continue
				}

				resolvedURL := baseURL.ResolveReference(sourceURL)
				links = append(links, resolvedURL.String())
			}
		}

		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(document)

	return links
}

func extractSourceElementURLs(sourceNode *html.Node) []string {
	var urls []string
	for _, attribute := range sourceNode.Attr {
		switch attribute.Key {
		case "src":
			trimmedSource := strings.TrimSpace(attribute.Val)
			if trimmedSource != "" {
				urls = append(urls, trimmedSource)
			}
		case "srcset":
			urls = append(urls, extractSrcsetURLs(attribute.Val)...)
		}
	}

	return urls
}

func extractSrcsetURLs(srcset string) []string {
	if strings.TrimSpace(srcset) == "" {
		return nil
	}

	var urls []string
	for _, candidate := range strings.Split(srcset, ",") {
		parts := strings.Fields(strings.TrimSpace(candidate))
		if len(parts) == 0 {
			continue
		}

		urls = append(urls, parts[0])
	}

	return urls
}

func hasNoFollow(rel string) bool {
	for _, token := range strings.Fields(strings.ToLower(rel)) {
		if token == "nofollow" || token == "no-follow" {
			return true
		}
	}

	return false
}

func hasHashPrefixedQuery(rawHref string) bool {
	queryStart := strings.Index(rawHref, "?")
	if queryStart == -1 || queryStart+1 >= len(rawHref) {
		return false
	}

	queryPart := rawHref[queryStart+1:]
	return strings.HasPrefix(queryPart, "#")
}

func hasMailtoFragment(rawHref string) bool {
	parsedHref, err := url.Parse(strings.TrimSpace(rawHref))
	if err != nil || parsedHref.Fragment == "" {
		return false
	}

	fragment := strings.ToLower(strings.TrimSpace(parsedHref.Fragment))
	if strings.HasPrefix(fragment, "mailto:") {
		return true
	}

	decodedFragment, err := url.PathUnescape(fragment)
	if err != nil {
		return false
	}

	return strings.HasPrefix(decodedFragment, "mailto:")
}

func hasIgnoredPrefix(rawHref string) bool {
	trimmedHref := strings.TrimSpace(rawHref)
	if trimmedHref == "" {
		return false
	}

	parsedHref, err := url.Parse(trimmedHref)
	if err == nil {
		for _, ignoredPrefix := range ignoredHrefPrefixes {
			if strings.HasPrefix(parsedHref.Path, ignoredPrefix) {
				return true
			}
		}
	}

	for _, ignoredPrefix := range ignoredHrefPrefixes {
		if strings.HasPrefix(trimmedHref, ignoredPrefix) {
			return true
		}
	}

	return false
}

func shouldExcludeHref(rawHref string, includeAssets bool) bool {
	if hasHashPrefixedQuery(rawHref) || hasMailtoFragment(rawHref) || hasIgnoredPrefix(rawHref) {
		return true
	}

	return !includeAssets && hasAssetExtension(rawHref)
}

func (crawler Crawler) getPageResult(ctx context.Context, rawURL string, allowedHost string) (LinkResult, []string) {
	start := time.Now()
	result := LinkResult{URL: rawURL}

	response, err := crawler.getPage(ctx, rawURL)
	if err != nil {
		result.Err = err
		return result, nil
	}
	defer response.Body.Close()

	body, err := io.ReadAll(response.Body)
	result.StatusCode = response.StatusCode
	result.ResponseType = response.Header.Get("Content-Type")
	result.ResponseTime = time.Since(start)
	result.ResponseSize = int64(len(body))
	if err != nil {
		result.Err = err
		return result, nil
	}

	if crawler.isAssetURL(rawURL) {
		return result, nil
	}

	if result.ResponseType != "" && !strings.Contains(strings.ToLower(result.ResponseType), "text/html") {
		return result, nil
	}

	pageURL, err := url.Parse(rawURL)
	if err != nil {
		result.Err = err
		return result, nil
	}

	links, err := extractLinks(bytes.NewReader(body), pageURL, crawler.IncludeAssets)
	if err != nil {
		result.Err = err
		return result, nil
	}

	var sameHostLinks []string
	for _, link := range links {
		linkURL, err := url.Parse(link)
		if err != nil || linkURL.Host != allowedHost {
			continue
		}

		sameHostLinks = append(sameHostLinks, link)
	}

	return result, sameHostLinks
}

func (crawler Crawler) getPage(ctx context.Context, rawURL string) (*http.Response, error) {
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", crawler.userAgent())

	return crawler.client().Do(request)
}

func (crawler Crawler) client() *http.Client {
	if crawler.Client != nil {
		return crawler.Client
	}

	return http.DefaultClient
}

func (crawler Crawler) userAgent() string {
	if crawler.UserAgent != "" {
		return crawler.UserAgent
	}

	return DefaultUserAgent
}

func mergeLinkMetadata(link *LinkResult, metadata LinkResult) {
	link.StatusCode = metadata.StatusCode
	link.ResponseType = metadata.ResponseType
	link.ResponseTime = metadata.ResponseTime
	link.ResponseSize = metadata.ResponseSize
	link.Err = metadata.Err
}

func addBacklink(link *LinkResult, backlink string) {
	for _, existing := range link.Backlinks {
		if existing == backlink {
			return
		}
	}

	link.Backlinks = append(link.Backlinks, backlink)
}

func normalizeURLPathTrailingSlash(pageURL *url.URL) {
	if pageURL.Path == "" {
		pageURL.Path = "/"
		return
	}

	if !strings.HasSuffix(pageURL.Path, "/") {
		pageURL.Path += "/"
	}
}

func hasAssetExtension(rawHref string) bool {
	parsedHref, err := url.Parse(strings.TrimSpace(rawHref))
	if err != nil {
		return false
	}

	_, ok := assetExtensions[strings.ToLower(path.Ext(parsedHref.Path))]
	return ok
}

func responseSizeWarningThreshold(rawURL string) (int64, bool) {
	parsedURL, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return 0, false
	}

	thresholdKB, ok := assetExtensions[strings.ToLower(path.Ext(parsedURL.Path))]
	return thresholdKB * 1024, ok
}

func (link LinkResult) hasOversizeResponse() bool {
	threshold, ok := responseSizeWarningThreshold(link.URL)
	if !ok {
		return false
	}

	return link.ResponseSize > threshold
}

func (crawler Crawler) isAssetURL(rawURL string) bool {
	if !crawler.IncludeAssets {
		return false
	}

	return hasAssetExtension(rawURL)
}
