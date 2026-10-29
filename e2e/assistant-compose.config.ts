import { defineConfig } from '@playwright/test';
import { fileURLToPath } from 'node:url';

export default defineConfig({
 testDir: '.',
 testMatch: 'assistant-compose.spec.ts',
 workers: 1,
 retries: 0,
 timeout: 45000,
 outputDir: '../.local/assistant-compose/results',
 reporter: [['list']],
 use: {
  baseURL: 'http://127.0.0.1:5296',
  channel: process.env.CI ? undefined : 'msedge',
  viewport: { width: 1280, height: 900 },
 },
 webServer: {
  command: 'node e2e/assistant-compose.server.mjs',
  cwd: fileURLToPath(new URL('..', import.meta.url)),
  url: 'http://127.0.0.1:5296/__ready',
  reuseExistingServer: false,
  env: { ORAFO_API_TARGET: 'http://127.0.0.1:1', ORAFO_DEV_AUTO_LOGIN: 'false' },
 },
});
