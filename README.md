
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

## Usage

```sh
go run ./cmd https://example.com
```

Common media/document URLs (like PDFs and images) are excluded by default. To include them in a crawl:

```sh
go run ./cmd --media https://example.com
```

To crawl the provided URL and check only links found on that page (without following links beyond that first level):

```sh
go run ./cmd --single https://example.com/about/
```

Bad links are listed by default. To include all discovered links in the report:

```sh
go run ./cmd --list https://example.com
```

To print a flat, alphabetically sorted sitemap of the starting URL and all discovered page links within its crawl scope:

```sh
go run ./cmd --sitemap https://example.com
```

Sitemap output contains one URL per line, with duplicates removed and parent URLs before their descendants. URLs containing a query string (`?`) or jump link/fragment (`#`) are omitted, not shortened. It replaces the status report and summary, includes broken page links, and excludes media/document URLs even when `--media` is supplied. Combine it with `--single` to limit discovery to the starting page, or `--progress=false` to disable progress on stderr. This option is CLI-only.

Combinations:

```sh
go run ./cmd --media --list https://example.com
```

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


Scout identifies its requests with this HTTP header:

```http
User-Agent: Scout Crawler
```



## ideas
* webapp UI harness "scout.app" (interactive progress updates via htmx, to contrast with SPAs)
* support  JS-rendered SPA content: github.com/chromedp/chromedp
* report on "heavy" images
* flags an image not using a crop
* images without alt text (but not trying to be a replacement for a proper SEO tool...)
* checking for excessive video sizes (any asset really)
* run on demand (after deployments)
* check for any unexpected tags (like an RTE macro that hasn't rendered correctly), fringe case tho


