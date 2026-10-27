import { readFile, readdir, writeFile } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import { join } from 'node:path';
import { brotliCompressSync, constants } from 'node:zlib';
import { buildCatalog } from '../packages/cli/src/catalog.mjs';
import { canonicalCatalogText, catalogTextSha256, replaceCatalogBundle } from './lib/cli-catalog-text.mjs';
import { inspectRegisteredGoRoutes, routeProbeSourceFingerprint } from './lib/cli-route-probe.mjs';

const root = fileURLToPath(new URL('../', import.meta.url));
const backend = join(root, 'backend');
const initialSource = await routeProbeSourceFingerprint(backend);
const specText = canonicalCatalogText(await readFile(join(root, 'backend/openapi.json'), 'utf8'));
const spec = JSON.parse(specText);

// Walk the actual assembled Chi routers, including computed routes, instead of
// treating a regex match or an OpenAPI entry as proof of route registration.
// Constructors register handlers only: no database, provider, HTTP or Temporal
// operation is executed by this inspection command. A stable source path lets
// Go reuse its compiled dependencies. Cold compilation has its own bounded
// preparation phase; the original 120-second budget applies only to enumeration.
const { registeredRoutes, sourceFingerprint } = await inspectRegisteredGoRoutes({
  backend,
  onStage: stage => console.error(stage === 'compile' ? 'Preparing Go route inspection binary (maximum 10 minutes).' : 'Inspecting actual registered Go routes (maximum 120 seconds).'),
});
if (sourceFingerprint !== initialSource) throw new Error('Catalog sources changed before route inspection; retry from stable sources.');
const directory = join(root, 'backend/internal/harness');
const files = (await readdir(directory)).filter((name) => name.endsWith('.go') && !name.endsWith('_test.go')).sort();
const runtimeSources = [];
for (const file of files) {
  const text = await readFile(join(directory, file), 'utf8');
  runtimeSources.push(`${file}\n${text}`);
}
if (await routeProbeSourceFingerprint(backend) !== initialSource) throw new Error('Catalog sources changed while collecting source hashes; retry from stable sources.');
const routeKey = (method, path) => `${method} ${path.replace(/\{[^}]+\}/g, '{}')}`;
const catalog = buildCatalog(spec, { registeredRoutes, sourceSha256: catalogTextSha256(specText), runtimeSourcesSha256: catalogTextSha256(runtimeSources.join('\n')) });
const documented = new Set(catalog.operations.map(({ method, path }) => routeKey(method, path)));
const missing = registeredRoutes.filter(({ method, path }) => !documented.has(routeKey(method, path)));
const incomplete = catalog.operations.filter(operation => operation.schemaStatus === 'undocumented' || !Object.keys(operation.responses).length || !operation.deprecated && !Object.keys(operation.responses).some(status => /^2\d\d$/.test(status)) || operation.parameters.some(parameter => parameter['x-cli-inferred']));
if (missing.length || incomplete.length || catalog.info.unregisteredOperationCount) {
  throw new Error(`OpenAPI coverage is incomplete. Missing registered routes: ${JSON.stringify(missing)}; incomplete operations: ${incomplete.map(operation => operation.operationId).join(', ')}; unregistered operations: ${catalog.info.unregisteredOperationCount}. Fix the backend contract before bundling.`);
}
const stable = (value) => Array.isArray(value) ? value.map(stable) : value && typeof value === 'object' ? Object.fromEntries(Object.entries(value).sort(([a], [b]) => a.localeCompare(b, 'en')).map(([key, child]) => [key, stable(child)])) : value;
const json = JSON.stringify(stable(catalog));
const payload = brotliCompressSync(Buffer.from(json), { params: { [constants.BROTLI_PARAM_QUALITY]: 9 } }).toString('base64');
const generated = `// BEGIN GENERATED CATALOG\nconst bundledCatalog = [\n${payload.match(/.{1,120}/g).map((line) => `  '${line}',`).join('\n')}\n].join('');\n// END GENERATED CATALOG`;
const destination = join(root, 'packages/cli/src/catalog.mjs');
const original = canonicalCatalogText(await readFile(destination, 'utf8'));
const updated = replaceCatalogBundle(original, generated);
if (await routeProbeSourceFingerprint(backend) !== initialSource) throw new Error('Catalog sources changed before bundle validation; retry from stable sources.');
if (process.argv.includes('--check')) {
  if (updated !== original) {
    console.error('CLI catalog is stale. Run node scripts/update-cli-catalog.mjs.');
    process.exitCode = 1;
  }
} else if (updated !== original) {
  await writeFile(destination, updated, 'utf8');
}
console.log(JSON.stringify({ ...catalog.info, bundledBytes: Buffer.byteLength(generated) }));
