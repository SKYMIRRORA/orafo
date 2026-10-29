import { readFileSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import path from 'node:path';
import { defineConfig } from '@playwright/test';

const fixtureDirectory = path.resolve(process.env.ORAFO_MEMBER_AGENT_FIXTURE_DIR ?? fileURLToPath(new URL('../.local/member-agent-live/', import.meta.url)));
const evidence = path.resolve(process.env.ORAFO_MEMBER_AGENT_LIVE_EVIDENCE ?? fixtureDirectory);
const fixturePath = path.join(fixtureDirectory, 'fixture.json');
const fixture = JSON.parse(readFileSync(fixturePath, 'utf8')) as { api: string; isolatedSchema: boolean };
const api = new URL(fixture.api);
if (!fixture.isolatedSchema || api.protocol !== 'http:' || api.hostname !== '127.0.0.1' || api.port !== '18791') throw new Error('The live member suite requires its owned isolated Go fixture on port18791.');

// Normal built App, real Go API, owned PG schema and loopback provider. No API mocks.
export default defineConfig({
  testDir: '.', testMatch: 'member-agent-live.spec.ts', workers: 1, retries: 0, forbidOnly: true,
  timeout: 120_000, expect: { timeout: 30_000 },
  outputDir: path.join(evidence, 'browser-results'),
  reporter: [['line'], ['json', { outputFile: path.join(evidence, 'browser-results.json') }]],
  use: { baseURL: 'http://127.0.0.1:5421', channel: process.env.ORAFO_MEMBER_AGENT_BROWSER ?? (process.platform === 'win32' ? 'msedge' : 'chromium'), viewport: { width: 1440, height: 1000 }, screenshot: 'only-on-failure', trace: 'off' },
  webServer: {
    command: 'node e2e/member-agent-live.server.mjs',
    cwd: fileURLToPath(new URL('..', import.meta.url)),
    env: { ORAFO_MEMBER_AGENT_FIXTURE_DIR: fixtureDirectory, ORAFO_MEMBER_AGENT_DIST: process.env.ORAFO_MEMBER_AGENT_DIST ?? '', ORAFO_DEV_AUTO_LOGIN: 'false' },
    url: 'http://127.0.0.1:5421', reuseExistingServer: false,
  },
});
