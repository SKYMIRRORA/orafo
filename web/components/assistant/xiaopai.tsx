"use client";
import { useDraftPosition } from '@/lib/orafo/use-draft-position';


import { createContext, useCallback, useContext, useEffect, useRef, useState, type CSSProperties, type MutableRefObject, type ReactNode } from 'react';
import { createPortal } from 'react-dom';
import { ArrowUp, ArrowUpRight, Brain, Check, ChevronDown, FileText, FolderOpen, History, LocateFixed, Palette, SlidersHorizontal, Sparkles, Square, Type, WandSparkles, X } from 'lucide-react';
import { toast } from 'sonner';
import { ComposerMic } from '@/components/canvas/composer-mic';
import { insertDictationText } from '@/lib/orafo/dictation';
import { XiaopaiAvatar, type XiaopaiAvatarState } from './xiaopai-avatar';
import { PosterLayoutReview } from './poster-layout-preview';
import { findNode, type Project, type PosterLayout } from '@/lib/studio';
import { getRun, type Capability } from '@/lib/orafo/runtime';
import { parseXiaopaiReply, resolveXiaopaiCommand, xiaopaiFingerprint, type XiaopaiContext, type XiaopaiReply, type XiaopaiStep, type XiaopaiPosterTextSource, type XiaopaiPosterTextProposal, type XiaopaiPosterLayoutProposal, type XiaopaiPosterLayoutSource } from '@/lib/orafo/xiaopai-protocol';
import { requestXiaopaiReply } from '@/lib/orafo/xiaopai-planner';
import { noteHook } from '@/lib/orafo/agent-hooks';
import { api } from '@/lib/orafo/http';
import { usePersonalAgentRuntime } from '@/lib/orafo/use-personal-agent-runtime';
import { useSyncedConversationDraft as useLocalConversationDraft } from '@/lib/orafo/cache/use-synced-conversation-draft';
import { cacheScopeNamespace, useCacheScope } from '@/lib/orafo/cache';
import type { LocalDraftSubmission } from '@/lib/orafo/local-conversation-draft';
import type { ConversationDraftManifest } from '@/lib/orafo/conversation-draft-source';
import { useNodeConversationHistory } from '@/lib/orafo/use-node-conversation-history';
import { nodeConversationContext, nodeConversationMessages } from '@/lib/orafo/node-conversation-history';
import { ConversationHistory, ConversationRecordControls } from '@/components/canvas/conversation-history';
import { personalTurnActive, type PersonalRuntimeScope } from '@/lib/orafo/personal-agent-runtime';
import { PersonalAgentWorkspace } from './personal-agent-workspace';
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog';
import { PersonalAgentSettings } from './personal-agent-settings';
import { PersonalMemoryIntent } from './personal-memory-intent';
import { parsePersonalMemoryIntent } from '@/lib/orafo/personal-memory-intent';
import './xiaopai.css';

type Proposal = NonNullable<XiaopaiReply['proposal']>;
export type XiaopaiReceipt = { message: string; target?: HTMLElement | null; runIds?: string[] };
export type XiaopaiHost = {
 page: XiaopaiContext['page']; namespace: string; projects: { id: string; title: string }[];
 presentation?: 'floating' | 'inline';
 homeDraft: string; capabilities?: Capability[];
 navigate: (view: 'home' | 'projects' | 'skills' | 'settings') => void;
 openProject: (id: string) => void;
 prepareDraft: (text: string) => void;
};
export type XiaopaiWorkspace = {
 referenceManifest?: (cardId: string) => ConversationDraftManifest;
 project: Project; branchId?: string; selectedId: string; scriptOpen: boolean; editorOpen?: boolean; bottomInset?: number; rightInset?: number;
 candidateIds: Record<string, string[]>; runIds: string[]; version: number;
 referenceIds: string[]; cancelPending: () => void;
 summary: {running:number;failed:number;waiting:number};
 ensure: (cardId: string) => Promise<void>;
 execute: (step: XiaopaiStep) => Promise<XiaopaiReceipt>;
 apply: (proposal: Exclude<Proposal, XiaopaiPosterTextProposal | XiaopaiPosterLayoutProposal>, original: Project) => Promise<XiaopaiReceipt>;
};
export type XiaopaiPosterEditor = {
 source: NonNullable<XiaopaiContext['posterEditor']>;
 bottomInset?: number;
 apply: (proposal: XiaopaiPosterTextProposal, original: XiaopaiPosterTextSource) => XiaopaiReceipt;
 applyLayout: (proposal: XiaopaiPosterLayoutProposal, original: XiaopaiPosterLayoutSource) => XiaopaiReceipt;
 previewLayout: (proposal: XiaopaiPosterLayoutProposal, original: XiaopaiPosterLayoutSource) => { before: PosterLayout; after: PosterLayout; image: string };
};
type Binding<T> = MutableRefObject<T>;
type Message = { role: 'user' | 'agent'; text: string; runIds?: string[] };
type Pending = { proposal: Proposal; original: XiaopaiContext; fingerprint: string; id: string; owner?: string | null };
type DraftPreview = { text: string; before: string; kind: 'home' | 'script'; projectId?: string };
type Bridge = {
 registerHost: (value: Binding<XiaopaiHost>) => () => void;
 registerWorkspace: (value: Binding<XiaopaiWorkspace>) => () => void;
 registerPosterEditor: (value: Binding<XiaopaiPosterEditor | null>) => () => void;
 refresh: () => void; expanded: boolean; setExpanded: (value: boolean) => void;
 panel: ReactNode; surface: ReactNode; trigger: ReactNode;
 namespace: string | null; openPersonal: (inspection?: boolean) => void; projectId?: string;
};
const Context = createContext<Bridge | null>(null);
const useBridge = () => { const value = useContext(Context); if (!value) throw new Error('小拍未挂载'); return value; };
export function XiaopaiPersonalSettings({ onOpenTask }: { onOpenTask?: () => void }) {
 const bridge = useBridge();
 return <PersonalAgentSettings key={bridge.namespace} namespace={bridge.namespace} projectId={bridge.projectId} onOpenWorkspace={() => { onOpenTask?.(); bridge.openPersonal(); }} />;
}
export function useXiaopaiHost(value: XiaopaiHost) {
 const bridge = useBridge(); const ref = useRef(value); ref.current = value;
 useEffect(() => bridge.registerHost(ref), [bridge.registerHost]);
 useEffect(bridge.refresh, [bridge.refresh, value.page, value.presentation, value.namespace, value.projects, value.homeDraft, value.capabilities]);
 return bridge;
}
export function useXiaopaiWorkspace(value: XiaopaiWorkspace) {
 const bridge = useBridge(); const ref = useRef(value); ref.current = value;
 useEffect(() => bridge.registerWorkspace(ref), [bridge.registerWorkspace]);
 useEffect(bridge.refresh, [bridge.refresh, value.project, value.branchId, value.selectedId, value.scriptOpen, value.editorOpen, value.bottomInset, value.rightInset, value.version]);
 return bridge;
}
export function useXiaopaiPosterEditor(value: XiaopaiPosterEditor | null) {
 const bridge = useBridge(); const ref = useRef(value); ref.current = value;
 useEffect(() => bridge.registerPosterEditor(ref), [bridge.registerPosterEditor]);
 useEffect(bridge.refresh, [bridge.refresh, value?.source.projectId, value?.source.cardId, value?.source.revision, value?.bottomInset]);
 return bridge;
}

