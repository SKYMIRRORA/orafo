import { spawn } from 'node:child_process';
import { createHash, randomBytes, randomUUID } from 'node:crypto';
import { cp, lstat, mkdir, open, readFile, readdir, realpath, rename, stat, unlink, writeFile } from 'node:fs/promises';
import { createRequire } from 'node:module';
import path from 'node:path';
import { createInterface } from 'node:readline';
import { fileURLToPath } from 'node:url';

// Dedicated, provider-free Linux Canvas/PostgreSQL test environment. Nothing
// here writes backend/renderer/renderer-profile.json or touches shared services.
const repository = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const privateRoot = path.join(repository, '.local', 'renderer-tests-20261018');
const evidenceRoot = path.join(repository, 'evidence', 'renderer-tests-20261018');
const owner = 'orafo-cli-mcp-canvas-tests-20261018';
const rendererImage = 'orafo-graphic-release-union:20261011-v2';
const compilerImage = 'golang:1.26.10@sha256:24a707af49702fa44f02785475d02fb752f6982d3e9c0afb7696e1f0204e7ce9';
const postgresImage = 'postgres:18.6-alpine';
const temporalImage = 'temporalio/admin-tools:1.31.0';
const storageImage = 'chrislusf/seaweedfs:4.47';
const requiredCanvasTests = ['TestInterviewCoverActualCanvasOriginalProductionConcurrentAdmissionAndIndependentReview', 'TestInterviewCoverOriginalAdmissionAtomicFailureAndUnknown', 'TestInterviewCoverQueuedOriginalCancellationPreservesAdmission', 'TestLongVideoCoverActualCanvasOriginalProductionIndependentRatiosAndImmutableFrames'];
const args = process.argv.slice(2);
const requestedCommand = args.shift() ?? 'status';
const command = ({ up: 'prepare', test: 'run', down: 'stop' })[requestedCommand] ?? requestedCommand;
const option = name => { const at = args.indexOf(name); return at < 0 ? undefined : args[at + 1]; };
const sha = data => createHash('sha256').update(data).digest('hex');
const slash = value => value.replaceAll('\\', '/');

const rootTestFiles = [
  'VERSION',
  'scripts/lib/release-display-cases.json',
  'scripts/check-product-sources.mjs',
  ...['common.schema.json', 'fixtures.json', 'operations.json', 'rework.json', 'roles.json', 'roles.schema.json', 'tasks.json'].map(name => `docs/design/2026-10-21-drama-agent-spec/contracts/${name}`),
];
const checkerPackageFiles = {
  typescript: ['package.json', 'lib/typescript.js', 'LICENSE.txt', 'ThirdPartyNoticeText.txt'],
  postcss: ['package.json', 'LICENSE'],
  nanoid: ['package.json', 'LICENSE', 'index.cjs', 'index.js', 'non-secure/index.cjs', 'non-secure/index.js', 'url-alphabet/index.cjs', 'url-alphabet/index.js'],
  picocolors: ['package.json', 'LICENSE', 'picocolors.js'],
  'source-map-js': ['package.json', 'LICENSE', 'source-map.js'],
};

// Only trusted operator dependencies are copied. This is not a repository or
// node_modules traversal: runtime files and the five package identities are
// reviewed explicitly, with every copied byte included in the source digest.
async function copyCheckerDependencies(dependencyRepository, target) {
  const operatorRequire = createRequire(path.join(dependencyRepository, 'scripts', 'check-product-sources.mjs'));
  const postcssManifest = operatorRequire.resolve('postcss/package.json');
  const postcssRequire = createRequire(postcssManifest);
  const packages = [];
  for (const [name, selected] of Object.entries(checkerPackageFiles)) {
    const resolver = ['typescript', 'postcss'].includes(name) ? operatorRequire : postcssRequire;
    const packageFile = resolver.resolve(`${name}/package.json`);
    const directory = await realpath(path.dirname(packageFile));
    const metadata = JSON.parse(await readFile(packageFile, 'utf8'));
    const allowedDependencies = name === 'postcss' ? ['nanoid', 'picocolors', 'source-map-js'] : [];
    if (metadata.name !== name || !metadata.version || Object.keys(metadata.dependencies ?? {}).some(dependency => !allowedDependencies.includes(dependency))) throw new Error(`Unreviewed source-checker package dependencies: ${name}.`);
    const files = [...selected];
    if (['postcss', 'source-map-js'].includes(name)) {
      for (const entry of await readdir(path.join(directory, 'lib'), { withFileTypes: true })) {
        if (entry.isFile() && /\.(?:js|mjs)$/.test(entry.name)) files.push(`lib/${entry.name}`);
      }
    }
    files.sort();
    for (const relative of files) await copySnapshotFile(directory, relative, target, `node_modules/${name}/${relative}`);
    packages.push({ name, version: metadata.version, files: files.map(file => `node_modules/${name}/${file}`) });
  }
  return packages;
}

async function copySnapshotFile(sourceRoot, relative, targetRoot, targetRelative = relative) {
  let source = sourceRoot;
  for (const part of relative.split('/')) {
    source = path.join(source, part);
    if ((await lstat(source)).isSymbolicLink()) throw new Error(`Test snapshot dependency must not contain symlinks: ${relative}.`);
  }
  if (!(await lstat(source)).isFile()) throw new Error(`Test snapshot dependency must be a regular file: ${relative}.`);
  const body = await readFile(source);
  const target = path.join(targetRoot, ...targetRelative.split('/'));
  await mkdir(path.dirname(target), { recursive: true });
  await writeFile(target, body, { flag: 'wx' });
  if (!body.equals(await readFile(source))) throw new Error(`Test snapshot dependency changed while copying: ${relative}.`);
}

export async function createBackendTestSnapshot(sourceRepository, targetRoot, { dependencyRepository = sourceRepository } = {}) {
  await mkdir(path.dirname(targetRoot), { recursive: true });
  await mkdir(targetRoot);
  const moduleRoot = path.join(targetRoot, 'backend');
  const excluded = new Set(['.bin', '.data', '.git', '.local', '.cache', 'cache', 'node_modules', 'coverage', 'dist', 'renderer-profile.json', 'runtime-dependency-manifest.json']);
  await cp(path.join(sourceRepository, 'backend'), moduleRoot, { recursive: true, filter: file => !path.basename(file).startsWith('.env') && !excluded.has(path.basename(file)) && !/\.(?:exe|test|pem|key|log|tmp)$/i.test(file) });
  for (const file of rootTestFiles) await copySnapshotFile(sourceRepository, file, targetRoot);
  const checkerPackages = await copyCheckerDependencies(dependencyRepository, targetRoot);
  const files = [];
  async function walk(dir) {
    for (const entry of await readdir(dir, { withFileTypes: true })) {
      if (entry.isSymbolicLink()) throw new Error('Test snapshots must not contain symlinks.');
      const file = path.join(dir, entry.name);
      if (entry.isDirectory()) await walk(file);
      else if (entry.isFile()) files.push({ path: slash(path.relative(targetRoot, file)), sha256: sha(await readFile(file)) });
      else throw new Error('Test snapshots must contain only regular files and directories.');
    }
  }
  await walk(targetRoot); files.sort((a, b) => a.path.localeCompare(b.path));
  return { layout: 'repository-root-v1', sourceRoot: targetRoot, moduleRoot, digest: sha(JSON.stringify(files)), files, rootTestFiles, checkerPackages };
}

export function storageEnvironment(input, profile = 'local') {
  if (!['local', 's3'].includes(profile)) throw new Error('Storage profile must be local or s3.');
  const environment = { ...input };
  // This older gate restarts a different, hardcoded container. Neither profile
  // authorizes it, even if a stale private configuration contains the flag.
  delete environment.ORAFO_TEST_S3_RESTART;
  if (profile === 'local') {
    for (const key of Object.keys(environment)) if (key === 'ORAFO_TEST_S3' || key.startsWith('ORAFO_S3_')) delete environment[key];
  } else {
    if (environment.ORAFO_TEST_S3 !== '1' || ['ENDPOINT', 'ACCESS_KEY', 'SECRET_KEY', 'BUCKET', 'REGION'].some(key => !environment[`ORAFO_S3_${key}`])) throw new Error('The s3 profile requires the dedicated storage configuration and ORAFO_TEST_S3=1.');
  }
  return environment;
}

