import fs from 'node:fs';
import path from 'node:path';
import net from 'node:net';
import { spawn, spawnSync } from 'node:child_process';
import { createRequire } from 'node:module';
import { fileURLToPath } from 'node:url';
import { verifyMemberTestReceipts } from './check-member-test-receipts.mjs';

const root = fileURLToPath(new URL('..', import.meta.url));
let database;
try { database = new URL(process.env.ORAFO_TEST_DATABASE_URL ?? ''); }
catch { throw Error('An explicit owned loopback member database URL is required.'); }
if (database.protocol !== 'postgres:' || database.hostname !== '127.0.0.1' || !/^\d+$/.test(database.port) || database.pathname !== '/orafo_member_ci' || database.search !== '?sslmode=disable' || database.hash || !database.username) throw Error('An explicit owned orafo_member_ci database on loopback is required.');
if (!process.env.ORAFO_MEMBER_AGENT_LIVE_ROOT || !process.env.ORAFO_MEMBER_AGENT_DIST) throw Error('Explicit owned live evidence root and frozen App build required.');
const ownedRoot = path.resolve(process.env.ORAFO_MEMBER_AGENT_LIVE_ROOT), dist = path.resolve(process.env.ORAFO_MEMBER_AGENT_DIST);
const privateDirectory = path.join(ownedRoot, 'private'), evidence = path.join(ownedRoot, 'evidence');
if (!fs.existsSync(path.join(dist, 'index.html')) || fs.existsSync(privateDirectory)) throw Error('A built App and a fresh owned fixture directory are required; existing evidence was preserved.');
fs.mkdirSync(privateDirectory, { recursive: true, mode: 0o700 });
fs.mkdirSync(evidence, { recursive: true, mode: 0o700 });
const require = createRequire(import.meta.url);
const playwright = path.join(path.dirname(require.resolve('playwright/package.json')), 'cli.js');
const providerEnvironment = /^(?:ORAFO|OPENAI|AZURE_OPENAI|ANTHROPIC|MINIMAX|MINIMAXI|DASHSCOPE|QWEN|GOOGLE|GEMINI|AWS|BEDROCK|ARK|VOLC|VOLCENGINE|DEEPSEEK|MISTRAL|COHERE|GROQ|REPLICATE|FAL|ELEVENLABS|MUREKA|SILICONFLOW|OLLAMA|HF|HUGGING_FACE)_/i;
const environment = Object.fromEntries(Object.entries(process.env).filter(([key]) => !providerEnvironment.test(key) && !/^(?:(?:HTTP|HTTPS|ALL)_PROXY|NODE_OPTIONS|GOFLAGS)$/i.test(key)));
Object.assign(environment, { ORAFO_TEST_DATABASE_URL: process.env.ORAFO_TEST_DATABASE_URL, ORAFO_MEMBER_AGENT_BROWSER_FIXTURE_DIR: privateDirectory, ORAFO_MEMBER_AGENT_FIXTURE_DIR: privateDirectory, ORAFO_MEMBER_AGENT_LIVE_EVIDENCE: evidence, ORAFO_MEMBER_AGENT_DIST: dist, ORAFO_MEMBER_AGENT_BROWSER: process.env.ORAFO_MEMBER_AGENT_BROWSER ?? 'chromium', ORAFO_DEV_AUTO_LOGIN: 'false' });

