import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { defineConfig } from '@playwright/test';
const root = fileURLToPath(new URL('..', import.meta.url));
const local = path.join(root, '.local/r1026-02-deploy-20261028/frontend');
const evidence = process.env.ORAFO_WRITING_EVIDENCE ?? path.join(local, 'actual-browser-first');
export default defineConfig({ testDir: '.', testMatch: 'writing-plan-bridge.integration.spec.ts', workers: 1, timeout: 180_000, outputDir: path.join(evidence, 'results'), reporter: [['line'], ['json', { outputFile: path.join(evidence, 'results.json') }]], expect: { timeout: 10_000 }, use: { baseURL: 'http://127.0.0.1:5348', channel: 'msedge', viewport: { width: 1440, height: 900 }, actionTimeout: 10_000, screenshot: 'only-on-failure', trace: 'retain-on-failure' }, webServer: { command: 'node .local/r1026-02-deploy-20261028/frontend/actual-ui.server.mjs', cwd: root, url: 'http://127.0.0.1:5348', reuseExistingServer: false, timeout: 60_000 } });
