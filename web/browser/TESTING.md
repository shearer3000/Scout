# HTMX browser regressions

From this directory, run:

```powershell
npm ci
npx playwright install chromium
npm test
```

The suite starts an opt-in Go test server on `127.0.0.1:18947`, using the real
handlers, Templ output, and HTMX 4 runtime. Crawls are deterministic fixtures;
no submitted websites are contacted. Each test has a separate browser session.
The fixture is skipped during ordinary Go test runs.

Tests exercise unsuccessful responses, reordered navigation/polling, clearing
history during requests, backlink retries and keyboard behaviour, filtering
during pagination, partial batch submissions, and quick-crawl autofocus without
interfering with modal focus or its keyboard shortcuts.
