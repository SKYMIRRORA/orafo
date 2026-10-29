import { defineConfig } from '@playwright/test';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
const root = fileURLToPath(new URL('..', import.meta.url));
const evidence = path.resolve(process.env.ORAFO_DIRECTOR_STORAGE_EVIDENCE ?? path.join(root, '.local/director-storage/browser'));
const browser = process.env.ORAFO_DIRECTOR_STORAGE_BROWSER ?? (process.env.CI ? 'chromium' : 'msedge');
export default defineConfig({ testDir: '.', testMatch: 'director-storage.spec.ts', workers: 1, retries: 0, forbidOnly: true, timeout: 30_000, globalTimeout: 180_000, expect: { timeout: 6_000 }, outputDir: path.join(evidence, 'results'), reporter: [['list'], ['json', { outputFile: path.join(evidence, 'results.json') }]], use: { baseURL: 'http://127.0.0.1:5443', browserName: 'chromium', channel: browser === 'chromium' ? undefined : browser, viewport: { width: 1440, height: 900 }, actionTimeout: 5_000, screenshot: 'only-on-failure', trace: 'retain-on-failure' }, webServer: { command: 'node e2e/director-storage.server.mjs', cwd: root, url: 'http://127.0.0.1:5443/__ready', reuseExistingServer: false, timeout: 15_000, env: { ORAFO_API_TARGET: 'http://127.0.0.1:1', ORAFO_DEV_AUTO_LOGIN: 'false' } } });
