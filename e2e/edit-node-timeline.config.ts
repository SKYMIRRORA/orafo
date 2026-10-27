import { fileURLToPath } from 'node:url';
import { resolve } from 'node:path';
import { defineConfig } from '@playwright/test';

const root = fileURLToPath(new URL('..', import.meta.url));
const evidence = resolve(process.env.ORAFO_EDIT_TIMELINE_EVIDENCE ?? `${root}/.local/edit-node-timeline/app`);
process.env.ORAFO_HELP_EVIDENCE = evidence;

export default defineConfig({
  testDir: '.', testMatch: 'edit-node-timeline.spec.ts', forbidOnly: true,
  outputDir: `${evidence}/results`,
  reporter: [['line'], ['json', { outputFile: `${evidence}/results.json` }]],
  timeout: 45_000, workers: 1, retries: 0,
  use: { baseURL: 'http://127.0.0.1:5325', channel: 'msedge', viewport: { width: 1280, height: 840 }, actionTimeout: 10_000, screenshot: 'only-on-failure', trace: 'retain-on-failure' },
  webServer: {
    command: 'node e2e/help-center.server.mjs', cwd: root, url: 'http://127.0.0.1:5325', reuseExistingServer: false,
    env: { ORAFO_HELP_DIST: resolve(process.env.ORAFO_EDIT_TIMELINE_DIST ?? `${root}/.local/edit-node-timeline/dist`), ORAFO_HELP_PORT: '5325', ORAFO_DEV_AUTO_LOGIN: 'false', ORAFO_API_TARGET: 'http://127.0.0.1:1' },
  },
});
