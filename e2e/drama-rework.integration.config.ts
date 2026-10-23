import { fileURLToPath } from 'node:url';
import { defineConfig } from '@playwright/test';

export default defineConfig({
 testDir: '.', testMatch: 'drama-rework.integration.spec.ts', workers: 1, timeout: 150_000,
 outputDir: fileURLToPath(new URL('../.local/integration-verification/g3-browser/results', import.meta.url)),
 reporter: [['line'], ['json', { outputFile: fileURLToPath(new URL('../.local/integration-verification/g3-browser/results.json', import.meta.url)) }]],
 use: {baseURL: 'http://127.0.0.1:5276',channel:'msedge',viewport:{width:1440,height:900},actionTimeout:15000,screenshot:'only-on-failure'},
});
