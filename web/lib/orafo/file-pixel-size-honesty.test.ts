import { describe, expect, it } from 'vitest';
import {
  classifyPixelSizeSource,
  honestPixelSizeClaim,
  mayClaimFilePixels,
} from './file-pixel-size-honesty';

describe('classifyPixelSizeSource', () => {
  it('prefers recorded file attributes over natural and layout', () => {
    expect(
      classifyPixelSizeSource({
        recorded: { width: 1920, height: 1080 },
        natural: { width: 800, height: 450 },
        layout: { width: 320, height: 180 },
      }),
    ).toBe('recorded-file');
  });

  it('uses natural only when recorded is absent', () => {
    expect(
      classifyPixelSizeSource({
        natural: { width: 1024, height: 768 },
        layout: { width: 200, height: 150 },
      }),
    ).toBe('orientation-corrected-natural');
  });

  it('classifies layout when that is the only evidence', () => {
    expect(classifyPixelSizeSource({ layout: { width: 320, height: 180 } })).toBe('layout-display');
  });

  it('returns none when no positive finite pair exists', () => {
    expect(classifyPixelSizeSource({})).toBe('none');
    expect(classifyPixelSizeSource({ recorded: { width: 0, height: 1080 } })).toBe('none');
    expect(classifyPixelSizeSource({ natural: { width: NaN, height: 10 } })).toBe('none');
  });
});

describe('honestPixelSizeClaim', () => {
  it('claims file pixels from recorded attributes and ignores scaled layout', () => {
    const claim = honestPixelSizeClaim({
      recorded: { width: 1920, height: 1080 },
      natural: { width: 1920, height: 1080 },
      layout: { width: 480, height: 270 },
    });
    expect(claim).toMatchObject({
      status: 'claim',
      source: 'recorded-file',
      width: 1920,
      height: 1080,
      claimsFilePixels: true,
      dimensions: '1920 × 1080',
      label: '登记像素',
    });
    if (claim.status === 'claim') {
      expect(claim.descriptionSuffix).toBe(' · 1920 × 1080 登记像素');
    }
  });

  it('does not let naturalWidth override recorded file attributes', () => {
    const claim = honestPixelSizeClaim({
      recorded: { width: 1920, height: 1080 },
      natural: { width: 1080, height: 1920 },
    });
    expect(claim).toMatchObject({
      status: 'claim',
      source: 'recorded-file',
      width: 1920,
      height: 1080,
      claimsFilePixels: true,
    });
  });

  it('narrows naturalWidth-only evidence — not a file-pixel claim', () => {
    const claim = honestPixelSizeClaim({
      natural: { width: 1024, height: 768 },
      layout: { width: 256, height: 192 },
    });
    expect(claim).toMatchObject({
      status: 'claim',
      source: 'orientation-corrected-natural',
      width: 1024,
      height: 768,
      claimsFilePixels: false,
      label: '预览固有',
    });
    if (claim.status === 'claim') {
      expect(claim.descriptionSuffix).toContain('预览固有');
      expect(claim.descriptionSuffix).not.toContain('登记像素');
      expect(claim.label).not.toBe('像素');
    }
  });

  it('refuses layout-only evidence for any intrinsic/file claim', () => {
    expect(honestPixelSizeClaim({ layout: { width: 320, height: 180 } })).toEqual({ status: 'none' });
  });

  it('keeps recorded claim stable when layout changes (preview scaled)', () => {
    const recorded = { width: 1280, height: 720 };
    const small = honestPixelSizeClaim({ recorded, layout: { width: 160, height: 90 } });
    const large = honestPixelSizeClaim({ recorded, layout: { width: 1280, height: 720 } });
    expect(small).toEqual(large);
    expect(small).toMatchObject({ width: 1280, height: 720, claimsFilePixels: true });
  });
});

describe('mayClaimFilePixels', () => {
  it('is true only for recorded file attributes', () => {
    expect(mayClaimFilePixels({ recorded: { width: 10, height: 10 } })).toBe(true);
    expect(mayClaimFilePixels({ natural: { width: 10, height: 10 } })).toBe(false);
    expect(mayClaimFilePixels({ layout: { width: 10, height: 10 } })).toBe(false);
  });
});