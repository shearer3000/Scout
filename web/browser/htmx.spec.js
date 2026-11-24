const { test, expect } = require("@playwright/test");

const activity = (page, suffix) => page.locator(`.activity-item[data-crawl-id$="-${suffix}"]`);
const deferred = () => {
  let resolve;
  const promise = new Promise((done) => { resolve = done; });
  return { promise, resolve };
};

test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => {
    window.testPageErrors = [];
    window.testFinishedRequests = [];
    window.addEventListener("error", (event) => window.testPageErrors.push(event.message));
    window.addEventListener("unhandledrejection", (event) => window.testPageErrors.push(String(event.reason)));
    document.addEventListener("htmx:finally:request", (event) => window.testFinishedRequests.push(event.detail.ctx.request.action));
  });
  await page.route("https://**/*", async (route) => {
    if (route.request().url().includes("htmx.org@4.0.0/")) {
      await route.fulfill({ path: require.resolve("htmx.org"), contentType: "text/javascript" });
    } else {
      await route.abort();
    }
  });
  await page.goto("/");
  // These tests cover behaviour without depending on Tailwind's CDN compiler.
  await page.addStyleTag({
    content: `
      .hidden { display: none !important; }
      .preset-domains-inline { display: none; }
    `
  });
});

test.afterEach(async ({ page }) => {
  expect(await page.evaluate(() => window.testPageErrors)).toEqual([]);
});

test("presets push drawer dismisses with Escape, close, and toggle and restores focus", async ({ page }) => {
  const toggle = page.getByRole("button", { name: "Crawler presets", exact: true });
  const panel = page.getByRole("dialog", { name: "Crawler presets" });
  await toggle.click();
  await expect(panel).toBeVisible();
  await expect(page.locator("body")).toHaveClass(/presets-open/);
  expect(await panel.evaluate(dialog => dialog.matches(":modal"))).toBe(false);
  await expect(toggle).toHaveAttribute("aria-expanded", "true");
  await expect(page.getByRole("button", { name: "Close presets" })).toBeFocused();
  await page.keyboard.press("Escape");
  await expect(panel).not.toBeVisible();
  await expect(toggle).toBeFocused();
  await expect(toggle).toHaveAttribute("aria-expanded", "false");
  await expect(page.locator("body")).not.toHaveClass(/presets-open/);
  await toggle.click();
  await page.getByRole("button", { name: "Close presets" }).click();
  await expect(panel).not.toBeVisible();
  await expect(toggle).toBeFocused();
  await toggle.click();
  await toggle.click();
  await expect(panel).not.toBeVisible();
});

test("presets push drawer leaves the page interactive and closes before a new crawl modal", async ({ page }) => {
  await page.getByRole("button", { name: "Crawler presets", exact: true }).click();
  const panel = page.getByRole("dialog", { name: "Crawler presets" });
  await activity(page, "b").click();
  await expect(page.locator("#results")).toContainText("b.example");
  await expect(panel).toBeVisible();
  await page.getByRole("button", { name: /^New crawl/ }).click();
  await expect(panel).not.toBeVisible();
  await expect(page.locator("body")).not.toHaveClass(/presets-open/);
  await expect(page.locator("#crawl-modal")).toBeVisible();
  await expect(page.locator("#url")).toBeFocused();
});

