import { defineConfig } from '@playwright/test';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = fileURLToPath(new URL('..', import.meta.url));
if (!process.env.ORAFO_RUN_DIAGNOSTICS_DIST) throw new Error('ORAFO_RUN_DIAGNOSTICS_DIST must identify the frozen production App.');
const dist = path.resolve(process.env.ORAFO_RUN_DIAGNOSTICS_DIST);
const evidence = path.resolve(process.env.ORAFO_RUN_DIAGNOSTICS_EVIDENCE ?? path.join(root, '.local/run-diagnostics/browser'));
const browser = process.env.ORAFO_RUN_DIAGNOSTICS_BROWSER ?? (process.platform === 'win32' ? 'msedge' : 'chromium');
// The shared strict read-only helper writes its ledgers under this exact suite.
process.env.ORAFO_HELP_EVIDENCE = evidence;
export default defineConfig({
  testDir: '.', testMatch: 'run-diagnostics.spec.ts', workers: 1, retries: 0, forbidOnly: true,
  timeout: 30_000, globalTimeout: 180_000, expect: { timeout: 6_000 },
  outputDir: path.join(evidence, 'results'), reporter: [['list'], ['json', { outputFile: path.join(evidence, 'results.json') }]],
  use: { baseURL: 'http://127.0.0.1:5457', browserName: 'chromium', channel: browser === 'chromium' ? undefined : browser, viewport: { width: 1280, height: 900 }, actionTimeout: 6_000, screenshot: 'only-on-failure', trace: 'retain-on-failure' },
  webServer: { command: 'node e2e/help-center.server.mjs', cwd: root, url: 'http://127.0.0.1:5457', reuseExistingServer: false, timeout: 30_000, env: { ORAFO_HELP_DIST: dist, ORAFO_HELP_PORT: '5457', ORAFO_DEV_AUTO_LOGIN: 'false', ORAFO_API_TARGET: 'http://127.0.0.1:1' } },
});
