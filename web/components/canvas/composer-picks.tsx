"use client";

import { useEffect, useState, useSyncExternalStore } from "react";
import { Check, Hand, Puzzle, ManualPermission, RefreshCw } from "./canvas-icons";
import { toast } from 'sonner';
import { ModelMark } from "@/components/canvas/model-mark";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import { applySkillInstruction, composerGeneration, filterComposerSkills, getComposerModels, getServerComposerModels, readStarredSkillIds, subscribeComposerModels, writeComposerModel, type ComposerSkillTab } from "@/lib/orafo/composer-picks";
import { fallbackCatalog, pickModel, type CatalogModel, type MediaKind } from "@/lib/orafo/model-catalog";
import { skillFilters, skillTags, skills, type Skill } from "@/lib/studio";
import { ResourceTagFilter, ResourceTags } from '@/components/resource-tags';
import { resourceTagOptions } from '@/lib/orafo/resource-tags';
import "./composer-picks.css";
import { isCreationSkillId, type CreationSkillId } from '@/lib/orafo/creation-skills';

const categories = skillFilters.filter(item => item.id !== "all" && item.id !== "starred");

function stopCanvas(event: { stopPropagation: () => void }) {
  event.stopPropagation();
}

export function ComposerPicks({ models, disabled, instruction, onInstruction, skillOpen, onSkillOpen, onLibrary, onCreationSkill, onUsed }: {
  models: CatalogModel[];
  disabled?: boolean;
  instruction: string;
  onInstruction: (text: string) => void;
  skillOpen: boolean;
  onSkillOpen: (open: boolean) => void;
  onLibrary?: () => void;
  onCreationSkill?: (id: CreationSkillId) => void;
  onUsed?: () => void;
}) {
  const saved = useSyncExternalStore(subscribeComposerModels, getComposerModels, getServerComposerModels);
  const catalog = models.length ? models : fallbackCatalog();
  const [modelOpen, setModelOpen] = useState(false);
  const [permissionOpen, setPermissionOpen] = useState(false);
  const [modality, setModality] = useState<Exclude<MediaKind, "audio">>("image");
  const [tab, setTab] = useState<ComposerSkillTab>("general");
  const [query, setQuery] = useState("");
  const [category, setCategory] = useState("all");
  const [tag, setTag] = useState('');
  const [detail, setDetail] = useState<string | null>(null);
  const [starred, setStarred] = useState<string[]>([]);
  const candidates = filterComposerSkills(skills, tab, query, starred, category);
  const visible = candidates.filter(skill => !tag || skillTags(skill).includes(tag));
  const tagOptions = resourceTagOptions(candidates.map(skill => ({ tags: skillTags(skill) })));
  const listed = catalog.filter(model => model.modality === modality);
  const selectedId = pickModel(catalog, modality, saved[modality])?.id;
  const imageChoice = pickModel(catalog, "image", saved.image);

  useEffect(() => {
    if (!disabled) return;
    onSkillOpen(false);
    setModelOpen(false);
    setPermissionOpen(false);
  }, [disabled, onSkillOpen]);
  useEffect(() => {
    if (!skillOpen) return;
    setModelOpen(false);
    setPermissionOpen(false);
  }, [skillOpen]);
  useEffect(() => {
    if (!skillOpen) return;
    setTab("general");
    setQuery("");
    setCategory("all");
    setTag('');
    setDetail(null);
    setStarred(readStarredSkillIds(skills.map(skill => skill.id)));
  }, [skillOpen]);

  const useSkill = (skill: Skill) => {
    if (isCreationSkillId(skill.id) && onCreationSkill) { onSkillOpen(false); onCreationSkill(skill.id); return; }
    try { onInstruction(applySkillInstruction(skill, instruction)); }
    catch { toast.error('技能和当前要求超出输入上限，请精简要求或从技能详情创建项目'); return; }
    onSkillOpen(false);
    requestAnimationFrame(() => onUsed?.());
  };

  return <>
    <Popover open={modelOpen} onOpenChange={open => { if (disabled) return; setModelOpen(open); if (open) { onSkillOpen(false); setPermissionOpen(false); } }}>
      <PopoverTrigger type="button" className="workspace-compose-icon" aria-label={imageChoice ? `选择模型，当前图片 ${imageChoice.name}` : "选择模型"} title="选择模型" disabled={disabled}><ModelMark model={imageChoice ?? { id: "" }} size={15} /></PopoverTrigger>
      <PopoverContent className="composer-pick composer-pick-model" side="top" align="start" sideOffset={10} onKeyDown={stopCanvas}>
        <div className="composer-pick-body">
          <h3 className="composer-pick-title">选择模型</h3>
          <div className="composer-model-tabs" role="tablist" aria-label="模型类型">
            <button type="button" role="tab" aria-selected={modality === "image"} onClick={() => setModality("image")}>图片</button>
            <button type="button" role="tab" aria-selected={modality === "video"} onClick={() => setModality("video")}>视频</button>
          </div>
          <div className="composer-pick-list" role="listbox" aria-label={modality === "image" ? "图片模型" : "视频模型"}>
            {listed.length === 0 && <p className="composer-pick-empty">这一类还没有模型</p>}
            {listed.map(model => {
              const selected = model.id === selectedId;
              return <button type="button" role="option" aria-selected={selected} className="composer-model-row" data-selected={selected} key={model.id} onClick={() => { writeComposerModel(modality, model.id); setModelOpen(false); }}>
                <span className="composer-model-mark" aria-hidden="true"><ModelMark model={model} size={16} /></span>
                <span className="composer-model-copy"><strong>{model.name}</strong>{model.summary && <small>{model.summary}</small>}</span>
                <em className="composer-model-state">{model.ready ? "已接入" : model.wait || "未接入"}</em>
                {selected && <Check className="composer-model-check" size={15} />}
              </button>;
            })}
          </div>
        </div>
      </PopoverContent>
    </Popover>
    <Popover open={skillOpen} onOpenChange={open => { if (disabled) return; onSkillOpen(open); if (open) { setModelOpen(false); setPermissionOpen(false); } }}>
      <PopoverTrigger type="button" className="workspace-compose-icon" aria-label="选择技能" title="选择技能" disabled={disabled}><Puzzle size={15} /></PopoverTrigger>
      <PopoverContent className="composer-pick composer-pick-skill" side="top" align="start" sideOffset={10} onKeyDown={stopCanvas}>
        <div className="composer-pick-body">
          <div className="composer-skill-head">
            <div className="composer-skill-tabs" role="tablist" aria-label="技能范围">
              {([["general", "通用"], ["starred", "收藏"], ["mine", "我的"]] as const).map(([key, label]) => <button type="button" role="tab" aria-selected={tab === key} key={key} onClick={() => setTab(key)}>{label}</button>)}
            </div>
            <input className="composer-skill-search" aria-label="搜索技能" placeholder="搜索技能" value={query} onChange={event => setQuery(event.target.value)} />
            <select className="composer-skill-filter" aria-label="技能分类" value={category} onChange={event => setCategory(event.target.value)}>
              <option value="all">全部</option>
              {categories.map(item => <option key={item.id} value={item.id}>{item.name}</option>)}
            </select>
          </div>
          <ResourceTagFilter options={tagOptions} selected={tag} onSelect={setTag} label="技能用途" />
          <div className="composer-pick-list" role="listbox" aria-label="技能">
            {visible.length === 0 && <p className="composer-pick-empty">{tab === "mine" ? "还没有自己创建的技能" : tab === "starred" ? "还没有收藏的技能" : "没有匹配的技能"}</p>}
            {visible.map(skill => <div className="composer-skill-row" data-open={detail === skill.id} key={skill.id}>
              <button type="button" role="option" className="composer-skill-main" onClick={() => useSkill(skill)}>
                <span className="composer-skill-mark" aria-hidden="true"><Puzzle size={14} /></span>
                <span className="composer-skill-copy"><strong>{skill.name}</strong><small>{skill.summary}</small><ResourceTags tags={skillTags(skill)} /></span>
              </button>
              <button type="button" className="composer-skill-detail-toggle" aria-expanded={detail === skill.id} onClick={() => setDetail(current => current === skill.id ? null : skill.id)}>详情</button>
              {detail === skill.id && <div className="composer-skill-detail">
                <p>{skill.description}</p>
                <ol>{skill.steps.map(step => <li key={step.title}><strong>{step.title}</strong> {step.text}</li>)}</ol>
              </div>}
            </div>)}
          </div>
          {onLibrary && <button type="button" className="composer-skill-library" onClick={() => { onSkillOpen(false); onLibrary(); }}>在技能库打开</button>}
        </div>
      </PopoverContent>
    </Popover>
    <Popover open={permissionOpen} onOpenChange={open => { if (disabled) return; setPermissionOpen(open); if (open) { onSkillOpen(false); setModelOpen(false); } }}>
      <PopoverTrigger type="button" className="workspace-compose-icon" aria-label="生成权限，当前为手动生成" title="生成权限：手动生成" disabled={disabled}><ManualPermission size={15} /></PopoverTrigger>
      <PopoverContent className="composer-pick composer-pick-permission" side="top" align="start" sideOffset={10} onKeyDown={stopCanvas}>
        <div className="composer-pick-body" role="radiogroup" aria-label="生成权限">
          <button type="button" role="radio" aria-checked="true" className="composer-permission-option" onClick={() => setPermissionOpen(false)}>
            <Hand size={16} /><span><strong>{composerGeneration.manual.title}</strong><small>{composerGeneration.manual.detail}</small></span><Check size={15} />
          </button>
          <button type="button" role="radio" aria-checked="false" className="composer-permission-option" disabled={!composerGeneration.automatic.enabled} title={composerGeneration.automatic.detail}>
            <RefreshCw size={16} /><span><strong>{composerGeneration.automatic.title}</strong><small>{composerGeneration.automatic.detail}</small></span>
          </button>
        </div>
      </PopoverContent>
    </Popover>
  </>;
}
