import { fileURLToPath } from 'node:url';
import { resolve } from 'node:path';
import { defineConfig } from '@playwright/test';

const root = fileURLToPath(new URL('..', import.meta.url));
const evidence = resolve(process.env.ORAFO_USER_MANAGEMENT_EVIDENCE ?? `${root}/.local/user-management/app`);
process.env.ORAFO_HELP_EVIDENCE = evidence;
if (!process.env.ORAFO_USER_MANAGEMENT_DIST) throw new Error('Set ORAFO_USER_MANAGEMENT_DIST to a frozen ordinary App build.');
export default defineConfig({
  testDir: '.', testMatch: 'user-management.spec.ts', forbidOnly: true,
  outputDir: `${evidence}/results`, reporter: [['line'], ['json', { outputFile: `${evidence}/results.json` }]],
  timeout: 45_000, workers: 1, retries: 0,
  use: { baseURL: 'http://127.0.0.1:5399', channel: process.env.ORAFO_USER_MANAGEMENT_BROWSER ?? 'msedge', viewport: { width: 1280, height: 760 }, actionTimeout: 10_000, screenshot: 'only-on-failure', trace: 'retain-on-failure' },
  webServer: { command: 'node e2e/help-center.server.mjs', cwd: root, url: 'http://127.0.0.1:5399', reuseExistingServer: false,
    env: { ORAFO_HELP_DIST: resolve(process.env.ORAFO_USER_MANAGEMENT_DIST), ORAFO_HELP_PORT: '5399', ORAFO_DEV_AUTO_LOGIN: 'false', ORAFO_API_TARGET: 'http://127.0.0.1:1' } },
});
