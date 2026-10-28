// Run with the bundle's own runtime/node.exe after installing the reviewed
// Playwright browser into this private bundle. This produces actual pins;
// it never downloads dependencies or edits a previous manifest. The fixed
// read-only Windows inventory process receives no inherited credentials.
import fs from 'node:fs';
import path from 'node:path';
import { createHash } from 'node:crypto';
import { createRequire } from 'node:module';
import { execFileSync } from 'node:child_process';
import { fileURLToPath } from 'node:url';

// Every declared file is checked by preflight. The observation may use a
// subset of that unchanged closure; an unlisted or changed loaded DLL fails.
export function verifyObservedDLLSubset(declared, observed) {
  const index = (values, label) => {
    if (!Array.isArray(values) || !values.length || values.length > 10000) throw Error(`Invalid ${label} DLL set`);
    const entries = new Map();
    for (const entry of values) {
      if (!entry || typeof entry !== 'object' || Array.isArray(entry) || Object.keys(entry).length !== 3 || Object.keys(entry).some(key => !['path', 'sha256', 'bytes'].includes(key)) || typeof entry.path !== 'string' || !path.win32.isAbsolute(entry.path) || !/^[a-f0-9]{64}$/.test(entry.sha256) || !Number.isSafeInteger(entry.bytes) || entry.bytes < 0) throw Error(`Invalid ${label} DLL pin`);
      const identity = path.win32.normalize(entry.path).toLowerCase();
      if (entries.has(identity)) throw Error(`Duplicate ${label} DLL pin`);
      entries.set(identity, entry);
    }
    return entries;
  };
  const pins = index(declared, 'declared'), actual = index(observed, 'observed');
  for (const [identity, entry] of actual) {
    const expected = pins.get(identity);
    if (!expected) throw Error('Observed DLL is outside the declared closure');
    if (entry.sha256 !== expected.sha256 || entry.bytes !== expected.bytes) throw Error('Observed DLL differs from its declared pin');
  }
  return { declared: pins.size, observed: actual.size, unloaded: pins.size - actual.size };
}

