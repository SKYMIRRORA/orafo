import { fileURLToPath } from 'node:url';
import path from 'node:path';
import { defineConfig } from '@playwright/test';

const root = fileURLToPath(new URL('..', import.meta.url));
const evidence = fileURLToPath(new URL('../.local/help-content-20261024/browser-evidence/', import.meta.url));
const port = 5287;
const dist = process.env.ORAFO_HELP_DIST ? path.resolve(process.env.ORAFO_HELP_DIST) : path.join(root, 'web/dist');
// This server has no working API target or dev login. Every tested API read is
// handled by the browser fixture; unexpected requests are rejected there.
export default defineConfig({
  testDir: '.',
  testMatch: 'help-center.spec.ts',
  outputDir: `${evidence}/results`,
  reporter: [['line'], ['json', { outputFile: `${evidence}/results.json` }]],
  timeout: 60_000,
  workers: 1,
  use: {
    baseURL: `http://127.0.0.1:${port}`,
    channel: 'msedge',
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
    env: { ORAFO_HELP_DIST: dist, ORAFO_DEV_AUTO_LOGIN: 'false', ORAFO_API_TARGET: 'http://127.0.0.1:1' },
  },
});
