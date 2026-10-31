import { describe, expect, it } from 'vitest';
import {
  actualFullscreenElement,
  isDesignatedTargetFullscreen,
} from './preview-fullscreen-honesty';

function el(id: string): Element {
  return { id } as unknown as Element;
}

describe('actualFullscreenElement', () => {
  it('prefers standard fullscreenElement over webkit', () => {
    const standard = el('standard');
    const webkit = el('webkit');
    expect(
      actualFullscreenElement({
        fullscreenElement: standard,
        webkitFullscreenElement: webkit,
      }),
    ).toBe(standard);
  });

  it('falls back to webkitFullscreenElement when standard is nullish', () => {
    const webkit = el('webkit');
    expect(actualFullscreenElement({ fullscreenElement: null, webkitFullscreenElement: webkit })).toBe(webkit);
    expect(actualFullscreenElement({ webkitFullscreenElement: webkit })).toBe(webkit);
  });

  it('returns null when nothing is fullscreen', () => {
    expect(actualFullscreenElement({})).toBeNull();
    expect(actualFullscreenElement({ fullscreenElement: null, webkitFullscreenElement: null })).toBeNull();
  });
});

describe('isDesignatedTargetFullscreen', () => {
  const target = el('preview');
  const other = el('other');

  it('is true only when actual fullscreenElement is the designated target', () => {
    expect(isDesignatedTargetFullscreen({ fullscreenElement: target }, target)).toBe(true);
    expect(isDesignatedTargetFullscreen({ webkitFullscreenElement: target }, target)).toBe(true);
  });

  it('is false when another element is fullscreen (not request intent)', () => {
    expect(isDesignatedTargetFullscreen({ fullscreenElement: other }, target)).toBe(false);
  });

  it('is false after Esc / exit when nothing is fullscreen', () => {
    expect(isDesignatedTargetFullscreen({ fullscreenElement: null }, target)).toBe(false);
  });

  it('is false when the designated target is missing', () => {
    expect(isDesignatedTargetFullscreen({ fullscreenElement: target }, null)).toBe(false);
    expect(isDesignatedTargetFullscreen({ fullscreenElement: target }, undefined)).toBe(false);
  });

  it('does not clear a still-true fullscreen just because a request was denied — marker ignores denial flags', () => {
    // Denial / pending / intent are not inputs; actual element equality alone decides.
    const deniedButStillFullscreen = { fullscreenElement: target } as const;
    expect(isDesignatedTargetFullscreen(deniedButStillFullscreen, target)).toBe(true);
  });

  it('uses element identity, not loosely equal lookalikes', () => {
    const lookalike = el('preview');
    expect(isDesignatedTargetFullscreen({ fullscreenElement: lookalike }, target)).toBe(false);
  });
});