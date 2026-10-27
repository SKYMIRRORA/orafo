"use client";

import { useMemo, useState } from 'react';
import { ArrowUpRight, BookOpen, Check, Copy, Search } from 'lucide-react';
import './account-card-theme.css';
import './legacy-help-center.css';

const articles = [
 { id: 'start', title: '从一句想法开始', tag: '开始创作', intro: '先把想要的内容写清楚，再选择制作方式。', steps: ['在首页输入创作想法，也可以点创作起点，将示例填入输入框。', '选择创作模式和已接入的模型，需要参考图时先添加参考。', '检查内容与参数后再点开始创作；填入示例和打开页面都不会自动制作。'] },
 { id: 'canvas', title: '在画布里继续修改', tag: '画布操作', intro: '围绕具体节点修改，让每一步都有明确对象。', steps: ['从项目列表打开原工程，点选要修改的图像、文字或镜头。', '保留需要继续使用的原素材，再修改提示词或明确发起下一步。', '候选结果需要人工核对和采用；不要把看到结果当成已经替换原稿。'] },
 { id: 'save', title: '保存与重新打开', tag: '项目管理', intro: '从原项目继续，避免为同一件事重复建工程。', steps: ['在项目页找到之前的工程并打开，继续编辑已有内容。', '保存时留意成功或失败提示，离开前处理尚未保存的修改。', '需要转移工程时，使用页面已有的工程导出和导入入口；视频文件与可编辑工程用途不同。'] },
 { id: 'assets', title: '使用素材与参考', tag: '素材', intro: '选择与当前任务有关的素材，再明确它的用途。', steps: ['从侧栏素材或项目内素材入口查看已有文件。', '需要指定外观或构图时，将对应图片加入参考。', '参考素材不等于已经采用的成片素材，制作结果仍需核对。'] },
 { id: 'recovery', title: '制作失败或一直等待', tag: '常见问题', intro: '先查原任务的状态，保留当前内容。', steps: ['打开原工程或创作动态，查看实际任务提示。', '网络中断时先查询原任务；状态未确认前不要反复新建和重新制作。', '按页面提供的恢复或重试动作继续。没有明确完成提示时，保留原任务记录。'] },
 { id: 'billing', title: '会员、积分与订单', tag: '账户', intro: '从右上角会员中心比较方案和查看账户。', steps: ['打开会员中心，选择月付或年付，比较五档方案的实际权益。', '价格、积分与可用容量以当前页面读取到的账户信息为准。', '选择方案后核对确认内容；打开页面和切换周期不会创建订单。'] },
 { id: 'messages', title: '消息与创作动态', tag: '消息', intro: '公告与制作任务分开查看。', steps: ['侧栏消息用于查看工作室消息与未读内容。', '右上角个人菜单中的创作动态显示近期制作记录和可继续处理的任务。', '读取失败时点重新读取；缺少数据的提示不等于任务已经消失。'] },
];

/** Read-only help for a frontend that still runs against the legacy API. */
export function LegacyHelpCenter() {
 const [query, setQuery] = useState('');
 const [selected, setSelected] = useState('start');
 const [copied, setCopied] = useState(false);
 const [copyError, setCopyError] = useState(false);
 const visible = useMemo(() => articles.filter(article => `${article.title} ${article.tag} ${article.intro} ${article.steps.join(' ')}`.includes(query.trim())), [query]);
 const article = visible.find(item => item.id === selected) ?? visible[0];
 const copy = async () => {
  try { await navigator.clipboard.writeText(`遇到的问题\n\n所在页面\n\n操作步骤\n\n页面提示\n\n预期结果\n`); setCopied(true); setCopyError(false); }
  catch { setCopyError(true); }
 };
 return <div className="legacy-help-center account-card-surface">
  <label className="legacy-help-search"><Search size={18}/><input aria-label="搜索使用指南" value={query} onChange={event => setQuery(event.target.value)} placeholder="搜索画布、保存、积分…"/></label>
  <div className="legacy-help-layout">
   <nav className="account-surface-card" aria-label="使用指南">{visible.map(item => <button type="button" key={item.id} aria-current={article?.id === item.id ? 'page' : undefined} onClick={() => setSelected(item.id)}><span>{item.tag}</span>{item.title}<ArrowUpRight size={14}/></button>)}</nav>
   {article ? <article className="account-surface-card"><div className="legacy-help-article-heading account-surface-hero"><div className="legacy-help-topic"><BookOpen size={16}/>{article.tag}</div><h2>{article.title}</h2><p>{article.intro}</p></div><ol>{article.steps.map(step => <li key={step}>{step}</li>)}</ol><div className="legacy-help-feedback"><div><strong>仍然遇到问题？</strong><span>整理所在页面、操作步骤和提示，方便说明问题。</span></div><button type="button" onClick={() => void copy()}>{copied ? <Check size={16}/> : <Copy size={16}/>} {copied ? '已复制说明模板' : '复制问题说明'}</button>{copyError && <span role="status">暂时无法复制，请手动记录页面与操作步骤。</span>}</div></article> : <div className="legacy-help-empty account-surface-card"><Search size={24}/><h2>没有找到相关指南</h2><p>试试“保存”“参考”或“积分”。</p><button type="button" onClick={() => setQuery('')}>查看全部指南</button></div>}
  </div>
 </div>;
}
