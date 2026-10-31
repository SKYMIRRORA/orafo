/**
 * A23-N04 — 截取正文不称全文 (thin honesty).
 *
 * When a body preview is truncated, UI/copy must present as excerpt /
 * 截取 / 预览 / 节选 — never claim the displayed body is 全文 / full text /
 * complete body. Truncation is ONLY the explicit `truncated: true` metadata
 * from the existing read path (e.g. readLibraryText); NEVER infer from
 * short text length.
 *
 * Keep the existing full-read path (download / open original). Do not invent
 * a new full-text API, expand/load, or body-restore capability.
 *
 * Does not invent payment, Decision, GPU, or botbot messaging behavior.
 */

export const EXCERPT_BODY_ATTR = 'data-excerpt-body' as const;

/** Proven truncated text preview note — never says 全文. */
export const EXCERPT_BODY_PREVIEW_NOTE =
  '仅预览前 256 KB，此为截取正文；下载原件可查看完整原件。' as const;

/** Alternate rail/workspace phrasing — same honesty contract. */
export const EXCERPT_BODY_PREVIEW_NOTE_COMPACT =
  '这里只预览前 256 KB，此为截取正文；原件保持完整。' as const;

/** Badge / status when truncated metadata is true. */
export const EXCERPT_BODY_LABEL = '截取正文 · 预览' as const;

/** Tokens that must not appear as claims for a truncated displayed body. */
const FULL_TEXT_CLAIM_PATTERNS: RegExp[] = [
  /全文/,
  /完整内容/,
  /完整正文/,
  /\bfull\s*text\b/i,
  /\bcomplete\s+body\b/i,
  /\bfull\s+body\b/i,
];

export type ExcerptBodyOutcome =
  | 'excerpt_honest'
  | 'full_text_claim_on_excerpt'
  | 'full_body_ok'
  | 'not_assessable';

export type ExcerptBodyAssessment = {
  outcome: ExcerptBodyOutcome;
  /** true ONLY from explicit truncated === true — never from short text. */
  isExcerpt: boolean;
  /**
   * true ONLY when the displayed body may be labeled 全文 / full text.
   * Always false when isExcerpt.
   */
  allowFullTextClaim: boolean;
  mismatches: string[];
  message: string;
  dataAttr: typeof EXCERPT_BODY_ATTR;
  dataState: ExcerptBodyOutcome;
};

/**
 * Truncation identity from explicit metadata only.
 * Short text alone is NEVER an excerpt.
 */
export function isExcerpt(truncated: boolean | null | undefined): boolean {
  return truncated === true;
}

/** Scan copy for forbidden full-text claims. */
export function labelClaimsFullText(label: string | null | undefined): boolean {
  if (label == null || label === '') return false;
  return FULL_TEXT_CLAIM_PATTERNS.some((re) => re.test(label));
}

export function assessExcerptBodyClaim(input: {
  /** Explicit truncated flag from the read path — required for assessable excerpt. */
  truncated?: boolean | null;
  /**
   * Caller intends to present the displayed body as 全文 / full text /
   * complete body (boolean claim), independent of label scan.
   */
  claimFullText?: boolean;
  /** Optional UI copy under review. */
  label?: string | null;
}): ExcerptBodyAssessment {
  const hasTruncatedFlag = input.truncated !== undefined && input.truncated !== null;
  const excerpt = isExcerpt(input.truncated);
  const claim =
    input.claimFullText === true || labelClaimsFullText(input.label);

  if (!hasTruncatedFlag && input.claimFullText === undefined && (input.label == null || input.label === '')) {
    return {
      outcome: 'not_assessable',
      isExcerpt: false,
      allowFullTextClaim: false,
      mismatches: ['no_truncated_metadata'],
      message: '缺少截取元数据，无法核验全文声称',
      dataAttr: EXCERPT_BODY_ATTR,
      dataState: 'not_assessable',
    };
  }

  if (excerpt && claim) {
    return {
      outcome: 'full_text_claim_on_excerpt',
      isExcerpt: true,
      allowFullTextClaim: false,
      mismatches: ['full_text_claim_on_truncated_body'],
      message: '截取正文不得称为全文／完整内容',
      dataAttr: EXCERPT_BODY_ATTR,
      dataState: 'full_text_claim_on_excerpt',
    };
  }

  if (excerpt) {
    return {
      outcome: 'excerpt_honest',
      isExcerpt: true,
      allowFullTextClaim: false,
      mismatches: [],
      message: '截取正文已标明节选／预览，未称全文',
      dataAttr: EXCERPT_BODY_ATTR,
      dataState: 'excerpt_honest',
    };
  }

  // truncated === false (or absent with only a non-claiming label): full body ok
  return {
    outcome: 'full_body_ok',
    isExcerpt: false,
    allowFullTextClaim: true,
    mismatches: [],
    message: '非截取正文，可按全文路径呈现',
    dataAttr: EXCERPT_BODY_ATTR,
    dataState: 'full_body_ok',
  };
}

/**
 * Gate: refuse to label a proven truncated body as 全文 / full text.
 * allow=true only when NOT an excerpt (or assessable full body).
 */
export function gateFullTextClaim(input: {
  truncated?: boolean | null;
  claimFullText?: boolean;
  label?: string | null;
}): {
  allow: boolean;
  assessment: ExcerptBodyAssessment;
} {
  const assessment = assessExcerptBodyClaim(input);
  return { allow: assessment.allowFullTextClaim, assessment };
}

/** Proven preview note for truncated library text — never contains 全文. */
export function excerptBodyPreviewNote(style: 'default' | 'compact' = 'default'): string {
  return style === 'compact' ? EXCERPT_BODY_PREVIEW_NOTE_COMPACT : EXCERPT_BODY_PREVIEW_NOTE;
}

export function excerptBodyLabel(): string {
  return EXCERPT_BODY_LABEL;
}

/** DOM / React data-attr helper when truncated metadata is true. */
export function excerptBodyDataProps(truncated: boolean | null | undefined): {
  [EXCERPT_BODY_ATTR]?: 'excerpt';
} {
  if (!isExcerpt(truncated)) return {};
  return { [EXCERPT_BODY_ATTR]: 'excerpt' };
}
