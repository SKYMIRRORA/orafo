import { fileURLToPath } from 'node:url';
import { defineConfig } from '@playwright/test';
import base from './personal-memory.config';

const local = fileURLToPath(new URL('../.local/personal-memory-editor-owner/', import.meta.url));
process.env.ORAFO_HELP_EVIDENCE = `${local}/browser-evidence/`;
export default defineConfig({
  ...base,
  testMatch: ['personal-memory.spec.ts', 'personal-memory-editor-owner.spec.ts'],
  outputDir: `${local}/results`,
  reporter: [['line'], ['json', { outputFile: `${local}/results.json` }]],
  use: { ...base.use, baseURL: 'http://127.0.0.1:5307' },
  webServer: { ...base.webServer as object, url: 'http://127.0.0.1:5307', env: { ORAFO_HELP_DIST: `${local}/dist`, ORAFO_HELP_PORT: '5307', ORAFO_DEV_AUTO_LOGIN: 'false', ORAFO_API_TARGET: 'http://127.0.0.1:1' } },
});
