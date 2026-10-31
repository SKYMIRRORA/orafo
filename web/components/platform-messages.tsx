import {useOriginalReadRecovery} from '@/lib/orafo/use-original-read-recovery';
"use client";
import { FunctionHelp } from './function-help';

import { useCallback, useEffect, useMemo, useRef, useState, useSyncExternalStore, type ReactNode } from "react";
import { ArrowLeft, ArrowUpRight, Check, CheckCheck, ChevronRight, Clock3, FileText, Inbox, Mail, MailOpen, Megaphone, Plus, RefreshCw, Search, Send, Sparkles, Tag, X } from "lucide-react";
import { AlertDialog, AlertDialogAction, AlertDialogCancel, AlertDialogContent, AlertDialogDescription, AlertDialogFooter, AlertDialogHeader, AlertDialogTitle } from "./ui/alert-dialog";
import { MarkdownContent } from "./markdown-content";
import { fallbackCatalog } from "@/lib/orafo/model-catalog";
import { canSeeDeveloperAction } from '@/lib/orafo/developer-navigation';
import { EditorDraftStatus } from './editor-draft-status';
import { clearMessageComposeDraft, messageComposeDraftForWrite, messageComposeDraftStore, type MessageCompose as Compose, type MessageComposeDraft } from '@/lib/orafo/message-compose-draft';
import type { EditorDraftSnapshot } from '@/lib/orafo/editor-draft';
import { getSessionScope, onSessionScope } from '@/lib/orafo/session-scope';
import { shownError } from '@/lib/orafo/shown-error';
import {
  MESSAGE_ACTIONS,
  MESSAGE_KINDS,
  MESSAGES_CHANGED,
  attentionMessage,
  appendMessagePage,
  filterInbox,
  formatMessageWhen,
  fromMessageInputValue,
  messageActionLabel,
  messageBodyHint,
  messageEndInput,
  messageError,
  messageFields,
  messageKindLabel,
  messagePageScope,
  messagePhase,
  messageWriteRecoveryRequired,
  messageWriteUncertain,
  notifyMessagesChanged,
  parseMessagePendingWrite,
  platformMessages,
  sameMessageDraft,
  suggestMessageAction,
  toMessageInputValue,
  type MessagePageQuery,
  validateMessageDraft,
  type InboxMessage,
  type ManagedMessage,
  type MessageAction,
  type MessageDraft,
  type MessageFilter,
  type MessageKind,
  type MessagePendingWrite,
} from "@/lib/orafo/messages";
import './account-card-theme.css';
import "./platform-messages.css";
import './message-reading-polish.css';
import { BRAND_NAME, BRAND_MARK_LETTER } from '@/lib/brand';

const filters: { id: MessageFilter; label: string }[] = [
  { id: "unread", label: "未读" },
  { id: "all", label: "全部" },
  { id: "model_update", label: "上新" },
  { id: "model_retire", label: "下架" },
  { id: "discount", label: "折扣" },
  { id: "campaign", label: "活动" },
  { id: "notice", label: "公告" },
];

const kindIcons = { model_update: Sparkles, model_retire: Clock3, discount: Tag, campaign: Megaphone, notice: FileText };
type ManagedFilter = "all" | ManagedMessage["status"];
const emptyComposeSnapshot: EditorDraftSnapshot<MessageComposeDraft> = { value: null, saved: true, error: null, recovered: false, alternatives: [] };
const noDraftSubscription = () => () => {};

function catalogLabel(id: string) {
  return fallbackCatalog().find(item => item.id === id)?.name || id;
}

function shownWhen(item: InboxMessage | ManagedMessage) {
  if ("updatedAt" in item && !item.publishedAt) return item.updatedAt;
  return item.publishedAt;
}

function blankDraft(): MessageDraft {
  return { kind: "notice", title: "", summary: "", body: "", modelId: "", replacementModelId: "", subject: "studio", action: "none", pinned: false, startsAt: "", endsAt: "", publish: false };
}

function draftFrom(item: ManagedMessage): MessageDraft {
  return {
    kind: item.kind,
    title: item.title,
    summary: item.summary,
    body: item.body,
    modelId: item.modelId,
    replacementModelId: item.replacementModelId,
    subject: item.subject,
    action: item.action,
    pinned: item.pinned,
    startsAt: toMessageInputValue(item.startsAt),
    endsAt: toMessageInputValue(item.endsAt),
    publish: false,
  };
}

function timed(draft: MessageDraft): MessageDraft {
  return { ...draft, startsAt: fromMessageInputValue(draft.startsAt), endsAt: fromMessageInputValue(draft.endsAt) };
}

const MODEL_GROUPS = [
  ["image", "图片"],
  ["video", "视频"],
  ["audio", "声音"],
] as const;

