import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { defineConfig } from '@playwright/test';
const root = fileURLToPath(new URL('..', import.meta.url));
const evidence = path.resolve(process.env.ORAFO_KNOWLEDGE_EVIDENCE ?? `${root}/.local/knowledge-permission/browser`);
const port = Number(process.env.ORAFO_KNOWLEDGE_PORT ?? 5367);
if (!Number.isInteger(port) || port < 1 || port > 65535) throw Error('Invalid isolated knowledge test port');
export default defineConfig({
 testDir: '.', testMatch: 'knowledge-creative.spec.ts', forbidOnly: true, workers: 1, retries: 0, timeout: 30_000,
 outputDir: `${evidence}/results`, reporter: [['line'], ['json', { outputFile: `${evidence}/results.json` }]],
 use: { baseURL: `http://127.0.0.1:${port}`, channel: process.platform === 'win32' ? 'msedge' : undefined, viewport: { width: 1280, height: 900 }, actionTimeout: 7000, screenshot: 'only-on-failure', trace: 'retain-on-failure' },
 webServer: { command: 'node e2e/help-center.server.mjs', cwd: root, url: `http://127.0.0.1:${port}`, reuseExistingServer: false,
  env: { ORAFO_HELP_DIST: path.resolve(process.env.ORAFO_KNOWLEDGE_DIST ?? `${root}/.local/knowledge-permission/dist`), ORAFO_HELP_PORT: String(port), ORAFO_DEV_AUTO_LOGIN: 'false', ORAFO_API_TARGET: 'http://127.0.0.1:1' } },
});
