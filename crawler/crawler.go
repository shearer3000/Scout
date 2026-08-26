package crawler

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"

	"golang.org/x/net/html"
)

const (
	DefaultUserAgent = "Scout Crawler"

	// defaultTimeThreshold controls warning behavior based on request/response duration.
	defaultTimeThreshold = 500 * time.Millisecond

	//size thresholds in KB
	defaultSizeThresholdKB  = 1024
	imageSizeThresholdKB    = 2048
	videoSizeThresholdKB    = 10240
	documentSizeThresholdKB = 25600
)

var ignoredUrlPrefixes = []string{
	"/cdn-cgi",
}

var imageExtensions = map[string]int64{
	".jpg":  imageSizeThresholdKB,
	".jpeg": imageSizeThresholdKB,
	".png":  imageSizeThresholdKB,
	".gif":  imageSizeThresholdKB,
	".webp": imageSizeThresholdKB,
	".avif": imageSizeThresholdKB,
	".svg":  imageSizeThresholdKB,
	".bmp":  imageSizeThresholdKB,
	".ico":  defaultSizeThresholdKB,
	".tif":  imageSizeThresholdKB,
	".tiff": imageSizeThresholdKB,
}

var audioVideoExtensions = map[string]int64{
	".mp3":  videoSizeThresholdKB,
	".wav":  videoSizeThresholdKB,
	".mp4":  videoSizeThresholdKB,
	".webm": videoSizeThresholdKB,
	".mov":  videoSizeThresholdKB,
}

var docExtensions = map[string]int64{
	".pdf":  documentSizeThresholdKB,
	".doc":  documentSizeThresholdKB,
	".docx": documentSizeThresholdKB,
	".xls":  documentSizeThresholdKB,
	".xlsx": documentSizeThresholdKB,
	".ppt":  documentSizeThresholdKB,
	".pptx": documentSizeThresholdKB,
	".csv":  defaultSizeThresholdKB,
	".txt":  defaultSizeThresholdKB,
	".rtf":  defaultSizeThresholdKB,
	".odt":  defaultSizeThresholdKB,
	".ods":  defaultSizeThresholdKB,
	".odp":  defaultSizeThresholdKB,
	".zip":  documentSizeThresholdKB,
}

var assetExtensions = mergeExtensionGroups(imageExtensions, audioVideoExtensions, docExtensions)

var imageBreakpointSizeThresholdKB = map[int]int64{
	200:  100,
	400:  150,
	600:  250,
	800:  350,
	1000: 450,
	1200: 550,
	1400: 650,
	1600: 750,
	1800: 900,
	2000: imageSizeThresholdKB,
}

type Crawler struct {
	Client       *http.Client
	UserAgent    string
	IncludeMedia bool
	Single       bool
	OnProgress   func(Progress)
}

type CrawlResult struct {
	PageURL  string
	Links    []LinkResult
	Duration time.Duration
}

type StatusSummary struct {
	TwoXX    int
	ThreeXX  int
	FourXX   int
	FiveXX   int
	Other    int
	Slow     int
	Oversize int
}

type Progress struct {
	Checked int
	Queued  int
	Found   int
}

