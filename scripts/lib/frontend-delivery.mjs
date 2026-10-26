import { createHash, randomUUID } from 'node:crypto';
import { constants } from 'node:fs';
import { copyFile, lstat, mkdir, open, readFile, readdir, realpath, rename, rm, rmdir, unlink } from 'node:fs/promises';
import http from 'node:http';
import { isIP } from 'node:net';
import path from 'node:path';
import { createDevSessionMiddleware } from './dev-session.mjs';

const FORMAT = 1;
const MAX_FILE = 100 * 1024 * 1024;
const MAX_TOTAL = 512 * 1024 * 1024;
const MAX_FILES = 20_000;
const HASH = /^[a-f0-9]{64}$/;
const EXTENSIONS = new Set(['.html', '.js', '.mjs', '.css', '.json', '.png', '.jpg', '.jpeg', '.gif', '.webp', '.avif', '.svg', '.ico', '.woff', '.woff2', '.ttf', '.otf', '.eot', '.mp4', '.webm', '.mp3', '.wav', '.ogg', '.pdf', '.txt', '.md', '.xml', '.webmanifest', '.wasm']);
const MIME = { '.html': 'text/html; charset=utf-8', '.js': 'text/javascript; charset=utf-8', '.mjs': 'text/javascript; charset=utf-8', '.css': 'text/css; charset=utf-8', '.json': 'application/json; charset=utf-8', '.svg': 'image/svg+xml', '.png': 'image/png', '.jpg': 'image/jpeg', '.jpeg': 'image/jpeg', '.gif': 'image/gif', '.webp': 'image/webp', '.avif': 'image/avif', '.ico': 'image/x-icon', '.woff': 'font/woff', '.woff2': 'font/woff2', '.ttf': 'font/ttf', '.otf': 'font/otf', '.mp4': 'video/mp4', '.webm': 'video/webm', '.mp3': 'audio/mpeg', '.wav': 'audio/wav', '.ogg': 'audio/ogg', '.pdf': 'application/pdf', '.txt': 'text/plain; charset=utf-8', '.md': 'text/plain; charset=utf-8', '.xml': 'application/xml; charset=utf-8', '.webmanifest': 'application/manifest+json', '.wasm': 'application/wasm' };
const HOP_HEADERS = new Set(['connection', 'keep-alive', 'proxy-authenticate', 'proxy-authorization', 'te', 'trailer', 'transfer-encoding', 'upgrade', 'forwarded', 'x-forwarded-host', 'x-forwarded-proto', 'x-forwarded-for']);
const sha256 = value => createHash('sha256').update(value).digest('hex');
const encoded = value => Buffer.from(JSON.stringify(value, null, 2) + '\n');
const samePath = (a, b) => process.platform === 'win32' ? a.toLowerCase() === b.toLowerCase() : a === b;

export class DeliveryError extends Error {
  constructor(code, message) { super(message); this.code = code; }
}

function fail(code, message) { throw new DeliveryError(code, message); }

function absolute(value, label) {
  if (typeof value !== 'string' || !path.isAbsolute(value) || value.includes('\0')) fail('INVALID_PATH', label + ' must be an absolute path');
  const result = path.resolve(value);
  if (result === path.parse(result).root) fail('INVALID_PATH', label + ' cannot be a filesystem root');
  return result;
}

async function ordinary(file, kind, maximum = MAX_FILE) {
  const info = await lstat(file);
  if (info.isSymbolicLink() || (kind === 'file' ? !info.isFile() : !info.isDirectory())) fail('UNSAFE_PATH', 'Only ordinary ' + kind + ' paths are allowed');
  if (!samePath(await realpath(file), path.resolve(file))) fail('UNSAFE_PATH', 'Linked parent paths are not allowed');
  if (kind === 'file' && info.size > maximum) fail('SIZE_LIMIT', 'File exceeds its size limit');
  return info;
}

async function directoryChain(directory, create = false) {
  const target = absolute(directory, 'Directory');
  const relative = path.relative(path.parse(target).root, target);
  let current = path.parse(target).root;
  for (const part of relative.split(path.sep).filter(Boolean)) {
    current = path.join(current, part);
    try { await ordinary(current, 'directory'); }
    catch (error) {
      if (error.code !== 'ENOENT' || !create) throw error;
      try { await mkdir(current, { mode: 0o700 }); } catch (mkdirError) { if (mkdirError.code !== 'EEXIST') throw mkdirError; }
      await ordinary(current, 'directory');
    }
  }
  return target;
}

