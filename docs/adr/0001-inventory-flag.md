# 0001. `--inventory` flag for a flat page and media URL list

- **Date:** 2026-12-03
- **Status:** Built

## Context

Scout already has two related output modes:

- `--sitemap` writes sorted page URLs to `YYYY-MMM-ddTHHmm-sitemap.txt`. It
  excludes media and any URL with a query string or fragment.
- `--media-ext` writes matching media URLs and the pages that refer to them to
  `YYYY-MMM-ddTHHmm-media.csv`.

These modes can't be combined. That makes it hard to get one complete, flat
list of a site's pages and documents, for example to plan a site migration. A
typical use case is a client site, such as `https://example.com/`, where we
need every existing page and PDF in one text file.

## Decision

Add a CLI flag, `--inventory <ext[,ext...]>`, that produces a single deduplicated
text file of same-domain URLs sorted alphabetically.

```text
scout --inventory pdf https://example.com/
```

- **Output:** writes `YYYY-MMM-ddTHHmm-inventory.txt` in the working directory
  with one absolute URL per line, sorted with `sort.Strings`, and ends with a
  trailing newline. The CLI prints the filename, the same as other file modes.
- **Contents:**
  - **Pages:** the seed URL plus every same-domain page URL the crawl
    discovers. Page URLs follow the `--sitemap` rules: URLs with `?` or `#`
    are excluded.
  - **Media:** same-domain URLs whose path ends in one of the supplied
    extensions, kept verbatim including any query string.
  - **Excluded:** media of other types and off-domain URLs.
- **Extensions:** parsed with the existing `parseMediaExtensions`, so values are
  case-insensitive, an optional leading `.` is accepted, input is comma
  separated, and invalid values are rejected. The flag requires at least one
  extension.
- **Crawl:** runs with `Media: true` and `MediaExtensions` set to the supplied
  list so the crawler checks matching media URLs without traversing into them.
  It always does a full-site crawl.
- **Exclusivity:** `--inventory` is a standalone flow. Combining it with any
  other crawl or output flag (`--single`, `--list`, `--media`, `--media-ext`,
  `--sitemap`, `--scrape`) is an error. Only `--progress` is allowed, because
  it affects stderr display only.
- **Status codes:** every discovered URL is listed verbatim, including 4xx, 5xx
  and request errors, because the goal is a complete list of URLs referenced on
  the site. Status reporting stays in the default table output.
- **Implementation:** `runInventory`, `writeInventory` and `inventoryURLs` live
  next to `writeSitemap` in `cmd/main.go` and reuse `parseMediaExtensions` and
  `crawler.HasMediaExtension`. The crawler package doesn't change.
- **Scope:** CLI only. The web UI is unchanged.

## Consequences

- Users get one file covering pages and documents, so they no longer have to
  merge sitemap and media outputs by hand.
- `--inventory` overlaps with `--sitemap` and `--media-ext`. The shared helpers
  keep the filtering rules consistent across the three modes.
- Because media is requested, the crawl makes extra requests for matching
  media URLs, so it's slower than `--sitemap` on document-heavy sites.
- The output has no referrer or status data. Users who need that data should
  run `--media-ext` or the default report.
