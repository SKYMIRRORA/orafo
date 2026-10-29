import { defineConfig } from '@playwright/test';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const root = fileURLToPath(new URL('..', import.meta.url));
const evidence = path.resolve(process.env.ORAFO_SCRIPT_SETTER_RECOVERY_EVIDENCE ?? '.local/script-setter-recovery');
const portValue = process.env.ORAFO_SCRIPT_SETTER_RECOVERY_PORT ?? '5433';
if (!/^[1-9]\d{0,4}$/.test(portValue) || Number(portValue) > 65535) throw new Error('Invalid isolated script recovery port.');
const port = Number(portValue);
process.env.ORAFO_HELP_EVIDENCE = path.join(evidence, 'helper');

export default defineConfig({
  testDir: '.',
  testMatch: 'script-setter-recovery.spec.ts',
  workers: 1,
  retries: 0,
  timeout: 60_000,
  outputDir: path.join(evidence, 'results'),
  reporter: [['line'], ['json', { outputFile: path.join(evidence, 'results.json') }]],
  use: {
    baseURL: `http://127.0.0.1:${port}`,
    channel: process.env.ORAFO_SCRIPT_SETTER_RECOVERY_BROWSER ?? (process.platform === 'win32' ? 'msedge' : 'chromium'),
    viewport: { width: 1440, height: 1000 },
    actionTimeout: 10_000,
    screenshot: 'only-on-failure',
    trace: 'retain-on-failure',
  },
  // The same frozen production build is used by the other ordinary App checks.
  // This owned server has no live API target; exact browser fixtures supply HTTP.
  webServer: {
    command: 'node e2e/help-center.server.mjs',
    cwd: root,
    url: `http://127.0.0.1:${port}`,
    reuseExistingServer: false,
    timeout: 90_000,
    env: {
      ORAFO_HELP_DIST: path.resolve(process.env.ORAFO_SCRIPT_SETTER_RECOVERY_DIST ?? path.join(root, 'web/dist')),
      ORAFO_HELP_PORT: String(port),
      ORAFO_DEV_AUTO_LOGIN: 'false',
      ORAFO_API_TARGET: 'http://127.0.0.1:1',
    },
  },
});
