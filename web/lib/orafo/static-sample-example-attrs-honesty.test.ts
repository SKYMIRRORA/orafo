import { describe, expect, it } from 'vitest';
import {
  STATIC_SAMPLE_EXAMPLE_ATTR,
  STATIC_SAMPLE_KIND,
  STATIC_SAMPLE_KIND_ATTR,
  assessExampleAttributeRetention,
  exampleAttributesStripped,
  gatePresentAsLiveUserContent,
  hasExampleAttributes,
  markStaticSampleDraft,
  retainExampleAttributes,
  staticSampleExampleDataProps,
  staticSampleExampleLabel,
} from './static-sample-example-attrs-honesty';

describe('markStaticSampleDraft / hasExampleAttributes', () => {
  it('stamps both isExample and sample:true', () => {
    const marked = markStaticSampleDraft({
      presentation: 'sequence',
      input: '示例输入',
      output: '示例输出',
    });
    expect(marked.isExample).toBe(true);
    expect(marked.sample).toBe(true);
    expect(hasExampleAttributes(marked)).toBe(true);
  });

  it('live user draft without flags is not a sample', () => {
    expect(hasExampleAttributes({ input: '我的真实草稿' })).toBe(false);
    expect(hasExampleAttributes(null)).toBe(false);
    expect(hasExampleAttributes(undefined)).toBe(false);
    expect(hasExampleAttributes('sample')).toBe(false);
  });

  it('accepts either isExample or sample alone as present', () => {
    expect(hasExampleAttributes({ isExample: true })).toBe(true);
    expect(hasExampleAttributes({ sample: true })).toBe(true);
    expect(hasExampleAttributes({ isExample: false, sample: false })).toBe(false);
  });
});

describe('retainExampleAttributes', () => {
  it('restores attrs when render/copy drops them', () => {
    const source = markStaticSampleDraft({
      presentation: 'grid' as const,
      input: '九格输入',
      output: '九格输出',
    });
    const stripped = { presentation: 'grid' as const, input: '九格输入', output: '九格输出' };
    expect(hasExampleAttributes(stripped)).toBe(false);
    const retained = retainExampleAttributes(source, stripped);
    expect(retained.isExample).toBe(true);
    expect(retained.sample).toBe(true);
    expect(retained.input).toBe('九格输入');
  });

  it('does not mark live user drafts as samples', () => {
    const live = { input: '用户自己的稿' };
    const next = retainExampleAttributes(live, { input: '用户自己的稿', edited: true });
    expect(hasExampleAttributes(next)).toBe(false);
    expect(next).toEqual({ input: '用户自己的稿', edited: true });
  });

  it('re-completes both flags when only one survived copy', () => {
    const source = markStaticSampleDraft({ body: '示意' });
    const partial = { body: '示意', isExample: true as const };
    const retained = retainExampleAttributes(source, partial);
    expect(retained.isExample).toBe(true);
    expect(retained.sample).toBe(true);
  });
});

describe('exampleAttributesStripped', () => {
  it('true when source sample loses attrs on next', () => {
    const source = markStaticSampleDraft({ id: 's1' });
    expect(exampleAttributesStripped(source, { id: 's1' })).toBe(true);
    expect(exampleAttributesStripped(source, markStaticSampleDraft({ id: 's1' }))).toBe(
      false,
    );
    expect(exampleAttributesStripped({ id: 'u1' }, { id: 'u1' })).toBe(false);
  });
});

describe('assessExampleAttributeRetention', () => {
  it('retained when render keeps attrs', () => {
    const source = markStaticSampleDraft({ input: 'a', output: 'b' });
    const rendered = retainExampleAttributes(source, { input: 'a', output: 'b' });
    const assessment = assessExampleAttributeRetention({ source, rendered });
    expect(assessment.outcome).toBe('example_attrs_retained');
    expect(assessment.hasExampleAttrs).toBe(true);
    expect(assessment.allowPresentAsLiveUser).toBe(false);
    expect(assessment.dataAttr).toBe(STATIC_SAMPLE_EXAMPLE_ATTR);
  });

  it('stripped when render drops attrs', () => {
    const source = markStaticSampleDraft({ input: 'a' });
    const assessment = assessExampleAttributeRetention({
      source,
      rendered: { input: 'a' },
    });
    expect(assessment.outcome).toBe('example_attrs_stripped');
    expect(assessment.allowPresentAsLiveUser).toBe(false);
    expect(assessment.mismatches).toContain('example_attrs_lost_on_render_or_copy');
  });

  it('blocks sample presented as live user even if attrs remain', () => {
    const source = markStaticSampleDraft({ input: '示意' });
    const assessment = assessExampleAttributeRetention({
      source,
      rendered: source,
      presentedAsLiveUser: true,
    });
    expect(assessment.outcome).toBe('example_attrs_stripped');
    expect(assessment.allowPresentAsLiveUser).toBe(false);
    expect(assessment.mismatches).toContain('sample_presented_as_live_user');
  });

  it('live_user_content when neither side is a sample', () => {
    const assessment = assessExampleAttributeRetention({
      source: { input: '真实用户' },
      rendered: { input: '真实用户' },
    });
    expect(assessment.outcome).toBe('live_user_content');
    expect(assessment.allowPresentAsLiveUser).toBe(true);
  });

  it('not_assessable when no drafts given', () => {
    const assessment = assessExampleAttributeRetention({});
    expect(assessment.outcome).toBe('not_assessable');
    expect(assessment.allowPresentAsLiveUser).toBe(false);
  });
});

describe('gatePresentAsLiveUserContent', () => {
  it('allow only for live user drafts', () => {
    expect(
      gatePresentAsLiveUserContent({
        source: { prompt: '我的项目' },
        rendered: { prompt: '我的项目' },
      }).allow,
    ).toBe(true);

    const sample = markStaticSampleDraft({ prompt: '示意' });
    expect(gatePresentAsLiveUserContent({ source: sample, rendered: sample }).allow).toBe(
      false,
    );
    expect(
      gatePresentAsLiveUserContent({
        source: sample,
        rendered: { prompt: '示意' },
      }).allow,
    ).toBe(false);
  });
});

describe('staticSampleExampleDataProps / label', () => {
  it('exposes data-example and data-sample-kind=static', () => {
    const props = staticSampleExampleDataProps();
    expect(props[STATIC_SAMPLE_EXAMPLE_ATTR]).toBe('true');
    expect(props[STATIC_SAMPLE_KIND_ATTR]).toBe(STATIC_SAMPLE_KIND);
    expect(STATIC_SAMPLE_KIND).toBe('static');
  });

  it('label stays the static sample honesty badge', () => {
    expect(staticSampleExampleLabel()).toBe('文字示意 · 未运行生成');
  });
});
