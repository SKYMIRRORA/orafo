import { defineConfig } from "@playwright/test";
import { existsSync } from "node:fs";
import { fileURLToPath } from "node:url";

const privateState = fileURLToPath(new URL("../.local/continuity-chain-20261018/live/browser-state.json", import.meta.url));
export default defineConfig({
  testDir: fileURLToPath(new URL(".", import.meta.url)), testMatch: "continuity-live.spec.ts",
  outputDir: fileURLToPath(new URL("../evidence/continuity-chain-20261018/live/browser-results/", import.meta.url)),
  timeout: 7_200_000, expect: { timeout: 60_000 }, workers: 1, retries: 0, forbidOnly: true,
  use: { baseURL: "http://localhost:5191", channel: "msedge", viewport: { width: 1440, height: 1000 },
    storageState: existsSync(privateState) ? privateState : undefined,
    screenshot: "only-on-failure", trace: "off", actionTimeout: 30_000 },
  // Explicitly supplied live environment only. This config starts/stops nothing.
});
