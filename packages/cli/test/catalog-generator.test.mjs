import test from 'node:test';
import assert from 'node:assert/strict';
import { canonicalCatalogText, catalogTextSha256, replaceCatalogBundle } from '../../../scripts/lib/cli-catalog-text.mjs';

test('Git LF and CRLF source checkouts have the same catalog fingerprint', () => {
  const spec = '{\n  "paths": {"/创作": {"get": {}}}\n}\n';
  const runtime = 'runtime.go\nfunc route() {\n  r.Get("/runs", s.listRuns)\n}\n';
  for (const text of [spec, runtime]) {
    const checkout = text.replaceAll('\n', '\r\n');
    assert.equal(canonicalCatalogText(checkout), text);
    assert.equal(catalogTextSha256(checkout), catalogTextSha256(text));
  }
  assert.notEqual(catalogTextSha256(runtime.replace('/runs', '/new-runs')), catalogTextSha256(runtime));
  assert.notEqual(catalogTextSha256(spec.replace('"get"', '"post"')), catalogTextSha256(spec));
  assert.notEqual(catalogTextSha256('a\rb'), catalogTextSha256('a\nb'));
});

test('a CRLF checkout passes only when its generated bundle still matches', () => {
  const bundle = '// BEGIN GENERATED CATALOG\nconst payload = "original";\n// END GENERATED CATALOG';
  const source = `export const title = '目录';\n${bundle}\n`;
  const checkout = source.replaceAll('\n', '\r\n');
  assert.equal(replaceCatalogBundle(checkout, bundle), canonicalCatalogText(checkout));
  assert.notEqual(replaceCatalogBundle(checkout, bundle.replace('original', 'changed')), canonicalCatalogText(checkout));
  assert.throws(() => replaceCatalogBundle('export const catalog = {};\r\n', bundle), /markers are missing/);
});
