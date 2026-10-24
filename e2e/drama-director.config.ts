import { fileURLToPath } from 'node:url';
import { defineConfig } from '@playwright/test';

// The root task controls the isolated PG/API/Vite fixture; this starts none.
export default defineConfig({
  testDir: '.', testMatch: 'drama-director.spec.ts', workers: 1, retries: 0,
  timeout: 120_000, expect: { timeout: 15_000 }, forbidOnly: true,
  outputDir: fileURLToPath(new URL('../.local/creative-team-verification/director-browser/results', import.meta.url)),
  reporter: [['line'], ['json', { outputFile: fileURLToPath(new URL('../.local/creative-team-verification/director-browser/results.json', import.meta.url)) }]],
  use: { baseURL: 'http://127.0.0.1:5287', channel: 'msedge', viewport: { width: 1440, height: 1000 }, actionTimeout: 15_000, screenshot: 'only-on-failure', trace: 'off' },
});
