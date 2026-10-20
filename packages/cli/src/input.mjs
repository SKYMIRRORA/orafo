import { open } from 'node:fs/promises';
import { CliError } from './client.mjs';

export const MAX_JSON_BYTES = 2 * 1024 * 1024;
function invalid(code, message) { throw new CliError(code, message, { exitCode: 2 }); }

export function validateJSONValue(value, depth = 0) {
  if (depth > 100) invalid('json_too_deep', 'JSON nesting exceeds 100 levels.');
  if (typeof value === 'number' && (!Number.isFinite(value) || Number.isInteger(value) && !Number.isSafeInteger(value))) invalid('unsafe_number', 'JSON numbers must be finite and integer identities/revisions must fit the safe integer range.');
  if (value && typeof value === 'object') for (const item of Object.values(value)) validateJSONValue(item, depth + 1);
}

async function boundedStream(stream, limit) {
  const parts = [];
  let size = 0;
  for await (const part of stream) {
    const bytes = Buffer.from(part);
    size += bytes.length;
    if (size > limit) { stream.destroy?.(); invalid('input_too_large', `JSON input exceeds the ${limit}-byte limit.`); }
    parts.push(bytes);
  }
  return Buffer.concat(parts);
}

export function createJSONReader(input = process.stdin, { limit = MAX_JSON_BYTES } = {}) {
  let stdin;
  return async function readJSON(source) {
    if (source === undefined) return undefined;
    let bytes;
    if (source === '-') {
      stdin ??= boundedStream(input, limit);
      bytes = await stdin;
    } else if (source.startsWith('@')) {
      const handle = await open(source.slice(1), 'r');
      try {
        const info = await handle.stat();
        if (!info.isFile()) invalid('invalid_input', 'A JSON input path must name a regular file.');
        if (info.size > limit) invalid('input_too_large', `JSON input exceeds the ${limit}-byte limit.`);
        bytes = await boundedStream(handle.createReadStream({ autoClose: false }), limit);
      } finally { await handle.close(); }
    } else bytes = Buffer.from(source);
    if (bytes.length > limit) invalid('input_too_large', `JSON input exceeds the ${limit}-byte limit.`);
    let text;
    try { text = new TextDecoder('utf-8', { fatal: true }).decode(bytes); }
    catch { invalid('invalid_encoding', 'JSON input must be valid UTF-8.'); }
    let value;
    try { value = JSON.parse(text); }
    catch { invalid('invalid_json', 'Expected one JSON value from --data, @file, or stdin.'); }
    validateJSONValue(value);
    return value;
  };
}
