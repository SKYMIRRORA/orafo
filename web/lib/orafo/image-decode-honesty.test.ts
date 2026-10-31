import { describe, expect, it } from 'vitest';
import {
  decodedClaimPresentation,
  isDecodeComplete,
  mayClaimDecoded,
} from './image-decode-honesty';

describe('isDecodeComplete', () => {
  it('follows decodeComplete===true', () => {
    expect(isDecodeComplete({ decodeComplete: true })).toBe(true);
  });

  it('follows decodeComplete===false', () => {
    expect(isDecodeComplete({ decodeComplete: false })).toBe(false);
  });

  it('does not treat HTMLImageElement.complete as decode-complete', () => {
    expect(isDecodeComplete({ decodeComplete: false, complete: true })).toBe(false);
    expect(isDecodeComplete({ decodeComplete: true, complete: false })).toBe(true);
  });

  it('does not treat ordinary load success as decode-complete', () => {
    expect(isDecodeComplete({ decodeComplete: false, loadSuccess: true })).toBe(false);
    expect(isDecodeComplete({ decodeComplete: true, loadSuccess: false })).toBe(true);
  });

  it('does not treat naturalWidth>0 as decode-complete', () => {
    expect(isDecodeComplete({ decodeComplete: false, naturalWidth: 1920 })).toBe(false);
    expect(isDecodeComplete({ decodeComplete: true, naturalWidth: 0 })).toBe(true);
  });

  it('does not treat readyState as decode-complete', () => {
    expect(isDecodeComplete({ decodeComplete: false, readyState: 4 })).toBe(false);
    expect(isDecodeComplete({ decodeComplete: true, readyState: 0 })).toBe(true);
  });

  it('ignores combined lookalikes when decodeComplete is false', () => {
    expect(
      isDecodeComplete({
        decodeComplete: false,
        complete: true,
        loadSuccess: true,
        naturalWidth: 1024,
        readyState: 4,
      }),
    ).toBe(false);
  });
});

describe('mayClaimDecoded', () => {
  it('is true only when decodeComplete is true', () => {
    expect(mayClaimDecoded({ decodeComplete: true, complete: false })).toBe(true);
    expect(mayClaimDecoded({ decodeComplete: false, complete: true, loadSuccess: true })).toBe(false);
  });
});

describe('decodedClaimPresentation', () => {
  it('exposes 已解码 label only with decode-complete evidence', () => {
    expect(decodedClaimPresentation({ decodeComplete: true, complete: false })).toEqual({
      decoded: true,
      label: '已解码',
    });
    expect(
      decodedClaimPresentation({
        decodeComplete: false,
        complete: true,
        loadSuccess: true,
        naturalWidth: 800,
      }),
    ).toEqual({ decoded: false, label: null });
  });
});