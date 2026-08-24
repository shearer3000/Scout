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
	includeAssets := flag.Bool("assets", false, "include common asset URLs (pdf/images) in results")
	includeAssetsShort := flag.Bool("a", false, "shortcut for --assets")
	warningsOnly := flag.Bool("warning", false, "show problem links only")
	warningsOnlyShort := flag.Bool("w", false, "shortcut for --warning")
	warningThreshold := flag.Duration("warning-threshold", crawler.DefaultWarningThreshold, "response time threshold for --warning")
	showProgress := flag.Bool("progress", true, "show live crawl progress on stderr")
	flag.Usage = func() {
		fmt.Fprintln(os.Stderr, "usage: scout [-a|--assets] [-w|--warning] [--warning-threshold duration] [--progress=false] <url>")
		flag.PrintDefaults()
	}
	flag.CommandLine.Parse(expandCombinedShortFlags(os.Args[1:]))

	if flag.NArg() != 1 {
		flag.Usage()
		os.Exit(1)
	}

	progress := newProgressLine(os.Stderr, *showProgress)
	result, err := crawler.Crawler{
		IncludeAssets: *includeAssets || *includeAssetsShort,
		OnProgress:    progress.Update,
	}.Crawl(context.Background(), flag.Arg(0))
	progress.Done()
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
