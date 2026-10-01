package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"

	"scout/crawler"
)

func main() {
	media := flag.Bool("media", false, "include common media and document URLs (pdf/images/video/audio) in results")
	single := flag.Bool("single", false, "crawl the provided URL and check only links discovered on that page (no deeper traversal)")
	list := flag.Bool("list", false, "show all links, not just warning links")
	sitemap := flag.Bool("sitemap", false, "print an alphabetically sorted list of page URLs only (excludes media, query strings, and fragments)")
	showProgress := flag.Bool("progress", true, "show live crawl progress on stderr")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: scout [--media] [--single] [--list] [--sitemap] [--progress=false] <url>")
		flag.PrintDefaults()
	}
	flag.CommandLine.Parse(os.Args[1:])

	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(1)
	}

	progress := newProgressLine(os.Stderr, *showProgress)
	result, err := crawler.Crawler{
		Media:      *media && !*sitemap,
		Single:     *single,
		OnProgress: progress.Update,
	}.Crawl(context.Background(), flag.Arg(0))
	progress.Done()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error crawling page: %v\n", err)
		os.Exit(1)
	}

	if *sitemap {
		for _, pageURL := range sitemapURLs(result) {
			fmt.Println(pageURL)
		}
		return
	}

	links := reportLinks(result, *list || *single)

	fmt.Println(formatLinkStatusHeader())
	for _, link := range links {
		if link.Err != nil {
			fmt.Printf("%s\t%s\n", link.URL, "error")
			continue
		}

		fmt.Println(formatLinkStatus(link))
	}

	fmt.Println(formatCrawlSummary(result))
}

func sitemapURLs(result crawler.CrawlResult) []string {
	unique := make(map[string]bool, len(result.Links)+1)
	unique[result.PageURL] = true
	for _, link := range result.Links {
		unique[link.URL] = true
	}

	urls := make([]string, 0, len(unique))
	for pageURL := range unique {
		if strings.ContainsAny(pageURL, "?#") {
			continue
		}
		urls = append(urls, pageURL)
	}
	sort.Strings(urls)
	return urls
}

func reportLinks(result crawler.CrawlResult, list bool) []crawler.LinkResult {
	if list {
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

func formatLinkStatusHeader() string {
	return "====[ link status ]====\nURL\tStatus\tResponse Type\tResponse Time\tResponse Size (KB)\tSlow\tOversize"
}

func formatLinkStatus(link crawler.LinkResult) string {
	return link.URL + "\t" +
		strconv.Itoa(link.StatusCode) + "\t" +
		formatResponseType(link.ResponseType) + "\t" +
		formatResponseTime(link.ResponseTime) + "\t" +
		formatResponseSize(link.ResponseSize) + "\t" +
		strconv.FormatBool(link.Slow) + "\t" +
		strconv.FormatBool(link.Oversize)
}

func formatResponseSize(responseSize int64) string {
	return fmt.Sprintf("%.1f", float64(responseSize)/1024)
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
		summary.TotalSlow,
		summary.TotalOversize,
	)
}
