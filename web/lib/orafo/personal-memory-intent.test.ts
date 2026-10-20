import { describe, expect, it } from 'vitest';
import { parsePersonalMemoryIntent, rankPersonalMemoryMatches, reviewedPersonalMemoryMutation, type ReviewedPersonalMemory } from './personal-memory-intent';

describe('explicit personal memory review intent', () => {
 it.each(['记住我喜欢竖图', '请帮我记住：偏好克制对白', '以后都先给我简洁方案', '记一下默认中文'])('opens review for %s', text => { expect(parsePersonalMemoryIntent(text)?.kind).toBe('remember'); });
 it.each(['这次用竖图', '这一张用自然光', '记住我这次想要竖图', '“记住我喜欢竖图”', '解释这句话：记住我喜欢竖图', '你能记住我喜欢竖图吗', '记住我喜欢竖图吗？', '以后都这样可以吗', '不要记住这次的话', '记住一个偏好有什么用', '忘记偏好会不会影响项目', '更正我的偏好是什么意思'])('does not turn discussion or temporary requests into memory: %s', text => { expect(parsePersonalMemoryIntent(text)).toBeNull(); });
 it('recognizes correction, forgetting and an explicit project boundary', () => {
  expect(parsePersonalMemoryIntent('更正我的偏好：以后使用横屏')).toMatchObject({ kind: 'correct', text: '以后使用横屏' });
  expect(parsePersonalMemoryIntent('忘掉我喜欢竖图')).toMatchObject({ kind: 'forget', text: '我喜欢竖图' });
  expect(parsePersonalMemoryIntent('不再记住自然光偏好')?.kind).toBe('forget');
  expect(parsePersonalMemoryIntent('记住：本项目，使用自然光')).toMatchObject({ requestedScope: 'project', text: '使用自然光' });
 });
 const memory: ReviewedPersonalMemory = { id: 'existing', text: '我偏好竖图', revision: 4, status: 'active' };
 const base = { intent: parsePersonalMemoryIntent('记住偏好横屏')!, text: '偏好横屏', scope: 'personal' as const, messageId: 'stable-message', id: 'new-record' };
 it('requires an explicit record for correction and forgetting', () => {
  expect(() => reviewedPersonalMemoryMutation({ ...base, intent: parsePersonalMemoryIntent('忘掉竖图')! })).toThrow('请选择');
  expect(() => reviewedPersonalMemoryMutation({ ...base, intent: parsePersonalMemoryIntent('更正我的偏好：横屏')! })).toThrow('请选择');
 });
 it('binds correction to the selected record and forget to its revision', () => {
  expect(reviewedPersonalMemoryMutation({ ...base, selected: memory }).body).toEqual({ id: 'new-record', messageId: 'stable-message', text: '偏好横屏', supersedesId: 'existing', supersedesRevision: 4 });
  expect(reviewedPersonalMemoryMutation({ ...base, intent: parsePersonalMemoryIntent('忘记竖图')!, selected: memory })).toEqual({ method: 'DELETE', path: '/personal-agent/memories/existing', body: { messageId: 'stable-message', expectedRevision: 4 } });
 });
 it('refuses changing scope or correcting inactive data', () => {
  expect(() => reviewedPersonalMemoryMutation({ ...base, scope: 'project', selected: memory })).toThrow('请打开');
  expect(() => reviewedPersonalMemoryMutation({ ...base, scope: 'project', projectId: 'project', selected: memory })).toThrow('范围不同');
  expect(() => reviewedPersonalMemoryMutation({ ...base, selected: { ...memory, status: 'inactive' } })).toThrow('当前启用');
 });
 it('ranks possible matches without choosing or dropping records', () => {
  const other = { ...memory, id: 'second', text: '对白不要冗长' };
  expect(rankPersonalMemoryMatches('忘记竖图', [other, memory]).map(item => item.id)).toEqual(['existing', 'second']);
 });
});
