import assert from 'node:assert/strict';
import { test } from 'node:test';
import { readFileSync, mkdtempSync, mkdirSync, copyFileSync, writeFileSync, existsSync, rmSync } from 'node:fs';
import { spawnSync } from 'node:child_process';
import path from 'node:path';
import os from 'node:os';
import { appendContactAuthConfig, isolateContactAuthTestEnv } from './contact-auth-config.mjs';
import { parseEnvFile } from './env-file.mjs';

const template = readFileSync(new URL('../../backend/auth-login.env.example', import.meta.url), 'utf8');
test('auth example is inert and covers every production sender configuration', () => {
  const values = parseEnvFile(template);
  const service = readFileSync(new URL('../../backend/internal/contactdelivery/service.go', import.meta.url), 'utf8');
  for (const [, key] of service.matchAll(/env\("(ORAFO_AUTH_[A-Z_]+)"\)/g)) assert.ok(Object.hasOwn(values, key), key);
  assert.ok(Object.hasOwn(values, 'ORAFO_DEVELOPER_USER_IDS'));
  assert.ok(Object.hasOwn(values, 'ORAFO_AUTH_TRUSTED_PROXY_CIDRS'));
  assert.ok(Object.values(values).every(value => value === ''));
});
test('append preserves original CRLF bytes, passwords, quotes and deliberately empty values', () => {
  const existing = '\uFEFF# private\r\nDATABASE_URL=keep\r\nORAFO_AUTH_OTP_SECRET=\r\nORAFO_AUTH_SMTP_PASSWORD="literal#$\\\\x= y"';
  const result = appendContactAuthConfig(existing, template);
  assert.ok(result.content.startsWith(existing + '\r\n'));
  assert.ok(!result.added.includes('ORAFO_AUTH_OTP_SECRET'));
  assert.ok(!result.added.includes('ORAFO_AUTH_SMTP_PASSWORD'));
  assert.equal(parseEnvFile(result.content).ORAFO_AUTH_SMTP_PASSWORD, parseEnvFile(existing).ORAFO_AUTH_SMTP_PASSWORD);
  assert.ok(!result.content.replace(/\r\n/g, '').includes('\n'));
  assert.equal(appendContactAuthConfig(result.content, template).content, result.content);
  assert.deepEqual(appendContactAuthConfig(result.content, template).added, []);
});
test('refuse live defaults or unrelated config without installing anything', () => {
  assert.throws(() => appendContactAuthConfig('KEEP=yes\n', 'ORAFO_AUTH_SMS_TOKEN=nonempty'));
  assert.throws(() => appendContactAuthConfig('', 'DATABASE_URL='));
});
test('test profile shadows inherited current and future auth senders without altering base env', () => {
  const base = { ORAFO_AUTH_SMS_TOKEN: 'real', ORAFO_AUTH_SMTP_HOST: 'real', ORAFO_AUTH_FUTURE: 'real', DATABASE_URL: 'isolated', ORAFO_TEXT_ENDPOINT: 'existing' };
  const isolated = isolateContactAuthTestEnv(base);
  assert.equal(base.ORAFO_AUTH_SMS_TOKEN, 'real');
  for (const [key, value] of Object.entries(isolated)) if (key.startsWith('ORAFO_AUTH_')) assert.equal(value, '');
  assert.equal(isolated.DATABASE_URL, 'isolated');
  assert.equal(isolated.ORAFO_TEXT_ENDPOINT, 'existing');
  assert.equal(isolateContactAuthTestEnv({}).ORAFO_AUTH_OTP_SECRET, '');
});
test('setup command refuses missing local config, appends once and never prints credentials', () => {
  const scratch = mkdtempSync(path.join(os.tmpdir(), 'orafo-auth-config-'));
  try {
    mkdirSync(path.join(scratch, 'scripts', 'lib'), { recursive: true });
    mkdirSync(path.join(scratch, 'backend'));
    for (const file of ['scripts/setup-auth-env.mjs', 'scripts/lib/contact-auth-config.mjs', 'scripts/lib/env-file.mjs', 'backend/auth-login.env.example']) {
      copyFileSync(new URL('../../' + file, import.meta.url), path.join(scratch, file));
    }
    const run = () => spawnSync(process.execPath, [path.join(scratch, 'scripts', 'setup-auth-env.mjs')], { encoding: 'utf8' });
    const target = path.join(scratch, 'backend', '.env.local');
    assert.equal(run().status, 1);
    assert.equal(existsSync(target), false);
    const original = '# original\r\nDATABASE_URL=never-print-private-fixture\r\nORAFO_AUTH_SMS_TOKEN="keep-private-token"';
    writeFileSync(target, original);
    const result = run();
    assert.equal(result.status, 0, result.stderr);
    assert.ok(!result.stdout.includes('private-fixture') && !result.stdout.includes('private-token'));
    const after = readFileSync(target, 'utf8');
    assert.ok(after.startsWith(original + '\r\n'));
    assert.equal(parseEnvFile(after).ORAFO_AUTH_SMS_TOKEN, 'keep-private-token');
    assert.equal(run().status, 0);
    assert.equal(readFileSync(target, 'utf8'), after);
  } finally {
    // Only the exact directory created by this test is removed.
    assert.equal(path.dirname(scratch), path.resolve(os.tmpdir()));
    assert.ok(path.basename(scratch).startsWith('orafo-auth-config-'));
    rmSync(scratch, { recursive: true, force: true });
  }
});
