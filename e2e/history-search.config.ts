import { defineConfig } from '@playwright/test';

// Start only Vite beforehand; this suite never starts an API, worker or model.
// All application API requests are intercepted by help-test-fixtures.
export default defineConfig({
 testDir: '.', testMatch: ['history-search.spec.ts', 'project-identity.spec.ts'], workers: 1, timeout: 60_000,
 outputDir: '../.local/history-search/playwright-results',
 reporter: [['list']],
 use: {
  baseURL: process.env.ORAFO_HISTORY_TEST_URL ?? 'http://127.0.0.1:5197',
  viewport: { width: 1280, height: 900 },
  launchOptions: { executablePath: process.env.ORAFO_TEST_BROWSER ?? 'C:/Program Files/Google/Chrome/Application/chrome.exe' },
 },
});
