/** A27-N04: an explicit "decoded" / "已解码" claim needs decode-complete evidence.
 * Contract-recognized evidence is an explicit decodeComplete flag for a fixed image.
 * HTMLImageElement.complete, ordinary load success, naturalWidth>0, and readyState
 * are load/availability lookalikes — they do NOT back a decode-complete claim.
 * Does not add decode() flows, play/swap sources, or expand into generic success/fail.
 * Inventory (2026-10-31): no web UI surfaces an explicit "已解码" promise — CLEAR-by-inventory.
 * layer-animation img.decode() is cache warmup only, not a UI decode claim.
 */

export type ImageDecodeCompleteEvidence = {
  /** Authoritative decode-complete flag for a fixed image (contract-recognized). */
  decodeComplete: boolean;
};

export type ImageDecodeLookalikes = {
  /** HTMLImageElement.complete — resource availability / load, not decode-complete. */
  complete?: boolean;
  /** Ordinary load / onLoad success tip. */
  loadSuccess?: boolean;
  /** Positive naturalWidth after some load path — not decode-complete by itself. */
  naturalWidth?: number;
  /** HTMLMediaElement.readyState — media readiness, not image decode-complete. */
  readyState?: number;
};

/** Decode-complete follows decodeComplete only; lookalikes are accepted and ignored. */
export function isDecodeComplete(
  evidence: ImageDecodeCompleteEvidence & ImageDecodeLookalikes,
): boolean {
  return evidence.decodeComplete === true;
}

/** True when UI may claim "已解码" / decode completed for the fixed image. */
export function mayClaimDecoded(
  evidence: ImageDecodeCompleteEvidence & ImageDecodeLookalikes,
): boolean {
  return isDecodeComplete(evidence);
}

export type DecodedClaimPresentation = {
  decoded: boolean;
  /** Honest label only when decodeComplete; null refuses the claim. */
  label: string | null;
};

export function decodedClaimPresentation(
  evidence: ImageDecodeCompleteEvidence & ImageDecodeLookalikes,
): DecodedClaimPresentation {
  const decoded = isDecodeComplete(evidence);
  return { decoded, label: decoded ? '已解码' : null };
}