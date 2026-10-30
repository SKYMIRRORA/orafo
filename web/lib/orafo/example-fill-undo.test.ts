import { describe, expect, it } from 'vitest';
import { captureExampleFillPrior, exampleFillHasPriorContent } from './example-fill-undo';

describe('example-fill-undo', () => {
  const example = { input: '示例文本', options: { case: 'lower' } };

  it('detects prior content worth keeping', () => {
    expect(exampleFillHasPriorContent({ input: '', options: {} }, example)).toBe(true);
    expect(exampleFillHasPriorContent({ input: '', options: { case: 'lower' } }, example)).toBe(false);
    expect(exampleFillHasPriorContent({ input: '我的草稿', options: {} }, example)).toBe(true);
    expect(exampleFillHasPriorContent({ input: '示例文本', options: { case: 'upper' } }, example)).toBe(true);
  });

  it('captures prior only when fill would overwrite', () => {
    expect(captureExampleFillPrior({ input: '', options: { case: 'lower' } }, example)).toBeNull();
    expect(captureExampleFillPrior(example, example)).toBeNull();
    expect(captureExampleFillPrior({ input: '', options: { case: 'upper' } }, example)).toEqual({
      input: '',
      options: { case: 'upper' },
    });
    expect(captureExampleFillPrior({ input: '草稿', options: { case: 'lower' } }, example)).toEqual({
      input: '草稿',
      options: { case: 'lower' },
    });
  });
});
