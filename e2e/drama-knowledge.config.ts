import { fileURLToPath } from 'node:url';
import { defineConfig } from '@playwright/test';

// Root controls the isolated PG, API and Vite. This starts no service.
export default defineConfig({
  testDir: '.', testMatch: 'drama-knowledge.spec.ts', workers: 1, retries: 0, timeout: 120_000, expect: { timeout: 15_000 }, forbidOnly: true,
  outputDir: fileURLToPath(new URL('../.local/creative-team-verification/knowledge-browser/results', import.meta.url)),
  reporter: [['line'], ['json', { outputFile: fileURLToPath(new URL('../.local/creative-team-verification/knowledge-browser/results.json', import.meta.url)) }]],
  use: { baseURL: 'http://127.0.0.1:5287', channel: 'msedge', viewport: { width: 1440, height: 1000 }, actionTimeout: 15_000, screenshot: 'only-on-failure', trace: 'off' },
});
