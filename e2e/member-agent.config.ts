import { defineConfig } from '@playwright/test';
import { fileURLToPath } from 'node:url';

export default defineConfig({
  testDir: '.', testMatch: 'member-agent.spec.ts', workers: 1, retries: 0,
  timeout: 90_000, expect: { timeout: 15_000 },
  outputDir: '../.local/member-agent-ui/results',
  reporter: [['line'], ['json', { outputFile: fileURLToPath(new URL('../.local/member-agent-ui/results.json', import.meta.url)) }]],
  use: { baseURL: 'http://127.0.0.1:5419', channel: 'msedge', viewport: { width: 1440, height: 1000 }, screenshot: 'only-on-failure' },
  webServer: { command: 'node node_modules/vite/bin/vite.js preview --config web/vite.config.ts --host 127.0.0.1 --port 5419 --strictPort', cwd: fileURLToPath(new URL('..', import.meta.url)), url: 'http://127.0.0.1:5419', reuseExistingServer: false },
});
