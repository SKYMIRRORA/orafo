import { createHash } from 'node:crypto';
import { readFile, readdir, writeFile, mkdtemp, unlink, rmdir } from 'node:fs/promises';
import { fileURLToPath } from 'node:url';
import { join } from 'node:path';
import { brotliCompressSync, constants } from 'node:zlib';
import { spawnSync } from 'node:child_process';
import { buildCatalog } from '../packages/cli/src/catalog.mjs';

const root = fileURLToPath(new URL('../', import.meta.url));
const specText = await readFile(join(root, 'backend/openapi.json'), 'utf8');
const spec = JSON.parse(specText);
const hash = (value) => createHash('sha256').update(value).digest('hex');

// Walk the actual assembled Chi routers, including computed routes, instead of
// treating a regex match or an OpenAPI entry as proof of route registration.
// Constructors register handlers only: no database, provider, HTTP or Temporal
// operation is executed by this temporary inspection program.
const probeDirectory = await mkdtemp(join(root, 'backend/.cli-catalog-'));
const probe = join(probeDirectory, 'main.go');
let registeredRoutes;
try {
  await writeFile(probe, `package main
import (
  "encoding/json"
  "net/http"
  "os"
  "sort"
  "strings"
  "github.com/go-chi/chi/v5"
  "orafo/internal/httpapi"
  "orafo/internal/harness"
)
type route struct { Method string \`json:"method"\`; Path string \`json:"path"\` }
func main() {
  routes := []route{}
  collect := func(prefix string) chi.WalkFunc {
    return func(method, path string, handler http.Handler, middlewares ...func(http.Handler) http.Handler) error {
      if strings.HasPrefix(path, "/api/v1/") && path != "/api/v1/runtime/*" || prefix != "" {
        routes = append(routes, route{method, prefix + path})
      }
      return nil
    }
  }
  if err := chi.Walk(httpapi.New(nil,nil).Router, collect("")); err != nil { panic(err) }
  runtime := (&harness.Service{}).Handler().(chi.Routes)
  if err := chi.Walk(runtime, collect("/api/v1/runtime")); err != nil { panic(err) }
  sort.Slice(routes, func(i,j int) bool { return routes[i].Method + routes[i].Path < routes[j].Method + routes[j].Path })
  if err := json.NewEncoder(os.Stdout).Encode(routes); err != nil { panic(err) }
}
`, 'utf8');
  const result = spawnSync(process.platform === 'win32' ? 'go.exe' : 'go', ['run', probe], { cwd: join(root, 'backend'), encoding: 'utf8', maxBuffer: 16 * 1024 * 1024, timeout: 120_000 });
  if (result.error || result.status !== 0) throw new Error(`Cannot inspect registered Go routes: ${result.error?.message ?? result.stderr}`);
  registeredRoutes = JSON.parse(result.stdout);
} finally {
  await unlink(probe).catch(() => {});
  await rmdir(probeDirectory);
}
const directory = join(root, 'backend/internal/harness');
const files = (await readdir(directory)).filter((name) => name.endsWith('.go') && !name.endsWith('_test.go')).sort();
const runtimeSources = [];
for (const file of files) {
  const text = await readFile(join(directory, file), 'utf8');
  runtimeSources.push(`${file}\n${text}`);
}
const routeKey = (method, path) => `${method} ${path.replace(/\{[^}]+\}/g, '{}')}`;
const catalog = buildCatalog(spec, { registeredRoutes, sourceSha256: hash(specText), runtimeSourcesSha256: hash(runtimeSources.join('\n')) });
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
const original = await readFile(destination, 'utf8');
const updated = original.replace(/\/\/ BEGIN GENERATED CATALOG[\s\S]*?\/\/ END GENERATED CATALOG/, generated);
if (updated === original && !original.includes(generated)) throw new Error('Generated catalog markers are missing.');
if (process.argv.includes('--check')) {
  if (updated !== original) {
    console.error('CLI catalog is stale. Run node scripts/update-cli-catalog.mjs.');
    process.exitCode = 1;
  }
} else if (updated !== original) {
  await writeFile(destination, updated, 'utf8');
}
console.log(JSON.stringify({ ...catalog.info, bundledBytes: Buffer.byteLength(generated) }));
