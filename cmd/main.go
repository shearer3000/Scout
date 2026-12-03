package main

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"os/signal"
	"sort"
	"strconv"
	"strings"
	"time"

	"scout/crawler"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "check-redirects" {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		code := runRedirectCheckCLI(ctx, os.Args[2:], os.Stdin, os.Stdout, os.Stderr)
		stop()
		os.Exit(code)
	}
	if len(os.Args) > 1 && os.Args[1] == "check-status" {
		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
		code := runStatusCheckCLI(ctx, os.Args[2:], os.Stdin, os.Stdout, os.Stderr)
		stop()
		os.Exit(code)
	}
	media := flag.Bool("media", false, "include common media and document URLs (pdf/images/video/audio) in results")
	mediaExt := flag.String("media-ext", "", "write matching media URLs and referring page URLs to YYYY-MMM-ddTHHmm-media.csv (e.g. pdf or pdf,docx); implies --media")
	single := flag.Bool("single", false, "crawl the provided URL and check only links discovered on that page (no deeper traversal)")
	list := flag.Bool("list", false, "show all links, not just warning links")
	sitemap := flag.Bool("sitemap", false, "write sorted page URLs to YYYY-MMM-ddTHHmm-sitemap.txt (excludes media, query strings, and fragments)")
	scrape := flag.Bool("scrape", false, "write page metadata to YYYY-MMM-ddTHHmm-scrape.json with root-relative URLs")
	showProgress := flag.Bool("progress", true, "show live crawl progress on stderr")
	inventory := flag.String("inventory", "", "write sorted page URLs and matching media URLs to YYYY-MMM-ddTHHmm-inventory.txt (e.g. pdf or pdf,docx); cannot be combined with other flags except --progress")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: scout [--media] [--single] [--list] [--media-ext <ext[,ext...]> | --sitemap | --scrape] [--progress=false] <url>")
		fmt.Fprintln(os.Stderr, "       scout --inventory <ext[,ext...]> [--progress=false] <url>")
		fmt.Fprintln(os.Stderr, "       scout check-redirects [--file <path> | --file -] [--progress=false]")
		fmt.Fprintln(os.Stderr, "       scout check-status [--file <path> | --file -] [--progress=false]")
		flag.PrintDefaults()
	}
	flag.CommandLine.Parse(os.Args[1:])

	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(1)
	}

	setFlags := make(map[string]bool)
	flag.Visit(func(f *flag.Flag) { setFlags[f.Name] = true })
	if setFlags["inventory"] {
		os.Exit(runInventory(*inventory, setFlags, *showProgress, flag.Arg(0)))
	}

	mediaExtensions, err := parseMediaExtensions(*mediaExt)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", err)
		os.Exit(1)
	}

	outputModes := 0
	if *scrape {
		outputModes++
	}
	if *sitemap {
		outputModes++
	}
	if len(mediaExtensions) > 0 {
		outputModes++
	}
	if outputModes > 1 {
		fmt.Fprintln(os.Stderr, "error: --scrape, --sitemap, and --media-ext cannot be combined")
		os.Exit(1)
	}

	pages := make([]crawler.Page, 0)
	var onPage func(crawler.Page)
	if *scrape {
		onPage = func(page crawler.Page) { pages = append(pages, page) }
	}

	includeMedia := (*media || len(mediaExtensions) > 0) && !*sitemap && !*scrape

	progress := newProgressLine(os.Stderr, *showProgress)
	result, err := crawler.Crawler{
		Media:           includeMedia,
		MediaExtensions: mediaExtensions,
		Single:          *single,
		IgnoreQuery:     *scrape,
		OnProgress:      progress.Update,
		OnPage:          onPage,
	}.Crawl(context.Background(), flag.Arg(0))
	progress.Done()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error crawling page: %v\n", err)
		os.Exit(1)
	}

	if *scrape {
		filename, err := writeScrape(pages, time.Now())
		if err != nil {
			fmt.Fprintf(os.Stderr, "error writing scrape file: %v\n", err)
			os.Exit(1)
		}
		fmt.Println(filename)
		return
	}

	if *sitemap {
		filename, err := writeSitemap(result, time.Now())
		if err != nil {
			fmt.Fprintf(os.Stderr, "error writing sitemap file: %v\n", err)
			os.Exit(1)
		}
		fmt.Println(filename)
		return
	}

	if len(mediaExtensions) > 0 {
		filename, err := writeMedia(result, mediaExtensions, time.Now())
		if err != nil {
			fmt.Fprintf(os.Stderr, "error writing media file: %v\n", err)
			os.Exit(1)
		}
		fmt.Println(filename)
		return
	}

	links := reportLinks(result, *list)

	fmt.Println(formatLinkStatusHeader())
	for _, link := range links {
		if link.Err != nil {
			fmt.Printf("%s\t%s\n", crawler.DisplayURL(link.URL), "error")
			continue
		}

		fmt.Println(formatLinkStatus(link))
	}

	fmt.Println(formatCrawlSummary(result))
}

