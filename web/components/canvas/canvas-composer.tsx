"use client";

import { useCallback, useEffect, useRef, useState } from 'react';
import { ArrowUp, ChevronDown, LoaderCircle, Plus, X } from 'lucide-react';
import { toast } from 'sonner';
import { ComposerMic } from '@/components/canvas/composer-mic';
import { insertDictationText } from '@/lib/orafo/dictation';
import { AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle } from '@/components/ui/alert-dialog';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu';
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover';
import type { AiJob } from '@/lib/ai-contract';
import { agentNames, nodeLabels, skills, type ChatTurn, type NodeKind, type StoryCard } from '@/lib/studio';
import { isCreationSkillId } from '@/lib/orafo/creation-skills';
import { composerInputLocked } from '@/lib/orafo/canvas-composer-gates';
import './canvas-composer.css';

type CanvasComposerProps = {
 tab: 'agent' | 'prompt';
 kind: NodeKind;
 title: string;
 prompt: string;
 assistant: string;
 messages: ChatTurn[];
 image: string;
 style?: string;
 ratio?: string;
 movement?: string;
 duration?: number;
 characters: StoryCard[];
 scenes: StoryCard[];
 linkedCharacters: string[];
 linkedScenes: string[];
 job?: AiJob;
 onCancel: () => void;
 onRetry: () => void;
 onSignIn: () => void;
 selectionCount?: number;
 canDictate?: boolean;
 onPrompt: (value: string) => void;
 onAssistant: (value: string) => void;
 onSubmit: () => void;
 onAttach: () => void;
 onClearImage: () => void;
 onMovement?: (value: string) => void;
 onDuration?: (value: number) => void;
 line?: string;
 onLine?: (value: string) => void;
 speechBlocked?: string | null;
 onSpeech?: () => void;
 speechOffers?: { takeId: string; selected: boolean; adopt?: boolean }[];
 speechBusy?: boolean;
 onAdoptSpeech?: (takeId: string) => void;
 caption?: { text: string; startTick: number; endTick: number } | null;
 onCaption?: (next: { text: string; startTick: number; endTick: number }) => void;
 onToggleLink?: (kind: 'characters' | 'scenes', id: string) => void;
 onTitle?: (value: string) => void;
 onSkill: (prompt: string) => void;
 onCreationSkill?: (id: import('@/lib/orafo/creation-skills').CreationSkillId) => void;
 onLibrary?: () => void;
 onSettings?: () => void;
 onCollapse: () => void;
 onTab: (tab: 'agent' | 'prompt') => void;
 onJump?: (id: string) => void;
 onOpenScript?: () => void;
 focusToken?: number;
 count?: number;
 onCount?: (count: number) => void;
 generateBlocked?: string | null;
 quoteLabel?: string | null;
 quotePending?: boolean;
 quoteBlocked?: string | null;
 references?: { entityId: string; url: string }[];
 onAddReference?: (file: File) => void;
 onRemoveReference?: (entityId: string) => void;
 readOnlyReason?: string | null;
 canEdit?: boolean;
 canSubmit?: boolean;
};

export function GenerateCountDialog({ open, cards, count, quote, pending, blocked, onOpenChange, onConfirm }: { open: boolean; cards: number; count: number; quote?: string | null; pending?: boolean; blocked?: string | null; onOpenChange: (open: boolean) => void; onConfirm: () => void }) {
 const total = cards * count;
 return (
  <AlertDialog open={open} onOpenChange={onOpenChange}>
   <AlertDialogContent className="canvas-surface canvas-modal canvas-confirm-dialog">
    <AlertDialogHeader>
     <AlertDialogTitle>确认生成数量</AlertDialogTitle>
     <AlertDialogDescription>将为 {cards} 张卡片各生成 {count} 张，共 {total} 张图片。{quote ? ` ${quote}` : pending ? " 正在核对本次积分。" : ""}</AlertDialogDescription>
     {count > 1 && <p>本批按上面的总额上限确认，支持同一卡片 2–4 张顺序生成。前一张完成后才开始下一张；取消、失败或结果未知时停止后续派发。刷新后只跟踪原批次，不创建新批次。</p>}
    </AlertDialogHeader>
    {blocked && <p role="alert">{blocked}</p>}
    <AlertDialogFooter>
     <AlertDialogCancel>取消</AlertDialogCancel>
     <AlertDialogAction disabled={!!pending || !!blocked || !quote} onClick={onConfirm}>开始生成</AlertDialogAction>
    </AlertDialogFooter>
   </AlertDialogContent>
  </AlertDialog>
 );
}

