import { defineConfig } from '@playwright/test';
import { fileURLToPath } from 'node:url';
export default defineConfig({
  testDir: '.', testMatch: 'contact-auth.browser.ts', workers: 1, retries: 0, timeout: 30_000,
  outputDir: '../.local/contact-auth/results', reporter: [['list'], ['json', { outputFile: '../.local/contact-auth/results.json' }]],
  use: { baseURL: 'http://127.0.0.1:5349', channel: process.env.CI || process.platform !== 'win32' ? undefined : 'msedge', viewport: { width: 1280, height: 900 }, screenshot: 'only-on-failure' },
  webServer: { command: 'node e2e/contact-auth.server.mjs', cwd: fileURLToPath(new URL('..', import.meta.url)), url: 'http://127.0.0.1:5349/__ready', reuseExistingServer: false },
});
