import { describe, expect, it } from 'vitest';
import { readExpandPresentation } from './read-expand-honesty';

const briefCopy = {
  whenCollapsed: '查看完整创作要求',
  whenExpanded: '收起创作要求',
} as const;

describe('readExpandPresentation', () => {
  it('keeps state copy, aria-expanded, and panel open in agreement when collapsed', () => {
    const view = readExpandPresentation(false, briefCopy);
    expect(view.stateCopy).toBe('查看完整创作要求');
    expect(view.ariaExpanded).toBe(false);
    expect(view.panelExpanded).toBe(false);
  });

  it('keeps state copy, aria-expanded, and panel open in agreement when expanded', () => {
    const view = readExpandPresentation(true, briefCopy);
    expect(view.stateCopy).toBe('收起创作要求');
    expect(view.ariaExpanded).toBe(true);
    expect(view.panelExpanded).toBe(true);
  });

  it('never reports expanded aria or panel while copy still invites opening', () => {
    const view = readExpandPresentation(false, briefCopy);
    expect(view.stateCopy).toBe(briefCopy.whenCollapsed);
    expect(view.ariaExpanded).toBe(view.panelExpanded);
    expect(view.panelExpanded).toBe(false);
  });

  it('never keeps collapsed copy while panel claims expanded', () => {
    const view = readExpandPresentation(true, briefCopy);
    expect(view.stateCopy).not.toBe(briefCopy.whenCollapsed);
    expect(view.ariaExpanded).toBe(true);
    expect(view.panelExpanded).toBe(true);
  });
});
