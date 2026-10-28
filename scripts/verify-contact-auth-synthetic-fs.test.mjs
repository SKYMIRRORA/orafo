import test from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync, mkdirSync, writeFileSync, readFileSync, symlinkSync, closeSync, rmSync } from 'node:fs';
import path from 'node:path';
import os from 'node:os';
import { assertOwnedDirectory, openOwnedFile } from './verify-contact-auth-synthetic.mjs';

test('cleanup rejects a junction outside its base and preserves the external private file', () => {
  const scratch = mkdtempSync(path.join(os.tmpdir(), 'orafo-synthetic-fs-'));
  try {
    const base = path.join(scratch, 'runs'), outside = path.join(scratch, 'outside'), run = path.join(base, 'a'.repeat(24));
    mkdirSync(base); mkdirSync(outside);
    writeFileSync(path.join(outside, 'private.json'), 'external-private-must-remain');
    symlinkSync(outside, run, process.platform === 'win32' ? 'junction' : 'dir');
    assert.throws(() => assertOwnedDirectory(run, base), /linked|redirected/);
    assert.equal(readFileSync(path.join(outside, 'private.json'), 'utf8'), 'external-private-must-remain');
  } finally { assert.equal(path.dirname(scratch), path.resolve(os.tmpdir())); rmSync(scratch, { recursive: true, force: true }); }
});
test('owned private file rejects replacement through a directory junction after validation', () => {
  const scratch = mkdtempSync(path.join(os.tmpdir(), 'orafo-synthetic-fs-'));
  try {
    const base = path.join(scratch, 'runs'), run = path.join(base, 'b'.repeat(24)), outside = path.join(scratch, 'outside');
    mkdirSync(run, { recursive: true }); mkdirSync(outside);
    writeFileSync(path.join(run, 'private.json'), 'owned');
    writeFileSync(path.join(outside, 'private.json'), 'external');
    const view = assertOwnedDirectory(run, base), fd = openOwnedFile(view, 'private.json', true);
    closeSync(fd);
    rmSync(run, { recursive: true }); symlinkSync(outside, run, process.platform === 'win32' ? 'junction' : 'dir');
    assert.throws(() => openOwnedFile(view, 'private.json', true), /linked|redirected|replaced/);
    assert.equal(readFileSync(path.join(outside, 'private.json'), 'utf8'), 'external');
  } finally { assert.equal(path.dirname(scratch), path.resolve(os.tmpdir())); rmSync(scratch, { recursive: true, force: true }); }
});
