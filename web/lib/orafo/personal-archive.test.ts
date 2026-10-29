import { describe, expect, it } from 'vitest';
import { PERSONAL_MEMORY_SEARCH_LIMIT, archiveFacts, archiveHeadline, correctionLineage, filterArchiveMemories, memoryReach, reachLabel, turnMemoryNote, type ArchiveMemory } from './personal-archive';

const memory = (patch: Partial<ArchiveMemory> & Pick<ArchiveMemory, 'id'>): ArchiveMemory => ({
  text: patch.id, status: 'active', revision: 1, ...patch,
});

describe('personal archive reach', () => {
  const project = 'project-1';
  it('searches active personal memories and the open project only', () => {
    expect(memoryReach(memory({ id: 'own' }), project)).toBe('searchable');
    expect(memoryReach(memory({ id: 'here', projectId: project }), project)).toBe('searchable');
    expect(memoryReach(memory({ id: 'elsewhere', projectId: 'project-2' }), project)).toBe('held');
    expect(memoryReach(memory({ id: 'paused', status: 'inactive' }), project)).toBe('held');
    expect(memoryReach(memory({ id: 'closed-project', projectId: project }))).toBe('held');
  });
  it('names why a record will or will not be searched', () => {
    expect(reachLabel(memory({ id: 'own' }), project)).toBe('个人通用 · 可检索');
    expect(reachLabel(memory({ id: 'here', projectId: project }), project)).toBe('当前项目 · 可检索');
    expect(reachLabel(memory({ id: 'elsewhere', projectId: 'project-2' }), project)).toBe('其他项目 · 检索不到');
    expect(reachLabel(memory({ id: 'paused', projectId: project, status: 'inactive' }), project)).toBe('当前项目 · 检索不到');
    expect(reachLabel(memory({ id: 'closed', projectId: project }))).toBe('未打开的项目 · 检索不到');
  });
  it('keeps a correction chain even when the old record is gone', () => {
    const previous = memory({ id: 'old', text: '竖屏', status: 'inactive' });
    const current = memory({ id: 'new', text: '横屏', supersedesId: 'old' });
    expect(correctionLineage([previous, current])).toEqual([{ current, previous }]);
    expect(correctionLineage([memory({ id: 'orphan', supersedesId: 'missing' })])[0].previous).toBeUndefined();
    expect(correctionLineage([memory({ id: 'plain' })])).toEqual([]);
  });
  it('filters the panel list by body text and status without touching retrieval reach', () => {
    const own = memory({ id: 'own', text: '偏好竖屏与自然光' });
    const here = memory({ id: 'here', projectId: project, text: '这个项目克制对白' });
    const paused = memory({ id: 'paused', text: '不再用横屏', status: 'inactive' });
    const all = [own, here, paused];
    expect(filterArchiveMemories(all)).toEqual(all);
    expect(filterArchiveMemories(all, { query: '自然光' })).toEqual([own]);
    expect(filterArchiveMemories(all, { query: '对白' })).toEqual([here]);
    expect(filterArchiveMemories(all, { query: '自然光', status: 'inactive' })).toEqual([]);
    expect(filterArchiveMemories(all, { status: 'inactive' })).toEqual([paused]);
    expect(filterArchiveMemories(all, { query: '  克制  ' })).toEqual([here]);
    expect(filterArchiveMemories([], { query: '任意' })).toEqual([]);
  });
  it('states the profile, the eight-item search, and the off switch', () => {
    expect(PERSONAL_MEMORY_SEARCH_LIMIT).toBe(8);
    const facts = archiveFacts({ searchable: 3, held: 2, projectOpen: true });
    expect(facts.profile).toContain('整段放进下一轮');
    expect(facts.search).toContain('3 条');
    expect(facts.search).toContain('一次最多 8 条');
    expect(facts.search).toContain('记下的先后');
    expect(facts.held).toContain('2 条');
    expect(facts.optOut).toContain('使用个人记忆');
    expect(archiveFacts({ searchable: 0, held: 0, projectOpen: false }).search).toContain('打开那个项目');
    expect(archiveHeadline('loading', 0)).toContain('正在读取');
    expect(archiveHeadline('error', 0)).toContain('不会把它当成没有偏好');
    expect(archiveHeadline('ready', 0)).toContain('还没有可以检索');
    expect(turnMemoryNote(false)).toContain('不放称呼');
    expect(turnMemoryNote(true)).toContain('8 条');
  });
});
