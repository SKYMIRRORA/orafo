"use client";

import { useEffect, useLayoutEffect, useRef, useState, useSyncExternalStore, type ReactNode } from 'react';
import { ArrowDown, ArrowUp, BookOpen, Check, ChevronDown, CircleAlert, Clapperboard, FileText, ImageIcon, ListTodo, LoaderCircle, LocateFixed, MessageCirclePlus, Minus, PanelsTopLeft, Plus, Sparkles, Square, Workflow } from 'lucide-react';
import { Hand, RefreshCw } from './canvas-icons';
import { toast } from 'sonner';
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuLabel, DropdownMenuRadioGroup, DropdownMenuRadioItem, DropdownMenuTrigger } from '@/components/ui/dropdown-menu';
import { ComposerMic } from '@/components/canvas/composer-mic';
import { StudioCompose } from '@/components/canvas/media-studio';
import { useAccountControls } from '@/lib/orafo/use-account-controls';
import { AccountControlsStatus } from '../account-controls-status';
import { composerGeneration, getComposerModels, getComposerModelsServerSnapshot, subscribeComposerModels, writeComposerModel } from '@/lib/orafo/composer-picks';
import { useModelCatalog, type MediaComposeRequest, type MediaKind } from '@/lib/orafo/model-catalog';
import { ComposerPicks } from '@/components/canvas/composer-picks';
import { CreationModeMenu } from '@/components/canvas/creation-mode-menu';
import { ConversationHistory, ConversationMessageOrigin, ConversationRecordControls, NodeConversationViewTabs, NodeTrajectoryList, useNodeRecordView, type NodeConversationHistoryControls, type NodeConversationMessage, type NodeFocusRunRequest } from '@/components/canvas/conversation-history';
import type { NodeConversationTurn } from '@/lib/orafo/node-conversation-history';
import { DirectorSettings } from '@/components/canvas/director-settings';
import { insertDictationText } from '@/lib/orafo/dictation';
import type { CreativeMode, ScriptTask } from '@/lib/orafo/script-assistant';
import type { CanvasToolProgress } from '@/lib/orafo/canvas-assistant';
import type { ProductionSummary } from '@/lib/orafo/production';
import { honestProductionProgressTally, productionProgressBadgeCount, productionProgressHasActivity, productionProgressTitle } from '@/lib/orafo/production-progress-honesty';
import { nodeLabels, type ConversationEntry, type NodeKind } from '@/lib/studio';
import './workspace-assistant.css';
import { BRAND_NAME } from '@/lib/brand';

const MODES = [
 { key: 'general', label: '全能创作', description: '构思、文字与画面，围绕当前节点一起创作', Icon: Sparkles },
 { key: 'screenwriter', label: '剧本创编', description: '原创剧本或故事改编，先把人物、大纲和分集立住', Icon: BookOpen },
 { key: 'director', label: '导演执导', description: '推敲场面调度、镜头语言与画面衔接', Icon: Clapperboard },
] as const;

const TASK_LABELS = { running: '生成中', failed: '需要处理', waiting: '新候选' };

export type WorkspaceAssistantProps = {
 initial?: boolean;
 focusToken?: number;
 onSkills?: () => void;
 onCreationSkill?: (id: import('@/lib/orafo/creation-skills').CreationSkillId) => void;
 onStartScript?: (task: ScriptTask) => void;
 projectTitle?: string;
 projectId: string;
 branchId?: string;
 targetId: string;
 documents?: { id: string; title: string; onOpen: () => void }[];
 /** Exact source revision/content; callbacks stay live and are not scroll input. */
 documentsVersion?: string | number;
 mentions?: { id: string; title: string; kind: NodeKind }[];
 references?: { id: string; title: string; kind: NodeKind }[];
 onMention?: (id: string) => void;
 floating?: boolean;
 chatFloating?: boolean;
 onChatForm?: () => void;
 onCollapse?: () => void;
 onOpenWorkflow?: () => void;
 title: string;
 kind: NodeKind;
 prompt: string;
 image: string;
 mode: CreativeMode;
 task?: ScriptTask;
 canDictate?: boolean;
 onMode: (mode: CreativeMode, task?: ScriptTask) => void;
 instruction: string;
 onInstruction: (text: string) => void;
 messages: NodeConversationMessage[];
 conversationTurns?: NodeConversationTurn[] | null;
 history?: NodeConversationHistoryControls;
 conversations: ConversationEntry[];
 activeConversationId: string;
 scriptId: string;
 blockedConversationCards: string[];
 onConversation: (id: string) => boolean | Promise<boolean>;
 onReadRun?: (runId: string) => void | Promise<void>;
 busy: boolean;
 toolProgress?: CanvasToolProgress;
 toolActivity?: ReactNode;
 error?: string;
 proposal?: { title: string; prompt: string } | null;
 issues: string[];
 onSend: () => void;
 onCancel: () => void;
 onApply: () => void;
 onDiscard: () => void;
 onOpenScript: () => void;
 onPrepare?: () => void;
 onEdit: () => void;
 onReset: () => void;
 onFocus: () => void;
 onGenerate: () => void;
 onOpenAutomation?: () => void;
 generateBlocked?: string | null;
 studio?: MediaKind;
 onExitStudio?: () => void;
 onStudioSubmit?: (request: MediaComposeRequest) => void;
 ratio?: string;
 onRatio?: (ratio: string) => void;
 summary: ProductionSummary;
 onProgress: () => void;
 onFocusTask: (cardId: string) => void;
 activity?: ReactNode;
 focusRunRequest?: NodeFocusRunRequest | null;
};