test("running a preset disables repeat submission and updates activity without count messages", async ({ page }) => {
  const received = deferred();
  const release = deferred();
  let submissions = 0;
  await page.route("**/api/presets/trigger", async (route) => {
    submissions++;
    received.resolve();
    await release.promise;
    await route.continue();
  });
  await page.getByRole("button", { name: "Crawler presets", exact: true }).click();
  const panel = page.getByRole("dialog", { name: "Crawler presets" });
  await expect(panel).not.toContainText("2 domains");
  await expect(panel).toContainText("preset-a.example");
  const run = panel.getByRole("button", { name: /Run Preset/ });
  await expect(run).toHaveClass(/preset-card.*rounded-lg bg-zinc-800.*hover:bg-zinc-700/);
  await run.hover();
  await expect(page.locator("#preset-preview")).toBeVisible();
  await expect(page.locator("#preset-preview")).toContainText("preset-a.example");
  await run.click();
  await received.promise;
  await expect(run).toBeDisabled();
  release.resolve();
  await expect(run).toBeEnabled();
  await expect(page.locator("#crawl-list")).toContainText("preset-a.example");
  await expect(page.locator("#crawl-list")).toContainText("preset-b.example");
  await expect(panel.getByRole("status")).toBeEmpty();
  expect(submissions).toBe(1);
  await expect(panel).toBeVisible();
});

test("preset feedback distinguishes partial success from a full session", async ({ page }) => {
  const fill = await page.request.post("/crawls/batch", {
    form: { formID: "quick-crawl-form", url: Array.from({ length: 16 }, (_, index) => `fill-${index}.example`).join(",") }
  });
  expect(fill.status()).toBe(202);
  await page.reload();
  await page.getByRole("button", { name: "Crawler presets", exact: true }).click();
  const panel = page.getByRole("dialog", { name: "Crawler presets" });
  const run = panel.getByRole("button", { name: /Run Preset/ });
  await run.click();
  await expect(panel.getByRole("status")).toContainText("Crawl capacity reached.");
  await expect(panel.getByRole("status").locator("p")).toHaveCount(1);
  await expect(run).toBeEnabled();
  await expect(page.locator(".activity-item")).toHaveCount(20);
  await run.click();
  await expect(panel.getByRole("status").locator("p")).toHaveCount(2);
  await expect(panel.getByRole("status")).toContainText("Crawl capacity reached.");
  await expect(panel).not.toContainText("domains queued.");
  await expect(run).toBeEnabled();
  await expect(page.locator(".activity-item")).toHaveCount(20);
});

test("preset errors stay in the panel and allow retry", async ({ page }) => {
  await page.route("**/api/presets/trigger", (route) => route.fulfill({ status: 503, body: "Queue unavailable." }));
  await page.getByRole("button", { name: "Crawler presets", exact: true }).click();
  const panel = page.getByRole("dialog", { name: "Crawler presets" });
  const run = panel.getByRole("button", { name: /Run Preset/ });
  await run.click();
  await expect(panel.getByRole("status")).toHaveText("Queue unavailable.");
  await expect(run).toBeEnabled();
  await page.unroute("**/api/presets/trigger");
  await run.click();
  await expect(page.locator("#crawl-list")).toContainText("preset-a.example");
  await expect(page.locator("#crawl-list")).toContainText("preset-b.example");
  await expect(panel.getByRole("status")).toBeEmpty();
});

test("preset card shows floating domain preview on hover without shifting layout and supports keyboard activation", async ({ page }) => {
  await page.getByRole("button", { name: "Crawler presets", exact: true }).click();
  const panel = page.getByRole("dialog", { name: "Crawler presets" });
  const card = panel.getByRole("button", { name: "Run Preset: Core Properties (Test)", exact: true });
  const preview = panel.locator("#preset-preview");
  await expect(card).toContainText("Core Properties");
  await expect(card.locator(".preset-group")).toHaveText("Test");
  await expect(card.locator(".preset-add svg")).toHaveCount(1);
  await expect(preview).toBeHidden();
  const before = await card.boundingBox();
  await card.hover();
  await expect(preview).toBeVisible();
  await expect(preview.locator(".preset-preview-name")).toHaveText("Core Properties");
  await expect(preview.locator(".preset-preview-group")).toHaveText("Test");
  await expect(preview).toContainText("preset-a.example");
  await expect(preview).toContainText("preset-b.example");
  const after = await card.boundingBox();
  expect(after.y).toBe(before.y);
  expect(after.height).toBe(before.height);
  await card.focus();
  await page.keyboard.press("Enter");
  await expect(page.locator(".activity-item")).toHaveCount(5);
  await expect(card).toBeEnabled();
  await card.focus();
  await page.keyboard.press("Space");
  await expect(page.locator(".activity-item")).toHaveCount(7);
  await expect(card).toBeEnabled();
  await card.locator(".preset-add").click();
  await expect(page.locator(".activity-item")).toHaveCount(9);
  await page.keyboard.press("Escape");
  await expect(preview).toBeHidden();
});

