import { fileURLToPath } from 'node:url';
import { defineConfig } from '@playwright/test';

const run = process.env.ORAFO_AGENT_MANAGEMENT_UI_RUN ?? 'current';
if (!/^[a-z0-9-]+$/.test(run)) throw new Error('Invalid isolated UI run name');

// The opt-in Go fixture owns its schema/API. This config uses an isolated browser.
export default defineConfig({
 testDir: '.', testMatch: 'agent-management.spec.ts', workers: 1, retries: 0,
 timeout: 150_000, expect: { timeout: 15_000 }, forbidOnly: true,
 outputDir: fileURLToPath(new URL(`../.local/agent-management-live/ui/${run}/results`, import.meta.url)),
 reporter: [['line'], ['json', { outputFile: fileURLToPath(new URL(`../.local/agent-management-live/ui/${run}/results.json`, import.meta.url)) }]],
 use: { baseURL: 'http://127.0.0.1:5297', channel: 'msedge', viewport: { width: 1440, height: 1000 }, actionTimeout: 15_000, screenshot: 'only-on-failure', trace: 'off' },
});