type LinkResult struct {
	URL            string
	SourceSetWidth int
	StatusCode     int
	ResponseType   string
	ResponseTime   time.Duration
	ResponseSize   int64
	Backlinks      []string
	Err            error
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

		pageResult, links := crawler.getPageResult(ctx, currentURL, pageURL)
		if crawler.Single && currentURL != seedURL {
			links = nil
		}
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
			linkResult, ok := linksByURL[link.URL]
			if !ok {
				linkResult = &LinkResult{URL: link.URL, SourceSetWidth: link.SourceSetWidth}
				if fetchedResult, ok := fetched[link.URL]; ok {
					mergeLinkMetadata(linkResult, fetchedResult)
				}

				linksByURL[link.URL] = linkResult
				linkOrder = append(linkOrder, link.URL)
			} else if link.SourceSetWidth != 0 && linkResult.SourceSetWidth == 0 {
				linkResult.SourceSetWidth = link.SourceSetWidth
			}

			addBacklink(linkResult, currentURL)
			if !visited[link.URL] && !queued[link.URL] {
				queue = append(queue, link.URL)
				queued[link.URL] = true
			}
		}
		crawler.reportProgress(len(fetched), len(queue), len(linksByURL))
	}

	result := CrawlResult{
		PageURL: seedURL,
		Links:   make([]LinkResult, 0, len(linkOrder)),
	}
	if crawler.Single {
		sort.Strings(linkOrder)
		result.Links = append(result.Links, fetched[seedURL])
		for _, link := range linkOrder {
			if link == seedURL {
				continue
			}

			result.Links = append(result.Links, *linksByURL[link])
		}
		result.Duration = time.Since(start)

		return result, nil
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

func (result CrawlResult) Warnings() []LinkResult {
	warnings := make([]LinkResult, 0)
	for _, link := range result.Links {
		if link.HasWarning() {
			warnings = append(warnings, link)
		}
	}

	return warnings
}

func (result CrawlResult) StatusSummary() StatusSummary {
	return SummarizeStatusCodes(result.Links)
}

func SummarizeStatusCodes(links []LinkResult) StatusSummary {
	summary := StatusSummary{}
	for _, link := range links {
		if link.HasSlowWarning() {
			summary.Slow++
		}
		if link.HasOversizeWarning() {
			summary.Oversize++
		}

		switch {
		case link.StatusCode >= 200 && link.StatusCode <= 299:
			summary.TwoXX++
		case link.StatusCode >= 300 && link.StatusCode <= 399:
			summary.ThreeXX++
		case link.StatusCode >= 400 && link.StatusCode <= 499:
			summary.FourXX++
		case link.StatusCode >= 500 && link.StatusCode <= 599:
			summary.FiveXX++
		default:
			summary.Other++
		}
	}

	return summary
}

func (link LinkResult) HasWarning() bool {
	if link.Err != nil {
		return true
	}

	return !isSuccessStatusCode(link.StatusCode) || link.HasSlowWarning() || link.HasOversizeWarning()
}

func (link LinkResult) HasSlowWarning() bool {
	return link.ResponseTime > defaultTimeThreshold
}

func (link LinkResult) HasOversizeWarning() bool {
	return link.hasOversizeResponse()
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

type extractedLink struct {
	URL            string
	SourceSetWidth int
	Media          bool
}

type sourceElementURL struct {
	URL            string
	SourceSetWidth int
}

func extractLinks(reader io.Reader, baseURL *url.URL, includeMedia bool) ([]string, error) {
	linkReferences, err := extractLinkReferences(reader, baseURL, includeMedia)
	if err != nil {
		return nil, err
	}

	links := make([]string, 0, len(linkReferences))
	for _, link := range linkReferences {
		links = append(links, link.URL)
	}

	return links, nil
}

func extractLinkReferences(reader io.Reader, baseURL *url.URL, includeMedia bool) ([]extractedLink, error) {
	document, err := html.Parse(reader)
	if err != nil {
		return nil, err
	}

	seen := make(map[string]bool)
	var links []extractedLink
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

			if shouldExcludeHref(href, includeMedia) {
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
			links = append(links, extractedLink{URL: resolvedURL.String()})
		}

		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(document)

	if includeMedia {
		for _, sourceLink := range extractSourceLinks(document, baseURL) {
			if seen[sourceLink.URL] {
				continue
			}

			seen[sourceLink.URL] = true
			links = append(links, extractedLink{URL: sourceLink.URL, SourceSetWidth: sourceLink.SourceSetWidth, Media: true})
		}

		for _, imageLink := range extractImageLinks(document, baseURL) {
			if seen[imageLink.URL] {
				continue
			}

			seen[imageLink.URL] = true
			links = append(links, extractedLink{URL: imageLink.URL, SourceSetWidth: imageLink.SourceSetWidth, Media: true})
		}
	}

	return links, nil
}

func extractSourceLinks(document *html.Node, baseURL *url.URL) []sourceElementURL {
	var links []sourceElementURL
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode && node.Data == "source" {
			for _, elementURL := range extractSourceElementURLs(node) {
				sourceURL, err := url.Parse(elementURL.URL)
				if err != nil {
					continue
				}

				resolvedURL := baseURL.ResolveReference(sourceURL)
				links = append(links, sourceElementURL{URL: resolvedURL.String(), SourceSetWidth: elementURL.SourceSetWidth})
			}
		}

		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(document)

	return links
}

func extractImageLinks(document *html.Node, baseURL *url.URL) []sourceElementURL {
	var links []sourceElementURL
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode && node.Data == "img" && !hasAncestorElement(node, "picture") {
			for _, attribute := range node.Attr {
				if attribute.Key != "src" {
					continue
				}

				trimmedSource := strings.TrimSpace(attribute.Val)
				if trimmedSource == "" {
					continue
				}

				imageURL, err := url.Parse(trimmedSource)
				if err != nil {
					continue
				}

				resolvedURL := baseURL.ResolveReference(imageURL)
				links = append(links, sourceElementURL{URL: resolvedURL.String(), SourceSetWidth: sourceSetWidthFromQuery(trimmedSource)})
			}
		}

		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(document)

	return links
}

func hasAncestorElement(node *html.Node, elementName string) bool {
	for parent := node.Parent; parent != nil; parent = parent.Parent {
		if parent.Type == html.ElementNode && parent.Data == elementName {
			return true
		}
	}

	return false
}

func extractSourceElementURLs(sourceNode *html.Node) []sourceElementURL {
	var urls []sourceElementURL
	for _, attribute := range sourceNode.Attr {
		switch attribute.Key {
		case "src":
			trimmedSource := strings.TrimSpace(attribute.Val)
			if trimmedSource != "" {
				urls = append(urls, sourceElementURL{URL: trimmedSource})
			}
		case "srcset":
			urls = append(urls, extractSrcsetURLs(attribute.Val)...)
		}
	}

	return urls
}

func extractSrcsetURLs(srcset string) []sourceElementURL {
	if strings.TrimSpace(srcset) == "" {
		return nil
	}

	var urls []sourceElementURL
	for _, candidate := range strings.Split(srcset, ",") {
		parts := strings.Fields(strings.TrimSpace(candidate))
		if len(parts) == 0 {
			continue
		}

		urls = append(urls, sourceElementURL{URL: parts[0], SourceSetWidth: sourceSetWidthFromQuery(parts[0])})
	}

	return urls
}

func sourceSetWidthFromQuery(rawURL string) int {
	parsedURL, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return 0
	}

	width, err := strconv.Atoi(parsedURL.Query().Get("width"))
	if err != nil {
		return 0
	}

	return width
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
		for _, ignoredPrefix := range ignoredUrlPrefixes {
			if strings.HasPrefix(parsedHref.Path, ignoredPrefix) {
				return true
			}
		}
	}

	for _, ignoredPrefix := range ignoredUrlPrefixes {
		if strings.HasPrefix(trimmedHref, ignoredPrefix) {
			return true
		}
	}

	return false
}

