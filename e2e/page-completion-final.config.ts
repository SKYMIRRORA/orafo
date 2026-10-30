import { defineConfig } from '@playwright/test';
import { fileURLToPath } from 'node:url';
import { resolve } from 'node:path';

const root = fileURLToPath(new URL('..', import.meta.url));
const stage = process.env.ORAFO_PAGE_COMPLETION_STAGE ?? 'stage6';
if (!['final', 'stage2', 'stage3', 'stage4', 'stage5', 'stage6'].includes(stage)) throw new Error('ORAFO_PAGE_COMPLETION_STAGE must be final or stage2 through stage6.');
const relativeOutput = `.local/page-completion-final${stage === 'final' ? '' : '-' + stage}`;
const output = resolve(root, relativeOutput);
// Keep 5519: the existing watermark suite verifies a real same-origin cookie.
const origin = 'http://127.0.0.1:5519';
process.env.ORAFO_HELP_EVIDENCE = resolve(output, 'browser');
process.env.ORAFO_SCRIPT_SETTER_RECOVERY_EVIDENCE = resolve(output, 'setter-recovery');

export default defineConfig({
  testDir: '.',
  testMatch: [
    'creation-page-audit.spec.ts',
    'director-budget-completion.spec.ts',
    'account-security.spec.ts',
    'workspace-completion.spec.ts',
    'workspace-archive-recovery.spec.ts',
    'billing.spec.ts',
    'page-completion.spec.ts',
    'personal-tools-races.spec.ts',
    'personal-financial-races.spec.ts',
    'model-management.spec.ts',
    'emotion-comparison.spec.ts',
    'script-setter-recovery.spec.ts',
    'help-context-navigation.spec.ts',
  ],
  fullyParallel: false,
  workers: 1,
  retries: 0,
  forbidOnly: true,
  timeout: 240_000,
  globalTimeout: 20 * 60_000,
  expect: { timeout: 12_000 },
  outputDir: resolve(output, 'results'),
  reporter: [['line'], ['json', { outputFile: resolve(output, 'results.json') }]],
  metadata: {
    stage,
    expectedTests: stage === 'stage6' ? 124 : stage === 'stage5' ? 123 : stage === 'stage3' || stage === 'stage4' ? 122 : 110,
    freezeCommand: 'node e2e/page-completion-final.build.mjs',
    receipt: `${relativeOutput}/build-receipt.json`,
    boundary: 'One frozen production App; explicit synthetic HTTP fixtures; no live backend or paid providers.',
  },
  use: {
    baseURL: origin,
    channel: process.env.ORAFO_FINAL_BROWSER ?? 'msedge',
    viewport: { width: 1440, height: 900 },
    actionTimeout: 12_000,
    screenshot: 'only-on-failure',
    trace: 'retain-on-failure',
  },
  webServer: {
    // Verifies both source inputs and every output byte before starting preview.
    command: 'node e2e/page-completion-final.build.mjs --serve',
    cwd: root,
    url: origin,
    timeout: 90_000,
    reuseExistingServer: false,
    env: {
      ORAFO_PAGE_COMPLETION_STAGE: stage,
      ORAFO_HELP_DIST: resolve(output, 'dist'),
      ORAFO_HELP_PORT: '5519',
      ORAFO_DEV_AUTO_LOGIN: 'false',
      ORAFO_API_TARGET: 'http://127.0.0.1:1',
    },
  },
});
