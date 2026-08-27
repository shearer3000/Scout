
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

Common media/document URLs (like PDFs and images) are included by default. To exclude them from a crawl:

```sh
go run ./cmd --exclude-media https://example.com
```

To crawl the provided URL and check only links found on that page (without following links beyond that first level):

```sh
go run ./cmd --single https://example.com/about/
```

Bad links are listed by default. To include all discovered links in the report:

```sh
go run ./cmd --list-all https://example.com
```

Combinations:

```sh
go run ./cmd --exclude-media --list-all https://example.com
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


