'use client';

import { hotFilters, hotTemplateImage, visibleHotTemplates, type HotFilter, type HotTemplate } from '@/lib/orafo/hot-templates';
import { StageCover } from './stage-cover';
import './hot-templates.css';

export function HotTemplates({ filter, onFilter, onSkill, onDirector }: {
 filter: HotFilter;
 onFilter: (filter: HotFilter) => void;
 onSkill: (skillId: string) => void;
 onDirector: (preset: string) => void;
}) {
 const items = visibleHotTemplates(filter);
 return <section className="hot-templates" aria-label="热门模板">
  <div className="section-row">
   <div className="discovery-heading">
    <h2>热门模板</h2><p className="hot-templates-note" role="note">导演台为机位预设；标「模」的为提示词模板，不是独立工具运行时。</p>
    <div className="discovery-filters" aria-label="模板分类">
     {hotFilters.map(item => <button type="button" key={item.id} aria-pressed={filter === item.id} onClick={() => onFilter(item.id)}>{item.name}</button>)}
    </div>
   </div>
  </div>
  <div className="hot-grid">
   {items.map(item => <TemplateCard key={item.id} item={item} onSkill={onSkill} onDirector={onDirector} />)}
  </div>
 </section>;
}

function TemplateCard({ item, onSkill, onDirector }: { item: HotTemplate; onSkill: (skillId: string) => void; onDirector: (preset: string) => void }) {
 const image = hotTemplateImage(item);
 const director = item.action.type === 'director';
 const open = () => {
  if (item.action.type === 'director') onDirector(item.action.preset);
  else onSkill(item.action.skillId);
 };
 return <button type="button" className="hot-card" onClick={open}>
  <span className="hot-media">
   {item.action.type === 'director' ? <StageCover preset={item.action.preset} /> : image ? <img src={image} alt="" /> : null}
  </span>
  <span className="hot-caption">
   <strong>{item.title}</strong>
   <small><span className="hot-mark" aria-hidden="true">{director ? '导' : '模'}</span><span>{director ? item.summary : `提示词模板 · ${item.summary}`}</span></small>
  </span>
 </button>;
}
