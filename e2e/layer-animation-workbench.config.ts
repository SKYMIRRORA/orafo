import { defineConfig } from '@playwright/test';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
const root = fileURLToPath(new URL('..', import.meta.url)), port = '5199';
const evidence = path.resolve(root, process.env.ORAFO_LAYER_UI_EVIDENCE ?? '.local/audit-layers-ui');
export default defineConfig({
  testDir: '.', testMatch: 'layer-animation-workbench.spec.ts', workers: 1, retries: 0, timeout: 60_000, expect: { timeout: 12_000 },
  outputDir: path.join(evidence, 'results'), reporter: [['line'], ['json', { outputFile: path.join(evidence, 'results.json') }]],
  use: { baseURL: `http://127.0.0.1:${port}`, channel: process.platform === 'win32' ? 'msedge' : 'chromium', viewport: { width: 1440, height: 1000 }, screenshot: 'only-on-failure', trace: 'retain-on-failure' },
  webServer: { command: 'node e2e/help-center.server.mjs', cwd: root, url: `http://127.0.0.1:${port}`, reuseExistingServer: false, env: { ORAFO_HELP_DIST: path.resolve(root, process.env.ORAFO_LAYER_UI_DIST ?? '.local/audit-layers-build'), ORAFO_HELP_PORT: port, ORAFO_DEV_AUTO_LOGIN: 'false', ORAFO_API_TARGET: 'http://127.0.0.1:1' } },
});
