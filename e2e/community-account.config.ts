import { defineConfig } from '@playwright/test';
import { fileURLToPath } from 'node:url';
const root = fileURLToPath(new URL('..', import.meta.url));
const dist = fileURLToPath(new URL('../.local/community-account/dist', import.meta.url));
const phase = process.env.ORAFO_COMMUNITY_ACCOUNT_PHASE ?? 'current';
if (!/^[a-z0-9-]+$/.test(phase)) throw Error('Use a local evidence phase name.');
const out = fileURLToPath(new URL(`../.local/community-account/${phase}`, import.meta.url));
process.env.ORAFO_HELP_EVIDENCE = `${out}/http`;
export default defineConfig({
 testDir: '.', testMatch: 'community-account.spec.ts', workers: 1, retries: 0, forbidOnly: true, timeout: 45000, outputDir: `${out}/results`,
 reporter: [['list'], ['json', { outputFile: `${out}/results.json` }]],
 use: { baseURL: 'http://127.0.0.1:5301', channel: 'msedge', viewport: { width: 1280, height: 840 }, actionTimeout: 12000, screenshot: 'only-on-failure', trace: 'retain-on-failure' },
 webServer: { command: 'node e2e/help-center.server.mjs', cwd: root, url: 'http://127.0.0.1:5301', reuseExistingServer: false, timeout: 30000, env: { ORAFO_HELP_DIST: dist, ORAFO_HELP_PORT: '5301', ORAFO_DEV_AUTO_LOGIN: 'false', ORAFO_API_TARGET: 'http://127.0.0.1:1' } },
});
