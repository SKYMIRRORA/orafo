import { fileURLToPath } from 'node:url';
import { defineConfig } from '@playwright/test';

// Starts no server and loads no live browser state. The fixture owns its PG/API.
export default defineConfig({
  testDir: '.', testMatch: 'creative-team.spec.ts', workers: 1, retries: 0,
  timeout: 120_000, expect: { timeout: 15_000 }, forbidOnly: true,
  outputDir: fileURLToPath(new URL('../.local/creative-team-verification/browser/results', import.meta.url)),
  reporter: [['line'], ['json', { outputFile: fileURLToPath(new URL('../.local/creative-team-verification/browser/results.json', import.meta.url)) }]],
  use: { baseURL: 'http://127.0.0.1:5287', channel: 'msedge', viewport: { width: 1440, height: 1000 }, actionTimeout: 15_000, screenshot: 'only-on-failure', trace: 'off' },
});
