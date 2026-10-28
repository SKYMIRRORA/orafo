import { defineConfig } from '@playwright/test';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = fileURLToPath(new URL('..', import.meta.url));
const evidence = path.resolve(process.env.ORAFO_SCRIPT_SETTER_EVIDENCE ?? path.join(root, '.local/script-setter-v2/ui'));
export default defineConfig({
  testDir: '.', testMatch: 'script-setter.spec.ts', workers: 1, retries: 0, forbidOnly: true,
  timeout: 45_000, globalTimeout: 180_000, expect: { timeout: 8_000 },
  outputDir: path.join(evidence, 'results'),
  reporter: [['list'], ['json', { outputFile: path.join(evidence, 'results.json') }]],
  use: {
    baseURL: 'http://127.0.0.1:5486', channel: process.env.CI ? undefined : (process.env.ORAFO_SCRIPT_SETTER_BROWSER ?? 'msedge'),
    viewport: { width: 1280, height: 900 }, actionTimeout: 5_000,
    screenshot: 'only-on-failure', trace: 'retain-on-failure',
  },
  webServer: {
    command: 'node e2e/script-setter.server.mjs', cwd: root,
    url: 'http://127.0.0.1:5486/__ready', reuseExistingServer: false, timeout: 15_000,
    env: { ORAFO_API_TARGET: 'http://127.0.0.1:1', ORAFO_DEV_AUTO_LOGIN: 'false' },
  },
});
