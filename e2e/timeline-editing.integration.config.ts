import { fileURLToPath } from "node:url";
import { resolve } from "node:path";
import { defineConfig } from "@playwright/test";

const run = process.env.ORAFO_TIMELINE_EDITING_E2E_RUN ?? new Date().toISOString().replace(/[:.]/g, "-");
const output = process.env.ORAFO_TIMELINE_EDITING_E2E_OUTPUT ?? fileURLToPath(new URL(`../.local/integration-verification/timeline-editing/e2e/${run}`, import.meta.url));
export default defineConfig({
  testDir: ".", testMatch: "timeline-editing.integration.spec.ts", workers: 1, retries: 0, timeout: 360_000,
  outputDir: resolve(output, "results"),
  reporter: [["line"], ["json", { outputFile: resolve(output, "report.json") }]],
  use: { baseURL: "http://127.0.0.1:5280", channel: "msedge", viewport: { width: 1440, height: 950 }, actionTimeout: 20_000, screenshot: "only-on-failure", trace: "retain-on-failure" },
});
