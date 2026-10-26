import { defineConfig } from '@playwright/test';
import { fileURLToPath } from 'node:url';
import { resolve } from 'node:path';

const root = fileURLToPath(new URL('..', import.meta.url));
const evidence = resolve(process.env.ORAFO_NODE_RELATIONS_EVIDENCE ?? `${root}/.local/node-relations-depth2/app`);
if (!process.env.ORAFO_NODE_RELATIONS_DIST) throw Error('Set ORAFO_NODE_RELATIONS_DIST to a frozen ordinary production App bundle.');
process.env.ORAFO_HELP_EVIDENCE = `${evidence}/helper`;
process.env.ORAFO_RELATIONS_EVIDENCE = `${evidence}/one-hop`;
process.env.ORAFO_NODE_RELATIONS_EVIDENCE = evidence;

export default defineConfig({
  testDir: '.', testMatch: ['node-relations.spec.ts', 'node-relations-depth.spec.ts'],
  workers: 1, retries: 0, forbidOnly: true, timeout: 60000,
  outputDir: `${evidence}/results`, reporter: [['line'], ['json', { outputFile: `${evidence}/results.json` }]],
  use: { baseURL: 'http://127.0.0.1:5315', channel: 'msedge', viewport: { width: 1280, height: 840 }, actionTimeout: 10000, trace: 'retain-on-failure', screenshot: 'only-on-failure' },
  // The server has no working API target or developer login. Only GET browser
  // fixtures run; unexpected API requests fail instead of reaching a service.
  webServer: { command: 'node e2e/help-center.server.mjs', cwd: root, url: 'http://127.0.0.1:5315', reuseExistingServer: false,
    env: { ORAFO_HELP_DIST: process.env.ORAFO_NODE_RELATIONS_DIST, ORAFO_HELP_PORT: '5315', ORAFO_API_TARGET: 'http://127.0.0.1:1', ORAFO_DEV_AUTO_LOGIN: 'false' } },
});
