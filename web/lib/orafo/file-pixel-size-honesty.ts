/** A27-N02: file-intrinsic pixel size must not be backed by layout/display size.
 * Distinguish recorded file attributes / orientation-corrected natural / layout display.
 * naturalWidth alone is NOT encoded file size by default.
 * Layout (clientWidth/offsetWidth/CSS box) never backs a file-pixel claim.
 * No media probing, transcoding, or new size fields.
 */

export type PixelSizePair = { width: number; height: number };

export type PixelSizeEvidence = {
  /** Recorded asset/file attribute width×height from an existing file-attribute contract. */
  recorded?: PixelSizePair | null;
  /** HTMLImageElement.naturalWidth/Height (orientation-corrected intrinsic after decode). */
  natural?: PixelSizePair | null;
  /** Layout/CSS display size (clientWidth/offsetWidth/getBoundingClientRect). */
  layout?: PixelSizePair | null;
};

export type PixelSizeSource =
  | 'recorded-file'
  | 'orientation-corrected-natural'
  | 'layout-display'
  | 'none';

export type HonestPixelSizeClaim =
  | { status: 'none' }
  | {
      status: 'claim';
      source: 'recorded-file' | 'orientation-corrected-natural';
      width: number;
      height: number;
      /** True only for recorded file attributes — may use file-pixel wording. */
      claimsFilePixels: boolean;
      /** Compact "W × H". */
      dimensions: string;
      /** Honest unit/source label (never "像素" alone for natural). */
      label: string;
      /** Description-strip fragment including leading " · ". */
      descriptionSuffix: string;
    };

function validPair(pair?: PixelSizePair | null): PixelSizePair | null {
  if (!pair) return null;
  if (!Number.isFinite(pair.width) || !Number.isFinite(pair.height)) return null;
  if (pair.width < 1 || pair.height < 1) return null;
  return { width: Math.round(pair.width), height: Math.round(pair.height) };
}

/** Classify which evidence tier is available. Prefer recorded > natural > layout. */
export function classifyPixelSizeSource(evidence: PixelSizeEvidence): PixelSizeSource {
  if (validPair(evidence.recorded)) return 'recorded-file';
  if (validPair(evidence.natural)) return 'orientation-corrected-natural';
  if (validPair(evidence.layout)) return 'layout-display';
  return 'none';
}

/**
 * Honest presentation for a size field that might claim file pixels.
 * Prefer recorded file attrs. Natural alone → narrowed (not file pixels).
 * Layout alone → none (cannot support a file-pixel or intrinsic claim here).
 */
export function honestPixelSizeClaim(evidence: PixelSizeEvidence): HonestPixelSizeClaim {
  const recorded = validPair(evidence.recorded);
  if (recorded) {
    const dimensions = `${recorded.width} × ${recorded.height}`;
    return {
      status: 'claim',
      source: 'recorded-file',
      width: recorded.width,
      height: recorded.height,
      claimsFilePixels: true,
      dimensions,
      label: '登记像素',
      descriptionSuffix: ` · ${dimensions} 登记像素`,
    };
  }
  const natural = validPair(evidence.natural);
  if (natural) {
    const dimensions = `${natural.width} × ${natural.height}`;
    return {
      status: 'claim',
      source: 'orientation-corrected-natural',
      width: natural.width,
      height: natural.height,
      claimsFilePixels: false,
      dimensions,
      label: '预览固有',
      descriptionSuffix: ` · ${dimensions} 预览固有`,
    };
  }
  // layout is accepted as evidence input but never promoted into a file-pixel claim
  return { status: 'none' };
}

/** True when UI may use wording that claims file-intrinsic pixels. */
export function mayClaimFilePixels(evidence: PixelSizeEvidence): boolean {
  const claim = honestPixelSizeClaim(evidence);
  return claim.status === 'claim' && claim.claimsFilePixels;
}