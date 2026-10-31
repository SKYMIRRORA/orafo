import { describe, expect, it } from 'vitest';
import { composeSkillPrompt, createProject, skills } from '../studio.ts';
import { compileSkillDocument, getSkillGuide, skillAuthoringRules, skillAuthoringTemplate, skillUseNotice } from './skill-content.ts';

describe('Skill 创作内容合同', () => {
 it('为全部目录逐条提供输入、交付、验收与静态示例', () => {
  expect(skills).toHaveLength(20);
  expect(new Set(skills.map(skill => skill.id)).size).toBe(skills.length);
  const guides = skills.map(getSkillGuide);
  for (const guide of guides) {
   expect(guide.outcome.length).toBeGreaterThan(15);
   expect(guide.inputs.some(input => input.required)).toBe(true);
   expect(guide.outputs.length).toBeGreaterThanOrEqual(2);
   expect(guide.checks.length).toBeGreaterThanOrEqual(3);
   expect(guide.example.input).toBeTruthy();
   expect(guide.example.output).toBeTruthy();
   expect(guide.example.isExample).toBe(true);
   expect(guide.example.sample).toBe(true);
   expect(guide.source.note).toContain('示意');
   expect(guide.boundaries.join('\n')).toContain('原任务 ID');
   expect(guide.boundaries.join('\n')).toContain('审阅后采用');
  }
  expect(new Set(guides.map(guide => guide.outcome)).size).toBe(skills.length);
  expect(new Set(guides.map(guide => guide.example.output)).size).toBe(skills.length);
 });

 it('保留原核心方法并在项目截断前留出需求空间', () => {
  for (const skill of skills) {
   const document = compileSkillDocument(skill);
   expect(document).toContain(skill.prompt);
   expect(document).toContain('## 需要什么输入');
   expect(document).toContain('## 怎样检查');
   expect(document).toContain('原创静态结构示意，未实际运行');
   expect(document.length).toBeLessThanOrEqual(3200);
  }
  expect(() => compileSkillDocument({ ...skills[0], prompt: '长方法'.repeat(1500) })).toThrow('超过 3200');
 });

 it('不能用通用文案掩盖未注册条目，也不让调用者污染内容', () => {
  expect(() => getSkillGuide({ ...skills[0], id: 'unreviewed' })).toThrow('尚未编写创作标准');
  const guide = getSkillGuide(skills[0]);
  guide.inputs[0].help = '已污染';
  guide.checks.push('已污染');
  expect(getSkillGuide(skills[0]).inputs[0].help).not.toBe('已污染');
  expect(getSkillGuide(skills[0]).checks).not.toContain('已污染');
 });

 it('显示、复制与项目保留同一完整指令，超长要求不静默丢失', () => {
  for(const skill of skills){
   const idea = '保留最后一处要求。'.repeat(60) + '🎬';
   const prompt = composeSkillPrompt(skill, idea);
   expect(prompt).toBe(`${compileSkillDocument(skill)}\n\n创作需求：${idea}`);
   expect(createProject({title:'Skill合同核查',prompt,kind:skill.kind,style:skill.style,ratio:skill.ratio,remake:skill.remake}).prompt).toBe(prompt);
  }
  expect(()=>composeSkillPrompt(skills[0],'要求'.repeat(2000))).toThrow('超过 600');
 });

 it('600 Unicode要求完整保留，超限拒绝而非截断', () => {
  const skill = skills.find(item => item.id === 'story-short')!;
  const exact = '🎬'.repeat(599) + '界';
  expect(composeSkillPrompt(skill, exact)).toBe(`${compileSkillDocument(skill)}\n\n创作需求：${exact}`);
  expect(() => composeSkillPrompt(skill, exact + '尾')).toThrow('600');
 });

 it('保留不同任务的停止条件与事实边界', () => {
  const byId = (id: string) => getSkillGuide(skills.find(skill => skill.id === id)!);
  expect(byId('script-doctor').boundaries.join()).toContain('不输出新稿');
  expect(byId('shot-prompt').boundaries.join()).toContain('缺任一必要卡');
  expect(byId('music-mv').checks.join()).toContain('未读取音频');
  expect(byId('female-serial').checks.join()).toContain('不能用前三集代替整季');
  expect(byId('social-story').boundaries.join()).toContain('亲历');
  expect(byId('cast-sheet').source.url).toContain('/fdb7b7c58017e3eae64eca382c2a85ede368dab0/');
  expect(byId('cast-sheet').source.note).toContain('非原包');
  expect(byId('script-rewrite').source.url).toContain('/51115f18d160aa8b2ac5813e4432b6f0b425358f/');
  expect(byId('script-rewrite').boundaries.join()).toContain('原句替换');
 });

 it('创作标准与使用提示明确真实媒体、费用和示例层级', () => {
  expect(skillAuthoringRules.length).toBeGreaterThanOrEqual(8);
  expect(skillAuthoringTemplate).toContain('缺料处理');
  expect(skillAuthoringTemplate).toContain('原任务 ID');
  expect(skillAuthoringTemplate).toContain('原创静态示意');
  expect(skillUseNotice).toContain('不会自动调用模型');
  expect(skillUseNotice).toContain('生成与收费需另行确认');
 });
});
