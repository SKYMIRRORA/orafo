import { spawnSync } from 'node:child_process';
import fs from 'node:fs/promises';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { createHash, randomUUID } from 'node:crypto';
const source = fileURLToPath(new URL('.', import.meta.url));
const root = path.resolve(source, '../..');
const output = path.resolve(process.argv[2] ?? path.join(root, '.local/novel-pdf', `probe-${Date.now()}`));
if (!output.startsWith(path.join(root, '.local') + path.sep)) throw Error('evidence must stay in this task workspace .local');
await fs.mkdir(output); const context = path.join(output, 'context'); await fs.mkdir(context);
const sha = bytes => createHash('sha256').update(bytes).digest('hex');
const run = (command, args, options = {}) => {
  const result = spawnSync(command, args, { encoding: 'utf8', maxBuffer: 16 << 20, timeout: 180000, ...options });
  if (result.status !== 0) throw Object.assign(Error(`fixed probe command failed: ${command} ${args[0]} (${result.status})`), { result });
  return result.stdout;
};
const lock = JSON.parse(await fs.readFile(path.join(source, 'package-lock.json'), 'utf8'));
const pinned = lock.packages['node_modules/pdfjs-dist'];
if (pinned.version !== '6.4.299' || pinned.integrity !== 'sha512-AVl138zALtfaAPvADulE0PZThbYzCBS79nL4pOSL/6Sm/4AH5A21BD9VHt97OlCuzJuCpmeZtAtkinisF4Vb1g==') throw Error('dependency lock mismatch');
const packageRoot = path.join(source, 'node_modules/pdfjs-dist');
if (JSON.parse(await fs.readFile(path.join(packageRoot, 'package.json'), 'utf8')).version !== pinned.version) throw Error('installed dependency mismatch; run npm ci --ignore-scripts --omit=optional in this tool directory');
const originals = [];
const sourceRow = (name, bytes) => ({ path: name, sha256: sha(bytes), canonicalLFSHA256: sha(Buffer.from(bytes.toString('utf8').replaceAll('\r\n', '\n'))) });
for (const name of ['Dockerfile', 'pdftext.mjs', 'resource-challenge.mjs', 'runsc_probe.py']) {
  const bytes = await fs.readFile(path.join(source, name)); originals.push(sourceRow(name, bytes)); await fs.writeFile(path.join(context, name), bytes);
}
for (const name of ['fixtures.mjs', 'package.json', 'package-lock.json', 'run-probe.mjs', 'verify-probe.mjs']) originals.push(sourceRow(name, await fs.readFile(path.join(source, name))));
await fs.mkdir(path.join(context, 'pdfjs/legacy/build'), { recursive: true });
for (const name of ['pdf.mjs', 'pdf.worker.mjs']) await fs.copyFile(path.join(packageRoot, 'legacy/build', name), path.join(context, 'pdfjs/legacy/build', name));
await fs.cp(path.join(packageRoot, 'standard_fonts'), path.join(context, 'pdfjs/standard_fonts'), { recursive: true, dereference: false });
await fs.copyFile(path.join(packageRoot, 'LICENSE'), path.join(context, 'pdfjs/LICENSE'));
run(process.execPath, [path.join(source, 'fixtures.mjs'), path.join(context, 'fixtures')]);
const suffix = randomUUID().replaceAll('-', '').slice(0, 12), image = `orafo-novel-pdf-probe:${suffix}`, name = `orafo-novel-pdf-probe-${suffix}`;
const launcherImage = JSON.parse(run('docker', ['image', 'inspect', 'orafo-sandbox-python-20261021:dev']))[0];
if (launcherImage.Id !== 'sha256:e78a5af372a8f0b2a202768f5dfb6d1d37b5ac87a1d4b00ca9e5ad5d5894b55f') throw Error('existing trusted launcher image changed; re-audit it first');
const build = spawnSync('docker', ['build', '--pull=false', '-t', image, context], { encoding: 'utf8', maxBuffer: 4 << 20, timeout: 180000 });
await fs.writeFile(path.join(output, 'build.log'), build.stdout + build.stderr);
if (build.status !== 0) throw Error(`probe build failed (${build.status}); see private build.log`);
let identity;
try {
  identity = run('docker', ['create', '--name', name, '--label', 'orafo.owner=novel-pdf-probe-20261025', '--network', 'none', '--privileged', '--cgroupns', 'private', '--memory', '2g', '--memory-swap', '2g', '--cpus', '2', '--pids-limit', '512', '-e', 'ORAFO_PDF_PROBE_OWNED=novel-pdf-probe-20261025', image]).trim();
  const actual = JSON.parse(run('docker', ['inspect', identity]))[0];
  if (actual.Id !== identity || actual.Config.Labels?.['orafo.owner'] !== 'novel-pdf-probe-20261025' || actual.Config.Labels?.['orafo.role'] !== 'trusted-launcher-not-guest' || actual.HostConfig.CgroupnsMode !== 'private' || actual.HostConfig.PidMode === 'host' || !actual.HostConfig.Privileged || actual.HostConfig.NetworkMode !== 'none' || actual.Mounts.length || Object.keys(actual.HostConfig.PortBindings ?? {}).length) throw Error('unsafe owned launcher configuration');
  await fs.writeFile(path.join(output, 'provenance.json'), JSON.stringify({ source: originals, sourceSHA256: sha(JSON.stringify(originals)), pdfjs: pinned, nodeImage: 'mcr.microsoft.com/playwright@sha256:06a9939e57531807f8d5fd76ce44b53165ffb7d7501d87ab10e285c20b1e971f', launcherImage: launcherImage.Id, builtImage: actual.Image, containerId: identity, noPorts: true, noBinds: true, network: 'none' }, null, 2));
  const result = spawnSync('docker', ['start', '--attach', identity], { encoding: 'utf8', maxBuffer: 16 << 20, timeout: 120000 });
  await fs.writeFile(path.join(output, 'raw.json'), result.stdout ?? ''); await fs.writeFile(path.join(output, 'launcher-stderr.log'), result.stderr ?? '');
  const terminal = JSON.parse(run('docker', ['inspect', identity]))[0].State;
  await fs.writeFile(path.join(output, 'terminal.json'), JSON.stringify({ dockerClient: result.status, process: terminal, signal: result.signal, error: result.error?.message }, null, 2));
  if (result.status !== 0 || terminal.Running || terminal.ExitCode !== 0) throw Error('probe did not finish successfully; private raw/stderr/terminal preserved');
  const report = JSON.parse(result.stdout);
  for (const row of originals) if (sha(await fs.readFile(path.join(source, row.path))) !== row.sha256) throw Error('probe source drifted during execution');
  run(process.execPath, [path.join(source, 'verify-probe.mjs'), output]);
  console.log(JSON.stringify({ output, source: originals, rootfsDrift: report.rootfsDrift, results: report.results.map(row => ({ name: row.name, exit: row.exitCode, runtimeMs: row.runtimeMs, termination: row.terminationProven, result: row.result?.state ?? null, code: row.result?.code ?? null, watchdog: row.watchdogFired })), remainingRuntime: report.remainingRuntime }, null, 2));
} finally {
  if (identity) { spawnSync('docker', ['stop', '--time', '3', identity], { encoding: 'utf8', timeout: 10000 }); const state = JSON.parse(run('docker', ['inspect', identity]))[0]; if (!state.State.Running && state.Config.Labels?.['orafo.owner'] === 'novel-pdf-probe-20261025') { spawnSync('docker', ['cp', `${identity}:/evidence`, path.join(output, 'partial')], { encoding: 'utf8', timeout: 10000 }); run('docker', ['rm', identity]); } }
}
