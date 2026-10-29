import { fileURLToPath } from 'node:url';
import path from 'node:path';
import { defineConfig } from '@playwright/test';

const root = fileURLToPath(new URL('..', import.meta.url));
function explicit(name: string) {
  const value = process.env[name];
  if (!value?.trim()) throw new Error(`${name} must explicitly name the isolated toolbar test input.`);
  return value;
}
const dist = path.resolve(explicit('ORAFO_HELP_DIST'));
const evidence = path.resolve(explicit('ORAFO_HELP_EVIDENCE'));
const privateRoot = path.join(root, '.local') + path.sep;
if (!dist.startsWith(privateRoot) || !evidence.startsWith(privateRoot)) throw new Error('Toolbar dist and evidence must stay in this worktree .local directory.');
const portValue = explicit('ORAFO_HELP_PORT');
if (!/^[1-9]\d{0,4}$/.test(portValue) || Number(portValue) > 65535 || [5173, 8790].includes(Number(portValue))) throw new Error('ORAFO_HELP_PORT must name a private test port, not a main-site port.');
const port = Number(portValue);
const browser = process.env.ORAFO_HELP_BROWSER ?? (process.platform === 'win32' ? 'msedge' : 'chromium');

export default defineConfig({
  testDir: '.', testMatch: 'project-toolbar-layout.spec.ts',
  outputDir: path.join(evidence, 'results'),
  reporter: [['line'], ['json', { outputFile: path.join(evidence, 'results.json') }]],
  workers: 1, retries: 0, forbidOnly: true, timeout: 60_000,
  use: {
    baseURL: `http://127.0.0.1:${port}`, browserName: 'chromium',
    channel: browser === 'chromium' ? undefined : browser,
    actionTimeout: 10_000, screenshot: 'only-on-failure', trace: 'retain-on-failure',
  },
  webServer: {
    command: 'node e2e/help-center.server.mjs', cwd: root,
    url: `http://127.0.0.1:${port}`, reuseExistingServer: false, timeout: 120_000,
    env: { ORAFO_HELP_DIST: dist, ORAFO_HELP_PORT: String(port), ORAFO_DEV_AUTO_LOGIN: 'false', ORAFO_API_TARGET: 'http://127.0.0.1:1' },
  },
});
