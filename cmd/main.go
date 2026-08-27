package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strconv"
	"time"

	"scout/crawler"
)

func main() {
	excludeMedia := flag.Bool("exclude-media", false, "exclude common media and document URLs (pdf/images/video/audio) from results")
	single := flag.Bool("single", false, "crawl the provided URL and check only links discovered on that page (no deeper traversal)")
	listAll := flag.Bool("list-all", false, "show all links, not just warning links")
	showProgress := flag.Bool("progress", true, "show live crawl progress on stderr")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: scout [--exclude-media] [--single] [--list-all] [--progress=false] <url>")
		flag.PrintDefaults()
	}
	flag.CommandLine.Parse(os.Args[1:])

	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(1)
	}

	progress := newProgressLine(os.Stderr, *showProgress)
	result, err := crawler.Crawler{
		ExcludeMedia: *excludeMedia,
		Single:       *single,
		OnProgress:   progress.Update,
	}.Crawl(context.Background(), flag.Arg(0))
	progress.Done()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error crawling page: %v\n", err)
		os.Exit(1)
	}

	links := reportLinks(result, *listAll || *single)

	for _, link := range links {
		if link.Err != nil {
			fmt.Printf("%s\t%s\n", link.URL, "error")
			continue
		}

		fmt.Println(formatLinkStatus(link.URL, link.StatusCode, link.ResponseType, link.ResponseTime))
	}

	fmt.Println(formatCrawlSummary(result))
}

func reportLinks(result crawler.CrawlResult, listAll bool) []crawler.LinkResult {
	if listAll {
		return result.Links
	}

	return result.Warnings()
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

func formatCrawlSummary(result crawler.CrawlResult) string {
	return fmt.Sprintf(
		"====[ crawl finished in %s ]====\n%s",
		formatOverallTime(result.Duration),
		formatStatusSummary(result.StatusSummary()),
	)
}

func formatStatusSummary(summary crawler.StatusSummary) string {
	return fmt.Sprintf(
		"2xx\t%d\n3xx\t%d\n4xx\t%d\n5xx\t%d\nOther\t%d\nSlow\t%d\nOversize\t%d",
		summary.TwoXX,
		summary.ThreeXX,
		summary.FourXX,
		summary.FiveXX,
		summary.Other,
		summary.Slow,
		summary.Oversize,
	)
}
