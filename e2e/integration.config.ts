import { fileURLToPath } from 'node:url';
import { defineConfig } from '@playwright/test';

// These acceptance tests use an explicitly started isolated API/PostgreSQL pair.
// They never start or reuse the shared dev stack and never mock persistence.
export default defineConfig({
  testDir: '.',
  testMatch: 'conversation-assets.integration.spec.ts',
  outputDir: fileURLToPath(new URL('../.local/integration-verification/browser-results', import.meta.url)),
  timeout: 120_000,
  workers: 1,
  reporter: [['line'], ['json', { outputFile: fileURLToPath(new URL('../.local/integration-verification/browser-test-results.json', import.meta.url)) }]],
  use: {
    actionTimeout: 15_000,
    baseURL: process.env.ORAFO_INTEGRATION_BASE_URL ?? 'http://127.0.0.1:5276',
    channel: 'msedge',
    viewport: { width: 1440, height: 900 },
    screenshot: 'only-on-failure',
  },
});
