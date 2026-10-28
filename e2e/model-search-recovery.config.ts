import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { defineConfig } from '@playwright/test';

const root = fileURLToPath(new URL('..', import.meta.url));
const evidence = path.resolve(process.env.ORAFO_MODEL_SEARCH_RECOVERY_EVIDENCE ?? path.join(root, '.local/model-search-recovery-ui'));
export default defineConfig({
  testDir: '.', testMatch: 'model-search-recovery.spec.ts', workers: 1, retries: 0, forbidOnly: true,
  timeout: 30_000, expect: { timeout: 10_000 },
  outputDir: path.join(evidence, 'results'),
  reporter: [['line'], ['json', { outputFile: path.join(evidence, 'results.json') }]],
  use: { baseURL: 'http://127.0.0.1:5537', channel: process.env.ORAFO_MODEL_SEARCH_RECOVERY_BROWSER ?? 'chromium', screenshot: 'only-on-failure', trace: 'off' },
  webServer: { command: 'node e2e/model-search-recovery.server.mjs', cwd: root, url: 'http://127.0.0.1:5537', reuseExistingServer: false },
});
