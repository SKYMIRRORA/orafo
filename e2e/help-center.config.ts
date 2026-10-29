import { fileURLToPath } from 'node:url';
import path from 'node:path';
import { defineConfig } from '@playwright/test';

const root = fileURLToPath(new URL('..', import.meta.url));
const evidence = process.env.ORAFO_HELP_EVIDENCE ? path.resolve(process.env.ORAFO_HELP_EVIDENCE) : fileURLToPath(new URL('../.local/help-links-20261024/browser-evidence/', import.meta.url));
const portValue = process.env.ORAFO_HELP_PORT ?? '5287';
if (!/^[1-9]\d{0,4}$/.test(portValue) || Number(portValue) > 65535) throw new Error('ORAFO_HELP_PORT must be an integer from 1 to 65535.');
const port = Number(portValue);
const dist = process.env.ORAFO_HELP_DIST ? path.resolve(process.env.ORAFO_HELP_DIST) : '';
// This server has no working API target or dev login. Every tested API read is
// handled by the browser fixture; unexpected requests are rejected there.
export default defineConfig({
  testDir: '.',
  testMatch: ['help-center.spec.ts', 'help-entry-navigation.spec.ts', 'help-context-navigation.spec.ts', 'asset-management-list.spec.ts', 'skill-loading.spec.ts', 'director-page-storage.spec.ts', 'canvas-upload-scope.spec.ts', 'settings-member-tabs.spec.ts', 'account-controls-scope.spec.ts', 'billing-plan-intent.spec.ts'],
  outputDir: `${evidence}/results`,
  reporter: [['line'], ['json', { outputFile: `${evidence}/results.json` }]],
  timeout: 60_000,
  workers: 1,
  use: {
    baseURL: `http://127.0.0.1:${port}`,
    channel: process.env.ORAFO_HELP_BROWSER ?? (process.platform === 'win32' ? 'msedge' : 'chromium'),
    viewport: { width: 1440, height: 900 },
    actionTimeout: 10_000,
    screenshot: 'only-on-failure',
    trace: 'retain-on-failure',
  },
  webServer: {
    command: 'node e2e/help-center.server.mjs',
    cwd: root,
    url: `http://127.0.0.1:${port}`,
    reuseExistingServer: false,
    timeout: 120_000,
    env: { ORAFO_HELP_DIST: dist, ORAFO_HELP_PORT: String(port), ORAFO_DEV_AUTO_LOGIN: 'false', ORAFO_API_TARGET: 'http://127.0.0.1:1' },
  },
});
