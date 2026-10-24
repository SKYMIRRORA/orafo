import { fileURLToPath } from 'node:url';
import { defineConfig } from '@playwright/test';

const root = fileURLToPath(new URL('..', import.meta.url));
const evidence = fileURLToPath(new URL('../.local/help-redesign-20261024/', import.meta.url));
// This server has no working API target or dev login. Every tested API read is
// handled by the browser fixture; unexpected requests are rejected there.
export default defineConfig({
  testDir: '.',
  testMatch: 'help-center.spec.ts',
  outputDir: `${evidence}/results`,
  reporter: [['line'], ['json', { outputFile: `${evidence}/results.json` }]],
  timeout: 60_000,
  workers: 1,
  use: {
    baseURL: 'http://127.0.0.1:5278',
    channel: 'msedge',
    viewport: { width: 1440, height: 900 },
    actionTimeout: 10_000,
    screenshot: 'only-on-failure',
    trace: 'retain-on-failure',
  },
  webServer: {
    command: 'node --input-type=module -e "import{preview}from\'vite\';await preview({configFile:\'web/vite.config.ts\',preview:{host:\'127.0.0.1\',port:5278,strictPort:true}});"',
    cwd: root,
    url: 'http://127.0.0.1:5278',
    reuseExistingServer: false,
    timeout: 120_000,
    env: { ORAFO_DEV_AUTO_LOGIN: 'false', ORAFO_API_TARGET: 'http://127.0.0.1:1' },
  },
});
