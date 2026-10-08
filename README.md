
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

`--scrape` is CLI-only and writes page information out to `YYYY-MMM-ddTHHmm-scrape.json` (local time, 24-hour format).

`--sitemap` is CLI-only and writes unique, in-scope page URLs to `YYYY-MMM-ddTHHmm-sitemap.txt` (local time, 24-hour format).


## Web app

Scout includes a server-rendered web interface built with `net/http`, htmx, Tailwind CSS, and Templ. Start it with:

```sh
go run ./cmd/web
```

Then open [http://localhost:8080](http://localhost:8080). Submitted crawls run in the background with two concurrent workers and a 30-minute timeout. Job state is held in memory and resets when the process stops.

Crawls belong to an anonymous browser session, identified by an HttpOnly, SameSite=Lax cookie. Other sessions cannot list, view, replay, or clear your crawls. Tabs in the same browser share a session; another browser or private window starts a separate session. This is browser isolation, not authenticated user accounts: possession of the session cookie grants access.

Idle sessions expire after four hours, and completed or failed crawls expire one hour after their last update. Cleanup runs every minute and when a request resolves its session. Limits are 20 stored crawls per session, 200 globally, and 1,000 sessions; job limits return HTTP 429 and session capacity returns HTTP 503. These are job-count limits, not a hard byte-level memory cap. Defaults are defined in `web/job/store.go`.

Clearing or expiring a session removes its jobs. Workers skip removed queued jobs; already-running crawls finish within their timeout, but their results are discarded. Expired cookies are replaced with a fresh, empty session. Restarting loses all sessions and results; multiple server instances need sticky routing to keep a session on the same instance.

Direct HTTPS enables Secure cookies automatically. When deploying behind an HTTPS-terminating reverse proxy, set `SCOUT_SECURE_COOKIES=true` and serve the public app only over HTTPS. Leave it unset for local HTTP development. Responses disable caching, and cross-site writes are rejected.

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


