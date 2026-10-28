import { createHash, randomBytes } from 'node:crypto';
import { execFileSync, spawn } from 'node:child_process';
import { constants, existsSync, mkdirSync, openSync, closeSync, readFileSync, readdirSync, writeFileSync, lstatSync, realpathSync, fstatSync, ftruncateSync, fsyncSync } from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath, pathToFileURL } from 'node:url';

const root = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const baseDirectory = path.join(root, '.local', 'auth-synthetic');
const owner = 'orafo-contact-auth-synthetic-v1';
const idPattern = /^[a-f0-9]{64}$/;
const runPattern = /^[a-f0-9]{24}$/;
const database = 'orafo_auth_synthetic';
let pinnedDocker;

function localDockerEndpoint(endpoint) {
  return typeof endpoint === 'string' && (/^npipe:\/{4}\.\/pipe\/[a-z0-9._-]+$/i.test(endpoint) || /^unix:\/\/\/[^?\r\n#\x00]+$/.test(endpoint));
}
export function assertDockerAuthority(expected, actual) {
  for (const value of [expected, actual]) {
    if (!value || value.version !== 1 || typeof value.context !== 'string' || !value.context || value.context.length > 255 || /[\r\n\x00]/.test(value.context) || !localDockerEndpoint(value.endpoint) || typeof value.engineID !== 'string' || !/^[a-z0-9][a-z0-9:._-]{5,255}$/i.test(value.engineID)) throw Error('A recorded local Docker context and engine identity are required; private controls were preserved');
  }
  if (expected.context !== actual.context || expected.endpoint !== actual.endpoint || expected.engineID !== actual.engineID) throw Error('Docker context or engine changed; return to the recorded local engine before cleanup. Private controls were preserved');
}
export function captureDockerAuthority(run = command) {
  const context = run('docker', ['context', 'show']);
  const endpoint = JSON.parse(run('docker', ['context', 'inspect', context, '--format', '{{json .Endpoints.docker.Host}}']));
  if (!localDockerEndpoint(endpoint)) throw Error('A local Docker engine is required; remote endpoints are refused');
  const engineID = run('docker', ['--context', context, 'info', '--format', '{{.ID}}']);
  const authority = { version: 1, context, endpoint, engineID };
  assertDockerAuthority(authority, authority);
  return Object.freeze(authority);
}
export function pinCleanupDocker(metadata, read = captureDockerAuthority) {
  const actual = read();
  assertDockerAuthority(metadata.docker, actual);
  pinnedDocker = Object.freeze({ ...metadata.docker });
}
export function pinnedDockerArguments(args) {
  if (!pinnedDocker) throw Error('Docker authority has not been verified');
  return ['--context', pinnedDocker.context, ...args];
}

/** Deliberately exclude credentials, provider configuration, proxies and Go overlays. */
export function isolatedEnvironment(parent = process.env, additions = {}) {
  const allowed = ['PATH', 'Path', 'HOME', 'USERPROFILE', 'SystemRoot', 'SYSTEMROOT', 'WINDIR', 'COMSPEC', 'PATHEXT', 'TEMP', 'TMP', 'APPDATA', 'LOCALAPPDATA', 'USERDOMAIN', 'USERNAME', 'ProgramFiles'];
  return Object.assign(Object.fromEntries(allowed.filter(key => typeof parent[key] === 'string').map(key => [key, parent[key]])), additions);
}

export function validateArguments(argv) {
  const result = { serve: false, apiPort: '', uiOrigin: 'http://contact-auth.localhost:5351', cleanup: '' };
  for (const argument of argv) {
    if (argument === '--serve') result.serve = true;
    else if (argument.startsWith('--api-port=')) {
      const value = argument.slice(11);
      if (!/^\d{1,5}$/.test(value) || +value < 1 || +value > 65535) throw Error('API port must be an explicit port from1to65535');
      result.apiPort = value;
    } else if (argument === '--ui-origin=http://contact-auth.localhost:5351') result.uiOrigin = argument.slice(12);
    else if (argument.startsWith('--cleanup=')) result.cleanup = argument.slice(10);
    else throw Error('Supported arguments: --serve --api-port=8849 --ui-origin=http://contact-auth.localhost:5351 --cleanup=<owned-run-directory>');
  }
  if (result.cleanup && (result.serve || result.apiPort)) throw Error('Cleanup cannot be combined with starting a run');
  if (result.apiPort && !result.serve) throw Error('API publication is available only in explicit --serve mode');
  return result;
}

export function assertOwnedContainer(container, expected) {
  if (!idPattern.test(expected.containerId) || container?.Id !== expected.containerId || container?.Name !== '/' + expected.containerName || container?.Config?.Labels?.['orafo.owner'] !== owner || container.Config.Labels['orafo.synthetic-run'] !== expected.runId) throw Error('Container ownership changed; no removal performed');
  if (container.HostConfig?.NetworkMode !== expected.networkName || Object.keys(container.NetworkSettings?.Networks ?? {}).some(name => name !== expected.networkName)) throw Error('Container network authority changed; no removal performed');
}

export function assertOwnedNetwork(network, expected) {
  const internal = expected.internalNetwork ?? true;
  if (!idPattern.test(expected.networkId) || network?.Id !== expected.networkId || network.Name !== expected.networkName || network.Internal !== internal || network.Labels?.['orafo.owner'] !== owner || network.Labels['orafo.synthetic-run'] !== expected.runId) throw Error('Network ownership changed; no removal performed');
  if (Object.keys(network.Containers ?? {}).some(id => id !== expected.containerId)) throw Error('Network has another participant; no removal performed');
}

function command(executable, args, options = {}) {
  return execFileSync(executable, args, { cwd: root, env: isolatedEnvironment(), encoding: 'utf8', windowsHide: true, timeout: 60_000, maxBuffer: 2 << 20, ...options }).trim();
}
function docker(args, options) {
  try { return command('docker', pinnedDockerArguments(args), options); }
  catch { throw Error(`Synthetic Docker operation failed (${args[0]}); no external provider was used`); }
}
function inspect(kind, id) {
  try { return JSON.parse(command('docker', pinnedDockerArguments([kind, 'inspect', id])))[0]; }
  catch (error) { if (error?.status === 1 && /no such (?:object|container|network)/i.test(String(error.stderr))) return null; throw Error('Cannot freshly inspect owned resource for cleanup'); }
}
function protect(target) {
  if (process.platform !== 'win32') return;
  const identity = command('whoami', ['/user', '/fo', 'csv', '/nh']);
  const sid = identity.match(/S-1-5-\d+(?:-\d+)+/)?.[0];
  if (!sid) throw Error('Cannot identify current Windows owner for private fixture ACL');
  command('icacls', [target, '/inheritance:r', '/grant:r', `*${sid}:(F)`, '*S-1-5-18:(F)']);
}
function preparePrivateFile(target) { const fd = openSync(target, 'wx', 0o600); closeSync(fd); protect(target); }
function sha(bytes) { return createHash('sha256').update(bytes).digest('hex'); }
function backendDigest() {
  const hash = createHash('sha256');
  function walk(directory, relative = '') {
    for (const entry of readdirSync(directory, { withFileTypes: true }).sort((a, b) => a.name.localeCompare(b.name, 'en'))) {
      if (['.git', '.local', '.data', '.bin', 'node_modules'].includes(entry.name)) continue;
      const name = path.join(relative, entry.name), full = path.join(directory, entry.name);
      if (entry.isSymbolicLink()) throw Error('Backend source must not contain symbolic links');
      if (entry.isDirectory()) walk(full, name);
      else if (/\.(?:go|sql)$/.test(entry.name) || ['go.mod', 'go.sum'].includes(entry.name)) hash.update(name.replaceAll('\\', '/') + '\0').update(readFileSync(full));
    }
  }
  walk(path.join(root, 'backend'));
  return hash.digest('hex');
}
function goExecutable() {
  const version = readFileSync(path.join(root, 'backend', 'go.mod'), 'utf8').match(/^go (\S+)$/m)?.[1];
  const known = path.join(os.homedir(), 'go', 'pkg', 'mod', `golang.org/toolchain@v0.0.1-go${version}.windows-amd64`, 'bin', 'go.exe');
  const candidates = [process.env.ORAFO_GO_EXECUTABLE, process.platform === 'win32' && existsSync(known) ? known : '', 'go'].filter(Boolean);
  for (const candidate of candidates) { try { command(candidate, ['version']); return candidate; } catch { /* Try only known runtime locations. */ } }
  throw Error('Go matching backend/go.mod is required; set ORAFO_GO_EXECUTABLE to its executable');
}
function saveMetadata(directory, metadata) { writeFileSync(path.join(directory, 'owned-resources.json'), JSON.stringify(metadata, null, 2) + '\n'); }
const samePath = (a, b) => process.platform === 'win32' ? a.toLowerCase() === b.toLowerCase() : a === b;
const sameFile = (a, b) => a.dev === b.dev && a.ino === b.ino;
export function assertOwnedDirectory(input, base = baseDirectory) {
  const directory = path.resolve(input), relative = path.relative(base, directory);
  if (!runPattern.test(path.basename(directory)) || relative !== path.basename(directory)) throw Error('Cleanup directory is outside this workspace synthetic-run root');
  const baseInfo = lstatSync(base, { bigint: true }), directoryInfo = lstatSync(directory, { bigint: true });
  if (!baseInfo.isDirectory() || baseInfo.isSymbolicLink() || !directoryInfo.isDirectory() || directoryInfo.isSymbolicLink() || !samePath(realpathSync(base), path.resolve(base)) || !samePath(realpathSync(directory), directory)) throw Error('Synthetic cleanup directory is linked or redirected; no private file was changed');
  return { directory, base: path.resolve(base), baseInfo, directoryInfo };
}
function ownedDirectory(input) { return assertOwnedDirectory(input).directory; }
function checkDirectoryIdentity(view) {
  const current = assertOwnedDirectory(view.directory, view.base);
  if (!sameFile(view.baseInfo, current.baseInfo) || !sameFile(view.directoryInfo, current.directoryInfo)) throw Error('Synthetic cleanup directory was replaced; no private file was changed');
}
export function openOwnedFile(view, filename, write = false) {
  if (!['private.json', 'owned-resources.json'].includes(filename)) throw Error('Unsupported owned file');
  checkDirectoryIdentity(view);
  const target = path.join(view.directory, filename);
  const info = lstatSync(target, { bigint: true });
  if (!info.isFile() || info.isSymbolicLink() || info.nlink !== 1n || !samePath(realpathSync(target), target)) throw Error('Synthetic private file is linked or redirected; no file was changed');
  const fd = openSync(target, (write ? constants.O_RDWR : constants.O_RDONLY) | (constants.O_NOFOLLOW ?? 0));
  try {
    const opened = fstatSync(fd, { bigint: true });
    if (!opened.isFile() || opened.nlink !== 1n || !sameFile(info, opened)) throw Error('Synthetic private file was replaced; no file was changed');
    checkDirectoryIdentity(view);
    return fd;
  } catch (error) { closeSync(fd); throw error; }
}
function readOwnedMetadata(directory) {
  const view = assertOwnedDirectory(directory), fd = openOwnedFile(view, 'owned-resources.json');
  try { return JSON.parse(readFileSync(fd, 'utf8')); }
  finally { closeSync(fd); }
}
export function cleanup(directory, metadata) {
  const view = assertOwnedDirectory(directory);
  if (!runPattern.test(metadata.runId) || path.basename(directory) !== metadata.runId) throw Error('Synthetic resource record does not match its directory');
  const privateFile = path.join(directory, 'private.json');
  const privateFD = existsSync(privateFile) ? openOwnedFile(view, 'private.json', true) : null;
  try {
  pinCleanupDocker(metadata);
  if (metadata.containerId) {
    const container = inspect('container', metadata.containerId);
    if (container) { assertOwnedContainer(container, metadata); docker(['rm', '--force', metadata.containerId]); }
  }
  if (metadata.networkId) {
    const network = inspect('network', metadata.networkId);
    if (network) { assertOwnedNetwork(network, metadata); docker(['network', 'rm', metadata.networkId]); }
  }
  checkDirectoryIdentity(view);
  if (privateFD !== null) { ftruncateSync(privateFD, 0); fsyncSync(privateFD); }
  } finally { if (privateFD !== null) closeSync(privateFD); }
}

async function main() {
  const options = validateArguments(process.argv.slice(2));
  if (options.cleanup) {
    const directory = ownedDirectory(options.cleanup), metadata = readOwnedMetadata(directory);
    cleanup(directory, metadata); console.log(JSON.stringify({ status: 'cleaned', runId: metadata.runId })); return;
  }
  pinnedDocker = captureDockerAuthority();
  const image = JSON.parse(docker(['image', 'inspect', 'postgres:18.6-alpine']))[0];
  if (image.Os !== 'linux' || !['amd64', 'arm64'].includes(image.Architecture) || !/^sha256:[a-f0-9]{64}$/.test(image.Id)) throw Error('Cached official PostgreSQL18.6 Linux image is required');
  const runId = randomBytes(12).toString('hex'), directory = path.join(baseDirectory, runId);
  mkdirSync(directory, { recursive: true, mode: 0o700 }); protect(directory);
  preparePrivateFile(path.join(directory, 'private.json'));
  const binary = path.join(directory, 'contact-auth-synthetic-linux');
  const go = goExecutable(), before = backendDigest();
  command(go, ['build', '-p', '2', '-trimpath', '-mod=readonly', '-buildvcs=false', '-o', binary, './cmd/contact-auth-synthetic'], { cwd: path.join(root, 'backend'), env: isolatedEnvironment(process.env, { GOOS: 'linux', GOARCH: image.Architecture, CGO_ENABLED: '0', GOTOOLCHAIN: 'local', GOENV: 'off', GOWORK: 'off' }), timeout: 600_000 });
  if (before !== backendDigest()) throw Error('Backend source changed while compiling; no runtime was started');
  const source = { commit: command('git', ['rev-parse', 'HEAD']), backendDigest: before, binarySHA256: sha(readFileSync(binary)), goVersion: command(go, ['version']), postgresImageID: image.Id };
  const metadata = { version: 1, runId, docker: pinnedDocker, internalNetwork: !options.serve, networkName: `orafo-auth-synthetic-${runId}`, networkId: '', containerName: `orafo-auth-synthetic-${runId}-pg`, containerId: '' };
  let child;
  let report;
  let primaryFailure;
  try {
    metadata.networkId = docker(['network', 'create', ...(metadata.internalNetwork ? ['--internal'] : []), '--label', `orafo.owner=${owner}`, '--label', `orafo.synthetic-run=${runId}`, metadata.networkName]); saveMetadata(directory, metadata);
    const password = randomBytes(24).toString('hex');
    metadata.containerId = docker(['create', '--name', metadata.containerName, '--label', `orafo.owner=${owner}`, '--label', `orafo.synthetic-run=${runId}`, '--network', metadata.networkName, ...(options.serve ? ['--publish', `127.0.0.1:${options.apiPort}:8849`] : []), '--mount', `type=bind,source=${path.join(root, 'backend', 'migrations')},target=/migrations,readonly`, '--mount', `type=bind,source=${directory},target=/synthetic`, '--tmpfs', '/var/lib/postgresql:rw,size=512m', '--tmpfs', '/tmp:rw,size=256m', '--env', 'POSTGRES_USER', '--env', 'POSTGRES_PASSWORD', '--env', 'POSTGRES_DB', '--env', 'PGDATA', image.Id], { env: isolatedEnvironment(process.env, { POSTGRES_USER: database, POSTGRES_PASSWORD: password, POSTGRES_DB: database, PGDATA: '/var/lib/postgresql/synthetic' }) }); saveMetadata(directory, metadata);
    docker(['start', metadata.containerId]);
    let ready = false;
    for (let i = 0; i < 100; i++) {
      try { docker(['exec', metadata.containerId, 'pg_isready', '-U', database, '-d', database]); ready = true; break; } catch { await new Promise(resolve => setTimeout(resolve, 200)); }
    }
    if (!ready) throw Error('Owned PostgreSQL did not become ready');
    const container = JSON.parse(docker(['container', 'inspect', metadata.containerId]))[0], network = JSON.parse(docker(['network', 'inspect', metadata.networkId]))[0];
    assertOwnedContainer(container, metadata); assertOwnedNetwork(network, metadata);
    const mappings = container.NetworkSettings.Ports['8849/tcp'];
    if (options.serve && (!Array.isArray(mappings) || mappings.length !== 1 || mappings[0].HostIp !== '127.0.0.1' || !/^\d+$/.test(mappings[0].HostPort))) throw Error('API publication is not exclusively host-loopback: ' + JSON.stringify({ published: mappings ?? null, requested: container.HostConfig.PortBindings?.['8849/tcp'] ?? null }));
    if (!options.serve && Object.values(container.NetworkSettings.Ports).some(value => Array.isArray(value) && value.length)) throw Error('Default verification must not publish any port');
    const apiURL = options.serve ? `http://127.0.0.1:${mappings[0].HostPort}` : 'http://127.0.0.1:8849';
    const gateway = network.IPAM.Config[0]?.Gateway;
    docker(['exec', metadata.containerId, 'psql', '-U', database, '-d', database, '-v', 'ON_ERROR_STOP=1', '-c', `CREATE TABLE public.orafo_auth_synthetic_owner(run_id text PRIMARY KEY); INSERT INTO public.orafo_auth_synthetic_owner VALUES('${runId}');`]);
    // Keep the executable in the owned writable layer: docker cp does not
    // target a live tmpfs mount, and tmpfs may also refuse executable mappings.
    const executable = '/usr/local/bin/contact-auth-synthetic';
    docker(['cp', binary, `${metadata.containerId}:${executable}`]);
    docker(['exec', metadata.containerId, 'chmod', '700', executable]);
    if (docker(['exec', metadata.containerId, 'sha256sum', executable]).split(/\s/)[0] !== source.binarySHA256) throw Error('Owned runtime binary fingerprint differs');
    child = spawn('docker', pinnedDockerArguments(['exec', '--user', '0', '-e', 'GODEBUG=x509usefallbackroots=1', '-e', `ORAFO_AUTH_SYNTHETIC_RUN_ID=${runId}`, '-e', `ORAFO_AUTH_SYNTHETIC_DATABASE_URL=postgres://${database}:${password}@127.0.0.1:5432/${database}?sslmode=disable`, '-e', `ORAFO_AUTH_SYNTHETIC_PUBLIC_API_URL=${apiURL}`, '-e', `ORAFO_AUTH_SYNTHETIC_GATEWAY=${gateway}`, '-e', `ORAFO_AUTH_SYNTHETIC_UI_ORIGIN=${options.uiOrigin}`, '-e', `ORAFO_AUTH_SYNTHETIC_MODE=${options.serve ? 'serve' : 'check'}`, metadata.containerId, executable]), { env: isolatedEnvironment(), cwd: root, windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'] });
    let stderr = '';
    child.stderr.on('data', bytes => { stderr = (stderr + String(bytes)).slice(-2048); });
    let announced = false;
    child.stdout.on('data', () => {
      if (!options.serve || announced || !existsSync(path.join(directory, 'private.json'))) return;
      try { const value = JSON.parse(readFileSync(path.join(directory, 'private.json'), 'utf8')); if (value.runId !== runId) return; } catch { return; }
      announced = true;
      console.log(JSON.stringify({ status: 'ready', mode: 'serve', privateFile: path.join(directory, 'private.json'), reportFile: path.join(directory, 'report.json'), apiURL }));
    });
    const interrupt = async () => {
      try { const config = JSON.parse(readFileSync(path.join(directory, 'private.json'), 'utf8')); await fetch(config.apiURL + '/__synthetic/stop', { method: 'POST', headers: { 'X-ORAFO-Synthetic-Proof': config.controlProof }, signal: AbortSignal.timeout(2000) }); }
      catch { child.kill(); }
    };
    process.once('SIGINT', interrupt); process.once('SIGTERM', interrupt);
    const exit = await new Promise((resolve, reject) => { child.once('error', () => reject(Error('Cannot start owned verification process'))); child.once('exit', code => resolve(code)); });
    process.removeListener('SIGINT', interrupt); process.removeListener('SIGTERM', interrupt);
    if (existsSync(path.join(directory, 'report.json'))) report = JSON.parse(readFileSync(path.join(directory, 'report.json'), 'utf8'));
    if (exit !== 0 || !report || report.runId !== runId || report.status !== 'passed') throw Error(stderr.match(/synthetic verification failed at ([a-z0-9-]+)/)?.[0] ?? `Owned verification did not produce a passing report (exit${exit})`);
    if (before !== backendDigest()) throw Error('Backend source changed during verification; original report is retained as incomplete');
  } catch (error) { primaryFailure = error; }
  finally {
    if (child && child.exitCode === null) child.kill();
    let cleaned = false;
    try { cleanup(directory, metadata); cleaned = true; } catch (error) { primaryFailure ??= error; }
    report ??= { version: 1, runId, status: 'failed', mode: options.serve ? 'serve' : 'check', checks: [], externalDelivery: false, productionDeployment: false };
    report.source = source; report.ownedRuntimeRemoved = cleaned;
    report.networkIsolation = { internalNetwork: metadata.internalNetwork, hostPublication: options.serve ? '127.0.0.1-only' : 'none', providerTargets: 'container-loopback-only', inheritedProviderEnvironment: 0 };
    if (primaryFailure) { report.status = 'failed'; report.failureStep ??= 'runner-or-cleanup'; }
    writeFileSync(path.join(directory, 'report.json'), JSON.stringify(report, null, 2) + '\n');
  }
  console.log(JSON.stringify({ status: report.status, reportFile: path.join(directory, 'report.json'), checks: report.checks.length, delivery: report.delivery, ownedRuntimeRemoved: report.ownedRuntimeRemoved }));
  if (primaryFailure) throw primaryFailure;
}

if (process.argv[1] && import.meta.url === pathToFileURL(path.resolve(process.argv[1])).href) main().catch(error => { console.error(error.message); process.exitCode = 1; });
