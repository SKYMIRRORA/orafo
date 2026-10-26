import { fileURLToPath } from 'node:url';
import { defineConfig } from '@playwright/test';

// Root starts the compatible candidate API/web. This config starts no service.
export default defineConfig({
  testDir: '.', testMatch: 'professional-context.spec.ts', workers: 1, retries: 0,
  timeout: 150_000, expect: { timeout: 15_000 }, forbidOnly: true,
  outputDir: fileURLToPath(new URL('../.local/creative-team-verification/professional-context-browser/results', import.meta.url)),
  reporter: [['line'], ['json', { outputFile: fileURLToPath(new URL('../.local/creative-team-verification/professional-context-browser/results.json', import.meta.url)) }]],
  use: { baseURL: 'http://127.0.0.1:5299', channel: 'msedge', viewport: { width: 1440, height: 1000 }, actionTimeout: 15_000, screenshot: 'only-on-failure', trace: 'off' },
});