function citedMentions<T extends { id: string; title: string }>(text: string, items: T[]) {
 const named = items.filter(item => item.title.trim()).sort((a, b) => b.title.length - a.title.length);
 const found: T[] = [];
 let rest = text;
 while (rest.includes('@')) {
  let at = -1;
  let hit: T | undefined;
  for (const item of named) {
   const index = rest.indexOf(`@${item.title}`);
   if (index >= 0 && (at < 0 || index < at)) { at = index; hit = item; }
  }
  if (!hit || at < 0) break;
  if (!found.some(item => item.id === hit.id)) found.push(hit);
  rest = rest.slice(at + hit.title.length + 1);
 }
 return found;
}

function Message({ turn, mentions, onLocate, onReadRun, onShowNodeRecord, focused }: { turn: NodeConversationMessage; mentions: { id: string; title: string }[]; onLocate?: (id: string) => void; onReadRun?: (runId: string) => void | Promise<void>; onShowNodeRecord?: (runId: string) => void; focused?: boolean }) {
 const user = turn.role === 'user';
 const parts = citedMentions(turn.text, mentions);
 let rest = turn.text;
 const pieces: { key: string; id?: string; text: string }[] = [];
 parts.forEach((item, index) => {
  const token = `@${item.title}`;
  const at = rest.indexOf(token);
  if (at < 0) return;
  if (at > 0) pieces.push({ key: `t-${index}`, text: rest.slice(0, at) });
  pieces.push({ key: item.id, id: item.id, text: token });
  rest = rest.slice(at + token.length);
 });
 if (rest) pieces.push({ key: 'tail', text: rest });
 return <article className={`workspace-message ${user ? 'is-user' : 'is-agent'}${focused ? ' is-focused' : ''}`} data-message-id={turn.id}>
  <ConversationMessageOrigin message={turn} onReadRun={onReadRun} onShowNodeRecord={onShowNodeRecord} />
  <div className="workspace-message-copy">{pieces.map(piece => piece.id ? <button type="button" key={piece.key} className="workspace-mention-link" onClick={() => onLocate?.(piece.id!)}>{piece.text}</button> : <span key={piece.key}>{piece.text}</span>)}</div>
 </article>;
}

