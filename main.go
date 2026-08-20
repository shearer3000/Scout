package main

import (
	"context"
	"fmt"
	"os"
	"strconv"
	"time"

	"scout/crawler"
)

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: scout <url>")
		os.Exit(1)
	}

	result, err := crawler.Crawl(context.Background(), os.Args[1])
	if err != nil {
		fmt.Fprintf(os.Stderr, "error crawling page: %v\n", err)
		os.Exit(1)
	}

	for _, link := range result.Links {
		if link.Err != nil {
			fmt.Printf("%s\t%s\n", link.URL, "error")
			continue
		}

		fmt.Println(formatLinkStatus(link.URL, link.StatusCode, link.ResponseTime))
	}
}

func formatLinkStatus(link string, statusCode int, responseTime time.Duration) string {
	return link + "\t" + strconv.Itoa(statusCode) + "\t" + formatResponseTime(responseTime)
}

func formatResponseTime(responseTime time.Duration) string {
	return strconv.FormatInt(responseTime.Round(time.Millisecond).Milliseconds(), 10) + "ms"
}
