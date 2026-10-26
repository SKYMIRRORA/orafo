import { fileURLToPath } from 'node:url';
import { defineConfig } from '@playwright/test';

// The parent task owns the isolated PG/API fixture and sealed web bundle.
// This test never starts/stops services or invokes a model endpoint.
export default defineConfig({
  testDir: '.', testMatch: 'agent-harness-fixed-case.spec.ts', workers: 1, retries: 0,
  timeout: 120_000, expect: { timeout: 15_000 }, forbidOnly: true,
  outputDir: fileURLToPath(new URL('../.local/r1026-02-execution/fixed-case-browser/results', import.meta.url)),
  reporter: [['line'], ['json', { outputFile: fileURLToPath(new URL('../.local/r1026-02-execution/fixed-case-browser/results.json', import.meta.url)) }]],
  use: { baseURL: 'http://127.0.0.1:5287', channel: 'msedge', viewport: { width: 1440, height: 1000 }, actionTimeout: 15_000, screenshot: 'only-on-failure', trace: 'off' },
});
