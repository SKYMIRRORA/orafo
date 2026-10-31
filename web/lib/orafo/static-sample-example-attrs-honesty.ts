/**
 * A24-N05 — 静态样稿保留示例属性（thin honesty）。
 *
 * Static sample drafts (skill showcase / canonical example / demo fixtures)
 * must retain explicit example/sample attributes so UI never presents them
 * as live user or production content after render or copy.
 *
 * Axes:
 * - example_*:  isExample / sample / data-example — sample identity
 * - live_user_*: real user drafts — must NOT inherit sample attrs falsely
 *
 * Does not invent payment, Decision, GPU, or botbot messaging behavior.
 */

export const STATIC_SAMPLE_EXAMPLE_ATTR = 'data-example' as const;
export const STATIC_SAMPLE_KIND_ATTR = 'data-sample-kind' as const;
export const STATIC_SAMPLE_KIND = 'static' as const;

/** Explicit example identity retained on static sample drafts. */
export type StaticSampleExampleAttrs = {
  isExample: true;
  sample: true;
};

export type StaticSampleDraft<T extends Record<string, unknown> = Record<string, unknown>> =
  T & StaticSampleExampleAttrs;

export type ExampleAttrsOutcome =
  | 'example_attrs_retained'
  | 'example_attrs_stripped'
  | 'live_user_content'
  | 'not_assessable';

export type ExampleAttrsAssessment = {
  outcome: ExampleAttrsOutcome;
  hasExampleAttrs: boolean;
  /**
   * true ONLY when outcome === 'live_user_content'.
   * Static samples with retained attrs NEVER set this.
   * Stripped samples NEVER set this (blocked as stripped).
   */
  allowPresentAsLiveUser: boolean;
  mismatches: string[];
  message: string;
  dataAttr: typeof STATIC_SAMPLE_EXAMPLE_ATTR;
  dataState: ExampleAttrsOutcome;
};

function asRecord(value: unknown): Record<string, unknown> | undefined {
  if (!value || typeof value !== 'object' || Array.isArray(value)) return undefined;
  return value as Record<string, unknown>;
}

/** True when draft carries explicit example/sample identity. */
export function hasExampleAttributes(value: unknown): boolean {
  const row = asRecord(value);
  if (!row) return false;
  return row.isExample === true || row.sample === true;
}

/**
 * Stamp static sample identity onto a draft.
 * Always sets both isExample and sample so either flag alone is not lost later.
 */
export function markStaticSampleDraft<T extends Record<string, unknown>>(
  draft: T,
): StaticSampleDraft<T> {
  return { ...draft, isExample: true as const, sample: true as const };
}

/**
 * Copy/render transform must keep example attrs when the source was a sample.
 * If next already has attrs, they stay; if source had attrs and next dropped
 * them, restore both flags.
 */
export function retainExampleAttributes<T extends Record<string, unknown>>(
  source: unknown,
  next: T,
): T | StaticSampleDraft<T> {
  if (!hasExampleAttributes(source)) return next;
  if (hasExampleAttributes(next)) {
    // Ensure BOTH flags survive even if only one remained.
    return markStaticSampleDraft(next);
  }
  return markStaticSampleDraft(next);
}

/** Detect strip: source was sample but rendered/copied draft lost attrs. */
export function exampleAttributesStripped(source: unknown, next: unknown): boolean {
  return hasExampleAttributes(source) && !hasExampleAttributes(next);
}

export function assessExampleAttributeRetention(input: {
  source?: unknown;
  rendered?: unknown;
  /** Caller claims this draft is live user content (not a sample). */
  presentedAsLiveUser?: boolean;
}): ExampleAttrsAssessment {
  const source = input.source;
  const rendered = input.rendered;
  const assessable = source !== undefined || rendered !== undefined;

  if (!assessable) {
    return {
      outcome: 'not_assessable',
      hasExampleAttrs: false,
      allowPresentAsLiveUser: false,
      mismatches: ['no_draft'],
      message: '无样稿可核对示例属性',
      dataAttr: STATIC_SAMPLE_EXAMPLE_ATTR,
      dataState: 'not_assessable',
    };
  }

  const sourceIsSample = hasExampleAttributes(source);
  const renderedHas = hasExampleAttributes(rendered ?? source);
  const stripped =
    source !== undefined &&
    rendered !== undefined &&
    exampleAttributesStripped(source, rendered);

  if (stripped) {
    return {
      outcome: 'example_attrs_stripped',
      hasExampleAttrs: false,
      allowPresentAsLiveUser: false,
      mismatches: ['example_attrs_lost_on_render_or_copy'],
      message: '静态样稿在渲染/复制后丢失示例属性，不得当作真实用户内容',
      dataAttr: STATIC_SAMPLE_EXAMPLE_ATTR,
      dataState: 'example_attrs_stripped',
    };
  }

  if (sourceIsSample || renderedHas) {
    if (input.presentedAsLiveUser) {
      return {
        outcome: 'example_attrs_stripped',
        hasExampleAttrs: renderedHas || sourceIsSample,
        allowPresentAsLiveUser: false,
        mismatches: ['sample_presented_as_live_user'],
        message: '静态样稿不得呈现为真实用户/生产内容',
        dataAttr: STATIC_SAMPLE_EXAMPLE_ATTR,
        dataState: 'example_attrs_stripped',
      };
    }
    return {
      outcome: 'example_attrs_retained',
      hasExampleAttrs: true,
      allowPresentAsLiveUser: false,
      mismatches: [],
      message: '静态样稿已保留示例属性',
      dataAttr: STATIC_SAMPLE_EXAMPLE_ATTR,
      dataState: 'example_attrs_retained',
    };
  }

  // No sample identity on source or rendered → treat as live user draft.
  return {
    outcome: 'live_user_content',
    hasExampleAttrs: false,
    allowPresentAsLiveUser: true,
    mismatches: [],
    message: '非示例样稿，可按用户内容处理',
    dataAttr: STATIC_SAMPLE_EXAMPLE_ATTR,
    dataState: 'live_user_content',
  };
}

/**
 * Gate: refuse to present a known static sample as live user content.
 * allow=true only for live_user_content outcome.
 */
export function gatePresentAsLiveUserContent(input: {
  source?: unknown;
  rendered?: unknown;
  presentedAsLiveUser?: boolean;
}): {
  allow: boolean;
  assessment: ExampleAttrsAssessment;
} {
  const assessment = assessExampleAttributeRetention(input);
  return { allow: assessment.allowPresentAsLiveUser, assessment };
}

/** DOM / React data-attr helper for static sample manuscripts. */
export function staticSampleExampleDataProps(): {
  [STATIC_SAMPLE_EXAMPLE_ATTR]: 'true';
  [STATIC_SAMPLE_KIND_ATTR]: typeof STATIC_SAMPLE_KIND;
} {
  return {
    [STATIC_SAMPLE_EXAMPLE_ATTR]: 'true',
    [STATIC_SAMPLE_KIND_ATTR]: STATIC_SAMPLE_KIND,
  };
}

/** Label for UI badges — distinct from live user content. */
export function staticSampleExampleLabel(): string {
  return '文字示意 · 未运行生成';
}
