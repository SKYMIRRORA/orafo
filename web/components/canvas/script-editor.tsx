"use client";

import { createElement, useEffect, useId, useLayoutEffect, useMemo, useRef, useState, type CSSProperties, type ReactNode } from 'react';
import { ArrowDown, ArrowLeft, ArrowUp, Bold, BookOpen, ChevronDown, Clapperboard, Image, Italic, List, LoaderCircle, MessageCirclePlus, Minus, PanelRightClose, Pencil, Plus, Redo2, Search, Sparkles, Square, Undo2, Video, X } from 'lucide-react';
import { FunctionHelp } from '@/components/function-help';
import { EditorDraftStatus } from '@/components/editor-draft-status';
import { useEditorDraft } from '@/lib/orafo/use-editor-draft';
import { useDraftPosition } from '@/lib/orafo/use-draft-position';
import { parseScriptEditorDraft, restoreScriptEditorDraft, scriptThreadFollow } from '@/lib/orafo/script-editor-draft';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog';
import { toast } from 'sonner';
import { ComposerMic } from '@/components/canvas/composer-mic';
import { CreationModeMenu } from '@/components/canvas/creation-mode-menu';
import { ScriptClassificationPanel } from '@/components/canvas/script-classification-panel';
import { ConversationHistory, ConversationMessageOrigin, ConversationRecordControls, NodeConversationViewTabs, NodeTrajectoryList, useNodeRecordView, type NodeConversationHistoryControls, type NodeConversationMessage } from '@/components/canvas/conversation-history';
import type { NodeConversationTurn } from '@/lib/orafo/node-conversation-history';
import { planScriptSkills } from '@/lib/orafo/script-skill-recommend';
import { creationSkillIds, creationSkillName, isCreationSkillId, type CreationSkillId } from '@/lib/orafo/creation-skills';
import { insertDictationText } from '@/lib/orafo/dictation';
import { scriptFindAnchorLine, scriptFindClamp, scriptFindMatches, scriptFindStep, type ScriptFindMatch } from '@/lib/orafo/script-editor-find';
import type { CreativeMode, ScriptTask } from '@/lib/orafo/script-assistant';
import { creationLabel } from '@/lib/orafo/creation-brief';
import { skills, type ConversationEntry, type Project } from '@/lib/studio';
import './script-editor.css';
import { StoryStateLauncher } from './story-state';

const DOCUMENT_LIMIT = 24000;
const SECTIONS = [
 { key: 'outline', label: '故事大纲', pattern: /故事大纲|故事梗概|概要设计|故事简述/ },
 { key: 'characters', label: '人物小传', pattern: /人物小传|人物设定|角色设定|人物设计/ },
 { key: 'world', label: '背景设定', pattern: /背景设定|世界观|时代背景/ },
 { key: 'scenes', label: '场景设计', pattern: /场景设计|场景设定/ },
 { key: 'props', label: '道具设计', pattern: /道具设计|道具设定/ },
 { key: 'episodes', label: '分集剧本', pattern: /分集剧本|分集大纲|分集设计|分场剧本/ },
] as const;

const MODES: { key: CreativeMode; label: string; description: string; Icon: typeof Sparkles }[] = [
 { key: 'general', label: '全能创作', description: '文字、图片与视频的创作搭档', Icon: Sparkles },
 { key: 'screenwriter', label: '剧本创编', description: '原创剧本或故事改编', Icon: BookOpen },
 { key: 'director', label: '导演执导', description: '把剧情拆成可执行的场面与镜头', Icon: Clapperboard },
];

type ScriptEditorProps = {
	storyStateScope?: {branchId:string;beforeSave:()=>Promise<unknown>};
 draftScope?: readonly string[];
 open: boolean;
 project: Project;
 mode: CreativeMode;
 task?: ScriptTask;
 canDictate?: boolean;
 onMode: (mode: CreativeMode, task?: ScriptTask) => void;
 section: string;
 onSection: (section: string) => void;
 instruction: string;
 onInstruction: (text: string) => void;
 messages: NodeConversationMessage[];
 conversationTurns?: NodeConversationTurn[] | null;
 history?: NodeConversationHistoryControls;
 conversations?: ConversationEntry[];
 activeConversationId?: string;
 blockedConversationCards?: string[];
 onConversation?: (id: string) => boolean | Promise<boolean>;
 onReadRun?: (runId: string) => void | Promise<void>;
 onReset?: () => void;
 busy: boolean;
 error?: string;
 issues: string[];
 onSend: (text?: string, mode?: CreativeMode) => void;
 onCancel: () => void;
 onClose: () => void;
 onHelp?: () => void;
 onDocument: (text: string) => void;
 onTitle: (text: string) => void;
 onUndo: () => void;
 onRedo: () => void;
 canUndo: boolean;
 canRedo: boolean;
 onMedia?: (kind: 'image' | 'video') => void;
 onPreparation?: () => void;
 onNovel?: () => void;
 onEmotion?: () => void;
 onDramaRework?: () => void;
 onCreationSkill?: (id: CreationSkillId) => void;
 emotionOpening?: boolean;
 activity?: ReactNode;
 assistantSlot?: ReactNode;
 assistantLauncher?: ReactNode;
 assistantOpen?: boolean;
 onAssistantChange?: (open: boolean) => void;
};

type Block = { kind: 'heading'; level: number; text: string; line: number; section?: string }
 | { kind: 'paragraph' | 'quote' | 'code'; text: string; line: number }
 | { kind: 'list'; ordered: boolean; items: string[]; line: number }
 | { kind: 'rule'; line: number };

