# 0002. `check-status` command for colour-coded URL status checks

- **Date:** 2026-12-03
- **Status:** Built

## Context

When a site is migrated, we take a list of URLs from the live site (for
example, a `--inventory` file), swap the domain for the new beta host, and
need to know which of those URLs no longer return a `2xx` success. Some will redirect and
some will be missing.

Scout has no workflow that answers this directly:

- The crawl modes (default, `--list`, `--sitemap`, `--inventory`) start from a
  seed URL and discover links. They don't check a supplied list. ADR 0001 also
  keeps status data out of inventory output on purpose.
- `scout check-redirects` checks a supplied list, but a pass requires an
  initial `301` and a final `200`. It reports a URL that returns `200`
  directly as an issue, which is the opposite of what this workflow needs. It
  also caps input at 100 entries (`MaxRedirectEntries`), so a 153-line
  inventory is rejected. Its rules are shared with the web UI.
- The CLI has no colour output. Colour is used only in the web UI.

Adding a pass-rule flag to `check-redirects` would make one command do two
jobs. That would also change behaviour the web UI depends on.

## Decision

Add a CLI-only subcommand, `scout check-status`, that checks the first response
of each supplied URL and lists every URL, colour-coded by result.

```text
scout check-status --file 2026-Dec-03T1215-inventory.txt
scout check-status < urls.txt
```

- **Flags:** `--file <path>` (default `-` for stdin) and `--progress`, the same
  as `check-redirects`. No other flags are added.
- **Input:** parsed with `crawler.ParseURLList`, which shares its parsing with
  `crawler.ParseRedirectInput`, so the
  command accepts one URL per line, a JSON array or a copied quoted list. Only
  absolute HTTP(S) URLs without credentials are accepted. Invalid lines are
  reported as errors and the remaining URLs are still checked. Hosts aren't
  restricted, so any domain can be checked.
- **Limits:** none. The whole input is read and every entry is checked. The
  parser's 100-entry and 64 KB limits move out of the shared parsing code and
  into its callers, so `check-redirects` and the web UI keep those limits and
  `check-status` doesn't apply any.
- **Request:** one plain HTTP `GET` per URL. Redirects aren't followed, so the
  status recorded is the first response. Concurrency (4), the per-URL timeout
  (30s) and logging to the daily log file match `check-redirects`.
- **Output:** one line per input entry on stdout, in input order, containing
  only the URL. There is no header and no status or `Location` column:

  ```text
  https://beta.example.com/about-us/
  https://beta.example.com/contact
  https://beta.example.com/media/1001/old.pdf
  https://beta.example.com/slow/
  ```

  - Invalid input lines are printed as entered and coloured red.
  - Carriage returns and newlines in values are escaped so each entry stays on
    one line.
  - The status code, the `Location` of a 3xx response and the reason for an
    error are written to the daily log file for every non-`2xx` entry.
- **Colour:** each line is coloured by status class:

  | Colour | Statuses |
  | --- | --- |
  | Green | `2xx` |
  | Yellow | `3xx` and `1xx` |
  | Red | `4xx`, `5xx`, request errors, invalid input |

  Colour is applied only when stdout is a terminal and the `NO_COLOR`
  environment variable isn't set. When stdout is redirected or piped, the
  output is a plain URL list. No `--color` flag is added.
- **Summary:** stderr shows a one-line summary, for example
  `Checked 153 entries: 140 OK, 9 redirects, 4 errors.`
- **Exit codes:** `0` if every entry returns `2xx`, `1` if any entry doesn't,
  `2` for input or execution failures. These match `check-redirects`.
- **Implementation:** the command is dispatched from `main` alongside
  `check-redirects`, with CLI code in `cmd/status.go`. The crawler package gains
  a `StatusChecker` that reuses the bounded worker pool, timeout and logging
  pattern of `RedirectChecker`, but makes one non-following request per URL.
  `RedirectChecker` doesn't change. Colour handling lives in the CLI package.
- **Scope:** CLI only. The web UI doesn't change.

## Consequences

- A migration list can be checked in one command, and problem URLs show up in
  red or yellow in the terminal.
- Colour is the only per-URL signal on stdout. When output is redirected or
  piped, or `NO_COLOR` is set, the list doesn't show which URLs failed. The
  stderr summary, the exit code and the daily log file still report the
  results, and the log has each failing URL's status. Users who can't
  distinguish the colours need to use the log file. Adding a status column
  later would need a new decision.
- The CLI gets its first colour output and terminal detection. Windows
  terminals must support ANSI escape sequences, which the existing progress
  line already relies on.
- Scout now has two list-checking commands with different pass rules.
  `check-redirects` checks that redirects are correct, and `check-status` checks
  that URLs return `2xx`. Both share input parsing, so the input formats stay
  the same.
- Because redirects aren't followed, a `301` to a working page is reported in
  yellow and gives exit code `1`. To verify where redirects end up, use
  `check-redirects`.
- With no input limit, run time and memory grow with the size of the file. At 4
  concurrent requests and a 30s timeout, a worst-case run takes about 7.5
  seconds per URL. That's acceptable for a CLI-only tool with progress output
  and Ctrl+C cancellation. Users who want shorter runs can split the file.
- The input is read into memory in full, and results are kept until the report
  is printed in input order. This is fine for URL lists of any realistic size.
