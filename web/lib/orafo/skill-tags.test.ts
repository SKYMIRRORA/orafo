import { describe, expect, it } from 'vitest';
import { composeSkillPrompt, filterSkills, skillTags, skills } from '../studio.ts';
import { filterComposerSkills } from './composer-picks';

describe('技能用途标签与查找', () => {
 it('全目录有可读用途，已接文字技能不因旧kind展示为出图能力', () => {
  for (const skill of skills) {
   const tags = skillTags(skill);
   expect(tags.length).toBeGreaterThanOrEqual(2);
   expect(new Set(tags).size).toBe(tags.length);
  }
  for (const id of ['script-rewrite', 'cast-sheet', 'shot-prompt']) {
   const tags = skillTags(skills.find(skill => skill.id === id)!);
   expect(tags).toContain('文字创作');
   expect(tags).not.toContain('图像创作');
  }
  expect(skillTags(skills.find(skill => skill.id === 'cast-sheet')!)).toEqual(expect.arrayContaining(['人物', '场景', '视觉设定']));
 });

 it('标签、分类、搜索与收藏取交集，并保留推荐排序', () => {
  const ids = ['cast-sheet', 'script-rewrite'];
  expect(filterSkills(skills, 'starred', '视觉设定', ids, '人物').map(skill => skill.id)).toEqual(['cast-sheet']);
  expect(filterSkills(skills, 'story', '', ids, '人物')).toEqual([]);
  expect(filterSkills(skills, 'all', '', [], '对白').map(skill => skill.id)).toEqual(['script-rewrite']);
  expect(filterSkills(skills, 'all', '', [])[0].featured).toBe(true);
 });

 it('搜索读取使用场景、触发词和标签，并兼容全角及多个关键词', () => {
  const custom = { ...skills[0], tags: ['ＣＡＳＴ'], scene: '限定蓝色帷幕', fits: ['旁白核对'] };
  expect(filterSkills([custom], 'all', 'cast　蓝色帷幕', [])).toEqual([custom]);
  expect(filterSkills([custom], 'all', '旁白核对', [])).toEqual([custom]);
  expect(filterSkills([custom], 'all', 'cast 不存在内容', [])).toEqual([]);
  expect(filterSkills(skills, 'ad', '品牌广告', []).map(skill => skill.id)).toContain('product-ad');
  expect(filterComposerSkills(skills, 'general', '文字创作 对白', []).map(skill => skill.id)).toContain('script-rewrite');
  expect(filterComposerSkills(skills, 'general', '文字创作 不存在内容', [])).toEqual([]);
 });

 it('读取标签返回独立结果，附加标签不改变发送指令', () => {
  const original = skills.find(skill => skill.id === 'shot-prompt')!;
  const prompt = composeSkillPrompt(original, '保留最后一个镜头');
  const tags = skillTags(original);
  tags.push('被修改');
  expect(skillTags(original)).not.toContain('被修改');
  expect(composeSkillPrompt({ ...original, tags: ['自定义用途'] }, '保留最后一个镜头')).toBe(prompt);
 });
});
