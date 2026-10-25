import { spawnSync } from 'node:child_process';
import { randomBytes, createHash, X509Certificate, createPrivateKey, createPublicKey } from 'node:crypto';
import { mkdirSync, existsSync, readFileSync, writeFileSync, copyFileSync, readdirSync, lstatSync } from 'node:fs';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';
import { createServer } from 'node:net';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
export const pythonTestConfig = Object.freeze({ root, directory: path.join(root, '.local/sandbox-python-control-20261021'),
  network: 'orafo-python-chain-20261021', container: 'orafo-python-chain-pg-20261021', database: 'orafo_python_chain',
  apiContainer: 'orafo-python-chain-api-20261021', workerContainer: 'orafo-python-chain-worker-20261021',
  owner: 'orafo.python-chain', ownerId: '20261021', databasePort: 55444, apiPort: 8798, webPort: 5193,
  namespace: 'orafo-sandbox-python-20261021', postgresImage: 'postgres@sha256:d3e1620b530c944afa6e887d22eb899824da68e19c52024bf98f5220c88a65b2',
  runtimeImage: 'golang@sha256:f96cc555eb8db430159a3aa6797cd5bae561945b7b0fe7d0e284c63a3b291609' });
const c = pythonTestConfig, privateFile = path.join(c.directory, 'private.json');
function checked(args, timeout = 60000) {
  const r = spawnSync('docker', args, { encoding: 'utf8', windowsHide: true, timeout });
  if (r.status !== 0) throw new Error(`Docker ${args[0]} failed; credentials excluded from diagnostics`);
  return r.stdout.trim();
}
function protect(file) {
  if (process.platform !== 'win32') return;
  const r = spawnSync('icacls', [file, '/inheritance:r', '/grant:r', `${process.env.USERDOMAIN}\\${process.env.USERNAME}:(F)`, 'SYSTEM:(F)'], { windowsHide: true });
  if (r.status !== 0) throw new Error('Could not restrict private test configuration');
}
function inspect(name, kind = 'container') {
  const r = spawnSync('docker', [kind, 'inspect', name], { encoding: 'utf8', windowsHide: true });
  if (r.status !== 0) return null;
  const data = JSON.parse(r.stdout)[0];
  if ((data.Config?.Labels ?? data.Labels)?.[c.owner] !== c.ownerId) throw new Error('Existing test resource has a different owner; preserved');
  return data;
}
async function free(port) { await new Promise((resolve, reject) => { const s = createServer(); s.once('error', () => reject(new Error(`Port ${port} is occupied; preserved`))); s.listen(port, '127.0.0.1', () => s.close(resolve)); }); }
const sha = bytes => createHash('sha256').update(bytes).digest('hex');
const inputPaths = (options = {}) => ({
  tlsDirectory: path.resolve(options.tlsDirectory ?? process.env.ORAFO_PYTHON_TEST_AUTH_DIR ?? path.join(root, '.local/sandbox-python-20261021')),
  binaryDirectory: path.resolve(options.binaryDirectory ?? process.env.ORAFO_PYTHON_TEST_BIN_DIR ?? path.join(c.directory, 'bin')),
  migrationsDirectory: path.resolve(options.migrationsDirectory ?? path.join(c.directory, 'migrations')),
  frozenBackend: options.frozenBackend ?? process.env.ORAFO_PYTHON_TEST_FROZEN_BACKEND,
});
function regular(file) { if (!lstatSync(file).isFile() || lstatSync(file).isSymbolicLink()) throw new Error('Test input must be a regular file'); return readFileSync(file); }
function sourceManifest(directory) {
  const files = {};
  function walk(relative = '') {
    for (const entry of readdirSync(path.join(directory, relative), { withFileTypes: true }).sort((a,b) => a.name.localeCompare(b.name, 'en'))) {
      if (entry.name.startsWith('.env') || /\.(key|pem|p12|pfx)$/i.test(entry.name)) throw new Error('Frozen backend contains private configuration; use a clean source snapshot');
      if (['.git', '.local', 'node_modules', '.cache'].includes(entry.name) || !relative && ['data', 'bin'].includes(entry.name)) continue;
      const name = path.join(relative, entry.name), file = path.join(directory, name);
      if (entry.isSymbolicLink()) throw new Error('Frozen backend may not contain symlinks');
      if (entry.isDirectory()) walk(name); else if (entry.isFile()) files[name.replaceAll('\\', '/')] = sha(regular(file));
    }
  }
  walk();
  if (!files['go.mod'] || !files['cmd/api/main.go'] || !files['cmd/worker/main.go'] || !files['migrations/095_sandbox_python.sql']) throw new Error('Frozen backend is missing the Python implementation');
  return files;
}
function migrationManifest(directory) {
  const files = {};
  for (const name of readdirSync(directory).filter(name => name.endsWith('.sql')).sort()) files[name] = sha(regular(path.join(directory, name)));
  if (!files['095_sandbox_python.sql']) throw new Error('Frozen Python migration 095 is missing');
  return files;
}
/** File-only admission: no directory creation, database write, service stop or Docker mutation. */
export function preflightPythonServices(options = {}) {
  const paths = inputPaths(options);
  const secret = JSON.parse(regular(privateFile));
  if (typeof secret.password !== 'string' || !/^[0-9a-f]{48}$/.test(secret.password)) throw new Error('Dedicated database configuration unavailable');
  const tls = JSON.parse(regular(path.join(paths.tlsDirectory, 'client-linux-private.json')));
  const tlsKeys = ['URL', 'TOKEN', 'PROFILE_DIGEST', 'CA_FILE', 'CERT_FILE', 'KEY_FILE'].map(key => `ORAFO_PYTHON_SANDBOX_${key}`);
  if (Object.keys(tls).length !== tlsKeys.length || tlsKeys.some(key => typeof tls[key] !== 'string') || Object.keys(tls).some(key => !tlsKeys.includes(key))) throw new Error('Unexpected private sandbox environment key');
  for (const suffix of ['CA_FILE', 'CERT_FILE', 'KEY_FILE']) if (!/^\/python-auth\/[a-zA-Z0-9._-]+$/.test(tls[`ORAFO_PYTHON_SANDBOX_${suffix}`])) throw new Error('Sandbox certificate mount mismatch');
  if (tls.ORAFO_PYTHON_SANDBOX_URL !== 'https://orafo-sandbox-python-20261021:8812' || !/^[a-f0-9]{64}$/.test(tls.ORAFO_PYTHON_SANDBOX_PROFILE_DIGEST) || !tls.ORAFO_PYTHON_SANDBOX_TOKEN) throw new Error('Dedicated mTLS profile mismatch');
  const certFile = suffix => path.join(paths.tlsDirectory, path.posix.basename(tls[`ORAFO_PYTHON_SANDBOX_${suffix}`]));
  const ca = new X509Certificate(regular(certFile('CA_FILE'))), cert = new X509Certificate(regular(certFile('CERT_FILE'))), key = createPrivateKey(regular(certFile('KEY_FILE')));
  const now = Date.now();
  if (!ca.ca || !cert.verify(ca.publicKey) || now < Date.parse(cert.validFrom) || now > Date.parse(cert.validTo) || now < Date.parse(ca.validFrom) || now > Date.parse(ca.validTo) || !cert.publicKey.export({type:'spki',format:'der'}).equals(createPublicKey(key).export({type:'spki',format:'der'}))) throw new Error('Dedicated client TLS identity cannot be verified');
  const binaries = ['api','worker'].map(name => ({ name, sha256: sha(regular(path.join(paths.binaryDirectory, name))) }));
  const buildReceipt = path.join(paths.binaryDirectory, 'build-receipt.json');
  if (existsSync(buildReceipt)) {
    const build = JSON.parse(regular(buildReceipt));
    if (build.image !== c.runtimeImage || binaries.some(row => build.binaries?.[row.name] !== row.sha256)) throw new Error('Frozen Linux binary integrity mismatch');
    if (paths.frozenBackend && JSON.stringify(sourceManifest(path.resolve(paths.frozenBackend))) !== JSON.stringify(build.sources)) throw new Error('Frozen backend changed since build');
  } else {
    // Compatibility for this already verified stack; new version directories must use --build-services.
    const prior = JSON.parse(regular(path.join(c.directory, 'services.json')));
    if (paths.binaryDirectory !== path.join(c.directory, 'bin') || binaries.some(row => !prior.containers?.some(service => service.name === (row.name === 'api' ? c.apiContainer : c.workerContainer) && service.binarySHA256 === row.sha256))) throw new Error('Build receipt missing; build into a new version directory first');
  }
  let migrationFiles;
  const existingManifest = path.join(c.directory, 'migration-sha.json');
  if (existsSync(existingManifest)) {
    migrationFiles = JSON.parse(regular(existingManifest));
    if (readdirSync(paths.migrationsDirectory).length !== Object.keys(migrationFiles).length || Object.entries(migrationFiles).some(([name,digest]) => path.basename(name) !== name || sha(regular(path.join(paths.migrationsDirectory,name))) !== digest)) throw new Error('Frozen migration input changed');
    if (paths.frozenBackend && JSON.stringify(migrationManifest(path.join(path.resolve(paths.frozenBackend),'migrations'))) !== JSON.stringify(migrationFiles)) throw new Error('Selected backend does not match existing frozen migrations; preserve this environment');
  } else {
    if (!paths.frozenBackend) throw new Error('Set ORAFO_PYTHON_TEST_FROZEN_BACKEND to an explicitly frozen clean backend and build services first');
    migrationFiles = migrationManifest(path.join(path.resolve(paths.frozenBackend),'migrations'));
  }
  return { paths, secret, tls, binaries, migrationFiles };
}
/** Build trusted platform services only. Guest code still executes exclusively in runsc. */
export function buildPythonServices() {
  const paths = inputPaths();
  if (!paths.frozenBackend) throw new Error('Set ORAFO_PYTHON_TEST_FROZEN_BACKEND to a clean frozen backend source directory');
  const source = path.resolve(paths.frozenBackend), before = sourceManifest(source);
  const output = process.env.ORAFO_PYTHON_TEST_BIN_DIR ? paths.binaryDirectory : path.join(c.directory, 'builds', String(Date.now()));
  if (output === path.join(c.directory, 'bin') || existsSync(output)) throw new Error('Build output must be a new version directory; existing binaries are preserved');
  mkdirSync(output, { recursive: true });
  checked(['run','--rm','--label',`${c.owner}=${c.ownerId}`,'--label','orafo.role=build-only','--mount',`type=bind,src=${source},dst=/source,readonly`,'--mount',`type=bind,src=${output},dst=/out`,'-w','/source','-e','CGO_ENABLED=0',c.runtimeImage,'go','build','-mod=readonly','-trimpath','-o','/out/','./cmd/api','./cmd/worker'], 600000);
  if (JSON.stringify(before) !== JSON.stringify(sourceManifest(source))) throw new Error('Source changed during build; binaries were not admitted');
  const binaries = Object.fromEntries(['api','worker'].map(name => [name,sha(regular(path.join(output,name)))]));
  writeFileSync(path.join(output,'build-receipt.json'),JSON.stringify({at:new Date().toISOString(),image:c.runtimeImage,source,sources:before,binaries},null,2));
  console.log(JSON.stringify({status:'built_not_started',binaryDirectory:output,sourceSHA256:sha(JSON.stringify(before)),binaries}));
  return output;
}
export async function preparePythonTest() {
  mkdirSync(c.directory, { recursive: true });
  if (!existsSync(privateFile)) { writeFileSync(privateFile, JSON.stringify({ password: randomBytes(24).toString('hex'), name: '离线脚本链路验收', loginPassword: randomBytes(20).toString('hex') }), { mode: 0o600, flag: 'wx' }); protect(privateFile); }
  const secret = JSON.parse(readFileSync(privateFile, 'utf8'));
  if (!inspect(c.network, 'network')) checked(['network', 'create', '--label', `${c.owner}=${c.ownerId}`, c.network]);
  if (!inspect(c.container)) {
    await free(c.databasePort);
    const pgEnv = path.join(c.directory, 'postgres.env');
    writeFileSync(pgEnv, `POSTGRES_USER=python_test\nPOSTGRES_PASSWORD=${secret.password}\nPOSTGRES_DB=${c.database}\n`, { mode: 0o600 }); protect(pgEnv);
    checked(['run', '-d', '--name', c.container, '--label', `${c.owner}=${c.ownerId}`, '--network', c.network, '-p', `127.0.0.1:${c.databasePort}:5432`, '--tmpfs', '/var/lib/postgresql:rw', '--env-file', pgEnv, c.postgresImage]);
  }
  let ready = false;
  for (let i = 0; i < 60; i++) { const r = spawnSync('docker', ['exec', c.container, 'pg_isready', '-U', 'python_test', '-d', c.database], { windowsHide: true }); if (r.status === 0) { ready = true; break; } await new Promise(resolve => setTimeout(resolve, 250)); }
  if (!ready) throw new Error('Independent database not ready');
  const args = ['exec', 'orafo-v1-temporal-1', 'temporal', 'operator', 'namespace'];
  const n = spawnSync('docker', [...args, 'describe', c.namespace, '--address', '127.0.0.1:7233'], { windowsHide: true });
  if (n.status !== 0) checked([...args, 'create', c.namespace, '--address', '127.0.0.1:7233']);
  writeFileSync(path.join(c.directory, 'manifest.json'), JSON.stringify({ ...c, preparedAt: new Date().toISOString(), paidProvidersEnabled: false, mainServicesChanged: false, tls: 'dedicated CA + client identity, verification required' }, null, 2));
  return c;
}
export async function launchPythonTest(options = {}) {
  await preparePythonTest();
  const { paths, secret, tls, migrationFiles } = preflightPythonServices(options);
  const migrations = paths.migrationsDirectory; mkdirSync(migrations, { recursive: true });
  // Freeze the migration input separately; concurrent project development cannot alter this running stack.
  if (!existsSync(path.join(c.directory, 'migration-sha.json'))) {
    const frozenSource = path.join(path.resolve(paths.frozenBackend), 'migrations');
    for (const name of Object.keys(migrationFiles)) copyFileSync(path.join(frozenSource, name), path.join(migrations, name));
    writeFileSync(path.join(c.directory, 'migration-sha.json'), JSON.stringify(migrationFiles, null, 2));
  }
  const frozenMigrations = JSON.parse(readFileSync(path.join(c.directory, 'migration-sha.json'), 'utf8'));
  if (readdirSync(migrations).length !== Object.keys(frozenMigrations).length || Object.entries(frozenMigrations).some(([name, digest]) => createHash('sha256').update(readFileSync(path.join(migrations, name))).digest('hex') !== digest)) throw new Error('Frozen migration input changed');
  mkdirSync(path.join(c.directory, 'assets'), { recursive: true });
  mkdirSync(path.join(c.directory, 'bin'), { recursive: true }); // Public read-only operation probe, not platform binaries.
  const env = { DATABASE_URL: `postgres://python_test:${secret.password}@${c.container}:5432/${c.database}?sslmode=disable&pool_max_conns=8`,
    ORAFO_PROFILE: 'test', ORAFO_DEV_MEMBERSHIP_USER: '', ORAFO_DEV_CAP_IMAGES: '0', ORAFO_API_ADDR: '0.0.0.0:8798', ORAFO_DATA_DIR: '/owned/assets', ORAFO_MIGRATIONS_DIR: '/owned/migrations',
    TEMPORAL_ADDRESS: 'host.docker.internal:7240', TEMPORAL_NAMESPACE: c.namespace,
    ORAFO_ALLOWED_ORIGINS: `http://sandbox-python.localhost:${c.webPort},http://localhost:${c.webPort},http://127.0.0.1:${c.webPort}`, ...tls };
  const envPath = path.join(c.directory, 'services.env'); writeFileSync(envPath, Object.entries(env).map(([key, value]) => { if (String(value).includes('\n')) throw new Error('Invalid private env'); return `${key}=${value}`; }).join('\n'), { mode: 0o600 }); protect(envPath);
  const containers = [];
  for (const [name, executable] of [[c.apiContainer, 'api'], [c.workerContainer, 'worker']]) {
    if (inspect(name)) throw new Error('Owned running service already exists; no replacement performed');
    if (executable === 'api') await free(c.apiPort);
    const binary = path.join(paths.binaryDirectory, executable);
    const args = ['run', '-d', '--name', name, '--label', `${c.owner}=${c.ownerId}`, '--network', c.network, '--read-only', '--tmpfs', '/tmp:rw,nosuid,nodev', '--env-file', envPath,
      '--mount', `type=bind,src=${c.directory},dst=/owned,readonly`, '--mount', `type=bind,src=${path.join(c.directory, 'assets')},dst=/owned/assets`, '--mount', `type=bind,src=${paths.binaryDirectory},dst=/service-bin,readonly`, '--mount', `type=bind,src=${paths.tlsDirectory},dst=/python-auth,readonly`, '--cap-drop', 'ALL', '--security-opt', 'no-new-privileges'];
    if (executable === 'api') args.push('-p', `127.0.0.1:${c.apiPort}:8798`);
    args.push(c.runtimeImage, `/service-bin/${executable}`);
    const id = checked(args); containers.push({ name, id, binarySHA256: createHash('sha256').update(readFileSync(binary)).digest('hex') });
  }
  writeFileSync(path.join(c.directory, 'services.json'), JSON.stringify({ owner: c.owner, containers, startedAt: new Date().toISOString(), namespace: c.namespace }, null, 2));
  console.log(`Independent Python chain API ${c.apiPort}; no paid providers, TLS verification enabled`);
}
export async function restartPythonServices(options = {}) {
  // Validate replacement inputs first. A missing/changed file must leave both
  // currently running exact identities untouched.
  preflightPythonServices(options);
  checked(['image', 'inspect', c.runtimeImage, '--format', '{{.Id}}']);
  const prior = JSON.parse(readFileSync(path.join(c.directory, 'services.json'), 'utf8'));
  if (prior.owner !== c.owner || prior.containers.length !== 2) throw new Error('Service receipt ownership mismatch');
  for (const row of prior.containers) {
    if (![c.apiContainer, c.workerContainer].includes(row.name) || inspect(row.name)?.Id !== row.id) throw new Error('Service identity changed; preserved');
  }
  const active = checked(['exec', c.container, 'psql', '-U', 'python_test', '-d', c.database, '-At', '-c', "SELECT count(*) FROM runtime_runs WHERE state NOT IN ('succeeded','failed','cancelled','interrupted')"]);
  if (active !== '0') throw new Error('Independent runs remain active; services preserved');
  writeFileSync(path.join(c.directory, `services-before-restart-${Date.now()}.json`), JSON.stringify(prior, null, 2));
  for (const row of [...prior.containers].reverse()) { checked(['stop', '--time', '15', row.id]); checked(['rm', row.id]); }
  await launchPythonTest(options);
}
if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  try { if (process.argv.includes('--prepare-only')) await preparePythonTest(); else if (process.argv.includes('--build-services')) buildPythonServices(); else if (process.argv.includes('--preflight-only')) { preflightPythonServices(); console.log('Input preflight passed; no services changed'); } else if (process.argv.includes('--restart-services')) await restartPythonServices(); else await launchPythonTest(); }
  catch (error) { console.error(error.message); process.exitCode = 1; }
}
