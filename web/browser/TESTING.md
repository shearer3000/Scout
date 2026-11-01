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

Preset-card checks cover submitting from domain text, the plus icon below the
domain list, Enter/Space activation, and disabling the whole card while queuing.

Redirect-check tests cover drawer focus and dismissal, exclusive panels, quoted
input with invalid fragments, one queue job per list, four-column results,
issue highlighting, filtering by either URL, replay, submission errors, repeat
submission prevention, and the 100-entry limit. Redirect reports are deterministic
fixtures; the checker itself is exercised against local HTTP servers by Go tests.