export function WorkspaceAssistant(props: WorkspaceAssistantProps) {
 const frame = useRef<HTMLElement>(null);
 const record = useNodeRecordView(props.activeConversationId, props.focusRunRequest);
 const composeActionFocus = useRef<'input' | 'skill' | null>(null);
 const log = useRef<HTMLDivElement>(null);
 useEffect(() => { /* wave-b-focus-scroll */
  if (record.view !== 'chat' || !record.focusRunId || !log.current) return;
  const match = Array.from(log.current.querySelectorAll('[data-message-id]')).filter(el => el.classList.contains('is-focused')).at(-1);
  match?.scrollIntoView({ block: 'center', behavior: 'smooth' });
 }, [record.view, record.focusRunId, props.messages.length]);
 const box = useRef<HTMLTextAreaElement>(null);
 useEffect(() => { if (props.focusToken) box.current?.focus(); }, [props.focusToken]);
 const composing = useRef(false);
 const stick = useRef(true);
 const olderAnchor = useRef<{ threadId: string; firstId?: string; height: number; top: number } | null>(null);
 useEffect(() => { stick.current = true; setMentionOpen(false); }, [props.activeConversationId]);
 const [showJump, setShowJump] = useState(false);
 const [mentionOpen, setMentionOpen] = useState(false);
 const [mentionQuery, setMentionQuery] = useState('');
 const [mentionIndex, setMentionIndex] = useState(0);
 const [pictureOpen, setPictureOpen] = useState(false);
 const [pictureBroken, setPictureBroken] = useState(false);
 const [skillOpen, setSkillOpen] = useState(false);
 useEffect(() => {
  if (!mentionOpen) return;
  const close = (event: PointerEvent) => {
   const target = event.target;
   if (!(target instanceof Node)) return;
   if (box.current?.contains(target)) return;
   if (target instanceof Element && target.closest("#workspace-mentions")) return;
   setMentionOpen(false);
  };
  document.addEventListener("pointerdown", close, true);
  return () => document.removeEventListener("pointerdown", close, true);
 }, [mentionOpen]);
 const [audioModelId, setAudioModelId] = useState<string>();
 const savedModels = useSyncExternalStore(subscribeComposerModels, getComposerModels, getComposerModelsServerSnapshot);
 const {controls:accountControls,client:controlsClient,state:controlsState,captureCurrent: captureControls}=useAccountControls();
 const models = useModelCatalog();
 const studioModel = props.studio === 'audio' ? audioModelId : props.studio ? savedModels[props.studio] : undefined;
 useEffect(() => { setAudioModelId(undefined); }, [props.studio]);
 const currentMode = MODES.find(item => item.key === props.mode) ?? MODES[0];
 const modeDescription = props.mode === 'screenwriter' && props.task === 'adaptation' ? '把已有故事改编成可拍的剧本，人物和结局先保住' : props.mode === 'screenwriter' && props.task === 'original' ? '从一句话写成原创剧本，先写背景、人物和大纲' : currentMode.description;
 const progressTally = honestProductionProgressTally(props.summary);
 const progressActive = productionProgressHasActivity(progressTally);
 const progressBadge = productionProgressBadgeCount(progressTally);
 const progressTitle = productionProgressTitle(progressTally);
 const historyBlocked = !!(props.history?.loading || props.history?.importing || props.history?.readOnlyReason) || !!props.history?.draft?.server && !props.history.draft.server.canSubmit;
 const ready = !!props.instruction.trim() && !props.busy && !historyBlocked;
 const cited = citedMentions(props.instruction, props.mentions ?? []);
 const references = props.references ?? [];
 useEffect(() => { setPictureBroken(false); setPictureOpen(false); }, [props.image, props.title]);
 useEffect(() => {
  if (!pictureOpen) return;
  const onKey = (event: KeyboardEvent) => { if (event.key === 'Escape') setPictureOpen(false); };
  window.addEventListener('keydown', onKey);
  return () => window.removeEventListener('keydown', onKey);
 }, [pictureOpen]);
 const blocked = !!props.generateBlocked || props.busy || historyBlocked;
 const heading = props.projectTitle?.trim() || '剧本、人物与镜头创作';
 const prompts = props.kind === 'script'
  ? props.task === 'adaptation' ? ['把现有故事改编成可拍的大纲', '检查改编有没有改掉人物和结局'] : ['梳理故事大纲', '检查人物与情节的连续性']
  : props.mode === 'director' ? ['推敲这个镜头的构图与调度', '检查与前后镜头的衔接']
  : props.mode === 'screenwriter' ? props.task === 'adaptation' ? ['按原文改编这一段', '指出改编和原文不一致的地方'] : ['完善这个节点的故事细节', '检查人物设定与剧情是否一致']
  : ['做一条30秒短剧', '画一张竖屏海报'];

 useEffect(() => {
  const element = frame.current;
  if (!element) return;
  const toggle = (event: Event) => {
   const target = event.target;
   if (!(target instanceof HTMLDetailsElement) || !target.open || !target.matches('.workspace-production, .workspace-text-tasks')) return;
   element.querySelectorAll<HTMLDetailsElement>('.workspace-production[open], .workspace-text-tasks[open]').forEach(item => { if (item !== target) item.open = false; });
  };
  element.addEventListener('toggle', toggle, true);
  return () => element.removeEventListener('toggle', toggle, true);
 }, []);

 const syncScroll = () => {
  const element = log.current;
  if (!element) return;
  const near = element.scrollHeight - element.scrollTop - element.clientHeight < 72;
  stick.current = near;
  setShowJump(!near && element.scrollHeight > element.clientHeight + 80);
 };

 const loadOlder = async () => {
  if (!props.history?.onLoadOlder || props.history.loadingOlder) return;
  const element = log.current;
  const anchor = element ? { threadId: props.activeConversationId, firstId: props.messages[0]?.id, height: element.scrollHeight, top: element.scrollTop } : null;
  olderAnchor.current = anchor; stick.current = false;
  try { await props.history.onLoadOlder(); }
  finally { requestAnimationFrame(() => { if (olderAnchor.current === anchor) olderAnchor.current = null; }); }
 };
 useLayoutEffect(() => {
  const anchor = olderAnchor.current, element = log.current;
  if (!anchor || !element) return;
  if (anchor.threadId !== props.activeConversationId) { olderAnchor.current = null; return; }
  if (anchor.firstId && props.messages.findIndex(message => message.id === anchor.firstId) < 1) return;
  element.scrollTop = anchor.top + element.scrollHeight - anchor.height;
  olderAnchor.current = null;
 }, [props.messages, props.activeConversationId]);

 const documentTitles = JSON.stringify((props.documents ?? []).map(({ id, title }) => [id, title]));
 useEffect(() => {
  const element = log.current;
  if (element && !props.messages.length && !props.busy && !props.proposal && !props.error) element.scrollTop = 0;
  else if (element && stick.current) element.scrollTop = element.scrollHeight;
  syncScroll();
 }, [props.messages, props.busy, props.proposal, props.error, documentTitles, props.documentsVersion, props.initial, props.projectId, props.branchId, props.targetId, props.scriptId, props.activeConversationId]);

 useEffect(() => {
  const element = box.current;
  if (!element) return;
  element.style.height = '0px';
  element.style.height = `${Math.max(props.initial ? 60 : 74, Math.min(144, element.scrollHeight))}px`;
 }, [props.instruction, props.initial]);

 const suggest = (text: string) => { props.onInstruction(text); box.current?.focus(); };
 const mentions = (props.mentions ?? []).filter(item => {
  const query = mentionQuery.trim().toLowerCase();
  return !query || item.title.toLowerCase().includes(query);
 }).slice(0, 8);
 const watchMention = (value: string, caret: number) => {
  const match = value.slice(0, caret).match(/@([^\s@]*)$/);
  if (!match) { setMentionOpen(false); return; }
  setMentionQuery(match[1]);
  setMentionIndex(0);
  setMentionOpen(true);
 };
 const pickMention = (item: { id: string; title: string }) => {
  const field = box.current;
  const value = props.instruction;
  const caret = field?.selectionStart ?? value.length;
  const before = value.slice(0, caret).replace(/@([^\s@]*)$/, () => `@${item.title} `);
  const next = `${before}${value.slice(caret)}`.slice(0, 2000);
  props.onInstruction(next);
  props.onMention?.(item.id);
  setMentionOpen(false);
  const pos = Math.min(before.length, next.length);
  requestAnimationFrame(() => { const nextField = box.current; nextField?.focus(); nextField?.setSelectionRange(pos, pos); });
 };
 const openMentions = () => {
  const field = box.current;
  const value = props.instruction;
  const caret = field?.selectionStart ?? value.length;
  const before = value.slice(0, caret);
  const insert = /@([^\s@]*)$/.test(before) ? '' : `${before && !before.endsWith(' ') ? ' ' : ''}@`;
  const next = `${before}${insert}${value.slice(caret)}`.slice(0, 2000);
  props.onInstruction(next);
  const pos = before.length + insert.length;
  setMentionQuery('');
  setMentionIndex(0);
  setMentionOpen(true);
  requestAnimationFrame(() => { const nextField = box.current; nextField?.focus(); nextField?.setSelectionRange(pos, pos); });
 };
 const spoken = (text: string) => {
  const previous = props.instruction;
  const field = box.current;
  const next = insertDictationText(previous, field?.selectionStart ?? previous.length, field?.selectionEnd ?? previous.length, 2000, text);
  if (next.status === 'full') { toast.error('这里已经写满了，语音没有写进去'); return; }
  props.onInstruction(next.value);
  if (!previous.trim() && !props.busy && !historyBlocked) props.onSend();
 };
 const jump = () => {
  const element = log.current;
  if (!element) return;
  stick.current = true;
  element.scrollTo({ top: element.scrollHeight, behavior: 'smooth' });
  setShowJump(false);
 };

 const studioTitle = props.studio === 'image' ? '图片' : props.studio === 'video' ? '视频' : props.studio === 'audio' ? '音频' : '';
 return <aside ref={frame} className={`workspace-assistant${props.initial ? ' is-initial' : ''}${props.floating ? ' is-floating' : ''}${props.studio ? ' is-studio' : ''}`} data-studio={props.studio || 'talk'} aria-label={studioTitle ? `${studioTitle}创作` : '创作助手'} onKeyDown={event => event.stopPropagation()}>
  <header className="workspace-assistant-head">
   <div><strong>{studioTitle || (props.initial ? '新对话' : heading)}</strong>{props.studio && <button type="button" className="workspace-studio-back" onClick={props.onExitStudio}>回到对话</button>}</div>
   <div className="workspace-assistant-tools">
    <button type="button" aria-label="新建对话" title="新建对话" disabled={props.busy || props.history?.loading || props.history?.importing || (!props.messages.length && !props.proposal && !props.history?.readOnlyReason)} onClick={props.onReset}><MessageCirclePlus size={16} /></button>
    <ConversationHistory entries={props.conversations} activeId={props.activeConversationId} scriptId={props.scriptId} blockedCardIds={props.blockedConversationCards} onSelect={props.onConversation} history={props.history} />
    <DirectorSettings projectId={props.projectId} branchId={props.branchId} projectTitle={props.projectTitle || '当前项目'} onOpenAutomation={props.onOpenAutomation} />
    <button type="button" aria-label="查看制作进度" title={progressTitle} onClick={props.onProgress}><ListTodo size={15} />{progressBadge != null && <b>{progressBadge}</b>}</button>
    {!props.initial && <button type="button" aria-label="编辑当前描述" title="编辑描述" onClick={props.onEdit}><FileText size={15} /></button>}
    {props.onOpenWorkflow && <button type="button" aria-label="打开工作流" title="工作流" onClick={props.onOpenWorkflow}><PanelsTopLeft size={15} /></button>}
    {props.onChatForm && <button type="button" className="workspace-chat-form" aria-pressed={!!props.chatFloating} aria-label={props.chatFloating ? '切换为侧栏' : '切换为浮窗'} title={props.chatFloating ? '切换为侧栏' : '切换为浮窗'} onClick={props.onChatForm}><Square size={15} /></button>}
    {props.onCollapse && <button type="button" aria-label="收起对话浮窗" title="收起" onClick={props.onCollapse}><Minus size={15} /></button>}
   </div>
  </header>

  <div ref={log} data-draft-scroll={`assistant-log-${props.activeConversationId||props.scriptId}`} data-draft-scroll-basis={props.messages.map(message=>message.id).join(",")} className="workspace-chat" role="log" aria-label="创作对话" aria-live="polite" aria-relevant="additions text" onScroll={syncScroll}>
   <ConversationRecordControls history={props.history} onLoadOlder={loadOlder} />
   <NodeConversationViewTabs value={record.view} onChange={record.setView} />
   {!props.floating && props.image && !pictureBroken && props.kind !== 'script' && <button type="button" className="workspace-picture" aria-label={`查看${props.title || '当前节点'}的画面`} onClick={() => setPictureOpen(true)}><img src={props.image} alt="" onError={() => setPictureBroken(true)} /></button>}
   {pictureOpen && props.image && <div className="workspace-picture-dialog" role="dialog" aria-label={`${props.title || '当前节点'}的画面`} onClick={event => { if (event.currentTarget === event.target) setPictureOpen(false); }}><div><img src={props.image} alt="" /><div><button type="button" onClick={() => { setPictureOpen(false); props.onFocus(); }}>定位到画布</button><button type="button" onClick={() => setPictureOpen(false)}>关闭</button></div></div></div>}
   {!props.initial && !!props.documents?.length && <div className="workspace-doc-row">{props.documents.map(document => <button type="button" key={document.id} className="workspace-doc-card" onClick={document.onOpen}><span className="workspace-file-icon"><FileText size={14} /></span><span>{document.title}</span></button>)}</div>}
   {props.studio && props.messages.length === 0 && <p className="media-studio-lead">{props.studio === "image" ? "写下画面。质感、全景、多角度、打光和九宫格会写进这句要求。" : props.studio === "video" ? "写下这一段的场面。剪辑和高清会写进要求，出片仍从分镜继续。" : "写一句样句，说明这个声音怎么说话。"}</p>}
   {props.initial && !props.studio && <div className="workspace-start-welcome">
    <div className="workspace-start-orb" aria-hidden="true" />
    <h2>让{BRAND_NAME}辅助你的无限创意</h2>
    <div className="workspace-start-suggestions">
     <button type="button" aria-haspopup="dialog" aria-expanded={skillOpen} disabled={props.busy} onClick={() => setSkillOpen(true)}><Workflow size={16} /><span>选择 Skill 开始创作</span></button>
     <button type="button" onClick={() => props.onStartScript?.('original')}><BookOpen size={16} /><span>从灵感开始剧本原创</span></button>
     <button type="button" onClick={() => props.onStartScript?.('adaptation')}><Sparkles size={16} /><span>从故事开始改编</span></button>
    </div>
   </div>}
   {!props.initial && record.view === 'chat' && props.messages.length === 0 && !props.history?.loading && <div className="workspace-assistant-welcome">
    {!props.documents?.length && <p>{modeDescription}。说一句，或从下面接着做。</p>}
    {!props.documents?.length && props.prompt.trim() && <blockquote>{props.prompt}</blockquote>}
    <div className="workspace-starter-prompts">{prompts.map(prompt => <button type="button" key={prompt} onClick={() => suggest(prompt)}>{prompt}<ArrowUp size={12} /></button>)}</div>
   </div>}
   {record.view === 'chat' ? <div role="tabpanel" aria-label="对话记录">{props.messages.map((turn, index) => <Message key={turn.id ?? `${index}-${turn.role}`} turn={turn} mentions={props.mentions ?? []} onLocate={props.onMention} onReadRun={props.onReadRun} onShowNodeRecord={record.showNodeRecord} focused={!!(record.focusRunId && turn.runId === record.focusRunId)} />)}</div> : <div role="tabpanel" aria-label="节点记录"><NodeTrajectoryList turns={props.conversationTurns} focusRunId={record.focusRunId} onReadRun={props.onReadRun} onFocusRun={record.focusRun} onShowChat={record.showChatRecord} /></div>}
   {props.busy && <div className="workspace-assistant-thinking" role="status"><LoaderCircle size={14} className="animate-spin" /><span>正在看当前节点</span></div>}
   {!!props.toolProgress?.calls.length && <details className="workspace-production canvas-agent-tools">
    <summary><span className="workspace-production-title"><ListTodo size={14} />本轮工具记录</span><span className="workspace-production-counts">{props.toolProgress.calls.length} 次<ChevronDown size={12} /></span></summary>
    <ol className="canvas-agent-tool-list">{props.toolProgress.calls.map((call, index) => <li key={`${call.step}:${index}:${call.name}`}><span>{call.label}</span><span className={call.outcome === 'denied' ? 'has-issue' : ''}>{call.outcome === 'succeeded' ? call.name.endsWith('.propose') ? '已准备' : call.name.endsWith('.quote') ? '已核价' : '已读取' : call.outcome === 'denied' ? '未执行' : '待核对'}</span></li>)}</ol>
   </details>}
   {props.toolActivity}
   {props.error && <div className="workspace-assistant-error" role="alert"><CircleAlert size={15} /><p>{props.error}</p></div>}

   {props.proposal && <section className="workspace-proposal" aria-label="待确认的修改建议">
    <header><span className="workspace-file-icon"><FileText size={13} /></span><strong>{props.proposal.title || props.title || '修改建议'}</strong><span>等待确认</span></header>
    <div className="workspace-proposal-body">
     <details className="workspace-proposal-before"><summary>当前描述<ChevronDown size={12} /></summary><p>{props.prompt || '尚未填写描述'}</p></details>
     <p className="workspace-proposal-text">{props.proposal.prompt}</p>
    </div>
    {props.issues.length > 0 && <div className="workspace-proposal-issues" role="status"><strong><CircleAlert size={13} />需要先处理</strong><ul>{props.issues.map((issue, index) => <li key={`${index}-${issue}`}>{issue}</li>)}</ul></div>}
    <footer><button type="button" className="workspace-discard" onClick={props.onDiscard} disabled={props.busy || historyBlocked}>保留原稿</button><button type="button" className="workspace-apply" onClick={props.onApply} disabled={props.busy || historyBlocked || props.issues.length > 0}><Check size={13} />采用修改</button></footer>
   </section>}
   {!props.proposal && props.issues.length > 0 && <div className="workspace-proposal-issues" role="status"><strong><CircleAlert size={13} />需要补充的内容</strong><ul>{props.issues.map((issue, index) => <li key={`${index}-${issue}`}>{issue}</li>)}</ul></div>}
   {showJump && <button type="button" className="workspace-jump" aria-label="回到最新消息" onClick={jump}><ArrowDown size={16} /></button>}
  </div>

  {props.activity}
  {progressActive && <details className="workspace-production">
   <summary><span className="workspace-production-title">{props.summary.running > 0 ? <LoaderCircle size={13} className="animate-spin" /> : props.summary.failed > 0 ? <CircleAlert size={13} /> : <ImageIcon size={13} />}制作进度</span><span className="workspace-production-counts">{props.summary.running > 0 && <span>{props.summary.running} 进行中</span>}{props.summary.failed > 0 && <span className="has-issue">{props.summary.failed} 待处理</span>}{props.summary.waiting > 0 && <span className="is-waiting">{props.summary.waiting} 新候选</span>}<ChevronDown size={12} /></span></summary>
   <div className="workspace-production-items">{props.summary.items.map((item, index) => {
    const task = item as typeof item & { title?: string };
    return <button type="button" key={`${item.cardId}-${item.kind}`} onClick={() => props.onFocusTask(item.cardId)} className={`workspace-production-item is-${item.kind}`}>
     {item.kind === 'running' ? <LoaderCircle size={13} className="animate-spin" /> : item.kind === 'failed' ? <CircleAlert size={13} /> : <ImageIcon size={13} />}
     <span><strong>{task.title || `节点任务 ${index + 1}`}</strong><small>{TASK_LABELS[item.kind]} · {item.count} 项{item.message ? ` · ${item.message}` : ''}</small></span><LocateFixed size={13} />
    </button>;
   })}<button type="button" className="workspace-production-all" onClick={props.onProgress}>查看全部制作进度</button></div>
  </details>}

  {!props.initial && <div className="workspace-scope">
   <button type="button" className="workspace-scope-target" onClick={props.onFocus} title="在工作区定位当前节点">
    <span className="workspace-scope-thumb">{props.image ? <img src={props.image} alt="" /> : <ImageIcon size={14} />}</span>
    <span><small>{props.projectTitle || '当前项目'} / {nodeLabels[props.kind]}</small><strong>{props.title || '未命名节点'}</strong></span>
    <LocateFixed size={13} />
   </button>
   <div className="workspace-scope-actions">
    {props.kind === 'script' && props.onPrepare && <button type="button" className="workspace-scope-action" onClick={props.onPrepare} title="按当前章节整理人物、场景和道具，核对后写入已有分镜">制作准备</button>}
    <button type="button" className="workspace-scope-action" onClick={props.kind === 'script' ? props.onOpenScript : props.onGenerate} disabled={props.kind !== 'script' && blocked} title={props.kind === 'script' ? '展开剧本文档与对话' : props.generateBlocked || '使用当前描述生成画面'}>
     {props.kind === 'script' ? '打开剧本' : '生成画面'}
    </button>
   </div>
  </div>}
  {(cited.length > 0 || references.length > 0) && <div className="workspace-near-input">
   {cited.length > 0 && <div className="workspace-cited" aria-label="本条引用">{cited.map(item => <button type="button" key={item.id} onClick={() => props.onMention?.(item.id)}><small>{nodeLabels[item.kind]}</small><span>{item.title}</span></button>)}</div>}
   {references.length > 0 && <div className="workspace-cited" aria-label="节点引用">{references.map(item => <button type="button" key={item.id} onClick={() => props.onMention?.(item.id)}><small>{nodeLabels[item.kind]}</small><span>{item.title}</span></button>)}</div>}
  </div>}
  {!props.initial && props.kind !== 'script' && props.generateBlocked && <p className="workspace-capability-note">{props.generateBlocked}</p>}
  {accountControls.generation === 'automatic' && <p className="workspace-capability-note" role="status">自动准备偏好已选择，以偏好保存状态为准。不会自动派发；发送仍需确认报价，没有连续运行。</p>}
  {['saving','unknown','error','conflict'].includes(controlsState.phase)&&<AccountControlsStatus captureCurrent={captureControls}/>}
  {props.studio ? <StudioCompose kind={props.studio} value={props.instruction} onChange={props.onInstruction} onSubmit={request => props.onStudioSubmit?.(request)} ratio={props.ratio} onRatio={props.onRatio} canDictate={props.canDictate} busy={props.busy} models={models} modelId={studioModel} onModel={id => { if (props.studio === 'image' || props.studio === 'video') writeComposerModel(props.studio, id); else setAudioModelId(id); }} focusToken={props.focusToken} /> : <form className="workspace-chat-compose" onSubmit={event => { event.preventDefault(); if (mentionOpen) return; if (ready) props.onSend(); }}>
   {mentionOpen && <div id="workspace-mentions" className="workspace-mention" role="listbox" aria-label="引用节点">
    {mentions.length === 0 ? <p>没有名称相符的节点</p> : mentions.map((item, index) => <button type="button" role="option" aria-selected={index === Math.min(mentionIndex, mentions.length - 1)} key={item.id} onMouseDown={event => event.preventDefault()} onClick={() => pickMention(item)}><small>{nodeLabels[item.kind]}</small><span>{item.title || '未命名'}</span></button>)}
   </div>}
   <div className="workspace-compose-surface">
    <textarea data-draft-field={`assistant-input-${props.activeConversationId||props.scriptId}`} ref={box} disabled={props.history?.draft?.server?.canEdit === false} data-voice-ignore aria-label="给创作助手的要求" aria-expanded={mentionOpen} aria-controls="workspace-mentions" placeholder={props.initial ? '开始你的创作，或者 @ 引用工作流 / 节点 / 资源' : props.mode === 'general' ? '说一句话：短剧、广告、图片、视频或电影' : '开始你的创作，或者 @ 引用工作流 / 节点 / 资源'} maxLength={2000} value={props.instruction} onChange={event => { props.onInstruction(event.target.value); watchMention(event.target.value, event.target.selectionStart ?? event.target.value.length); }} onCompositionStart={() => { composing.current = true; }} onCompositionEnd={() => { composing.current = false; }} onKeyDown={event => {
     if (mentionOpen && mentions.length > 0 && !event.nativeEvent.isComposing && !composing.current) {
      const index = Math.min(mentionIndex, mentions.length - 1);
      if (event.key === 'ArrowDown') { event.preventDefault(); setMentionIndex((index + 1) % mentions.length); return; }
      if (event.key === 'ArrowUp') { event.preventDefault(); setMentionIndex((index - 1 + mentions.length) % mentions.length); return; }
      if (event.key === 'Enter' || event.key === 'Tab') { event.preventDefault(); pickMention(mentions[index]); return; }
     }
     if (event.key === 'Escape' && mentionOpen) { event.preventDefault(); setMentionOpen(false); return; }
     if (event.key === 'Enter' && !event.shiftKey && !event.nativeEvent.isComposing && !composing.current && event.nativeEvent.keyCode !== 229) {
      event.preventDefault();
      if (ready) props.onSend();
     }
    }} />
    <div className="workspace-compose-controls">
     <DropdownMenu>
      <DropdownMenuTrigger className="workspace-compose-icon" aria-label="更多创作入口"><Plus size={16} /></DropdownMenuTrigger>
      <DropdownMenuContent className="workspace-mode-menu canvas-menu" side="top" align="start" sideOffset={10} onCloseAutoFocus={event => { const target = composeActionFocus.current; composeActionFocus.current = null; if (target) { event.preventDefault(); if (target === 'input') box.current?.focus(); } }}>
       <DropdownMenuItem className="workspace-compose-menu-item" onSelect={() => { composeActionFocus.current = 'input'; openMentions(); }}>引用节点</DropdownMenuItem>
       <DropdownMenuItem className="workspace-compose-menu-item" onSelect={props.onOpenScript}>打开剧本</DropdownMenuItem>
       {props.onPrepare && <DropdownMenuItem className="workspace-compose-menu-item" onSelect={props.onPrepare}>按当前章节做制作准备</DropdownMenuItem>}
       <DropdownMenuItem className="workspace-compose-menu-item" onSelect={props.onFocus}>定位当前节点</DropdownMenuItem>
       <DropdownMenuItem className="workspace-compose-menu-item" onSelect={props.onEdit}>编辑描述</DropdownMenuItem>
       <DropdownMenuItem className="workspace-compose-menu-item" disabled={props.busy} onSelect={() => { composeActionFocus.current = 'skill'; setSkillOpen(true); }}>选择技能</DropdownMenuItem>
       <DropdownMenuItem className="workspace-compose-menu-item" onSelect={props.onProgress}>查看制作进度</DropdownMenuItem>
       <DropdownMenuLabel className="workspace-compose-menu-label">准备偏好</DropdownMenuLabel>
       <DropdownMenuRadioGroup value={accountControls.generation} aria-label="准备偏好" onValueChange={value => { if (props.busy || !controlsClient || controlsState.revision===null || controlsState.pending || controlsState.phase==='saving' || (value !== 'manual' && value !== 'automatic')) return; void controlsClient.save({ ...accountControls, generation: value },captureControls()); }}>
        <DropdownMenuRadioItem value="manual" className="workspace-compose-menu-item" disabled={props.busy || !controlsClient || controlsState.revision===null || !!controlsState.pending || controlsState.phase==='saving'}>
         <Hand size={15} /><span><strong>{composerGeneration.manual.title}</strong><small>{composerGeneration.manual.detail}</small></span>
        </DropdownMenuRadioItem>
        <DropdownMenuRadioItem value="automatic" className="workspace-compose-menu-item" disabled={props.busy || !controlsClient || controlsState.revision===null || !!controlsState.pending || controlsState.phase==='saving' || !composerGeneration.automatic.enabled} title={composerGeneration.automatic.detail}>
         <RefreshCw size={15} /><span><strong>{composerGeneration.automatic.title}</strong><small>{composerGeneration.automatic.detail}</small></span>
        </DropdownMenuRadioItem>
       </DropdownMenuRadioGroup><AccountControlsStatus captureCurrent={captureControls}/>
        <DropdownMenuItem className="workspace-compose-menu-item" disabled={props.busy || !props.onOpenAutomation} aria-haspopup="dialog" title={composerGeneration.bounded.detail} onSelect={props.onOpenAutomation}>
         <RefreshCw size={15} /><span><strong>{composerGeneration.bounded.title}</strong><small>{composerGeneration.bounded.detail}</small></span>
        </DropdownMenuItem>

      </DropdownMenuContent>
     </DropdownMenu>
     <CreationModeMenu menuClassName="canvas-menu" mode={props.mode} task={props.task} disabled={props.busy} onChange={props.onMode} />
     <ComposerPicks models={models} disabled={props.busy} instruction={props.instruction} onInstruction={props.onInstruction} skillOpen={skillOpen} onSkillOpen={setSkillOpen} onLibrary={props.onSkills} onCreationSkill={props.onCreationSkill} onUsed={() => box.current?.focus()} />
     <ComposerMic available={!!props.canDictate} disabled={props.busy || props.history?.draft?.server?.canEdit === false} onText={spoken} />
     <span className="workspace-compose-count">{props.instruction.length > 1600 ? `${props.instruction.length}/2000` : ''}</span>
     {props.busy ? <button type="button" className="workspace-send is-stop" onClick={props.onCancel} aria-label="停止创作"><Square size={12} fill="currentColor" /></button> : <button type="submit" className="workspace-send" disabled={!ready} aria-label="发送创作要求"><ArrowUp size={18} /></button>}
    </div>
   </div>
  </form>}
 </aside>;
}
