import { describe, expect, it } from 'vitest';
import { projectCollectionHeading, projectResumeAction, projectResumeEyebrow } from './project-collection-copy';

describe('project-collection-copy', () => {
  it('marks archived collection identity', () => {
    expect(projectResumeEyebrow('archived')).toBe('最近已归档');
    expect(projectCollectionHeading('archived')).toBe('已归档项目');
    expect(projectResumeAction('archived')).toBe('打开查看');
  });

  it('keeps active wording for other filters', () => {
    expect(projectResumeEyebrow('all')).toBe('继续上次创作');
    expect(projectCollectionHeading('all')).toBe('全部项目');
    expect(projectResumeAction('active')).toBe('继续创作');
  });
});