function parseDocument(text: string): Block[] {
 const lines = text.replace(/\r\n?/g, '\n').split('\n');
 const blocks: Block[] = [];
 let index = 0;
 while (index < lines.length) {
  const line = lines[index];
  if (!line.trim()) { index++; continue; }
  const heading = /^(#{1,6})\s+(.+?)\s*#*\s*$/.exec(line);
  if (heading) {
   blocks.push({ kind: 'heading', level: heading[1].length, text: heading[2], line: index, section: SECTIONS.find(section => section.pattern.test(heading[2]))?.key });
   index++;
   continue;
  }
  if (/^\s*```/.test(line)) {
   const start = index++;
   const code: string[] = [];
   while (index < lines.length && !/^\s*```/.test(lines[index])) code.push(lines[index++]);
   if (index < lines.length) index++;
   blocks.push({ kind: 'code', text: code.join('\n'), line: start });
   continue;
  }
  if (/^\s*(?:-{3,}|\*{3,}|_{3,})\s*$/.test(line)) { blocks.push({ kind: 'rule', line: index++ }); continue; }
  const list = /^\s*([-*+]|\d+[.)、])\s+(.+)$/.exec(line);
  if (list) {
   const ordered = /^\d/.test(list[1]);
   const block: Extract<Block, { kind: 'list' }> = { kind: 'list', ordered, items: [], line: index };
   while (index < lines.length) {
    const item = /^\s*([-*+]|\d+[.)、])\s+(.+)$/.exec(lines[index]);
    if (!item || /^\d/.test(item[1]) !== ordered) break;
    block.items.push(item[2]);
    index++;
   }
   blocks.push(block);
   continue;
  }
  if (/^\s*>\s?/.test(line)) {
   const start = index;
   const quote: string[] = [];
   while (index < lines.length && /^\s*>/.test(lines[index])) quote.push(lines[index++].replace(/^\s*>\s?/, ''));
   blocks.push({ kind: 'quote', text: quote.join('\n'), line: start });
   continue;
  }
  const start = index;
  const paragraph = [lines[index++]];
  while (index < lines.length && lines[index].trim() && !/^\s*(?:#{1,6}\s|[-*+]\s|\d+[.)、]\s|>|```|---+$)/.test(lines[index])) paragraph.push(lines[index++]);
  blocks.push({ kind: 'paragraph', text: paragraph.join('\n'), line: start });
 }
 return blocks;
}

function inlineText(text: string): ReactNode[] {
 return text.split(/(\*\*[^*]+\*\*|__[^_]+__|`[^`]+`|\*[^*\n]+\*)/g).map((part, index) => {
  if (/^(?:\*\*|__)/.test(part)) return <strong key={index}>{part.slice(2, -2)}</strong>;
  if (part.startsWith('`')) return <code key={index}>{part.slice(1, -1)}</code>;
  if (part.startsWith('*') && part.endsWith('*')) return <em key={index}>{part.slice(1, -1)}</em>;
  return part;
 });
}

function renderBlocks(blocks: Block[], anchorPrefix?: string): ReactNode[] {
 return blocks.map(block => {
  const key = `${block.kind}-${block.line}`;
  const id = anchorPrefix ? `${anchorPrefix}-${block.line}` : undefined;
  if (block.kind === 'heading') return createElement(`h${block.level}`, { key, id, 'data-line': block.line }, inlineText(block.text));
  if (block.kind === 'rule') return <hr key={key} id={id} data-line={block.line} />;
  if (block.kind === 'code') return <pre key={key} id={id} data-line={block.line}><code>{block.text}</code></pre>;
  if (block.kind === 'quote') return <blockquote key={key} id={id} data-line={block.line}>{inlineText(block.text)}</blockquote>;
  if (block.kind === 'list') return createElement(block.ordered ? 'ol' : 'ul', { key, id, 'data-line': block.line }, block.items.map((item, index) => <li key={index}>{inlineText(item)}</li>));
  return <p key={key} id={id} data-line={block.line}>{inlineText(block.text)}</p>;
 });
}

