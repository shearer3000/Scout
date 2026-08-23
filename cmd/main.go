package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"strconv"
	"time"

	"scout/crawler"
)

func main() {
	includeAssets := flag.Bool("assets", false, "include common asset URLs (pdf/images) in results")
	includeAssetsShort := flag.Bool("a", false, "shortcut for --assets")
	warningsOnly := flag.Bool("warning", false, "show problem links only")
	warningsOnlyShort := flag.Bool("w", false, "shortcut for --warning")
	warningThreshold := flag.Duration("warning-threshold", crawler.DefaultWarningThreshold, "response time threshold for --warning")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: scout [-a|--assets] [-w|--warning] [--warning-threshold duration] <url>")
		flag.PrintDefaults()
	}
	flag.Parse()

	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(1)
	}

	result, err := crawler.Crawler{IncludeAssets: *includeAssets || *includeAssetsShort}.Crawl(context.Background(), flag.Arg(0))
	if err != nil {
		fmt.Fprintf(os.Stderr, "error crawling page: %v\n", err)
		os.Exit(1)
	}

	warningMode := *warningsOnly || *warningsOnlyShort
	links := result.Links
	if warningMode {
		links = result.Warnings(*warningThreshold)
	}

	for _, link := range links {
		if link.Err != nil {
			fmt.Printf("%s\t%s\n", link.URL, "error")
			continue
		}

		fmt.Println(formatLinkStatus(link.URL, link.StatusCode, link.ResponseType, link.ResponseTime))
	}
}

func formatLinkStatus(link string, statusCode int, responseType string, responseTime time.Duration) string {
	return link + "\t" + strconv.Itoa(statusCode) + "\t" + formatResponseType(responseType) + "\t" + formatResponseTime(responseTime)
}

func formatResponseType(responseType string) string {
	if responseType == "" {
		return "unknown"
	}

	return responseType
}

func formatResponseTime(responseTime time.Duration) string {
	return strconv.FormatInt(responseTime.Round(time.Millisecond).Milliseconds(), 10) + "ms"
}
