"use client";

import { Heart, Search, Sparkles } from 'lucide-react';
import { filterSkills, type Skill } from '@/lib/studio';

type SkillLibraryProps = {
 skills: Skill[];
 filter: string;
 query: string;
 starred: string[];
 onOpen: (skill: Skill) => void;
 onTry: (skill: Skill) => void;
 onStar: (id: string) => void;
};

export default function SkillLibrary(props: SkillLibraryProps) {
 const visible = filterSkills(props.skills, props.filter, props.query, props.starred);
 return <div className="skill-library">
  {visible.length ? <div className="skill-capsules">
   {visible.map(skill => {
    const saved = props.starred.includes(skill.id);
    return <article className="skill-row" key={skill.id}>
     <button type="button" className="skill-row-open" onClick={() => props.onOpen(skill)}>
      <span className="skill-row-art"><img src={skill.image} alt="" /></span>
      <span className="skill-row-copy">
       <strong>{skill.name}</strong>
       <small>{skill.summary}</small>
      </span>
     </button>
     <span className="skill-row-actions">
      <button type="button" className={`skill-star${saved ? ' is-on' : ''}`} aria-pressed={saved} aria-label={saved ? `取消收藏 ${skill.name}` : `收藏 ${skill.name}`} onClick={() => props.onStar(skill.id)}>
       <Heart size={15} fill={saved ? 'currentColor' : 'none'} />
      </button>
      <button type="button" className="skill-try" onClick={() => props.onTry(skill)}>使用</button>
     </span>
    </article>;
   })}
  </div> : <div className="empty-state">
   {props.filter === 'starred' ? <Heart size={32} /> : props.query ? <Search size={32} /> : <Sparkles size={32} />}
   <h2>{props.filter === 'starred' ? '还没有收藏的技能' : props.query ? '没有匹配的技能' : '这一类还是空的'}</h2>
  </div>}
 </div>;
}
