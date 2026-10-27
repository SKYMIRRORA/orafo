import { fileURLToPath } from 'node:url';
import path from 'node:path';
import { defineConfig } from '@playwright/test';
const root = fileURLToPath(new URL('..', import.meta.url));
const evidence = process.env.ORAFO_PROFESSIONAL_EVIDENCE ? path.resolve(process.env.ORAFO_PROFESSIONAL_EVIDENCE) : path.resolve(root, '.local/r1026-02-finish/professional-browser');
const dist = process.env.ORAFO_HELP_DIST ? path.resolve(process.env.ORAFO_HELP_DIST) : path.resolve(root, '.local/r1026-02-finish/web-dist');
process.env.ORAFO_HELP_EVIDENCE = evidence;
export default defineConfig({ testDir: '.', testMatch: 'professional-writing.spec.ts', workers: 1, timeout: 60_000, outputDir: path.join(evidence, 'results'), reporter: [['line'], ['json', { outputFile: path.join(evidence, 'results.json') }]], use: { baseURL: 'http://127.0.0.1:5331', channel: 'msedge', viewport: { width: 1440, height: 900 }, actionTimeout: 10_000, screenshot: 'only-on-failure', trace: 'retain-on-failure' }, webServer: { command: 'node e2e/help-center.server.mjs', cwd: root, url: 'http://127.0.0.1:5331', reuseExistingServer: false, timeout: 120_000, env: { ORAFO_HELP_DIST: dist, ORAFO_HELP_PORT: '5331', ORAFO_DEV_AUTO_LOGIN: 'false', ORAFO_API_TARGET: 'http://127.0.0.1:1' } } });
