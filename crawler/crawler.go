package crawler

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"mime"
	"net/http"
	"net/url"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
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
	Client          *http.Client
	Logger          *slog.Logger
	CrawlID         string
	UserAgent       string
	Media           bool
	MediaExtensions []string
	Single          bool
	IgnoreQuery     bool
	OnProgress      func(Progress)
	OnPage          func(Page)
}

type Page struct {
	URL         string `json:"url"`
	Name        string `json:"name"`
	Title       string `json:"title"`
	Description string `json:"description"`
}

type CrawlResult struct {
	PageURL  string
	Links    []LinkResult
	Duration time.Duration
}

type StatusSummary struct {
	TwoXX         int
	ThreeXX       int
	FourXX        int
	FiveXX        int
	Other         int
	TotalSlow     int
	TotalOversize int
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
	Slow           bool
	Oversize       bool
	Backlinks      []string
	Err            error
}

func Crawl(ctx context.Context, rawURL string) (CrawlResult, error) {
	return Crawler{}.Crawl(ctx, rawURL)
}

func (crawler Crawler) Crawl(ctx context.Context, rawURL string) (result CrawlResult, crawlErr error) {
	pageURL, err := url.Parse(rawURL)
	if err != nil || pageURL.Scheme == "" || pageURL.Host == "" {
		return CrawlResult{}, errInvalidURL
	}
	start := time.Now()
	logger := crawler.Logger
	if logger == nil {
		file, err := OpenCrawlLog(start)
		if err != nil {
			return CrawlResult{}, err
		}
		defer func() {
			crawlErr = errors.Join(crawlErr, file.Close())
		}()
		logger = slog.New(slog.NewTextHandler(file, nil))
	}
	crawlID := crawler.CrawlID
	if crawlID == "" {
		crawlID = uuid.NewString()
	}
	logger = logger.With("crawl_id", crawlID, "domain", strings.ToLower(pageURL.Hostname()))
	checked, warnings := 0, 0
	completed := false
	logger.InfoContext(ctx, "crawl_started")
	defer func() {
		duration := time.Since(start)
		level, outcome := slog.LevelError, "failed"
		switch {
		case errors.Is(crawlErr, context.DeadlineExceeded):
			level, outcome = slog.LevelWarn, "timed_out"
		case errors.Is(crawlErr, context.Canceled):
			level, outcome = slog.LevelWarn, "cancelled"
		case crawlErr == nil && completed:
			level, outcome = slog.LevelInfo, "completed"
			result.Duration = duration
		}
		logger.Log(ctx, level, "crawl_finished",
			"duration_ms", duration.Milliseconds(), "outcome", outcome,
			"checked", checked, "warnings", warnings)
	}()

	if !crawler.isAssetURL(pageURL.String()) {
		normalizeURLPathTrailingSlash(pageURL)
	}
	normalizeCrawlURL(pageURL, crawler.IgnoreQuery)

	seedURL := pageURL.String()
	fetched := make(map[string]LinkResult)
	visited := make(map[string]bool)
	linksByURL := make(map[string]*LinkResult)
	linksByFetchURL := make(map[string][]*LinkResult)
	var linkOrder []string
	queue := []string{seedURL}
	queued := map[string]bool{seedURL: true}
	scopeURL := pageURL

	for len(queue) > 0 {
		if err := ctx.Err(); err != nil {
			return CrawlResult{}, err
		}
		currentURL := queue[0]
		queue = queue[1:]
		delete(queued, currentURL)

		if visited[currentURL] {
			continue
		}
		visited[currentURL] = true
		crawler.reportProgress(len(fetched), len(queue)+1, len(linksByURL))

		pageResult, links, finalURL := crawler.getPageResult(ctx, currentURL, scopeURL, currentURL == seedURL)
		checked++
		if pageResult.HasWarning() {
			warnings++
		}
		if err := ctx.Err(); err != nil {
			return CrawlResult{}, err
		}
		if currentURL == seedURL && finalURL != nil {
			scopeURL = finalURL
		}
		fetched[currentURL] = pageResult
		for _, currentLink := range linksByFetchURL[currentURL] {
			mergeLinkMetadata(currentLink, pageResult)
		}

		if pageResult.Err != nil {
			if currentURL == seedURL {
				return CrawlResult{}, pageResult.Err
			}

			continue
		}

		for _, link := range links {
			linkURL, err := url.Parse(link.URL)
			if err != nil {
				continue
			}
			normalizeCrawlURL(linkURL, crawler.IgnoreQuery)
			fetchURL := linkURL.String()
			if crawler.IgnoreQuery {
				link.URL = fetchURL
			}
			linkResult, ok := linksByURL[link.URL]
			if !ok {
				linkResult = &LinkResult{URL: link.URL, SourceSetWidth: link.SourceSetWidth}
				if fetchedResult, ok := fetched[fetchURL]; ok {
					mergeLinkMetadata(linkResult, fetchedResult)
				}

				linksByURL[link.URL] = linkResult
				linksByFetchURL[fetchURL] = append(linksByFetchURL[fetchURL], linkResult)
				linkOrder = append(linkOrder, link.URL)
			} else if link.SourceSetWidth != 0 && linkResult.SourceSetWidth == 0 {
				linkResult.SourceSetWidth = link.SourceSetWidth
			}

			addBacklink(linkResult, currentURL)
			if !visited[fetchURL] && !queued[fetchURL] {
				queue = append(queue, fetchURL)
				queued[fetchURL] = true
			}
		}
		crawler.reportProgress(len(fetched), len(queue), len(linksByURL))
	}

	if err := ctx.Err(); err != nil {
		return CrawlResult{}, err
	}
	result = CrawlResult{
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
		completed = true
		return result, nil
	}

	sort.Strings(linkOrder)
	if seedResult := fetched[seedURL]; seedResult.HasWarning() {
		result.Links = append(result.Links, seedResult)
	}
	for _, link := range linkOrder {
		result.Links = append(result.Links, *linksByURL[link])
	}
	completed = true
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
		if link.Slow {
			summary.TotalSlow++
		}
		if link.Oversize {
			summary.TotalOversize++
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
	return link.Slow
}

func (link LinkResult) HasOversizeWarning() bool {
	return link.Oversize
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

func extractLinks(reader io.Reader, baseURL *url.URL, includeMedia bool) ([]string, error) {
	linkReferences, err := extractLinkReferences(reader, baseURL, includeMedia, nil)
	if err != nil {
		return nil, err
	}

	links := make([]string, 0, len(linkReferences))
	for _, link := range linkReferences {
		links = append(links, link.URL)
	}

	return links, nil
}

func extractLinkReferences(reader io.Reader, baseURL *url.URL, includeMedia bool, allowedMediaExtensions map[string]bool) ([]extractedLink, error) {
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

			if shouldExcludeHref(href, includeMedia, allowedMediaExtensions) {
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
		for _, mediaLink := range extractMediaLinks(document, baseURL, allowedMediaExtensions) {
			if seen[mediaLink.URL] {
				continue
			}

			seen[mediaLink.URL] = true
			links = append(links, mediaLink)
		}
	}

	return links, nil
}

func extractMediaLinks(document *html.Node, baseURL *url.URL, allowedMediaExtensions map[string]bool) []extractedLink {
	var links []extractedLink
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		isMediaTag := node.Data == "img" || node.Data == "video" || node.Data == "audio"
		isMediaSource := node.Data == "source" && node.Parent != nil &&
			(node.Parent.Data == "video" || node.Parent.Data == "audio")
		if node.Type == html.ElementNode && (isMediaTag || isMediaSource) {
			for _, attribute := range node.Attr {
				if attribute.Key != "src" {
					continue
				}

				trimmedSource := strings.TrimSpace(attribute.Val)
				if trimmedSource == "" {
					continue
				}

				mediaURL, err := url.Parse(trimmedSource)
				if err != nil {
					continue
				}

				resolvedURL := baseURL.ResolveReference(mediaURL)
				if len(allowedMediaExtensions) > 0 && !hasMatchingExtension(resolvedURL.String(), allowedMediaExtensions) {
					continue
				}
				links = append(links, extractedLink{
					URL:            resolvedURL.String(),
					SourceSetWidth: sourceSetWidthFromQuery(trimmedSource),
					Media:          true,
				})
			}
		}

		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(document)

	return links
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

func shouldExcludeHref(rawHref string, includeMedia bool, allowedMediaExtensions map[string]bool) bool {
	if hasHashPrefixedQuery(rawHref) || hasMailtoFragment(rawHref) || hasIgnoredPrefix(rawHref) {
		return true
	}

	if !hasAssetExtension(rawHref) {
		return false
	}

	if !includeMedia {
		return true
	}

	if len(allowedMediaExtensions) > 0 {
		return !hasMatchingExtension(rawHref, allowedMediaExtensions)
	}

	return false
}

func (crawler Crawler) getPageResult(ctx context.Context, rawURL string, scopeURL *url.URL, adoptFinalScope bool) (LinkResult, []extractedLink, *url.URL) {
	start := time.Now()
	result := LinkResult{URL: rawURL}
	page := Page{URL: rawURL}
	processPage := !crawler.Single || adoptFinalScope
	if processPage && crawler.OnPage != nil && !crawler.isAssetURL(rawURL) {
		defer func() { crawler.OnPage(page) }()
	}

	response, err := crawler.getPage(ctx, rawURL)
	if err != nil {
		result.Err = err
		return result, nil, nil
	}
	defer response.Body.Close()
	if adoptFinalScope {
		scopeURL = response.Request.URL
	}

	body, err := io.ReadAll(response.Body)
	result.StatusCode = response.StatusCode
	result.ResponseType = responseMediaType(response)
	result.ResponseTime = time.Since(start)
	result.ResponseSize = int64(len(body))
	setLinkWarningFlags(&result)
	if err != nil {
		result.Err = err
		return result, nil, scopeURL
	}
	if response.StatusCode < http.StatusOK || response.StatusCode >= http.StatusMultipleChoices {
		return result, nil, scopeURL
	}

	if crawler.isAssetURL(rawURL) {
		return result, nil, scopeURL
	}

	if result.ResponseType != "" && result.ResponseType != "text/html" {
		return result, nil, scopeURL
	}

	if !processPage {
		return result, nil, scopeURL
	}

	if crawler.OnPage != nil {
		page, err = extractPageMetadata(bytes.NewReader(body), rawURL)
		if err != nil {
			result.Err = err
			return result, nil, scopeURL
		}
	}

	links, err := extractLinkReferences(bytes.NewReader(body), response.Request.URL, crawler.includeMedia(), normalizeMediaExtensions(crawler.MediaExtensions))
	if err != nil {
		result.Err = err
		return result, nil, scopeURL
	}

	var inScopeLinks []extractedLink
	for _, link := range links {
		linkURL, err := url.Parse(link.URL)
		if err != nil || !isInCrawlScope(linkURL, scopeURL, link.Media) {
			continue
		}

		inScopeLinks = append(inScopeLinks, link)
	}

	return result, inScopeLinks, scopeURL
}

func extractPageMetadata(reader io.Reader, pageURL string) (Page, error) {
	page := Page{URL: pageURL}
	document, err := html.Parse(reader)
	if err != nil {
		return page, err
	}

	var headingFound, titleFound, descriptionFound bool
	var headingText func(*html.Node) string
	headingText = func(node *html.Node) string {
		if node.Type == html.TextNode {
			return node.Data
		}
		if node.Type == html.ElementNode && (node.Data == "script" || node.Data == "style") {
			return ""
		}
		var text strings.Builder
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			text.WriteString(headingText(child))
		}
		return text.String()
	}
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode {
			if node.Data == "h1" && !headingFound {
				page.Name = strings.Join(strings.Fields(headingText(node)), " ")
				headingFound = true
			}
			if node.Data == "meta" {
				var name, content string
				for _, attribute := range node.Attr {
					switch attribute.Key {
					case "name":
						name = strings.ToLower(strings.TrimSpace(attribute.Val))
					case "content":
						content = strings.TrimSpace(attribute.Val)
					}
				}
				if name == "title" && !titleFound {
					page.Title = content
					titleFound = true
				}
				if name == "description" && !descriptionFound {
					page.Description = content
					descriptionFound = true
				}
			}
		}
		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(document)
	return page, nil
}

func responseMediaType(response *http.Response) string {
	mediaType, _, err := mime.ParseMediaType(response.Header.Get("Content-Type"))
	if err != nil {
		return ""
	}

	return strings.ToLower(mediaType)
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
	setLinkWarningFlags(link)
}

func addBacklink(link *LinkResult, backlink string) {
	for _, existing := range link.Backlinks {
		if existing == backlink {
			return
		}
	}

	link.Backlinks = append(link.Backlinks, backlink)
}

func normalizeCrawlURL(pageURL *url.URL, ignoreQuery bool) {
	pageURL.Fragment = ""
	pageURL.RawFragment = ""
	if ignoreQuery {
		pageURL.RawQuery = ""
		pageURL.ForceQuery = false
	}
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

func setLinkWarningFlags(link *LinkResult) {
	link.Slow = link.ResponseTime > defaultTimeThreshold
	link.Oversize = link.hasOversizeResponse()
}

func normalizeMediaExtensions(extensions []string) map[string]bool {
	var normalized map[string]bool
	for _, ext := range extensions {
		ext = strings.ToLower(strings.TrimSpace(ext))
		if ext == "" || ext == "." {
			continue
		}
		if !strings.HasPrefix(ext, ".") {
			ext = "." + ext
		}
		if normalized == nil {
			normalized = make(map[string]bool, len(extensions))
		}
		normalized[ext] = true
	}
	return normalized
}

func hasMatchingExtension(rawURL string, allowed map[string]bool) bool {
	if len(allowed) == 0 {
		return false
	}

	parsedURL, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil {
		return false
	}

	return allowed[strings.ToLower(path.Ext(parsedURL.Path))]
}

func HasMediaExtension(rawURL string, extensions []string) bool {
	if allowed := normalizeMediaExtensions(extensions); len(allowed) > 0 {
		return hasMatchingExtension(rawURL, allowed)
	}

	return hasAssetExtension(rawURL)
}

func (crawler Crawler) isAssetURL(rawURL string) bool {
	if !crawler.includeMedia() {
		return false
	}

	return hasAssetExtension(rawURL) || hasMatchingExtension(rawURL, normalizeMediaExtensions(crawler.MediaExtensions))
}

func (crawler Crawler) includeMedia() bool {
	return crawler.Media || len(normalizeMediaExtensions(crawler.MediaExtensions)) > 0
}
