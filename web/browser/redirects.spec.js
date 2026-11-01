const { test, expect } = require("@playwright/test");

test.beforeEach(async ({ page }) => {
  await page.addInitScript(() => {
    window.testPageErrors = [];
    window.addEventListener("error", event => window.testPageErrors.push(event.message));
    window.addEventListener("unhandledrejection", event => window.testPageErrors.push(String(event.reason)));
  });
  await page.route("https://**/*", async route => {
    if (route.request().url().includes("htmx.org@4.0.0/")) {
      await route.fulfill({ path: require.resolve("htmx.org"), contentType: "text/javascript" });
    } else {
      await route.abort();
    }
  });
  await page.goto("/");
  await page.addStyleTag({ content: ".hidden { display: none !important; }" });
});

test.afterEach(async ({ page }) => {
  expect(await page.evaluate(() => window.testPageErrors)).toEqual([]);
});

test("redirect drawer is below New crawl and supports focus, dismissal and exclusive panels", async ({ page }) => {
  const toggle = page.getByRole("button", { name: "Check redirects", exact: true });
  const panel = page.getByRole("dialog", { name: "Check redirects", exact: true });
  await expect(page.locator("button:has-text('New crawl') + #redirect-toggle")).toHaveCount(1);
  await toggle.click();
  await expect(panel).toBeVisible();
  await expect(page.locator("#redirect-urls")).toBeFocused();
  await expect(toggle).toHaveAttribute("aria-expanded", "true");
  expect(await panel.evaluate(dialog => dialog.matches(":modal"))).toBe(false);
  await page.locator("#redirect-urls").fill("https://example.com/old");
  await page.keyboard.press("Escape");
  await expect(panel).not.toBeVisible();
  await expect(toggle).toBeFocused();
  await expect(toggle).toHaveAttribute("aria-expanded", "false");
  await toggle.click();
  await expect(page.locator("#redirect-urls")).toHaveValue("https://example.com/old");
  await page.getByRole("button", { name: "Close redirect checks" }).click();
  await expect(toggle).toBeFocused();
  await toggle.click();
  await toggle.click();
  await expect(panel).not.toBeVisible();
  await toggle.click();
  await page.getByRole("button", { name: /^New crawl/ }).click();
  await expect(panel).not.toBeVisible();
  await expect(page.locator("#crawl-modal")).toBeVisible();
  await page.keyboard.press("Escape");
  await toggle.click();
  await page.getByRole("button", { name: "Crawler presets", exact: true }).click();
  await expect(panel).not.toBeVisible();
  await expect(page.locator("#preset-panel")).toBeVisible();
  await toggle.click();
  await expect(page.locator("#preset-panel")).not.toBeVisible();
  await expect(panel).toBeVisible();
});

test("a quoted list queues one job and renders four columns with issues, search, replay and clear", async ({ page }) => {
  await page.getByRole("button", { name: "Check redirects", exact: true }).click();
  await page.locator("#redirect-urls").fill(
    '"https://example.com/old",sheeting/",\n"https://example.com/temporary",\n"https://example.com/missing",'
  );
  await page.keyboard.press("Control+Enter");
  await expect(page.locator("#redirect-panel")).not.toBeVisible();
  await expect(page.locator(".activity-item")).toHaveCount(4);
  const check = page.locator(".activity-item").filter({ hasText: "Redirect check: 4 URLs" });
  await expect(check).toHaveCount(1);
  await check.click();
  const results = page.locator("#results");
  await expect(results.getByRole("heading", { name: "Redirect check results" })).toBeVisible();
  await expect(results.locator("thead th")).toHaveText(["URL", "301?", "Final landing URL", "HTTP status"]);
  await expect(results.locator(".redirect-result")).toHaveCount(3);
  await expect(results).toContainText("No (302)");
  await expect(results).toContainText("Line 1:");
  await expect(results).toContainText("404");
  for (const row of await results.locator(".redirect-result").all()) {
    await expect(row.locator("td")).toHaveCount(4);
    await expect(row).toHaveAttribute("data-warning", "true");
  }
  await results.getByText("All", { exact: true }).click();
  await expect(results.locator(".redirect-result")).toHaveCount(4);
  await results.getByRole("searchbox").fill("old-landing");
  await expect(results.locator(".redirect-result")).toHaveCount(1);
  await expect(results.locator(".redirect-result")).toHaveAttribute("data-warning", "false");
  await page.getByRole("button", { name: "Replay redirect check" }).click();
  await expect(page.locator(".activity-item").filter({ hasText: "Redirect check: 4 URLs" })).toHaveCount(2);
  await page.getByRole("button", { name: "Clear history", exact: true }).click();
  await expect(page.locator(".activity-item")).toHaveCount(0);
  await expect(page.locator("#quick-crawl-form")).toBeVisible();
});

test("validation and queue errors preserve input and allow retry", async ({ page }) => {
  await page.getByRole("button", { name: "Check redirects", exact: true }).click();
  const input = page.locator("#redirect-urls");
  const submit = page.getByRole("button", { name: "Submit redirect check" });
  await input.fill("not a URL");
  await submit.click();
  await expect(page.locator("#redirect-form .form-errors")).toContainText("no valid URLs");
  await expect(input).toHaveValue("not a URL");
  await expect(page.locator(".activity-item")).toHaveCount(3);
  await input.fill("https://example.com/old");
  await page.route("**/redirect-checks", route => route.fulfill({ status: 503, body: "Queue is full." }));
  await submit.click();
  await expect(page.locator("#redirect-form .form-errors")).toHaveText("Queue is full.");
  await expect(input).toHaveValue("https://example.com/old");
  await expect(submit).toBeEnabled();
  await page.unroute("**/redirect-checks");
  await submit.click();
  await expect(page.locator("#redirect-panel")).not.toBeVisible();
  await expect(page.locator(".activity-item")).toHaveCount(4);
  await page.getByRole("button", { name: "Check redirects", exact: true }).click();
  await expect(input).toHaveValue("");
});

test("queuing disables repeat submission and accepts 100 entries without crawl pagination", async ({ page }) => {
  let release;
  const held = new Promise(resolve => { release = resolve; });
  let received;
  const requestReceived = new Promise(resolve => { received = resolve; });
  let submissions = 0;
  await page.route("**/redirect-checks", async route => {
    submissions++;
    received();
    await held;
    await route.continue();
  });
  await page.getByRole("button", { name: "Check redirects", exact: true }).click();
  await page.locator("#redirect-urls").fill(JSON.stringify(Array.from({ length: 100 }, (_, index) => `https://example.com/old-${index}`)));
  const submit = page.getByRole("button", { name: "Submit redirect check" });
  await submit.click();
  await requestReceived;
  await expect(submit).toBeDisabled();
  await page.keyboard.press("Control+Enter");
  release();
  await expect(page.locator("#redirect-panel")).not.toBeVisible();
  expect(submissions).toBe(1);
  await page.locator(".activity-item").filter({ hasText: "Redirect check: 100 URLs" }).click();
  await expect(page.locator(".redirect-result")).toHaveCount(100);
  await expect(page.locator(".results-next-page")).toHaveCount(0);
});
