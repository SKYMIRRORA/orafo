import { defineConfig } from '@playwright/test';
export default defineConfig({
 testDir: '.', testMatch: 'council-history.spec.ts', workers: 1, timeout: 60_000,
 outputDir: '../.local/council-history/browser-results', reporter: [['list']],
 use: { baseURL: process.env.ORAFO_HISTORY_TEST_URL ?? 'http://127.0.0.1:5198', actionTimeout: 10_000, viewport: { width: 1280, height: 900 }, launchOptions: { executablePath: process.env.ORAFO_TEST_BROWSER ?? 'C:/Program Files/Google/Chrome/Application/chrome.exe' } },
});
