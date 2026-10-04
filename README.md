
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
go run ./cmd --sitemap https://example.com       # Print a sorted sitemap
go run ./cmd --scrape https://example.com        # Save page metadata as JSON
go run ./cmd --progress=false https://example.com # Hide stderr progress
go run ./cmd --media --list https://example.com  # Combine flags
```

`--sitemap` is CLI-only and replaces the report/summary with unique, in-scope page URLs, one per line, sorted alphabetically (parents first). It includes broken links but omits query/fragment URLs and media/documents, even with `--media`; add `--single` to limit discovery to the starting page.

`--scrape` is CLI-only and writes a JSON array to `YYYY-MMM-dd-scrape.json` in the current directory, using the local date (for example, `2026-Oct-05-scrape.json`). It prints the filename instead of the normal report and overwrites an existing file with the same name. Records include the starting page and unique, in-scope page links, sorted by URL. Media/documents are excluded even with `--media`; `--single` includes the starting page and its directly discovered links. `--scrape` cannot be combined with `--sitemap`.

Each record has `url` (root-relative, preserving query strings and fragments), `name` (the first H1's text), `title` (the content of `<meta name="title">`, not the HTML `<title>`), and `description` (the content of `<meta name="description">`). Missing values are empty strings; failed or non-HTML pages have empty metadata. Only successfully fetched HTML is parsed. For example:

```json
[
     {
          "url": "/about/",
          "name": "About Us",
          "title": "About Example",
          "description": "Learn about Example."
     }
]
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


## 💡 ideas
* webapp UI harness "scout.app" (interactive progress updates via htmx, to contrast with SPAs)
* support  JS-rendered SPA content: github.com/chromedp/chromedp
* report on "heavy" images - needa sampling strategy rather than exhaustive check of every sourcset variation?
* flags an image not using a crop
* images without alt text (but not trying to be a replacement for a proper SEO tool...)
* checking for excessive video sizes (any asset really) ✅
* run on demand (after deployments)
* check for any unexpected tags (like an RTE macro that hasn't rendered correctly), fringe case tho


