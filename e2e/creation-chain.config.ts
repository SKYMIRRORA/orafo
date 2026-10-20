import { defineConfig } from "@playwright/test";
import { fileURLToPath } from "node:url";
import { existsSync } from "node:fs";

const browserState = fileURLToPath(new URL("../.local/creation-chain-20261018/ui-browser-state.json", import.meta.url));

export default defineConfig({
  testDir: fileURLToPath(new URL(".", import.meta.url)),
  testMatch: "creation-chain.spec.ts",
  outputDir: fileURLToPath(new URL(`../evidence/creation-chain-20261018/browser-results-${process.env.CREATION_QA_RUN ?? new Date().toISOString().replace(/[:.]/g, "-")}/`, import.meta.url)),
  timeout: 900_000,
  expect: { timeout: 20_000 },
  workers: 1,
  retries: 0,
  use: { baseURL: "http://localhost:5188", channel: "msedge", viewport: { width: 1440, height: 1000 }, screenshot: "only-on-failure", trace: "retain-on-failure", actionTimeout: 20_000, ...(existsSync(browserState) ? { storageState: browserState } : {}) },
  // The task owner supplies this isolated environment. Never start or stop it here.
});
