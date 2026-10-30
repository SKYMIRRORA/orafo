import { defineConfig } from '@playwright/test';
import { fileURLToPath } from 'node:url';
const root = fileURLToPath(new URL('..', import.meta.url));
const output = `${root}/.local/run-trace-conversation`;
process.env.ORAFO_HELP_EVIDENCE = `${output}/browser`;
export default defineConfig({
  testDir: '.', testMatch: 'run-trace-conversation.spec.ts', workers: 1, retries: 0, timeout: 60000,
  outputDir: `${output}/results`, reporter: [['line'], ['json', { outputFile: `${output}/results.json` }]],
  use: { baseURL: 'http://127.0.0.1:5528', channel: 'msedge', viewport: { width: 1280, height: 840 }, screenshot: 'only-on-failure', trace: 'retain-on-failure' },
  webServer: { command: 'node e2e/help-center.server.mjs', cwd: root, url: 'http://127.0.0.1:5528', reuseExistingServer: false,
    env: { ORAFO_HELP_DIST: `${output}/dist`, ORAFO_HELP_PORT: '5528', ORAFO_DEV_AUTO_LOGIN: 'false', ORAFO_API_TARGET: 'http://127.0.0.1:1' } },
});
