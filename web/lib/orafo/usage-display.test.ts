import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it } from 'vitest';
import { ModelStatus } from '@/components/model-status';
import type { Usage } from './runtime';

const usage: Usage = {
 caps: { images: 80 },
 used: { images: 3, videoSeconds: 0, speechSeconds: 0, textTokens: 120 },
 project: null,
 measurements: {
  images: { unit: 'image', countingPolicy: 'pre_dispatch_reservation', certainty: 'reserved' },
  videoSeconds: { unit: 'second', countingPolicy: 'not_collected', certainty: 'unknown' },
  speechSeconds: { unit: 'second', countingPolicy: 'not_collected', certainty: 'unknown' },
  textTokens: { unit: 'token', countingPolicy: 'provider_reported_only', certainty: 'reported' },
 },
};
const render = (value: Usage) => renderToStaticMarkup(createElement(ModelStatus, {
 capabilities: [{ id: 'image.generate', available: true, model: 'image-01' }], usage: value,
}));

describe('usage meaning in model settings', () => {
 it('does not equate reserved calls with successful images or missing collection with zero', () => {
  const html = render(usage);
  expect(html).toContain('图片额度记录：3 / 80 张');
  expect(html).toContain('可能包含未实际发出的项目');
  expect(html).toContain('不代表实际计费或成功出图');
  expect(html).toContain('视频：供应商尚未回报');
  expect(html).toContain('配音：供应商尚未回报');
  expect(html).toContain('不把缺少的数字写成 0');
  expect(html).toContain('120 tokens（仅供应商已报告）');
  expect(html).toContain('已配置 · image-01');
  expect(html).not.toContain('已出图');
  expect(html).not.toContain('视频 0 秒');
 });

 it('does not invent a measurement policy for old servers, even with nonzero totals', () => {
  const html = render({ ...usage, measurements: undefined, used: { images: 3, videoSeconds: 123, speechSeconds: 60, textTokens: 120 } });
  expect(html).toContain('统计口径未提供');
  expect(html).toContain('开发期上限 80 张');
  expect(html).not.toContain('123 秒');
  expect(html).not.toContain('120 tokens');
  expect(html).not.toContain('图片额度记录：3');
 });

 it('does not coerce unknown policies or invalid counters into known usage', () => {
  const html = render({ ...usage, used: { ...usage.used, images: Number.NaN, textTokens: -1 }, measurements: {
   ...usage.measurements, videoSeconds: { unit: 'second', countingPolicy: 'future_policy', certainty: 'unknown' },
  } });
  expect(html).toContain('视频：统计口径未提供');
  expect(html).not.toContain('NaN');
  expect(html).not.toContain('-1 tokens');
  expect(html).not.toContain('不代表实际计费或成功出图');
 });

 it('shows only reported seconds when a later collector declares their meaning', () => {
  const html = render({ ...usage, caps: { images: null }, used: { ...usage.used, speechSeconds: 90 }, measurements: {
   ...usage.measurements, speechSeconds: { unit: 'second', countingPolicy: 'provider_reported_only', certainty: 'reported' },
  } });
  expect(html).toContain('图片额度记录：3 张（服务端未设限制）');
  expect(html).toContain('仍按已授权的开发额度执行');
  expect(html).not.toContain('不设开发期上限');
  expect(html).toContain('配音：1.5 分钟（仅已报告）');
 });

 it('does not claim every unavailable capability has missing credentials', () => {
  const html = renderToStaticMarkup(createElement(ModelStatus, { capabilities: [
   { id: 'video.generate', available: false, model: 'configured-but-unsupported' },
  ], usage }));
  expect(html).toContain('未就绪');
  expect(html).toContain('配置与模型支持情况');
  expect(html).not.toContain('未配置');
 });
});
