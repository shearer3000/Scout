package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"scout/crawler"
)

func main() {
	var includeAssets bool
	flag.BoolVar(&includeAssets, "assets", false, "include common asset URLs (pdf/images) in results")
	flag.BoolVar(&includeAssets, "a", false, "shortcut for --assets")
	outputFilter := flag.String("filter", "all", "output filter: all|warnings")
	responseTimeThreshold := flag.Duration("response-time-threshold", crawler.DefaultResponseTimeWarningThreshold, "response time threshold for warning filtering")
	showProgress := flag.Bool("progress", true, "show live crawl progress on stderr")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: scout [-a|--assets] [--filter all|warnings] [--response-time-threshold duration] [--progress=false] <url>")
		flag.PrintDefaults()
	}
	flag.CommandLine.Parse(os.Args[1:])

	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(1)
	}

	filterMode, err := normalizeOutputFilter(*outputFilter)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		flag.Usage()
		os.Exit(1)
	}

	progress := newProgressLine(os.Stderr, *showProgress)
	result, err := crawler.Crawler{
		IncludeAssets: includeAssets,
		OnProgress:    progress.Update,
	}.Crawl(context.Background(), flag.Arg(0))
	progress.Done()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error crawling page: %v\n", err)
		os.Exit(1)
	}

	links := result.Links
	if filterMode == "warnings" {
		links = result.Warnings(*responseTimeThreshold)
	}

	for _, link := range links {
		if link.Err != nil {
			fmt.Printf("%s\t%s\n", link.URL, "error")
			continue
		}

		fmt.Println(formatLinkStatus(link.URL, link.StatusCode, link.ResponseType, link.ResponseTime))
	}

	fmt.Printf("[%s] urls %d\n", formatOverallTime(result.Duration), len(links))
}

func normalizeOutputFilter(raw string) (string, error) {
	filterMode := strings.ToLower(strings.TrimSpace(raw))
	if filterMode == "all" || filterMode == "warnings" {
		return filterMode, nil
	}

	return "", errors.New("invalid --filter value: use all or warnings")
}

type progressLine struct {
	writer  io.Writer
	enabled bool
}

func newProgressLine(writer io.Writer, enabled bool) *progressLine {
	return &progressLine{
		writer:  writer,
		enabled: enabled,
	}
}

func (line *progressLine) Update(progress crawler.Progress) {
	if !line.enabled {
		return
	}

	fmt.Fprintf(line.writer, "\r%s\033[K", formatProgressLine(progress))
}

func (line *progressLine) Done() {
	if !line.enabled {
		return
	}

	fmt.Fprint(line.writer, "\r\033[K")
}

func formatProgressLine(progress crawler.Progress) string {
	total := progress.Checked + progress.Queued
	return fmt.Sprintf("[%d%%] checked %d/%d", progressPercent(progress), progress.Checked, total)
}

func progressPercent(progress crawler.Progress) int {
	total := progress.Checked + progress.Queued
	if total == 0 {
		return 0
	}

	return progress.Checked * 100 / total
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
