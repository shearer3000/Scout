# Decision log


| Date | Decision / tradeoff | Why it was chosen |
| --- | --- | --- |
| 2026-08-20 | Go and plain HTTP GET crawling | Start with a small CLI that fetches server-delivered HTML, extracts links, and reports HTTP status, response time, and content type. This does not execute page JavaScript. |
| 2026-08-20 | Reusable crawler package; thin CLI wrapper | Separate crawling from command-line presentation so the same core can be tested independently and reused by other interfaces. |
| 2026-08-20 | Recursive same-domain traversal, backlinks, and nofollow handling | Expand from checking one page to following its descendants. Track visited URLs to avoid repeat traversal, retain referring pages for diagnosis, and skip links marked nofollow. |
| 2026-08-21 | Static sample sites as crawl regression fixtures | Exercise deep paths, circular links, structured pages, and request-header behavior against controlled local HTML rather than changing public websites. |
| 2026-08-24 | Live progress and warning-focused reporting | Make longer crawls observable through progress counters and duration reporting, while allowing users to list warning links instead of every successful result. |
| 2026-08-25 | Response-size warnings by asset type | Treat slow and oversized responses as issues alongside HTTP failures. Extension-specific size thresholds distinguish images, media, and documents instead of applying one limit to everything. |
| 2026-08-26 | Scope crawling to the seed URL's path, not just its host | Allow a section of a site to be checked without traversing unrelated sibling sections; normalize path boundaries so similarly named paths do not leak into the crawl. |
| 2026-08-26 | Single-page mode | Check the supplied page and its directly linked URLs without recursively processing those links' HTML, providing a narrower diagnostic workflow. |
| 2026-08-28 | Server-rendered web app: net/http, htmx, Templ, and Tailwind CSS | Reuse the Go crawler behind an interactive browser interface. Server-rendered HTML fragments and htmx polling keep job state on the server rather than introducing a separate SPA state model. |
| 2026-08-28 | Background jobs with a bounded queue and worker pool | Keep HTTP requests responsive while crawls run asynchronously; worker limits, queue capacity, and timeouts constrain concurrent work. |
| 2026-09-07 | Address filtering in the results view | Help users find relevant URLs within a crawl without having to scan the entire result list. |
| 2026-09-08 | Replay completed crawls | Start a fresh job with the previous crawl's address and media setting, making repeat checks easier without replacing the earlier result. |
| 2026-09-09 | Adopt the seed's final redirected URL as canonical crawl scope | Follow legitimate seed redirects to the destination host/path, then use that destination as the boundary for subsequent traversal. |
| 2026-09-10 | Multi-address submission and quick crawl | Start independent jobs for multiple addresses from one submission and provide a compact entry point for ad hoc checks. |
| 2026-09-23 | Media and documents excluded by default; opt in with --media | Make page-only crawling the default across CLI and web workflows, avoiding asset requests unless requested. This reverses the earlier media-included default. |
| 2026-10-02 | Sitemap output | Produce a unique, alphabetically sorted page-URL inventory, excluding media, query-string URLs, and fragments rather than mixing inventory output with diagnostic reports. |
| 2026-10-05 | CLI page-metadata scraping to JSON | Add a content-inventory workflow that records each page's URL, first heading, and title/description metadata through the reusable crawler's page callback. |
| 2026-10-08 | Path-only URL identity for scraping | Strip query parameters before fetching and deduplicating scrape URLs, avoiding repeated records for query variants. The trade-off is that genuinely distinct query-driven pages collapse to one identity. |
| 2026-10-08 | Save sitemap output directly to a dated text file | Make the URL inventory a reusable export without requiring users to redirect terminal output manually. |
| 2026-10-09 | Session-isolated, entirely in-memory web jobs | Isolate each browser session's history without a database or authenticated accounts. Expiry and job-count limits constrain retention; restarting loses sessions and results. |
| 2026-10-19 | Structured crawl logging to daily files | Give CLI and web crawls a shared diagnostic record. Log-file creation, writing, and closing failures are surfaced to the caller rather than silently ignored. |
| 2026-10-19 | Windows service behind an IIS reverse proxy | Run Scout independently of an interactive terminal, with service restart handling and an environment-configurable loopback listener; IIS provides the public-facing endpoint. |
| 2026-10-19 | Progressive, paginated loading of completed results | Render summaries separately and load filtered result rows in pages, avoiding one large HTML response while retaining address filtering and all/warnings views. |
| 2026-10-20 | Server-driven htmx batch submission and Playwright regressions | Replace custom fetch-based batch orchestration with server-rendered responses. Test the real Go handlers, Templ output, and htmx runtime for partial failures, polling, and navigation races. |
| 2026-10-22 | Cancellation of queued and running crawls | Let users stop unwanted work explicitly; queued jobs are skipped and running requests receive context cancellation without overwriting the cancelled job state. |
| 2026-10-22 | Secure session cookies for HTTPS hosting | Enable Secure cookies in the service configuration for deployment behind an HTTPS-terminating proxy, even though Scout's loopback connection remains HTTP. |
| 2026-10-30 | JSON-configured crawl presets | Define named groups of addresses outside the application code, with validated configuration and an environment override, so recurring crawl sets can be reused without rebuilding the app. |
| 2026-11-02 | Dedicated redirect-checking workflow in CLI and web | Check supplied URLs independently of recursive crawling. A pass requires an initial 301 and final 200; bounded concurrency, timeouts, and hop limits constrain redirect-chain checks. |