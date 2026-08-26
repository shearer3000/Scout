
```
 ▄████████  ▄████████  ▄███████▄  ███    ███  ██████████ 
███    ███ ███    ███ ███     ███ ███    ███     ███     
███    █▀  ███    █▀  ███     ███ ███    ███     ███     
████████▄  ███        ███     ███ ███    ███     ███     
     █████ ███    █▄  ███     ███ ███    ███     ███     
███    ███ ███    ███ ███     ███ ███    ███     ███     
 ▀████████▀ ▀████████  ▀███████▀   ▀████████     ███     

```
Simple Go app for plain HTTP GET crawling of same-domain anchor URLs found in a web page and prints their status codes, response types, response times, overall crawl time, and summary counts by HTTP status class.

## Usage

```sh
go run ./cmd https://example.com
```

To include common media/document URLs (like PDFs and images) in crawl:

```sh
go run ./cmd --include-media https://example.com
```

To crawl and report only the provided URL:

```sh
go run ./cmd --single https://example.com/brand/page/
```

Scout chooses crawl depth from the URL path by convention. Root URLs and URLs with one path segment are deep crawls:

```sh
go run ./cmd https://example.com/brand/
```

URLs with more than one path segment crawl only that page and its direct links:

```sh
go run ./cmd https://example.com/brand/page/
```

Bad links are listed by default. To include all discovered links in the report:

```sh
go run ./cmd --list-all https://example.com
```

To include media/document URLs and all discovered links:

```sh
go run ./cmd --include-media --list-all https://example.com
```

To crawl one page only and list all direct links discovered on that page:

```sh
go run ./cmd --list-all https://example.com/brand/page/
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


