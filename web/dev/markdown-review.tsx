/** Offline UI review only. No API, model call, project creation or publish action. */
import { useState } from 'react';
import { createRoot } from 'react-dom/client';
import { MarkdownViewer } from '../components/markdown-viewer';
import { compileSkillDocument } from '../lib/orafo/skill-content';
import { skills } from '../lib/studio';
import '../app/globals.css';

const sample = [
 '# 从文字，走向画面',
 '',
 '一份清楚的创作说明，可以让故事、人物和拍摄方法沿着同一个方向推进。这是用于检查文档排版的静态样张。',
 '',
 '## 先把故事讲清楚',
 '',
 '写下**主角想要什么**，再交代阻碍他的事。段落只处理一个意思，让读者能顺着文字找到下一步。需要保留的原著事实，可以放进引用。',
 '',
 '> 改编前，先确认人物动机、关键因果和结局。尚未核对的细节，留出待查位置。',
 '',
 '### 准备材料',
 '',
 '- 原著或已经确认的大纲',
 '- 这次需要处理的章节范围',
 '  - 人物在此时已经知道的事',
 '  - 不能提前透露的情节',
 '- 预计时长与叙事重心',
 '',
 '## 把分工放在一起看',
 '',
 '| 材料 | 需要写清的内容 | 完成标准 |',
 '| --- | --- | --- |',
 '| 人物设定 | 目标、阻力与关系 | 行动有动机 |',
 '| 场景说明 | 时间、地点和变化 | 空间能被理解 |',
 '| 分集正文 | 动作、对白和转折 | 每集有完整推进 |',
 '',
 '遇到很长的字段时，表格可以单独横向滚动，正文保持原来的行宽。',
 '',
 '## 留下可以执行的步骤',
 '',
 '1. 阅读材料，标记需要核对的内容。',
 '2. 整理大纲，确认人物的选择与代价。',
 '3. 完成正文，再逐条检查连续性。',
 '',
 '使用 `sourceHash` 记录材料版本，示例参数如下。代码区域保留换行和缩进。',
 '',
 '```json',
 '{',
 '  "document": "第一集创作说明",',
 '  "mode": "manual",',
 '  "note": "这是一行用于检查小屏横向滚动的较长示例文字，复制代码时应保留原来的空格与标点。"',
 '}',
 '```',
 '',
 '## 检查后再往前走',
 '',
 '- [x] 输入材料与处理范围已写明',
 '- [x] 原著事实和改编新增分开记录',
 '- [ ] 等待创作者审阅正文',
 '',
 '~~直接进入媒体生成~~。先把文字审阅完成，再进行下一步。',
 '',
 '继续阅读[准备材料](#准备材料)，或查看 [Markdown 格式说明](https://commonmark.org/help/)。[^review]',
 '',
 '[^review]: 此处仅展示脚注排版，样张没有运行生成。',
 '',
 '![场景参考图片的文字说明](https://example.com/reference.jpg)',
 '',
 '## 文档末尾',
 '',
 '所有内容都读完后，仍可切换到原文，或复制完整 Markdown 留存。',
].join('\n');

function Review() {
 const [source, setSource] = useState('sample');
 const skill = skills.find(item => item.id === 'hit-writer')!;
 const text = source === 'sample' ? sample : compileSkillDocument(skill);
 return <main style={{ maxWidth: 1184, margin: '0 auto', padding: '32px clamp(16px, 4vw, 48px) 64px' }}>
  <div style={{ display: 'flex', alignItems: 'center', justifyContent: 'space-between', gap: 16, flexWrap: 'wrap', marginBottom: 36 }}>
   <div><h1 style={{ fontSize: 24, fontWeight: 500, margin: '0 0 8px', lineHeight: 1.45 }}>文档阅读</h1><p style={{ color: '#aaa', fontSize: 13, margin: 0 }}>组件预览，可检查排版与交互。</p></div>
   <label style={{ display: 'flex', alignItems: 'center', gap: 12, fontSize: 13, color: '#aaa' }}>查看内容<select aria-label="查看内容" value={source} onChange={event => setSource(event.target.value)} style={{ background: '#292929', color: '#ddd', border: '1px solid #444', borderRadius: 7, minHeight: 44, padding: '0 12px', font: 'inherit' }}><option value="sample">Markdown 排版样张</option><option value="skill">真实 Skill 完整指令</option></select></label>
  </div>
  <MarkdownViewer key={source} text={text} title={source === 'sample' ? '创作说明' : skill.name} />
  <footer style={{ marginTop: 48, paddingTop: 20, borderTop: '1px solid #333', fontSize: 12, lineHeight: 1.8, color: '#999' }}>此页为离线组件预览，不会创建项目或调用模型。</footer>
 </main>;
}
document.body.style.overflow = 'auto';
createRoot(document.getElementById('root')!).render(<Review />);
