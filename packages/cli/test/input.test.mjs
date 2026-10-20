import test from 'node:test';
import assert from 'node:assert/strict';
import { Readable } from 'node:stream';
import { mkdtemp, writeFile, rm } from 'node:fs/promises';
import { tmpdir } from 'node:os';
import { join } from 'node:path';
import { createJSONReader } from '../src/input.mjs';

test('JSON accepts UTF-8 BOM and chunked multibyte stdin exactly once', async () => {
  const bytes = Buffer.from('\ufeff{"name":"你好"}');
  const reader = createJSONReader(Readable.from([bytes.subarray(0, 13), bytes.subarray(13)]));
  assert.deepEqual(await reader('-'), { name: '你好' });
  assert.deepEqual(await reader('-'), { name: '你好' });
});

test('large or invalid-UTF8 input is rejected before parsing or HTTP', async () => {
  await assert.rejects(createJSONReader(Readable.from([Buffer.from('"too long"')]), { limit: 4 })('-'), error => error.code === 'input_too_large');
  await assert.rejects(createJSONReader(Readable.from([Buffer.from([0xff])]))('-'), error => error.code === 'invalid_encoding');
  await assert.rejects(createJSONReader()('1e999'), error => error.code === 'unsafe_number');
  await assert.rejects(createJSONReader()('{"revision":9007199254740993}'), error => error.code === 'unsafe_number');
});

test('JSON file size, file type and nesting are bounded', async t => {
  const directory = await mkdtemp(join(tmpdir(), 'orafo-input-'));
  t.after(() => rm(directory, { recursive: true, force: true }));
  const file = join(directory, 'data.json'); await writeFile(file, '{"long":"1234567890"}');
  await assert.rejects(createJSONReader(undefined, { limit: 8 })(`@${file}`), error => error.code === 'input_too_large');
  await assert.rejects(createJSONReader()(`@${directory}`), error => error.code === 'invalid_input');
  await assert.rejects(createJSONReader()('['.repeat(110) + '1' + ']'.repeat(110)), error => error.code === 'json_too_deep');
});