func shouldExcludeHref(rawHref string, includeMedia bool) bool {
	if hasHashPrefixedQuery(rawHref) || hasMailtoFragment(rawHref) || hasIgnoredPrefix(rawHref) {
		return true
	}

	return !includeMedia && hasAssetExtension(rawHref)
}

func (crawler Crawler) getPageResult(ctx context.Context, rawURL string, scopeURL *url.URL) (LinkResult, []extractedLink) {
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

	links, err := extractLinkReferences(bytes.NewReader(body), pageURL, crawler.IncludeMedia)
	if err != nil {
		result.Err = err
		return result, nil
	}

	var inScopeLinks []extractedLink
	for _, link := range links {
		linkURL, err := url.Parse(link.URL)
		if err != nil || !isInCrawlScope(linkURL, scopeURL, link.Media) {
			continue
		}

		inScopeLinks = append(inScopeLinks, link)
	}

	return result, inScopeLinks
}

func isInCrawlScope(linkURL *url.URL, scopeURL *url.URL, media bool) bool {
	if media {
		return isSameHost(linkURL, scopeURL)
	}

	return isInScope(linkURL, scopeURL)
}

func isSameHost(linkURL *url.URL, scopeURL *url.URL) bool {
	return linkURL != nil && scopeURL != nil && linkURL.Host == scopeURL.Host
}

func isInScope(linkURL *url.URL, scopeURL *url.URL) bool {
	if linkURL == nil || scopeURL == nil {
		return false
	}

	if linkURL.Host != scopeURL.Host {
		return false
	}

	scopePath := normalizeScopePath(scopeURL.Path)
	if scopePath == "/" {
		return true
	}

	linkPath := linkURL.Path
	if linkPath == "" {
		linkPath = "/"
	}

	if linkPath == strings.TrimSuffix(scopePath, "/") {
		return true
	}

	return strings.HasPrefix(linkPath, scopePath)
}

func normalizeScopePath(rawPath string) string {
	if rawPath == "" || rawPath == "/" {
		return "/"
	}

	if strings.HasSuffix(rawPath, "/") {
		return rawPath
	}

	return rawPath + "/"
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

func hasImageExtension(parsedURL *url.URL) bool {
	_, ok := imageExtensions[strings.ToLower(path.Ext(parsedURL.Path))]
	return ok
}

func imageBreakpointWidth(parsedURL *url.URL, sourceSetWidth int) int {
	if sourceSetWidth != 0 {
		return sourceSetWidth
	}

	width, err := strconv.Atoi(parsedURL.Query().Get("width"))
	if err != nil {
		return 0
	}

	return width
}

func responseSizeWarningThreshold(link LinkResult) (int64, bool) {
	parsedURL, err := url.Parse(strings.TrimSpace(link.URL))
	if err != nil {
		return 0, false
	}
	if hasImageExtension(parsedURL) {
		thresholdKB, ok := imageBreakpointSizeThresholdKB[imageBreakpointWidth(parsedURL, link.SourceSetWidth)]
		if ok {
			return thresholdKB * 1024, true
		}
	}

	thresholdKB, ok := assetExtensions[strings.ToLower(path.Ext(parsedURL.Path))]
	return thresholdKB * 1024, ok
}

func (link LinkResult) hasOversizeResponse() bool {
	threshold, ok := responseSizeWarningThreshold(link)
	if !ok {
		return false
	}

	return link.ResponseSize > threshold
}

func (crawler Crawler) isAssetURL(rawURL string) bool {
	if !crawler.IncludeMedia {
		return false
	}

	return hasAssetExtension(rawURL)
}
