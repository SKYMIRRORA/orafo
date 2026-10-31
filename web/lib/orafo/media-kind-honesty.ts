/** A23-N03: honest non-status media-type labels for artifact/summary display.
 * Known MIME prefixes map to known categories; unrecognized values stay raw/unknown.
 * Do not silently fold unknown MIME into 文件/图片/视频/音频.
 * Display-only; no type-contract / renderer / upload-gate expansion.
 */

export type HonestMediaKindLabel =
  | { status: 'known'; kind: 'image' | 'video' | 'audio'; label: string }
  | { status: 'unknown'; label: string; raw: string }
  | { status: 'missing'; label: string };

const KNOWN: Record<'image' | 'video' | 'audio', string> = {
  image: '图片',
  video: '视频',
  audio: '音频',
};

/** Classify a MIME string without remapping unknowns into a known product category. */
export function classifyMediaKind(mime: string | null | undefined): HonestMediaKindLabel {
  if (typeof mime !== 'string' || !mime.trim()) {
    return { status: 'missing', label: '未知' };
  }
  const raw = mime.trim();
  if (raw.startsWith('image/')) return { status: 'known', kind: 'image', label: KNOWN.image };
  if (raw.startsWith('video/')) return { status: 'known', kind: 'video', label: KNOWN.video };
  if (raw.startsWith('audio/')) return { status: 'known', kind: 'audio', label: KNOWN.audio };
  return { status: 'unknown', label: raw, raw };
}

/** Summary-card / badge label: known category, else raw MIME, else 未知. */
export function honestMediaKindLabel(mime: string | null | undefined): string {
  return classifyMediaKind(mime).label;
}
