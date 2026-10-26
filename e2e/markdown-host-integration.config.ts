import { fileURLToPath } from 'node:url';
import { resolve } from 'node:path';
import { defineConfig } from '@playwright/test';

const root = fileURLToPath(new URL('..', import.meta.url));
const evidence = resolve(process.env.ORAFO_MD_HOST_EVIDENCE ?? `${root}/.local/markdown-host-integration/app`);
process.env.ORAFO_HELP_EVIDENCE = evidence;

export default defineConfig({
  testDir: '.', testMatch: 'markdown-host-integration.spec.ts', forbidOnly: true,
  outputDir: `${evidence}/results`,
  reporter: [['line'], ['json', { outputFile: `${evidence}/results.json` }]],
  timeout: 45_000, workers: 1, retries: 0,
  use: { baseURL: 'http://127.0.0.1:5326', channel: 'msedge', viewport: { width: 1280, height: 840 }, actionTimeout: 10_000, screenshot: 'only-on-failure', trace: 'retain-on-failure' },
  webServer: {
    command: 'node e2e/help-center.server.mjs', cwd: root, url: 'http://127.0.0.1:5326', reuseExistingServer: false,
    env: { ORAFO_HELP_DIST: resolve(process.env.ORAFO_MD_HOST_DIST ?? `${root}/.local/markdown-host-integration/cta-final-dist`), ORAFO_HELP_PORT: '5326', ORAFO_DEV_AUTO_LOGIN: 'false', ORAFO_API_TARGET: 'http://127.0.0.1:1' },
  },
});
