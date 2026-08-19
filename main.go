package main

import (
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"

	"golang.org/x/net/html"
)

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

	response, err := http.Get(pageURL.String())
	if err != nil {
		fmt.Fprintf(os.Stderr, "error fetching page: %v\n", err)
		os.Exit(1)
	}
	defer response.Body.Close()

	if response.StatusCode < 200 || response.StatusCode >= 300 {
		fmt.Fprintf(os.Stderr, "error fetching page: %s\n", response.Status)
		os.Exit(1)
	}

	links, err := extractLinks(response.Body, pageURL)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error parsing page: %v\n", err)
		os.Exit(1)
	}

	for _, link := range links {
		fmt.Println(link)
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

				links = append(links, baseURL.ResolveReference(linkURL).String())
			}
		}

		for child := node.FirstChild; child != nil; child = child.NextSibling {
			walk(child)
		}
	}
	walk(document)

	return links, nil
}
