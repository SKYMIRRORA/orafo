import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { defineConfig } from '@playwright/test';

const fixturePath = fileURLToPath(new URL('../.local/member-agent-live/fixture.json', import.meta.url));
const fixture = JSON.parse(readFileSync(fixturePath, 'utf8')) as { api: string; isolatedSchema: boolean };
const api = new URL(fixture.api);
if (!fixture.isolatedSchema || api.protocol !== 'http:' || api.hostname !== '127.0.0.1' || api.port !== '18791') throw new Error('The live member suite requires its owned isolated Go fixture on port18791.');

// Normal built App, real Go API, owned PG schema and loopback provider. No API mocks.
export default defineConfig({
  testDir: '.', testMatch: 'member-agent-live.spec.ts', workers: 1, retries: 0, forbidOnly: true,
  timeout: 120_000, expect: { timeout: 30_000 },
  outputDir: fileURLToPath(new URL('../.local/member-agent-live/browser-results', import.meta.url)),
  reporter: [['line'], ['json', { outputFile: fileURLToPath(new URL('../.local/member-agent-live/browser-results.json', import.meta.url)) }]],
  use: { baseURL: 'http://127.0.0.1:5421', channel: 'msedge', viewport: { width: 1440, height: 1000 }, screenshot: 'only-on-failure', trace: 'off' },
  webServer: {
    command: 'node node_modules/vite/bin/vite.js preview --config web/vite.config.ts --host 127.0.0.1 --port 5421 --strictPort',
    cwd: fileURLToPath(new URL('..', import.meta.url)),
    env: { ORAFO_API_TARGET: fixture.api, ORAFO_DEV_AUTO_LOGIN: 'false' },
    url: 'http://127.0.0.1:5421', reuseExistingServer: false,
  },
});
