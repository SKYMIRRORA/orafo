import { defineConfig } from '@playwright/test';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { loadLegacyFixture } from './script-setter-legacy-feedback.build.mjs';

const directory = path.dirname(fileURLToPath(import.meta.url));
const fixture = loadLegacyFixture();
export default defineConfig({
  testDir: directory, testMatch: 'script-setter-legacy-feedback.spec.ts',
  workers: 1, retries: 0, forbidOnly: true,
  timeout: 20000, globalTimeout: 120000, expect: { timeout: 3500 },
  outputDir: path.join(fixture.outputRoot, fixture.phase + '-results'),
  reporter: [['list'], ['json', { outputFile: path.join(fixture.outputRoot, fixture.phase + '-results.json') }]],
  use: {
    baseURL: 'http://127.0.0.1:5497', channel: 'msedge', viewport: { width: 1280, height: 900 },
    screenshot: 'only-on-failure', trace: 'retain-on-failure',
  },
  webServer: {
    command: 'node e2e/script-setter-legacy-feedback.server.mjs', cwd: path.resolve(directory, '..'),
    url: 'http://127.0.0.1:5497/__ready', reuseExistingServer: false, timeout: 120000,
    env: {
      ORAFO_LEGACY_SETTER_PHASE: fixture.phase,
      ORAFO_LEGACY_SETTER_SOURCE: fixture.source,
      ORAFO_LEGACY_SETTER_CANDIDATE: fixture.candidate,
      ORAFO_LEGACY_SETTER_MANIFEST: fixture.manifestPath,
    },
  },
});