export function storageProfileFromOptions(options) {
  const indices = options.flatMap((value, index) => value === '--storage-profile' || value.startsWith('--storage-profile=') ? [index] : []);
  if (indices.length > 1) throw new Error('Specify --storage-profile once.');
  if (indices.length === 0) return 'local';
  const index = indices[0];
  const profile = options[index] === '--storage-profile' ? options[index + 1] : options[index].slice('--storage-profile='.length);
  if (!['local', 's3'].includes(profile)) throw new Error('Storage profile must be local or s3.');
  return profile;
}

const graphicRuntimes = [
  { directory: '/opt/orafo-renderer-test/graphic', version: 'orafo-graphic-canvas-v1', directoryKey: 'ORAFO_GRAPHIC_RENDERER_DIR', digestKey: 'ORAFO_GRAPHIC_RENDERER_PROFILE_DIGEST' },
  { directory: '/opt/orafo-renderer-test/graphic-v2', version: 'orafo-graphic-canvas-v2', directoryKey: 'ORAFO_GRAPHIC_RENDERER_V2_DIR', digestKey: 'ORAFO_GRAPHIC_RENDERER_V2_PROFILE_DIGEST' },
];

export function graphicProfileEnvironment(input, profiles) {
  if (!Array.isArray(profiles) || profiles.length !== 2) throw new Error('Two independently verified Graphic profiles are required.');
  const environment = { ...input }, selected = [];
  const validSHA = value => typeof value === 'string' && /^[a-f0-9]{64}$/.test(value);
  for (const runtime of graphicRuntimes) {
    const matches = profiles.filter(item => item.profile?.rendererVersion === runtime.version);
    if (matches.length !== 1) throw new Error('Each Graphic renderer version must have its own profile.');
    const actual = matches[0], profile = actual.profile;
    if (actual.directory !== runtime.directory || input[runtime.directoryKey] !== runtime.directory) throw new Error('Graphic profiles must match their separate fixed directories.');
    if (profile.schemaVersion !== 1 || !validSHA(profile.digest) || !validSHA(actual.profileFileSHA256) || profile.digest !== actual.profileFileSHA256 || !validSHA(profile.baseProfileDigest) || profile.digest === profile.baseProfileDigest || !validSHA(profile.moduleSHA256)) throw new Error('Graphic profile digest must match its verified profile bytes; base digests are not pins.');
    if (!profile.nodeVersion || !profile.browserVersion || !Array.isArray(profile.fonts) || profile.fonts.length !== 2 || profile.fonts.some(font => !font.id || !validSHA(font.sha256))) throw new Error('Graphic runtime and fonts must be fully verified.');
    environment[runtime.digestKey] = profile.digest;
    selected.push(profile);
  }
  const [v1, v2] = selected;
  if (v1.digest === v2.digest || v1.baseProfileDigest !== v2.baseProfileDigest || v1.moduleSHA256 !== v2.moduleSHA256 || v1.nodeVersion !== v2.nodeVersion || v1.browserVersion !== v2.browserVersion || JSON.stringify(v1.fonts) !== JSON.stringify(v2.fonts)) throw new Error('Graphic versions must have distinct pins and the same verified base runtime.');
  return environment;
}

function goLauncherSource() {
  return `import fs from 'node:fs';import{spawn}from'node:child_process';const storageEnvironment=${storageEnvironment.toString()};const profile=process.argv[2];const env=Object.freeze(storageEnvironment(JSON.parse(fs.readFileSync('/environment/private.json','utf8')),profile));const cwd=fs.readFileSync('/environment/cwd.txt','utf8');const child=spawn('/usr/local/go/bin/go',['test',...process.argv.slice(3)],{cwd,env,stdio:'inherit'});child.on('error',()=>{process.stderr.write('Unable to execute dedicated Go runtime\\n');process.exitCode=1});child.on('close',code=>{process.exitCode=code??1});\n`;
}

async function probeGitRuntime() {
  const fs = await import('node:fs'), path = await import('node:path');
  const { createHash } = await import('node:crypto'), { spawnSync } = await import('node:child_process');
  const checked = (binary, args) => {
    const result = spawnSync(binary, args, { encoding: 'utf8', timeout: 20_000 });
    if (result.status !== 0) throw new Error('Dedicated Git runtime verification failed.');
    return result.stdout.trim();
  };
  const binary = checked('/bin/sh', ['-c', 'command -v git']);
  const version = checked(binary, ['--version']), execPath = checked(binary, ['--exec-path']);
  const paths = new Set([binary]), measured = new Map(), elf = new Map();
  function walk(directory) {
    for (const entry of fs.readdirSync(directory, { withFileTypes: true })) {
      const file = path.join(directory, entry.name);
      if (entry.isDirectory()) walk(file);
      else if (fs.statSync(file).isFile()) paths.add(file);
    }
  }
  function measure(file) {
    const metadata = fs.statSync(file), key = `${metadata.dev}:${metadata.ino}`;
    if (!measured.has(key)) {
      const body = fs.readFileSync(file);
      measured.set(key, { sha256: createHash('sha256').update(body).digest('hex'), mode: metadata.mode & 0o777 });
      if (body.subarray(0, 4).equals(Buffer.from([127, 69, 76, 70]))) elf.set(key, file);
    }
    return measured.get(key);
  }
  walk(execPath);
  if (fs.existsSync('/usr/share/git-core/templates')) walk('/usr/share/git-core/templates');
  for (const file of paths) measure(file);
  for (const file of elf.values()) {
    const output = checked('/usr/bin/ldd', [file]);
    if (output.includes('not found')) throw new Error('Dedicated Git runtime has unresolved libraries.');
    for (const match of output.matchAll(/(\/[^\s()]+)/g)) if (fs.existsSync(match[1]) && fs.statSync(match[1]).isFile()) paths.add(match[1]);
  }
  const files = [...paths].sort().map(file => ({ path: file, realPath: fs.realpathSync(file), ...measure(file) }));
  const packageQuery = spawnSync('dpkg-query', ['-W', '-f', '${Version}', 'git'], { encoding: 'utf8', timeout: 20_000 });
  console.log(JSON.stringify({ version, binary, execPath, packageVersion: packageQuery.status === 0 ? packageQuery.stdout.trim() : null, files, digest: createHash('sha256').update(JSON.stringify(files)).digest('hex') }));
}

function gitRuntimeProbeSource() {
  return `(${probeGitRuntime.toString()})().catch(error=>{console.error(error.message);process.exitCode=1;});`;
}