test("quick crawl receives focus on load and when returning home", async ({ page }) => {
  const input = page.locator("#quick-crawl-form input[name=url]");
  await expect(input).toBeFocused();
  await activity(page, "b").click();
  await expect(page.locator("#results")).toContainText("b.example");
  await page.getByRole("heading", { name: "Recent", exact: true }).click();
  await expect(input).toBeFocused();
  await page.keyboard.type("example.com");
  await expect(input).toHaveValue("example.com");
});

test("clearing history returns focus to quick crawl", async ({ page }) => {
  await activity(page, "b").click();
  await expect(page.locator("#results")).toContainText("b.example");
  await page.getByRole("button", { name: "Clear history", exact: true }).click();
  const input = page.locator("#quick-crawl-form input[name=url]");
  await expect(input).toBeFocused();
  await page.keyboard.type("example.org");
  await expect(input).toHaveValue("example.org");
});

test("modal focus survives polling and returns to quick crawl on close", async ({ page }) => {
  const input = page.locator("#quick-crawl-form input[name=url]");
  await input.fill("example.com");
  await page.keyboard.press("Control+k");
  await expect(page.locator("#url")).toBeFocused();
  await page.locator("#url").fill("example.org");
  await page.waitForResponse((response) => /-running$/.test(new URL(response.url()).pathname));
  await expect(page.locator("#url")).toBeFocused();
  await expect(page.locator("#url")).toHaveValue("example.org");
  await page.keyboard.press("Escape");
  await expect(page.locator("#crawl-modal")).toBeHidden();
  await expect(input).toBeFocused();
  await expect(input).toHaveValue("example.com");
  await page.getByRole("button", { name: /^New crawl/ }).click();
  await expect(page.locator("#url")).toBeFocused();
  await page.getByRole("button", { name: "Close", exact: true }).click();
  await expect(page.locator("#crawl-modal")).toBeHidden();
  await expect(page.getByRole("button", { name: /^New crawl/ })).toBeFocused();
});

test("quick crawl appearing behind an open modal does not steal focus", async ({ page }) => {
  const received = deferred();
  const release = deferred();
  await page.route("**/crawls", async (route) => {
    const response = await route.fetch();
    received.resolve();
    await release.promise;
    await route.fulfill({ response });
  });
  await activity(page, "b").click();
  await expect(page.locator("#results")).toContainText("b.example");
  await page.getByRole("button", { name: "Clear history", exact: true }).click();
  await received.promise;
  await page.getByRole("button", { name: /^New crawl/ }).click();
  await expect(page.locator("#url")).toBeFocused();
  await page.locator("#url").fill("example.net");
  release.resolve();
  await page.waitForFunction(() => window.testFinishedRequests.includes("/crawls"));
  await expect(page.locator("#quick-crawl-form")).toBeVisible();
  await expect(page.locator("#crawl-modal")).toBeVisible();
  await expect(page.locator("#url")).toBeFocused();
  await expect(page.locator("#url")).toHaveValue("example.net");
  await page.keyboard.press("Escape");
  await expect(page.locator("#crawl-modal")).toBeHidden();
});

