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

	"scout/crawler"
)

const (
	ansiGreen  = "\033[32m"
	ansiYellow = "\033[33m"
	ansiRed    = "\033[31m"
	ansiReset  = "\033[0m"
)

func runStatusCheckCLI(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("check-status", flag.ContinueOnError)
	flags.SetOutput(stderr)
	path := flags.String("file", "-", "read a URL list from this file, or - for stdin")
	showProgress := flags.Bool("progress", true, "show live check progress on stderr")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "usage: scout check-status [--file <path>] [--progress=false]")
		fmt.Fprintln(stderr, "Read HTTP(S) URLs: one per line, a JSON array, or a copied quoted list. There is no entry limit.")
		fmt.Fprintln(stderr, "Without --file, read stdin. Each URL's first response is reported; redirects are not followed.")
		fmt.Fprintln(stderr, "Rows are green for 2xx, yellow for 1xx/3xx, red for 4xx/5xx/errors (terminal only; set NO_COLOR to disable).")
		fmt.Fprintln(stderr, "Exit codes: 0 all 2xx; 1 report contains non-2xx; 2 input or execution failure.")
		flags.PrintDefaults()
	}
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 {
		flags.Usage()
		return 2
	}
	data, err := readStatusInput(*path, stdin)
	if err != nil {
		fmt.Fprintf(stderr, "error reading URL list: %v\n", err)
		return 2
	}
	inputs, err := crawler.ParseURLList(string(data))
	if err != nil {
		fmt.Fprintf(stderr, "invalid URL list: %v\n", err)
		return 2
	}
	progress := newProgressLine(stderr, *showProgress)
	result, err := (crawler.StatusChecker{OnProgress: progress.Update}).Check(ctx, inputs)
	progress.Done()
	if err != nil {
		fmt.Fprintf(stderr, "error checking URLs: %v\n", err)
		return 2
	}
	colour := useColour(stdout)
	if _, err := fmt.Fprintln(stdout, "URL\tStatus\tLocation"); err != nil {
		fmt.Fprintf(stderr, "error writing report: %v\n", err)
		return 2
	}
	code, ok, redirects, failures := 0, 0, 0, 0
	for _, row := range result.Rows {
		if _, err := fmt.Fprintln(stdout, formatStatusRow(row, colour)); err != nil {
			fmt.Fprintf(stderr, "error writing report: %v\n", err)
			return 2
		}
		switch statusColour(row) {
		case ansiGreen:
			ok++
		case ansiYellow:
			redirects++
		default:
			failures++
		}
		if !row.Passed() {
			code = 1
		}
	}
	fmt.Fprintf(stderr, "Checked %d entries: %d OK, %d redirects, %d errors.\n", len(result.Rows), ok, redirects, failures)
	return code
}

func readStatusInput(path string, stdin io.Reader) ([]byte, error) {
	if path == "-" {
		return io.ReadAll(stdin)
	}
	return os.ReadFile(path)
}

func formatStatusRow(row crawler.StatusResult, colour bool) string {
	status := "error"
	if row.Error == "" {
		status = strconv.Itoa(row.Status)
	}
	location := row.Location
	if location == "" {
		location = "-"
	}
	escape := strings.NewReplacer("\t", `\t`, "\r", `\r`, "\n", `\n`)
	line := escape.Replace(row.URL) + "\t" + status + "\t" + escape.Replace(location)
	if !colour {
		return line
	}
	return statusColour(row) + line + ansiReset
}

func statusColour(row crawler.StatusResult) string {
	switch {
	case row.Error != "" || row.Status >= 400:
		return ansiRed
	case row.Passed():
		return ansiGreen
	default:
		return ansiYellow
	}
}

// useColour reports whether writer is a terminal and NO_COLOR is unset.
func useColour(writer io.Writer) bool {
	if _, set := os.LookupEnv("NO_COLOR"); set {
		return false
	}
	file, ok := writer.(*os.File)
	if !ok {
		return false
	}
	info, err := file.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}