function ReferencePopover({ references, onAdd, onRemove }: { references: { entityId: string; url: string }[]; onAdd?: (file: File) => void; onRemove?: (entityId: string) => void }) {
 const input = useRef<HTMLInputElement>(null);
 const shown = references;
 const full = references.length >= 3;
 return (
  <Popover>
   <PopoverTrigger className="picker-pill" aria-label="参考图">参考图{shown.length > 0 ? ` ${shown.length}` : ''}</PopoverTrigger>
   <PopoverContent className="reference-popover canvas-surface" align="start" side="top">
    {shown.length > 0 && <div className="reference-list">{shown.map(item => (
     <div className="reference-thumb" key={item.entityId}>
      <img src={item.url} alt="" />
      <button type="button" aria-label="移除参考图" onClick={() => onRemove?.(item.entityId)}><X size={10} /></button>
     </div>
    ))}</div>}
    <button type="button" className="secondary-button" disabled={full || !onAdd} title={full ? '最多 3 张参考图' : undefined} onClick={() => input.current?.click()}>添加参考图</button>
    {full && <p className="reference-cap">最多 3 张参考图</p>}
    <input className="sr-only" ref={input} type="file" accept="image/jpeg,image/png,image/gif,image/webp,image/avif" tabIndex={-1} onChange={event => { const file = event.target.files?.[0]; event.target.value = ''; if (file) onAdd?.(file); }} />
   </PopoverContent>
  </Popover>
 );
}

const movements = ['按描述', '固定镜头', '缓慢推进', '缓慢拉远', '横向移动', '环绕镜头', '俯拍下降'];
const durations = [2, 3, 4, 5, 6, 8, 10, 12, 15];