export function ScriptEditor(props: ScriptEditorProps) {
 const { open, project, mode, section, instruction, messages, busy, issues } = props;
 const document = project.script.prompt;
 const blocks = useMemo(() => parseDocument(document), [document]);
 const headings = blocks.filter((block): block is Extract<Block, { kind: 'heading' }> => block.kind === 'heading');
 const durableScope = props.draftScope ?? ['preview', project.id, project.script.id];
 const localDraft = useEditorDraft(durableScope, parseScriptEditorDraft);
 const localKey = JSON.stringify(durableScope), recovered = props.draftScope && localDraft.snapshot.value ? restoreScriptEditorDraft(localDraft.snapshot.value, project.script.title) : null;
 const [hydratedScope, setHydratedScope] = useState(localKey);
 const [editing, setEditing] = useState(recovered?.editing ?? false);
 const [zoom, setZoom] = useState(recovered?.zoom ?? 100);
 const [chatCollapsed, setChatCollapsed] = useState(recovered?.chatCollapsed ?? false);
 const [findOpen, setFindOpen] = useState(false);
 const [findQuery, setFindQuery] = useState('');
 const [findNotice, setFindNotice] = useState('');
 const [findIndex, setFindIndex] = useState(-1);
 const findAnchor = useRef<{ start: number; end: number } | null>(null);
 const findMatches = useMemo(() => scriptFindMatches(document, findQuery), [document, findQuery]);
 const findCurrent = scriptFindClamp({ open: findOpen, query: findQuery, index: findIndex }, findMatches.length);
 const record = useNodeRecordView(props.activeConversationId);
 const hasAssistant = props.assistantSlot != null;
 const assistantActive = hasAssistant && !!props.assistantOpen;
 const sideCollapsed = chatCollapsed && !assistantActive;
 const sidebarId = useId();
 const [title, setTitle] = useState(recovered?.title ?? project.script.title);
 const [titleBaseline, setTitleBaseline] = useState(recovered?.baselineTitle ?? project.script.title);
 const [titleFocused, setTitleFocused] = useState(false);
 const skillPlan = useMemo(() => planScriptSkills({ title, document, instruction, characters: project.characters.length, scenes: project.scenes.length }, skills), [title, document, instruction, project.characters.length, project.scenes.length]);
 const editor = useRef<HTMLTextAreaElement>(null);
 const scroll = useRef<HTMLDivElement>(null);
 const chatEnd = useRef<HTMLDivElement>(null);
 const chatLog = useRef<HTMLDivElement>(null);
 const followLatest = useRef(!recovered);
 const followedThread = useRef<string | null>(null);
 const sendInstruction = (text?: string, nextMode?: CreativeMode) => { followLatest.current = true; props.onSend(text, nextMode); };
 const olderAnchor = useRef<{ threadId?: string; firstId?: string; height: number; top: number } | null>(null);
 const instructionBox = useRef<HTMLTextAreaElement>(null);
 const assistantPanel = useRef<HTMLDivElement>(null);
 const root = useRef<HTMLDivElement>(null);
 const positionError = useDraftPosition(durableScope, root, !!props.draftScope && open && hydratedScope === localKey);
 const currentMode = MODES.find(item => item.key === mode) ?? MODES[0];
 const historyBlocked = !!(props.history?.loading || props.history?.importing || props.history?.readOnlyReason) || !!props.history?.draft?.server && !props.history.draft.server.canSubmit;
 const ready = !busy && !historyBlocked && !!instruction.trim();
 const currentSection = SECTIONS.find(item => item.key === section) ?? SECTIONS[0];
 const sectionHeading = (key: string) => headings.filter(heading => heading.section === key).sort((left, right) => left.level - right.level || left.line - right.line)[0];
 const activeHeading = sectionHeading(currentSection.key);
 const activeIndex = activeHeading ? headings.indexOf(activeHeading) : -1;
 const followingHeadings = activeIndex < 0 ? [] : headings.slice(activeIndex + 1);
 const nextSectionIndex = activeHeading ? followingHeadings.findIndex(heading => heading.level <= activeHeading.level) : -1;
 const subheadings = nextSectionIndex < 0 ? followingHeadings : followingHeadings.slice(0, nextSectionIndex);

 useEffect(() => {
  if (title === project.script.title) { if (titleBaseline !== title) setTitleBaseline(title); }
  else if (!titleFocused && title === titleBaseline) { setTitle(project.script.title); setTitleBaseline(project.script.title); }
 }, [project.script.title, titleFocused, title, titleBaseline]);
 useLayoutEffect(() => {
  if (hydratedScope === localKey) return;
  const value = props.draftScope && localDraft.client.getSnapshot().value, next = value && restoreScriptEditorDraft(value, project.script.title);
  setTitle(next?.title ?? project.script.title); setTitleBaseline(next?.baselineTitle ?? project.script.title); setTitleFocused(false);
  setEditing(next?.editing ?? false); setChatCollapsed(next?.chatCollapsed ?? false); setZoom(next?.zoom ?? 100); setHydratedScope(localKey);
  followedThread.current = null; followLatest.current = !next;
 }, [localKey, hydratedScope, localDraft.client, project.script.title]);
 useLayoutEffect(() => {
  if (!props.draftScope || hydratedScope !== localKey) return;
  const next = { title, baselineTitle: titleBaseline, editing, zoom, chatCollapsed };
  if (JSON.stringify(localDraft.client.getSnapshot().value) !== JSON.stringify(next)) localDraft.client.setValue(next);
 }, [hydratedScope, localKey, title, titleBaseline, editing, zoom, chatCollapsed, localDraft.client]);
 // Switching tabs preserves the writer's scroll position, including while its
 // running request finishes behind the assistant panel.
 useEffect(() => {
  const next = scriptThreadFollow(followedThread.current, props.activeConversationId ?? '', !!(props.history?.loading || props.history?.threadsLoading || props.history?.importing));
  followedThread.current = next.threadId; if (next.followLatest) followLatest.current = true;
 }, [props.activeConversationId, props.history?.loading, props.history?.threadsLoading, props.history?.importing, localKey]);
 useEffect(() => { if (open && !assistantActive && followLatest.current) chatEnd.current?.scrollIntoView({ block: 'end' }); }, [open, messages, busy, assistantActive]);
 const loadOlder = async () => {
  if (!props.history?.onLoadOlder || props.history.loadingOlder) return;
  const element = chatLog.current;
  const anchor = element ? { threadId: props.activeConversationId, firstId: messages[0]?.id, height: element.scrollHeight, top: element.scrollTop } : null;
  olderAnchor.current = anchor; followLatest.current = false;
  try { await props.history.onLoadOlder(); }
  finally { requestAnimationFrame(() => { if (olderAnchor.current === anchor) olderAnchor.current = null; }); }
 };
 useLayoutEffect(() => {
  const anchor = olderAnchor.current, element = chatLog.current;
  if (!anchor || !element) return;
  if (anchor.threadId !== props.activeConversationId) { olderAnchor.current = null; return; }
  if (anchor.firstId && messages.findIndex(message => message.id === anchor.firstId) < 1) return;
  element.scrollTop = anchor.top + element.scrollHeight - anchor.height;
  olderAnchor.current = null;
 }, [messages, props.activeConversationId]);
 useEffect(() => { if (assistantActive) setChatCollapsed(false); }, [assistantActive]);

 function jumpTo(line: number) {
  if (editing) {
   const box = editor.current;
   if (!box) return;
   const start = document.split('\n').slice(0, line).join('\n').length + (line > 0 ? 1 : 0);
   box.focus();
   box.setSelectionRange(start, start);
   const lineHeight = parseFloat(getComputedStyle(box).lineHeight) || 28;
   box.scrollTop = Math.max(0, line * lineHeight - 40);
  } else {
   scroll.current?.querySelector<HTMLElement>(`#script-heading-${line}`)?.scrollIntoView({ behavior: 'smooth', block: 'start' });
  }
 }

 // R-1029-02 C12：文稿内全文查找。查找只定位、不改稿；编辑态关闭后回到
 // 打开前的光标位置。
 function findJump(match: ScriptFindMatch | undefined) {
  if (!match) return;
  if (editing) {
   const box = editor.current;
   if (!box) return;
   box.setSelectionRange(match.start, match.end);
   const lineHeight = parseFloat(getComputedStyle(box).lineHeight) || 28;
   box.scrollTop = Math.max(0, match.line * lineHeight - 40);
  } else {
   const root = scroll.current;
   if (!root) return;
   // D4-02：命中可能落在段落内部。先定位所属块起点（≤命中行的最近块），
   // 再滚动到该块；找不到锚点时如实提示，不再静默。
   const anchors = Array.from(root.querySelectorAll<HTMLElement>('[data-line]')).map(element => Number(element.dataset.line)).filter(line => Number.isFinite(line)).sort((a, b) => a - b);
   const target = scriptFindAnchorLine(anchors, match.line);
   if (target === undefined) { setFindNotice('正文暂时没有可定位的锚点，请重新读取文稿。'); return; }
   root.querySelector<HTMLElement>(`#script-heading-${target}`)?.scrollIntoView({ behavior: 'smooth', block: 'start' });
   setFindNotice(target === match.line ? '' : `命中在第 ${match.line + 1} 行，已定位到所在段落（第 ${target + 1} 行起）。`);
  }
 }
 function openFind() {
  if (editing) {
   const box = editor.current;
   findAnchor.current = box ? { start: box.selectionStart, end: box.selectionEnd } : null;
  } else findAnchor.current = null;
  setFindOpen(true);
 }
 function closeFind() {
  setFindOpen(false); setFindQuery(''); setFindIndex(-1); setFindNotice('');
  const box = editor.current;
  if (box && findAnchor.current) { box.focus(); box.setSelectionRange(findAnchor.current.start, findAnchor.current.end); }
  else box?.focus();
  findAnchor.current = null;
 }
 function stepFind(direction: 1 | -1) {
  if (!findMatches.length) return;
  setFindNotice('');
  const base = findIndex >= 0 ? findIndex : direction === 1 ? -1 : 0;
  const next = scriptFindStep(findMatches.length, base, direction);
  setFindIndex(next);
  findJump(findMatches[next]);
 }

 function chooseSection(key: string) {
  props.onSection(key);
  const heading = sectionHeading(key);
  if (heading) jumpTo(heading.line);
  else instructionBox.current?.focus();
 }

 function format(kind: 'bold' | 'italic' | 'list' | 'heading', prefix = '') {
  const box = editor.current;
  if (!box || !editing) return;
  const start = box.selectionStart;
  const end = box.selectionEnd;
  let next: string;
  let nextStart: number;
  let nextEnd: number;
  if (kind === 'bold' || kind === 'italic') {
   const marker = kind === 'bold' ? '**' : '*';
   const selected = document.slice(start, end) || '文字';
   next = document.slice(0, start) + marker + selected + marker + document.slice(end);
   nextStart = start + marker.length;
   nextEnd = nextStart + selected.length;
  } else {
   const lineStart = start === 0 ? 0 : document.lastIndexOf('\n', start - 1) + 1;
   const lineEnd = document.indexOf('\n', end);
   const finalEnd = lineEnd === -1 ? document.length : lineEnd;
   const selected = document.slice(lineStart, finalEnd);
   const changed = selected.split('\n').map(line => kind === 'heading' ? prefix + line.replace(/^#{1,6}\s+/, '') : (line.startsWith('- ') ? line.slice(2) : '- ' + line)).join('\n');
   next = document.slice(0, lineStart) + changed + document.slice(finalEnd);
   nextStart = lineStart;
   nextEnd = lineStart + changed.length;
  }
  if (next.length > DOCUMENT_LIMIT) { toast.error('这里已经写满了，格式没有写进去。原输入保持不变。'); return; }
  props.onDocument(next);
  requestAnimationFrame(() => { box.focus(); box.setSelectionRange(nextStart, nextEnd); });
 }

 function commitTitle() {
  setTitleFocused(false);
  const next = title.trim();
  if (next && next !== project.script.title && titleBaseline !== project.script.title) { toast.error('标题已有新版，已保留本机输入。请先核对当前标题。'); return; }
  if (next && next !== project.script.title) { props.onTitle(next); setTitleBaseline(next); }
  else setTitle(project.script.title);
 }

 function spokenDocument(text: string) {
  const field = editor.current;
  const next = insertDictationText(document, field?.selectionStart ?? document.length, field?.selectionEnd ?? document.length, DOCUMENT_LIMIT, text);
  if (next.status === 'full') { toast.error('这里已经写满了，语音没有写进去'); return; }
  props.onDocument(next.value);
  requestAnimationFrame(() => {
   const box = editor.current;
   if (!box) return;
   box.focus();
   box.setSelectionRange(next.caret, next.caret);
  });
 }

 function spoken(text: string) {
  const previous = instruction;
  const field = instructionBox.current;
  const next = insertDictationText(previous, field?.selectionStart ?? previous.length, field?.selectionEnd ?? previous.length, 4000, text);
  if (next.status === 'full') { toast.error('这里已经写满了，语音没有写进去'); return; }
  props.onInstruction(next.value);
  if (!previous.trim() && next.value.trim() && !busy && !historyBlocked) sendInstruction(next.value);
 }

 return <Dialog open={open} onOpenChange={value => { if (!value) props.onClose(); }}>
   <DialogContent ref={root} className="script-editor-dialog canvas-surface" style={{ translate: 'none', transform: 'none' }} showCloseButton={false} onEscapeKeyDown={event => { if (findOpen) { event.preventDefault(); closeFind(); } }} onOpenAutoFocus={event => { event.preventDefault(); if (assistantActive) assistantPanel.current?.focus(); else instructionBox.current?.focus(); }}>
   <DialogTitle className="sr-only">剧本编辑器 · {project.script.title || project.title}</DialogTitle>
   <DialogDescription className="sr-only">在左侧目录查看剧本，在正文编辑完整文稿，或通过右侧对话继续创作。可切换全能创作、原创剧本、故事改编和导演执导。</DialogDescription>
   <header className="script-editor-toolbar">
    <label className="script-editor-name"><span>剧本</span><span aria-hidden="true">·</span><input data-draft-field="script-title" aria-label="剧本标题" value={title} maxLength={120} onFocus={() => setTitleFocused(true)} onChange={event => setTitle(event.target.value)} onBlur={commitTitle} onKeyDown={event => { if (event.key === 'Enter' && !event.nativeEvent.isComposing) { event.preventDefault(); event.currentTarget.blur(); } }} /></label>
    <div className="script-editor-tools" aria-label="文稿工具">
     <button type="button" title="撤销文稿修改" aria-label="撤销文稿修改" disabled={!props.canUndo} onClick={props.onUndo}><Undo2 size={16} /></button>
     <button type="button" title="重做文稿修改" aria-label="重做文稿修改" disabled={!props.canRedo} onClick={props.onRedo}><Redo2 size={16} /></button>
     <span className="script-tool-divider" />
     <button type="button" aria-label="缩小文稿" title="缩小文稿" disabled={zoom <= 75} onClick={() => setZoom(value => Math.max(75, value - 10))}><Minus size={16} /></button>
     <button type="button" className="script-zoom-reset" title="恢复 100%" aria-label={`文稿缩放 ${zoom}%，点击恢复 100%`} onClick={() => setZoom(100)}>{zoom}%</button>
     <button type="button" aria-label="放大文稿" title="放大文稿" disabled={zoom >= 150} onClick={() => setZoom(value => Math.min(150, value + 10))}><Plus size={16} /></button>
     <span className="script-tool-divider" />
     <select aria-label="文稿标题格式" title={document.length >= DOCUMENT_LIMIT ? '这里已经写满了，格式不能再写进去' : editing ? '设置当前段落的标题层级' : '编辑文稿时可设置标题'} disabled={!editing || document.length >= DOCUMENT_LIMIT} value="" onChange={event => { format('heading', event.target.value === 'body' ? '' : event.target.value); }}><option value="" disabled>H</option><option value="# ">一级标题</option><option value="## ">二级标题</option><option value="### ">三级标题</option><option value="body">正文</option></select>
     <button type="button" aria-label="加粗" title={document.length >= DOCUMENT_LIMIT ? "这里已经写满了，格式不能再写进去" : "加粗所选文字"} disabled={!editing || document.length >= DOCUMENT_LIMIT} onMouseDown={event => event.preventDefault()} onClick={() => format('bold')}><Bold size={16} /></button>
     <button type="button" aria-label="斜体" title={document.length >= DOCUMENT_LIMIT ? "这里已经写满了，格式不能再写进去" : "倾斜所选文字"} disabled={!editing || document.length >= DOCUMENT_LIMIT} onMouseDown={event => event.preventDefault()} onClick={() => format('italic')}><Italic size={16} /></button>
     <button type="button" aria-label="项目列表" title={document.length >= DOCUMENT_LIMIT ? "这里已经写满了，格式不能再写进去" : "切换所选段落为列表"} disabled={!editing || document.length >= DOCUMENT_LIMIT} onMouseDown={event => event.preventDefault()} onClick={() => format('list')}><List size={17} /></button>
     <span className="script-tool-divider" />
     <button type="button" aria-label="在文稿中查找" title="在文稿中查找（不改稿，Enter 下一处，Shift+Enter 上一处，Esc 关闭）" aria-pressed={findOpen} className={findOpen ? 'is-active' : ''} onClick={() => { if (findOpen) closeFind(); else openFind(); }}><Search size={16} /></button>
    </div>
    <div className="script-editor-toolbar-end">{props.storyStateScope && props.draftScope && <StoryStateLauncher projectId={project.id} entityId={project.script.id} branchId={props.storyStateScope.branchId} beforeSave={props.storyStateScope.beforeSave} draftScope={props.draftScope} />}<FunctionHelp topic="script" compact onOpen={props.onHelp} />{props.onDramaRework && <button type="button" className="script-preparation-trigger" onClick={props.onDramaRework}>文字返工</button>}{props.onEmotion && <button type="button" className="script-preparation-trigger" onClick={props.onEmotion} disabled={props.emotionOpening}>{props.emotionOpening ? '正在保存…' : '创作意图'}</button>}{props.onNovel && <button type="button" className="script-preparation-trigger" onClick={props.onNovel}><BookOpen size={14} />小说改编</button>}{props.onPreparation && <button type="button" className="script-preparation-trigger" onClick={props.onPreparation}><Clapperboard size={14} />制作准备</button>}<button type="button" className={`script-edit-toggle${editing ? ' is-active' : ''}`} aria-pressed={editing} onClick={() => { setEditing(value => !value); if (!editing) requestAnimationFrame(() => editor.current?.focus()); }}><Pencil size={14} />{editing ? '阅读文稿' : '编辑文稿'}</button><button type="button" className="script-editor-back" onClick={props.onClose}><ArrowLeft size={15} />返回画布</button></div>
   </header>
   {findOpen && <div className="script-editor-find" role="search"><Search size={14} aria-hidden="true" /><input aria-label="查找文稿内容" autoFocus value={findQuery} placeholder="查找人物、台词或任何文字…" maxLength={100} onChange={event => { setFindQuery(event.target.value); setFindIndex(-1); }} onKeyDown={event => { if (event.key === 'Enter' && !event.nativeEvent.isComposing) { event.preventDefault(); stepFind(event.shiftKey ? -1 : 1); } if (event.key === 'Escape') { event.preventDefault(); closeFind(); } }} /><span className="script-find-count" role="status">{findMatches.length ? `${findCurrent + 1} / ${findMatches.length}` : '没有匹配'}</span>{findNotice && <span className="script-find-notice" role="status">{findNotice}</span>}<button type="button" title="上一处匹配" aria-label="上一处匹配" disabled={!findMatches.length} onClick={() => stepFind(-1)}><ArrowUp size={15} /></button><button type="button" title="下一处匹配" aria-label="下一处匹配" disabled={!findMatches.length} onClick={() => stepFind(1)}><ArrowDown size={15} /></button><button type="button" title="关闭查找" aria-label="关闭查找" onClick={closeFind}><X size={15} /></button></div>}
   {title !== project.script.title && titleBaseline !== project.script.title && <p role="alert">标题已有新版，本机填写仍保留。当前标题：{project.script.title}。<button type="button" onClick={() => { setTitle(project.script.title); setTitleBaseline(project.script.title); }}>使用当前标题</button></p>}
   {props.draftScope && <EditorDraftStatus snapshot={localDraft.snapshot} onRestore={id => { localDraft.client.restore(id); const value = localDraft.client.getSnapshot().value; if (!value) return; const next = restoreScriptEditorDraft(value, project.script.title); setTitle(next.title); setTitleBaseline(next.baselineTitle); setEditing(next.editing); setZoom(next.zoom); setChatCollapsed(next.chatCollapsed); }} />}
   {positionError && <p role="alert">{positionError}</p>}
   <div className={`script-editor-workspace${sideCollapsed ? ' is-chat-collapsed' : ''}`}>
    <nav className="script-editor-toc" aria-label="剧本目录">
     <span className="script-toc-caption">剧本目录</span>
     {SECTIONS.map(item => {
      const exists = headings.some(heading => heading.section === item.key);
      return <div key={item.key} className="script-toc-group"><button type="button" aria-current={section === item.key ? 'location' : undefined} className={section === item.key ? 'is-active' : ''} onClick={() => chooseSection(item.key)}><span>{item.label}</span>{!exists && <span className="script-toc-empty" aria-label="尚未撰写">·</span>}</button>{section === item.key && subheadings.length > 0 && <div className="script-toc-children">{subheadings.map(heading => <button type="button" key={heading.line} onClick={() => jumpTo(heading.line)}>{heading.text}</button>)}</div>}</div>;
     })}
     <div className="script-toc-foot"><span>{document.length.toLocaleString()} 字</span><span>{editing ? '正在编辑' : '文稿阅读'}</span></div>
    </nav>
    <main data-draft-scroll="script-document" className="script-editor-document" ref={scroll} style={{ '--script-document-font-size': `${15 * zoom / 100}px` } as CSSProperties} aria-label="剧本文稿">
     {editing ? <div className="script-document-edit"><div className="script-edit-hint"><span>Markdown 文稿</span><span className="script-edit-hint-end"><span>{document.length.toLocaleString()} / {DOCUMENT_LIMIT.toLocaleString()} 字</span><ComposerMic available={!!props.canDictate} onText={spokenDocument} /></span></div><textarea ref={editor} data-draft-field="script-document" data-voice-ignore aria-label="编辑完整剧本文稿" value={document} maxLength={DOCUMENT_LIMIT} spellCheck={false} placeholder="从一个想法开始。可使用 ## 标题、**加粗**和列表组织剧本。" onChange={event => props.onDocument(event.target.value)} /><p className="script-document-limit">可直接编辑完整剧本，最多 24,000 字。更长内容请分集处理。</p></div> : document.trim() ? <article className="script-document-prose">{renderBlocks(blocks, 'script-heading')}</article> : <div className="script-document-empty"><BookOpen size={25} strokeWidth={1.3} /><span className="script-empty-eyebrow">文稿还是空的</span><h1>在这里，写下你的剧本</h1><p>把需求告诉右侧的剧本编导。故事大纲、人物设定、背景设计、场景设计、道具设计和分集剧本，会在对话过程中逐步写进这份文稿。点「编辑文稿」可以看详细内容，也可以直接修改。</p></div>}
    </main>
    {sideCollapsed ? <div className="script-chat-collapsed"><button type="button" className="script-chat-reopen" onClick={() => setChatCollapsed(false)}><Sparkles size={17} />继续创作{busy && <LoaderCircle size={15} className="script-spin" />}</button><span className="script-chat-collapsed-status" role="status" aria-live="polite">{busy ? '正在阅读文稿并整理创作结果…' : props.error ? `失败：${props.error}` : issues.length > 0 ? `有 ${issues.length} 项需要确认` : ''}</span>{busy && <button type="button" className="script-chat-stop" aria-label="停止创作" title="停止创作" onClick={props.onCancel}><Square size={13} fill="currentColor" />停止</button>}</div> : <aside className={`script-editor-chat${hasAssistant ? ' has-page-assistant' : ''}${assistantActive ? ' is-page-assistant-open' : ''}`} aria-label={hasAssistant ? '剧本对话与小拍' : '剧本创作对话'}>
     <header className="script-chat-header">
      {hasAssistant ? <div className="script-chat-tabs" role="tablist" aria-label="剧本右栏" onKeyDown={event => {
       if (event.key !== 'ArrowLeft' && event.key !== 'ArrowRight' && event.key !== 'Home' && event.key !== 'End') return;
       event.preventDefault();
       const next = event.key === 'Home' ? false : event.key === 'End' ? true : !assistantActive;
       props.onAssistantChange?.(next);
       event.currentTarget.querySelector<HTMLButtonElement>(`[data-assistant-tab="${next}"]`)?.focus();
      }}>
       <button type="button" id={`${sidebarId}-writer-tab`} role="tab" aria-selected={!assistantActive} aria-controls={`${sidebarId}-writer`} tabIndex={assistantActive ? -1 : 0} data-assistant-tab="false" onClick={() => props.onAssistantChange?.(false)}><BookOpen size={13} />创作对话</button>
       <button type="button" id={`${sidebarId}-assistant-tab`} role="tab" aria-selected={assistantActive} aria-controls={`${sidebarId}-assistant`} tabIndex={assistantActive ? 0 : -1} data-assistant-tab="true" onClick={() => props.onAssistantChange?.(true)}><Sparkles size={13} />小拍</button>
      </div> : <span><BookOpen size={14} />画布内容继续创作</span>}
      <div className="script-chat-header-actions">{!assistantActive && props.onReset && <button type="button" aria-label="新建剧本对话" title="新建剧本对话" disabled={busy || props.history?.loading || props.history?.importing} onClick={() => { followLatest.current = true; props.onReset?.(); }}><MessageCirclePlus size={16} /></button>}{!assistantActive && props.onConversation && <ConversationHistory entries={props.conversations ?? []} activeId={props.activeConversationId ?? ''} scriptId={project.script.id} blockedCardIds={props.blockedConversationCards ?? []} onSelect={id => { followLatest.current = true; return props.onConversation!(id); }} history={props.history} />}{props.assistantLauncher}<button type="button" title={assistantActive ? '收起小拍' : '收起创作对话'} aria-label={assistantActive ? '收起小拍' : '收起创作对话'} onClick={() => { if (assistantActive) props.onAssistantChange?.(false); else setChatCollapsed(true); }}><PanelRightClose size={16} /></button></div>
     </header>
     <div className="script-chat-writing" hidden={assistantActive} id={hasAssistant ? `${sidebarId}-writer` : undefined} role={hasAssistant ? 'tabpanel' : undefined} aria-labelledby={hasAssistant ? `${sidebarId}-writer-tab` : undefined}>
     <ScriptClassificationPanel document={document} draft={instruction} busy={busy || historyBlocked} onGenerate={instructionText => { if (historyBlocked) return false; props.onMode('screenwriter', 'original'); props.onSection('outline'); props.onInstruction(instructionText); sendInstruction(instructionText, 'screenwriter'); return true; }} onArrange={(next, ready) => { props.onDocument(next); if (ready) props.onMode('general'); }} />
     <div data-draft-scroll={`script-chat-${props.activeConversationId || "new"}`} data-draft-scroll-basis={messages.map(message => message.id ?? "").join(",")} className="script-chat-conversation" ref={chatLog} onScroll={() => { const element = chatLog.current; if (element) followLatest.current = element.scrollHeight - element.scrollTop - element.clientHeight < 72; }}>
      <ConversationRecordControls history={props.history} onLoadOlder={loadOlder} />
      <NodeConversationViewTabs value={record.view} onChange={record.setView} />
      <div className="script-chat-context"><span>{creationLabel(mode, props.task)}</span><span>当前 · {currentSection.label}</span></div>
      {record.view === 'nodes' ? <div role="tabpanel" aria-label="节点记录"><NodeTrajectoryList turns={props.conversationTurns} focusRunId={record.focusRunId} onReadRun={props.onReadRun} onFocusRun={record.focusRun} onShowChat={record.showChatRecord} /></div> : messages.length ? <div className="script-chat-turns" role="tabpanel" aria-label="对话记录">{messages.map((message, index) => <div className={`script-chat-turn is-${message.role}${record.focusRunId && message.runId === record.focusRunId ? ' is-focused' : ''}`} key={message.id ?? index}>{message.role === 'agent' && <span className="script-chat-speaker">创作搭档</span>}<ConversationMessageOrigin message={message} onReadRun={props.onReadRun} onShowNodeRecord={record.showNodeRecord} /><div className="script-chat-prose">{renderBlocks(parseDocument(message.text))}</div></div>)}</div> : !props.history?.loading && <div className="script-chat-welcome"><currentMode.Icon size={27} strokeWidth={1.3} /><h2>{props.task === 'adaptation' ? '把已有故事改成可拍的剧本' : mode === 'screenwriter' ? '先把故事的目标立住' : mode === 'director' ? '让文字成为可拍的画面' : '说一句，就能开始'}</h2><p>{props.task === 'adaptation' ? '讲出原来的故事。人物、因果和结局会留下来，再整理成大纲和分集。' : mode === 'screenwriter' ? '把需求说清楚。故事大纲、人物设定、背景设计、场景设计、道具设计和分集剧本，会按你的要求逐步写上。' : mode === 'director' ? '围绕现有剧本讨论调度、场景与镜头衔接，先形成可阅读的导演方案。' : '说短剧、广告、图片、视频或电影。需要改当前文稿时，也可以直接说。'}</p><button type="button" onClick={() => { props.onInstruction(props.task === 'adaptation' ? '请把当前文稿改写成可拍摄剧本，保留人物、因果和结局。这一步只写故事大纲、人物设定和背景设计。' : mode === 'screenwriter' ? '请写一部原创剧本。这一步只写故事大纲、人物设定和背景设计。' : mode === 'director' ? '阅读现有剧本，梳理场景与人物调度，提出镜头衔接方案。' : '先阅读当前画布内容，帮我梳理接下来可以推进的创作方向。'); instructionBox.current?.focus(); }}>{props.task === 'adaptation' ? '按原文改编' : mode === 'screenwriter' ? '从一句话写剧本' : mode === 'director' ? '讨论导演方案' : '梳理创作方向'}<ArrowUp size={14} /></button></div>}
      {mode === 'screenwriter' && <details className="script-writing-process"><summary>{props.task === 'adaptation' ? '故事改编的工作方式' : '原创剧本的工作方式'}<ChevronDown size={13} /></summary><ol><li>{props.task === 'adaptation' ? '先读用户给出的故事，记下已经写明的人物和结局。' : '从需求出发，逐步写下故事大纲、人物设定、背景设计、场景设计、道具设计和分集剧本。'}</li><li>已经写上的栏目留在文稿里。点编辑文稿可以查看全文并修改。</li><li>{props.task === 'adaptation' ? '改编时不把故事换成另一个题材。' : '新设定不和已经写下的内容冲突。'}</li><li>发现冲突会列出待确认项；生成失败或检查未通过时保留原稿。</li></ol><p>这些步骤帮助发现问题，仍需要你审阅创作结果。</p></details>}
      {issues.length > 0 && <div className="script-chat-issues" role="status"><strong>需要确认的内容</strong><ul>{issues.map((issue, index) => <li key={index}>{issue}</li>)}</ul></div>}
      {props.error && <p className="script-chat-error" role="alert">{props.error}</p>}
      {busy && <div className="script-chat-working" role="status"><LoaderCircle size={14} className="script-spin" />正在阅读文稿并整理创作结果…</div>}
      <div ref={chatEnd} />
     </div>
     {props.activity}
     {props.onCreationSkill&&<section className="script-skill-plan" aria-label="已接入的创作技能"><h3>继续打磨当前作品</h3><div>{creationSkillIds.map(id=><button type="button" key={id} disabled={busy} onClick={()=>props.onCreationSkill?.(id)}>{creationSkillName(id)}</button>)}</div></section>}
     {skillPlan.picks.length > 0 && <section className="script-skill-plan" aria-label="按剧本类型推荐的技能"><h3>认出{skillPlan.type}</h3><p>{skillPlan.note}</p><ol>{skillPlan.picks.map(pick => <li key={pick.id}><strong>{pick.name}</strong><small>{pick.scene}</small><small>{pick.gap}</small><button type="button" disabled={busy} onClick={() => { if(isCreationSkillId(pick.id)&&props.onCreationSkill)props.onCreationSkill(pick.id);else{props.onInstruction(pick.instruction); instructionBox.current?.focus();} }}>写入这一步</button></li>)}</ol></section>}
     <div className="script-chat-compose">
      <div className="script-chat-target"><BookOpen size={12} /><span>{project.script.title || '当前剧本'}</span><span>· {currentSection.label}</span></div>
      <textarea data-draft-field={`script-instruction-${props.activeConversationId || "new"}`} ref={instructionBox} disabled={props.history?.draft?.server?.canEdit === false} data-voice-ignore aria-label="剧本创作指令" value={instruction} maxLength={4000} placeholder={props.task === 'adaptation' ? '讲一下要改编的故事…' : mode === 'screenwriter' ? '用一句话讲你的原创故事…' : mode === 'director' ? '描述你想呈现的场面与镜头…' : '说一句话：短剧、广告、图片、视频或电影'} onChange={event => props.onInstruction(event.target.value)} onKeyDown={event => { if (event.key === 'Enter' && !event.shiftKey && !event.nativeEvent.isComposing && event.nativeEvent.keyCode !== 229) { event.preventDefault(); if (ready) sendInstruction(); } }} />
      <div className="script-chat-controls"><CreationModeMenu menuClassName="canvas-menu" mode={mode} task={props.task} disabled={busy} onChange={props.onMode} /><div className="script-chat-send-actions"><ComposerMic available={!!props.canDictate} disabled={busy || props.history?.draft?.server?.canEdit === false} onText={spoken} />{mode === 'general' && props.onMedia && <><button type="button" className="script-chat-media" title="到画布出图" aria-label="到画布出图" disabled={busy} onClick={() => props.onMedia?.('image')}><Image size={16} /></button><button type="button" className="script-chat-media" title="到画布制作视频" aria-label="到画布制作视频" disabled={busy} onClick={() => props.onMedia?.('video')}><Video size={16} /></button></>}{busy ? <button type="button" className="script-chat-send" aria-label="停止创作" title="停止创作" onClick={props.onCancel}><Square size={13} fill="currentColor" /></button> : <button type="button" className="script-chat-send" aria-label="发送创作指令" title="发送，Shift + Enter 换行" disabled={!ready} onClick={() => { if (ready) sendInstruction(); }}><ArrowUp size={20} /></button>}</div></div>
     </div>
     <p className="script-chat-footnote">Enter 发送 · Shift + Enter 换行</p>
     </div>
     {hasAssistant && <div ref={assistantPanel} className="script-chat-assistant-panel" hidden={!assistantActive} id={`${sidebarId}-assistant`} role="tabpanel" aria-labelledby={`${sidebarId}-assistant-tab`} tabIndex={-1}>{props.assistantSlot}</div>}
    </aside>}
   </div>
  </DialogContent>
 </Dialog>;
}