for (const status of [404, 429, 503]) {
  test(`HTTP ${status} preserves results and activity`, async ({ page }) => {
    await activity(page, "a").click();
    await expect(page.locator(".result-group")).toHaveCount(200);
    await page.route("**/results/rows?*", (route) => route.fulfill({ status, body: `Failure ${status}` }));
    await page.getByRole("searchbox").fill("page-001");
    await expect(page.locator("#request-error")).toHaveText(`Failure ${status}`);
    await expect(page.locator(".result-group")).toHaveCount(200);
    await page.route("**/replay", (route) => route.fulfill({ status, body: `Replay ${status}` }));
    await page.getByRole("button", { name: "Replay crawl", exact: true }).first().click();
    await expect(page.locator("#request-error")).toHaveText(`Replay ${status}`);
    await expect(page.locator(".activity-item")).toHaveCount(3);
    await page.route("**/crawls/*/results", (route) => route.fulfill({ status, body: `Navigation ${status}` }));
    await activity(page, "b").click();
    await expect(page.locator("#request-error")).toHaveText(`Navigation ${status}`);
    await expect(page.locator(".result-group")).toHaveCount(200);
    await page.route("**/crawls", (route) => route.fulfill({ status, body: `Clear ${status}` }));
    await page.getByRole("button", { name: "Clear history", exact: true }).click();
    await expect(page.locator("#request-error")).toHaveText(`Clear ${status}`);
    await expect(page.locator(".activity-item")).toHaveCount(3);
    await expect(page.locator(".result-group")).toHaveCount(200);
  });
}

test("a delayed selection cannot overwrite the latest selection", async ({ page }) => {
  const received = deferred();
  const release = deferred();
  const delivered = deferred();
  await page.route("**/crawls/*-a/results", async (route) => {
    const response = await route.fetch();
    received.resolve();
    await release.promise;
    await route.fulfill({ response });
    delivered.resolve();
  });
  await activity(page, "a").click();
  await received.promise;
  await activity(page, "b").click();
  await expect(page.locator("#results")).toContainText("b.example");
  release.resolve();
  await delivered.promise;
  await expect(page.locator("#results")).toContainText("b.example");
  await expect(activity(page, "b")).toHaveAttribute("aria-current", "true");
  await expect(activity(page, "a")).not.toHaveAttribute("aria-current");
});

test("old progress cannot replace a newly selected crawl; selection survives row polling", async ({ page }) => {
  await activity(page, "running").click();
  await expect(page.locator("#results")).toContainText("Crawling");
  await expect(activity(page, "running")).toHaveAttribute("aria-current", "true");
  const rowPoll = page.waitForResponse((response) => /-running$/.test(new URL(response.url()).pathname));
  await rowPoll;
  await expect(activity(page, "running")).toHaveAttribute("aria-current", "true");
  await expect(activity(page, "running")).toBeFocused();
  const received = deferred();
  const release = deferred();
  const delivered = deferred();
  await page.route("**/crawls/*-running/results", async (route) => {
    const response = await route.fetch();
    received.resolve();
    await release.promise;
    await route.fulfill({ response });
    delivered.resolve();
  });
  await received.promise;
  await activity(page, "b").click();
  await expect(page.locator("#results")).toContainText("b.example");
  release.resolve();
  await delivered.promise;
  await expect(page.locator("#results")).toContainText("b.example");
});