function safeAssetPath(value) {
  if (typeof value !== 'string' || !value || value.length > 1024 || value.includes('\\') || value.includes('\0') || value.startsWith('/') || /^[A-Za-z]:/.test(value)) return false;
  const parts = value.split('/');
  if (parts.some(part => !part || part === '.' || part === '..' || part.startsWith('.') || /[:<>|"*?\x00-\x1f]/.test(part) || /^(?:backend|node_modules)$/i.test(part))) return false;
  return EXTENSIONS.has(path.posix.extname(value).toLowerCase());
}

async function readOrdinary(file, maximum = MAX_FILE) {
  await ordinary(file, 'file', maximum);
  const value = await readFile(file);
  if (value.length > maximum) fail('SIZE_LIMIT', 'File exceeds its size limit');
  return value;
}

async function readJSON(file, maximum = 8 * 1024 * 1024) {
  const bytes = await readOrdinary(file, maximum);
  let value;
  try { value = JSON.parse(new TextDecoder('utf-8', { fatal: true }).decode(bytes)); }
  catch { fail('INVALID_METADATA', 'Delivery metadata must be valid UTF-8 JSON'); }
  return { value, bytes, digest: sha256(bytes) };
}

async function atomicWrite(file, bytes) {
  const temporary = path.join(path.dirname(file), '.write-' + randomUUID());
  const handle = await open(temporary, 'wx', 0o600);
  try { await handle.writeFile(bytes); await handle.sync(); }
  finally { await handle.close(); }
  try { await rename(temporary, file); }
  catch (error) { await unlink(temporary).catch(() => {}); throw error; }
}

function textField(value, label, maximum = 256) {
  if (typeof value !== 'string' || !value.trim() || value.length > maximum || /[\x00-\x1f]/.test(value)) fail('INVALID_METADATA', label + ' is missing or invalid');
  return value;
}

function loopback(host) {
  const normalized = host.toLowerCase().replace(/^\[|\]$/g, '');
  return normalized === 'localhost' || normalized === '::1' || isIP(normalized) === 4 && normalized.startsWith('127.');
}

export function apiOrigin(value) {
  let url;
  try { url = new URL(value); } catch { fail('INVALID_API', 'API must be an explicit loopback HTTP origin'); }
  if (url.protocol !== 'http:' || !loopback(url.hostname) || url.username || url.password || url.pathname !== '/' || url.search || url.hash) fail('INVALID_API', 'API must be an explicit loopback HTTP origin');
  return url.origin;
}

function identity(value) {
  if (!value || typeof value !== 'object' || value.apiPrefix !== '/api/v1' || value.migration !== 'available' || !Number.isSafeInteger(value.commandSchema) || value.commandSchema < 1 || typeof value.dirty !== 'boolean' || !/^[a-f0-9]{7,64}$/i.test(value.commit ?? '')) fail('INVALID_API_IDENTITY', 'API version or database identity is unavailable');
  return {
    release: textField(value.release, 'API release', 64),
    commit: value.commit.toLowerCase(),
    dirty: value.dirty,
    migration: value.migration,
    migrationHead: textField(value.migrationHead, 'API migration head', 256),
    commandSchema: value.commandSchema,
    apiPrefix: value.apiPrefix,
    priceCatalog: textField(value.priceCatalog, 'API price catalog', 128),
  };
}

export async function observeAPI(api, { fetchImpl = globalThis.fetch } = {}) {
  const target = apiOrigin(api);
  const response = await fetchImpl(target + '/health/version', { method: 'GET', headers: { Accept: 'application/json' }, redirect: 'error', signal: AbortSignal.timeout(8000) });
  if (!response.ok) fail('API_UNAVAILABLE', 'API identity request failed');
  let length = 0;
  const chunks = [];
  for await (const chunk of response.body) {
    length += chunk.length;
    if (length > 64 * 1024) fail('INVALID_API_IDENTITY', 'API version response is too large');
    chunks.push(chunk);
  }
  let value;
  try { value = JSON.parse(Buffer.concat(chunks).toString('utf8')); } catch { fail('INVALID_API_IDENTITY', 'API version response is invalid'); }
  const observed = { target, identity: identity(value) };
  return { ...observed, digest: sha256(encoded(observed)) };
}

function checkedAPI(value) {
  if (!value || typeof value !== 'object' || !HASH.test(value.digest ?? '')) fail('INVALID_METADATA', 'Missing API binding');
  const body = { target: apiOrigin(value.target), identity: identity(value.identity) };
  if (sha256(encoded(body)) !== value.digest) fail('INVALID_METADATA', 'API binding digest does not match');
  return { ...body, digest: value.digest };
}

async function scanDist(dist, withBytes = false) {
  await ordinary(dist, 'directory');
  const files = [];
  let total = 0;
  async function walk(directory, prefix = '') {
    const entries = await readdir(directory, { withFileTypes: true });
    entries.sort((a, b) => a.name.localeCompare(b.name, 'en'));
    for (const entry of entries) {
      const relative = prefix + entry.name;
      const full = path.join(directory, entry.name);
      if (entry.isSymbolicLink()) fail('UNSAFE_DIST', 'Built files cannot contain links');
      if (entry.isDirectory()) {
        if (!safeAssetPath(relative + '/probe.js')) fail('UNSAFE_DIST', 'Built directory name is not allowed');
        await ordinary(full, 'directory');
        await walk(full, relative + '/');
      } else {
        if (!entry.isFile() || !safeAssetPath(relative)) fail('UNSAFE_DIST', 'Built file name or type is not allowed: ' + relative);
        const bytes = await readOrdinary(full);
        total += bytes.length;
        if (total > MAX_TOTAL || files.length >= MAX_FILES) fail('SIZE_LIMIT', 'Built frontend exceeds its size limit');
        files.push({ path: relative, size: bytes.length, sha256: sha256(bytes), ...(withBytes ? { bytes } : {}) });
      }
    }
  }
  await walk(dist);
  if (!files.some(file => file.path === 'index.html')) fail('INVALID_DIST', 'Built frontend has no index.html');
  return files.sort((a, b) => a.path.localeCompare(b.path, 'en'));
}

function inventory(files) { return files.map(({ path: name, size, sha256: digest }) => ({ path: name, size, sha256: digest })); }

// Built indexes use ordinary HTML attributes. Parse their complete start tags
// rather than letting a quoted-value regex skip browser-valid unquoted URLs or
// choose a different duplicate attribute from the browser's first occurrence.
function indexAssetReferences(html) {
  const references = [], whitespace = character => character !== undefined && /[\t\n\f\r ]/.test(character);
  if (html.includes('\0')) fail('INVALID_DIST', 'Index contains an ambiguous HTML character');
  for (const tag of html.matchAll(/<(script|link|base)(?=[\t\n\f\r />])/gi)) {
    if (tag[1].toLowerCase() === 'base') fail('INVALID_DIST', 'Index cannot replace the bundled document base');
    let position = tag.index + tag[0].length, closed = false, count = 0;
    const seen = new Set();
    while (position < html.length) {
      while (whitespace(html[position])) position++;
      if (html[position] === '>') { closed = true; break; }
      if (html[position] === '/' && html[position + 1] === '>') { closed = true; break; }
      if (++count > 128 || !/[A-Za-z_:]/.test(html[position] ?? '')) fail('INVALID_DIST', 'Invalid index asset attribute');
      const start = position++;
      while (/[A-Za-z0-9_.:-]/.test(html[position] ?? '')) position++;
      const attribute = html.slice(start, position).toLowerCase();
      while (whitespace(html[position])) position++;
      let value;
      if (html[position] === '=') {
        position++; while (whitespace(html[position])) position++;
        const quote = html[position];
        if (quote === '"' || quote === "'") {
          const end = html.indexOf(quote, ++position);
          if (end < 0) fail('INVALID_DIST', 'Unclosed index asset attribute');
          value = html.slice(position, end); position = end + 1;
          if (!whitespace(html[position]) && html[position] !== '>' && html[position] !== '/') fail('INVALID_DIST', 'Ambiguous index asset attributes');
        } else {
          const start = position;
          while (position < html.length && !whitespace(html[position]) && html[position] !== '>') {
            if (/["'`=<>]/.test(html[position])) fail('INVALID_DIST', 'Invalid unquoted index asset attribute');
            position++;
          }
          value = html.slice(start, position);
          if (!value) fail('INVALID_DIST', 'Missing index asset attribute value');
        }
      }
      if (attribute === 'src' || attribute === 'href' || attribute === 'xlink:href') {
        if (seen.has(attribute) || !value || value.includes('&')) fail('INVALID_DIST', 'Duplicate, missing or encoded index asset reference');
        seen.add(attribute); references.push(value);
      }
    }
    if (!closed) fail('INVALID_DIST', 'Unclosed index asset tag');
  }
  return references;
}

function checkIndex(bytes, files) {
  if (bytes.length > 2 * 1024 * 1024) fail('INVALID_DIST', 'index.html is too large');
  let html;
  try { html = new TextDecoder('utf-8', { fatal: true }).decode(bytes); } catch { fail('INVALID_DIST', 'index.html is not valid UTF-8'); }
  const available = new Set(files.map(file => file.path));
  for (const reference of indexAssetReferences(html)) {
    let url;
    try { url = new URL(reference, 'http://delivery.invalid/'); } catch { fail('INVALID_DIST', 'Invalid index asset reference'); }
    if (url.origin !== 'http://delivery.invalid') fail('INVALID_DIST', 'Index scripts and styles must use bundled same-origin assets');
    let name;
    try { name = decodeURIComponent(url.pathname).slice(1); } catch { fail('INVALID_DIST', 'Invalid index asset encoding'); }
    if (!available.has(name)) fail('INVALID_DIST', 'Index references a missing asset: ' + name);
  }
}

async function ensureStore(root) {
  await directoryChain(root, true);
  for (const child of ['releases', 'objects', 'receipts', 'history', 'staging']) await directoryChain(path.join(root, child), true);
}

async function installObject(root, digest, source) {
  const destination = path.join(root, 'objects', digest);
  try {
    const existing = await readOrdinary(destination);
    if (sha256(existing) !== digest) fail('CORRUPT_OBJECT', 'Stored frontend object has changed');
    return;
  } catch (error) { if (error.code !== 'ENOENT') throw error; }
  try { await copyFile(source, destination, constants.COPYFILE_EXCL); }
  catch (error) { if (error.code !== 'EEXIST') throw error; }
  const installed = await readOrdinary(destination);
  if (sha256(installed) !== digest) fail('CORRUPT_OBJECT', 'Frontend object copy failed verification');
}

export async function prepareRelease({ root, dist, api, source, label = source, fetchImpl } = {}) {
  root = absolute(root, 'Delivery root');
  dist = absolute(dist, 'Built frontend');
  const relativeRoot = path.relative(dist, root);
  if (relativeRoot === '' || !path.isAbsolute(relativeRoot) && relativeRoot !== '..' && !relativeRoot.startsWith('..' + path.sep)) fail('OVERLAPPING_PATHS', 'Delivery root must be outside the read-only built frontend');
  textField(source, 'Source revision or frozen input identity');
  textField(label, 'Release label');
  await directoryChain(dist);
  const binding = await observeAPI(api, { fetchImpl });
  const files = await scanDist(dist, true);
  checkIndex(files.find(file => file.path === 'index.html').bytes, files);
  await ensureStore(root);
  const staging = path.join(root, 'staging', randomUUID());
  await mkdir(staging, { mode: 0o700 });
  try {
    await mkdir(path.join(staging, 'files'), { mode: 0o700 });
    for (const file of files) {
      const target = path.join(staging, 'files', ...file.path.split('/'));
      await directoryChain(path.dirname(target), true);
      const handle = await open(target, 'wx', 0o600);
      try { await handle.writeFile(file.bytes); } finally { await handle.close(); }
    }
    if (JSON.stringify(inventory(await scanDist(dist))) !== JSON.stringify(inventory(files))) fail('DIST_CHANGED', 'Built frontend changed while preparing; publish was not attempted');
    const manifest = { format: FORMAT, source, label, preparedAt: new Date().toISOString(), api: binding, files: inventory(files) };
    const bytes = encoded(manifest);
    const release = sha256(bytes);
    await atomicWrite(path.join(staging, 'manifest.json'), bytes);
    const destination = path.join(root, 'releases', release);
    await rename(staging, destination);
    return { prepared: true, release, manifestSHA256: release, source, api: binding, fileCount: files.length, totalBytes: files.reduce((sum, file) => sum + file.size, 0), published: false };
  } finally {
    // staging is an owned UUID child, never a caller-supplied deletion target.
    await rm(staging, { recursive: true, force: true }).catch(() => {});
  }
}

async function readRelease(root, release, verify = false) {
  if (!HASH.test(release ?? '')) fail('INVALID_RELEASE', 'Release must be its 64-character manifest SHA256');
  const directory = path.join(root, 'releases', release);
  await directoryChain(directory);
  const parsed = await readJSON(path.join(directory, 'manifest.json'));
  const manifest = parsed.value;
  if (parsed.digest !== release || manifest.format !== FORMAT || !Array.isArray(manifest.files) || !manifest.files.length || manifest.files.length > MAX_FILES) fail('INVALID_RELEASE', 'Release manifest digest or format does not match');
  textField(manifest.source, 'Source identity');
  textField(manifest.label, 'Release label');
  checkedAPI(manifest.api);
  const names = new Set();
  let total = 0;
  for (const file of manifest.files) {
    if (!safeAssetPath(file.path) || names.has(file.path) || !HASH.test(file.sha256 ?? '') || !Number.isSafeInteger(file.size) || file.size < 0 || file.size > MAX_FILE) fail('INVALID_RELEASE', 'Release file inventory is invalid');
    names.add(file.path);
    total += file.size;
    if (total > MAX_TOTAL) fail('SIZE_LIMIT', 'Release is too large');
    if (verify) {
      const bytes = await readOrdinary(path.join(directory, 'files', ...file.path.split('/')));
      if (bytes.length !== file.size || sha256(bytes) !== file.sha256) fail('RELEASE_CHANGED', 'Prepared frontend files changed; current release remains unchanged');
    }
  }
  if (!names.has('index.html')) fail('INVALID_RELEASE', 'Release has no index');
  if (verify) checkIndex(await readOrdinary(path.join(directory, 'files', 'index.html')), manifest.files);
  return { directory, manifest };
}

async function readCurrent(root) {
  try {
    const parsed = await readJSON(path.join(root, 'current.json'));
    const value = parsed.value;
    if (value.format !== FORMAT || !HASH.test(value.release ?? '') || !value.assets || typeof value.assets !== 'object' || Array.isArray(value.assets)) fail('INVALID_CURRENT', 'Current release pointer is invalid');
    checkedAPI(value.api);
    for (const [name, digest] of Object.entries(value.assets)) if (!name.startsWith('assets/') || !safeAssetPath(name) || !HASH.test(digest)) fail('INVALID_CURRENT', 'Retained asset inventory is invalid');
    return parsed;
  } catch (error) {
    if (error.code === 'ENOENT') return { value: null, bytes: null, digest: 'none' };
    throw error;
  }
}

/** A lock is never stolen automatically, including after a crashed publisher. */
export async function acquirePublicationLock(root) {
  root = await directoryChain(absolute(root, 'Delivery root'));
  const directory = path.join(root, 'publish.lock');
  try { await mkdir(directory, { mode: 0o700 }); }
  catch (error) {
    if (error.code === 'EEXIST') fail('DELIVERY_LOCKED', 'Another publication holds the delivery lock; inspect status before retrying');
    throw error;
  }
  const owner = { format: FORMAT, pid: process.pid, nonce: randomUUID(), createdAt: new Date().toISOString() };
  try { await atomicWrite(path.join(directory, 'owner.json'), encoded(owner)); }
  catch (error) { await rm(directory, { recursive: true, force: true }).catch(() => {}); throw error; }
  let released = false;
  return async () => {
    if (released) return;
    const saved = await readJSON(path.join(directory, 'owner.json'), 16 * 1024);
    if (saved.value.nonce !== owner.nonce) fail('LOCK_CHANGED', 'Publication lock ownership changed');
    await unlink(path.join(directory, 'owner.json'));
    await rmdir(directory);
    released = true;
  };
}

export async function deliveryStatus({ root, api, fetchImpl } = {}) {
  root = absolute(root, 'Delivery root');
  let current;
  try { await directoryChain(root); current = await readCurrent(root); }
  catch (error) { if (error.code !== 'ENOENT') throw error; current = { value: null, digest: 'none' }; }
  let lock = null;
  try {
    await ordinary(path.join(root, 'publish.lock'), 'directory');
    lock = { state: 'acquiring-or-incomplete' };
    try {
      const saved = await readJSON(path.join(root, 'publish.lock', 'owner.json'), 16 * 1024);
      lock = { state: 'held', pid: saved.value.pid, createdAt: saved.value.createdAt };
    } catch (error) { if (error.code !== 'ENOENT') throw error; }
  } catch (error) { if (error.code !== 'ENOENT') throw error; }
  const observed = api ? await observeAPI(api, { fetchImpl }) : null;
  const release = current.value ? (await readRelease(root, current.value.release)).manifest : null;
  return { format: FORMAT, published: Boolean(current.value), currentDigest: current.digest, release: current.value?.release ?? null, source: release?.source ?? null, label: release?.label ?? null, publishedAt: current.value?.publishedAt ?? null, api: current.value?.api ?? null, apiMatches: observed ? observed.digest === current.value?.api.digest : null, observedAPI: observed, retainedAssetCount: Object.keys(current.value?.assets ?? {}).length, lock };
}

export async function publishRelease({ root, release, expected, api, fetchImpl } = {}) {
  root = await directoryChain(absolute(root, 'Delivery root'));
  if (expected !== 'none' && !HASH.test(expected ?? '')) fail('EXPECTED_REQUIRED', 'Publish requires an explicit current digest, or none for the first release');
  const unlock = await acquirePublicationLock(root);
  let committed = false;
  try {
    const current = await readCurrent(root);
    if (current.digest !== expected) fail('STALE_CURRENT', 'Current frontend changed; review the new baseline before publishing');
    const candidate = await readRelease(root, release, true);
    const observed = await observeAPI(api, { fetchImpl });
    if (observed.digest !== candidate.manifest.api.digest) fail('API_IDENTITY_CHANGED', 'API identity differs from the prepared release; prepare and verify again');
    const assets = { ...(current.value?.assets ?? {}) };
    for (const file of candidate.manifest.files) {
      if (file.path.startsWith('assets/')) {
        if (Object.hasOwn(assets, file.path) && assets[file.path] !== file.sha256) fail('ASSET_COLLISION', 'A retained asset path has different bytes; use content-hashed asset names');
        assets[file.path] = file.sha256;
      }
    }
    const previous = current.value ? await readRelease(root, current.value.release) : null;
    if (previous && current.value.api.digest !== candidate.manifest.api.digest) fail('API_IDENTITY_CHANGED', 'Current frontend is bound to another API identity; explicit runtime reconciliation is required');
    for (const file of candidate.manifest.files) await installObject(root, file.sha256, path.join(candidate.directory, 'files', ...file.path.split('/')));
    for (const digest of new Set(Object.values(assets))) if (sha256(await readOrdinary(path.join(root, 'objects', digest))) !== digest) fail('CORRUPT_OBJECT', 'A retained asset is missing or changed');
    // Recheck the pointer and API while holding the lock, immediately before commit.
    if ((await readCurrent(root)).digest !== expected) fail('STALE_CURRENT', 'Current frontend changed before publication');
    if ((await observeAPI(api, { fetchImpl })).digest !== observed.digest) fail('API_IDENTITY_CHANGED', 'API identity changed before publication');
    const publishedAt = new Date().toISOString();
    const pointer = { format: FORMAT, release, source: candidate.manifest.source, publishedAt, previousDigest: expected, api: observed, assets: Object.fromEntries(Object.entries(assets).sort(([a], [b]) => a.localeCompare(b, 'en'))) };
    const pointerBytes = encoded(pointer);
    const currentDigest = sha256(pointerBytes);
    const receipt = { format: FORMAT, release, source: candidate.manifest.source, publishedAt, expectedCurrentDigest: expected, currentDigest, api: observed, fileCount: candidate.manifest.files.length, retainedAssetCount: Object.keys(assets).length, previousAssetsPreserved: true };
    // A receipt is authoritative only when current/history references its digest.
    await atomicWrite(path.join(root, 'receipts', currentDigest + '.json'), encoded(receipt));
    if (current.bytes) await atomicWrite(path.join(root, 'history', current.digest + '.json'), current.bytes);
    await atomicWrite(path.join(root, 'current.json'), pointerBytes);
    committed = true;
    return { ...receipt, published: true, receipt: path.join(root, 'receipts', currentDigest + '.json') };
  } finally {
    try { await unlock(); }
    catch (error) {
      // A committed pointer must never be reported as an uncommitted failure.
      if (!committed) throw error;
      process.stderr.write('Frontend published, but its publication lock needs inspection: ' + error.code + '\n');
    }
  }
}

function reply(res, status, body) {
  res.writeHead(status, { 'Content-Type': 'application/json; charset=utf-8', 'Cache-Control': 'no-store', 'X-Content-Type-Options': 'nosniff' });
  res.end(JSON.stringify(body));
}

function requestPath(raw) {
  if (typeof raw !== 'string' || !raw.startsWith('/') || raw.startsWith('//') || raw.includes('\\') || /[\x00-\x1f]/.test(raw)) fail('INVALID_REQUEST_PATH', 'Invalid request path');
  const pathname = raw.split('?')[0];
  let decoded;
  try { decoded = decodeURIComponent(pathname); } catch { fail('INVALID_REQUEST_PATH', 'Invalid URL encoding'); }
  if (decoded.includes('\\') || decoded.includes('\0') || decoded.split('/').some(part => part === '.' || part === '..' || part.startsWith('.'))) fail('INVALID_REQUEST_PATH', 'Private and traversal paths are not served');
  return decoded.slice(1);
}

function requestOrigin(req) {
  const remote = req.socket.remoteAddress?.replace(/^::ffff:/, '');
  if (!remote || !(remote === '::1' || isIP(remote) === 4 && remote.startsWith('127.'))) fail('LOCAL_ONLY', 'Frontend delivery is loopback-only');
  let origin;
  try { origin = new URL('http://' + req.headers.host); } catch { fail('INVALID_HOST', 'Invalid local host'); }
  if (!loopback(origin.hostname) || origin.username || origin.password || origin.pathname !== '/' || origin.search || origin.hash || Number(origin.port || 80) !== req.socket.localPort) fail('INVALID_HOST', 'Only the local frontend origin is allowed');
  if (req.headers.origin && req.headers.origin !== origin.origin) fail('ORIGIN_MISMATCH', 'Cross-origin requests are not allowed');
  return origin.origin;
}

function filteredHeaders(headers) {
  const connection = typeof headers.connection === 'string' ? headers.connection.split(',').map(name => name.trim().toLowerCase()) : [];
  return Object.fromEntries(Object.entries(headers).filter(([name]) => !HOP_HEADERS.has(name.toLowerCase()) && !connection.includes(name.toLowerCase())));
}

function proxy(req, res, target) {
  const upstream = http.request(target + req.url, { method: req.method, headers: filteredHeaders(req.headers), timeout: 300_000 }, response => {
    res.writeHead(response.statusCode ?? 502, filteredHeaders(response.headers));
    response.pipe(res);
    response.on('error', () => res.destroy());
  });
  upstream.on('timeout', () => upstream.destroy(new Error('API request timed out')));
  upstream.on('error', () => { if (!res.headersSent) reply(res, 502, { code: 'API_PROXY_UNAVAILABLE' }); else res.destroy(); });
  req.on('aborted', () => upstream.destroy());
  res.on('close', () => { if (!res.writableEnded) upstream.destroy(); });
  req.pipe(upstream);
}

/** Creates an unbound loopback-only static/proxy server; callers choose the port. */
export async function createDeliveryServer({ root, api, host = '127.0.0.1', credentialPath, fetchImpl, identityCacheMs = 1000 } = {}) {
  root = await directoryChain(absolute(root, 'Delivery root'));
  const target = apiOrigin(api);
  if (!loopback(host)) fail('LOCAL_ONLY', 'Frontend delivery may bind only to a loopback host');
  const initial = await readCurrent(root);
  if (!initial.value) fail('NO_CURRENT_RELEASE', 'Publish a verified frontend before serving');
  const observed = await observeAPI(target, { fetchImpl });
  if (observed.digest !== initial.value.api.digest) fail('API_IDENTITY_CHANGED', 'Current frontend is bound to another API identity');
  if (credentialPath) {
    credentialPath = absolute(credentialPath, 'Existing development login file');
    await readOrdinary(credentialPath, 16 * 1024);
  }
  const devSession = credentialPath ? createDevSessionMiddleware({ enabled: true, apiTarget: target, credentialPath, fetchImpl }) : null;
  let cache = { digest: observed.digest, checkedAt: Date.now() };
  let pendingCheck = null;
  async function binding(pointer, fresh = false) {
    if (pointer.api.target !== target) fail('API_IDENTITY_CHANGED', 'Frontend API target changed');
    if (!fresh && cache.digest === pointer.api.digest && Date.now() - cache.checkedAt < identityCacheMs) return;
    // A mutation must observe identity after its own arrival, independently of
    // cached or already-running read checks. A failed check never forwards it.
    const current = fresh ? await observeAPI(target, { fetchImpl })
      : await (pendingCheck ??= observeAPI(target, { fetchImpl }).finally(() => { pendingCheck = null; }));
    cache = { digest: current.digest, checkedAt: Date.now() };
    if (current.digest !== pointer.api.digest) fail('API_IDENTITY_CHANGED', 'Frontend API identity changed');
  }
  const server = http.createServer(async (req, res) => {
    try {
      requestOrigin(req);
      const name = requestPath(req.url);
      const current = await readCurrent(root);
      if (!current.value) fail('NO_CURRENT_RELEASE', 'No frontend is published');
      const isAPI = name === 'api/v1' || name.startsWith('api/v1/') || name === 'health' || name.startsWith('health/');
      if (isAPI || !name.startsWith('assets/')) await binding(current.value, !['GET', 'HEAD'].includes(req.method));
      if (name === '__orafo/frontend-delivery') {
        if (!['GET', 'HEAD'].includes(req.method)) { reply(res, 405, { code: 'METHOD_NOT_ALLOWED' }); return; }
        reply(res, 200, { format: FORMAT, currentDigest: current.digest, release: current.value.release, source: current.value.source, publishedAt: current.value.publishedAt, apiDigest: current.value.api.digest });
        return;
      }
      if (name === '__orafo/dev-session' && devSession) { await devSession(req, res, () => reply(res, 404, { code: 'NOT_FOUND' })); return; }
      if (isAPI) { proxy(req, res, target); return; }
      if (!['GET', 'HEAD'].includes(req.method)) { reply(res, 405, { code: 'METHOD_NOT_ALLOWED' }); return; }
      const release = await readRelease(root, current.value.release);
      let file = release.manifest.files.find(item => item.path === name);
      if (!file && name.startsWith('assets/') && Object.hasOwn(current.value.assets, name)) file = { path: name, sha256: current.value.assets[name] };
      if (!file && (name === '' || !path.posix.extname(name) && (req.headers.accept ?? '').includes('text/html'))) file = release.manifest.files.find(item => item.path === 'index.html');
      if (!file) { reply(res, 404, { code: 'NOT_FOUND' }); return; }
      const stored = path.join(root, 'objects', file.sha256);
      const bytes = await readOrdinary(stored);
      if (sha256(bytes) !== file.sha256) fail('CORRUPT_OBJECT', 'Published frontend file changed');
      const immutable = file.path.startsWith('assets/');
      res.writeHead(200, { 'Content-Type': MIME[path.posix.extname(file.path).toLowerCase()] ?? 'application/octet-stream', 'Content-Length': bytes.length, 'Cache-Control': immutable ? 'public, max-age=31536000, immutable' : 'no-store', ETag: '"' + file.sha256 + '"', 'X-Content-Type-Options': 'nosniff', 'Referrer-Policy': 'same-origin' });
      if (req.method === 'HEAD') { res.end(); return; }
      res.end(bytes);
    } catch (error) {
      if (res.headersSent) { res.destroy(); return; }
      const forbidden = ['LOCAL_ONLY', 'INVALID_HOST', 'ORIGIN_MISMATCH', 'INVALID_REQUEST_PATH'].includes(error.code);
      reply(res, forbidden ? 403 : 503, { code: error instanceof DeliveryError ? error.code : 'FRONTEND_UNAVAILABLE' });
    }
  });
  server.on('upgrade', (_req, socket) => socket.destroy());
  return server;
}
