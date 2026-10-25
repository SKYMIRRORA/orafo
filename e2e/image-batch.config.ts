import { defineConfig } from '@playwright/test';
import { fileURLToPath } from 'node:url';
const root = fileURLToPath(new URL('..', import.meta.url)), local = fileURLToPath(new URL('../.local/image-batch-ui/', import.meta.url));
if (!process.env.ORAFO_IMAGE_BATCH_DIST) throw Error('Set a frozen ordinary production App bundle.');
process.env.ORAFO_HELP_EVIDENCE = `${local}/helper`;
export default defineConfig({ testDir: '.', testMatch: 'image-batch.spec.ts', workers: 1, retries: 0, forbidOnly: true, timeout: 60000, expect: { timeout: 10000 }, outputDir: `${local}/results`, reporter: [['line'], ['json', { outputFile: `${local}/results.json` }]], use: { baseURL: 'http://127.0.0.1:5309', channel: 'msedge', viewport: { width: 1280, height: 840 }, actionTimeout: 12000, trace: 'retain-on-failure', screenshot: 'only-on-failure' }, webServer: { command: 'node e2e/help-center.server.mjs', cwd: root, url: 'http://127.0.0.1:5309', reuseExistingServer: false, env: { ORAFO_HELP_DIST: process.env.ORAFO_IMAGE_BATCH_DIST, ORAFO_HELP_PORT: '5309', ORAFO_API_TARGET: 'http://127.0.0.1:1', ORAFO_DEV_AUTO_LOGIN: 'false' } } });
