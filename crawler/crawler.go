package crawler

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"time"

	"golang.org/x/net/html"
)

const DefaultUserAgent = "Scout Crawler"

type Crawler struct {
	Client    *http.Client
	UserAgent string
}

type CrawlResult struct {
	PageURL string
	Links   []LinkResult
}

type LinkResult struct {
	URL          string
	StatusCode   int
	ResponseType string
	ResponseTime time.Duration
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

	response, err := crawler.getPage(ctx, pageURL.String())
	if err != nil {
		return CrawlResult{}, err
	}
	defer response.Body.Close()

	links, err := extractLinks(response.Body, pageURL)
	if err != nil {
		return CrawlResult{}, err
	}

	result := CrawlResult{
		PageURL: pageURL.String(),
		Links:   make([]LinkResult, 0, len(links)),
	}
	for _, link := range links {
		statusCode, responseType, responseTime, err := crawler.getResponseInfo(ctx, link)
		result.Links = append(result.Links, LinkResult{
			URL:          link,
			StatusCode:   statusCode,
			ResponseType: responseType,
			ResponseTime: responseTime,
			Err:          err,
		})
	}

	return result, nil
}

func (result CrawlResult) ByURL() map[string]LinkResult {
	byURL := make(map[string]LinkResult, len(result.Links))
	for _, link := range result.Links {
		byURL[link.URL] = link
	}

	return byURL
}

func extractLinks(reader io.Reader, baseURL *url.URL) ([]string, error) {
	document, err := html.Parse(reader)
	if err != nil {
		return nil, err
	}

	seen := make(map[string]bool)
	var links []string
	var walk func(*html.Node)
	walk = func(node *html.Node) {
		if node.Type == html.ElementNode && node.Data == "a" {
			for _, attribute := range node.Attr {
				if attribute.Key != "href" || attribute.Val == "" {
					continue
				}

				linkURL, err := url.Parse(attribute.Val)
				if err != nil {
					continue
				}

				resolvedURL := baseURL.ResolveReference(linkURL)
				if resolvedURL.Host != baseURL.Host || seen[resolvedURL.String()] {
					continue
				}

				seen[resolvedURL.String()] = true
				links = append(links, resolvedURL.String())
			}
		}

		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(document)

	return links, nil
}

func (crawler Crawler) getResponseInfo(ctx context.Context, rawURL string) (int, string, time.Duration, error) {
	start := time.Now()

	response, err := crawler.getPage(ctx, rawURL)
	if err != nil {
		return 0, "", 0, err
	}
	defer response.Body.Close()

	_, _ = io.Copy(io.Discard, response.Body)

	return response.StatusCode, response.Header.Get("Content-Type"), time.Since(start), nil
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
