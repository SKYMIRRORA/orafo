import { spawn, spawnSync } from 'node:child_process';
import { randomBytes } from 'node:crypto';
import { mkdirSync, existsSync, readFileSync, writeFileSync, openSync, closeSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { createServer } from 'node:net';
import { startPersonalAgentMock } from './mock-personal-agent.mjs';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
export const sandboxTestConfig = Object.freeze({
  root, directory: path.join(root, '.local/sandbox-e2e-20261018'),
  container: 'orafo-sandbox-e2e-20261018', database: 'orafo_sandbox_e2e',
  owner: 'orafo.sandbox-e2e', ownerId: '20261018',
  databasePort: 55443, apiPort: 8797, webPort: 5192, mockPort: 8806,
  namespace: 'orafo-sandbox-e2e-20261018',
});
const c = sandboxTestConfig;
const privatePath = path.join(c.directory, 'private.json');
function checked(executable, args, options = {}) {
  const r = spawnSync(executable, args, { cwd: root, encoding: 'utf8', windowsHide: true, ...options });
  if (r.status !== 0) throw new Error(`${path.basename(executable)} ${args[0]} failed; no credentials emitted`);
  return r.stdout.trim();
}
async function freePort(port) {
  await new Promise((resolve, reject) => {
    const s = createServer();
    s.once('error', () => reject(new Error(`Dedicated port ${port} is occupied; its owner was preserved`)));
    s.listen(port, '127.0.0.1', () => s.close(resolve));
  });
}
function ownedContainer() {
  const r = spawnSync('docker', ['inspect', c.container], { encoding: 'utf8', windowsHide: true });
  if (r.status !== 0) return null;
  const data = JSON.parse(r.stdout)[0];
  if (data.Config.Labels?.[c.owner] !== c.ownerId) throw new Error('Container ownership mismatch');
  const binding = data.NetworkSettings.Ports?.['5432/tcp'];
  if (binding?.length !== 1 || binding[0].HostIp !== '127.0.0.1' || binding[0].HostPort !== String(c.databasePort)) throw new Error('Dedicated PostgreSQL binding mismatch');
  return data;
}
export async function prepareSandboxTest() {
  mkdirSync(c.directory, { recursive: true });
  if (!existsSync(privatePath)) {
    writeFileSync(privatePath, JSON.stringify({ password: randomBytes(24).toString('hex') }), { flag: 'wx', mode: 0o600 });
    if (process.platform === 'win32') checked('icacls', [privatePath, '/inheritance:r', '/grant:r', `${process.env.USERDOMAIN}\\${process.env.USERNAME}:(F)`, 'SYSTEM:(F)']);
  }
  const secrets = JSON.parse(readFileSync(privatePath, 'utf8'));
  const pg = ownedContainer();
  if (!pg) {
    await freePort(c.databasePort);
    checked('docker', ['run', '--detach', '--name', c.container, '--label', `${c.owner}=${c.ownerId}`,
      '--publish', `127.0.0.1:${c.databasePort}:5432`, '--tmpfs', '/var/lib/postgresql/data:rw',
      '--env', 'POSTGRES_USER=sandbox_test', '--env', `POSTGRES_PASSWORD=${secrets.password}`,
      '--env', `POSTGRES_DB=${c.database}`, 'postgres:16-alpine']);
  } else if (!pg.State.Running) throw new Error('Owned database is stopped; no unrelated service was started');
  let ready = false;
  for (let i = 0; i < 50; i++) {
    const r = spawnSync('docker', ['exec', c.container, 'pg_isready', '-U', 'sandbox_test', '-d', c.database], { windowsHide: true, encoding: 'utf8' });
    if (r.status === 0) { ready = true; break; }
    await new Promise(resolve => setTimeout(resolve, 200));
  }
  if (!ready) throw new Error('Dedicated PostgreSQL readiness failed');
  const temporal = ['exec', 'orafo-v1-temporal-1', 'temporal', 'operator', 'namespace'];
  const found = spawnSync('docker', [...temporal, 'describe', c.namespace, '--address', '127.0.0.1:7233'], { windowsHide: true, encoding: 'utf8' });
  if (found.status !== 0) checked('docker', [...temporal, 'create', c.namespace, '--address', '127.0.0.1:7233']);
  writeFileSync(path.join(c.directory, 'manifest.json'), JSON.stringify({ ...c, preparedAt: new Date().toISOString(), paidProvidersEnabled: false, privateConfig: 'private.json (never archive)' }, null, 2));
  return c;
}
export function sandboxTestEnv(extra = {}) {
  const secret = JSON.parse(readFileSync(privatePath, 'utf8'));
  const env = { ...process.env };
  for (const key of Object.keys(env)) {
    if (/^ORAFO_(TEXT|IMAGE|VIDEO|TTS|ASR|S3|SANDBOX)_/.test(key) || /API_KEY|ACCESS_TOKEN|AUTH_TOKEN|SECRET|PASSWORD/.test(key)) delete env[key];
  }
  return { ...env, DATABASE_URL: `postgres://sandbox_test:${secret.password}@127.0.0.1:${c.databasePort}/${c.database}?sslmode=disable&pool_max_conns=8`,
    ORAFO_PROFILE: 'test', ORAFO_DEV_MEMBERSHIP_USER: '', ORAFO_DEV_CAP_IMAGES: '0',
    ORAFO_API_ADDR: `127.0.0.1:${c.apiPort}`, ORAFO_DATA_DIR: path.join(c.directory, 'assets'),
    ORAFO_MIGRATIONS_DIR: path.join(root, 'backend/migrations'),
    TEMPORAL_ADDRESS: '127.0.0.1:7240', TEMPORAL_NAMESPACE: c.namespace,
    ORAFO_ALLOWED_ORIGINS: `http://sandbox.localhost:${c.webPort},http://localhost:${c.webPort},http://127.0.0.1:${c.webPort}`,
    ORAFO_ALLOW_HTTP_PROVIDER: 'true',
    ORAFO_TEXT_ENDPOINT: `http://127.0.0.1:${c.mockPort}/v1/chat/completions`,
    ORAFO_TEXT_API_KEY: 'personal-agent-test-only', ORAFO_TEXT_MODEL: 'mock-text', ...extra };
}
export function sandboxServiceTestEnv() {
  const meta = JSON.parse(readFileSync(path.join(c.directory, 'sandbox-service.json'), 'utf8'));
  if (meta.url !== 'http://127.0.0.1:8810' || !/^[0-9a-f]{64}$/.test(meta.profileDigest) || meta.testProfile !== true) throw new Error('Dedicated sandbox service metadata mismatch');
  const token = readFileSync(path.join(c.directory, 'sandbox-token'), 'utf8');
  if (!/^[0-9a-f]{96}$/.test(token)) throw new Error('Dedicated sandbox token file mismatch');
  return { ORAFO_SANDBOX_URL: meta.url, ORAFO_SANDBOX_TOKEN: token,
    ORAFO_SANDBOX_PROFILE_DIGEST: meta.profileDigest, ORAFO_SANDBOX_TEST_PROFILE: 'true' };
}
export async function launchSandboxTest(extra = {}) {
  await prepareSandboxTest();
  for (const port of [c.apiPort, c.mockPort]) await freePort(port);
  const bin = path.join(c.directory, 'bin', String(Date.now())); mkdirSync(bin, { recursive: true });
  const build = spawnSync('go', ['build', '-o', bin + path.sep, './cmd/api', './cmd/worker'], { cwd: path.join(root, 'backend'), windowsHide: true, encoding: 'utf8' });
  writeFileSync(path.join(c.directory, 'build.log'), `${build.stdout ?? ''}\n${build.stderr ?? ''}`);
  if (build.status !== 0) throw new Error('Dedicated Go build failed; inspect private build.log');
  const mock = await startPersonalAgentMock({ port: c.mockPort });
  const env = sandboxTestEnv(extra), children = [];
  for (const name of ['api', 'worker']) {
    const fd = openSync(path.join(c.directory, `${name}.log`), 'a');
    const executable = path.join(bin, `${name}${process.platform === 'win32' ? '.exe' : ''}`);
    const child = spawn(executable, [], { cwd: path.join(root, 'backend'), env, windowsHide: true, stdio: ['ignore', fd, fd] });
    closeSync(fd); children.push({ name, executable, child });
  }
  writeFileSync(path.join(c.directory, 'processes.json'), JSON.stringify({ supervisorPid: process.pid,
    children: children.map(({ name, executable, child }) => ({ name, executable, pid: child.pid })),
    owner: c.owner, ownerId: c.ownerId, apiPort: c.apiPort, namespace: c.namespace }, null, 2));
  for (const signal of ['SIGINT', 'SIGTERM']) process.on(signal, () => {
    for (const { child } of children) child.kill('SIGTERM');
    void mock.close().finally(() => process.exit(0));
  });
  console.log(`Dedicated sandbox acceptance API ${c.apiPort}, fixture ${c.mockPort}; credentials excluded from output`);
}
if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  try {
    if (process.argv.includes('--prepare-only')) await prepareSandboxTest();
    else await launchSandboxTest(sandboxServiceTestEnv());
  } catch (error) { console.error(error.message); process.exitCode = 1; }
}