async function processResult(binary, argv, options = {}) {
  return new Promise((resolve, reject) => {
    const child = spawn(binary, argv, { cwd: repository, windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'], ...options });
    const stdout = [], stderr = [];
    child.stdout?.on('data', data => stdout.push(data)); child.stderr?.on('data', data => stderr.push(data));
    child.on('error', reject);
    child.on('close', code => resolve({ code, stdout: Buffer.concat(stdout).toString('utf8'), stderr: Buffer.concat(stderr).toString('utf8') }));
  });
}
async function checked(binary, argv, options) {
  const result = await processResult(binary, argv, options);
  if (result.code !== 0) throw new Error(`${binary} failed with exit ${result.code}: ${result.stderr.slice(-3000)}`);
  return result.stdout.trim();
}
async function jsonFile(file, value, mode = 0o600) {
  const temporary = `${file}.${randomUUID()}.tmp`;
  try { await writeFile(temporary, `${JSON.stringify(value, null, 2)}\n`, { mode, flag: 'wx' }); await rename(temporary, file); }
  finally { await unlink(temporary).catch(error => { if (error.code !== 'ENOENT') throw error; }); }
}
async function lockManifest(file) {
  const lockPath = path.join(path.dirname(file), 'environment.lock');
  const token = randomUUID();
  let handle;
  try { handle = await open(lockPath, 'wx', 0o600); }
  catch (error) {
    if (error.code === 'EEXIST') throw new Error('Environment is busy: another command holds its manifest lock.');
    throw error;
  }
  await handle.writeFile(JSON.stringify({ owner, pid: process.pid, token, startedAt: new Date().toISOString() }));
  return async () => {
    await handle.close();
    const current = JSON.parse(await readFile(lockPath, 'utf8'));
    if (current.owner !== owner || current.token !== token) throw new Error('Manifest lock identity changed; refusing to remove it.');
    await unlink(lockPath);
  };
}

export async function withEnvironmentLock(file, operation) {
  const release = await lockManifest(file);
  try { return await operation(); }
  finally { await release(); }
}

// Assembly is injected so the complete preparation boundary can be exercised
// without building images or starting containers. Only this owner creates the
// directory; no manifest/private file is published before its lock is held.
export async function prepareEnvironment(manifest, assemble, announceReady = () => {}) {
  await mkdir(path.dirname(manifest.directory), { recursive: true });
  await mkdir(manifest.directory);
  const file = path.join(manifest.directory, 'manifest.json');
  return withEnvironmentLock(file, async () => {
    try {
      for (const folder of ['build', 'source', 'environment', 'cache']) await mkdir(path.join(manifest.directory, folder));
      await mkdir(manifest.evidence, { recursive: true });
      await jsonFile(file, manifest);
      await assemble(file);
      manifest.phase = 'ready'; manifest.readyAt = new Date().toISOString();
      await jsonFile(file, manifest);
      await announceReady();
      return manifest;
    } catch (error) {
      manifest.phase = 'failed'; manifest.failure = String(error.message); delete manifest.readyAt;
      await jsonFile(file, manifest);
      throw error;
    }
  });
}
async function loadManifest() {
  const requested = option('--manifest');
  if (!requested) throw new Error('Specify --manifest with this task environment manifest path.');
  const absolute = path.resolve(requested);
  if (!absolute.startsWith(`${privateRoot}${path.sep}`)) throw new Error('Manifest must be in the dedicated renderer-tests workspace.');
  const manifest = JSON.parse(await readFile(absolute, 'utf8'));
  if (manifest.owner !== owner || manifest.directory !== path.dirname(absolute)) throw new Error('Manifest ownership/path mismatch.');
  return { manifest, file: absolute };
}
async function ownedContainer(manifest, name) {
  const result = await processResult('docker', ['inspect', name]);
  if (result.code !== 0) return null;
  const value = JSON.parse(result.stdout)[0];
  if (value.Config.Labels?.['orafo.renderer-test-owner'] !== owner || value.Config.Labels?.['orafo.renderer-test-id'] !== manifest.id) throw new Error(`Refusing unrelated container ${name}.`);
  return value;
}

async function copyNativeSource(manifest) {
  const cwd = `/tmp/orafo-source/${manifest.snapshot.name}/backend`;
  const root = manifest.snapshot.rootDirectory ? `/tmp/orafo-source/${manifest.snapshot.name}` : cwd;
  await checked('docker', ['exec', manifest.runner.name, 'mkdir', '-p', root]);
  await checked('docker', ['cp', `${manifest.snapshot.rootDirectory ?? manifest.snapshot.directory}${path.sep}.`, `${manifest.runner.name}:${root}`]);
  const verify = `const fs=require('node:fs'),crypto=require('node:crypto'),path=require('node:path');const root=${JSON.stringify(root)},index=JSON.parse(fs.readFileSync(${JSON.stringify(`/evidence/${manifest.snapshot.name}.json`)},'utf8'));const digest=b=>crypto.createHash('sha256').update(b).digest('hex');const actual=index.files.map(f=>({path:f.path,sha256:digest(fs.readFileSync(path.join(root,f.path)))}));let count=0;function walk(d){for(const e of fs.readdirSync(d,{withFileTypes:true})){if(e.isSymbolicLink())throw Error('Native source contains symlinks');if(e.isDirectory())walk(path.join(d,e.name));else if(e.isFile())count++;else throw Error('Native source contains nonregular files');}}walk(root);const paths=[root,'/tmp/orafo-go-mod','/tmp/orafo-go-cache'];const result={layout:index.layout??'backend-only',snapshotDigest:index.digest,files:count,digest:digest(JSON.stringify(actual)),filesystems:paths.map(p=>({path:p,type:fs.statfsSync(p).type.toString(16),uid:fs.statSync(p).uid,mode:(fs.statSync(p).mode&0o777).toString(8)}))};result.matches=result.digest===index.digest&&count===index.files.length;console.log(JSON.stringify(result));if(!result.matches)process.exitCode=1;`;
  const verified = JSON.parse(await checked('docker', ['exec', manifest.runner.name, '/usr/local/bin/node', '-e', verify]));
  await jsonFile(path.join(manifest.evidence, `${manifest.snapshot.name}.native-verification.json`), verified);
  await jsonFile(path.join(manifest.evidence, 'source-native-verification.json'), verified);
  return cwd;
}

async function enableGraphicProfiles(manifest, internalPreparation = false) {
  // Preparation already owns the same lock as the public command, but must
  // finish all runtime assembly before publishing ready to other commands.
  if ((manifest.phase !== 'ready' && !(internalPreparation && manifest.phase === 'assembling')) || manifest.activeRun) throw new Error('Finish the active run before configuring Graphic profile pins.');
  const runner = await ownedContainer(manifest, manifest.runner.name);
  const postgres = await ownedContainer(manifest, manifest.postgres.name);
  if (!runner?.State.Running || runner.Id !== manifest.runner.id || !postgres?.State.Running || postgres.Id !== manifest.postgres.id || runner.HostConfig.NetworkMode !== `container:${postgres.Id}`) throw new Error('The exact dedicated runner/PostgreSQL identities and network must match.');
  const profiles = await Promise.all(graphicRuntimes.map(async runtime => {
    // CLI --profile validates the base, Node/Chromium, module, font and source
    // hashes before returning its profile digest. Verify raw profile bytes too.
    const program = `const fs=require('node:fs'),crypto=require('node:crypto'),cp=require('node:child_process');const directory=${JSON.stringify(runtime.directory)};const actual=cp.spawnSync(process.execPath,[directory+'/cli.mjs','--profile'],{encoding:'utf8'});if(actual.status!==0){process.stderr.write('Fixed Graphic profile validation failed');process.exitCode=1}else{const profile=JSON.parse(actual.stdout);const profileFileSHA256=crypto.createHash('sha256').update(fs.readFileSync(directory+'/renderer-profile.json')).digest('hex');console.log(JSON.stringify({directory,profile,profileFileSHA256}))}`;
    return JSON.parse(await checked('docker', ['exec', runner.Id, '/usr/local/bin/node', '-e', program]));
  }));
  const privateFile = path.join(manifest.directory, 'environment', 'private.json');
  const original = JSON.parse(await readFile(privateFile, 'utf8'));
  const updated = graphicProfileEnvironment(original, profiles);
  await jsonFile(privateFile, updated);
  const publicResult = { checkedAt: new Date().toISOString(), owner, environmentID: manifest.id, runnerContainerID: runner.Id, postgresContainerID: postgres.Id, result: 'configured-and-verified', verification: 'actual-cli-profile-and-raw-file-sha256', profiles, bindings: Object.fromEntries(graphicRuntimes.flatMap(runtime => [[runtime.directoryKey, updated[runtime.directoryKey]], [runtime.digestKey, updated[runtime.digestKey]]])), otherPrivateFieldsPreserved: true };
  await jsonFile(path.join(manifest.evidence, 'graphic-profiles.json'), publicResult);
  console.log(JSON.stringify({ phase: 'graphic-profiles-ready', ...publicResult }));
  return publicResult;
}

async function nativeRuntime(manifest, file, prepareOnly = false) {
  if (!(await ownedContainer(manifest, manifest.runner.name))?.State.Running) throw new Error('Dedicated runner must be running.');
  const recordFile = path.join(manifest.evidence, 'native-runtime.json');
  let native;
  try { native = JSON.parse(await readFile(recordFile, 'utf8')); } catch (error) { if (error.code !== 'ENOENT') throw error; }
  const frozenGoMod = await readFile(path.join(manifest.snapshot.directory, 'go.mod'));
  const frozenGoSum = await readFile(path.join(manifest.snapshot.directory, 'go.sum'));
  const moduleIdentity = { goModSHA256: sha(frozenGoMod), goSumSHA256: sha(frozenGoSum) };
  const moduleIdentitySHA256 = sha(JSON.stringify(moduleIdentity));
  if (!native || native.moduleSource !== manifest.goModuleCache || native.moduleIdentitySHA256 !== moduleIdentitySHA256) {
    console.log(JSON.stringify({ phase: 'preparing-linux-native-cache' }));
    // Modern Go records all build-time indirect modules in go.mod. Use those
    // exact pins, avoiding a full optional/test module graph lookup online.
    const goMod = frozenGoMod.toString('utf8');
    const list = [...goMod.matchAll(/^\s*(?:require\s+)?([^\s()]+)\s+(v[^\s]+)(?:\s|$)/gm)].map(([, modulePath, version]) => `${modulePath} ${version}`).join('\n');
    const proxy = path.join(manifest.directory, 'module-proxy');
    const modules = [];
    const escape = value => value.replaceAll(/[A-Z]/g, character => `!${character.toLowerCase()}`);
    for (const line of list.split(/\r?\n/)) {
      const [modulePath, version] = line.trim().split(/\s+/);
      if (!version) continue;
      const relative = path.join(...escape(modulePath).split('/'), '@v', escape(version));
      const files = [];
      for (const suffix of ['.info', '.mod', '.zip']) {
        const source = path.join(manifest.goModuleCache, 'cache', 'download', relative + suffix);
        const target = path.join(proxy, relative + suffix);
        await mkdir(path.dirname(target), { recursive: true }); await cp(source, target);
        files.push({ suffix, sha256: sha(await readFile(target)) });
      }
      modules.push({ path: modulePath, version, files });
    }
    await checked('docker', ['exec', manifest.runner.name, 'mkdir', '-p', '/tmp/orafo-go-proxy', '/tmp/orafo-go-mod', '/tmp/orafo-go-cache']);
    await checked('docker', ['cp', `${proxy}${path.sep}.`, `${manifest.runner.name}:/tmp/orafo-go-proxy`]);
    native = { moduleSource: manifest.goModuleCache, frozenModuleSource: manifest.snapshot.directory, ...moduleIdentity, moduleIdentitySHA256, moduleCount: modules.length, moduleIndexSHA256: sha(JSON.stringify(modules)), proxy: '/tmp/orafo-go-proxy', moduleCache: '/tmp/orafo-go-mod', buildCache: '/tmp/orafo-go-cache', preparedAt: new Date().toISOString(), active: false };
    await jsonFile(path.join(manifest.evidence, 'module-proxy-index.json'), modules);
  }
  native.cwd = await copyNativeSource(manifest); native.sourceDigest = manifest.snapshot.digest;
  await jsonFile(recordFile, native);
  if (prepareOnly) { console.log(JSON.stringify({ phase: 'linux-native-prepared', native })); return; }
  if (manifest.activeRun) throw new Error('Finish the old test wrapper before activating Linux native paths.');
  const bootstrap = path.join(manifest.directory, 'environment', 'bootstrap-go.mjs');
  await writeFile(bootstrap, `import fs from 'node:fs';import{spawnSync}from'node:child_process';const env=JSON.parse(fs.readFileSync('/environment/private.json','utf8'));Object.assign(env,{GOMODCACHE:${JSON.stringify(native.moduleCache)},GOCACHE:${JSON.stringify(native.buildCache)},GOPROXY:${JSON.stringify(`file://${native.proxy},https://proxy.golang.org`)},GOSUMDB:'off',GOFLAGS:''});const result=spawnSync('/usr/local/go/bin/go',['mod','download'],{cwd:${JSON.stringify(native.cwd)},env,stdio:'inherit'});process.exitCode=result.status??1;\n`);
  const downloaded = await processResult('docker', ['exec', manifest.runner.name, '/usr/local/bin/node', '/environment/bootstrap-go.mjs']);
  const bootstrapLog = path.join(manifest.evidence, `native-module-bootstrap-${Date.now()}.log`);
  await writeFile(bootstrapLog, downloaded.stdout + downloaded.stderr);
  if (downloaded.code !== 0) throw new Error(`Linux native module bootstrap failed; inspect ${bootstrapLog}.`);
  const privateFile = path.join(manifest.directory, 'environment', 'private.json');
  const env = JSON.parse(await readFile(privateFile, 'utf8'));
  Object.assign(env, { GOMODCACHE: native.moduleCache, GOCACHE: native.buildCache });
  await jsonFile(privateFile, env);
  await writeFile(path.join(manifest.directory, 'environment', 'cwd.txt'), native.cwd, { mode: 0o600 });
  native.active = true; native.activatedAt = new Date().toISOString();
  native.bootstrapLog = bootstrapLog; native.bootstrapMetadataProxy = 'https://proxy.golang.org';
  await jsonFile(recordFile, native); manifest.native = native; manifest.snapshot.containerCwd = native.cwd;
  await jsonFile(file, manifest);
  console.log(JSON.stringify({ phase: 'linux-native-active', native }));
}

async function enableStorage(manifest, file) {
  if (!(await ownedContainer(manifest, manifest.runner.name))?.State.Running) throw new Error('Dedicated runner must be running.');
  if (manifest.activeRun) throw new Error('Finish the active test run before changing storage.');
  const image = JSON.parse(await checked('docker', ['image', 'inspect', storageImage]))[0];
  const name = manifest.storage?.name ?? `orafo-renderer-tests-s3-${manifest.id}`;
  const config = path.join(manifest.directory, 'environment', 's3.json');
  let credentials;
  try { credentials = JSON.parse(await readFile(config, 'utf8')).identities[0].credentials[0]; }
  catch (error) {
    if (error.code !== 'ENOENT') throw error;
    credentials = { accessKey: randomBytes(16).toString('hex'), secretKey: randomBytes(32).toString('hex') };
    await jsonFile(config, { identities: [{ name: 'dedicated-test', credentials: [credentials], actions: ['Admin', 'Read', 'Write', 'List', 'Tagging'] }] });
  }
  const masterConfig = path.join(path.dirname(config), 'master.toml');
  await writeFile(masterConfig, '[master.volume_growth]\ncopy_1 = 1\ncopy_2 = 1\ncopy_3 = 1\ncopy_other = 1\nthreshold = 0.9\ndisable = false\n', { mode: 0o600 });
  const existing = await ownedContainer(manifest, name);
  if (existing && args.includes('--recreate')) {
    const logs = await processResult('docker', ['logs', name]);
    const scrub = value => [credentials.accessKey, credentials.secretKey].reduce((output, secret) => output.replaceAll(secret, '[REDACTED]'), value);
    await writeFile(path.join(manifest.evidence, `s3-before-recreate-${Date.now()}.log`), scrub(logs.stdout + logs.stderr));
    await checked('docker', ['rm', '-f', name]);
  }
  if (!existing || args.includes('--recreate')) {
    await checked('docker', ['run', '-d', '--name', name, '--label', `orafo.renderer-test-owner=${owner}`, '--label', `orafo.renderer-test-id=${manifest.id}`, '--network', `container:${manifest.postgres.name}`, '--memory', '1g', '--pids-limit', '256', '--mount', `type=bind,source=${path.dirname(config)},target=/environment,readonly`, '--mount', `type=bind,source=${masterConfig},target=/etc/seaweedfs/master.toml,readonly`, '--entrypoint', '/usr/bin/weed', image.Id, 'server', '-dir=/tmp', '-ip=127.0.0.1', '-ip.bind=127.0.0.1', '-s3', '-s3.port=8333', '-s3.config=/environment/s3.json', '-volume.max=128', '-master.volumeSizeLimitMB=64']);
  }
  let status;
  for (let attempt = 0; attempt < 50; attempt++) {
    const result = await processResult('docker', ['exec', manifest.runner.name, '/usr/local/bin/node', '-e', "fetch('http://127.0.0.1:8333/').then(r=>{console.log(r.status);process.exitCode=r.status===403?0:1}).catch(()=>{process.exitCode=1})"]);
    if (result.code === 0) { status = Number(result.stdout.trim()); break; }
    if (attempt === 49) {
      const logs = await processResult('docker', ['logs', name]); await writeFile(path.join(manifest.evidence, 's3-startup.log'), logs.stdout + logs.stderr);
      throw new Error('Dedicated authenticated S3 did not become ready; inspect s3-startup.log.');
    }
    await new Promise(resolve => setTimeout(resolve, 500));
  }
  manifest.storage = { name, id: (await ownedContainer(manifest, name)).Id, image: storageImage, imageId: image.Id, endpoint: 'http://127.0.0.1:8333', anonymousHTTPStatus: status, hostPublishedPort: false, restartGateEnabled: false, volumeMax: 128, volumeSizeLimitMB: 64, volumeGrowthCopy1: 1 };
  const privateFile = path.join(manifest.directory, 'environment', 'private.json');
  const env = JSON.parse(await readFile(privateFile, 'utf8'));
  Object.assign(env, { ORAFO_TEST_S3: '1', ORAFO_S3_ENDPOINT: manifest.storage.endpoint, ORAFO_S3_ACCESS_KEY: credentials.accessKey, ORAFO_S3_SECRET_KEY: credentials.secretKey, ORAFO_S3_BUCKET: 'orafo-renderer-tests', ORAFO_S3_REGION: 'us-east-1' });
  delete env.ORAFO_TEST_S3_RESTART;
  await jsonFile(privateFile, env);
  await storagePreflight(manifest);
  const current = JSON.parse(await readFile(file, 'utf8')); current.storage = manifest.storage; await jsonFile(file, current);
  await jsonFile(path.join(manifest.evidence, 's3-runtime.json'), manifest.storage);
  console.log(JSON.stringify({ phase: 'storage-ready', storage: manifest.storage }));
}

async function storagePreflight(manifest) {
  // Copy the frozen module into a separate Linux directory. The probe imports
  // the actual objectstore implementation without changing the test snapshot.
  const probeID = `storage-probe-${Date.now()}`;
  const source = `package main
import ("bytes"; "context"; "crypto/sha256"; "encoding/hex"; "encoding/json"; "errors"; "fmt"; "os"; "path/filepath"; "time"; "github.com/minio/minio-go/v7"; "orafo/internal/domain"; "orafo/internal/objectstore")
func main() { if err:=run(); err!=nil { var e *domain.Error; if errors.As(err,&e) { json.NewEncoder(os.Stderr).Encode(map[string]any{"code":e.Code,"details":e.Details}) } else { fmt.Fprintln(os.Stderr,err) }; os.Exit(1) } }
func run() error {
 ctx,cancel:=context.WithTimeout(context.Background(),90*time.Second); defer cancel()
 store,err:=objectstore.FromEnv(); if err!=nil{return err}; if store==nil{return fmt.Errorf("missing private S3 config")}; if err=store.Ensure(ctx); err!=nil{return err}
 dir,err:=os.MkdirTemp("","orafo-signed-preflight-"); if err!=nil{return err}; defer os.RemoveAll(dir)
 data:=[]byte("orafo isolated signed immutable storage preflight\\n"); sum:=sha256.Sum256(data); digest:=hex.EncodeToString(sum[:]); input:=filepath.Join(dir,"input.bin"); if err=os.WriteFile(input,data,0600); err!=nil{return err}
 key:="renderer-preflight/"+fmt.Sprint(time.Now().UnixNano()); defer store.Client.RemoveObject(context.Background(),store.Bucket,key,minio.RemoveObjectOptions{})
 if err=store.PutFile(ctx,key,input,"application/octet-stream","fixture.bin",digest); err!=nil{return err}
 info,err:=store.Client.StatObject(ctx,store.Bucket,key,minio.StatObjectOptions{}); if err!=nil{return err}; if info.Size!=int64(len(data))||info.Metadata.Get("X-Amz-Meta-Sha256")!=digest{return fmt.Errorf("HEAD metadata mismatch")}
 if err=store.Materialize(ctx,key,filepath.Join(dir,"output.bin"),digest,int64(len(data))); err!=nil{return err}
 got,err:=os.ReadFile(filepath.Join(dir,"output.bin")); if err!=nil||!bytes.Equal(got,data){return fmt.Errorf("GET byte mismatch")}
 options:=minio.PutObjectOptions{ContentType:"application/octet-stream",SendContentMd5:true}; options.SetMatchETagExcept("*")
 _,err=store.Client.PutObject(ctx,store.Bucket,key,bytes.NewReader([]byte("must reject")),int64(len("must reject")),options); response:=minio.ToErrorResponse(err); if err==nil||response.StatusCode!=412{return fmt.Errorf("immutable conditional overwrite was not rejected with 412: %s/%d",response.Code,response.StatusCode)}
 if err=store.Client.RemoveObject(ctx,store.Bucket,key,minio.RemoveObjectOptions{}); err!=nil{return err}; _,err=store.Client.StatObject(ctx,store.Bucket,key,minio.StatObjectOptions{}); missing:=minio.ToErrorResponse(err); if missing.Code!="NoSuchKey"&&missing.Code!="NoSuchObject"{return fmt.Errorf("DELETE not confirmed: %s",missing.Code)}
 return json.NewEncoder(os.Stdout).Encode(map[string]any{"ensure":true,"immutablePut":true,"head":true,"materializeExactBytes":true,"conditionalOverwriteStatus":response.StatusCode,"deleteConfirmed":true,"bytes":len(data),"sha256":digest})
}
`;
  const script = path.join(manifest.directory, 'environment', 'storage-preflight.mjs');
  const nativeCwd = manifest.snapshot.containerCwd;
  if (!manifest.native?.active || !nativeCwd?.startsWith('/tmp/orafo-source/')) throw new Error('Activate the Linux-native runtime before signed storage preflight.');
  const probeDirectory = `/tmp/${probeID}`;
  await writeFile(script, `import fs from 'node:fs';import{spawnSync}from'node:child_process';const storageEnvironment=${storageEnvironment.toString()};const env=Object.freeze(storageEnvironment(JSON.parse(fs.readFileSync('/environment/private.json','utf8')),'s3'));const dir=${JSON.stringify(probeDirectory)};fs.cpSync(${JSON.stringify(nativeCwd)},dir,{recursive:true,errorOnExist:true,force:false});fs.mkdirSync(dir+'/cmd/storage-preflight',{recursive:true});fs.writeFileSync(dir+'/cmd/storage-preflight/main.go',${JSON.stringify(source)});const p=spawnSync('/usr/local/go/bin/go',['run','./cmd/storage-preflight'],{cwd:dir,env,stdio:'inherit'});process.exitCode=p.status??1;\n`);
  const checkedProbe = await processResult('docker', ['exec', manifest.runner.name, '/usr/local/bin/node', '/environment/storage-preflight.mjs']);
  const env = JSON.parse(await readFile(path.join(manifest.directory, 'environment', 'private.json'), 'utf8'));
  const scrub = value => Object.entries(env).filter(([key]) => /(?:ACCESS_KEY|SECRET_KEY|PASSWORD)$/.test(key)).reduce((output, [, secret]) => output.replaceAll(secret, '[REDACTED]'), value);
  await writeFile(path.join(manifest.evidence, `${probeID}.log`), scrub(checkedProbe.stdout + checkedProbe.stderr));
  if (checkedProbe.code !== 0) throw new Error(`Signed S3 preflight failed; inspect ${probeID}.log.`);
  const result = JSON.parse(checkedProbe.stdout.trim());
  manifest.storage.signedPreflight = { ...result, storageProfile: 's3', checkedAt: new Date().toISOString(), log: `${probeID}.log`, sourceSHA256: sha(source) };
  await jsonFile(path.join(manifest.evidence, `${probeID}.json`), manifest.storage.signedPreflight);
}

async function enableTemporal(manifest, file) {
  if (!(await ownedContainer(manifest, manifest.postgres.name))?.State.Running) throw new Error('Dedicated PostgreSQL namespace must be running before Temporal.');
  const image = JSON.parse(await checked('docker', ['image', 'inspect', temporalImage]))[0];
  const name = manifest.temporal?.name ?? `orafo-renderer-tests-temporal-${manifest.id}`;
  if (!(await ownedContainer(manifest, name))) {
    await checked('docker', ['run', '-d', '--name', name, '--label', `orafo.renderer-test-owner=${owner}`, '--label', `orafo.renderer-test-id=${manifest.id}`, '--network', `container:${manifest.postgres.name}`, '--memory', '2g', '--pids-limit', '256', '--entrypoint', '/usr/local/bin/temporal', image.Id, 'server', 'start-dev', '--ip', '127.0.0.1', '--port', '7233', '--headless', '--db-filename', '/tmp/orafo-renderer-tests-temporal.db']);
  }
  manifest.temporal = { name, image: temporalImage, imageId: image.Id, address: '127.0.0.1:7233', namespace: 'default', dedicated: true, hostPublishedPort: false };
  for (let attempt = 0; attempt < 60; attempt++) {
    const health = await processResult('docker', ['exec', name, '/usr/local/bin/temporal', 'operator', 'cluster', 'health', '--address', '127.0.0.1:7233']);
    if (health.code === 0) { manifest.temporal.health = health.stdout.trim(); break; }
    if (attempt === 59) {
      const logs = await processResult('docker', ['logs', name]);
      await writeFile(path.join(manifest.evidence, 'temporal-startup.log'), logs.stdout + logs.stderr);
      throw new Error('Dedicated Temporal did not become healthy; inspect temporal-startup.log.');
    }
    await new Promise(resolve => setTimeout(resolve, 500));
  }
  manifest.temporal.id = (await ownedContainer(manifest, name)).Id;
  manifest.temporal.version = await checked('docker', ['exec', name, '/usr/local/bin/temporal', '--version']);
  const privateEnv = path.join(manifest.directory, 'environment', 'private.json');
  const env = JSON.parse(await readFile(privateEnv, 'utf8'));
  env.ORAFO_TEST_TEMPORAL_ADDRESS = manifest.temporal.address;
  await jsonFile(privateEnv, env);
  // A separate running test owns activeRun/runs; keep its current manifest
  // fields when the environment is enriched while that Go process is active.
  const current = JSON.parse(await readFile(file, 'utf8'));
  current.temporal = manifest.temporal; await jsonFile(file, current);
  await jsonFile(path.join(manifest.evidence, 'temporal-runtime.json'), manifest.temporal);
  console.log(JSON.stringify({ phase: 'temporal-ready', temporal: manifest.temporal }));
}
async function snapshot(manifest) {
  if (manifest.activeRun) throw new Error('A test run is active; do not replace its source snapshot.');
  const name = `snapshot-${Date.now()}-${randomUUID().slice(0, 8)}`;
  const rootDirectory = path.join(manifest.directory, 'source', name);
  const index = await createBackendTestSnapshot(repository, rootDirectory);
  const { moduleRoot: target, digest, files } = index;
  await jsonFile(path.join(manifest.evidence, `${name}.json`), index);
  manifest.snapshot = { name, digest, files: files.length, directory: target, rootDirectory, layout: index.layout, containerCwd: `/workspace/${name}/backend` };
  if (manifest.native?.active) {
    const moduleIdentity = { goModSHA256: sha(await readFile(path.join(target, 'go.mod'))), goSumSHA256: sha(await readFile(path.join(target, 'go.sum'))) };
    if (manifest.native.moduleIdentitySHA256 !== sha(JSON.stringify(moduleIdentity))) await nativeRuntime(manifest, path.join(manifest.directory, 'manifest.json'));
    else { manifest.snapshot.containerCwd = await copyNativeSource(manifest); manifest.native.cwd = manifest.snapshot.containerCwd; manifest.native.sourceDigest = digest; }
  }
  await writeFile(path.join(manifest.directory, 'environment', 'cwd.txt'), manifest.snapshot.containerCwd, { mode: 0o600 });
  return manifest.snapshot;
}

async function prepare() {
  const id = `${new Date().toISOString().replaceAll(/[^0-9]/g, '').slice(0, 14)}-${randomUUID().slice(0, 8)}`;
  const directory = path.join(privateRoot, id), evidence = path.join(evidenceRoot, id);
  const manifest = { schemaVersion: 1, owner, id, directory, evidence, createdAt: new Date().toISOString(), phase: 'preparing', postgres: { name: `orafo-renderer-tests-pg-${id}`, database: 'orafo_renderer_tests', username: 'renderer_tests' }, runner: { name: `orafo-renderer-tests-runner-${id}`, image: `orafo-renderer-tests:${id}` }, runs: [] };
  return prepareEnvironment(manifest, async file => {
    console.log(JSON.stringify({ phase: 'preflight', manifest: file }));
    for (const image of [rendererImage, compilerImage, postgresImage, ...(args.includes('--no-temporal') ? [] : [temporalImage]), ...(args.includes('--no-storage') ? [] : [storageImage])]) {
      const info = JSON.parse(await checked('docker', ['image', 'inspect', image]))[0];
      (manifest.sourceImages ??= []).push({ tag: image, id: info.Id });
    }
    const goModules = await checked('go', ['env', 'GOMODCACHE']);
    if (!(await stat(goModules)).isDirectory()) throw new Error('Existing verified Go module cache is unavailable.');
    manifest.goModuleCache = goModules;
    await cp(path.join(repository, 'backend', 'renderer'), path.join(directory, 'build', 'renderer-current'), { recursive: true, filter: value => !['renderer-profile.json', 'runtime-dependency-manifest.json', 'node_modules', 'fonts'].includes(path.basename(value)) });
    const setup = `import fs from 'node:fs'; import {spawnSync} from 'node:child_process';
const target='/opt/orafo-renderer-test';
fs.cpSync('/opt/orafo-renderer',target,{recursive:true,errorOnExist:true,force:false});
fs.cpSync('/renderer-current',target,{recursive:true});
for(const suffix of ['', '/graphic','/graphic-v2','/comic'])fs.rmSync(target+suffix+'/renderer-profile.json',{force:true});
for(const suffix of ['', '/graphic','/graphic-v2','/comic']){const p=spawnSync(process.execPath,[target+suffix+'/create-profile.mjs'],{encoding:'utf8'});if(p.status!==0)throw Error(p.stderr);process.stdout.write(p.stdout);}
`;
    await writeFile(path.join(directory, 'build', 'setup.mjs'), setup);
    const dockerfile = `FROM ${compilerImage} AS compiler
FROM ${rendererImage}
USER root
RUN if ! command -v git >/dev/null 2>&1; then apt-get update && DEBIAN_FRONTEND=noninteractive apt-get install -y --no-install-recommends git; fi
COPY --from=compiler /usr/local/go /usr/local/go
COPY renderer-current/ /renderer-current/
COPY setup.mjs /renderer-test-setup.mjs
RUN /usr/local/bin/node /renderer-test-setup.mjs
ENV PATH=/usr/local/go/bin:/usr/local/bin:/usr/bin:/bin
LABEL orafo.renderer-test-owner=${owner}
LABEL orafo.renderer-test-id=${id}
WORKDIR /workspace
USER orafo
`;
    await writeFile(path.join(directory, 'build', 'Dockerfile'), dockerfile);
    manifest.phase = 'building'; await jsonFile(file, manifest);
    console.log(JSON.stringify({ phase: 'building', log: path.join(evidence, 'image-build.log') }));
    const built = await processResult('docker', ['build', '--pull=false', '--progress=plain', '-t', manifest.runner.image, path.join(directory, 'build')]);
    await writeFile(path.join(evidence, 'image-build.log'), built.stdout + built.stderr);
    if (built.code !== 0) throw new Error('Dedicated image build failed; inspect image-build.log.');
    manifest.runner.imageId = await checked('docker', ['image', 'inspect', manifest.runner.image, '--format', '{{.Id}}']);
    const password = randomBytes(24).toString('hex');
    const postgresEnv = path.join(directory, 'environment', 'postgres.env');
    await writeFile(postgresEnv, `POSTGRES_USER=${manifest.postgres.username}\nPOSTGRES_PASSWORD=${password}\nPOSTGRES_DB=${manifest.postgres.database}\n`, { mode: 0o600 });
    const labels = ['--label', `orafo.renderer-test-owner=${owner}`, '--label', `orafo.renderer-test-id=${id}`];
    await checked('docker', ['run', '-d', '--name', manifest.postgres.name, ...labels, '--env-file', postgresEnv, '--publish', '127.0.0.1::5432', '--tmpfs', '/var/lib/postgresql:rw,nosuid,nodev,size=2147483648', postgresImage, '-c', 'max_connections=200']);
    manifest.phase = 'database-starting'; await jsonFile(file, manifest);
    for (let attempt = 0; attempt < 50; attempt++) {
      const ready = await processResult('docker', ['exec', manifest.postgres.name, 'pg_isready', '-U', manifest.postgres.username, '-d', manifest.postgres.database]);
      if (ready.code === 0) break;
      if (attempt === 49) throw new Error('Dedicated PostgreSQL did not become ready.');
      await new Promise(resolve => setTimeout(resolve, 500));
    }
    const pg = await ownedContainer(manifest, manifest.postgres.name);
    manifest.postgres.id = pg.Id;
    manifest.postgres.port = Number(pg.NetworkSettings.Ports['5432/tcp'][0].HostPort);
    const databaseURL = `postgres://${manifest.postgres.username}:${password}@127.0.0.1:5432/${manifest.postgres.database}?sslmode=disable`;
    await writeFile(path.join(directory, 'environment', 'host.env'), `ORAFO_TEST_DATABASE_URL=postgres://${manifest.postgres.username}:${password}@127.0.0.1:${manifest.postgres.port}/${manifest.postgres.database}?sslmode=disable\n`, { mode: 0o600 });
    const env = { PATH: '/usr/local/go/bin:/usr/local/bin:/usr/bin:/bin', HOME: '/tmp', LANG: 'C.UTF-8', LC_ALL: 'C.UTF-8', CGO_ENABLED: '0', GOTOOLCHAIN: 'local', GOPROXY: 'off', GOFLAGS: '-mod=readonly', GOMAXPROCS: '2', GOMODCACHE: '/go/pkg/mod', GOCACHE: '/cache/go-build', ORAFO_TEST_DATABASE_URL: databaseURL, ORAFO_FFMPEG: '/usr/bin/ffmpeg', ORAFO_FFPROBE: '/usr/bin/ffprobe', FFMPEG_PATH: '/usr/bin/ffmpeg', FFPROBE_PATH: '/usr/bin/ffprobe', ORAFO_AUDIO_DELIVERY_REAL: '1', ORAFO_MEDIA_DURATION_REAL: '1', ORAFO_ARTBOARD_RENDERER_DIR: '/opt/orafo-renderer-test', ORAFO_PRODUCT_VISUAL_RENDERER_DIR: '/opt/orafo-renderer-test', ORAFO_GRAPHIC_RENDERER_DIR: '/opt/orafo-renderer-test/graphic', ORAFO_GRAPHIC_RENDERER_V2_DIR: '/opt/orafo-renderer-test/graphic-v2', ORAFO_COMIC_RENDERER_DIR: '/opt/orafo-renderer-test/comic', ORAFO_ARTBOARD_TEST_EVIDENCE_DIR: '/evidence/artboard', ORAFO_INTERVIEW_WIRE: '/evidence/interview', ORAFO_LONG_VIDEO_WIRE: '/evidence/long-video' };
    await jsonFile(path.join(directory, 'environment', 'private.json'), env);
    await writeFile(path.join(directory, 'environment', 'run-go.mjs'), goLauncherSource());
    for (const subdir of ['artboard', 'interview', 'long-video']) await mkdir(path.join(evidence, subdir), { recursive: true });
    await snapshot(manifest);
    const mounts = [['source', '/workspace', true], ['environment', '/environment', true], ['cache', '/cache', false]].flatMap(([source, target, readOnly]) => ['--mount', `type=bind,source=${path.join(directory, source)},target=${target}${readOnly ? ',readonly' : ''}`]);
    await checked('docker', ['run', '-d', '--name', manifest.runner.name, ...labels, '--network', `container:${manifest.postgres.name}`, '--cpus', '2', '--memory', '6g', '--pids-limit', '768', '--shm-size', '512m', ...mounts, '--mount', `type=bind,source=${goModules},target=/go/pkg/mod,readonly`, '--mount', `type=bind,source=${evidence},target=/evidence`, '--entrypoint', '/usr/local/bin/node', manifest.runner.imageId, '-e', 'setInterval(()=>{},3600000)']);
    const runner = await ownedContainer(manifest, manifest.runner.name); manifest.runner.id = runner.Id;
    const profile = JSON.parse(await checked('docker', ['exec', manifest.runner.name, '/usr/local/bin/node', '/opt/orafo-renderer-test/cli.mjs', '--profile']));
    manifest.renderer = { directory: '/opt/orafo-renderer-test', profile, productionProfileWritten: false };
    manifest.tools = { go: await checked('docker', ['exec', manifest.runner.name, '/usr/local/go/bin/go', 'version']), ffmpeg: (await checked('docker', ['exec', manifest.runner.name, '/usr/bin/ffmpeg', '-version'])).split('\n')[0] };
    const gitRuntime = JSON.parse(await checked('docker', ['exec', manifest.runner.name, '/usr/local/bin/node', '-e', gitRuntimeProbeSource()]));
    if (!/^git version /.test(gitRuntime.version) || !/^[a-f0-9]{64}$/.test(gitRuntime.digest) || !gitRuntime.files.length) throw new Error('Dedicated Git runtime identity is incomplete.');
    await jsonFile(path.join(evidence, 'git-runtime.json'), gitRuntime);
    manifest.tools.git = { version: gitRuntime.version, packageVersion: gitRuntime.packageVersion, digest: gitRuntime.digest };
    await jsonFile(path.join(evidence, 'renderer-profile.json'), profile);
    await checked('docker', ['exec', manifest.postgres.name, 'psql', '-U', manifest.postgres.username, '-d', manifest.postgres.database, '-tAc', 'SELECT 1']);
    manifest.phase = 'assembling'; await jsonFile(file, manifest);
    await nativeRuntime(manifest, file);
    await enableGraphicProfiles(manifest, true);
    if (!args.includes('--no-temporal')) { await enableTemporal(manifest, file); Object.assign(manifest, JSON.parse(await readFile(file, 'utf8'))); }
    if (!args.includes('--no-storage')) { await enableStorage(manifest, file); Object.assign(manifest, JSON.parse(await readFile(file, 'utf8'))); }
  }, () => {
    console.log(JSON.stringify({ phase: 'ready', manifest: path.join(directory, 'manifest.json'), evidence, runner: manifest.runner.name, postgres: { name: manifest.postgres.name, port: manifest.postgres.port, database: manifest.postgres.database }, tools: manifest.tools, renderer: manifest.renderer.profile }));
  });
}

async function run(manifest, file) {
  if (manifest.phase !== 'ready' || manifest.activeRun) throw new Error('Environment is not ready or already has an active run.');
  if (!(await ownedContainer(manifest, manifest.runner.name))?.State.Running || !(await ownedContainer(manifest, manifest.postgres.name))?.State.Running) throw new Error('Dedicated containers are not running.');
  const label = option('--label') ?? `go-test-${Date.now()}`;
  if (!/^[a-z0-9][a-z0-9._-]{0,79}$/i.test(label)) throw new Error('Use a plain file-safe run label.');
  const divider = args.indexOf('--');
  const commandOptions = divider < 0 ? args : args.slice(0, divider);
  const storageProfile = storageProfileFromOptions(commandOptions);
  const secrets = JSON.parse(await readFile(path.join(manifest.directory, 'environment', 'private.json'), 'utf8'));
  storageEnvironment(secrets, storageProfile); // Reject an invalid/incomplete profile before creating logs or dispatching Go.
  const goArgs = divider < 0 ? ['-p', '1', './internal/harness', '-run', '^(TestInterviewCover|TestLongVideoCoverActualCanvas)', '-count=1', '-parallel=1', '-timeout', '2h', '-json'] : args.slice(divider + 1);
  if (!goArgs.includes('-json')) throw new Error('Go test runs must emit -json for a reviewable result.');
  const requireCanvas = divider < 0 || args.includes('--require-canvas-four');
  if (requireCanvas) {
    const counts = [];
    for (let index = 0; index < goArgs.length && goArgs[index] !== '-args'; index++) {
      if (/^--?count=/.test(goArgs[index])) counts.push(goArgs[index].split('=')[1]);
      else if (['-count', '--count'].includes(goArgs[index])) counts.push(goArgs[++index]);
    }
    if (counts.length === 0 || counts.some(value => value !== '1')) throw new Error('The four-Canvas gate requires fresh Go execution with -count=1.');
  }
  if (!manifest.tools?.git?.digest) throw new Error('A measured Git runtime is required; prepare a new dedicated environment before starting Go.');
  const gitRuntime = JSON.parse(await checked('docker', ['exec', manifest.runner.name, '/usr/local/bin/node', '-e', gitRuntimeProbeSource()]));
  if (gitRuntime.digest !== manifest.tools.git.digest || gitRuntime.version !== manifest.tools.git.version) throw new Error('Dedicated Git runtime changed after preparation; preserve the old run and prepare a new environment.');
  const log = path.join(manifest.evidence, `${label}.go-test.jsonl`), errors = path.join(manifest.evidence, `${label}.stderr.log`);
  // Await exclusive file creation before recording activeRun or dispatching.
  // An EEXIST event on an unobserved WriteStream must not orphan a Go process.
  const logHandle = await open(log, 'wx', 0o600);
  let errorHandle;
  try { errorHandle = await open(errors, 'wx', 0o600); }
  catch (error) { await logHandle.close(); await unlink(log); throw error; }
  const logStream = logHandle.createWriteStream(), errorStream = errorHandle.createWriteStream();
  let loggingError;
  for (const stream of [logStream, errorStream]) stream.on('error', error => { loggingError ??= error; });
  const closeStream = stream => new Promise(resolve => { if (stream.destroyed || stream.closed) resolve(); else stream.end(resolve); });
  const credentialValues = [new URL(secrets.ORAFO_TEST_DATABASE_URL).password, ...Object.entries(secrets).filter(([key]) => /(?:ACCESS_KEY|SECRET_KEY|PASSWORD)$/.test(key)).map(([, value]) => value)].filter(Boolean);
  const scrub = value => credentialValues.reduce((output, credential) => output.replaceAll(credential, '[REDACTED]'), value);
  const started = new Date().toISOString();
  // Upgrade older prepared environments only after the exclusive run lock is
  // held; an already-running Go process retains its original environment.
  await writeFile(path.join(manifest.directory, 'environment', 'run-go.mjs'), goLauncherSource());
  manifest.activeRun = { label, started, storageProfile, goArgs, log, stderr: errors, source: manifest.snapshot.digest }; await jsonFile(file, manifest);
  console.log(JSON.stringify({ phase: 'running', ...manifest.activeRun }));
  const summary = { testPass: 0, testFail: 0, testSkip: 0, topLevelPass: 0, topLevelFail: 0, topLevelSkip: 0, subtestPass: 0, subtestFail: 0, subtestSkip: 0, packagePass: 0, packageFail: 0, packageSkip: 0, packagesWithoutTests: [] };
  const canvasResults = Object.fromEntries(requiredCanvasTests.map(name => [name, 'not-run']));
  let code;
  try {
    code = await new Promise((resolve, reject) => {
      const child = spawn('docker', ['exec', manifest.runner.name, '/usr/local/bin/node', '/environment/run-go.mjs', storageProfile, ...goArgs], { cwd: repository, windowsHide: true, stdio: ['ignore', 'pipe', 'pipe'] });
      child.on('error', reject);
      const stdout = createInterface({ input: child.stdout });
      stdout.on('line', line => {
        if (!loggingError && !logStream.destroyed) logStream.write(`${scrub(line)}\n`);
        try {
          const event = JSON.parse(line);
          if (event.Test && ['pass', 'fail', 'skip'].includes(event.Action)) {
            const suffix = event.Action[0].toUpperCase() + event.Action.slice(1);
            summary[`test${suffix}`]++; summary[`${event.Test.includes('/') ? 'subtest' : 'topLevel'}${suffix}`]++;
            if (event.Package === 'orafo/internal/harness' && Object.hasOwn(canvasResults, event.Test)) canvasResults[event.Test] = event.Action;
          } else if (!event.Test) {
            if (event.Action === 'pass') summary.packagePass++;
            if (event.Action === 'fail') summary.packageFail++;
            if (event.Action === 'skip') summary.packageSkip++;
            if (event.Output?.includes('[no test files]') && !summary.packagesWithoutTests.includes(event.Package)) summary.packagesWithoutTests.push(event.Package);
          }
        } catch { /* Preserve raw failed tool output too. */ }
      });
      const stderr = createInterface({ input: child.stderr }); stderr.on('line', line => { if (!loggingError && !errorStream.destroyed) errorStream.write(`${scrub(line)}\n`); });
      child.on('close', resolve);
    });
  } finally {
    await Promise.all([closeStream(logStream), closeStream(errorStream)]);
    const gateFailed = requireCanvas && Object.values(canvasResults).some(result => result !== 'pass');
    const result = { ...manifest.activeRun, completed: new Date().toISOString(), processExitCode: code ?? 1, exitCode: code === 0 && (gateFailed || loggingError) ? 2 : code ?? 1, summary, canvasFourRequired: requireCanvas, canvasResults, canvasGatePassed: !gateFailed, ...(loggingError ? { loggingError: loggingError.code ?? 'LOG_WRITE_FAILED' } : {}) };
    const current = JSON.parse(await readFile(file, 'utf8'));
    current.runs.push(result); if (current.activeRun?.label === label) delete current.activeRun; await jsonFile(file, current);
    await jsonFile(path.join(manifest.evidence, `${label}.result.json`), result);
    console.log(JSON.stringify({ phase: 'complete', ...result }));
    code = result.exitCode;
  }
  process.exitCode = code ?? 1;
}

async function main() {
  if (['help', '--help', '-h'].includes(command) || args.includes('--help')) {
    console.log(`Provider-free isolated Canvas/PostgreSQL tests (existing services remain untouched).
  node scripts/renderer-test-env.mjs up
  node scripts/renderer-test-env.mjs status --manifest <private manifest.json>
  node scripts/renderer-test-env.mjs snapshot --manifest <private manifest.json>
  node scripts/renderer-test-env.mjs temporal --manifest <private manifest.json>
  node scripts/renderer-test-env.mjs native --manifest <private manifest.json>
  node scripts/renderer-test-env.mjs graphic-profiles --manifest <private manifest.json>
  node scripts/renderer-test-env.mjs storage --manifest <private manifest.json>
  node scripts/renderer-test-env.mjs storage --manifest <private manifest.json> --recreate
  node scripts/renderer-test-env.mjs verify-lock --manifest <private manifest.json>
  node scripts/renderer-test-env.mjs test --manifest <private manifest.json> --label canvas --require-canvas-four -- -p 1 ./internal/harness -run '^(TestInterviewCover|TestLongVideoCoverActualCanvas)' -count=1 -parallel=1 -timeout 2h -json
  node scripts/renderer-test-env.mjs test --manifest <private manifest.json> --label full-go --storage-profile local --require-canvas-four -- -p 1 ./... -count=1 -parallel=1 -timeout 2h -json
  node scripts/renderer-test-env.mjs test --manifest <private manifest.json> --label s3-contracts --storage-profile s3 -- -p 1 ./internal/objectstore ./internal/httpapi -run '<S3 contract test regex>' -count=1 -parallel=1 -timeout 30m -json
  node scripts/renderer-test-env.mjs down --manifest <private manifest.json>
up prepares a test-only renderer, dedicated PG18.6/Temporal/S3 and Linux Go runner.
snapshot captures current backend sources after other agents freeze their changes.
test holds an exclusive manifest lock and saves credential-redacted JSONL/results.
test defaults to --storage-profile local; the s3 profile is explicit and recorded.
local removes all S3 settings only from the spawned Go environment, preserving private config.
up verifies each Graphic CLI profile and configures separate v1/v2 profile digest pins.
graphic-profiles safely repairs those pins only after the active run finishes.
Credentials stay in the ignored environment directory; status/help never print DSNs.
--require-canvas-four rejects exit-0 runs unless all four real Canvas tests passed.
down checks exact owner/id labels before removing only its own containers.
The production backend/renderer profile is never created or overwritten.`); return;
  }
  if (command === 'prepare') return prepare();
  const { manifest: observed, file } = await loadManifest();
  if (command === 'status') {
    const manifest = observed;
    console.log(JSON.stringify({ phase: manifest.phase, manifest: file, evidence: manifest.evidence, runner: Boolean((await ownedContainer(manifest, manifest.runner.name))?.State.Running), postgres: Boolean((await ownedContainer(manifest, manifest.postgres.name))?.State.Running), temporal: manifest.temporal ? Boolean((await ownedContainer(manifest, manifest.temporal.name))?.State.Running) : false, snapshot: manifest.snapshot, activeRun: manifest.activeRun, runs: manifest.runs }, null, 2)); return;
  }
  if (!['snapshot', 'temporal', 'native', 'graphic-profiles', 'storage', 'run', 'verify-lock', 'stop'].includes(command)) throw new Error('Expected up, snapshot, temporal, native, graphic-profiles, storage, test, verify-lock, status, or down.');
  const release = await lockManifest(file);
  try {
    // Re-read after acquiring wx ownership; the earlier observation cannot
    // authorize a mutation or start a competing test against stale state.
    const { manifest } = await loadManifest();
    if (command === 'snapshot') { const result = await snapshot(manifest); await jsonFile(file, manifest); console.log(JSON.stringify(result)); return; }
    if (command === 'temporal') return await enableTemporal(manifest, file);
    if (command === 'native') return await nativeRuntime(manifest, file, args.includes('--prepare-only'));
    if (command === 'graphic-profiles') return await enableGraphicProfiles(manifest);
    if (command === 'storage') return await enableStorage(manifest, file);
    if (command === 'run') return await run(manifest, file);
    if (command === 'verify-lock') {
      const before = sha(await readFile(file));
      const child = await processResult(process.execPath, [fileURLToPath(import.meta.url), 'snapshot', '--manifest', file]);
      const preserved = before === sha(await readFile(file));
      const result = { competingExitCode: child.code, busyRejected: child.code !== 0 && child.stderr.includes('Environment is busy:'), manifestUnchanged: preserved, checkedAt: new Date().toISOString() };
      await jsonFile(path.join(manifest.evidence, 'lock-contention-verification.json'), result);
      if (!result.busyRejected || !preserved) throw new Error('Manifest lock contention verification failed.');
      console.log(JSON.stringify(result)); return;
    }
    if (command === 'stop') {
      if (manifest.activeRun && !args.includes('--force')) throw new Error('A test run is active; finish it before cleanup.');
      for (const name of [manifest.runner.name, manifest.temporal?.name, manifest.storage?.name, manifest.postgres.name].filter(Boolean)) if (await ownedContainer(manifest, name)) await checked('docker', ['rm', '-f', name]);
      manifest.phase = 'stopped'; manifest.stoppedAt = new Date().toISOString(); await jsonFile(file, manifest);
      console.log(JSON.stringify({ phase: 'stopped', manifest: file, sourceAndEvidencePreserved: true })); return;
    }
  } finally {
    await release();
  }
}
if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  try { await main(); } catch (error) { console.error(error.message); process.exitCode = 1; }
}