function MessageComposer({ compose, busy, pendingReview, developer = false, onChange, onClose, onSave }: {
  compose: { id?: string; status?: ManagedMessage["status"]; timeLocked?: boolean; draft: MessageDraft };
  busy: boolean;
  pendingReview?: boolean;
  developer?: boolean;
  onChange: (draft: MessageDraft) => void;
  onClose: () => void;
  onSave: (publish: boolean) => void;
}) {
  const [preview, setPreview] = useState(false);
  const [later, setLater] = useState(Boolean(compose.draft.startsAt));
  const draft = compose.draft;
  const fields = messageFields(draft.kind, draft.subject);
  const locked = busy || compose.status === "archived";
  const catalog = fallbackCatalog();
  const known = catalog.some(item => item.id === draft.modelId);
  const setDraft = (patch: Partial<MessageDraft>) => onChange({ ...draft, ...patch });
  return (
    <form className="platform-message-form" onSubmit={event => { event.preventDefault(); onSave(true); }}>
      <button type="button" className="platform-message-back" disabled={busy} onClick={onClose}><ArrowLeft size={16} />返回消息</button>
      <div className="platform-message-form-head">
        <div><h2>{compose.id ? "编辑消息" : "发布消息"}</h2>{compose.status === "published" && <p className="platform-message-field-hint">正在编辑已发布消息</p>}</div>
        <div className="platform-message-editor-tools"><FunctionHelp topic="messages" /><button type="button" aria-pressed={preview} onClick={() => setPreview(value => !value)}>{preview ? "返回编辑" : "预览效果"}</button><button type="button" aria-label="关闭编辑" disabled={busy} onClick={onClose}><X size={18} /></button></div>
      </div>
      {preview ? (
        <article className="platform-message-preview">
          <p className="platform-message-kicker"><i data-kind={draft.kind}>{messageKindLabel[draft.kind]}</i><time>{draft.startsAt ? formatMessageWhen(fromMessageInputValue(draft.startsAt)) : "发出后"}</time></p>
          <h2>{draft.title.trim() || "还没有标题"}</h2>
          <p className="platform-message-summary">{draft.summary.trim() || "还没有摘要"}</p>
          <MarkdownContent className="platform-message-body markdown-embedded" text={draft.body.trim() || "还没有正文"} />
          {fields.model && draft.modelId && <p className="platform-message-model">模型 {draft.modelId}</p>}
          {fields.ends && draft.endsAt && <p className="platform-message-model">到 {formatMessageWhen(fromMessageInputValue(draft.endsAt))}</p>}
        </article>
      ) : (
        <>
          <div className="platform-message-kinds" role="group" aria-label="消息类型">
            {MESSAGE_KINDS.map(kind => (
              <button type="button" key={kind} aria-pressed={draft.kind === kind} disabled={locked || compose.status === "published"} onClick={() => {
                const subject = kind === "model_update" || kind === "model_retire" ? "model" : kind === "discount" ? (draft.modelId ? "model" : "membership") : "studio";
                const action = kind === "campaign" && draft.action === "none" ? "home" : subject === "membership" ? "membership" : suggestMessageAction(kind, draft.action);
                setDraft({ kind, subject, action });
              }}>{messageKindLabel[kind]}</button>
            ))}
          </div>
          <label><span>消息标题 <small>{draft.title.length}/80</small></span><input aria-label="标题" maxLength={80} placeholder="用一句话说清这次更新" value={draft.title} disabled={locked} onChange={event => setDraft({ title: event.target.value })} /></label>
          <label><span>消息摘要 <small>{draft.summary.length}/160</small></span><input aria-label="摘要" maxLength={160} placeholder="在消息列表中展示的简短说明" value={draft.summary} disabled={locked} onChange={event => setDraft({ summary: event.target.value })} /></label>
          <label><span>正文 <small>{draft.body.length}/4000</small></span><textarea aria-label="正文" aria-describedby="platform-message-markdown-hint" maxLength={4000} placeholder={messageBodyHint[draft.kind]} value={draft.body} disabled={locked} onChange={event => setDraft({ body: event.target.value })} /><span id="platform-message-markdown-hint" className="platform-message-field-hint">支持 Markdown 标题、列表、表格和链接。</span></label>
          {fields.discountSubject && (
            <div className="platform-message-kinds" role="group" aria-label="折扣针对">
              <button type="button" aria-pressed={draft.subject === "model"} disabled={locked} onClick={() => setDraft({ subject: "model" })}>针对模型</button>
              <button type="button" aria-pressed={draft.subject === "membership"} disabled={locked} onClick={() => setDraft({ subject: "membership", modelId: "", action: "membership" })}>针对会员</button>
            </div>
          )}
          {fields.model && (
            <label>模型
              <select aria-label="模型" value={known ? draft.modelId : ""} disabled={locked} onChange={event => setDraft({ modelId: event.target.value })}>
                <option value="">从目录里选</option>
                {MODEL_GROUPS.map(([modality, label]) => (
                  <optgroup key={modality} label={label}>
                    {catalog.filter(item => item.modality === modality).map(item => <option key={item.id} value={item.id}>{item.name}</option>)}
                  </optgroup>
                ))}
              </select>
              <input aria-label="模型编号" value={draft.modelId} placeholder="目录里没有就写编号" disabled={locked} onChange={event => setDraft({ modelId: event.target.value, ...(draft.kind === "discount" ? { subject: "model" as const } : {}) })} />
            </label>
          )}
          {fields.replacement && (
            <label>改用
              <select aria-label="改用模型" value={catalog.some(item => item.id === draft.replacementModelId) ? draft.replacementModelId : ""} disabled={locked} onChange={event => setDraft({ replacementModelId: event.target.value })}>
                <option value="">从目录里选</option>
                {MODEL_GROUPS.map(([modality, label]) => (
                  <optgroup key={modality} label={label}>
                    {catalog.filter(item => item.modality === modality && item.id !== draft.modelId).map(item => <option key={item.id} value={item.id}>{item.name}</option>)}
                  </optgroup>
                ))}
              </select>
              <input aria-label="改用模型编号" value={draft.replacementModelId} placeholder="接替它的模型编号" disabled={locked} onChange={event => setDraft({ replacementModelId: event.target.value })} />
            </label>
          )}
          {fields.ends && (
            <div className="platform-message-ends">
              <label>结束<input aria-label="结束时间" type="datetime-local" value={draft.endsAt} disabled={locked} onChange={event => setDraft({ endsAt: event.target.value })} /></label>
              <div role="group" aria-label="结束时间快捷">
                {[3, 7, 31].map(days => <button type="button" key={days} disabled={locked} onClick={() => setDraft({ endsAt: messageEndInput(days) })}>{days === 31 ? "31 天" : `${days} 天`}</button>)}
              </div>
            </div>
          )}
          <details className="platform-message-more">
            <summary>发布设置 <span>跳转位置 · 定时发布 · 置顶</span><ChevronRight size={16} /></summary>
            <label>打开<select aria-label="打开位置" value={draft.action} disabled={locked} onChange={event => setDraft({ action: event.target.value as MessageAction })}>{MESSAGE_ACTIONS.filter(action => canSeeDeveloperAction(action, developer)).map(action => <option key={action} value={action}>{messageActionLabel[action]}</option>)}</select></label>
            <label className="platform-message-pin"><input type="checkbox" checked={later} disabled={locked || compose.timeLocked} onChange={event => { setLater(event.target.checked); if (!event.target.checked) setDraft({ startsAt: "" }); }} />{compose.timeLocked ? "发布已开始，时间固定" : "稍后发出"}</label>
            {later && <label>开始<input aria-label="开始时间" type="datetime-local" value={draft.startsAt} disabled={locked || compose.timeLocked} onChange={event => setDraft({ startsAt: event.target.value })} /></label>}
            <label className="platform-message-pin"><input type="checkbox" checked={draft.pinned} disabled={locked} onChange={event => setDraft({ pinned: event.target.checked })} />置顶，同时最多三条</label>
          </details>
        </>
      )}
      {compose.status !== "archived" && (
        <div className="platform-message-actions">
          <span className="platform-message-save-hint">{pendingReview ? "等待核对提交结果" : busy ? "正在保存…" : compose.status === "published" ? "保存后成员可见" : "草稿仅自己可见"}</span>
          <button type="button" disabled={busy} onClick={() => onSave(false)}>{compose.status === "published" ? "保存修改" : "保存草稿"}</button>
          {compose.status !== "published" && <button type="submit" className="is-send" disabled={busy}><Send size={15} />{draft.startsAt ? "定时发布" : "发布消息"}</button>}
        </div>
      )}
    </form>
  );
}

export function MessageAttention({ onOpen }: { onOpen: (id: string) => void }) {
  const [item, setItem] = useState<InboxMessage | null>(null);
  useEffect(() => {
    let cancelled = false;
    const load = () => { platformMessages.inbox().then(data => { if (!cancelled) setItem(attentionMessage(data.items)); }).catch(() => undefined); };
    load();
    window.addEventListener(MESSAGES_CHANGED, load);
    window.addEventListener("focus", load);
    return () => { cancelled = true; window.removeEventListener(MESSAGES_CHANGED, load); window.removeEventListener("focus", load); };
  }, []);
  if (!item) return null;
  return <button type="button" className="platform-message-attention" onClick={() => onOpen(item.id)}><i data-kind={item.kind}>{messageKindLabel[item.kind]}</i><strong>{item.title}</strong><span>{item.summary}</span></button>;
}

export function useMessageUnread() {
  const [count, setCount] = useState(0);
  useEffect(() => {
    let cancelled = false;
    const load = () => {
      platformMessages.unread().then(next => { if (!cancelled) setCount(next); }).catch(() => undefined);
    };
    load();
    const timer = window.setInterval(load, 60_000);
    window.addEventListener(MESSAGES_CHANGED, load);
    window.addEventListener("focus", load);
    return () => {
      cancelled = true;
      window.clearInterval(timer);
      window.removeEventListener(MESSAGES_CHANGED, load);
      window.removeEventListener("focus", load);
    };
  }, []);
  return count;
}