export function CanvasComposer(props: CanvasComposerProps) {
 const speechHint = props.speechBlocked?.includes('ORAFO_TTS_') ? '配音服务尚未配置' : props.speechBlocked;
 const gates = composerInputLocked({ readOnlyReason: props.readOnlyReason, canEdit: props.canEdit, canSubmit: props.canSubmit });
 const box = useRef<HTMLTextAreaElement>(null);
 const lineBox = useRef<HTMLTextAreaElement>(null);
 const captionBox = useRef<HTMLTextAreaElement>(null);
 const log = useRef<HTMLDivElement>(null);
 const agent = props.tab === 'agent';
 const value = agent ? props.assistant : props.prompt;
 const multi = (props.selectionCount ?? 1) > 1;
 const slash = value.startsWith('/') ? value.slice(1).trim().toLowerCase() : null;
 const slashList = slash == null ? [] : skills.filter(item => !slash || item.name.toLowerCase().includes(slash) || item.summary.toLowerCase().includes(slash));
 const fit = (el: HTMLTextAreaElement) => {
  const top = el.scrollTop, left = el.scrollLeft;
  el.style.height = '0';
  el.style.height = `${Math.min(agent ? 88 : 96, Math.max(agent ? 44 : 56, el.scrollHeight))}px`;
  el.scrollTop = top; el.scrollLeft = left;
 };
 const latestFit = useRef(fit); latestFit.current = fit;
 const resize = useRef<ResizeObserver | null>(null);
 const bindBox = useCallback((el: HTMLTextAreaElement | null) => {
  resize.current?.disconnect(); resize.current = null; box.current = el;
  if (!el) return;
  latestFit.current(el);
  let width = el.clientWidth;
  if (typeof ResizeObserver !== 'undefined') {
   resize.current = new ResizeObserver(() => {
    if (!el.isConnected || el.clientWidth === width) return;
    width = el.clientWidth; latestFit.current(el);
   });
   resize.current.observe(el);
  }
 }, []);
 useEffect(() => { if (box.current) fit(box.current); }, [value, props.tab, props.title]);
 useEffect(() => { if (props.focusToken) box.current?.focus(); }, [props.focusToken]);
 useEffect(() => { log.current?.scrollTo({ top: log.current.scrollHeight }); }, [props.messages, agent]);
 const [captionText, setCaptionText] = useState(props.caption?.text ?? '');
 const [captionStart, setCaptionStart] = useState(props.caption ? String(props.caption.startTick / 1000) : '');
 const [captionEnd, setCaptionEnd] = useState(props.caption ? String(props.caption.endTick / 1000) : '');
 useEffect(() => {
  setCaptionText(props.caption?.text ?? '');
  setCaptionStart(props.caption ? String(props.caption.startTick / 1000) : '');
  setCaptionEnd(props.caption ? String(props.caption.endTick / 1000) : '');
 }, [props.caption?.text, props.caption?.startTick, props.caption?.endTick]);
 const saveCaption = () => {
  const start = Number(captionStart);
  const end = Number(captionEnd);
  if (!Number.isFinite(start) || !Number.isFinite(end)) return;
  const startTick = Math.round(start * 1000);
  const endTick = Math.round(end * 1000);
  if (!Number.isSafeInteger(startTick) || !Number.isSafeInteger(endTick)) return;
  props.onCaption?.({ text: captionText, startTick, endTick });
 };
 const write = (next: string) => {
  if (agent) props.onAssistant(next);
  else props.onPrompt(next);
 };
 const dictate = (current: string, field: HTMLTextAreaElement | null, limit: number, transcript: string, commit: (value: string) => void) => {
  const next = insertDictationText(current, field?.selectionStart ?? current.length, field?.selectionEnd ?? current.length, limit, transcript);
  if (next.status === 'full') { toast.error('这里已经写满了，语音没有写进去'); return; }
  commit(next.value);
  requestAnimationFrame(() => field?.setSelectionRange(next.caret, next.caret));
 };
 const pickSkill = (text: string, id?: string) => {
  if (props.job?.status === 'running') return;
  if (id && isCreationSkillId(id) && props.onCreationSkill) { props.onCreationSkill(id); return; }
  if (agent) {
   write('');
   props.onSkill(text);
   return;
  }
  props.onSkill(text);
 };
 const linked = [
  ...props.characters.filter(card => props.linkedCharacters.includes(card.id)),
  ...props.scenes.filter(card => props.linkedScenes.includes(card.id)),
 ];
 const placeholder = agent
  ? `跟${agentNames[props.kind]}说你想改什么`
  : props.kind === 'character' ? '外貌、衣服、标志物'
  : props.kind === 'scene' ? '空间、光线、天气'
  : props.kind === 'script' ? '谁在这里，发生了什么'
  : '谁在这里，在做什么';

 return (
  <section className={`canvas-composer canvas-composer-refined is-${props.tab}`}>
   <header className="composer-head">
    <div className="composer-subject">
     <span className="composer-thumb">
      {props.image ? <img src={props.image} alt="" /> : <i>{nodeLabels[props.kind].slice(0, 1)}</i>}
     </span>
     <div className="composer-subject-copy">
      <small>{multi ? `${props.selectionCount} 个节点` : agentNames[props.kind]}</small>
      {props.onTitle
       ? <input aria-label="节点名称" maxLength={50} value={props.title} disabled={gates.editBlocked} title={gates.reason} onChange={event => props.onTitle?.(event.target.value)} />
       : <strong>{props.title || '未命名'}</strong>}
     </div>
    </div>
    <div className="composer-mode" role="tablist" aria-label="编辑方式">
     <button type="button" role="tab" aria-selected={agent} className={agent ? 'is-on' : ''} onClick={() => props.onTab('agent')}>Agent</button>
     <button type="button" role="tab" aria-selected={!agent} className={!agent ? 'is-on' : ''} onClick={() => props.onTab('prompt')}>Prompt</button>
    </div>
    <button className="composer-collapse" onClick={props.onCollapse} aria-label="收起"><ChevronDown size={16} /></button>
   </header>
   {props.kind === 'script' && props.onOpenScript && <button type="button" className="secondary-button" onClick={props.onOpenScript}>展开剧本 · 文档与对话</button>}
   {agent && props.messages.length === 0 && <div className="agent-log composer-context"><h3>创作对话</h3><p>选中画面，描述你希望修改的细节。</p>{props.image && <img src={props.image} alt="当前画面" />}<small>{props.prompt || '从一句具体的想法开始，让创作助手帮你完善这个节点。'}</small></div>}
   {agent && props.messages.length > 0 && (
    <div className="agent-log" ref={log}>{props.messages.slice(-6).map((item, index) => <p className={item.role === 'agent' ? 'is-agent' : 'is-user'} key={`${index}-${item.text.slice(0, 12)}`}><em>{item.role === 'agent' ? agentNames[props.kind] : '你'}</em>{item.text}</p>)}</div>
   )}
   <div className="composer-input">
    <textarea
     ref={bindBox}
     data-voice-ignore
     className="canvas-prompt"
     aria-label={agent ? '给 Agent 的要求' : '提示词'}
     value={value}
     disabled={gates.editBlocked}
     title={gates.reason}
     onChange={event => { if (gates.editBlocked) return; write(event.target.value); fit(event.target); }}
     onKeyDown={event => {
      if (event.key === 'Escape' && slash != null) {
       event.preventDefault();
       write('');
       return;
      }
      if (slash != null && event.key === 'Enter' && !event.shiftKey && slashList[0] && !event.nativeEvent.isComposing) {
       event.preventDefault();
       pickSkill(slashList[0].prompt, slashList[0].id);
       return;
      }
      if (event.key === 'Enter' && (event.ctrlKey || event.metaKey || agent && !event.shiftKey) && !event.nativeEvent.isComposing) {
       event.preventDefault();
       if (props.job?.status !== 'running' && !gates.submitBlocked) props.onSubmit();
      }
     }}
     maxLength={agent ? 2000 : 4000}
     placeholder={placeholder}
    />
    {slash != null && (
     <div className="composer-slash">
      {slashList.slice(0, 6).map(item => <button key={item.id} type="button" onClick={() => pickSkill(item.prompt, item.id)}><strong>{item.name}</strong><span>{item.summary}</span></button>)}
      {props.onLibrary && <button type="button" className="is-more" onClick={props.onLibrary}>浏览技能库</button>}
      {!slashList.length && <p>没有匹配的技能</p>}
     </div>
    )}
   </div>
   {props.kind === 'shot' && props.onLine && (
    <div className="composer-speech">
     <label>
      <span className="speech-label">台词<ComposerMic available={!!props.canDictate} onText={text => dictate(props.line ?? '', lineBox.current, 4000, text, next => props.onLine?.(next))} /></span>
      <textarea ref={lineBox} data-voice-ignore aria-label="台词" value={props.line ?? ''} onChange={event => props.onLine?.(event.target.value)} />
     </label>
     <button type="button" disabled={!!props.speechBlocked} title={speechHint ?? undefined} onClick={() => { if (!props.speechBlocked) props.onSpeech?.(); }}>配音</button>
     {speechHint ? <p>{speechHint}</p> : null}
     {(props.speechOffers ?? []).map((offer, index, offers) => {
      const label = offer.adopt ? '采用这句配音' : '写上字幕';
      return <button key={offer.takeId} type="button" disabled={props.speechBusy} aria-label={offers.length > 1 ? `${label} ${index + 1}` : undefined} onClick={() => props.onAdoptSpeech?.(offer.takeId)}>{label}</button>;
     })}
     {props.caption && (
      <>
       <label>
        <span className="speech-label">字幕<ComposerMic available={!!props.canDictate} onText={text => dictate(captionText, captionBox.current, 4000, text, setCaptionText)} /></span>
        <textarea ref={captionBox} data-voice-ignore aria-label="字幕" value={captionText} onChange={event => setCaptionText(event.target.value)} />
       </label>
       <div className="caption-times">
        <label>
         <span>开始</span>
         <input aria-label="字幕开始" inputMode="decimal" value={captionStart} onChange={event => setCaptionStart(event.target.value)} />
        </label>
        <label>
         <span>结束</span>
         <input aria-label="字幕结束" inputMode="decimal" value={captionEnd} onChange={event => setCaptionEnd(event.target.value)} />
        </label>
       </div>
       <button type="button" onClick={saveCaption}>保存字幕</button>
      </>
     )}
    </div>
   )}
   {props.job && <div className="ai-job-status" role="status" aria-live="polite">
    <span>{props.job.status === 'running' ? <><LoaderCircle size={14} className="animate-spin" />正在创作…</> : props.job.message}</span>
    {props.job.status === 'running' ? <button type="button" onClick={props.onCancel}>取消</button> : props.job.loginRequired ? <button type="button" onClick={props.onSignIn}>登录并继续</button> : <button type="button" onClick={props.onRetry}>重试</button>}
   </div>}
   <div className="prompt-controls">
    <div className="prompt-options composer-utilities" role="group" aria-label="编辑工具">
     <button type="button" className="slash-trigger" title="输入 / 调用技能" onClick={() => { write(value.startsWith('/') ? value : '/'); box.current?.focus(); }}>/</button>
     <ComposerMic available={!!props.canDictate} disabled={props.job?.status === 'running'} onText={text => dictate(value, box.current, agent ? 2000 : 4000, text, write)} />
     {agent ? null : (
      <>
       {props.kind !== 'script' && (props.image
        ? <div className="composer-ref"><button onClick={props.onAttach} aria-label="上传画面"><img src={props.image} alt="" /></button><button aria-label="去掉画面" onClick={props.onClearImage}><X size={10} /></button></div>
        : <button className="attach-control" title="上传画面" aria-label="上传画面" onClick={props.onAttach}><Plus size={16} /></button>)}
       {props.kind !== 'script' && <ReferencePopover references={props.references ?? []} onAdd={props.onAddReference} onRemove={props.onRemoveReference} />}
       {props.kind === 'shot' && props.onJump && linked.map(card => (
        <button key={card.id} type="button" className="composer-chip" title={card.title} onClick={() => props.onJump?.(card.id)}>
         {card.image ? <img src={card.image} alt="" /> : <i>{card.title.slice(0, 1)}</i>}
        </button>
       ))}
      </>
     )}
    </div>
    {!agent && <div className="composer-parameters" role="group" aria-label="生成参数">
       {props.onSettings && props.style && <button type="button" className="picker-pill" onClick={props.onSettings}>{props.style}</button>}
       {props.onSettings && props.ratio && <button type="button" className="picker-pill" onClick={props.onSettings}>{props.ratio}</button>}
       {props.kind !== 'script' && props.onCount && (
        <DropdownMenu>
         <DropdownMenuTrigger className="picker-pill">{props.count ?? 2} 张<ChevronDown size={12} /></DropdownMenuTrigger>
         <DropdownMenuContent className="canvas-menu">{[1, 2, 3, 4].map(item => <DropdownMenuItem key={item} onSelect={() => props.onCount?.(item)}>{item} 张</DropdownMenuItem>)}</DropdownMenuContent>
        </DropdownMenu>
       )}
       {props.kind === 'shot' && props.onMovement && props.onDuration && (
        <>
         <DropdownMenu>
          <DropdownMenuTrigger className="picker-pill">{props.movement}<ChevronDown size={12} /></DropdownMenuTrigger>
          <DropdownMenuContent className="canvas-menu">{movements.map(item => <DropdownMenuItem key={item} onSelect={() => props.onMovement?.(item)}>{item}</DropdownMenuItem>)}</DropdownMenuContent>
         </DropdownMenu>
         <DropdownMenu>
          <DropdownMenuTrigger className="picker-pill">{props.duration}s<ChevronDown size={12} /></DropdownMenuTrigger>
          <DropdownMenuContent className="canvas-menu">{durations.map(item => <DropdownMenuItem key={item} onSelect={() => props.onDuration?.(item)}>{item}s</DropdownMenuItem>)}</DropdownMenuContent>
         </DropdownMenu>
         {(props.characters.length > 0 || props.scenes.length > 0) && props.onToggleLink && (
          <DropdownMenu>
           <DropdownMenuTrigger className="picker-pill">关联<ChevronDown size={12} /></DropdownMenuTrigger>
           <DropdownMenuContent className="canvas-menu">
            {props.characters.map(card => <DropdownMenuItem key={card.id} onSelect={() => props.onToggleLink?.('characters', card.id)}>{props.linkedCharacters.includes(card.id) ? '✓ ' : ''}{card.title}</DropdownMenuItem>)}
            {props.scenes.map(card => <DropdownMenuItem key={card.id} onSelect={() => props.onToggleLink?.('scenes', card.id)}>{props.linkedScenes.includes(card.id) ? '✓ ' : ''}{card.title}</DropdownMenuItem>)}
           </DropdownMenuContent>
          </DropdownMenu>
         )}
        </>
       )}
    </div>}
    <div className="composer-actions">
     {agent
      ? <button className="prompt-submit" aria-label="发送" disabled={!props.assistant.trim() || props.job?.status === 'running' || gates.submitBlocked} title={gates.submitReason} onClick={props.onSubmit}><ArrowUp size={16} /></button>
      : <button className="composer-run" onClick={props.onSubmit} disabled={props.job?.status === 'running' || gates.submitBlocked || (props.kind !== 'script' && (!!props.generateBlocked || !!props.quoteBlocked || !!props.quotePending))} title={gates.submitReason ?? (props.kind !== 'script' ? props.quoteBlocked ?? props.generateBlocked ?? undefined : undefined)}>{props.kind === 'script' ? '生成分镜' : props.quotePending ? '正在核价' : `生成 ${props.count ?? 2} 张${props.quoteLabel ? ` · ${props.quoteLabel}` : ''}`}</button>}
    </div>
   </div>
  </section>
 );
}
