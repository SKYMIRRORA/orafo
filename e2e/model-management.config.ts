import { fileURLToPath } from 'node:url';
import { defineConfig } from '@playwright/test';

export default defineConfig({
  testDir: '.', testMatch: 'model-management.spec.ts', workers: 1, retries: 0,
  timeout: 60_000, expect: { timeout: 12_000 }, forbidOnly: true,
  outputDir: fileURLToPath(new URL('../.local/model-management/ui/results', import.meta.url)),
  reporter: [['line'], ['json', { outputFile: fileURLToPath(new URL('../.local/model-management/ui/results.json', import.meta.url)) }]],
  use: { baseURL: 'http://127.0.0.1:5193', channel: 'msedge', viewport: { width: 1280, height: 900 }, actionTimeout: 12_000, screenshot: 'only-on-failure', trace: 'off' },
});
