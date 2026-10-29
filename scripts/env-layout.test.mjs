import assert from 'node:assert/strict';
import { test } from 'node:test';
import { readFileSync, writeFileSync, copyFileSync, mkdirSync, mkdtempSync, rmSync } from 'node:fs';
import { spawnSync } from 'node:child_process';
import path from 'node:path';
import { tmpdir } from 'node:os';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { parseEnvFile } from './lib/env-file.mjs';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const example = readFileSync(path.join(root, 'backend/.env.example'), 'utf8');
function fixture(t, withExample = true) {
  const dir = mkdtempSync(path.join(tmpdir(), "orafo-env-$&-$'-"));
  for (const child of ['scripts/lib', 'backend/envs', 'empty-bin']) mkdirSync(path.join(dir, child), { recursive: true });
  for (const file of ['scripts/init-local-env.mjs', 'scripts/lib/env-file.mjs']) copyFileSync(path.join(root, file), path.join(dir, file));
  if (withExample) writeFileSync(path.join(dir, 'backend/.env.example'), example);
  t.after(() => {
    const target = path.resolve(dir), parent = path.resolve(tmpdir());
    if (!target.startsWith(parent + path.sep) || !path.basename(target).startsWith('orafo-env-')) throw new Error('Unexpected fixture cleanup target');
    rmSync(target, { recursive: true, force: true });
  });
  const env = { ...process.env };
  for (const key of Object.keys(env)) if (/^(PATH|ORAFO_.*|DATABASE_URL|OPENAI.*|MINIMAX.*|DASHSCOPE.*)$/i.test(key)) delete env[key];
  // No Docker executable or real provider configuration is available.
  env.PATH = path.join(dir, 'empty-bin');
  return { dir, local: path.join(dir, 'backend/.env.local'), run(expression) {
    const source = `const setup = await import(${JSON.stringify(pathToFileURL(path.join(dir, 'scripts/init-local-env.mjs')).href)}); process.stdout.write(JSON.stringify(${expression}));`;
    const result = spawnSync(process.execPath, ['--input-type=module', '-e', source], { cwd: dir, env, encoding: 'utf8', windowsHide: true });
    assert.equal(result.status, 0, result.stderr); return JSON.parse(result.stdout);
  } };
}
test('startup examples leave payment and decision execution unconfigured and publish only fake local redeem and mail', () => {
  const values = parseEnvFile(example);
  assert.equal(values.ORAFO_REDEEM_CODES, 'DEMO-GIFT=1000:30,DEMO-WEEK=500:7');
  assert.equal(values.ORAFO_SUPPORT_EMAIL, 'support@example.invalid');
  assert.equal(values.ORAFO_BUSINESS_EMAIL, 'business@example.invalid');
  for (const key of ['ORAFO_BILLING_CHECKOUT_URL', 'ORAFO_BILLING_WEBHOOK_SECRET']) assert.equal(values[key], '');
  assert.equal(values.POSTGRES_PASSWORD, 'change-me-local-only');
  const provider = parseEnvFile(readFileSync(path.join(root, 'backend/envs/providers.env.example'), 'utf8'));
  assert.equal(provider.ORAFO_DECISION_ENABLED, 'false');
  for (const [key, value] of Object.entries(provider)) if (/API_KEY$/.test(key)) assert.equal(value, '', key);
});
test('existing local bytes and choices survive setup without automatic example additions', t => {
  const f = fixture(t), original = 'POSTGRES_PASSWORD=synthetic-existing\r\nORAFO_REDEEM_CODES=KEEP=1:1\r\nUNKNOWN_FUTURE="leave literal $&"\r\n';
  writeFileSync(f.local, original);
  assert.deepEqual(f.run('setup.initLocalEnv()'), { created: false, models: 0, added: [] });
  assert.equal(readFileSync(f.local, 'utf8'), original);
});
test('new setup generates local secrets, keeps dollar paths literal and defaults new capabilities off', t => {
  const f = fixture(t); assert.deepEqual(f.run('setup.initLocalEnv()'), { created: true, models: 0, added: [] });
  const values = parseEnvFile(readFileSync(f.local, 'utf8'));
  assert.match(values.POSTGRES_PASSWORD, /^[A-Za-z0-9_-]{43}$/); assert.notEqual(values.POSTGRES_PASSWORD, 'change-me-local-only');
  assert.equal(new URL(values.DATABASE_URL).password, values.POSTGRES_PASSWORD);
  assert.equal(values.ORAFO_DATA_DIR, path.join(f.dir, 'backend/.data/assets'));
  assert.equal(values.ORAFO_DECISION_ENABLED, 'false');
  assert.equal(values.ORAFO_REDEEM_CODES, 'DEMO-GIFT=1000:30,DEMO-WEEK=500:7');
  assert.equal(values.ORAFO_SUPPORT_EMAIL, 'support@example.invalid');
  assert.equal(values.ORAFO_BUSINESS_EMAIL, 'business@example.invalid');
});
test('fragment reads are lexical and local values win without shell evaluation or env writes', t => {
  const f = fixture(t), local = 'ORAFO_TEXT_MODEL=local-model\n'; writeFileSync(f.local, local);
  writeFileSync(path.join(f.dir, 'backend/envs/providers.env'), 'ORAFO_TEXT_MODEL=fragment-model\nORAFO_TEXT_API_KEY=synthetic-fragment\nORAFO_DATA_DIR=relative/assets\nLITERAL=$(must-not-run)\n');
  const values = f.run('setup.readLocalEnv()');
  assert.equal(values.ORAFO_TEXT_MODEL, 'local-model'); assert.equal(values.ORAFO_TEXT_API_KEY, 'synthetic-fragment');
  assert.equal(values.ORAFO_DATA_DIR, path.resolve(f.dir, 'relative/assets')); assert.equal(values.LITERAL, '$(must-not-run)');
  assert.equal(readFileSync(f.local, 'utf8'), local);
});
test('missing optional example retains the original minimal startup defaults', t => {
  const f = fixture(t, false); f.run('setup.initLocalEnv()'); const values = parseEnvFile(readFileSync(f.local, 'utf8'));
  assert.equal(values.TEMPORAL_ADDRESS, '127.0.0.1:7240'); assert.equal(values.TEMPORAL_NAMESPACE, 'default');
  assert.equal(values.ORAFO_API_ADDR, '127.0.0.1:8790'); assert.equal(values.ORAFO_COOKIE_SECURE, 'false');
  assert.equal(values.ORAFO_DECISION_ENABLED, 'false'); assert.ok(values.ORAFO_ALLOWED_ORIGINS.includes('http://localhost:5173'));
});
test('git keeps examples and ignores copied local secrets', () => {
  const check = file => spawnSync('git', ['check-ignore', '-q', '--', file], { cwd: root, windowsHide: true }).status;
  assert.equal(check('backend/.env.example'), 1); assert.equal(check('backend/envs/providers.env.example'), 1);
  assert.equal(check('backend/.env.local'), 0); assert.equal(check('backend/envs/providers.env'), 0);
});