const sleep = milliseconds => new Promise(resolve => setTimeout(resolve, milliseconds));
function run(command, args, cwd, name) {
  const stdout = fs.openSync(path.join(evidence, name + '.log'), 'wx', 0o600), stderr = fs.openSync(path.join(evidence, name + '.stderr.log'), 'wx', 0o600);
  const child = spawn(command, args, { cwd, env: environment, stdio: ['ignore', stdout, stderr], windowsHide: true, detached: process.platform !== 'win32' });
  fs.closeSync(stdout); fs.closeSync(stderr);
  const finished = new Promise(resolve => { child.once('error', () => resolve({ code: null, spawnError: true })); child.once('exit', (code, signal) => resolve({ code, signal })); });
  return { child, finished };
}
async function bounded(finished, milliseconds, label) {
  let timer;
  try { return await Promise.race([finished, new Promise((_, reject) => { timer = setTimeout(() => reject(Error(label + ' exceeded its verification budget.')), milliseconds); })]); }
  finally { clearTimeout(timer); }
}
async function freePort(port) {
  await new Promise((resolve, reject) => { const server = net.createServer(); server.once('error', () => reject(Error('Owned live port is already occupied: ' + port))); server.listen(port, '127.0.0.1', () => server.close(resolve)); });
}
function stopOwnedTree(running) {
  if (!running || running.child.exitCode !== null || !running.child.pid) return;
  if (process.platform === 'win32') spawnSync('taskkill', ['/PID', String(running.child.pid), '/T', '/F'], { windowsHide: true, stdio: 'ignore' });
  else { try { process.kill(-running.child.pid, 'SIGTERM'); } catch {} }
}
const readJSON = name => {
  try { return JSON.parse(fs.readFileSync(path.join(privateDirectory, name), 'utf8')); }
  catch { throw Error('Owned member proof could not be read: ' + name); }
};
let go, browser, failure;
try {
  await freePort(18791); await freePort(5421);
  go = run(process.env.ORAFO_GO_EXECUTABLE ?? 'go', ['test', './internal/httpapi', '-p', '1', '-count=1', '-timeout=8m', '-json', '-run', '^TestMemberAgentBrowserFixturePG$'], path.join(root, 'backend'), 'go-fixture');
  let ended = false; go.finished.then(() => { ended = true; });
  const expires = Date.now() + 240_000;
  while (!fs.existsSync(path.join(privateDirectory, 'runtime.json'))) {
    if (ended || Date.now() > expires) throw Error('Owned Go member fixture did not become ready; inspect its private-free logs.');
    await sleep(200);
  }
  const fixture = readJSON('fixture.json');
  if (fixture.api !== 'http://127.0.0.1:18791' || fixture.webOrigin !== 'http://127.0.0.1:5421' || fixture.isolatedSchema !== true || !fixture.schema) throw Error('Owned Go fixture identity mismatch.');
  browser = run(process.execPath, [playwright, 'test', '-c', 'e2e/member-agent-live.config.ts'], root, 'browser');
  const outcome = await bounded(browser.finished, 240_000, 'Member live browser');
  if (outcome.code !== 0) throw Error('Member live browser failed; original evidence preserved.');
} catch (error) { failure = error; }
finally {
  stopOwnedTree(browser);
  if (go) {
    fs.writeFileSync(path.join(privateDirectory, 'stop'), 'owned member fixture verification finished\n', { mode: 0o600 });
    try { const outcome = await bounded(go.finished, 45_000, 'Owned Go member shutdown'); if (outcome.code !== 0) failure ??= Error('Owned Go member fixture did not verify its original receipts.'); }
    catch (error) { failure ??= error; stopOwnedTree(go); }
  }
  for (const name of ['browser-proof.json', 'backend-proof.json', 'final-counts.json']) if (fs.existsSync(path.join(privateDirectory, name))) fs.copyFileSync(path.join(privateDirectory, name), path.join(evidence, name));
}
try {
  if (failure) throw failure;
  const rows = fs.readFileSync(path.join(evidence, 'go-fixture.log'), 'utf8').trim().split(/\r?\n/).filter(Boolean).map(line => JSON.parse(line));
  const goReceipt = verifyMemberTestReceipts('live', rows);
  const report = JSON.parse(fs.readFileSync(path.join(evidence, 'browser-results.json'), 'utf8'));
  if (report.stats.expected !== 1 || report.stats.unexpected !== 0 || report.stats.flaky !== 0 || report.stats.skipped !== 0) throw Error('The one actual live browser case must pass without skips or retries.');
  const counts = readJSON('final-counts.json'), backend = readJSON('backend-proof.json'), browserProof = readJSON('browser-proof.json');
  if (counts.conversations !== 1 || counts.turns !== 3 || counts.runs !== 3 || counts.attempts !== 6 || counts.toolReceipts !== 3 || counts.providerCalls !== 6 || counts.workerErrors.length !== 0 || backend.length !== 3 || browserProof.apiRouteMocks !== 0 || browserProof.errors.length !== 0 || browserProof.foreign.length !== 0 || new Set(browserProof.runIds).size !== 3 || !browserProof.servedApp?.assets?.length) throw Error('Actual App, Go, PostgreSQL and loopback tool receipts did not match the original three Runs.');
  await freePort(18791); await freePort(5421);
  const proof = { status: 'passed', goReceipt, browserCases: 1, browserRetries: 0, counts, servedApp: browserProof.servedApp, apiRouteMocks: 0, provider: 'owned-loopback-only', sharedDeployment: false, closedPorts: [18791, 5421] };
  fs.writeFileSync(path.join(evidence, 'live-proof.json'), JSON.stringify(proof, null, 2) + '\n');
  console.log(JSON.stringify(proof));
} catch (error) { console.error(error.message); process.exitCode = 1; }