async function main() {
if (process.platform !== 'win32') throw Error('Windows dependency producer requires Windows');
const root = path.dirname(fileURLToPath(import.meta.url));
const sha = bytes => createHash('sha256').update(bytes).digest('hex');
const require = createRequire(import.meta.url);
const args = process.argv.slice(2);
if (args.length > 1 || (args.length === 1 && args[0] !== '--verify-existing')) throw Error('Unknown dependency producer argument');
const verifyExisting = args[0] === '--verify-existing';
const same = (a, b) => path.resolve(a).toLowerCase() === path.resolve(b).toLowerCase();
if (!same(process.execPath, path.join(root, 'runtime', 'node.exe'))) throw Error('Use the fixed bundle runtime/node.exe');
if (process.version !== 'v24.16.0') throw Error('Unreviewed Node version');
const windows = process.env.SystemRoot;
if (!windows || !path.isAbsolute(windows)) throw Error('Windows system root unavailable');
const temporary = path.join(root, 'runtime', 'tmp');
const childEnvironment = { SystemRoot: windows, WINDIR: windows, TEMP: temporary, TMP: temporary };
const browserRoot = path.join(root, 'browsers', 'chromium_headless_shell-1243', 'chrome-headless-shell-win64');
const executable = path.join(browserRoot, 'chrome-headless-shell.exe');
const manifestPath = path.join(root, 'runtime-dependency-manifest.json');
if (fs.existsSync(manifestPath) !== verifyExisting) throw Error(verifyExisting ? 'Existing dependency manifest required' : 'Refusing to replace existing dependency manifest');

function keys(value, expected, name) {
  if (!value || typeof value !== 'object' || Array.isArray(value) || Object.getPrototypeOf(value) !== Object.prototype || Object.keys(value).length !== expected.length || Object.keys(value).some(key => !expected.includes(key))) throw Error(`Invalid ${name} fields`);
}
const within = (file, base) => same(file, base) || path.resolve(file).toLowerCase().startsWith(path.resolve(base).toLowerCase() + path.sep);
function plainPath(file, { directory = false, systemHardlinks = false } = {}) {
  if (typeof file !== 'string' || !/^[A-Za-z]:[\\/]/.test(file) || file.includes('\0') || file.slice(2).includes(':') || file.split(/[\\/]/).some(part => part === '.' || part === '..')) throw Error('Runtime path must be an ordinary absolute drive path');
  const absolute = path.resolve(file), drive = path.parse(absolute).root;
  let current = drive;
  const parts = absolute.slice(drive.length).split(path.sep);
  for (let index = 0; index < parts.length; index++) {
    current = path.join(current, parts[index]);
    const info = fs.lstatSync(current);
    if (info.isSymbolicLink() || (index < parts.length - 1 && !info.isDirectory())) throw Error('Linked runtime path or ancestor');
  }
  const info = fs.lstatSync(absolute);
  if (directory ? !info.isDirectory() : !info.isFile()) throw Error('Runtime path has unexpected file type');
  // Windows servicing deliberately hardlinks System32 files into WinSxS.
  // Bundle and external Program Files artifacts have no such exception.
  if (!directory && info.nlink !== 1 && !(systemHardlinks && within(absolute, windows))) throw Error('Hardlinked runtime artifact');
  if (!same(fs.realpathSync.native(absolute), absolute)) throw Error('Runtime path resolved outside its lexical identity');
  return info;
}
function peImage(file, options) {
  plainPath(file, options);
  const raw = fs.readFileSync(file), offset = raw.length >= 64 ? raw.readUInt32LE(60) : -1;
  if (raw[0] !== 0x4d || raw[1] !== 0x5a || offset < 64 || offset > raw.length - 24 || raw.toString('binary', offset, offset + 4) !== 'PE\0\0' || raw.readUInt16LE(offset + 4) !== 0x8664) throw Error('Expected a regular AMD64 PE runtime image');
  return raw;
}
function pin(value, base, { dll = false } = {}) {
  keys(value, ['path', 'sha256', 'bytes'], 'file pin');
  if (!/^[a-f0-9]{64}$/.test(value.sha256) || !Number.isSafeInteger(value.bytes) || value.bytes < 0) throw Error('Invalid file pin identity');
  if (base && !within(value.path, base)) throw Error('Runtime file pin escapes its fixed root');
  const system = within(value.path, windows);
  if (dll) {
    const drive = path.parse(path.resolve(windows)).root;
    if (path.extname(value.path).toLowerCase() !== '.dll' || ![root, windows, path.join(drive, 'Program Files'), path.join(drive, 'Program Files (x86)')].some(base => within(value.path, base))) throw Error('Unreviewed loaded-library scope');
  }
  const bytes = dll ? peImage(value.path, { systemHardlinks: system }) : (plainPath(value.path), fs.readFileSync(value.path));
  if (bytes.length !== value.bytes || sha(bytes) !== value.sha256) throw Error('Pinned runtime file changed');
}
function unique(values, identify) {
  if (!Array.isArray(values) || !values.length || values.length > 10000) throw Error('Invalid runtime file inventory');
  const identities = values.map(identify);
  if (new Set(identities).size !== identities.length) throw Error('Duplicate runtime file identity');
}
function preflightExisting() {
  plainPath(manifestPath);
  const raw = fs.readFileSync(manifestPath), prior = JSON.parse(raw);
  keys(prior, ['schemaVersion', 'kind', 'platform', 'node', 'playwright', 'browser', 'linkedFiles', 'observation'], 'dependency manifest');
  keys(prior.node, ['version', 'sha256'], 'Node');
  keys(prior.playwright, ['version'], 'Playwright');
  keys(prior.browser, ['version', 'executable', 'sha256', 'files'], 'browser');
  keys(prior.observation, ['method', 'processes'], 'observation');
  if (prior.schemaVersion !== 1 || prior.kind !== 'actual-windows-artboard-renderer-dependencies' || prior.platform !== 'win32' || prior.node.version !== 'v24.16.0' || prior.playwright.version !== '1.63.0' || prior.browser.version !== 'Google Chrome for Testing 153.0.8010.12' || !same(prior.browser.executable, executable) || prior.observation.method !== 'actual-owned-node-and-chromium-process-modules-v1' || !Number.isSafeInteger(prior.observation.processes) || prior.observation.processes < 2) throw Error('Unreviewed existing runtime identity');
  if (sha(peImage(process.execPath)) !== prior.node.sha256 || sha(peImage(executable)) !== prior.browser.sha256) throw Error('Pinned Node or browser executable changed');
  unique(prior.browser.files, value => path.resolve(value.path).toLowerCase());
  for (const entry of prior.browser.files) pin(entry, browserRoot);
  const actual = walk(browserRoot);
  if (JSON.stringify(actual) !== JSON.stringify(prior.browser.files)) throw Error('Browser file inventory changed');
  unique(prior.linkedFiles, value => path.resolve(value.path).toLowerCase());
  for (const entry of prior.linkedFiles) pin(entry, null, { dll: true });
  // Check the existing profile's source/fonts/Playwright pins before loading
  // Playwright JavaScript, as well as before any browser or inventory child.
  const profilePath = path.join(root, 'renderer-profile.json');
  plainPath(profilePath);
  const profile = JSON.parse(fs.readFileSync(profilePath));
  keys(profile, ['schemaVersion', 'rendererVersion', 'runtimeManifestSHA256', 'nodeVersion', 'nodeSHA256', 'browserVersion', 'browserExecutable', 'browserSHA256', 'moduleSHA256', 'fonts', 'files'], 'renderer profile');
  if (profile.schemaVersion !== 1 || profile.rendererVersion !== 'orafo-artboard-canvas-v1' || profile.runtimeManifestSHA256 !== sha(raw) || profile.nodeVersion !== prior.node.version || profile.nodeSHA256 !== prior.node.sha256 || profile.browserVersion !== '153.0.8010.12' || !same(profile.browserExecutable, executable) || profile.browserSHA256 !== prior.browser.sha256) throw Error('Profile does not bind the existing dependency manifest');
  unique(profile.files, value => String(value.path).toLowerCase());
  const files = new Map();
  for (const entry of profile.files) {
    keys(entry, ['path', 'sha256', 'bytes'], 'profile file');
    if (typeof entry.path !== 'string' || path.isAbsolute(entry.path) || entry.path.includes(':') || entry.path.split(/[\\/]/).some(part => !part || part === '.' || part === '..')) throw Error('Profile file escapes its bundle');
    pin({ ...entry, path: path.join(root, entry.path) }, root);
    files.set(entry.path, entry);
  }
  for (const name of ['cli.mjs', 'render.mjs', 'request.mjs', 'browser-context.mjs', 'artboard.bundle.js', 'fonts/manifest.json', 'node_modules/playwright-core/package.json']) if (!files.has(name)) throw Error('Required profile file missing');
  if (profile.moduleSHA256 !== files.get('artboard.bundle.js').sha256 || !Array.isArray(profile.fonts) || profile.fonts.length !== 2) throw Error('Invalid profile module or fonts');
  for (const font of profile.fonts) {
    keys(font, ['id', 'sha256', 'path', 'ranges'], 'profile font');
    if (!files.has(font.path) || files.get(font.path).sha256 !== font.sha256 || !Array.isArray(font.ranges)) throw Error('Font is not pinned by the profile');
  }
  return prior;
}
plainPath(root, { directory: true });
plainPath(browserRoot, { directory: true });
// The initial pin is an explicit trust bootstrap of reviewed downloaded bytes,
// not a signature issuer. Even there, links/hardlinks and non-PE files are
// rejected before the first child execution. Existing pins are checked first.
peImage(process.execPath);
peImage(executable);
const prior = verifyExisting ? preflightExisting() : null;
const playwrightPackage = path.join(root, 'node_modules/playwright-core/package.json');
plainPath(playwrightPackage);
if (JSON.parse(fs.readFileSync(playwrightPackage)).version !== '1.63.0') throw Error('Unreviewed Playwright version');
const { chromium } = require('playwright-core');
if (!fs.existsSync(temporary)) fs.mkdirSync(temporary);
plainPath(temporary, { directory: true });
const version = execFileSync(executable, ['--version'], { encoding: 'utf8', windowsHide: true, env: childEnvironment }).trim();
if (!/^Google Chrome for Testing 153\.0\.8010\.12$/.test(version)) throw Error('Unreviewed Chromium version');
function walk(directory) {
  plainPath(directory, { directory: true });
  return fs.readdirSync(directory, { withFileTypes: true }).sort((a, b) => a.name.localeCompare(b.name)).flatMap(entry => {
    const file = path.join(directory, entry.name), info = fs.lstatSync(file);
    if (info.isSymbolicLink()) throw Error('Windows renderer bundle contains a link');
    if (info.isDirectory()) return walk(file);
    if (!info.isFile()) throw Error('Windows renderer bundle contains a non-file');
    plainPath(file);
    const bytes = fs.readFileSync(file);
    return [{ path: file, sha256: sha(bytes), bytes: bytes.length }];
  });
}
const modulesScript = String.raw`
$ErrorActionPreference='Stop'
$rootId=[int]$env:ORAFO_DEPENDENCY_PRODUCER_PID
$all=@(Get-CimInstance Win32_Process | Select-Object ProcessId,ParentProcessId,ExecutablePath)
$ids=[Collections.Generic.HashSet[int]]::new()
[void]$ids.Add($rootId)
do { $added=$false; foreach($p in $all) { if($ids.Contains([int]$p.ParentProcessId) -and $ids.Add([int]$p.ProcessId)) { $added=$true } } } while($added)
$out=@()
foreach($p in $all) {
  if(!$ids.Contains([int]$p.ProcessId)) { continue }
  if([IO.Path]::GetFileName($p.ExecutablePath) -ieq 'powershell.exe') { continue }
  $live=Get-Process -Id $p.ProcessId -ErrorAction SilentlyContinue
  if($null -eq $live) { continue }
  $modules=@($live.Modules | ForEach-Object { $_.FileName })
  if($modules.Count -eq 0) { throw 'Empty live process module list' }
  $out+=@{pid=[int]$p.ProcessId;executable=$p.ExecutablePath;modules=$modules}
}
@{processes=@($out)} | ConvertTo-Json -Depth 5 -Compress
`;
const browser = await chromium.launch({ headless: true, executablePath: executable, env: childEnvironment, args: ['--disable-gpu', '--force-color-profile=srgb', '--disable-background-networking', '--disable-component-update', '--disable-sync', '--disable-extensions'], timeout: 15000 });
let observed;
try {
  const context = await browser.newContext({ serviceWorkers: 'block', acceptDownloads: false });
  await context.route('**/*', route => route.abort());
  const page = await context.newPage();
  await page.evaluate(() => { const c = document.createElement('canvas'); c.width = 32; c.height = 32; const x = c.getContext('2d'); x.fillRect(0, 0, 32, 32); x.fillText('Canvas', 0, 12); return c.toDataURL('image/png'); });
  if (await browser.version() !== '153.0.8010.12') throw Error('Actual browser version differs');
  const raw = execFileSync(path.join(windows, 'System32/WindowsPowerShell/v1.0/powershell.exe'), ['-NoLogo', '-NoProfile', '-NonInteractive', '-WindowStyle', 'Hidden', '-Command', modulesScript], {
    encoding: 'utf8', windowsHide: true, timeout: 30000, maxBuffer: 4 * 1024 * 1024,
    env: { ...childEnvironment, ORAFO_DEPENDENCY_PRODUCER_PID: String(process.pid) },
  });
  observed = JSON.parse(raw.replace(/^\uFEFF/, ''));
  if (!observed.processes.some(p => p.pid === process.pid && same(p.executable, process.execPath)) || !observed.processes.some(p => same(p.executable, executable))) throw Error('Actual Node/browser process module proof missing');
} finally { await browser.close(); }
const linked = new Map();
for (const item of observed.processes) for (const file of item.modules) {
  if (path.extname(file).toLowerCase() !== '.dll') continue;
  plainPath(file, { systemHardlinks: within(file, windows) });
  const actual = fs.realpathSync.native(file), info = fs.lstatSync(actual);
  if (!info.isFile() || info.isSymbolicLink()) throw Error('Loaded library is not a regular file');
  const raw = fs.readFileSync(actual);
  if (raw[0] !== 0x4d || raw[1] !== 0x5a) throw Error('Loaded DLL is not a PE image');
  const entry = { path: actual, sha256: sha(raw), bytes: raw.length };
  pin(entry, null, { dll: true });
  linked.set(actual.toLowerCase(), entry);
}
if (linked.size === 0) throw Error('No actual Windows dependency libraries observed');
const manifest = {
  schemaVersion: 1, kind: 'actual-windows-artboard-renderer-dependencies', platform: 'win32',
  node: { version: process.version, sha256: sha(fs.readFileSync(process.execPath)) },
  playwright: { version: require('playwright-core/package.json').version },
  browser: { version, executable, sha256: sha(fs.readFileSync(executable)), files: walk(browserRoot) },
  linkedFiles: [...linked.values()].sort((a, b) => a.path.localeCompare(b.path)),
  observation: { method: 'actual-owned-node-and-chromium-process-modules-v1', processes: observed.processes.length },
};
if (verifyExisting) {
  const stable = value => { const { observation, ...pins } = value; if (observation?.method !== 'actual-owned-node-and-chromium-process-modules-v1' || !Number.isInteger(observation.processes) || observation.processes < 2) throw Error('Invalid observation metadata'); return pins; };
  const { linkedFiles: declaredFiles, ...expectedPins } = stable(prior);
  const { linkedFiles: observedFiles, ...actualPins } = stable(manifest);
  verifyObservedDLLSubset(declaredFiles, observedFiles);
  if (JSON.stringify(expectedPins) !== JSON.stringify(actualPins)) {
    const old = new Map(prior.linkedFiles.map(entry => [entry.path.toLowerCase(), entry]));
    const next = new Map(manifest.linkedFiles.map(entry => [entry.path.toLowerCase(), entry]));
    const safe = entry => ({ file: path.basename(entry.path), pathSHA256: sha(entry.path.toLowerCase()), sha256: entry.sha256, bytes: entry.bytes, observedIn: observed.processes.filter(process => process.modules.some(file => same(file, entry.path))).map(process => path.basename(process.executable)).sort() });
    console.error(JSON.stringify({ code: 'WINDOWS_RUNTIME_PIN_MISMATCH', sections: Object.keys(stable(prior)).filter(key => JSON.stringify(prior[key]) !== JSON.stringify(manifest[key])), previousDLLs: old.size, actualDLLs: next.size, added: [...next].filter(([file]) => !old.has(file)).map(([, entry]) => safe(entry)), removed: [...old].filter(([file]) => !next.has(file)).map(([, entry]) => safe(entry)), changed: [...next].filter(([file, entry]) => old.has(file) && JSON.stringify(old.get(file)) !== JSON.stringify(entry)).map(([, entry]) => safe(entry)) }));
    throw Error('Actual runtime dependency pins changed');
  }
} else fs.writeFileSync(manifestPath, JSON.stringify(manifest, null, 2) + '\n', { flag: 'wx' });
console.log(JSON.stringify({ platform: manifest.platform, node: manifest.node.version, browser: version, browserFiles: manifest.browser.files.length, linkedFiles: prior?.linkedFiles.length ?? manifest.linkedFiles.length, observedLinkedFiles: manifest.linkedFiles.length, unloadedDeclaredLinkedFiles: prior ? prior.linkedFiles.length - manifest.linkedFiles.length : 0, observationWithinDeclaredClosure: verifyExisting, manifestSHA256: sha(fs.readFileSync(manifestPath)), verifiedExisting: verifyExisting }));

}

if (process.argv[1] && fs.existsSync(process.argv[1])) {
  const invoked = fs.realpathSync.native(process.argv[1]), actual = fs.realpathSync.native(fileURLToPath(import.meta.url));
  if (process.platform === 'win32' ? invoked.toLowerCase() === actual.toLowerCase() : invoked === actual) await main();
}
