import { spawn, spawnSync } from 'node:child_process';
import { createServer } from 'node:net';
import { existsSync, mkdirSync, openSync, closeSync, writeFileSync } from 'node:fs';
import path from 'node:path';
import { pathToFileURL } from 'node:url';
import { creationChainEnv, creationChainLiveConfig } from './creation-chain-env.mjs';
import { creationVolume, hasCreationHistory, assertCreationStorage, assertCreationVolume, assertMissingDatabaseMayBeCreated, namespaceExists } from './lib/creation-storage-guard.mjs';

// A separate project database, task queue namespace, binaries and asset root
// preserve the earlier acceptance and every other running development service.
export const continuityConfig = { root: creationChainLiveConfig.root,
  directory: path.join(creationChainLiveConfig.root, '.local/continuity-chain-20261018'),
  database: 'orafo_continuity_chain_live', namespace: 'orafo-continuity-chain-live-20261018', apiPort: 8796, webPort: 5191 };
export function continuityEnv() {
  const c = continuityConfig;
  return { ...creationChainEnv({ live: true }), DATABASE_URL: `postgres://orafo:creation_chain_fixture@127.0.0.1:55441/${c.database}?sslmode=disable`,
    TEMPORAL_NAMESPACE: c.namespace, ORAFO_API_ADDR: `127.0.0.1:${c.apiPort}`, ORAFO_ALLOWED_ORIGINS: `http://localhost:${c.webPort},http://127.0.0.1:${c.webPort}`,
    ORAFO_DATA_DIR: path.join(c.directory, 'assets'), ORAFO_DEV_CAP_IMAGES: '20' };
}
const checked = (args, label) => {
  const result = spawnSync('docker', args, { encoding: 'utf8', windowsHide: true });
  if (result.status !== 0) throw new Error(`${label} failed; no environment values emitted`);
  return result.stdout.trim();
};
export async function prepareContinuity() {
  const c = continuityConfig;
  assertCreationStorage(JSON.parse(checked(['inspect', 'orafo-creation-chain-20261018'], 'owned PostgreSQL lookup'))[0]);
  assertCreationVolume(JSON.parse(checked(['volume', 'inspect', creationVolume], 'owned volume verification'))[0]);
  const temporal = ['exec', 'orafo-v1-temporal-1', 'temporal', 'operator', 'namespace'];
  const priorNamespace = namespaceExists(spawnSync('docker', [...temporal, 'describe', c.namespace, '--address', '127.0.0.1:7233'], { windowsHide: true, encoding: 'utf8' }));
  const found = checked(['exec', 'orafo-creation-chain-20261018', 'psql', '-U', 'orafo', '-d', 'postgres', '-tAc', `SELECT 1 FROM pg_database WHERE datname='${c.database}'`], 'database lookup');
  assertMissingDatabaseMayBeCreated({ found, historicalMetadata: hasCreationHistory([c.directory], existsSync), namespaceExists: priorNamespace });
  if (hasCreationHistory([c.directory], existsSync) && !priorNamespace) throw new Error('Historical acceptance namespace is missing; explicit recovery required');
  if (found !== '1') checked(['exec', 'orafo-creation-chain-20261018', 'createdb', '-U', 'orafo', c.database], 'new database creation');
  if (!priorNamespace)
    checked([...temporal, 'create', c.namespace, '--address', '127.0.0.1:7233'], 'isolated namespace creation');
  mkdirSync(path.join(c.directory, 'assets'), { recursive: true });
  writeFileSync(path.join(c.directory, 'prepared.json'), JSON.stringify({ ...c, simulated: false, providerKeysPersisted: false, imagesHardCap: 20,
    initialAcceptance: { text: 1, image: 10, video: 7, speech: 3 }, correctionsRequireRecordedReason: true }, null, 2));
  return continuityEnv();
}
async function assertPortFree(port) {
  await new Promise((resolve, reject) => {
    const server = createServer(); server.once('error', () => reject(new Error(`Dedicated port ${port} is occupied; no service stopped`)));
    server.listen(port, '127.0.0.1', () => server.close(resolve));
  });
}
export async function launchContinuity() {
  const c = continuityConfig; await assertPortFree(c.apiPort);
  const env = await prepareContinuity();
  const bin = path.join(c.directory, 'bin'); mkdirSync(bin, { recursive: true });
  const built = spawnSync('go', ['build', '-o', bin + path.sep, './cmd/api', './cmd/worker'], { cwd: path.join(c.root, 'backend'), windowsHide: true, encoding: 'utf8' });
  writeFileSync(path.join(c.directory, 'build.log'), `${built.stdout ?? ''}\n${built.stderr ?? ''}`);
  if (built.status !== 0) throw new Error('Dedicated Go build failed; inspect its build.log');
  const children = [];
  for (const name of ['api', 'worker']) {
    const fd = openSync(path.join(c.directory, `${name}.log`), 'a');
    const executable = path.join(bin, name + (process.platform === 'win32' ? '.exe' : ''));
    const child = spawn(executable, [], { cwd: path.join(c.root, 'backend'), env: { ...process.env, ...env }, windowsHide: true, stdio: ['ignore', fd, fd] });
    closeSync(fd); children.push({ name, child, executable });
  }
  writeFileSync(path.join(c.directory, 'processes.json'), JSON.stringify({ supervisorPid: process.pid, apiPid: children[0].child.pid, workerPid: children[1].child.pid,
    apiExecutable: children[0].executable, workerExecutable: children[1].executable, namespace: c.namespace, api: `http://127.0.0.1:${c.apiPort}` }, null, 2));
  for (const signal of ['SIGINT', 'SIGTERM']) process.on(signal, () => { for (const { child } of children) child.kill('SIGTERM'); process.exit(0); });
  process.stdout.write(`Continuity acceptance API ${c.apiPort}; namespace ${c.namespace}; keys retained in memory only\n`);
}
if (process.argv[1] && import.meta.url === pathToFileURL(process.argv[1]).href) {
  try { if (process.argv.includes('--prepare-only')) await prepareContinuity(); else await launchContinuity(); }
  catch (error) { process.stderr.write(`${error.message}\n`); process.exitCode = 1; }
}
