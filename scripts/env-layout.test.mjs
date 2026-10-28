import assert from 'node:assert/strict';
import { test } from 'node:test';
import { readFileSync } from 'node:fs';
import { spawnSync } from 'node:child_process';
import path from 'node:path';
import { missingExampleLines } from './init-local-env.mjs';
import { parseEnvFile } from './lib/env-file.mjs';

const root = path.resolve(path.dirname(new URL(import.meta.url).pathname), '..');
const example = readFileSync(path.join(root, 'backend/.env.example'), 'utf8');

test('startup example keeps fake redeem and support values and empty payment secrets', () => {
  const values = parseEnvFile(example);
  assert.equal(values.ORAFO_REDEEM_CODES, 'DEMO-GIFT=1000:30,DEMO-WEEK=500:7');
  assert.equal(values.ORAFO_SUPPORT_EMAIL, 'support@example.invalid');
  assert.equal(values.ORAFO_BUSINESS_EMAIL, 'business@example.invalid');
  assert.equal(values.ORAFO_BILLING_CHECKOUT_URL, '');
  assert.equal(values.ORAFO_BILLING_WEBHOOK_SECRET, '');
  assert.equal(values.POSTGRES_PASSWORD, 'change-me-local-only');
});

test('existing local secrets are kept when example keys are appended', () => {
  const missing = missingExampleLines('POSTGRES_PASSWORD=keep-secret\nORAFO_REDEEM_CODES=KEEP=1:1\n', example);
  assert.equal(missing.some(line => line.startsWith('POSTGRES_PASSWORD=')), false);
  assert.equal(missing.some(line => line.startsWith('ORAFO_REDEEM_CODES=')), false);
  assert.equal(missing.some(line => line.startsWith('ORAFO_SUPPORT_EMAIL=')), true);
});

test('git keeps env examples and ignores copied secrets', () => {
  const check = file => spawnSync('git', ['check-ignore', '-q', '--', file], { cwd: root }).status;
  assert.equal(check('backend/.env.example'), 1);
  assert.equal(check('backend/envs/providers.env.example'), 1);
  assert.equal(check('backend/.env.local'), 0);
  assert.equal(check('backend/envs/providers.env'), 0);
});