function readMessages(key: string): Message[] {
 try {
  const value: unknown = JSON.parse(localStorage.getItem(key) ?? '[]');
  return Array.isArray(value) ? value.filter((item): item is Message => !!item && typeof item === 'object' && ['user', 'agent'].includes(item.role) && typeof item.text === 'string').map(item => ({ role: item.role, text: item.text, ...(Array.isArray(item.runIds) ? {runIds:item.runIds.filter(id=>typeof id==='string').slice(0,9)} : {}) })) : [];
 } catch { return []; }
}
function planFingerprint(context: XiaopaiContext, reply: Pick<XiaopaiReply, 'steps' | 'proposal'>) {
 const ids = new Set<string>();
 for (const step of reply.steps) if ('cardId' in step) ids.add(step.cardId);
 if (reply.proposal) ids.add(reply.proposal.cardId);
 if (!ids.size && context.selectedId) ids.add(context.selectedId);
 return context.project ? JSON.stringify([...ids].map(selectedId => xiaopaiFingerprint({ ...context, selectedId }))) : JSON.stringify({ page: context.page, homeDraft: context.homeDraft });
}
function explicitImageRequest(text: string, count: number, selectedId?: string, targetId?: string) {
 if (!selectedId || selectedId !== targetId) return false;
 const match = /^(?:请)?(?:(?:给|为)?(?:当前卡片|当前卡|当前分镜|当前镜头|这张卡片|这张卡|这一镜|这镜))?(?:生成|出|制作)([1-9一二两三四五六七八九])张(?:图片|图)?[。！!]?$/u.exec(text.replace(/\s/g, ''));
 if (!match) return false;
 const n = Number(match[1]) || ({ 一: 1, 二: 2, 两: 2, 三: 3, 四: 4, 五: 5, 六: 6, 七: 7, 八: 8, 九: 9 } as Record<string, number>)[match[1]];
 return n === count;
}

