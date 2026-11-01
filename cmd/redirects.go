package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"scout/crawler"
)

func runRedirectCheckCLI(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("check-redirects", flag.ContinueOnError)
	flags.SetOutput(stderr)
	path := flags.String("file", "-", "read a redirect list from this file, or - for stdin")
	showProgress := flags.Bool("progress", true, "show live check progress on stderr")
	flags.Usage = func() {
		fmt.Fprintln(stderr, "usage: scout check-redirects [--file <path>] [--progress=false]")
		fmt.Fprintln(stderr, "Read up to 100 HTTP(S) URLs: one per line, a JSON array, or a copied quoted list.")
		fmt.Fprintln(stderr, "Without --file, read stdin. A pass requires an initial 301 and a final 200; intermediate redirects are allowed.")
		fmt.Fprintln(stderr, "Exit codes: 0 all pass; 1 report contains issues; 2 input or execution failure.")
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
	data, err := readRedirectInput(*path, stdin)
	if err != nil {
		fmt.Fprintf(stderr, "error reading redirect list: %v\n", err)
		return 2
	}
	inputs, err := crawler.ParseRedirectInput(string(data))
	if err != nil {
		fmt.Fprintf(stderr, "invalid redirect list: %v\n", err)
		return 2
	}
	progress := newProgressLine(stderr, *showProgress)
	result, err := (crawler.RedirectChecker{OnProgress: progress.Update}).Check(ctx, inputs)
	progress.Done()
	if err != nil {
		fmt.Fprintf(stderr, "error checking redirects: %v\n", err)
		return 2
	}
	if _, err := fmt.Fprintln(stdout, "URL\t301?\tFinal landing URL\tHTTP status"); err != nil {
		fmt.Fprintf(stderr, "error writing report: %v\n", err)
		return 2
	}
	code, passed := 0, 0
	escape := strings.NewReplacer("\t", `\t`, "\r", `\r`, "\n", `\n`)
	for _, row := range result.Rows {
		finalURL := row.FinalURL
		if finalURL == "" {
			finalURL = "-"
		}
		if _, err := fmt.Fprintf(stdout, "%s\t%s\t%s\t%s\n", escape.Replace(row.URL),
			crawler.RedirectInitialStatus(row), escape.Replace(finalURL), escape.Replace(crawler.RedirectFinalStatus(row))); err != nil {
			fmt.Fprintf(stderr, "error writing report: %v\n", err)
			return 2
		}
		if row.Passed() {
			passed++
		} else {
			code = 1
		}
	}
	fmt.Fprintf(stderr, "Checked %d entries: %d passed, %d issues.\n", len(result.Rows), passed, len(result.Rows)-passed)
	return code
}

func readRedirectInput(path string, stdin io.Reader) (data []byte, readErr error) {
	reader := stdin
	if path != "-" {
		file, err := os.Open(path)
		if err != nil {
			return nil, err
		}
		defer func() { readErr = errors.Join(readErr, file.Close()) }()
		reader = file
	}
	return io.ReadAll(io.LimitReader(reader, crawler.MaxRedirectInputBytes+1))
}
