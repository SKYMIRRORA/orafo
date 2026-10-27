import { createHash } from 'node:crypto';
import { spawn, execFile } from 'node:child_process';
import { lstat, mkdtemp, readFile, readdir, rm } from 'node:fs/promises';
import { dirname, extname, join, resolve } from 'node:path';
import { tmpdir } from 'node:os';

export const ROUTE_COMPILE_TIMEOUT_MS = 600_000;
export const ROUTE_PROBE_TIMEOUT_MS = 120_000;

// A conservative local compilation snapshot, including the checked-in resources
// embedded by the router's packages. Test sources and runtime/private directories
// are not inputs to this command. The existing published catalog hashes stay unchanged.
export async function routeProbeSourceFingerprint(backend) {
  const files = ['go.mod', 'go.sum', 'openapi.json'];
  async function walk(relative, include) {
    let entries;
    try { entries = await readdir(join(backend, relative), { withFileTypes: true }); }
    catch (error) { if (error.code === 'ENOENT') return; throw error; }
    for (const entry of entries) {
      if (entry.name.startsWith('.') || ['node_modules', '__pycache__'].includes(entry.name)) continue;
      const path = `${relative}/${entry.name}`;
      if (entry.isDirectory()) await walk(path, include);
      else if (entry.isFile() && !entry.name.endsWith('_test.go') && include(path)) files.push(path);
      else if (entry.isSymbolicLink() && include(path)) throw new Error(`Route compiler source is a symbolic link: ${path}`);
    }
  }
  await walk('cmd', path => path.endsWith('.go'));
  await walk('internal', path => ['.go', '.json', '.md', '.ttf', '.txt'].includes(extname(path)));
  await walk('skills', () => true);
  const hash = createHash('sha256');
  for (const path of files.sort()) {
    const bytes = await readFile(join(backend, path));
    hash.update(`${path}\0${bytes.length}\0`).update(bytes);
  }
  return hash.digest('hex');
}

// Kill only this command's process tree on a budget/output failure. In particular,
// terminating a cold Go driver must not leave its compiler children running.
export function runRouteProcess(command, args, options) {
  return new Promise(resolveResult => {
    const child = spawn(command, args, {
      cwd: options.cwd, env: options.env, windowsHide: true,
      detached: process.platform !== 'win32', stdio: ['ignore', 'pipe', 'pipe'],
    });
    const stdout = [], stderr = [];
    let size = 0, failure, stopping, timer;
    const stop = error => {
      if (stopping) return;
      failure = error;
      clearTimeout(timer);
      stopping = new Promise(done => {
        if (!child.pid || child.exitCode !== null || child.signalCode !== null) return done();
        if (process.platform === 'win32') {
          const killer = join(process.env.SystemRoot || 'C:\\Windows', 'System32', 'taskkill.exe');
          execFile(killer, ['/PID', String(child.pid), '/T', '/F'], { windowsHide: true, timeout: 10_000 }, () => {
            if (child.exitCode === null) child.kill('SIGKILL');
            done();
          });
        } else {
          try { process.kill(-child.pid, 'SIGKILL'); }
          catch (reason) { if (reason.code !== 'ESRCH') child.kill('SIGKILL'); }
          done();
        }
      });
    };
    const collect = target => chunk => {
      size += chunk.length;
      if (size > options.maxBuffer) stop(Object.assign(new Error('route command output exceeded its limit'), { code: 'ENOBUFS' }));
      else target.push(chunk);
    };
    child.stdout.on('data', collect(stdout));
    child.stderr.on('data', collect(stderr));
    child.once('error', error => { failure ??= error; });
    child.once('close', async (status, signal) => {
      clearTimeout(timer);
      await stopping;
      resolveResult({ status, signal, error: failure, stdout: Buffer.concat(stdout).toString('utf8'), stderr: Buffer.concat(stderr).toString('utf8') });
    });
    timer = setTimeout(() => stop(Object.assign(new Error(`route command exceeded ${options.timeout}ms`), { code: 'ETIMEDOUT' })), options.timeout);
  });
}

export async function inspectRegisteredGoRoutes({ backend, run = runRouteProcess, temporaryRoot = tmpdir(), onStage = () => {} }) {
  backend = resolve(backend);
  const parent = resolve(temporaryRoot);
  const directory = await mkdtemp(join(parent, 'orafo-cli-routes-'));
  const binary = join(directory, process.platform === 'win32' ? 'cli-routes.exe' : 'cli-routes');
  const maxProcessors = Math.min(Math.max(Number.parseInt(process.env.GOMAXPROCS ?? '4', 10) || 4, 1), 4);
  const options = { cwd: backend, env: { ...process.env, GOMAXPROCS: String(maxProcessors) }, maxBuffer: 16 * 1024 * 1024 };
  const check = (result, stage) => {
    if (result.error || result.status !== 0) throw new Error(`Cannot ${stage} Go route inspection: ${result.error?.message ?? (result.stderr || `exit ${result.status}`)}`);
  };
  try {
    const source = await routeProbeSourceFingerprint(backend);
    onStage('compile');
    const built = await run(process.platform === 'win32' ? 'go.exe' : 'go', ['build', '-buildvcs=false', '-p=2', '-o', binary, './cmd/cli-routes'], { ...options, timeout: ROUTE_COMPILE_TIMEOUT_MS });
    check(built, 'compile');
    const info = await lstat(binary);
    if (!info.isFile() || info.isSymbolicLink() || info.nlink !== 1 || info.size === 0) throw new Error('Cannot compile Go route inspection: compiler did not create a regular fresh binary.');
    if (await routeProbeSourceFingerprint(backend) !== source) throw new Error('Go route inspection sources changed during compilation; retry from stable sources.');
    onStage('probe');
    const inspected = await run(binary, [], { ...options, timeout: ROUTE_PROBE_TIMEOUT_MS });
    check(inspected, 'execute');
    if (await routeProbeSourceFingerprint(backend) !== source) throw new Error('Go route inspection sources changed during enumeration; retry from stable sources.');
    let routes;
    try { routes = JSON.parse(inspected.stdout); }
    catch { throw new Error('Cannot execute Go route inspection: registered routes are not valid JSON.'); }
    if (!Array.isArray(routes) || routes.some(route => !route || typeof route.method !== 'string' || typeof route.path !== 'string')) throw new Error('Cannot execute Go route inspection: registered routes have an invalid shape.');
    return { registeredRoutes: routes, sourceFingerprint: source };
  } finally {
    if (dirname(directory) !== parent) throw new Error('Refusing to clean a route binary outside its private temporary root.');
    await rm(directory, { recursive: true, force: true });
  }
}
