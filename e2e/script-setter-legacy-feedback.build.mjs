import crypto from 'node:crypto';
import fs from 'node:fs';
import path from 'node:path';
import { fileURLToPath } from 'node:url';

const directory = path.dirname(fileURLToPath(import.meta.url));
export const projectRoot = path.resolve(directory, '..');
export const requiredFiles = [
  'web/components/canvas/script-setter.tsx',
  'web/components/canvas/node-prompt.tsx',
  'web/components/workbench.tsx',
];
const sha256 = bytes => crypto.createHash('sha256').update(bytes).digest('hex');
const inside = (root, file) => {
  const relative = path.relative(root, path.resolve(file));
  return relative === '' || (!relative.startsWith('..' + path.sep) && relative !== '..' && !path.isAbsolute(relative));
};

function explicitDirectory(name) {
  const value = process.env[name]?.trim();
  if (!value) throw new Error(`${name} must explicitly name an existing owned source directory; there is no canonical fallback.`);
  const resolved = fs.realpathSync(path.resolve(value));
  if (!fs.statSync(resolved).isDirectory()) throw new Error(`${name} is not a directory.`);
  return resolved;
}

// Pure read-only guards shared by the build, server and actual-candidate preflight tests.
export function loadLegacyFixture(options = {}) {
  const phase = options.phase ?? process.env.ORAFO_LEGACY_SETTER_PHASE ?? 'green';
  if (!['red', 'green'].includes(phase)) throw new Error('ORAFO_LEGACY_SETTER_PHASE must be red or green.');
  const source = explicitDirectory('ORAFO_LEGACY_SETTER_SOURCE');
  const candidate = explicitDirectory('ORAFO_LEGACY_SETTER_CANDIDATE');
  if (source === candidate) throw new Error('The immutable source and guarded candidate must be separate directories.');
  for (const relative of ['web/app/main.tsx', 'web/app/globals.css']) {
    if (!fs.statSync(path.join(source, relative)).isFile()) throw new Error(`The immutable source must be complete: ${relative}`);
  }
  const manifestPath = path.resolve(process.env.ORAFO_LEGACY_SETTER_MANIFEST?.trim()
    || path.join(projectRoot, 'deploy/frontend-overlays/R-1028-01-legacy-confirm-feedback.json'));
  const manifestBytes = fs.readFileSync(manifestPath);
  const manifest = JSON.parse(manifestBytes.toString('utf8'));
  // The explicit optional override also accepts the preserved local patched-three-source report.
  const files = Array.isArray(manifest) ? manifest : manifest.files;
  if (!Array.isArray(files) || files.length !== requiredFiles.length) throw new Error('The feedback manifest must contain exactly the three guarded source files.');
  const seen = new Set();
  const hashes = files.map(entry => {
    if (!entry || !requiredFiles.includes(entry.path) || seen.has(entry.path)) throw new Error('Unexpected or duplicate feedback manifest path.');
    seen.add(entry.path);
    const before = entry.oldSHA256 ?? entry.before;
    const after = entry.newSHA256 ?? entry.after;
    if (!/^[a-f0-9]{64}$/.test(before ?? '') || !/^[a-f0-9]{64}$/.test(after ?? '')) throw new Error(`Missing raw before/after SHA256: ${entry.path}`);
    const originalBytes = fs.readFileSync(path.join(source, entry.path));
    if (sha256(originalBytes) !== before) throw new Error(`Immutable source raw SHA256 mismatch: ${entry.path}`);
    if (phase === 'green') {
      const candidateBytes = fs.readFileSync(path.join(candidate, entry.path));
      if (sha256(candidateBytes) !== after) throw new Error(`Guarded candidate raw SHA256 mismatch: ${entry.path}`);
      const expectedBytes = entry.newBytes ?? entry.bytes;
      if (expectedBytes !== undefined && candidateBytes.length !== expectedBytes) throw new Error(`Guarded candidate byte count mismatch: ${entry.path}`);
    }
    return { path: entry.path, before, after };
  });
  const outputRoot = path.join(projectRoot, '.local/script-setter-legacy-feedback');
  return {
    phase, source, candidate, hashes, manifestPath, manifestSHA256: sha256(manifestBytes), outputRoot,
    active: phase === 'green' ? candidate : source,
    buildDirectory: path.join(outputRoot, 'build-' + phase),
    htmlPath: 'e2e/script-setter-legacy-feedback.fixture.html',
  };
}

export async function buildLegacyFixture() {
  const fixture = loadLegacyFixture();
  const { build } = await import('vite');
  const { default: react } = await import('@vitejs/plugin-react');
  const fixturePath = path.join(directory, 'script-setter-legacy-feedback.fixture.tsx');
  const nodePrompt = path.join(fixture.active, 'web/components/canvas/node-prompt.tsx');
  const setter = path.join(fixture.active, 'web/components/canvas/script-setter.tsx');
  await build({
    configFile: false, envDir: false, root: projectRoot, publicDir: false,
    cacheDir: path.join(fixture.outputRoot, 'vite-cache-' + fixture.phase),
    define: { 'process.env.NODE_ENV': JSON.stringify('development') },
    plugins: [{
      name: 'immutable-v1-relative-dependencies', enforce: 'pre',
      async resolveId(id, importer) {
        if (!importer || id.startsWith('\0')) return;
        const from = importer.split('?')[0];
        if (id.startsWith('.') && inside(fixture.candidate, from)) {
          // Keep the exact patched Setter when an old NodePrompt imports it relatively.
          if (path.resolve(from) === path.resolve(nodePrompt) && /^\.\/script-setter(?:\.tsx)?$/.test(id)) return setter;
          return this.resolve(id, path.join(fixture.source, path.relative(fixture.candidate, from)), { skipSelf: true });
        }
        if ((inside(fixture.source, from) || inside(fixture.candidate, from))
          && !id.startsWith('.') && !path.isAbsolute(id) && !id.startsWith('@/')) {
          return this.resolve(id, fixturePath, { skipSelf: true });
        }
      },
      load(id) {
        if (inside(path.join(projectRoot, 'web'), id.split('?')[0])) throw new Error(`Canonical Web fallback is forbidden: ${id}`);
      },
    }, react()],
    resolve: { alias: [
      { find: /^@legacy-setter\/node-prompt$/, replacement: nodePrompt },
      { find: /^@\/components\/canvas\/script-setter(?:\.tsx)?$/, replacement: setter },
      { find: /^@\//, replacement: path.join(fixture.source, 'web') + '/' },
    ] },
    build: {
      outDir: fixture.buildDirectory, emptyOutDir: false,
      rollupOptions: { input: path.join(directory, 'script-setter-legacy-feedback.fixture.html') },
    },
  });
  // Detect a source/candidate mutation during compilation before serving any test page.
  const after = loadLegacyFixture();
  if (after.manifestSHA256 !== fixture.manifestSHA256 || after.source !== fixture.source || after.candidate !== fixture.candidate || after.phase !== fixture.phase) {
    throw new Error('Feedback fixture inputs changed during the build.');
  }
  fs.writeFileSync(path.join(fixture.buildDirectory, 'legacy-fixture-build.json'), JSON.stringify({
    phase: fixture.phase, source: fixture.source, candidate: fixture.candidate,
    manifestSHA256: fixture.manifestSHA256, hashes: fixture.hashes,
  }, null, 2) + '\n');
  return fixture;
}

if (process.argv[1] && path.resolve(process.argv[1]) === fileURLToPath(import.meta.url)) await buildLegacyFixture();
