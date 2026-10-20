import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';
import assert from 'node:assert/strict';

const root = path.resolve(import.meta.dirname, '..');
const source = path.join(root, '.local/backend-build-graphic-release-union-20261011-v3');
const target = path.join(root, 'backend');
const output = path.join(root, 'evidence/go-backend-recovery-20261013-v1');
const staging = path.join(root, '.local/go-backend-recovery-20261013-v1');
const hash = bytes => crypto.createHash('sha256').update(bytes).digest('hex');
const manifestBytes = fs.readFileSync(path.join(source, 'source-manifest.json'));
assert.equal(hash(manifestBytes), '869d9fac8365a3e2e2e7fd4682ffd7c96988615c37bf44694178183da3d8b53d');
const manifest = JSON.parse(manifestBytes);
assert.equal(manifest.files.length, 1928);
assert.equal(new Set(manifest.files.map(f => f.path)).size, 1928);
assert(!fs.existsSync(target), 'Never overwrite an existing backend');
assert(!fs.existsSync(staging), 'Never overwrite an earlier recovery');
assert(!fs.existsSync(output), 'Keep earlier recovery evidence');

for (const file of manifest.files) {
  assert(!path.isAbsolute(file.path) && !file.path.includes('\\'));
  assert(file.path.split('/').every(part => part && part !== '.' && part !== '..'));
  assert(!/(^|\/)(\.env(?:\..*)?|.*\.cookie)$/.test(file.path));
  const filePath = path.join(source, file.path);
  assert(fs.lstatSync(filePath).isFile() && !fs.lstatSync(filePath).isSymbolicLink());
  const bytes = fs.readFileSync(filePath);
  assert.equal(bytes.length, file.bytes, file.path);
  assert.equal(hash(bytes), file.sha256, file.path);
}

fs.mkdirSync(staging);
for (const file of manifest.files) {
  const destination = path.join(staging, file.path);
  fs.mkdirSync(path.dirname(destination), { recursive: true });
  fs.copyFileSync(path.join(source, file.path), destination, fs.constants.COPYFILE_EXCL);
  assert.equal(hash(fs.readFileSync(destination)), file.sha256, file.path);
}
fs.writeFileSync(path.join(staging, 'source-manifest.json'), manifestBytes, { flag: 'wx' });
assert(!fs.existsSync(target));
fs.renameSync(staging, target);
for (const file of manifest.files) assert.equal(hash(fs.readFileSync(path.join(target, file.path))), file.sha256);
const result = {
  restored: true,
  timestamp: new Date().toISOString(),
  source: path.relative(root, source).replaceAll('\\', '/'),
  destination: 'backend',
  sourceManifestSHA256: hash(manifestBytes),
  sourceFiles: manifest.files.length,
  goFiles: manifest.files.filter(f => f.path.endsWith('.go')).length,
  allSourceHashesMatch: true,
  sourceCopyPreserved: true,
  existingWebServerAndDataModified: false,
  serviceStarted: false,
  featureWorkCopiesMerged: false,
  currentBuildVerified: false,
};
fs.mkdirSync(output);
fs.writeFileSync(path.join(output, 'recovery.json'), JSON.stringify(result, null, 2) + '\n', { flag: 'wx' });
console.log(JSON.stringify(result));
