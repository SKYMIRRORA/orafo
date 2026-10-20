import test from 'node:test';
import assert from 'node:assert/strict';
import { readFile } from 'node:fs/promises';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { auditRelease } from './check-release.mjs';
import { displayString } from '../packages/cli/src/identity.mjs';

const root = dirname(fileURLToPath(import.meta.url));

test('display strings follow the shared cases', async () => {
  const cases = JSON.parse(await readFile(join(root, 'lib/release-display-cases.json'), 'utf8'));
  for (const item of cases) assert.equal(displayString(item), item.display);
});

test('package versions match VERSION without requiring a clean worktree', async () => {
  assert.deepEqual(await auditRelease({ requireClean: false }), []);
});
