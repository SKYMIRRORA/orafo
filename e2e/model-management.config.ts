import { fileURLToPath } from 'node:url';
import { defineConfig } from '@playwright/test';
import path from 'node:path';

const root = fileURLToPath(new URL('..', import.meta.url));
const evidence = path.resolve(process.env.ORAFO_MODEL_UI_EVIDENCE ?? path.join(root, '.local/model-management/ui'));
const port = process.env.ORAFO_MODEL_UI_PORT ?? '5193';
if (!/^[1-9]\d{0,4}$/.test(port) || Number(port) > 65535) throw new Error('Invalid isolated model UI port');
const dist = process.env.ORAFO_MODEL_UI_DIST;
if (!dist) throw new Error('Set ORAFO_MODEL_UI_DIST to the frozen production build');

export default defineConfig({
  testDir: '.', testMatch: 'model-management.spec.ts', workers: 1, retries: 0,
  timeout: 60_000, expect: { timeout: 12_000 }, forbidOnly: true,
  outputDir: path.join(evidence, 'results'),
  reporter: [['line'], ['json', { outputFile: path.join(evidence, 'results.json') }]],
  use: { baseURL: `http://127.0.0.1:${port}`, channel: process.env.ORAFO_MODEL_UI_BROWSER ?? (process.platform === 'win32' ? 'msedge' : 'chromium'), viewport: { width: 1280, height: 900 }, actionTimeout: 12_000, screenshot: 'only-on-failure', trace: 'retain-on-failure' },
  webServer: {
    command: 'node e2e/help-center.server.mjs', cwd: root,
    url: `http://127.0.0.1:${port}`, reuseExistingServer: false,
    env: { ORAFO_HELP_DIST: path.resolve(dist), ORAFO_HELP_PORT: port, ORAFO_DEV_AUTO_LOGIN: 'false', ORAFO_API_TARGET: 'http://127.0.0.1:1' },
  },
});
