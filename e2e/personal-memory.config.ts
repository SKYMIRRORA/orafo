import { fileURLToPath } from 'node:url';
import { defineConfig } from '@playwright/test';
const root = fileURLToPath(new URL('..', import.meta.url));
const dist = fileURLToPath(new URL('../.local/personal-memory/dist', import.meta.url));
const evidence = fileURLToPath(new URL('../.local/personal-memory/results', import.meta.url));
process.env.ORAFO_HELP_EVIDENCE = fileURLToPath(new URL('../.local/personal-memory/browser-evidence/', import.meta.url));
export default defineConfig({
  testDir: '.', testMatch: 'personal-memory.spec.ts', workers: 1, retries: 0, forbidOnly: true,
  timeout: 60_000, expect: { timeout: 12_000 }, outputDir: evidence,
  reporter: [['line'], ['json', { outputFile: `${evidence}.json` }]],
  use: { baseURL: 'http://127.0.0.1:5297', channel: 'msedge', viewport: { width: 1280, height: 900 }, actionTimeout: 12_000, screenshot: 'only-on-failure', trace: 'retain-on-failure' },
  webServer: { command: 'node e2e/help-center.server.mjs', cwd: root, url: 'http://127.0.0.1:5297', reuseExistingServer: false, timeout: 30_000, env: { ORAFO_HELP_DIST: dist, ORAFO_HELP_PORT: '5297', ORAFO_DEV_AUTO_LOGIN: 'false', ORAFO_API_TARGET: 'http://127.0.0.1:1' } },
});
