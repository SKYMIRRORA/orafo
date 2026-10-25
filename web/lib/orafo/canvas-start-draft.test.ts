import { describe, expect, it } from 'vitest';
import { legacyCanvasStartInput } from './canvas-start-draft';

describe('legacy canvas start input migration', () => {
  const empty = { legacyValue: '  旧输入\n😀  ', ready: true, canvasStart: true, newThread: true, localText: '', serverText: '', serverRevision: '0', serverHasDraft: false, dirty: false };
  it('preserves the exact old input only in an authorized empty new draft', () => {
    expect(legacyCanvasStartInput(empty)).toBe(empty.legacyValue);
    expect(legacyCanvasStartInput({ ...empty, legacyValue: 'x'.repeat(2000) })).toHaveLength(2000);
  });
  it.each([{ ready: false }, { canvasStart: false }, { newThread: false }, { localText: '本机新输入' }, { serverText: '服务器原输入' }, { serverRevision: '1' }, { serverHasDraft: true }, { dirty: true }])('does not overwrite or import an ineligible scope: %o', change => {
    expect(legacyCanvasStartInput({ ...empty, ...change })).toBeNull();
  });
  it.each([null, {}, '', 'x'.repeat(2001)])('rejects an invalid or oversized legacy input', legacyValue => {
    expect(legacyCanvasStartInput({ ...empty, legacyValue })).toBeNull();
  });
});
