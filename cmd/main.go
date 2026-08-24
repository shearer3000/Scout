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
	flag.CommandLine.Parse(expandCombinedShortFlags(os.Args[1:]))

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

	fmt.Printf("overall\t%s\n", formatOverallTime(result.Duration))
	fmt.Printf("link count\t%d\n", len(links))
}

func expandCombinedShortFlags(args []string) []string {
	expanded := make([]string, 0, len(args))
	for _, argument := range args {
		if !isCombinedShortFlag(argument) {
			expanded = append(expanded, argument)
			continue
		}

		for _, shortFlag := range argument[1:] {
			expanded = append(expanded, "-"+string(shortFlag))
		}
	}

	return expanded
}

func isCombinedShortFlag(argument string) bool {
	if len(argument) < 3 || argument[0] != '-' || argument[1] == '-' || argument == "-" {
		return false
	}

	for _, shortFlag := range argument[1:] {
		if shortFlag != 'a' && shortFlag != 'w' {
			return false
		}
	}

	return true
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

func formatOverallTime(duration time.Duration) string {
	return fmt.Sprintf("%.1fs", duration.Seconds())
}
