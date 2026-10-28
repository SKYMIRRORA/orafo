import { defineConfig } from '@playwright/test';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
const port = process.env.ORAFO_SUPPORT_PORT ?? '5429';
if (!/^[1-9]\d{0,4}$/.test(port) || Number(port) > 65535) throw new Error('Invalid isolated support port.');
const evidence = path.resolve(process.env.ORAFO_SUPPORT_EVIDENCE ?? '.local/support-feedback/browser');
export default defineConfig({
  testDir: '.', testMatch: 'support-feedback.spec.ts', workers: 1, timeout: 60_000,
  outputDir: `${evidence}/results`, reporter: [['line'], ['json', { outputFile: `${evidence}/results.json` }]],
  use: { baseURL: `http://127.0.0.1:${port}`, channel: process.env.ORAFO_SUPPORT_BROWSER ?? (process.platform === 'win32' ? 'msedge' : 'chromium'), viewport: { width: 1280, height: 720 }, actionTimeout: 8_000, trace: 'retain-on-failure', screenshot: 'only-on-failure' },
  webServer: { command: 'node e2e/support-feedback.server.mjs', cwd: fileURLToPath(new URL('..', import.meta.url)), url: `http://127.0.0.1:${port}`, reuseExistingServer: false, timeout: 90_000, env: { ORAFO_SUPPORT_PORT: port, ORAFO_SUPPORT_DIST: process.env.ORAFO_SUPPORT_DIST ?? '', ORAFO_DEV_AUTO_LOGIN: 'false' } },
});
