import { describe, expect, it } from 'vitest';
import { projectNeedsLoad } from './project-open';

describe('open-project load decision', () => {
  const projects = [{ id: 'a' }, { id: 'b' }];
  it('skips loading when the target is already in the active list', () => {
    expect(projectNeedsLoad('a', projects)).toBe(false);
    expect(projectNeedsLoad('b', projects)).toBe(false);
  });
  it('requires loading for archived, unknown or empty targets', () => {
    expect(projectNeedsLoad('c', projects)).toBe(true);
    expect(projectNeedsLoad('a', [])).toBe(true);
    expect(projectNeedsLoad('', projects)).toBe(true);
  });
});
