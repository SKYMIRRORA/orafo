import { defineConfig } from '@playwright/test';
import { fileURLToPath } from 'node:url';
export default defineConfig({
  testDir: '.', testMatch: 'sidebar-4nav.spec.ts', workers: 1, retries: 0, timeout: 30000,
  outputDir: '../.local/web5-sidebar-reconcile/results', reporter: [['list'], ['json', { outputFile: fileURLToPath(new URL('../.local/web5-sidebar-reconcile/report.json', import.meta.url)) }]],
  use: { baseURL: 'http://127.0.0.1:54084', channel: 'msedge', viewport: { width: 1440, height: 900 }, screenshot: 'only-on-failure' },
  webServer: { command: 'node e2e/sidebar-4nav.server.mjs', cwd: fileURLToPath(new URL('..', import.meta.url)), url: 'http://127.0.0.1:54084/__ready', reuseExistingServer: false },
});