func scrapePages(pages []crawler.Page) ([]crawler.Page, error) {
	unique := make(map[string]crawler.Page, len(pages))
	for _, page := range pages {
		pageURL, err := url.Parse(page.URL)
		if err != nil {
			return nil, err
		}
		pageURL.Scheme = ""
		pageURL.Host = ""
		pageURL.User = nil
		pageURL.RawQuery = ""
		pageURL.ForceQuery = false
		pageURL.Fragment = ""
		pageURL.RawFragment = ""
		if pageURL.Path == "" {
			pageURL.Path = "/"
		}
		page.URL = pageURL.String()
		if _, exists := unique[page.URL]; !exists {
			unique[page.URL] = page
		}
	}
	result := make([]crawler.Page, 0, len(unique))
	for _, page := range unique {
		result = append(result, page)
	}
	sort.Slice(result, func(first, second int) bool { return result[first].URL < result[second].URL })
	return result, nil
}

func writeScrape(pages []crawler.Page, date time.Time) (string, error) {
	pages, err := scrapePages(pages)
	if err != nil {
		return "", err
	}
	data, err := json.MarshalIndent(pages, "", "  ")
	if err != nil {
		return "", err
	}
	filename := date.Format("2006-Jan-02T1504") + "-scrape.json"
	if err := os.WriteFile(filename, append(data, '\n'), 0644); err != nil {
		return "", err
	}
	return filename, nil
}

func writeSitemap(result crawler.CrawlResult, date time.Time) (string, error) {
	urls := sitemapURLs(result)
	data := strings.Join(urls, "\n")
	if len(urls) > 0 {
		data += "\n"
	}
	filename := date.Format("2006-Jan-02T1504") + "-sitemap.txt"
	if err := os.WriteFile(filename, []byte(data), 0644); err != nil {
		return "", err
	}
	return filename, nil
}

func writeMedia(result crawler.CrawlResult, extensions []string, date time.Time) (string, error) {
	rows := append([][]string{{"media_url", "page_url"}}, mediaRows(result, extensions)...)
	var data strings.Builder
	if err := csv.NewWriter(&data).WriteAll(rows); err != nil {
		return "", err
	}
	filename := date.Format("2006-Jan-02T1504") + "-media.csv"
	if err := os.WriteFile(filename, []byte(data.String()), 0644); err != nil {
		return "", err
	}
	return filename, nil
}