export default function PlatformMessages({ owner, developer = false, onOpen, assistantTrigger, namespace }: { owner: boolean; developer?: boolean; onOpen: (action: MessageAction) => void; assistantTrigger?: ReactNode; namespace?: string }) {
  const sessionScope = useSyncExternalStore(listener => onSessionScope(() => listener()), getSessionScope, getSessionScope);
  const sessionActive = sessionScope.phase === 'active' && (!namespace || sessionScope.identity === namespace);
  const listSessionKey = `${namespace ?? sessionScope.identity}:${sessionScope.generation}:${sessionScope.phase}`;
  const journalKey = namespace ? `orafo.messages.pending.${namespace}` : "";
  const draftClient = useMemo(() => owner && namespace ? messageComposeDraftStore(namespace) : null, [owner, namespace]);
  const draftSnapshot = useSyncExternalStore(draftClient?.subscribe ?? noDraftSubscription, draftClient?.getSnapshot ?? (() => emptyComposeSnapshot), draftClient?.getSnapshot ?? (() => emptyComposeSnapshot));
  const frame = useMemo(() => ({ active: true }), [owner, namespace, draftClient]);
  const activeFrame = useRef(frame); activeFrame.current = frame;
  const isCurrent = () => owner && frame.active && activeFrame.current === frame;
  const restored = useMemo(() => {
    let previous: MessagePendingWrite | null = null;
    try { if (owner && journalKey) previous = parseMessagePendingWrite(sessionStorage.getItem(journalKey)); } catch { /* New submissions still require their original journal. */ }
    const local = owner && !previous ? draftClient?.getSnapshot().value : null;
    const compose = previous && (previous.kind === 'create' || previous.kind === 'update') ? {
      id: previous.id, revision: previous.expectedRevision, clientRequestId: previous.clientRequestId,
      draft: { ...previous.draft, startsAt: toMessageInputValue(previous.draft.startsAt), endsAt: toMessageInputValue(previous.draft.endsAt) },
    } : local?.compose ?? null;
    return { compose, initialDraft: local?.initialDraft ?? compose?.draft, previous, local: Boolean(local) };
  }, [frame]);
  const [pane, setPane] = useState<"inbox" | "sent">(restored.compose || restored.previous ? 'sent' : 'inbox');
  const [filter, setFilter] = useState<MessageFilter>("all");
  const [items, setItems] = useState<InboxMessage[]>([]);
  const [managed, setManaged] = useState<ManagedMessage[]>([]);
  const [readers, setReaders] = useState(0);
  const [truncated, setTruncated] = useState(false);
  const [state, setState] = useState<"loading" | "ready" | "error">("loading");
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [composeState, setComposeState] = useState<{ frame: typeof frame; value: Compose | null }>(() => ({ frame, value: restored.compose }));
  const compose = sessionActive && owner && composeState.frame === frame ? composeState.value : null;
  const setCompose = (value: Compose | null) => { if (isCurrent()) setComposeState({ frame, value }); };
  const [notice, setNotice] = useState(restored.local ? '已恢复本机未提交编辑，尚未保存或发布到工作室。' : '');
  const [busy, setBusy] = useState(false);
  const [query, setQuery] = useState("");
  const [onlyUnread, setOnlyUnread] = useState(false);
  const [managedFilter, setManagedFilter] = useState<ManagedFilter>("all");
  const [managedState, setManagedState] = useState<"loading" | "ready" | "error">("loading");
  const [managedTruncated, setManagedTruncated] = useState(false);
  const [totalUnread, setTotalUnread] = useState(0);
  const [refreshing, setRefreshing] = useState(false);
  const [pending, setPending] = useState<(() => void) | null>(null);
  const [publishing, setPublishing] = useState<Compose | ManagedMessage | null>(null);
  const [archiving, setArchiving] = useState<ManagedMessage | null>(null);
  const [unresolvedState, setUnresolvedState] = useState<{ frame: typeof frame; value: MessagePendingWrite | null }>(() => ({ frame, value: restored.previous }));
  const unresolved = owner && unresolvedState.frame === frame ? unresolvedState.value : null;
  const setUnresolved = (value: MessagePendingWrite | null) => { if (isCurrent()) setUnresolvedState({ frame, value }); };
  const [directMessage, setDirectMessage] = useState<ManagedMessage | null>(null);
  const [directFetch, setDirectFetch] = useState<"idle" | "loading" | "error" | "missing">("idle");
  const request = useRef(0);
  const pageVersions = useRef({ inbox: 0, sent: 0 });
  const pageRows = useRef<{ inbox: InboxMessage[]; sent: ManagedMessage[] }>({ inbox: items, sent: managed });
  pageRows.current = { inbox: items, sent: managed };
  const dataKeys = useRef({ inbox: '', sent: '' }), pageDepth = useRef({ inbox: 1, sent: 1 });
  const nextPositions = useRef({ inbox: '', sent: '' });
  const retryAppend = useRef({ inbox: false, sent: false });
  const readBatchActive = useRef(false);
  const pageSupported = useRef({ inbox: false, sent: false });
  const [pageLoading, setPageLoading] = useState({ inbox: false, sent: false });
  const [pageErrors, setPageErrors] = useState({ inbox: '', sent: '' });
  const pageQueries = {
    inbox: { q: query, kind: filter === 'unread' ? 'all' : filter, read: onlyUnread || filter === 'unread' ? 'unread' : 'all' } as MessagePageQuery,
    sent: { q: query, kind: filter === 'unread' ? 'all' : filter, read: onlyUnread || filter === 'unread' ? 'unread' : 'all', status: managedFilter } as MessagePageQuery,
  };
  const pageKeys = { inbox: listSessionKey + JSON.stringify(messagePageScope(pageQueries.inbox)), sent: listSessionKey + JSON.stringify(messagePageScope(pageQueries.sent)) };
  const listBinding = useRef({ session: listSessionKey, active: sessionActive, keys: pageKeys, queries: pageQueries });
  listBinding.current = { session: listSessionKey, active: sessionActive, keys: pageKeys, queries: pageQueries };
  const initialDraft = useRef(JSON.stringify(restored.initialDraft));
  const detailRef = useRef<HTMLDivElement>(null);
  const dirty = Boolean(unresolved || compose && JSON.stringify(compose.draft) !== initialDraft.current);

  useEffect(() => {
    frame.active = true;
    initialDraft.current = JSON.stringify(restored.initialDraft);
    setComposeState({ frame, value: restored.compose }); setUnresolvedState({ frame, value: restored.previous });
    setBusy(false);
    setPublishing(null); setArchiving(null); setPending(null); setDirectMessage(null);
    setSelectedId(restored.previous?.id ?? null);
    setPane(restored.compose || restored.previous ? 'sent' : 'inbox');
    setNotice(restored.previous ? "上次提交的结果尚未核对。请先找回原记录，避免重复保存或发布。" : restored.local ? '已恢复本机未提交编辑，尚未保存或发布到工作室。' : '');
    return () => { frame.active = false; draftClient?.flush(); };
  }, [frame]);

  function retainCompose(value: Compose) {
    if (!isCurrent()) return;
    setCompose(value);
    if (draftClient) draftClient.setValue({ compose: value, initialDraft: JSON.parse(initialDraft.current) as MessageDraft });
  }
  function discardCompose() { if (isCurrent()) clearMessageComposeDraft(draftClient, draftClient?.getSnapshot().value ?? null); }
  function restoreCompose(id: string) {
    if (!draftClient || busy || unresolved || !isCurrent()) return;
    const before = draftClient.getSnapshot().value;
    draftClient.restore(id);
    const value = draftClient.getSnapshot().value;
    if (value && value !== before) { initialDraft.current = JSON.stringify(value.initialDraft); setCompose(value.compose); setPane('sent'); setSelectedId(null); setNotice('已恢复本机未提交编辑，仍按原消息版本核对保存。'); }
  }

  const loadPage = useCallback(async (side: 'inbox' | 'sent', append = false) => {
    const binding = listBinding.current;
    if (!binding.active || side === 'sent' && !owner) return;
    const key = binding.keys[side], version = ++pageVersions.current[side], generation = getSessionScope().generation;
    const identity = getSessionScope().identity;
    const assertCurrent = () => {
      const current = getSessionScope(), live = listBinding.current;
      if (!frame.active || activeFrame.current !== frame || !live.active || live.session !== binding.session || live.keys[side] !== key || current.phase !== 'active' || current.identity !== identity || current.generation !== generation || pageVersions.current[side] !== version) throw new Error('消息读取范围已变化，已停止原请求。');
    };
    const prior = dataKeys.current[side] === key;
    if (append && (!prior || !nextPositions.current[side])) return;
    retryAppend.current[side] = append;
    setPageLoading(current => ({ ...current, [side]: true }));
    setPageErrors(current => ({ ...current, [side]: '' }));
    if (!prior) { if (side === 'inbox') setState('loading'); else setManagedState('loading'); }
    const depth = append ? 1 : prior ? pageDepth.current[side] : 1;
    let cursor = append ? nextPositions.current[side] : '';
    try {
      const collected: (InboxMessage | ManagedMessage)[] = [];
      let last: Awaited<ReturnType<typeof platformMessages.inbox>> | Awaited<ReturnType<typeof platformMessages.manage>> | null = null;
      let pages = 0;
      for (let index = 0; index < depth; index++) {
        assertCurrent();
        const options = { ...binding.queries[side], ...(cursor ? { cursor } : {}) };
        last = side === 'inbox' ? await platformMessages.inbox(options, assertCurrent) : await platformMessages.manage(options, assertCurrent);
        assertCurrent();
        collected.push(...last.items); pages++;
        const next = last.nextCursor;
        if (!next) { cursor = ''; break; }
        if (next === cursor) throw new Error('消息续读位置没有前进，原列表已保留。');
        cursor = next;
      }
      assertCurrent();
      if (!last) return;
      dataKeys.current[side] = key; nextPositions.current[side] = cursor;
      pageSupported.current[side] = last.scopeVerified;
      pageDepth.current[side] = append ? pageDepth.current[side] + pages : pages;
      if (side === 'inbox') {
        const rows = append ? appendMessagePage(pageRows.current.inbox, collected as InboxMessage[]) : appendMessagePage([], collected as InboxMessage[]);
        pageRows.current.inbox = rows; setItems(rows); setTotalUnread('unread' in last ? last.unread : 0); setTruncated(last.truncated); setState('ready');
      } else {
        const rows = append ? appendMessagePage(pageRows.current.sent, collected as ManagedMessage[]) : appendMessagePage([], collected as ManagedMessage[]);
        pageRows.current.sent = rows; setManaged(rows); setReaders('readers' in last ? last.readers : 0); setManagedTruncated(last.truncated); setManagedState('ready');
      }
    } catch (error) {
      try { assertCurrent(); } catch { return; }
      setPageErrors(current => ({ ...current, [side]: shownError(error, '消息读取失败，原列表已保留，请重试。') }));
      if (!prior) { if (side === 'inbox') setState('error'); else setManagedState('error'); }
    } finally {
      try { assertCurrent(); setPageLoading(current => ({ ...current, [side]: false })); } catch { /* Retired requests do not alter the next scope. */ }
    }
  }, [owner, frame, listSessionKey]);

  const load = useCallback(async () => {
    const version = ++request.current;
    setRefreshing(true);
    await Promise.allSettled([loadPage('inbox'), ...(owner ? [loadPage('sent')] : [])]);
    if (version === request.current) setRefreshing(false);
  }, [owner, loadPage]);

  useEffect(() => {
    void load();
    const refresh = () => void load();
    const timer = window.setInterval(refresh, 60_000);
    window.addEventListener("focus", refresh);
    window.addEventListener(MESSAGES_CHANGED, refresh);
    return () => { request.current++; pageVersions.current.inbox++; pageVersions.current.sent++; window.clearInterval(timer); window.removeEventListener("focus", refresh); window.removeEventListener(MESSAGES_CHANGED, refresh); };
  }, [load, pageKeys.inbox, pageKeys.sent]);

  useEffect(() => { if (readBatchActive.current) { readBatchActive.current = false; setBusy(false); } }, [listSessionKey]);

  useEffect(() => {
    if (!dirty) return;
    const guard = (event: BeforeUnloadEvent) => { event.preventDefault(); event.returnValue = ""; };
    window.addEventListener("beforeunload", guard);
    return () => window.removeEventListener("beforeunload", guard);
  }, [dirty]);

  const currentPane = pane === 'inbox' || !owner ? 'inbox' : 'sent';
  const currentData = sessionActive && dataKeys.current[currentPane] === pageKeys[currentPane];
  const source = currentData ? currentPane === 'inbox' ? items : managed : [];
  const search = query.trim().toLocaleLowerCase();
  const visible = filterInbox(source, filter).filter(item =>
    (!onlyUnread || item.read === false)
  );
  const currentState = pane === "inbox" || !owner ? state : managedState;
  const selected = visible.find(item => item.id === selectedId) ?? (!search && filter === "all" && !onlyUnread && managedFilter === "all" && directMessage?.id === selectedId ? directMessage : undefined);
  const managedSelected = owner ? managed.find(item => item.id === selected?.id) ?? (directMessage?.id === selected?.id ? directMessage : undefined) : undefined;
  const scheduledSelected = Boolean(managedSelected && messagePhase(managedSelected) === "待发出" && selected?.startsAt);
  const open = Boolean(compose || selectedId);
  const unreadCount = items.filter(item => !item.read).length;
  const restricted = Boolean(search || filter !== "all" || onlyUnread || managedFilter !== "all");

  useEffect(() => {
    if (compose || currentState !== "ready") return;
    if (selectedId && source.some(item => item.id === selectedId) && !visible.some(item => item.id === selectedId)) {
      setSelectedId(null); return;
    }
    if (selectedId || window.matchMedia("(max-width: 1100px)").matches) return;
    if (visible[0]) setSelectedId(visible[0].id);
  }, [compose, currentState, selectedId, source, visible]);

  useEffect(() => {
    const focus = () => {
      if (location.hash.startsWith("#messages/")) setSelectedId(location.hash.slice("#messages/".length));
    };
    focus(); window.addEventListener("hashchange", focus);
    return () => window.removeEventListener("hashchange", focus);
  }, []);

  useEffect(() => {
    if (!selectedId || selected || compose || currentState !== "ready" || !/^[0-9a-f-]{36}$/i.test(selectedId)) {
      if (!selectedId) { setDirectMessage(null); setDirectFetch("idle"); }
      return;
    }
    let cancelled = false;
    setDirectFetch("loading");
    platformMessages.get(selectedId).then(item => {
      if (cancelled) return;
      if (item) { setDirectMessage(item); setDirectFetch("idle"); }
      else { setDirectMessage(null); setDirectFetch("missing"); }
    }).catch(() => {
      if (cancelled) return;
      setDirectMessage(null);
      setDirectFetch("error");
    });
    return () => { cancelled = true; };
  }, [selectedId, selected?.id, Boolean(compose), currentState]);

  useEffect(() => {
    if (document.activeElement?.closest("input,textarea,select")) return;
    if (open) { detailRef.current?.scrollTo({ top: 0 }); detailRef.current?.focus({ preventScroll: true }); }
  }, [selectedId, compose?.id, Boolean(compose)]);

  function navigate(action: () => void) {
    if (busy) return;
    if (unresolved) { setNotice("请先核对原提交结果，再编辑或离开当前消息。"); return; }
    if (dirty) { setPending(() => action); return; }
    if (compose) discardCompose();
    action();
  }

  function edit(value?: ManagedMessage) {
    const next: Compose = value ? { id: value.id, revision: value.revision, status: value.status, timeLocked: value.status === "published" && Boolean(value.startsAt && Date.parse(value.startsAt) <= Date.now()), draft: draftFrom(value) } : { clientRequestId: crypto.randomUUID(), revision: 0, draft: blankDraft() };
    initialDraft.current = JSON.stringify(next.draft);
    retainCompose(next); setSelectedId(null); setNotice("");
  }

  function resetFilters() { setQuery(""); setFilter("all"); setOnlyUnread(false); setManagedFilter("all"); setSelectedId(null); }

  function afterPublish(item: ManagedMessage) {
    setDirectMessage(item);
    const scheduled = messagePhase(item) === "待发出";
    setPane(scheduled || item.status !== "published" ? "sent" : "inbox");
    resetFilters(); setSelectedId(item.id);
    setNotice(scheduled ? "已安排定时发布，到时会出现在成员的收件箱。" : item.status === "published" ? "消息已发布" : "草稿已保存");
  }

  function recordWrite(value: MessagePendingWrite) {
    if (!isCurrent()) return false;
    try { if (journalKey) sessionStorage.setItem(journalKey, JSON.stringify(value)); }
    catch { setNotice("浏览器暂时无法保留本次提交记录，消息尚未提交。请释放存储空间后再试。"); return false; }
    setUnresolved(value); return true;
  }

  function clearWrite() {
    try { if (journalKey) sessionStorage.removeItem(journalKey); } catch { /* Re-reading the original record remains safe after refresh. */ }
    setUnresolved(null);
  }

  async function recoverWrite() {
    if (!unresolved || busy || !isCurrent()) return;
    const localDraft = draftClient?.getSnapshot().value ?? null;
    const submittedDraft = messageComposeDraftForWrite(localDraft, unresolved);
    setBusy(true); setNotice("");
    try {
      const found = unresolved.kind === "create" ? await platformMessages.recover(unresolved.clientRequestId!) : await platformMessages.recoverOriginal(unresolved.id!);
      if (!isCurrent()) return;
      if (!found) throw new Error("原消息暂时无法核对");
      setDirectMessage(found);
      clearWrite();
      if ((unresolved.kind === "update"||unresolved.kind === "create") && !sameMessageDraft(found, unresolved.draft)) {
        const draft = { ...unresolved.draft, startsAt: toMessageInputValue(unresolved.draft.startsAt), endsAt: toMessageInputValue(unresolved.draft.endsAt) };
        initialDraft.current = JSON.stringify(draftFrom(found));
        retainCompose({ id: found.id, revision: found.revision, status: found.status, timeLocked: found.status === "published" && Boolean(found.startsAt && Date.parse(found.startsAt) <= Date.now()), draft });
        setNotice(found.revision === unresolved.expectedRevision ? "原消息未出现本次修改，输入已保留。请确认后重新保存。" : "原消息已有其他修订。本次输入已保留；再次保存会覆盖当前服务端内容，请先检查。");
      } else {
        clearMessageComposeDraft(draftClient, submittedDraft);
        setCompose(null); afterPublish(found);
        setNotice(unresolved.kind === "create" && found.status === "draft" ? "已找回原草稿。请检查内容，再明确发布。" : unresolved.kind === "publish" && found.status === "draft" ? "原消息仍是草稿，没有重复发布。请检查后再次确认发布。" : "已找回原消息的当前状态，没有再次创建或发布。");
      }
      setManaged(old => old.some(item => item.id === found.id) ? old.map(item => item.id === found.id ? found : item) : [found, ...old]);
      setItems(old => old.flatMap(item => item.id === found.id ? found.status === "published" ? [found] : [] : [item]));
    } catch (error) { if (isCurrent()) setNotice(`原提交仍待核对：${messageError(error)}。请保留当前页面，恢复连接后再次核对。`); }
    finally { if (isCurrent()) setBusy(false); }
  }

  async function save(publish: boolean) {
    if (!compose || busy || unresolved || !isCurrent()) return;
    const submittedDraft = draftClient?.getSnapshot().value ?? null;
    const draft = timed({ ...compose.draft, publish });
    const problem = validateMessageDraft(draft);
    if (problem) { setNotice(problem); return; }
    const clientRequestId = compose.clientRequestId || crypto.randomUUID();
    const submission: MessagePendingWrite = { kind: compose.id ? "update" : "create", draft: { ...draft, publish: false }, id: compose.id, expectedRevision: compose.revision, clientRequestId };
    if (!recordWrite(submission)) return;
    setBusy(true); setNotice("");
    try {
      const saved = compose.id ? await platformMessages.update(compose.id, compose.revision, draft) : await platformMessages.create(submission.draft, clientRequestId);
      if (!isCurrent()) return;
      if (!saved) throw new Error("消息没有保存");
      // Retain the committed revision if the separate publication request fails.
      const savedCompose = { id: saved.id, revision: saved.revision, status: saved.status, timeLocked: saved.status === "published" && Boolean(saved.startsAt && Date.parse(saved.startsAt) <= Date.now()), draft: draftFrom(saved) };
      initialDraft.current = JSON.stringify(savedCompose.draft);
      setCompose(savedCompose);
      clearMessageComposeDraft(draftClient, submittedDraft);
      clearWrite();
      if (publish && saved.status === "draft" && !recordWrite({ kind: "publish", id: saved.id, expectedRevision: saved.revision, draft: timed(draftFrom(saved)) })) return;
      const issued = publish && saved.status === "draft" ? await platformMessages.publish(saved.id, saved.revision) : saved;
      if (!isCurrent()) return;
      if (!issued) throw new Error("消息没有发出");
      clearWrite();
      setCompose(null); afterPublish(issued);
      notifyMessagesChanged();
    } catch (error) {
      if (!isCurrent()) return;
      if (!messageWriteRecoveryRequired(error)) clearWrite();
      setNotice(messageWriteUncertain(error) ? "提交结果暂未确认，内容与原提交标识已保留。请先核对原记录，不要重复保存或发布。" : `${messageError(error)}${messageWriteRecoveryRequired(error) ? "。请核对原消息版本，当前输入已保留。" : ""}`);
    }
    finally { if (isCurrent()) { await load(); if (isCurrent()) setBusy(false); } }
  }

  async function issue(item: ManagedMessage) {
    if (busy || unresolved || !isCurrent()) return;
    const problem = validateMessageDraft({ ...timed(draftFrom(item)), publish: true });
    if (problem) { setNotice(problem); return; }
    if (!recordWrite({ kind: "publish", id: item.id, expectedRevision: item.revision, draft: timed(draftFrom(item)) })) return;
    setBusy(true); setNotice("");
    try {
      const issued = await platformMessages.publish(item.id, item.revision);
      if (!isCurrent()) return;
      if (!issued) throw new Error("消息没有发出");
      clearWrite();
      afterPublish(issued); notifyMessagesChanged();
    } catch (error) { if (isCurrent()) { if (!messageWriteRecoveryRequired(error)) clearWrite(); setNotice(messageWriteUncertain(error) ? "发布结果暂未确认。请核对原消息状态，不要再次发布。" : `${messageError(error)}${messageWriteRecoveryRequired(error) ? "。请核对原消息版本。" : ""}`); } }
    finally { if (isCurrent()) { await load(); if (isCurrent()) setBusy(false); } }
  }

  async function archive(item: ManagedMessage) {
    if (busy || unresolved || !isCurrent()) return;
    if (!recordWrite({ kind: "archive", id: item.id, expectedRevision: item.revision, draft: timed(draftFrom(item)) })) return;
    setBusy(true); setNotice("");
    try {
      await platformMessages.archive(item.id, item.revision);
      if (!isCurrent()) return;
      clearWrite();
      setSelectedId(null); setNotice("消息已归档，可在发布管理的「已归档」中查看。");
      notifyMessagesChanged();
    } catch (error) { if (isCurrent()) { if (!messageWriteRecoveryRequired(error)) clearWrite(); setNotice(messageWriteUncertain(error) ? "归档结果暂未确认。请核对原消息状态。" : `${messageError(error)}${messageWriteRecoveryRequired(error) ? "。请核对原消息版本。" : ""}`); } }
    finally { if (isCurrent()) { await load(); if (isCurrent()) setBusy(false); } }
  }

  async function markRead(ids: string[]) {
    if (!ids.length || busy || !sessionActive || !currentData) return;
    const frozen = [...new Set(ids)], generation = getSessionScope().generation, identity = getSessionScope().identity;
    const assertCurrent = () => { const current = getSessionScope(); if (!frame.active || activeFrame.current !== frame || current.phase !== 'active' || current.identity !== identity || current.generation !== generation) throw new Error('账号或消息窗口已变化，已停止原已读操作。'); };
    readBatchActive.current = true;
    setBusy(true); setNotice("");
    let completed = 0;
    try {
      for (let index = 0; index < frozen.length; index += 40) {
        assertCurrent();
        const batch = frozen.slice(index, index + 40);
        const result = await platformMessages.read(batch, assertCurrent);
        assertCurrent();
        completed += batch.length;
        const next = pageRows.current.inbox.map(item => batch.includes(item.id) ? { ...item, read: true } : item);
        pageRows.current.inbox = next; setItems(next);
        setTotalUnread(result.unread);
      }
      setNotice(frozen.length > 1 ? "本页已加载消息已标为已读，未包含尚未加载的记录" : "已标为已读");
      notifyMessagesChanged();
    } catch (error) { try { assertCurrent(); setNotice(`${completed ? `已完成 ${completed} 条，剩余消息未确认。` : "本次已读操作未确认。"}${messageError(error)}；请核对收件箱后继续处理剩余未读。`); } catch { /* Retired receipt cannot alter the new actor's page. */ } }
    finally { try { assertCurrent(); readBatchActive.current = false; await load(); assertCurrent(); setBusy(false); } catch { /* Old sessions cannot refresh or clear new busy state. */ } }
  }

  function requestPublish(value: Compose | ManagedMessage) {
    if (busy || unresolved || !isCurrent()) return;
    const draft = "draft" in value ? value.draft : draftFrom(value);
    const problem = validateMessageDraft(timed({ ...draft, publish: true }));
    if (problem) { setNotice(problem); return; }
    setPublishing(value);
  }

  const empty = currentState === "ready" && !source.length && !restricted;
  const publicationStart = publishing ? "draft" in publishing ? publishing.draft.startsAt : publishing.startsAt : "";
  const publicationScheduled = Boolean(publicationStart && Date.parse(publicationStart) > Date.now());
  useOriginalReadRecovery(unresolved?`${namespace}:${unresolved.clientRequestId||unresolved.id}:${unresolved.kind}`:null,recoverWrite);
  if (!sessionActive) return <section className="platform-messages account-card-surface"><h1>消息中心</h1><p role="status">正在核对当前账号与工作室，原消息读取已暂停。</p></section>;
  return (
    <section className="platform-messages account-card-surface">
      <header className="platform-message-heading account-surface-hero">
        <div>
          <h1>消息中心{totalUnread > 0 && <span className="platform-message-total">{totalUnread} 条未读</span>}</h1>
          <p>模型动态、活动与工作室公告。{currentState === 'error' ? <span className="platform-message-conn is-offline" role="status">连接异常</span> : currentState === 'loading' ? <span className="platform-message-conn is-syncing" role="status">同步中</span> : <span className="platform-message-conn is-online" role="status">已连接</span>}</p>
        </div>
        <div className="platform-message-header-actions">
          <FunctionHelp topic="messages" />
          <button type="button" className="platform-message-refresh" aria-label="刷新消息" disabled={refreshing || busy} onClick={() => void load()}><RefreshCw size={17} className={refreshing ? "is-spinning" : ""} /></button>
          {owner && <button type="button" className="platform-message-write" disabled={busy} onClick={() => navigate(() => edit())}><Plus size={17} /><span>写消息</span></button>}
          {assistantTrigger && <span className="xiaopai-inline-launcher">{assistantTrigger}</span>}
        </div>
      </header>
      <div className="platform-message-workspace">
        <div className="platform-message-workspace-head account-surface-card">
          <div className="platform-message-switch" role="group" aria-label="消息范围">
            <button type="button" aria-pressed={pane === "inbox"} disabled={busy} onClick={() => navigate(() => { setPane("inbox"); setCompose(null); resetFilters(); })}><Inbox size={17} />收件箱{totalUnread > 0 && <span>{totalUnread}</span>}</button>
            {owner && <button type="button" aria-pressed={pane === "sent"} disabled={busy} onClick={() => navigate(() => { setPane("sent"); setCompose(null); resetFilters(); })}><Send size={16} />发布管理{managed.filter(item => item.status === "draft").length > 0 && <span className="is-neutral">{managed.filter(item => item.status === "draft").length}</span>}</button>}
          </div>
          <span className="platform-message-workspace-caption">{pane === "inbox" ? "已发布且有效的工作室消息" : "草稿、定时与历史发布"}</span>
        </div>
        {notice && <div className="platform-message-notice" role="status"><span>{notice}</span><button type="button" aria-label="关闭提示" onClick={() => setNotice("")}><X size={15} /></button></div>}
        {owner && draftClient && <EditorDraftStatus snapshot={draftSnapshot} onRestore={busy || unresolved ? undefined : restoreCompose} />}
        {unresolved && <div className="platform-message-notice" role="status"><span>原提交结果待核对，当前内容已保留。</span><button type="button" disabled={busy} onClick={() => void recoverWrite()}>{unresolved.kind === "create" ? "找回已提交草稿" : "核对原消息状态"}</button></div>}
        <div className={"platform-message-layout" + (open ? " is-open" : "")}>
          <aside className="platform-message-list account-surface-card" aria-label="消息列表">
            <div className="platform-message-list-controls">
              <div className="platform-message-search"><Search size={16} /><input aria-label="搜索消息" placeholder="搜索标题、正文或模型" maxLength={200} disabled={busy} value={query} onChange={event => setQuery(event.target.value.replace(/[\x00-\x1f\x7f]/g, ' '))} />{query && <button type="button" disabled={busy} aria-label="清空搜索" onClick={() => setQuery("")}><X size={14} /></button>}</div>
              <div className="platform-message-filters" role="group" aria-label="消息类型筛选">
                {filters.filter(item => item.id !== "unread").map(item => <button type="button" key={item.id} aria-pressed={filter === item.id} disabled={busy} onClick={() => { setFilter(item.id); setSelectedId(null); }}>{item.label}</button>)}
              </div>
              {pane === "sent" && <div className="platform-message-status-filter"><label htmlFor="message-status">发布状态</label><select id="message-status" value={managedFilter} disabled={busy} onChange={event => { setManagedFilter(event.target.value as ManagedFilter); setSelectedId(null); }}><option value="all">全部状态</option><option value="draft">草稿</option><option value="published">已发布 / 定时</option><option value="archived">已归档</option></select></div>}
              <div className="platform-message-list-meta">
                {pane === "inbox" ? <button type="button" className={"platform-message-unread-toggle" + (onlyUnread ? " is-on" : "")} aria-pressed={onlyUnread} disabled={busy} onClick={() => { setOnlyUnread(value => !value); setSelectedId(null); }}><span className="platform-message-check">{onlyUnread && <Check size={10} />}</span>只看未读</button> : <span>{visible.length} 条消息</span>}
                {pane === "inbox" && unreadCount > 0 && <button type="button" className="platform-message-quiet" disabled={busy} onClick={() => void markRead(visible.filter(item => !item.read).map(item => item.id))} title="只处理点击时当前筛选中已加载的消息，不包含未加载记录"><CheckCheck size={14} />本页已读</button>}
              </div>
            </div>
            <div className="platform-message-list-items" aria-busy={currentState === "loading"}>
              {currentState === "loading" && <div className="platform-message-loading" role="status"><RefreshCw size={18} className="is-spinning" /><p>正在读取消息…</p></div>}
              {currentState === "error" && <div className="platform-message-empty"><Mail size={27} /><h2>消息暂时无法加载</h2><p>请检查连接后重新试试。</p><button type="button" onClick={() => void load()}><RefreshCw size={14} />重新加载</button></div>}
              {currentState === "ready" && visible.length === 0 && <div className="platform-message-empty"><Inbox size={28} /><h2>{restricted ? onlyUnread ? "未读消息已处理完" : "没有找到相关消息" : pane === "sent" ? "还没有发布记录" : "收件箱没有消息"}</h2><p>{restricted ? "试试其他关键词，或查看全部消息。" : pane === "sent" ? "保存的草稿和发布记录会出现在这里。" : "新的模型动态、活动与公告会在这里送达。"}</p>{restricted && <button type="button" onClick={resetFilters}>查看全部消息<ChevronRight size={14} /></button>}</div>}
              {visible.map(item => {
                const Icon = kindIcons[item.kind];
                return <button type="button" key={item.id} className={"platform-message-row" + (item.id === selectedId ? " is-selected" : "") + (pane === "inbox" && !item.read ? " is-unread" : "")} aria-current={item.id === selectedId ? "true" : undefined} disabled={busy} onClick={() => navigate(() => { setSelectedId(item.id); setCompose(null); })}>
                  <span className="platform-message-row-top"><i data-kind={item.kind}><Icon size={12} />{messageKindLabel[item.kind]}</i>{item.pinned && <em>置顶</em>}{pane === "sent" && "status" in item && <em>{messagePhase(item as ManagedMessage)}</em>}<time dateTime={shownWhen(item)}>{formatMessageWhen(shownWhen(item))}</time></span>
                  <strong>{item.title}</strong><small>{item.summary}</small><span className="platform-message-row-bottom">{item.subject === "model" && item.modelId ? catalogLabel(item.modelId) : item.subject === "membership" ? "会员与积分" : `${BRAND_NAME}工作室`}<ChevronRight size={13} /></span>
                </button>;
              })}
              {currentData && <p className="platform-message-note">已加载 {source.length} 条。{pageSupported.current[currentPane] ? '搜索覆盖当前授权范围的标题、摘要、正文、模型名称和编号；筛选后再分页。' : '当前为兼容读取，完整搜索与续读需更新消息服务。'}</p>}
              {pageErrors[currentPane] && <div className="platform-message-page-error" role="alert"><p>{pageErrors[currentPane]} 已加载的消息与编辑仍保留。</p><button type="button" disabled={busy || pageLoading[currentPane]} onClick={() => void loadPage(currentPane, retryAppend.current[currentPane])}>重试读取消息</button></div>}
              {currentData && (currentPane === 'inbox' ? truncated : managedTruncated) && (nextPositions.current[currentPane] ? <button type="button" className="platform-message-more-history" disabled={busy || pageLoading[currentPane]} onClick={() => void loadPage(currentPane, true)}>{pageLoading[currentPane] ? '正在读取更早消息…' : '继续读取更早消息'}</button> : <p className="platform-message-note">当前服务未提供更早记录的续读位置，尚不能显示全部历史。</p>)}
            </div>
            <div className="platform-message-list-footer"><span className={"platform-message-live-dot" + (currentState === "error" ? " is-offline" : "")} />{currentState === "error" ? "连接异常，列表可能不是最新" : "仅工作室内消息"}<span>{currentState === "error" ? "点上方刷新重试" : "每分钟更新"}</span></div>
          </aside>
          <div className="platform-message-reading account-surface-card" ref={detailRef} tabIndex={-1} aria-label={compose ? "编辑消息" : "消息详情"}>
            {compose ? <MessageComposer key={compose.id || "new"} developer={developer} compose={compose} busy={busy || Boolean(unresolved)} pendingReview={!busy && Boolean(unresolved)} onClose={() => navigate(() => setCompose(null))} onChange={draft => retainCompose({ ...compose, draft })} onSave={publish => publish ? requestPublish(compose) : void save(false)} /> : selected ? <article>
              <div className="platform-message-reading-toolbar"><button type="button" className="platform-message-back" onClick={() => setSelectedId(null)}><ArrowLeft size={16} />返回消息</button><span>{pane === "inbox" ? "工作室消息" : "发布记录"}</span>{pane === "inbox" && <span className="platform-message-read-status">{selected.read ? <><CheckCheck size={14} />已读</> : <><span className="platform-message-live-dot" />未读</>}</span>}</div>
              <div className="platform-message-article-content">
                <p className="platform-message-kicker"><i data-kind={selected.kind}>{messageKindLabel[selected.kind]}</i>{selected.pinned && <span>置顶</span>}<time dateTime={shownWhen(selected)}>{formatMessageWhen(shownWhen(selected))}</time></p>
                <h2>{selected.title}</h2><p className="platform-message-summary">{selected.summary}</p>
                {(selected.modelId || selected.subject === "membership" || selected.endsAt || scheduledSelected) && <div className="platform-message-context">
                  {scheduledSelected && <span>计划发布时间<strong>{toMessageInputValue(selected.startsAt).replace("T", " ")}</strong></span>}
                  {selected.modelId && <span>相关模型<strong>{catalogLabel(selected.modelId)}</strong></span>}
                  {selected.replacementModelId && <span>建议改用<strong>{catalogLabel(selected.replacementModelId)}</strong></span>}
                  {selected.subject === "membership" && <span>适用范围<strong>会员与积分</strong></span>}
                  {selected.endsAt && <span>截止时间<strong>{formatMessageWhen(selected.endsAt)}</strong></span>}
                </div>}
                <MarkdownContent className="platform-message-body markdown-embedded" text={selected.body} />
                {managedSelected?.supersededBy && <p className="platform-message-model">这条消息已被后续更新接替，不再出现在收件箱。</p>}
                <div className="platform-message-reader-actions">
                  {pane === "inbox" && !selected.read && <button type="button" className="platform-message-open" disabled={busy} onClick={() => void markRead([selected.id])}><Check size={16} />知道了</button>}
                  {selected.action !== "none" && canSeeDeveloperAction(selected.action, developer) && <button type="button" className="platform-message-destination" onClick={() => onOpen(selected.action)}>{messageActionLabel[selected.action]}<ArrowUpRight size={16} /></button>}
                </div>
                <footer className="platform-message-article-footer"><span className="platform-message-sender"><span>{BRAND_MARK_LETTER}</span>{BRAND_NAME}工作室</span><span>{pane === "inbox" ? selected.read ? "你已读过这条消息" : "点击「知道了」后标记为已读" : "仅所有者可以管理消息"}</span></footer>
                {owner && managedSelected && <div className="platform-message-management">
                  <p>{managedSelected.readCount} / {readers} 人已读 · {managedSelected.supersededBy ? "已被接替" : messagePhase(managedSelected)}</p>
                  {managedSelected.status !== "archived" && <div className="platform-message-actions"><button type="button" disabled={busy} onClick={() => navigate(() => edit(managedSelected))}>编辑消息</button><button type="button" disabled={busy} onClick={() => setArchiving(managedSelected)}>归档</button>{managedSelected.status === "draft" && <button type="button" className="is-send" disabled={busy} onClick={() => requestPublish(managedSelected)}><Send size={14} />发布草稿</button>}</div>}
                </div>}
              </div>
            </article> : selectedId ? <div className="platform-message-welcome"><MailOpen size={42} /><h2>{directFetch === "loading" ? "正在读取这条消息" : directFetch === "error" ? "暂时读不到这条消息" : "这条消息暂不可见"}</h2><p>{directFetch === "loading" ? "正在按链接补拉正文，请稍候。" : directFetch === "error" ? "网络或权限导致读取失败，可重试；若仍失败再返回列表。" : "消息可能已结束、被归档、无权限或不在当前筛选结果中。"}</p>{directFetch === "error" && <button type="button" className="platform-message-destination" onClick={() => { setDirectFetch("loading"); platformMessages.get(selectedId).then(item => { if (item) { setDirectMessage(item); setDirectFetch("idle"); } else { setDirectMessage(null); setDirectFetch("missing"); } }).catch(() => setDirectFetch("error")); }}>重新读取<ChevronRight size={16} /></button>}<button type="button" className="platform-message-destination" onClick={() => { resetFilters(); setSelectedId(null); setDirectMessage(null); setDirectFetch("idle"); }}>返回消息列表<ChevronRight size={16} /></button></div> : <div className="platform-message-welcome">
              <MailOpen size={32} strokeWidth={1.25} aria-hidden="true" />
              <h2>{empty ? pane === "sent" ? "还没有发布记录" : "收件箱没有新消息" : "选择一条消息"}</h2>
              <p>{empty ? pane === "sent" ? "保存的草稿和已发布消息会保留在这里。" : "工作室发布模型动态与公告后，会显示在这里。" : "从左侧选择消息，阅读正文与有效时间。"}</p>
              {owner && empty && <button type="button" className="platform-message-write" onClick={() => navigate(() => edit())}><Plus size={16} />写第一条消息</button>}
              <div className="platform-message-welcome-topics">{(["model_update", "discount", "notice"] as MessageKind[]).map(kind => { const Icon = kindIcons[kind]; return <button type="button" key={kind} onClick={() => { setFilter(kind); setSelectedId(null); }}><Icon size={16} /><span>{kind === "model_update" ? "模型动态" : kind === "discount" ? "优惠活动" : "工作室公告"}</span></button>; })}</div>
            </div>}
          </div>
        </div>
      </div>
      <AlertDialog open={owner && Boolean(pending)} onOpenChange={value => { if (!value) setPending(null); }}><AlertDialogContent><AlertDialogHeader><FunctionHelp topic="messages" /><AlertDialogTitle>保留这次编辑？</AlertDialogTitle><AlertDialogDescription>还有尚未保存的内容。继续编辑可保留当前内容；离开会丢弃未保存的修改。</AlertDialogDescription></AlertDialogHeader><AlertDialogFooter><AlertDialogCancel>继续编辑</AlertDialogCancel><AlertDialogAction onClick={() => { if (!isCurrent()) return; const action = pending; setPending(null); discardCompose(); setCompose(null); action?.(); }}>丢弃并离开</AlertDialogAction></AlertDialogFooter></AlertDialogContent></AlertDialog>
      <AlertDialog open={owner && Boolean(archiving)} onOpenChange={value => { if (!value) setArchiving(null); }}><AlertDialogContent><AlertDialogHeader><FunctionHelp topic="messages" /><AlertDialogTitle>归档这条消息？</AlertDialogTitle><AlertDialogDescription>「{archiving?.title}」将从成员收件箱移出。原文和发布记录会保留在发布管理的「已归档」中。</AlertDialogDescription></AlertDialogHeader><AlertDialogFooter><AlertDialogCancel>保留消息</AlertDialogCancel><AlertDialogAction onClick={() => { const value = archiving; setArchiving(null); if (value) void archive(value); }}>确认归档</AlertDialogAction></AlertDialogFooter></AlertDialogContent></AlertDialog>
      <AlertDialog open={owner && Boolean(publishing)} onOpenChange={value => { if (!value) setPublishing(null); }}><AlertDialogContent><AlertDialogHeader><FunctionHelp topic="messages" /><AlertDialogTitle>{publicationScheduled ? "安排定时发布？" : "发布这条消息？"}</AlertDialogTitle><AlertDialogDescription>「{publishing ? "draft" in publishing ? publishing.draft.title : publishing.title : ""}」将发送给当前工作室的成员。{publicationScheduled ? `计划于 ${toMessageInputValue(publicationStart).replace("T", " ")} 发布（本地时间）。` : "发布后即可在收件箱查看。"}</AlertDialogDescription></AlertDialogHeader><AlertDialogFooter><AlertDialogCancel>再检查一下</AlertDialogCancel><AlertDialogAction onClick={() => { const value = publishing; setPublishing(null); if (value) { if ("draft" in value) void save(true); else void issue(value); } }}>确认发布</AlertDialogAction></AlertDialogFooter></AlertDialogContent></AlertDialog>
    </section>
  );
}