export function XiaopaiProvider({ children }: { children: ReactNode }) {
 const [host, setHost] = useState<Binding<XiaopaiHost> | null>(null);
 const [workspace, setWorkspace] = useState<Binding<XiaopaiWorkspace> | null>(null);
 const [posterEditor, setPosterEditor] = useState<Binding<XiaopaiPosterEditor | null> | null>(null);
 const verifiedCacheScope = useCacheScope();
 const namespace = verifiedCacheScope ? cacheScopeNamespace(verifiedCacheScope) : null;
 const currentPersonalDraft = useRef<ReturnType<typeof useLocalConversationDraft>['client'] | null>(null);
 const personalRuntime = usePersonalAgentRuntime(namespace, threadId => {
  const store = currentPersonalDraft.current;
  if (store?.scope.namespace === namespace && store.scope.threadId === 'new') store.copyToThread(threadId);
 });
 const [personalOpen, setPersonalOpen] = useState(false);
 const [inspectionRequest, setInspectionRequest] = useState(0);
 const [personalSettings, setPersonalSettings] = useState(false);
 const personalDraftState = useLocalConversationDraft({ namespace: namespace ?? 'signed-out', threadId: personalRuntime.currentConversationId ?? 'new', surface: 'personal' });
 const confirmedPersonalThread = personalRuntime.detail?.conversation.id;
 useEffect(() => {
  // A protected new-thread pointer is published before its POST commits. A draft
  // GET may have seen 404; the original creation receipt authorizes a fresh read.
  if (namespace && confirmedPersonalThread === personalRuntime.currentConversationId) void personalDraftState.server.refresh();
 }, [namespace, confirmedPersonalThread]);
 const personalDraft = personalDraftState.snapshot.text;
 const setPersonalDraft = personalDraftState.client.setText;
 currentPersonalDraft.current = personalDraftState.client;
 const preparePersonalDraft = (text: string) => {
  const source = personalDraftState.client, receipt = source.captureSubmission(text);
  return () => { source.clearAccepted(receipt); const current = currentPersonalDraft.current; if (current?.scope.namespace === source.scope.namespace) current.clearAccepted(receipt); };
 };
 const [memoryReview, setMemoryReview] = useState<{ text: string; projectId?: string } | null>(null);
 const [identity, setIdentity] = useState<{ namespace: string | null; name: string }>({ namespace: null, name: '小拍' });
 const personalName = identity.namespace === namespace ? identity.name : '小拍';
 const [, setRevision] = useState(0);
 const refresh = useCallback(() => setRevision(n => n + 1), []);
 const registerHost = useCallback((value: Binding<XiaopaiHost>) => { setHost(value); return () => setHost(old => old === value ? null : old); }, []);
 const registerWorkspace = useCallback((value: Binding<XiaopaiWorkspace>) => { setWorkspace(value); return () => setWorkspace(old => old === value ? null : old); }, []);
 const registerPosterEditor = useCallback((value: Binding<XiaopaiPosterEditor | null>) => { setPosterEditor(value); return () => setPosterEditor(old => old === value ? null : old); }, []);
 const [expanded, expand] = useState(() => { try { return localStorage.getItem('orafo:xiaopai:expanded') === 'true'; } catch { return false; } });
 const setExpanded = useCallback((value: boolean) => { expand(value); try { localStorage.setItem('orafo:xiaopai:expanded', String(value)); } catch { /* Optional preference. */ } }, []);
 const [messages, setMessages] = useState<Message[]>([]);
 const [busy, setBusy] = useState(false);
 const [status, setStatus] = useState('');
 const [state, setState] = useState<XiaopaiAvatarState>('idle');
 const [pending, setPending] = useState<Pending | null>(null);
 const [draftPreview, setDraftPreview] = useState<DraftPreview | null>(null);
 const [highlight, setHighlight] = useState<{ x: number; y: number; w: number; h: number; label: string; host: HTMLElement } | null>(null);
 const [peek, setPeek] = useState(false);
 const [viewport, setViewport] = useState({width:window.innerWidth,height:window.innerHeight});
 const controller = useRef<AbortController | null>(null);
 const requestPosterRevision = useRef<string | null>(null);
 const lock = useRef(false);
 const generation = useRef(0);
 const currentMessages = useRef(messages); currentMessages.current = messages;
 const launcher = useRef<HTMLButtonElement>(null);
 const inputBox = useRef<HTMLTextAreaElement>(null);
 const log = useRef<HTMLDivElement>(null);
 const proposalElement = useRef<HTMLDivElement>(null);
 const panelElement = useRef<HTMLElement>(null);
 const bindings = useRef({ host, workspace, posterEditor }); bindings.current = { host, workspace, posterEditor };
 const getContext = (): XiaopaiContext => {
  const live = bindings.current;
  const h = live.host?.current; const w = h?.page === 'editor' ? live.workspace?.current : undefined;
  const editor = w?.editorOpen && live.posterEditor?.current?.source.projectId === w.project.id ? live.posterEditor.current.source : undefined;
  return { page: h?.page ?? 'home', projects: h?.projects.map(({id,title})=>({id,title})) ?? [], homeDraft: h?.homeDraft ?? '', capabilities:h?.capabilities?.map(({id,available})=>({id,available})), ...(w ? { project: w.project, selectedId: editor?.cardId ?? w.selectedId, candidateIds: w.candidateIds, runIds: w.runIds, referenceIds: w.referenceIds, ...(editor ? {posterEditor:editor} : {}) } : {}) };
 };
 const context = getContext();
 const posterTargetId = context.posterEditor?.cardId ?? context.selectedId ?? '';
 const posterBranchId = context.posterEditor ? workspace?.current.branchId ?? '' : '';
 const currentPosterDraft = useRef<ReturnType<typeof useLocalConversationDraft>['client'] | null>(null);
 const posterHistory = useNodeConversationHistory(namespace, context.project?.id ?? '', posterBranchId, posterTargetId, (threadId, targetId) => {
  const store = currentPosterDraft.current;
  if (store?.scope.threadId === 'new' && store.scope.namespace === namespace && store.scope.projectId === context.project?.id && store.scope.branchId === posterBranchId && store.scope.targetId === targetId) store.copyToThread(threadId);
 });
 const positionError=useDraftPosition([namespace||'inactive',context.project?.id||'no-project',posterBranchId||'no-branch',posterTargetId||'page','page-assistant',posterHistory.snapshot.detail?.conversation.id||'new'],panelElement,!!namespace&&expanded&&!posterHistory.snapshot.loading);
 const posterDraftState = useLocalConversationDraft({ namespace: namespace ?? 'signed-out', projectId: context.project?.id ?? '', branchId: posterBranchId, targetId: posterTargetId, threadId: posterHistory.snapshot.detail?.conversation.id ?? 'new', surface: 'poster' }, { ...(workspace?.current.referenceManifest?.(posterTargetId) ?? { references: [], attachments: [] }), kind: 'poster', localRevision: context.posterEditor?.revision });
 const input = posterDraftState.snapshot.text, setInput = posterDraftState.client.setText;
 currentPosterDraft.current = posterDraftState.client;
 const storedPosterMessages: Message[] = nodeConversationMessages(posterHistory.snapshot.detail).map(row => ({ role: row.role, text: row.text || (row.status ? '原任务处理中或待核对，可读取原记录。' : ''), ...(row.runId ? { runIds: [row.runId] } : {}) }));
 const shownMessages = context.posterEditor && posterHistory.snapshot.detail ? storedPosterMessages : messages;
 const posterHistoryControls = { loading: posterHistory.snapshot.loading || posterHistory.snapshot.loadingList && !posterHistory.snapshot.listOnlyRead, error: posterHistory.snapshot.error,
  loadingOlder: posterHistory.snapshot.loadingOlder, hasOlder: !!posterHistory.snapshot.olderCursor && !posterHistory.snapshot.olderExpired,
  olderError: posterHistory.snapshot.olderError, onLoadOlder: posterHistory.client.loadOlder, onRefresh: () => posterHistory.client.refresh(),
  hasMoreThreads: !!posterHistory.snapshot.nextCursor && !posterHistory.snapshot.listExpired, onMoreThreads: posterHistory.client.loadMore,
  threadsLoading: posterHistory.snapshot.loadingList || posterHistory.snapshot.loadingMore, threadsError: posterHistory.snapshot.listError, onRefreshThreads: () => posterHistory.client.refreshList(posterHistory.client.getSnapshot().listQuery, posterTargetId),
  searchQuery: posterHistory.snapshot.listQuery, resultQuery: posterHistory.snapshot.resultQuery, onSearchThreads: (query: string) => posterHistory.client.searchList(query, posterTargetId),
  searchUnavailableReason: !namespace || !posterBranchId || !posterTargetId ? '请先打开已核对身份的工程节点，再查看对应历史。' : posterHistory.snapshot.accessRevoked ? '原历史权限已失效，请恢复权限后重新读取列表。' : undefined,
  coverage: posterHistory.snapshot.detail?.conversation.coverage, draft: { snapshot: posterDraftState.snapshot, server: posterDraftState.server, onRestore: posterDraftState.client.restore, onConfirmSources: posterDraftState.client.confirmSources } };
 const scope = context.project?.id ?? 'home';
 const storageKey = namespace ? `orafo:xiaopai:${namespace}:${scope}` : '';
 const storageRef = useRef(storageKey);
 const append = (role: Message['role'], text: string, runIds?:string[]) => {
  const next = [...currentMessages.current, { role, text, ...(runIds?.length?{runIds}: {}) }];
  currentMessages.current = next; setMessages(next);
  // Submitted poster messages and model results come from the original server thread.
 };
 const stop = useCallback(() => {
  generation.current++; controller.current?.abort(); controller.current = null; requestPosterRevision.current = null;
  workspace?.current.cancelPending();
  setPending(null); setDraftPreview(null); setStatus('已停止后续步骤，已提交的制作请在制作进度中查看。');
  setState('idle');
  // An in-flight submission retains its lock until its receipt is known.
  if (!lock.current) setBusy(false);
 }, [workspace]);
 useEffect(() => {
  generation.current++; controller.current?.abort(); controller.current=null; requestPosterRevision.current=null; workspace?.current.cancelPending(); if(!lock.current)setBusy(false);setPending(null); setDraftPreview(null); setStatus(''); setState('idle');
  storageRef.current = storageKey;
  const next = storageKey && scope !== 'home' ? readMessages(storageKey) : [];
  currentMessages.current = next; setMessages(next);
  const title = getContext().project?.title || '当前项目';
  if (scope !== 'home') noteHook('SessionStart', title, '对话');
  return () => { if (scope !== 'home') noteHook('SessionEnd', title, '对话'); };
 }, [storageKey, scope]);
 useEffect(() => { setPersonalOpen(false); setPersonalSettings(false); setMemoryReview(null); }, [namespace]);
 useEffect(() => {
  let current = true;
  if (namespace) void api.request<{ name: string }>('GET', '/personal-agent/profile').then(profile => { if (current && typeof profile.name === 'string') setIdentity({ namespace, name: profile.name }); }).catch(() => undefined);
  return () => { current = false; };
 }, [namespace, personalOpen, expanded, personalSettings]);
 useEffect(() => () => { generation.current++; controller.current?.abort(); }, []);
 useEffect(() => {
  const revision = context.posterEditor?.revision ?? null;
  const pendingChanged = (pending?.proposal.kind === 'poster_text' || pending?.proposal.kind === 'poster_layout') && pending.original.posterEditor?.revision !== revision;
  const requestChanged = requestPosterRevision.current !== null && requestPosterRevision.current !== revision;
  if (!pendingChanged && !requestChanged) return;
  if (requestChanged) {
   generation.current++; controller.current?.abort(); controller.current = null; requestPosterRevision.current = null;
   if (!lock.current) setBusy(false);
  }
  setPending(null); setState('attention'); setStatus('图层或草稿已改变，旧提案已失效，请按当前内容重新提出修改。');
 }, [context.posterEditor?.revision, pending]);
 useEffect(()=>{const resize=()=>setViewport({width:window.innerWidth,height:window.innerHeight});window.addEventListener('resize',resize);return()=>window.removeEventListener('resize',resize)},[]);
 useEffect(() => {
  const node = log.current;
  if (!node) return;
  if (!messages.length) { node.scrollTo({ top: 0 }); return; }
  const proposal = proposalElement.current;
  node.scrollTo({ top: pending?.proposal.kind === 'poster_layout' && proposal ? node.scrollTop + proposal.getBoundingClientRect().top - node.getBoundingClientRect().top : node.scrollHeight });
 }, [messages, pending, busy, status]);
 useEffect(() => {
  if (!highlight) return;
  const timer = setTimeout(() => {setHighlight(null);setPeek(false)}, 1400);
  return () => clearTimeout(timer);
 }, [highlight]);
 const mark = (receipt: XiaopaiReceipt) => {
  const target = receipt.target;
  if (target?.isConnected) {
   const box = target.getBoundingClientRect();
   const panelBox=panelElement.current?.getBoundingClientRect();
   if(panelBox&&!workspace?.current.scriptOpen&&box.left<panelBox.right&&box.right>panelBox.left&&box.top<panelBox.bottom&&box.bottom>panelBox.top)setPeek(true);
   if (box.width && box.height) setHighlight({ x: box.x, y: box.y, w: box.width, h: box.height, label: receipt.message,host:target.closest<HTMLElement>('[role="dialog"],.poster-editor')??document.body });
  }
 };
 const perform = async (step: XiaopaiStep): Promise<XiaopaiReceipt> => {
  noteHook('PreToolUse', step.action, '工具');
  try {
   const receipt = await runStep(step);
   noteHook('PostToolUse', step.action, '工具');
   if (step.action === 'open_delete') noteHook('PermissionRequest', '删除确认已打开', '工具');
   return receipt;
  } catch (error) {
   noteHook('PostToolUseFailure', step.action, '工具');
   throw error;
  }
 };
 const runStep = async (step: XiaopaiStep): Promise<XiaopaiReceipt> => {
  const h = bindings.current.host?.current; if (!h) throw new Error('页面还没准备好。');
  if (step.action === 'navigate') { h.navigate(step.view);await new Promise<void>(resolve=>requestAnimationFrame(()=>requestAnimationFrame(()=>resolve())));if(step.view==='settings'?!document.querySelector('[role="dialog"]'):getContext().page!==step.view)throw new Error('页面尚未打开');return { message: `已打开${({ home: '首页', projects: '项目', skills: '技能库', settings: '模型设置' })[step.view]}`,target:document.querySelector<HTMLElement>(step.view==='settings'?'[role="dialog"]':'.topbar') }; }
  if (step.action === 'open_project') {
   if(!h.projects.some(project=>project.id===step.projectId))throw new Error('项目已经不在当前列表。');
   h.openProject(step.projectId);await new Promise<void>(resolve=>requestAnimationFrame(()=>requestAnimationFrame(()=>resolve())));
   if(getContext().project?.id!==step.projectId)throw new Error('项目尚未打开。');return { message: '已打开指定项目' };
  }
  if (step.action === 'prepare_draft') {
   if (h.homeDraft.trim()) { setDraftPreview({ text: step.text, before: h.homeDraft, kind: 'home' }); return { message: '原草稿已保留，请选择怎样填写。' }; }
   h.navigate('home'); h.prepareDraft(step.text); return { message: '首页草稿已准备，尚未开始创作。' };
  }
  const w = bindings.current.workspace?.current;
  if (!w || h.page !== 'editor') throw new Error('请先打开对应项目。');
  return w.execute(step);
 };
 const applyPending = async (value: Pending) => {
  if (lock.current) return;
  if (value.owner !== namespace) { setPending(null); return; }
  const now = getContext();
  if (!now.project || now.project.id !== value.original.project?.id || planFingerprint(now, { steps: [], proposal: value.proposal }) !== value.fingerprint) {
   setPending(null); setState('attention'); setStatus('内容或候选已经改变，这份提案不能应用，请按新内容再来一次。'); return;
  }
  lock.current = true; setBusy(true); setPending(null); setState('working');
  const token = generation.current;
  const tool = value.proposal.kind;
  noteHook('PreToolUse', tool, '工具');
  try {
   let receipt: XiaopaiReceipt;
   if (value.proposal.kind === 'poster_text') {
    const source = value.original.posterEditor?.selection;
    if (!source || !posterEditor?.current) throw new Error('stale');
    receipt = posterEditor.current.apply(value.proposal, source);
   } else if (value.proposal.kind === 'poster_layout') {
    const source = value.original.posterEditor?.layoutSource;
    if (!source || !posterEditor?.current) throw new Error('stale');
    receipt = posterEditor.current.applyLayout(value.proposal, source);
   } else receipt = await workspace!.current.apply(value.proposal, value.original.project!);
   if (generation.current !== token || getContext().project?.id !== now.project.id) return;
   noteHook('PostToolUse', tool, '工具');
   mark(receipt); append('agent', receipt.message,receipt.runIds); setStatus(receipt.message); setState('done');
  } catch { noteHook('PostToolUseFailure', tool, '工具'); if (generation.current === token) { setState('attention'); setStatus('操作结果需要核实，请查看页面或制作进度；没有自动重试。'); } }
  finally { lock.current = false; setBusy(false); }
 };
 const accept = async (reply: XiaopaiReply, original: XiaopaiContext, instruction: string, token: number): Promise<'completed' | 'needs_attention' | 'stopped' | 'applied'> => {
  // Re-parse immediately before the first effect: validation covers the entire list.
  const checked = parseXiaopaiReply(JSON.stringify(reply), original);
  if (checked.steps.some(step => step.action === 'cancel_run') && (original.runIds?.length!==1 || !/^取消(?:这次|当前|指定)?(?:生成|制作|运行)[。！!]?$/u.test(instruction.trim()))) throw new Error('请从制作进度选择要取消的运行。');
  const initial = planFingerprint(original, checked);
  const unchanged = () => getContext().project?.id === original.project?.id && planFingerprint(getContext(), checked) === initial;
  if (!unchanged()) throw new Error('内容已更新，请按新内容再试。');
  append('agent', checked.reply);
  if (checked.issues.length) { setStatus(checked.issues.join('；')); setState('attention'); }
  for (const step of checked.steps) {
   if (token !== generation.current) return 'stopped';
   if (!unchanged() && step.action !== 'navigate' && step.action !== 'open_project') throw new Error('范围已经改变，后续步骤已停止。');
   setState('working');
   const receipt = await perform(step);
   if (token !== generation.current) return step.action === 'navigate' || step.action === 'open_project' ? 'completed' : 'stopped';
   mark(receipt); append('agent', `✓ ${receipt.message}`,receipt.runIds); setStatus(receipt.message);
   if (step.action === 'navigate' || step.action === 'open_project') break;
  }
  if (checked.proposal && token === generation.current) {
   const value: Pending = { proposal: checked.proposal, original, fingerprint: planFingerprint(original, { steps: [], proposal: checked.proposal }), id: crypto.randomUUID(), owner: namespace };
   if (checked.proposal.kind === 'generate' && explicitImageRequest(instruction, checked.proposal.count, original.selectedId, checked.proposal.cardId)) {
    await applyPending(value); return 'applied';
   }
   setPending(value); setState('confirmation'); setStatus('请审阅当前提案。');
   noteHook('Notification', 'agent_needs_input', '对话');
  } else if (!checked.issues.length) setState('done');
  return checked.proposal || checked.issues.length ? 'needs_attention' : 'completed';
 };
 const canDictate = !!host?.current.capabilities?.some(item => item.id === 'audio.dictate' && item.available);
 const send = async (text = input) => {
  if(!namespace)return;
  if(!posterDraftState.server.canSubmit){ setState('attention'); setStatus(posterDraftState.snapshot?.error || posterDraftState.server?.error || '本机与服务器各有一份草稿，请先明确保留哪一份，再发送。'); return; }
  const instruction = text.trim(); if (!instruction) return;
  if (/^(停|停止|停止后续步骤)$/.test(instruction)) { stop(); return; }
  if (busy || lock.current || controller.current) return;
  const original = structuredClone(getContext());
  const sentDraft = posterDraftState.client;
  if (!original.posterEditor) {
   try { const acknowledge = preparePersonalDraft(instruction); await personalRuntime.send({ text: instruction, scope: original.project ? { projectId: original.project.id, branchId: bindings.current.workspace?.current.branchId, targetObjectId: original.selectedId } : undefined }); acknowledge(); }
   catch { setStatus('请求内容已保留，请读取原对话后核对。'); }
   return;
  }
  noteHook('UserPromptSubmit', instruction, '对话');
  const token = ++generation.current;
  setPending(null); setDraftPreview(null); setBusy(true); setStatus('正在保存请求并整理当前图文草稿'); setState('thinking');
  const abort = new AbortController(); controller.current = abort;
  requestPosterRevision.current = original.posterEditor.revision;
  let submission: LocalDraftSubmission | undefined;
  try {
   submission = sentDraft.captureSubmission(instruction);
   await workspace?.current.ensure(original.selectedId ?? original.project!.script.id);
   if (token !== generation.current) return;
   const target = original.posterEditor.cardId;
   const binding = await posterHistory.client.prepare(target);
   if (token !== generation.current) return;
   const reply = await requestXiaopaiReply({ context: original, instruction, messages: nodeConversationContext(posterHistory.client.getSnapshot().detail), branchId: posterBranchId, nodeConversation: binding, signal: abort.signal,
    onRunCreated: async id => { if (submission) currentPosterDraft.current?.assertSubmissionSources(submission); posterHistory.client.noteRun(binding.threadId, id); }, onRunRejected: posterHistory.client.rejectRun,
    onRunAccepted: () => {
     if (!submission) return; sentDraft.clearAccepted(submission);
     const current = currentPosterDraft.current;
     if (current?.scope.namespace === sentDraft.scope.namespace && current.scope.threadId === binding.threadId && current.scope.targetId === target) current.clearAccepted(submission);
    } });
   await posterHistory.client.refresh().catch(() => undefined);
   if (token === generation.current) await accept(reply, original, instruction, token);
   if (token === generation.current) noteHook('Stop', '这一轮已经结束', '对话');
  } catch (error) {
   if (token === generation.current) {
    noteHook('StopFailure', '这一轮没有完成', '对话');
    const message = error instanceof Error && ['XiaopaiError', 'XiaopaiPlannerError', 'XiaopaiProtocolError'].includes(error.name) ? error.message : '这次图文建议没有完成，当前草稿保持原样。';
    const runId = error && typeof error === 'object' && 'runId' in error && typeof error.runId === 'string' ? error.runId : undefined;
    setStatus(message); append('agent', message, runId ? [runId] : undefined); setState('attention');
   }
  } finally { if (controller.current === abort) { controller.current = null; requestPosterRevision.current = null; } if (!lock.current) setBusy(false); }
 };
 const spoken = (text: string) => {
  const previous = input;
  const field = inputBox.current;
  const next = insertDictationText(previous, field?.selectionStart ?? previous.length, field?.selectionEnd ?? previous.length, 4000, text);
  if (next.status === 'full') { toast.error('这里已经写满了，语音没有写进去'); return; }
  if (!previous.trim()) { void send(next.value); return; }
  setInput(next.value);
  requestAnimationFrame(() => field?.setSelectionRange(next.caret, next.caret));
 };
 let layoutPreview: ReturnType<XiaopaiPosterEditor['previewLayout']> | null = null;
 if (pending?.proposal.kind === 'poster_layout' && pending.original.posterEditor?.layoutSource && posterEditor?.current) {
  try { layoutPreview = posterEditor.current.previewLayout(pending.proposal, pending.original.posterEditor.layoutSource); } catch { /* The scope effect removes stale proposals after this render. */ }
 }
 const title = context.project ? findNode(context.project, context.selectedId ?? '')?.title ?? context.project.title : ({ home: '首页', projects: '项目列表', skills: '技能库', explore: '灵感广场', skill: '技能详情', editor: '工作台' })[context.page];
 const shortcuts = context.posterEditor ? [
  { text: '调整当前页的排版，让层次更清楚', label: '整理一下排版', detail: '让文字、配色和留白更舒服', icon: Palette, tone: 'mint' },
  ...(context.posterEditor.selection ? [{ text: '把选中的文字改得更简洁', label: '润色选中文字', detail: '少一点啰嗦，多一点表达', icon: Type, tone: 'lilac' }] : []),
 ] : context.project ? [
  { text: '打开剧本', label: '打开剧本', detail: '回到故事里，接着写下一段', icon: FileText, tone: 'mint' },
  { text: '定位当前卡', label: '定位当前卡', detail: '找到正在处理的那张卡片', icon: LocateFixed, tone: 'lilac' },
  { text: '制作进度', label: '制作进度', detail: '看看正在制作和待采用的结果', icon: History, tone: 'peach' },
 ] : [
  { text: '打开项目', label: '打开项目', detail: '找到作品，接着上次的灵感', icon: FolderOpen, tone: 'mint' },
  { text: '打开技能', label: '打开技能', detail: '选个拿手技能，轻松开个头', icon: WandSparkles, tone: 'lilac' },
  { text: '模型设置', label: '模型设置', detail: '看看可用的模型与能力', icon: SlidersHorizontal, tone: 'peach' },
 ];
 const localPanel = <section ref={panelElement} className="xiaopai-panel" aria-label="小拍页面助手" onKeyDown={event => {
  event.stopPropagation();
  if (event.key === 'Escape' && !event.defaultPrevented) { event.preventDefault(); setExpanded(false); launcher.current?.focus(); }
 }}>
  {positionError&&<p role="alert">{positionError}</p>}
  <header className="xiaopai-head"><span className="xiaopai-identity"><span className="xiaopai-head-avatar"><XiaopaiAvatar size={32} state={state} /></span><span className="xiaopai-identity-copy"><strong><b className="xiaopai-name" title={personalName}>{personalName}</b><span>你的创作小搭子</span></strong><small>陪你把灵感往前推一步</small></span></span><div><button type="button" className="xiaopai-personal-button" aria-label="个人智能体" title="个人记忆与任务记录" onClick={() => setPersonalOpen(true)}><Brain size={16} /></button><ConversationHistory entries={posterHistory.snapshot.conversations.filter(row => row.targetObjectId === posterTargetId).map(row => ({ id: row.id, cardId: row.targetObjectId, title: row.title || row.targetTitle, messages: [] }))} activeId={posterHistory.snapshot.detail?.conversation.id ?? ''} scriptId={context.project?.script.id ?? ''} blockedCardIds={busy ? [posterTargetId] : []} onSelect={id => posterHistory.client.open(id, posterTargetId)} history={posterHistoryControls} /><button type="button" aria-label="收起小拍" title="收起小拍" onClick={() => { setExpanded(false); launcher.current?.focus(); }}><ChevronDown size={18} /></button></div></header>
  <div className="xiaopai-context"><button type="button" className="xiaopai-scope" disabled={!context.project || Boolean(context.posterEditor)} onClick={() => context.selectedId && void send('定位当前卡')}><LocateFixed size={12} /><span>{context.project ? `${context.project.title} / ${title}${context.posterEditor ? ` / 当前尺寸 · ${context.posterEditor.layoutSource?.ratio ?? '自定义'}` : ''}` : title}</span></button><span className="xiaopai-context-label">{context.posterEditor ? '图文助手' : context.project ? '项目助手' : '页面助手'}</span></div>
  <div className="xiaopai-log" data-draft-scroll="page-assistant-log" ref={log}><ConversationRecordControls history={posterHistoryControls} />
   {context.posterEditor && <div className="xiaopai-editor-note"><strong>当前图文 · {context.posterEditor.layoutSource?.ratio ?? '当前尺寸'}</strong>{context.posterEditor.selection ? <p>{context.posterEditor.selection.text || '空文字层'}</p> : <p>可以调整这一页的排版与样式。改写文字时，先选中文字层。</p>}<small>文字和色块可调整位置、尺寸与样式，也可换背景。先审阅，放入草稿后再点顶部“应用”保存。</small></div>}
   {!shownMessages.length && <div className="xiaopai-welcome">
    <div className="xiaopai-welcome-art" aria-hidden="true"><span className="xiaopai-welcome-orbit" /><Sparkles className="xiaopai-welcome-sparkle" size={17} strokeWidth={1.4} /><span className="xiaopai-welcome-dot" /><XiaopaiAvatar size={56} state="done" /><span className="xiaopai-welcome-hi">hi</span></div>
    <h3>{context.posterEditor ? '这页，一起打磨一下？' : context.project ? '下一步，我们一起。' : `嗨，我是${personalName}`}</h3>
    <p>{context.posterEditor ? '调调排版，润润文字，让这一页更出彩。' : context.project ? '改文字、找卡片、看进度，我来搭把手。' : '找功能、选技能，陪你轻松开个头。'}</p>
    <div className="xiaopai-shortcut-heading"><span>从这里开始</span><i /></div>
    <div className="xiaopai-shortcuts">{shortcuts.map(({ text, label, detail, icon: Icon, tone }) => <button type="button" key={text} aria-label={text} disabled={busy} onClick={() => void send(text)}><span className={`xiaopai-shortcut-icon is-${tone}`}><Icon size={18} strokeWidth={1.65} /></span><span className="xiaopai-shortcut-copy"><strong>{label}</strong><small>{detail}</small></span><ArrowUpRight className="xiaopai-shortcut-arrow" size={15} strokeWidth={1.5} /></button>)}</div>
    {!context.project && <small className="xiaopai-welcome-note">打开项目后，还能一起改文字、看进度</small>}
   </div>}
   {messages.length > 0 && !posterHistory.snapshot.detail && <p className="xiaopai-history-note">旧版本机记录可能不完整，不作为当前话题的已保存正文。</p>}
   {shownMessages.map((message, index) => <div key={index} className={`xiaopai-message is-${message.role}`}>{message.text}{Boolean(message.runIds?.length)&&<button type="button" className="xiaopai-result-link" onClick={()=>{const projectId=getContext().project?.id;void Promise.all(message.runIds!.map(id=>getRun(id))).then(runs=>{if(getContext().project?.id!==projectId)return;if(runs.some(run=>run.scope.projectId!==projectId))throw new Error();const labels:Record<string,string>={queued:'排队中',running:'制作中',succeeded:'成功',failed:'失败',cancelled:'已取消',waiting_external:'结果待核实',interrupted:'已中断'};setStatus(runs.map((run,index)=>`${index+1}：${labels[run.state]??'等待处理'}`).join('；'));},()=>setStatus('暂时取不到原运行状态，没有重新提交。')).catch(()=>setStatus('运行范围无法核对，没有执行其他操作。'));}}>核对运行状态</button>}</div>)}
   {pending && <div ref={proposalElement} className="xiaopai-proposal" aria-label="小拍修改提案">
    <strong>{findNode(context.project!, pending.proposal.cardId)?.title}{pending.proposal.kind === 'poster_text' ? ' / 当前文字层' : pending.proposal.kind === 'poster_layout' ? ' / 排版与样式' : ''}</strong>
    {pending.proposal.kind === 'poster_layout' ? <>
     {layoutPreview && pending.original.posterEditor?.layoutSource ? <PosterLayoutReview source={pending.original.posterEditor.layoutSource} proposal={pending.proposal} preview={layoutPreview} /> : <p>草稿范围已改变，请重新提出修改。</p>}
     {layoutPreview?.image && pending.proposal.background !== undefined && <small>背景色位于现有图片下方，整页图片仍保留。</small>}
     <small>仅调整当前尺寸的排版与样式，文字和图片保留。放入草稿后，顶部“应用”才保存。</small>
    </> : pending.proposal.kind === 'poster_text' ? <>
     <span>改前</span><div className="xiaopai-before">{pending.original.posterEditor?.selection?.text}</div><span>改后</span><div className="xiaopai-after">{pending.proposal.text}</div><small>仅修改当前尺寸的这个文字层。放入草稿后仍可编辑，顶部“应用”才保存。</small>
    </> : pending.proposal.kind === 'edit' ? <>
     <span>原文</span><div className="xiaopai-before">{findNode(pending.original.project!, pending.proposal.cardId)?.title}<br />{findNode(pending.original.project!, pending.proposal.cardId)?.prompt}</div><span>新文</span><div className="xiaopai-after">{pending.proposal.title}<br />{pending.proposal.prompt}</div>
    </> : <p>为这张卡生成 {pending.proposal.count} 张图，新结果进入候选。</p>}
    <div className="xiaopai-proposal-buttons"><button type="button" disabled={busy || (pending.proposal.kind === 'poster_layout' && !layoutPreview)} onClick={() => void applyPending(pending)}>{pending.proposal.kind === 'poster_text' || pending.proposal.kind === 'poster_layout' ? '放入图文草稿' : pending.proposal.kind === 'edit' ? '应用修改' : pending.proposal.count > 4 ? '查看数量确认' : '开始制作'}</button><button type="button" disabled={busy} onClick={() => { setPending(null); setStatus('已保留原内容。'); setState('idle'); }}>保留原文</button></div>
   </div>}
   {draftPreview && <div className="xiaopai-proposal"><strong>保留你的未发送草稿</strong><span>原草稿</span><div className="xiaopai-before">{draftPreview.before}</div><span>建议草稿</span><div className="xiaopai-after">{draftPreview.text}</div><div className="xiaopai-proposal-buttons">{['替换草稿', '追加草稿'].map((label, index) => <button type="button" key={label} onClick={() => { const h = host?.current; if (!h || h.homeDraft !== draftPreview.before) { setStatus('草稿已改变，请重新准备。'); setDraftPreview(null); return; } const next=index?`${draftPreview.before}\n${draftPreview.text}`:draftPreview.text;if(next.length>4000){setStatus('首页草稿最多 4000 字，请先缩短再填写。');return;}h.navigate('home'); h.prepareDraft(next); setDraftPreview(null); setStatus('草稿已准备，尚未开始创作。'); }}>{label}</button>)}<button type="button" onClick={() => setDraftPreview(null)}>保留原文</button></div></div>}
  </div>
  {status && <p className="xiaopai-status" role={state === 'attention' ? 'alert' : 'status'}>{state === 'done' && <Check size={13} />}{status}</p>}
  <form className="xiaopai-compose" onSubmit={event => { event.preventDefault(); void send(); }}><textarea data-draft-field="page-assistant-input" ref={inputBox} disabled={!posterDraftState.server.canEdit} data-voice-ignore aria-label="给小拍的请求" placeholder={context.posterEditor ? '这页想怎么改？告诉我吧…' : context.project ? '下一步想做什么？和我说说…' : '试试「打开项目」或「打开技能」…'} maxLength={4000} value={input} onChange={event => setInput(event.target.value)} onKeyDown={event => { if (event.key === 'Enter' && !event.shiftKey && !event.nativeEvent.isComposing && event.nativeEvent.keyCode !== 229) { event.preventDefault(); void send(); } }} /><div><small><span className="xiaopai-compose-dot" />{context.posterEditor ? '审阅后，再放入草稿' : context.project ? '操作前，先核对范围' : '快捷指令，随时叫我'}</small><span className="xiaopai-compose-actions"><ComposerMic available={canDictate} disabled={busy || !posterDraftState.server.canEdit} onText={spoken} />{busy ? <button type="button" aria-label="停止后续步骤" onClick={stop}><Square size={14} /></button> : <button type="submit" aria-label="发送给小拍" disabled={!input.trim() || !posterDraftState.server.canSubmit}><ArrowUp size={18} /></button>}</span></div></form>
 </section>;
 const w = host?.current.page === 'editor' ? workspace?.current : undefined;
 const personalScope: PersonalRuntimeScope | undefined = w ? { projectId: w.project.id, branchId: w.branchId, ...(/^[0-9a-f-]{36}$/i.test(w.selectedId) ? { targetObjectId: w.selectedId } : {}) } : undefined;
 const openPersonal = (inspection = false) => { if (inspection === true) setInspectionRequest(value => value + 1); setPersonalSettings(false); setMemoryReview(null); setPersonalOpen(true); };
 const openPersonalProject = (id: string) => { setPersonalOpen(false); bindings.current.host?.current.openProject(id); };
 const beforePersonalSend = async (scope?: PersonalRuntimeScope) => {
  const live = bindings.current.workspace?.current;
  if (live && scope?.projectId === live.project.id) await live.ensure(scope.targetObjectId ?? live.project.script.id);
 };
 const reviewMemory = (text: string, scope?: PersonalRuntimeScope) => {
  if (!parsePersonalMemoryIntent(text)) return false;
  setMemoryReview({ text, projectId: scope?.projectId }); setPersonalSettings(false); setPersonalOpen(true);
  return true;
 };
 const workspaceView = (compact: boolean) => <PersonalAgentWorkspace controller={personalRuntime} namespace={namespace} inspectionRequest={inspectionRequest} name={personalName} projects={host?.current.projects ?? []} context={personalScope} compact={compact} beforeSend={beforePersonalSend} onMemoryIntent={reviewMemory} onOpenProject={openPersonalProject} onSettings={() => { setPersonalSettings(true); setPersonalOpen(true); }} onClose={compact ? () => setExpanded(false) : () => setPersonalOpen(false)} draft={personalDraft} onDraftChange={setPersonalDraft} draftStatus={{ snapshot: personalDraftState.snapshot, server: personalDraftState.server, onRestore: personalDraftState.client.restore }} onDraftSubmit={preparePersonalDraft} onExpand={() => openPersonal()} />;
 const panel = context.posterEditor ? localPanel : <section className="xiaopai-panel personal-agent-compact" aria-label="小拍页面助手">{workspaceView(true)}</section>;
 const activity=w?.summary;
 const serverWorking = personalRuntime.working || Boolean(personalRuntime.detail?.turns.some(personalTurnActive));
 const serverReview = Boolean(personalRuntime.detail?.turns.some(turn => turn.proposals.some(proposal => proposal.deliveryState === 'waiting_approval')));
 const badge=pending||serverReview?'待确认':state==='attention'||activity?.failed||personalRuntime.error?'需处理':activity?.waiting?'有结果':'';
 const pose: XiaopaiAvatarState=busy?state:pending||serverReview?'confirmation':serverWorking?'working':activity?.failed?'attention':activity?.waiting?'done':activity?.running?'working':state;
 const trigger = <button ref={launcher} type="button" className="xiaopai-launcher" aria-label={expanded ? '收起小拍' : '打开小拍'} aria-describedby={badge?'xiaopai-launcher-status':undefined} aria-expanded={expanded} onClick={() => setExpanded(!expanded)}><XiaopaiAvatar size={56} state={pose} />{badge&&<span id="xiaopai-launcher-status" className="xiaopai-badge">{badge}</span>}</button>;
 const bottom=20+(context.posterEditor ? posterEditor?.current?.bottomInset??0 : w?.bottomInset??0);
 const compact=viewport.width<768||viewport.height-bottom-96<440;
 const rightInset=context.posterEditor ? (viewport.width>800 ? 300 : 0) : w?.rightInset??0;
 const surface = <div className={`xiaopai-surface${compact?' is-compact':''}`} style={{ bottom: `${bottom}px`, right: `calc(max(20px, env(safe-area-inset-right)) + ${rightInset}px)`, '--xiaopai-bottom':`${bottom}px` } as CSSProperties}>
  {expanded && !peek && panel}
  {host?.current.presentation !== 'inline' && trigger}
 </div>;
 return <Context.Provider value={{ registerHost, registerWorkspace, registerPosterEditor, refresh, expanded, setExpanded, panel, surface, trigger, namespace, openPersonal, projectId: context.project?.id }}>{children}{host && host.current.page !== 'editor' && !w?.scriptOpen && !w?.editorOpen && surface}<Dialog open={personalOpen} onOpenChange={setPersonalOpen}><DialogContent className={personalSettings || memoryReview ? 'personal-agent-dialog' : 'personal-agent-dialog personal-agent-runtime-dialog'} overlayClassName="personal-agent-overlay" showCloseButton={personalSettings || !!memoryReview}><DialogHeader className={personalSettings || memoryReview ? '' : 'sr-only'}><DialogTitle>{memoryReview ? '审阅个人记忆' : '个人智能体'}</DialogTitle><DialogDescription>{memoryReview ? '确认内容和范围后保存。' : '对话、执行进度与真实结果。'}</DialogDescription></DialogHeader>{memoryReview ? <PersonalMemoryIntent key={`${namespace}:${memoryReview.text}`} namespace={namespace} projectId={memoryReview.projectId} text={memoryReview.text} onCancel={() => setMemoryReview(null)} onHandled={message => { if (personalDraft.trim() === memoryReview.text) setPersonalDraft(''); setMemoryReview(null); toast.success(message); }} /> : personalSettings ? <PersonalAgentSettings key={namespace} namespace={namespace} projectId={context.project?.id} onOpenWorkspace={() => setPersonalSettings(false)} /> : workspaceView(false)}</DialogContent></Dialog>{highlight && createPortal(<div className="xiaopai-highlight" aria-hidden="true" style={{ left: highlight.x, top: highlight.y, width: highlight.w, height: highlight.h }}><i /></div>,highlight.host)}</Context.Provider>;
}
