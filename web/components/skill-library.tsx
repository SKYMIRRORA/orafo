"use client";

import { Heart, Search, Sparkles } from 'lucide-react';
import { useState } from 'react';
import { filterSkills, isPromptTemplateSkill, skillTags, type Skill } from '@/lib/studio';
import { resourceTagOptions } from '@/lib/orafo/resource-tags';
import { ResourceTagFilter, ResourceTags } from './resource-tags';
import { FunctionHelp } from './function-help';
import { ResilientImage } from './resilient-image';
import './skill-library.css';

type SkillLibraryProps = {
 skills: Skill[];
 filter: string;
 query: string;
 starred: string[];
 embedded?: boolean;
 onResetFilters?: () => void;
 onOpen: (skill: Skill) => void;
 onTry: (skill: Skill) => void;
 onStar: (id: string) => void;
 onClearQuery?: () => void;
};

export default function SkillLibrary(props: SkillLibraryProps) {
 const [tag, setTag] = useState('');
 const candidates = filterSkills(props.skills, props.filter, props.query, props.starred);
 const options = resourceTagOptions(candidates.map(skill => ({ tags: skillTags(skill) })));
 const visible = filterSkills(props.skills, props.filter, props.query, props.starred, tag);
 return <div className="skill-library">
  {!props.embedded && <div style={{display:'flex',justifyContent:'flex-end',marginBottom:12}}><FunctionHelp topic="skills" /></div>}
  <p className="skill-library-note" role="note">下列条目多为提示词模板：打开后注入创作提示，不表示独立工具运行时。</p>
  <div className={props.embedded ? "crh-meta skill-library-controls" : "skill-library-controls"}><ResourceTagFilter options={options} selected={tag} onSelect={setTag} label="技能用途标签" /><p className="skill-results-count" role="status" aria-live="polite">{visible.length} 个技能{tag && ` · ${tag}`}</p>{props.embedded && <FunctionHelp topic="skills" compact />}</div>
  {visible.length ? <div className="skill-capsules">
   {visible.map(skill => {
    const saved = props.starred.includes(skill.id);
    return <article className="skill-row" key={skill.id}>
     <button type="button" className="skill-row-open" onClick={() => props.onOpen(skill)}>
      <span className="skill-row-art"><ResilientImage src={skill.image} alt="" /></span>
      <span className="skill-row-copy">
       <strong>{skill.name}</strong>
       <small>{isPromptTemplateSkill(skill) ? `提示词模板 · ${skill.summary}` : skill.summary}</small>
       <ResourceTags tags={skillTags(skill)} />
      </span>
     </button>
     <span className="skill-row-actions">
      <button type="button" className={`skill-star${saved ? ' is-on' : ''}`} aria-pressed={saved} aria-label={saved ? `取消收藏 ${skill.name}` : `收藏 ${skill.name}`} onClick={() => props.onStar(skill.id)}>
       <Heart size={15} fill={saved ? 'currentColor' : 'none'} />
      </button>
      <button type="button" className="skill-try" onClick={() => props.onTry(skill)}>{isPromptTemplateSkill(skill) ? "使用模板" : "使用"}</button>
     </span>
    </article>;
   })}
  </div> : <div className="empty-state">
   {props.filter === 'starred' ? <Heart size={32} /> : props.query ? <Search size={32} /> : <Sparkles size={32} />}
   <h2>{tag || props.query ? '没有匹配的技能' : props.filter === 'starred' ? '还没有收藏的技能' : '这一类暂无技能'}</h2>
   <div className="skill-empty-actions">
    {tag && <button type="button" className="skill-clear-tag" onClick={() => setTag('')}>清除标签筛选</button>}
    {props.query && props.onClearQuery && <button type="button" className="skill-clear-tag" onClick={() => props.onClearQuery?.()}>清除搜索</button>}
    {(tag || props.query || props.filter !== 'all') && <button type="button" className="skill-clear-tag" onClick={() => { setTag(''); if (props.onResetFilters) props.onResetFilters(); else props.onClearQuery?.(); }}>查看全部技能</button>}
   </div>
  </div>}
 </div>;
}
