
```
 ▄████████  ▄████████  ▄███████▄  ███    ███  ██████████ 
███    ███ ███    ███ ███     ███ ███    ███     ███     
███    █▀  ███    █▀  ███     ███ ███    ███     ███     
████████▄  ███        ███     ███ ███    ███     ███     
     █████ ███    █▄  ███     ███ ███    ███     ███     
███    ███ ███    ███ ███     ███ ███    ███     ███     
 ▀████████▀ ▀████████  ▀███████▀   ▀████████     ███     

```
Simple Go app for plain HTTP GET crawling of same-domain anchor URLs found in a web page and prints their status codes, response types, response times, and overall crawl time.

## Usage

```sh
go run ./cmd https://example.com
```

To include common asset URLs (like PDFs and images) in crawl results:

```sh
go run ./cmd --assets https://example.com
```

Shortcut form:

```sh
go run ./cmd -a https://example.com
```

To show only problem links, use warning mode:

```sh
go run ./cmd --warning https://example.com
```

Shortcut form:

```sh
go run ./cmd -w https://example.com
```

Flags can be combined, for example:

```sh
go run ./cmd -aw https://example.com
```

Warning mode prints links with non-2xx response codes, response times over `500ms`, or crawl errors. The response-time threshold can be changed:

```sh
go run ./cmd --warning --warning-threshold 750ms https://example.com
```

Each discovered same-domain link is printed once on its own line with the URL, status code, response type, and response time in rounded milliseconds separated by tabs. After the link rows, Scout prints the overall crawl time in seconds to one decimal place. Relative links are resolved against the page URL, and anchors marked with `rel="nofollow"` are skipped.

By default, common asset links (for example `.pdf`, `.jpg`, `.png`) are excluded. Use `--assets` to include them in output; even when included, Scout does not recursively crawl links found from those asset URLs.

The crawler logic is also available as a Go package:

```go
result, err := crawler.Crawl(ctx, "https://example.com")
if err != nil {
     // handle error
}

for _, link := range result.Links {
     // link.URL, link.StatusCode, link.ResponseType, link.ResponseTime, link.Backlinks, link.Err
}

// result.Duration contains the overall crawl duration.

warnings := result.Warnings(crawler.DefaultWarningThreshold)
for _, link := range warnings {
     // links with non-2xx status codes, slow responses, or crawl errors
}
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


