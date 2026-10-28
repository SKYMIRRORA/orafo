import { defineConfig } from '@playwright/test';
import { fileURLToPath } from 'node:url';
import { resolve } from 'node:path';
const root = fileURLToPath(new URL('..', import.meta.url));
const evidence = resolve(process.env.ORAFO_SECURITY_EVIDENCE ?? `${root}/.local/account-security-qa/browser`);
process.env.ORAFO_HELP_EVIDENCE = evidence;
export default defineConfig({
  testDir: '.', testMatch: 'account-security.spec.ts', workers: 1, retries: 0, forbidOnly: true, timeout: 45000,
  outputDir: `${evidence}/results`, reporter: [['line'], ['json', { outputFile: `${evidence}/results.json` }]],
  use: { baseURL: 'http://127.0.0.1:5498', channel: 'msedge', viewport: { width: 1440, height: 900 }, actionTimeout: 10000, screenshot: 'only-on-failure', trace: 'retain-on-failure' },
  webServer: { command: 'node e2e/help-center.server.mjs', cwd: root, url: 'http://127.0.0.1:5498', reuseExistingServer: false, env: { ORAFO_HELP_DIST: resolve(process.env.ORAFO_SECURITY_DIST ?? `${root}/.local/account-security-qa/dist`), ORAFO_HELP_PORT: '5498', ORAFO_DEV_AUTO_LOGIN: 'false', ORAFO_API_TARGET: 'http://127.0.0.1:1' } },
});
