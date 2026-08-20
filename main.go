package main

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"time"

	"golang.org/x/net/html"
)

const crawlerUserAgent = "Scout Crawler"

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: scout <url>")
		os.Exit(1)
	}

	pageURL, err := url.Parse(os.Args[1])
	if err != nil || pageURL.Scheme == "" || pageURL.Host == "" {
		fmt.Fprintln(os.Stderr, "error: provide a valid absolute URL")
		os.Exit(1)
	}

	response, err := getPage(pageURL.String())
	if err != nil {
		fmt.Fprintf(os.Stderr, "error fetching page: %v\n", err)
		os.Exit(1)
	}
	defer response.Body.Close()

	links, err := extractLinks(response.Body, pageURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error parsing page: %v\n", err)
		os.Exit(1)
	}

	for _, link := range links {
		statusCode, responseTime, err := getResponseInfo(link)
		if err != nil {
			fmt.Printf("%s\t%s\n", link, "error")
			continue
		}

		fmt.Println(formatLinkStatus(link, statusCode, responseTime))
	}
}

func extractLinks(reader io.Reader, baseURL *url.URL) ([]string, error) {
	document, err := html.Parse(reader)
	if err != nil {
		return nil, err
	}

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
				if resolvedURL.Host != baseURL.Host {
					continue
				}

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

func getResponseInfo(rawURL string) (int, time.Duration, error) {
	start := time.Now()

	response, err := getPage(rawURL)
	if err != nil {
		return 0, 0, err
	}
	defer response.Body.Close()

	_, _ = io.Copy(io.Discard, response.Body)

	return response.StatusCode, time.Since(start), nil
}

func getPage(rawURL string) (*http.Response, error) {
	request, err := http.NewRequest(http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	request.Header.Set("User-Agent", crawlerUserAgent)

	return http.DefaultClient.Do(request)
}

func formatLinkStatus(link string, statusCode int, responseTime time.Duration) string {
	return link + "\t" + strconv.Itoa(statusCode) + "\t" + responseTime.String()
}
