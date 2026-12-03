
```
                                                   ▄▄▄   
                                                   ███   
   ███████     ███████     ████     ███    ███  █████████
███         ███         ███    ███  ███    ███     ███   
   ████     ███         ███    ███  ███    ███     ███   
       ███  ███         ███    ███  ███    ███     ███   
███████        ███████     ████        ███████        ███
```


Simple Go app for plain HTTP GET crawling of same-domain anchor and image URLs found in a web page and prints their status codes, response types, response times, overall crawl time, and summary counts by HTTP status class.

Scout identifies its requests with this HTTP header:

```http
User-Agent: Scout Crawler
```

## Usage

By default, media/documents are skipped and only bad links are listed. Flags can be combined:

| <span style="color: #5fc581;">Cmd</span> | Description | Example |
| --- | --- | --- |
| <em style="color: #5fc581;">(default)</em> | Crawl pages and list warnings | `go run ./cmd https://example.com` |
| <code style="color: #5fc581;">--media</code> | Include media/documents | `go run ./cmd --media https://example.com` |
| <code style="color: #5fc581;">--media-ext</code> | Save matching media URLs and referring page URLs to a dated CSV (comma-separated extensions; implies `--media`) | `go run ./cmd --media-ext pdf https://example.com` |
| <code style="color: #5fc581;">--single</code> | Check only the supplied page's links | `go run ./cmd --single https://example.com/about/` |
| <code style="color: #5fc581;">--list</code> | List all links, not just warnings | `go run ./cmd --list https://example.com` |
| <code style="color: #5fc581;">--sitemap</code> | Save a sorted sitemap as text | `go run ./cmd --sitemap https://example.com` |
| <code style="color: #5fc581;">--scrape</code> | Save page metadata as JSON | `go run ./cmd --scrape https://example.com` |
| <code style="color: #5fc581;">--inventory</code> | Save a sorted list of page URLs and matching media URLs as text (comma-separated extensions; standalone) | `go run ./cmd --inventory pdf https://example.com` |
| <code style="color: #5fc581;">check-status</code> | Check each URL's first response from a list (green 2xx, yellow 3xx, red 4xx/5xx/errors; standalone) | `go run ./cmd check-status --file urls.txt` |
| <code style="color: #5fc581;">--progress=false</code> | Hide stderr progress | `go run ./cmd --progress=false https://example.com` |
| <code style="color: #5fc581;">--media --list</code> | Combine flags | `go run ./cmd --media --list https://example.com` |

`--media` includes same-host `src` URLs from images, video, audio, and `<source>` tags inside video/audio, including assets outside the starting page's path. Image `srcset` URLs are not scanned. Use `--list` to show successful assets as well as warnings.

`--media-ext` is CLI-only and accepts one or more comma-separated extensions (e.g. `pdf` or `pdf,docx`). It implies `--media`, skips non-matching assets while crawling HTML pages, and saves a CSV with `media_url,page_url` columns to `YYYY-MMM-ddTHHmm-media.csv` in the current directory (local time, 24-hour format). Each unique media URL/referring-page pair gets a row, sorted alphabetically by media URL and then page URL. Media without a known referring page has an empty `page_url`; no matches produces a header-only file. The filename is printed to `stdout`; no shell redirection is needed. Cannot be combined with `--sitemap` or `--scrape`.

`--single` processes only the supplied page. Its directly linked URLs are fetched to check status, speed, and size, but their HTML is not processed for further links or page metadata. With `--scrape --single`, only the supplied page's metadata is saved.

`--scrape` is CLI-only and writes page information out to `YYYY-MMM-ddTHHmm-scrape.json` (local time, 24-hour format).

`--sitemap` is CLI-only and writes unique, in-scope page URLs to `YYYY-MMM-ddTHHmm-sitemap.txt` (local time, 24-hour format).

`--inventory` is CLI-only and accepts one or more comma-separated extensions (e.g. `pdf` or `pdf,docx`). It crawls the whole site and writes `YYYY-MMM-ddTHHmm-inventory.txt` (local time, 24-hour format), one URL per line in alphabetical order. The file lists unique page URLs (excluding those with query strings or fragments) and media URLs matching the extensions (verbatim, including query strings), whatever their status code, so 404s and errors are included. Other assets are skipped. The filename is printed to `stdout`. Only `--progress` can be combined with it; see [ADR 0001](docs/adr/0001-inventory-flag.md).

`check-status` is CLI-only. It reads URLs from `--file <path>` or stdin (one per line, a JSON array, or a quoted list) with no entry limit, and makes one GET per URL without following redirects. It prints each URL on its own line in input order. In a terminal, URLs are green for 2xx, yellow for 3xx and red for 4xx, 5xx and errors. Status codes and redirect targets for non-2xx URLs are written to the daily log file. Colour is off when output is redirected or `NO_COLOR` is set. Exit codes: 0 if every URL returns 2xx, 1 if any doesn't, 2 for input or execution errors. See [ADR 0002](docs/adr/0002-check-status-command.md).


## Web app

Scout includes a server-rendered web interface built with `net/http`, htmx, Tailwind CSS, and Templ. Start it with:

```sh
go run ./cmd/web
```

Then open [http://localhost:8080](http://localhost:8080).

Set `SCOUT_ADDR` to override the default listen address (`:8080`). For example, to run a demo on port 18080 that only IIS on the same machine can reach, use PowerShell:

```powershell
$env:SCOUT_ADDR = "127.0.0.1:18080"
go run .\cmd\web
```


## 💡 ideas
* webapp UI harness "scout.app" (interactive progress updates via htmx, to contrast with SPAs)
* support  JS-rendered SPA content: github.com/chromedp/chromedp
* report on "heavy" images - needa sampling strategy rather than exhaustive check of every sourcset variation?
* flags an image not using a crop
* images without alt text (but not trying to be a replacement for a proper SEO tool...)
* checking for excessive video sizes (any asset really) ✅
* run on demand (after deployments)
* check for any unexpected tags (like an RTE macro that hasn't rendered correctly), fringe case tho

