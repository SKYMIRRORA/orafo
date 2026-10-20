import { fileURLToPath } from "node:url";
import { defineConfig } from "@playwright/test";

const root = fileURLToPath(new URL("..", import.meta.url));

export default defineConfig({
  testDir: ".",
  testMatch: /.*\.spec\.ts/,
  outputDir: "test-results",
  timeout: 120_000,
  workers: 1,
  use: { baseURL: "http://localhost:5174", channel: "msedge", viewport: { width: 1440, height: 900 }, screenshot: "only-on-failure" },
  webServer: { command: "node scripts/dev.mjs --profile test", cwd: root, url: "http://localhost:5174", reuseExistingServer: true, timeout: 240_000 },
});
