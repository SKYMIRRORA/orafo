import { describe, expect, it } from 'vitest';
import { recentProjectsExcludingResume } from './recent-projects-rail';

describe('recentProjectsExcludingResume', () => {
  const projects = [
    { id: 'a', updatedAt: 30 },
    { id: 'b', updatedAt: 20 },
    { id: 'c', updatedAt: 10 },
    { id: 'd', updatedAt: 40 },
  ];

  it('drops resume ids and keeps newest first', () => {
    expect(recentProjectsExcludingResume(projects, ['d', 'a'], 4).map(p => p.id)).toEqual(['b', 'c']);
  });

  it('respects limit', () => {
    expect(recentProjectsExcludingResume(projects, [], 2).map(p => p.id)).toEqual(['d', 'a']);
  });

  it('returns empty when all excluded', () => {
    expect(recentProjectsExcludingResume(projects, ['a', 'b', 'c', 'd'])).toEqual([]);
  });
});
