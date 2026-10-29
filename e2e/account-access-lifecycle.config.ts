import { defineConfig } from '@playwright/test';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
const root = fileURLToPath(new URL('..', import.meta.url));
const evidence = path.resolve(process.env.ORAFO_ACCOUNT_ACCESS_LIFECYCLE_EVIDENCE ?? path.join(root, '.local/account-access-lifecycle'));
export default defineConfig({
  testDir: '.', testMatch: 'account-access-lifecycle.spec.ts', forbidOnly: true, workers: 1, retries: 0, timeout: 15_000,
  outputDir: path.join(evidence, 'results'), reporter: [['list'], ['json', { outputFile: path.join(evidence, 'results.json') }]],
  use: { baseURL: 'http://127.0.0.1:5417', channel: process.env.ORAFO_ACCOUNT_ACCESS_LIFECYCLE_BROWSER, viewport: { width: 1280, height: 640 }, actionTimeout: 4_000, trace: 'retain-on-failure', screenshot: 'only-on-failure' },
  webServer: { command: 'node e2e/account-access-lifecycle.server.mjs', cwd: root, url: 'http://127.0.0.1:5417/__ready', reuseExistingServer: false, timeout: 90_000 },
});
