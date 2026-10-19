const { defineConfig } = require("@playwright/test");

module.exports = defineConfig({
  testDir: ".",
  testMatch: "*.spec.js",
  workers: 1,
  use: { baseURL: "http://127.0.0.1:18947", headless: true },
  webServer: {
    command: "go test -run ^TestBrowserFixture$ -count=1 -timeout=0 ./web",
    cwd: "..\\..",
    env: { SCOUT_BROWSER_ADDR: "127.0.0.1:18947" },
    url: "http://127.0.0.1:18947",
    reuseExistingServer: false,
    timeout: 60000
  }
});
