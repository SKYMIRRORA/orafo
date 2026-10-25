import { fileURLToPath } from 'node:url';
import path from 'node:path';
import { defineConfig } from '@playwright/test';

const root = fileURLToPath(new URL('..', import.meta.url));
const evidence = process.env.ORAFO_DRAFTS_EVIDENCE ? path.resolve(process.env.ORAFO_DRAFTS_EVIDENCE) : fileURLToPath(new URL('../.local/durable-drafts-20261025/browser-evidence/', import.meta.url));
const portValue = process.env.ORAFO_DRAFTS_PORT ?? '5293';
if (!/^[1-9]\d{0,4}$/.test(portValue) || Number(portValue) > 65535) throw new Error('ORAFO_DRAFTS_PORT must be an integer from 1 to 65535.');
const port = Number(portValue);
const dist = process.env.ORAFO_DRAFTS_DIST ? path.resolve(process.env.ORAFO_DRAFTS_DIST) : '';
if (!dist) throw new Error('Set ORAFO_DRAFTS_DIST to the frozen candidate before running durable-draft UI tests.');
// Reuse the reviewed read-only app fixture and isolated static server, while
// keeping this requirement's evidence separate from historical help runs.
process.env.ORAFO_HELP_EVIDENCE = evidence;

export default defineConfig({
  testDir: '.',
  testMatch: 'durable-drafts.spec.ts',
  outputDir: `${evidence}/results`,
  reporter: [['line'], ['json', { outputFile: `${evidence}/results.json` }]],
  timeout: 90_000,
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
    env: { ORAFO_HELP_DIST: dist, ORAFO_HELP_PORT: String(port), ORAFO_DEV_AUTO_LOGIN: 'false', ORAFO_API_TARGET: 'http://127.0.0.1:1' },
  },
});
