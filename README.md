
```
 ▄████████  ▄████████  ▄███████▄  ███    ███  ██████████ 
███    ███ ███    ███ ███     ███ ███    ███     ███     
███    █▀  ███    █▀  ███     ███ ███    ███     ███     
████████▄  ███        ███     ███ ███    ███     ███     
     █████ ███    █▄  ███     ███ ███    ███     ███     
███    ███ ███    ███ ███     ███ ███    ███     ███     
 ▀████████▀ ▀████████  ▀███████▀   ▀████████     ███     

```
Simple Go app for plain HTTP GET crawling of same-domain anchor and image URLs found in a web page and prints their status codes, response types, response times, overall crawl time, and summary counts by HTTP status class.

Scout identifies its requests with this HTTP header:

```http
User-Agent: Scout Crawler
```

## Usage

By default, media/documents are skipped and only bad links are listed. Flags can be combined:

```sh
go run ./cmd https://example.com                 # Crawl pages
go run ./cmd --media https://example.com         # Include media/documents
go run ./cmd --single https://example.com/about/ # Check only this page's links
go run ./cmd --list https://example.com          # List all links
go run ./cmd --sitemap https://example.com       # Save a sorted sitemap as text
go run ./cmd --scrape https://example.com        # Save page metadata as JSON
go run ./cmd --progress=false https://example.com # Hide stderr progress
go run ./cmd --media --list https://example.com  # Combine flags
```

`--media` includes same-host `src` URLs from images, video, audio, and `<source>` tags inside video/audio, including assets outside the starting page's path. Image `srcset` URLs are not scanned. Use `--list` to show successful assets as well as warnings.

`--single` processes only the supplied page. Its directly linked URLs are fetched to check status, speed, and size, but their HTML is not processed for further links or page metadata. With `--scrape --single`, only the supplied page's metadata is saved.

`--scrape` treats each URL path as one page: all query strings and fragments are removed before queueing, including those on the starting URL. Each path is fetched once and exported as a root-relative URL without a query or fragment. Query-dependent pages (for example, `?page=2` or `?id=123`) are not exported separately. Ordinary crawls preserve query variants as distinct pages and retain original fragment URLs in link reports, but fragment variants share one fetch.

`--sitemap` is CLI-only and writes unique, in-scope page URLs to `YYYY-MMM-dd-sitemap.txt` in the current directory, one per line, sorted alphabetically (parents first). Like `--scrape`, it prints the filename instead of the report/summary and overwrites that day's file on subsequent runs. It includes broken links but omits query/fragment URLs and media/documents, even with `--media`; add `--single` to limit discovery to the starting page.


## Web app

Scout includes a server-rendered web interface built with `net/http`, htmx, Tailwind CSS, and Templ. Start it with:

```sh
go run ./cmd/web
```

Then open [http://localhost:8080](http://localhost:8080). Submitted crawls run in the background with two concurrent workers and a 30-minute timeout. Job state is held in memory and resets when the process stops.

The initial page loads htmx, Tailwind's browser build, and web fonts from CDNs. Regenerate the checked-in Templ Go source after editing `.templ` files:

```sh
go generate ./...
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


