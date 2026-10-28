/** Opt-in, owned full-App integration services. Never reads .env files or credentials. */
import { spawn, spawnSync } from 'node:child_process';
import { randomUUID, createHash } from 'node:crypto';
import { createServer, request as httpRequest } from 'node:http';
import { createConnection } from 'node:net';
import { existsSync, mkdirSync, openSync, readFileSync, writeFileSync, statSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

export const fullRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
export const systemEnvironment = () => Object.fromEntries(Object.entries(process.env).filter(([key]) => /^(PATH|PATHEXT|SYSTEMROOT|WINDIR|COMSPEC|TEMP|TMP|USERPROFILE|HOMEDRIVE|HOMEPATH|APPDATA|LOCALAPPDATA|PROGRAMDATA|PROGRAMFILES|PROGRAMFILES\(X86\)|OS|NUMBER_OF_PROCESSORS|PROCESSOR_ARCHITECTURE|GOPATH|GOMODCACHE|GOCACHE|GOTOOLCHAIN)$/i.test(key)));
export const sourceHashes = () => {
  const listing = spawnSync('git', ['ls-files', '-z', '--', 'backend', 'web', 'packages', 'scripts', 'package.json', 'package-lock.json'], { cwd: fullRoot, env: systemEnvironment(), encoding: 'utf8', windowsHide: true });
  if (listing.status !== 0) throw new Error('Cannot freeze tracked build sources');
  const files = [...new Set([...listing.stdout.split('\0').filter(Boolean), 'e2e/script-setter-full-server.mjs', 'e2e/script-setter-full.mjs', 'e2e/script-setter-full-README.md'])].filter(file => !file.split('/').some(part => part === '.local' || part === 'node_modules' || part.startsWith('.env'))).sort();
  return Object.fromEntries(files.map(file => [file, createHash('sha256').update(readFileSync(path.join(fullRoot, file))).digest('hex')]));
};
export function fullConfig() {
  const requireValue = key => { const value = process.env[`ORAFO_FULLTEST_${key}`]; if (!value) throw new Error(`Explicit ORAFO_FULLTEST_${key} is required`); return value; };
  const databaseUrl = requireValue('DATABASE_URL'), db = new URL(databaseUrl), database = decodeURIComponent(db.pathname.slice(1));
  if (!['postgres:', 'postgresql:'].includes(db.protocol) || !['127.0.0.1', 'localhost'].includes(db.hostname) || !/^(setterui|script_setter_full_)[a-z0-9_-]*$/.test(database)) throw new Error('Use a dedicated loopback setterui*/script_setter_full_* database; shared databases are forbidden');
  const namespace = requireValue('TEMPORAL_NAMESPACE'), temporal = requireValue('TEMPORAL_ADDRESS');
  if (!/^script-setter-full-[a-z0-9-]+$/.test(namespace) || !/^(127\.0\.0\.1|localhost):\d+$/.test(temporal)) throw new Error('Use an explicit loopback Temporal address and owned script-setter-full-* namespace');
  const port = key => { const value = Number(requireValue(key)); if (!Number.isInteger(value) || value < 1024 || value > 65535 || [5173, 5174, 8790, 8791, 8799].includes(value)) throw new Error('Default/shared development ports are forbidden'); return value; };
  const apiPort = port('API_PORT'), webPort = port('WEB_PORT'), providerPort = port('PROVIDER_PORT');
  if (new Set([apiPort, webPort, providerPort]).size !== 3) throw new Error('The three owned service ports must differ');
  const output = path.resolve(fullRoot, requireValue('OUTPUT')), local = path.resolve(fullRoot, '.local') + path.sep;
  if (!output.startsWith(local) || output === local.slice(0, -1)) throw new Error('Evidence must use an explicitly named directory inside this checkout .local/');
  return { databaseUrl, database, namespace, temporal, apiPort, webPort, providerPort, output, base: `http://127.0.0.1:${webPort}` };
}

async function main() {
  const config = fullConfig(), clean = systemEnvironment();
  for (const port of [config.apiPort, config.webPort, config.providerPort]) {
    const available = await new Promise(resolve => { const socket = createConnection({ host: '127.0.0.1', port }); socket.once('connect', () => { socket.destroy(); resolve(false); }); socket.once('error', () => resolve(true)); });
    if (!available) throw new Error(`Owned port ${port} is occupied; no existing process was stopped`);
  }
  const marker = path.join(config.output, '.owned-script-setter-full-app');
  if (existsSync(config.output) && !existsSync(marker)) throw new Error('Existing output directory has no suite ownership marker; choose a new directory');
  mkdirSync(path.join(config.output, 'bin'), { recursive: true }); mkdirSync(path.join(config.output, 'assets'), { recursive: true }); writeFileSync(marker, 'script-setter-full-app\n');
  const run = (command, args, label, env = clean, cwd = fullRoot) => { const value = spawnSync(command, args, { cwd, env, encoding: 'utf8', windowsHide: true }); writeFileSync(path.join(config.output, `${label}.log`), `${value.stdout ?? ''}${value.stderr ?? ''}`); if (value.status !== 0) throw new Error(`${label} failed; inspect the owned output log`); };
  const hashes = sourceHashes(), fakeToken = randomUUID(), owner = randomUUID();
  run('go', ['build', '-o', path.join(config.output, 'bin') + path.sep, './cmd/api', './cmd/worker', './cmd/migrate'], 'build-services', { ...clean, GOMAXPROCS: '2' }, path.join(fullRoot, 'backend'));
  const vite = path.join(fullRoot, 'node_modules/vite/bin/vite.js');
  run(process.execPath, [vite, 'build', '--outDir', path.join(config.output, 'web')], 'build-web', { ...clean, ORAFO_DEV_AUTO_LOGIN: 'false' }, path.join(fullRoot, 'web'));
  if (JSON.stringify(hashes) !== JSON.stringify(sourceHashes())) throw new Error('Source changed during the owned build; rebuild before acceptance');
  const env = { ...clean, DATABASE_URL: config.databaseUrl, ORAFO_PROFILE: 'test', ORAFO_API_ADDR: `127.0.0.1:${config.apiPort}`, ORAFO_ALLOWED_ORIGINS: config.base, ORAFO_COOKIE_SECURE: 'false', ORAFO_BACKGROUND_JOBS_DISABLED: 'true', ORAFO_DATA_DIR: path.join(config.output, 'assets'), ORAFO_MIGRATIONS_DIR: path.join(fullRoot, 'backend/migrations'), TEMPORAL_ADDRESS: config.temporal, TEMPORAL_NAMESPACE: config.namespace, ORAFO_TEXT_ENDPOINT: `http://127.0.0.1:${config.providerPort}/v1/chat/completions`, ORAFO_TEXT_MODEL: 'MiniMax-M3', ORAFO_TEXT_API_KEY: fakeToken, ORAFO_ALLOW_HTTP_PROVIDER: 'true', ORAFO_DEV_CAP_IMAGES: '0', ORAFO_IMAGE_ENDPOINT: '', ORAFO_IMAGE_API_KEY: '', ORAFO_IMAGE_EDIT_ENDPOINT: '', ORAFO_IMAGE_EDIT_API_KEY: '', ORAFO_VIDEO_ENDPOINT: '', ORAFO_VIDEO_API_KEY: '', ORAFO_TTS_ENDPOINT: '', ORAFO_TTS_API_KEY: '', ORAFO_ASR_ENDPOINT: '', ORAFO_ASR_API_KEY: '', ORAFO_DEV_MEMBERSHIP_USER: '' };
  run(path.join(config.output, 'bin/migrate.exe'), [], 'migrate', env, path.join(fullRoot, 'backend'));
  const calls = [], children = [], servers = []; let stopping = false;
  const shutdown = () => { if (stopping) return; stopping = true; for (const child of children) child.kill(); for (const server of servers) server.close(); setTimeout(() => process.exit(0), 1000).unref(); };
  process.on('SIGINT', shutdown); process.on('SIGTERM', shutdown);
  const serve = async (port, handler) => { const server = createServer(handler); servers.push(server); await new Promise((resolve, reject) => { server.once('error', reject); server.listen(port, '127.0.0.1', resolve); }); };
  const gitHead = spawnSync('git', ['rev-parse', 'HEAD'], { cwd: fullRoot, env: clean, encoding: 'utf8', windowsHide: true }).stdout.trim();
  const manifest = { suite: 'script-setter-full-app', owner, gitHead, database: config.database, namespace: config.namespace, apiPort: config.apiPort, webPort: config.webPort, providerPort: config.providerPort, sourceHashes: hashes, inheritedProviderCredentials: false, fakeOnly: true };
  await serve(config.providerPort, async (req, res) => {
    const send = (status, body) => { res.writeHead(status, { 'content-type': 'application/json' }); res.end(JSON.stringify(body)); };
    if (req.method === 'GET' && req.url === '/owner') return send(200, manifest);
    if (req.method === 'GET' && req.url === '/requests') return send(200, calls);
    if (req.method !== 'POST' || req.url !== '/v1/chat/completions' || req.headers.authorization !== `Bearer ${fakeToken}`) return send(403, { error: 'owned_fake_provider_only' });
    const chunks = []; for await (const chunk of req) chunks.push(chunk); const body = JSON.parse(Buffer.concat(chunks).toString('utf8'));
    calls.push({ at: new Date().toISOString(), body }); writeFileSync(path.join(config.output, 'provider-requests.json'), JSON.stringify(calls, null, 2));
    const document = `# 药铺的最后一张货单\n\n## 第一场 古代药铺 日 内\n\n1. 近景。林岚把货单移到窗下，对着药柜核对封签。\n林岚：这行字后补过，第${calls.length}版货单要逐项核清。\n\n2. 中景。周衡挡住门口的人，把原账册放到柜台。\n周衡：先按原账算。\n\n3. 特写。林岚划去多收的一笔，将货单交还。她把旁边的空药罐盖好。`;
    send(200, { id: `local-fake-${calls.length}`, choices: [{ message: { role: 'assistant', content: JSON.stringify({ reply: '本地假供应商的一场分镜，仅用于真实接线验收。', document, issues: [] }) }, finish_reason: 'stop' }], usage: { prompt_tokens: 123, completion_tokens: 234 }, base_resp: { status_code: 0, status_msg: 'success' } });
  });
  for (const label of ['api', 'worker']) { const fd = openSync(path.join(config.output, `${label}.log`), 'a'), child = spawn(path.join(config.output, `bin/${label}.exe`), [], { env, cwd: path.join(fullRoot, 'backend'), stdio: ['ignore', fd, fd], windowsHide: true }); children.push(child); child.once('exit', code => { if (!stopping) process.stderr.write(`${label} exited ${code}; inspect owned logs\n`); }); }
  const types = { '.html': 'text/html; charset=utf-8', '.js': 'text/javascript; charset=utf-8', '.css': 'text/css', '.svg': 'image/svg+xml', '.jpg': 'image/jpeg', '.png': 'image/png', '.woff2': 'font/woff2' };
  await serve(config.webPort, (req, res) => {
    if (/^\/(api\/v1|health)(\/|$)/.test(req.url ?? '')) { const proxy = httpRequest({ host: '127.0.0.1', port: config.apiPort, path: req.url, method: req.method, headers: req.headers }, reply => { res.writeHead(reply.statusCode ?? 502, reply.headers); reply.pipe(res); }); proxy.on('error', () => { res.writeHead(502); res.end('Owned API unavailable'); }); req.pipe(proxy); return; }
    const url = new URL(req.url ?? '/', config.base); let file = path.resolve(config.output, 'web', '.' + decodeURIComponent(url.pathname)); const webRoot = path.resolve(config.output, 'web');
    if (file !== webRoot && !file.startsWith(webRoot + path.sep)) { res.writeHead(403); res.end(); return; }
    if (!existsSync(file) || statSync(file).isDirectory()) file = path.join(webRoot, 'index.html');
    res.writeHead(200, { 'content-type': types[path.extname(file)] ?? 'application/octet-stream', 'cache-control': 'no-store' }); res.end(readFileSync(file));
  });
  writeFileSync(path.join(config.output, 'services.json'), JSON.stringify({ ...manifest, orchestrator: process.pid, pids: children.map(child => child.pid), binaries: Object.fromEntries(['api', 'worker'].map(name => [name, createHash('sha256').update(readFileSync(path.join(config.output, `bin/${name}.exe`))).digest('hex')])) }, null, 2));
  process.stdout.write(`Owned static App ${config.base}; API ${config.apiPort}; fake ${config.providerPort}; database ${config.database}; namespace ${config.namespace}\n`);
  setInterval(() => {}, 60000);
}
if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) main().catch(error => { process.stderr.write(`${error.message}\n`); process.exitCode = 1; });
