import { defineConfig } from '@playwright/test';
import { fileURLToPath } from 'node:url';

export default defineConfig({
  testDir: '.', testMatch: 'member-agent.spec.ts', workers: 1, retries: 0,
  timeout: 90_000, expect: { timeout: 15_000 },
  outputDir: '../.local/member-agent-ui/results',
  reporter: [['line'], ['json', { outputFile: fileURLToPath(new URL('../.local/member-agent-ui/results.json', import.meta.url)) }]],
  use: { baseURL: 'http://127.0.0.1:5419', channel: process.env.ORAFO_MEMBER_BROWSER ?? (process.platform === 'win32' ? 'msedge' : 'chromium'), viewport: { width: 1440, height: 1000 }, screenshot: 'only-on-failure' },
  webServer: {
    command: 'node e2e/help-center.server.mjs',
    cwd: fileURLToPath(new URL('..', import.meta.url)),
    url: 'http://127.0.0.1:5419', reuseExistingServer: false,
    env: {
      ORAFO_HELP_DIST: process.env.ORAFO_MEMBER_DIST ?? fileURLToPath(new URL('../web/dist', import.meta.url)),
      ORAFO_HELP_PORT: '5419', ORAFO_DEV_AUTO_LOGIN: 'false', ORAFO_API_TARGET: 'http://127.0.0.1:1',
    },
  },
});
