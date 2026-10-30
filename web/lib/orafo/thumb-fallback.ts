/** Copy helpers for broken / missing thumbnail placeholders (home, skills, explore). */

export type ThumbKind = 'cover' | 'skill' | 'idea' | 'reference' | 'generic';

export function thumbBrokenLabel(kind: ThumbKind = 'generic'): string {
  switch (kind) {
    case 'cover':
      return '封面暂不可读';
    case 'skill':
      return '技能图暂不可读';
    case 'idea':
      return '灵感图暂不可读';
    case 'reference':
      return '参考图暂不可读';
    default:
      return '图片暂不可读';
  }
}

/** Whether a thumbnail URL is worth attempting; empty/whitespace skip straight to placeholder. */
export function shouldAttemptThumb(src?: string | null): boolean {
  return typeof src === 'string' && src.trim().length > 0;
}
