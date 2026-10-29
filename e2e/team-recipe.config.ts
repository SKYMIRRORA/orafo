import { defineConfig } from '@playwright/test';
import { fileURLToPath } from 'node:url';

export default defineConfig({
  testDir: '.', testMatch: 'team-recipe.spec.ts', workers: 1, retries: 0,
  timeout: 60_000, expect: { timeout: 10_000 },
  outputDir: '../.local/team-recipe-ui/results',
  reporter: [['line'], ['json', { outputFile: fileURLToPath(new URL('../.local/team-recipe-ui/results.json', import.meta.url)) }]],
  use: { baseURL: 'http://127.0.0.1:5437', channel: process.platform === 'win32' ? 'msedge' : 'chromium', viewport: { width: 1440, height: 1000 }, screenshot: 'only-on-failure' },
  webServer: {
    command: 'node e2e/help-center.server.mjs',
    cwd: fileURLToPath(new URL('..', import.meta.url)),
    url: 'http://127.0.0.1:5437', reuseExistingServer: false,
    env: { ORAFO_HELP_DIST: process.env.ORAFO_TEAM_RECIPE_DIST ?? fileURLToPath(new URL('../.local/team-recipe-ui/dist', import.meta.url)), ORAFO_HELP_PORT: '5437', ORAFO_DEV_AUTO_LOGIN: 'false' },
  },
});