func runInventory(rawExtensions string, setFlags map[string]bool, showProgress bool, seedURL string) int {
	for name := range setFlags {
		if name != "inventory" && name != "progress" {
			fmt.Fprintf(os.Stderr, "error: --inventory cannot be combined with --%s\n", name)
			return 1
		}
	}
	extensions, err := parseMediaExtensions(rawExtensions)
	if err != nil {
		fmt.Fprintf(os.Stderr, "error: %v\n", strings.Replace(err.Error(), "--media-ext", "--inventory", 1))
		return 1
	}
	if len(extensions) == 0 {
		fmt.Fprintln(os.Stderr, "error: --inventory requires at least one extension (e.g. pdf)")
		return 1
	}

	progress := newProgressLine(os.Stderr, showProgress)
	result, err := crawler.Crawler{
		Media:           true,
		MediaExtensions: extensions,
		OnProgress:      progress.Update,
	}.Crawl(context.Background(), seedURL)
	progress.Done()
	if err != nil {
		fmt.Fprintf(os.Stderr, "error crawling page: %v\n", err)
		return 1
	}

	filename, err := writeInventory(result, extensions, time.Now())
	if err != nil {
		fmt.Fprintf(os.Stderr, "error writing inventory file: %v\n", err)
		return 1
	}
	fmt.Println(filename)
	return 0
}

func writeInventory(result crawler.CrawlResult, extensions []string, date time.Time) (string, error) {
	urls := inventoryURLs(result, extensions)
	data := strings.Join(urls, "\n")
	if len(urls) > 0 {
		data += "\n"
	}
	filename := date.Format("2006-Jan-02T1504") + "-inventory.txt"
	if err := os.WriteFile(filename, []byte(data), 0644); err != nil {
		return "", err
	}
	return filename, nil
}

// inventoryURLs lists every discovered URL regardless of status. Media URLs are
// kept verbatim; page URLs with a query string or fragment are dropped.
func inventoryURLs(result crawler.CrawlResult, extensions []string) []string {
	candidates := make([]string, 0, len(result.Links)+1)
	candidates = append(candidates, result.PageURL)
	for _, link := range result.Links {
		candidates = append(candidates, link.URL)
	}

	unique := make(map[string]bool, len(candidates))
	for _, candidate := range candidates {
		if crawler.HasMediaExtension(candidate, extensions) || !strings.ContainsAny(candidate, "?#") {
			unique[candidate] = true
		}
	}

	urls := make([]string, 0, len(unique))
	for candidate := range unique {
		urls = append(urls, candidate)
	}
	sort.Strings(urls)
	return urls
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

func parseMediaExtensions(raw string) ([]string, error) {
	if strings.TrimSpace(raw) == "" {
		return nil, nil
	}

	parts := strings.Split(raw, ",")
	seen := make(map[string]bool, len(parts))
	extensions := make([]string, 0, len(parts))
	for _, part := range parts {
		ext := strings.ToLower(strings.TrimSpace(part))
		ext = strings.TrimPrefix(ext, ".")
		if ext == "" || strings.ContainsAny(ext, "./\\ ") {
			return nil, fmt.Errorf("invalid --media-ext value %q", raw)
		}
		ext = "." + ext
		if seen[ext] {
			continue
		}
		seen[ext] = true
		extensions = append(extensions, ext)
	}
	return extensions, nil
}

func mediaRows(result crawler.CrawlResult, extensions []string) [][]string {
	pagesByURL := make(map[string]map[string]bool)
	if crawler.HasMediaExtension(result.PageURL, extensions) {
		pagesByURL[result.PageURL] = make(map[string]bool)
	}
	for _, link := range result.Links {
		if !crawler.HasMediaExtension(link.URL, extensions) {
			continue
		}
		if pagesByURL[link.URL] == nil {
			pagesByURL[link.URL] = make(map[string]bool)
		}
		for _, pageURL := range link.Backlinks {
			pagesByURL[link.URL][pageURL] = true
		}
	}

	rows := make([][]string, 0)
	for mediaURL, pageURLs := range pagesByURL {
		if len(pageURLs) == 0 {
			rows = append(rows, []string{mediaURL, ""})
			continue
		}
		for pageURL := range pageURLs {
			rows = append(rows, []string{mediaURL, pageURL})
		}
	}
	sort.Slice(rows, func(first, second int) bool {
		if rows[first][0] == rows[second][0] {
			return rows[first][1] < rows[second][1]
		}
		return rows[first][0] < rows[second][0]
	})
	return rows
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
	return crawler.DisplayURL(link.URL) + "\t" +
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
