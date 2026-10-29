import { fileURLToPath } from 'node:url';
import { resolve } from 'node:path';
import { defineConfig } from '@playwright/test';

const root = fileURLToPath(new URL('..', import.meta.url));
const evidence = resolve(process.env.ORAFO_MESSAGE_DRAFT_EVIDENCE ?? `${root}/.local/engineering-audit/message-draft-ui`);
process.env.ORAFO_HELP_EVIDENCE = evidence;
if (!process.env.ORAFO_MESSAGE_DRAFT_DIST) throw new Error('Set ORAFO_MESSAGE_DRAFT_DIST to a frozen ordinary App build.');

export default defineConfig({
  testDir: '.', testMatch: 'message-draft-recovery.spec.ts', forbidOnly: true,
  outputDir: `${evidence}/results`,
  reporter: [['line'], ['json', { outputFile: `${evidence}/results.json` }]],
  timeout: 45_000, workers: 1, retries: 0,
  use: { baseURL: 'http://127.0.0.1:5397', ...(process.platform === 'win32' ? { channel: 'msedge' as const } : { browserName: 'chromium' as const }), viewport: { width: 1280, height: 840 }, actionTimeout: 10_000, screenshot: 'only-on-failure', trace: 'retain-on-failure' },
  webServer: {
    command: 'node e2e/help-center.server.mjs', cwd: root, url: 'http://127.0.0.1:5397', reuseExistingServer: false,
    env: { ORAFO_HELP_DIST: resolve(process.env.ORAFO_MESSAGE_DRAFT_DIST), ORAFO_HELP_PORT: '5397', ORAFO_DEV_AUTO_LOGIN: 'false', ORAFO_API_TARGET: 'http://127.0.0.1:1' },
  },
});