test("stopping a crawl retries failures and ignores stale activity and results polls", async ({ page }) => {
  await activity(page, "running").click();
  await expect(page.locator("#results")).toContainText("Crawling");
  const stop = page.getByRole("button", { name: "Stop crawl", exact: true });
  await page.route("**/cancel", (route) => route.fulfill({ status: 503, body: "Stop unavailable" }), { times: 1 });
  await stop.click();
  await expect(page.locator("#request-error")).toHaveText("Stop unavailable");
  await expect(stop).toBeEnabled();

  const received = deferred();
  const release = deferred();
  let held = 0;
  const pollURL = /\/crawls\/[^/]+-running(?:\/results)?$/;
  await page.route(pollURL, async (route) => {
    if (held >= 2) return route.continue();
    held++;
    const response = await route.fetch();
    if (held === 2) received.resolve();
    await release.promise;
    await route.fulfill({ response });
  });
  await received.promise;
  const cancelling = deferred();
  const finishStop = deferred();
  await page.route("**/cancel", async (route) => {
    const response = await route.fetch();
    cancelling.resolve();
    await finishStop.promise;
    await route.fulfill({ response });
  });
  await stop.click();
  await cancelling.promise;
  await expect(stop).toBeDisabled();
  const before = await page.evaluate(() => window.testFinishedRequests.filter((url) => /-running(?:\/results)?$/.test(url)).length);
  release.resolve();
  await page.waitForFunction((count) => window.testFinishedRequests.filter((url) => /-running(?:\/results)?$/.test(url)).length >= count + 2, before);
  await expect(stop).toBeDisabled();
  await expect(activity(page, "running")).toHaveAttribute("aria-current", "true");
  finishStop.resolve();
  await expect(stop).toHaveCount(0);
  await expect(activity(page, "running")).toContainText("cancelled");
  await expect(page.locator("#results")).toContainText("Crawl cancelled. 0 checked.");
  await expect(page.locator("#results")).not.toContainText("Crawling");
  await expect(page.locator(".animate-ping")).toHaveCount(0);
  await expect(page.locator("#request-error")).toBeHidden();
});

test("backlinks retry after failure, preserve collapsed state, and load only once", async ({ page }) => {
  await activity(page, "a").click();
  const button = page.getByRole("button", { name: "Toggle backlinks" }).first();
  const row = page.locator("#backlinks-0");
  let requests = 0;
  const received = deferred();
  const release = deferred();
  const delivered = deferred();
  await page.route("**/results/0/backlinks", async (route) => {
    requests++;
    if (requests === 1) {
      await route.fulfill({ status: 503, body: "Unavailable" });
    } else {
      const response = await route.fetch();
      received.resolve();
      await release.promise;
      await route.fulfill({ response });
      delivered.resolve();
    }
  });
  await button.click();
  await expect(row).toContainText("Couldn't load backlinks");
  await row.getByRole("button", { name: "Retry" }).click();
  await received.promise;
  await button.click();
  await expect(button).toHaveAttribute("aria-expanded", "false");
  release.resolve();
  await delivered.promise;
  await expect(button).toHaveAttribute("aria-busy", "false");
  await expect(row).toBeHidden();
  await button.press("Enter");
  await expect(row).toBeVisible();
  await expect(row).toContainText("https://source.example/");
  await button.press("Space");
  await expect(row).toBeHidden();
  expect(requests).toBe(2);
  const external = page.locator(".result-row").first().getByRole("link");
  await external.focus();
  const popup = page.waitForEvent("popup");
  await external.press("Enter");
  await (await popup).close();
  await expect(button).toHaveAttribute("aria-expanded", "false");
});

test("batch submission retains invalid entries, options, and scoped errors", async ({ page }) => {
  await page.getByRole("button", { name: /^New crawl/ }).click();
  await page.locator("#url").fill("example.com, ftp://invalid.example\nexample.org");
  await page.locator("#crawl-form input[name=media]").check();
  await page.locator("#crawl-form input[name=single]").check();
  await page.getByRole("button", { name: "Start crawls", exact: true }).click();
  await expect(page.locator("#form-error")).toContainText("ftp://invalid.example");
  await expect(page.locator("#url")).toHaveValue("ftp://invalid.example");
  await expect(page.locator("#crawl-form input[name=media]")).toBeChecked();
  await expect(page.locator("#crawl-form input[name=single]")).toBeChecked();
  await expect(page.locator("#crawl-modal")).toBeVisible();
  await expect(page.locator(".activity-item")).toHaveCount(5);
  await expect(page.locator("#quick-form-error")).toBeEmpty();
  await page.waitForResponse((response) => /\/crawls\/[a-f0-9-]{36}$/.test(new URL(response.url()).pathname));
  await page.locator("#url").fill("example.net");
  await page.locator("#url").press("Control+Enter");
  await expect(page.locator("#crawl-modal")).toBeHidden();
  await expect(page.locator("#url")).toHaveValue("");
  await expect(page.locator(".activity-item")).toHaveCount(6);
});

