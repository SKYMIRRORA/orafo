import { describe, expect, it } from 'vitest';
import {
  EXCERPT_BODY_ATTR,
  EXCERPT_BODY_LABEL,
  EXCERPT_BODY_PREVIEW_NOTE,
  EXCERPT_BODY_PREVIEW_NOTE_COMPACT,
  assessExcerptBodyClaim,
  excerptBodyDataProps,
  excerptBodyLabel,
  excerptBodyPreviewNote,
  gateFullTextClaim,
  isExcerpt,
  labelClaimsFullText,
} from './excerpt-full-text-claim-honesty';

describe('isExcerpt', () => {
  it('true ONLY for explicit truncated === true', () => {
    expect(isExcerpt(true)).toBe(true);
    expect(isExcerpt(false)).toBe(false);
    expect(isExcerpt(undefined)).toBe(false);
    expect(isExcerpt(null)).toBe(false);
  });

  it('never infers excerpt from short text length', () => {
    // Callers must pass truncated metadata — short strings alone are not excerpts.
    const short = '短';
    expect(isExcerpt(undefined)).toBe(false);
    expect(short.length < 10).toBe(true);
    expect(gateFullTextClaim({ truncated: false, label: short }).allow).toBe(true);
  });
});

describe('labelClaimsFullText', () => {
  it('detects 全文 / full text / complete body claims', () => {
    expect(labelClaimsFullText('下载原件可查看全文')).toBe(true);
    expect(labelClaimsFullText('这是完整内容')).toBe(true);
    expect(labelClaimsFullText('完整正文如下')).toBe(true);
    expect(labelClaimsFullText('Full Text preview')).toBe(true);
    expect(labelClaimsFullText('complete body')).toBe(true);
    expect(labelClaimsFullText('full body')).toBe(true);
  });

  it('allows excerpt / preview phrasing without full-text claims', () => {
    expect(labelClaimsFullText(EXCERPT_BODY_PREVIEW_NOTE)).toBe(false);
    expect(labelClaimsFullText(EXCERPT_BODY_PREVIEW_NOTE_COMPACT)).toBe(false);
    expect(labelClaimsFullText('仅预览前 256 KB')).toBe(false);
    expect(labelClaimsFullText('此为截取正文')).toBe(false);
    expect(labelClaimsFullText('原件保持完整')).toBe(false);
    expect(labelClaimsFullText('')).toBe(false);
    expect(labelClaimsFullText(null)).toBe(false);
  });
});

describe('assessExcerptBodyClaim / gateFullTextClaim', () => {
  it('blocks full-text claim when truncated', () => {
    const lying = '仅预览前 256 KB，下载原件可查看全文。';
    const assessment = assessExcerptBodyClaim({
      truncated: true,
      label: lying,
    });
    expect(assessment.outcome).toBe('full_text_claim_on_excerpt');
    expect(assessment.isExcerpt).toBe(true);
    expect(assessment.allowFullTextClaim).toBe(false);
    expect(assessment.mismatches).toContain('full_text_claim_on_truncated_body');
    expect(gateFullTextClaim({ truncated: true, label: lying }).allow).toBe(false);
  });

  it('blocks boolean claimFullText on excerpt even without label', () => {
    expect(
      gateFullTextClaim({ truncated: true, claimFullText: true }).allow,
    ).toBe(false);
    expect(
      assessExcerptBodyClaim({ truncated: true, claimFullText: true }).outcome,
    ).toBe('full_text_claim_on_excerpt');
  });

  it('excerpt_honest when truncated and copy says 截取/预览', () => {
    const note = excerptBodyPreviewNote();
    const assessment = assessExcerptBodyClaim({ truncated: true, label: note });
    expect(assessment.outcome).toBe('excerpt_honest');
    expect(assessment.allowFullTextClaim).toBe(false);
    expect(assessment.isExcerpt).toBe(true);
    expect(gateFullTextClaim({ truncated: true, label: note }).allow).toBe(false);
  });

  it('full_body_ok when truncated is false — full-text label allowed', () => {
    const assessment = assessExcerptBodyClaim({
      truncated: false,
      claimFullText: true,
      label: '全文',
    });
    expect(assessment.outcome).toBe('full_body_ok');
    expect(assessment.allowFullTextClaim).toBe(true);
    expect(gateFullTextClaim({ truncated: false, claimFullText: true }).allow).toBe(
      true,
    );
  });

  it('not_assessable without truncated metadata or claim', () => {
    const assessment = assessExcerptBodyClaim({});
    expect(assessment.outcome).toBe('not_assessable');
    expect(assessment.allowFullTextClaim).toBe(false);
  });
});

describe('excerptBodyPreviewNote / label / dataProps', () => {
  it('preview notes never contain 全文', () => {
    expect(excerptBodyPreviewNote()).toBe(EXCERPT_BODY_PREVIEW_NOTE);
    expect(excerptBodyPreviewNote('compact')).toBe(EXCERPT_BODY_PREVIEW_NOTE_COMPACT);
    expect(excerptBodyPreviewNote()).not.toMatch(/全文/);
    expect(excerptBodyPreviewNote('compact')).not.toMatch(/全文/);
    expect(excerptBodyPreviewNote()).toMatch(/截取/);
    expect(excerptBodyLabel()).toBe(EXCERPT_BODY_LABEL);
  });

  it('data props only when truncated', () => {
    expect(excerptBodyDataProps(true)).toEqual({ [EXCERPT_BODY_ATTR]: 'excerpt' });
    expect(excerptBodyDataProps(false)).toEqual({});
    expect(excerptBodyDataProps(undefined)).toEqual({});
  });

  it('legacy asset-library lying copy is gated; replacement note passes', () => {
    const legacy = '仅预览前 256 KB，下载原件可查看全文。';
    expect(gateFullTextClaim({ truncated: true, label: legacy }).allow).toBe(false);
    expect(
      gateFullTextClaim({ truncated: true, label: excerptBodyPreviewNote() }).assessment
        .outcome,
    ).toBe('excerpt_honest');
  });
});
