import test from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { createHash } from 'node:crypto';
import { spawnSync } from 'node:child_process';
import { verifyObservedDLLSubset } from './pin-windows-dependencies.mjs';

const source = path.dirname(fileURLToPath(import.meta.url));
const sha = bytes => createHash('sha256').update(bytes).digest('hex');

test('existing Windows pins reject changes before loading Playwright or executing a browser', { skip: process.platform !== 'win32', timeout: 180000 }, async t => {
  const owned = fs.mkdtempSync(path.join(os.tmpdir(), 'orafo-renderer-pin-preflight-'));
  try {
    const helperSource = path.join(owned, 'fake-browser.go'), helper = path.join(owned, 'fake-browser.exe');
    fs.writeFileSync(helperSource, 'package main\nimport("fmt";"os";"path/filepath")\nfunc main(){d:=os.Getenv("TEMP");os.MkdirAll(d,0700);os.WriteFile(filepath.Join(d,"browser-executed"),[]byte("1"),0600);fmt.Print("Google Chrome for Testing 153.0.8010.12\\n")}\n');
    const built = spawnSync('go', ['build', '-o', helper, helperSource], { cwd: path.resolve(source, '..'), encoding: 'utf8', windowsHide: true, timeout: 90000 });
    assert.equal(built.status, 0, built.stderr);
    const root = path.join(owned, 'bundle');
    const browserRoot = path.join(root, 'browsers/chromium_headless_shell-1243/chrome-headless-shell-win64');
    const browser = path.join(browserRoot, 'chrome-headless-shell.exe');
    const node = path.join(root, 'runtime/node.exe');
    const manifestPath = path.join(root, 'runtime-dependency-manifest.json'), profilePath = path.join(root, 'renderer-profile.json');
    fs.mkdirSync(browserRoot, { recursive: true });
    fs.mkdirSync(path.dirname(node), { recursive: true });
    fs.copyFileSync(process.execPath, node);
    fs.copyFileSync(helper, browser);
    const fakeLibrary = path.join(root, 'runtime/fixture.dll');
    fs.copyFileSync(helper, fakeLibrary);
    const resource = path.join(browserRoot, 'resource.dat');
    fs.writeFileSync(resource, 'pinned fixture resource');
    const files = new Map();
    function add(name, body) {
      const file = path.join(root, name);
      fs.mkdirSync(path.dirname(file), { recursive: true });
      fs.writeFileSync(file, body);
      files.set(name, Buffer.from(body));
    }
    for (const name of ['cli.mjs', 'render.mjs', 'request.mjs', 'browser-context.mjs', 'artboard.bundle.js']) add(name, '// inert preflight fixture\n');
    add('node_modules/playwright-core/package.json', JSON.stringify({ name: 'playwright-core', version: '1.63.0', main: 'index.cjs' }));
    // This is deliberately a negative-test package, never a runtime artifact.
    // Reaching it proves preflight has already finished, without real services.
    add('node_modules/playwright-core/index.cjs', "require('fs').writeFileSync(require('path').join(__dirname,'../../runtime/playwright-loaded'),'1');module.exports={chromium:{launch:async()=>{throw Error('FIXTURE_STOP_AFTER_EXECUTION')}}};\n");
    add('fonts/manifest.json', '[]');
    add('fonts/sans.ttf', 'synthetic font pin');
    add('fonts/serif.ttf', 'synthetic second font pin');
    const pin = file => { const b = fs.readFileSync(file); return { path: file, sha256: sha(b), bytes: b.length }; };
    const manifest = {
      schemaVersion: 1, kind: 'actual-windows-artboard-renderer-dependencies', platform: 'win32',
      node: { version: process.version, sha256: sha(fs.readFileSync(node)) }, playwright: { version: '1.63.0' },
      browser: { version: 'Google Chrome for Testing 153.0.8010.12', executable: browser, sha256: sha(fs.readFileSync(browser)), files: [browser, resource].sort((a, b) => path.basename(a).localeCompare(path.basename(b))).map(pin) },
      linkedFiles: [pin(fakeLibrary)], observation: { method: 'actual-owned-node-and-chromium-process-modules-v1', processes: 2 },
    };
    const manifestRaw = JSON.stringify(manifest, null, 2) + '\n';
    const profile = {
      schemaVersion: 1, rendererVersion: 'orafo-artboard-canvas-v1', runtimeManifestSHA256: sha(manifestRaw),
      nodeVersion: process.version, nodeSHA256: manifest.node.sha256, browserVersion: '153.0.8010.12', browserExecutable: browser, browserSHA256: manifest.browser.sha256,
      moduleSHA256: sha(files.get('artboard.bundle.js')),
      fonts: ['sans', 'serif'].map(id => ({ id, sha256: sha(files.get(`fonts/${id}.ttf`)), path: `fonts/${id}.ttf`, ranges: [[32, 126]] })),
      files: [...files].map(([name, bytes]) => ({ path: name, sha256: sha(bytes), bytes: bytes.length })),
    };
    const profileRaw = JSON.stringify(profile, null, 2) + '\n';
    fs.writeFileSync(manifestPath, manifestRaw); fs.writeFileSync(profilePath, profileRaw);
    const producer = path.join(root, 'pin-windows-dependencies.mjs');
    fs.copyFileSync(path.join(source, 'pin-windows-dependencies.mjs'), producer);
    const browserBytes = fs.readFileSync(browser), libraryBytes = fs.readFileSync(fakeLibrary), resourceBytes = fs.readFileSync(resource);
    const markers = [path.join(root, 'runtime/tmp/browser-executed'), path.join(root, 'runtime/playwright-loaded')];
    function invoke(args = ['--verify-existing']) {
      return spawnSync(node, [producer, ...args], { encoding: 'utf8', windowsHide: true, timeout: 30000, maxBuffer: 1024 * 1024, env: { SystemRoot: process.env.SystemRoot, TEMP: os.tmpdir(), TMP: os.tmpdir() } });
    }
    function reset() {
      fs.writeFileSync(manifestPath, manifestRaw); fs.writeFileSync(profilePath, profileRaw);
      fs.writeFileSync(browser, browserBytes); fs.writeFileSync(fakeLibrary, libraryBytes); fs.writeFileSync(resource, resourceBytes);
      for (const marker of markers) fs.rmSync(marker, { force: true });
    }
    const cases = [
      ['browser executable byte drift', () => { const b = Buffer.from(browserBytes); b[b.length - 1] ^= 1; fs.writeFileSync(browser, b); }],
      ['browser resource byte drift', () => fs.appendFileSync(resource, '!')],
      ['loaded DLL byte drift', () => { const b = Buffer.from(libraryBytes); b[b.length - 1] ^= 1; fs.writeFileSync(fakeLibrary, b); }],
      ['declared DLL file missing still rejects before execution', () => fs.unlinkSync(fakeLibrary)],
      ['unknown manifest field', () => fs.writeFileSync(manifestPath, JSON.stringify({ ...manifest, unreviewed: true }))],
      ['unknown observation field', () => fs.writeFileSync(manifestPath, JSON.stringify({ ...manifest, observation: { ...manifest.observation, typo: true } }))],
      ['duplicate case-insensitive browser pin', () => fs.writeFileSync(manifestPath, JSON.stringify({ ...manifest, browser: { ...manifest.browser, files: [...manifest.browser.files, { ...manifest.browser.files[0], path: manifest.browser.files[0].path.toUpperCase() }] } }))],
      ['relative browser pin', () => fs.writeFileSync(manifestPath, JSON.stringify({ ...manifest, browser: { ...manifest.browser, files: [{ ...manifest.browser.files[0], path: 'relative.exe' }, manifest.browser.files[1]] } }))],
      ['profile traversal', () => fs.writeFileSync(profilePath, JSON.stringify({ ...profile, files: [{ path: '../outside', sha256: 'a'.repeat(64), bytes: 1 }, ...profile.files] }))],
      ['unpinned Playwright source', () => fs.appendFileSync(path.join(root, 'node_modules/playwright-core/index.cjs'), '// drift')],
      ['extra browser file', () => fs.writeFileSync(path.join(browserRoot, 'unreviewed.dat'), 'extra')],
    ];
    for (const [name, change] of cases) await t.test(name, () => {
      reset();
      change();
      const beforeManifest = fs.readFileSync(manifestPath), beforeProfile = fs.readFileSync(profilePath);
      const result = invoke();
      assert.notEqual(result.status, 0, 'changed pins must fail');
      assert.ok(markers.every(file => !fs.existsSync(file)), 'child or Playwright executed before rejection');
      assert.deepEqual(fs.readFileSync(manifestPath), beforeManifest);
      assert.deepEqual(fs.readFileSync(profilePath), beforeProfile);
      fs.rmSync(path.join(browserRoot, 'unreviewed.dat'), { force: true });
      fs.writeFileSync(path.join(root, 'node_modules/playwright-core/index.cjs'), files.get('node_modules/playwright-core/index.cjs'));
    });
    await t.test('bundle hardlink rejected before execution', () => {
      reset(); const link = path.join(root, 'linked-resource'); fs.linkSync(resource, link);
      try { const result = invoke(); assert.notEqual(result.status, 0); assert.ok(markers.every(file => !fs.existsSync(file))); }
      finally { fs.unlinkSync(link); }
    });
    await t.test('linked browser ancestor rejected before execution', () => {
      reset(); const actual = path.join(root, 'browser-junction-target'); fs.renameSync(browserRoot, actual); fs.symlinkSync(actual, browserRoot, 'junction');
      try { const result = invoke(); assert.notEqual(result.status, 0); assert.ok(markers.every(file => !fs.existsSync(file))); }
      finally { fs.rmSync(browserRoot); fs.renameSync(actual, browserRoot); }
    });
    await t.test('first pin refuses old manifest before execution', () => {
      reset(); const result = invoke([]); assert.notEqual(result.status, 0); assert.ok(markers.every(file => !fs.existsSync(file))); assert.equal(fs.readFileSync(manifestPath, 'utf8'), manifestRaw);
    });
    await t.test('first pin rejects a non-PE browser before execution', () => {
      reset(); fs.unlinkSync(manifestPath); fs.writeFileSync(browser, 'not an executable');
      const result = invoke([]); assert.notEqual(result.status, 0); assert.ok(markers.every(file => !fs.existsSync(file))); assert.ok(!fs.existsSync(manifestPath));
    });
    await t.test('valid fixture reaches execution, so zero-exec negative assertions are meaningful', () => {
      reset(); const result = invoke(); assert.notEqual(result.status, 0); assert.ok(markers.every(file => fs.existsSync(file))); assert.match(result.stderr, /FIXTURE_STOP_AFTER_EXECUTION/); assert.equal(fs.readFileSync(manifestPath, 'utf8'), manifestRaw); assert.equal(fs.readFileSync(profilePath, 'utf8'), profileRaw);
    });
  } finally { fs.rmSync(owned, { recursive: true, force: true }); }
});

test('observed subset retains the full declared DLL closure', () => {
  const first = { path: 'C:\\Windows\\System32\\first.dll', sha256: 'a'.repeat(64), bytes: 10 };
  const optional = { path: 'C:\\Windows\\System32\\optional.dll', sha256: 'b'.repeat(64), bytes: 20 };
  const declared = [first, optional], before = JSON.stringify(declared);
  assert.deepEqual(verifyObservedDLLSubset(declared, [first]), { declared: 2, observed: 1, unloaded: 1 });
  assert.equal(JSON.stringify(declared), before, 'declared pins must not be deleted or rewritten');
});

test('unlisted or changed actual DLLs remain rejected', () => {
  const first = { path: 'C:\\Windows\\System32\\first.dll', sha256: 'a'.repeat(64), bytes: 10 };
  assert.throws(() => verifyObservedDLLSubset([first], [first, { ...first, path: 'C:\\Windows\\System32\\unlisted.dll' }]), /outside the declared closure/);
  assert.throws(() => verifyObservedDLLSubset([first], [{ ...first, sha256: 'b'.repeat(64) }]), /differs from its declared pin/);
});