test("quick-form validation and transport failures retain the submitted address", async ({ page }) => {
  const input = page.locator("#quick-crawl-form input[name=url]");
  await input.fill("ftp://invalid.example");
  await page.getByRole("button", { name: "Start crawl", exact: true }).click();
  await expect(page.locator("#quick-form-error")).toContainText("HTTP or HTTPS");
  await expect(input).toHaveValue("ftp://invalid.example");
  await expect(page.locator("#form-error")).toBeEmpty();
  await page.route("**/crawls/batch", (route) => route.abort());
  await input.fill("example.com");
  await page.getByRole("button", { name: "Start crawl", exact: true }).click();
  await expect(page.locator("#quick-form-error")).toContainText("Check your connection");
  await expect(input).toHaveValue("example.com");
  await expect(page.getByRole("button", { name: "Start crawl", exact: true })).toBeEnabled();
});

test("clear waits for submission; duplicate submits are dropped", async ({ page }) => {
  const received = deferred();
  const release = deferred();
  await page.route("**/crawls/batch", async (route) => {
    const response = await route.fetch();
    received.resolve();
    await release.promise;
    await route.fulfill({ response });
  });
  await page.locator("#quick-crawl-form input[name=url]").fill("example.com");
  await page.getByRole("button", { name: "Start crawl", exact: true }).click();
  await received.promise;
  let submissions = 0;
  page.on("request", (request) => { if (request.method() === "POST") submissions++; });
  await page.locator("#quick-crawl-form").evaluate((form) => form.requestSubmit());
  let deletes = 0;
  page.on("request", (request) => { if (request.method() === "DELETE") deletes++; });
  await page.getByRole("button", { name: "Clear history", exact: true }).click();
  expect(deletes).toBe(0);
  release.resolve();
  await expect(page.locator("#empty-state")).toBeVisible();
  await expect(page.locator(".activity-item")).toHaveCount(0);
  await expect(page.locator("#quick-crawl-form")).toBeVisible();
  expect(deletes).toBe(1);
  expect(submissions).toBe(0);
});

test("clear prevents a delayed history poll from restoring a deleted crawl", async ({ page }) => {
  const received = deferred();
  const release = deferred();
  await page.route("**/crawls/*-running", async (route) => {
    const response = await route.fetch();
    received.resolve();
    await release.promise;
    await route.fulfill({ response });
  });
  await received.promise;
  await page.getByRole("button", { name: "Clear history", exact: true }).click();
  await expect(page.locator("#empty-state")).toBeVisible();
  const before = await page.evaluate(() => window.testFinishedRequests.filter((url) => url.endsWith("-running")).length);
  release.resolve();
  await page.waitForFunction((count) => window.testFinishedRequests.filter((url) => url.endsWith("-running")).length > count, before);
  await expect(page.locator(".activity-item")).toHaveCount(0);
  await expect(page.locator("#empty-state")).toBeVisible();
});

test("filtering supersedes delayed pagination", async ({ page }) => {
  await activity(page, "a").click();
  await expect(page.locator(".result-group")).toHaveCount(200);
  const received = deferred();
  const release = deferred();
  const delivered = deferred();
  await page.route("**/results/rows?*page=2*", async (route) => {
    const response = await route.fetch();
    received.resolve();
    await release.promise;
    await route.fulfill({ response });
    delivered.resolve();
  });
  await page.locator(".results-next-page").scrollIntoViewIfNeeded();
  await received.promise;
  await page.getByRole("searchbox").fill("page-001");
  await expect(page.locator(".result-group")).toHaveCount(1);
  release.resolve();
  await delivered.promise;
  await expect(page.locator(".result-group")).toHaveCount(1);
  await expect(page.locator(".result-group")).toContainText("page-001");
  await expect(page.locator(".results-load-error")).toHaveCount(0);
  await expect(page.locator("#request-error")).toBeHidden();
});
