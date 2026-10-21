"use client";

import { useCallback, useEffect, useState, type ReactNode } from "react";
import { Mail } from "lucide-react";
import { MarkdownContent } from "./markdown-content";
import { fallbackCatalog } from "@/lib/orafo/model-catalog";
import {
  MESSAGE_ACTIONS,
  MESSAGE_KINDS,
  MESSAGES_CHANGED,
  attentionMessage,
  filterInbox,
  formatMessageWhen,
  fromMessageInputValue,
  messageActionLabel,
  messageBodyHint,
  messageEndInput,
  messageError,
  messageFields,
  messageKindLabel,
  messagePhase,
  notifyMessagesChanged,
  platformMessages,
  suggestMessageAction,
  toMessageInputValue,
  validateMessageDraft,
  type InboxMessage,
  type ManagedMessage,
  type MessageAction,
  type MessageDraft,
  type MessageFilter,
} from "@/lib/orafo/messages";
import "./platform-messages.css";

const filters: { id: MessageFilter; label: string }[] = [
  { id: "unread", label: "未读" },
  { id: "all", label: "全部" },
  { id: "model_update", label: "上新" },
  { id: "model_retire", label: "下架" },
  { id: "discount", label: "折扣" },
  { id: "campaign", label: "活动" },
  { id: "notice", label: "公告" },
];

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

function MessageComposer({ compose, busy, onChange, onClose, onSave }: {
  compose: { id?: string; status?: ManagedMessage["status"]; draft: MessageDraft };
  busy: boolean;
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
      <button type="button" className="platform-message-back" onClick={onClose}>返回</button>
      <div className="platform-message-form-head">
        <h2>{compose.id ? "修改这条" : "写一条消息"}</h2>
        <button type="button" aria-pressed={preview} onClick={() => setPreview(value => !value)}>{preview ? "返回编辑" : "预览"}</button>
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
          <label>标题<input aria-label="标题" maxLength={80} value={draft.title} disabled={locked} onChange={event => setDraft({ title: event.target.value })} /></label>
          <label>摘要<input aria-label="摘要" maxLength={160} value={draft.summary} disabled={locked} onChange={event => setDraft({ summary: event.target.value })} /></label>
          <label>正文<textarea aria-label="正文" aria-describedby="platform-message-markdown-hint" maxLength={4000} placeholder={messageBodyHint[draft.kind]} value={draft.body} disabled={locked} onChange={event => setDraft({ body: event.target.value })} /><span id="platform-message-markdown-hint" className="platform-message-field-hint">支持 Markdown 标题、列表、表格和链接。{messageBodyHint[draft.kind]}</span></label>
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
            <summary>发送方式</summary>
            <label>打开<select aria-label="打开位置" value={draft.action} disabled={locked} onChange={event => setDraft({ action: event.target.value as MessageAction })}>{MESSAGE_ACTIONS.map(action => <option key={action} value={action}>{messageActionLabel[action]}</option>)}</select></label>
            <label className="platform-message-pin"><input type="checkbox" checked={later} disabled={locked} onChange={event => { setLater(event.target.checked); if (!event.target.checked) setDraft({ startsAt: "" }); }} />稍后发出</label>
            {later && <label>开始<input aria-label="开始时间" type="datetime-local" value={draft.startsAt} disabled={locked} onChange={event => setDraft({ startsAt: event.target.value })} /></label>}
            <label className="platform-message-pin"><input type="checkbox" checked={draft.pinned} disabled={locked} onChange={event => setDraft({ pinned: event.target.checked })} />置顶，同时最多三条</label>
          </details>
        </>
      )}
      {compose.status !== "archived" && (
        <div className="platform-message-actions">
          <button type="button" disabled={busy} onClick={() => onSave(false)}>{compose.status === "published" ? "保存" : "存为草稿"}</button>
          {compose.status !== "published" && <button type="submit" className="is-send" disabled={busy}>发出</button>}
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

export default function PlatformMessages({ owner, onOpen, assistantTrigger }: { owner: boolean; onOpen: (action: MessageAction) => void; assistantTrigger?: ReactNode }) {
  const [pane, setPane] = useState<"inbox" | "sent">("inbox");
  const [filter, setFilter] = useState<MessageFilter>("all");
  const [items, setItems] = useState<InboxMessage[]>([]);
  const [managed, setManaged] = useState<ManagedMessage[]>([]);
  const [readers, setReaders] = useState(0);
  const [truncated, setTruncated] = useState(false);
  const [state, setState] = useState<"loading" | "ready" | "error">("loading");
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [compose, setCompose] = useState<{ id?: string; revision: number; status?: ManagedMessage["status"]; draft: MessageDraft } | null>(null);
  const [notice, setNotice] = useState("");
  const [busy, setBusy] = useState(false);

  const load = useCallback(async () => {
    try {
      const inbox = await platformMessages.inbox();
      setItems(inbox.items);
      setTruncated(inbox.truncated);
      if (owner) {
        const sent = await platformMessages.manage();
        setManaged(sent.items);
        setReaders(sent.readers);
        if (pane === "sent") setTruncated(sent.truncated);
      }
      setState("ready");
    } catch (error) {
      setState("error");
      setNotice(messageError(error));
    }
  }, [owner, pane]);

  useEffect(() => { void load(); }, [load]);

  const visible = pane === "inbox" ? filterInbox(items, filter) : managed.filter(item => filter === "all" || (filter === "unread" ? item.status === "published" && item.readCount === 0 && messagePhase(item) === "发出中" : item.kind === filter));
  const selected = pane === "inbox" ? items.find(item => item.id === selectedId) ?? managed.find(item => item.id === selectedId) : managed.find(item => item.id === selectedId);
  const managedSelected = managed.find(item => item.id === selected?.id);
  const open = Boolean(compose || selected);
  const unreadCount = items.filter(item => !item.read).length;

  useEffect(() => {
    if (compose || selectedId || state !== "ready") return;
    if (window.matchMedia("(max-width: 800px)").matches) return;
    if (visible[0]) setSelectedId(visible[0].id);
  }, [compose, selectedId, state, visible]);

  useEffect(() => {
    const focus = () => {
      const hash = location.hash.replace(/^#/, "");
      if (hash.startsWith("messages/")) setSelectedId(hash.slice("messages/".length));
    };
    focus();
    window.addEventListener("hashchange", focus);
    return () => window.removeEventListener("hashchange", focus);
  }, []);

  async function save(publish: boolean) {
    if (!compose || busy) return;
    const draft = timed({ ...compose.draft, publish });
    const problem = validateMessageDraft(draft);
    if (problem) { setNotice(problem); return; }
    setBusy(true);
    setNotice("");
    try {
      const saved = compose.id ? await platformMessages.update(compose.id, compose.revision, draft) : await platformMessages.create(draft);
      if (!saved) throw new Error("消息没有保存，可以再试一次");
      const issued = publish && saved.status === "draft" ? await platformMessages.publish(saved.id, saved.revision) : saved;
      if (!issued) throw new Error("消息没有发出，可以再试一次");
      setCompose(null);
      setSelectedId(issued.id);
      const startsLater = issued.startsAt ? Date.parse(issued.startsAt) > Date.now() : false;
      setPane(issued.status === "published" && !startsLater ? "inbox" : "sent");
      if (issued.status === "published" && !startsLater) setFilter("all");
      setNotice(issued.status === "published" ? "已发出" : "已存成草稿");
      notifyMessagesChanged();
      await load();
    } catch (error) {
      setNotice(messageError(error));
      await load();
    } finally {
      setBusy(false);
    }
  }

  async function issue(item: ManagedMessage) {
    if (busy) return;
    const problem = validateMessageDraft({ ...timed(draftFrom(item)), publish: true });
    if (problem) { setNotice(problem); return; }
    setBusy(true);
    try {
      const issued = await platformMessages.publish(item.id, item.revision);
      if (!issued) throw new Error("消息没有发出，可以再试一次");
      setNotice("已发出");
      setPane("inbox");
      setSelectedId(issued.id);
      notifyMessagesChanged();
      await load();
    } catch (error) {
      setNotice(messageError(error));
    } finally {
      setBusy(false);
    }
  }

  async function archive(item: ManagedMessage) {
    if (busy) return;
    setBusy(true);
    try {
      await platformMessages.archive(item.id, item.revision);
      setNotice("已归档");
      notifyMessagesChanged();
      await load();
    } catch (error) {
      setNotice(messageError(error));
    } finally {
      setBusy(false);
    }
  }

  async function acknowledge(id: string) {
    if (busy) return;
    setBusy(true);
    try {
      await platformMessages.read([id]);
      setItems(current => current.map(item => item.id === id ? { ...item, read: true } : item));
      notifyMessagesChanged();
    } catch (error) {
      setNotice(messageError(error));
    } finally {
      setBusy(false);
    }
  }

  async function markPageRead() {
    const ids = items.filter(item => !item.read).map(item => item.id);
    if (!ids.length || busy) return;
    setBusy(true);
    try {
      for (let index = 0; index < ids.length; index += 40) await platformMessages.read(ids.slice(index, index + 40));
      setItems(current => current.map(item => ids.includes(item.id) ? { ...item, read: true } : item));
      notifyMessagesChanged();
    } catch (error) {
      setNotice(messageError(error));
    } finally {
      setBusy(false);
    }
  }

  return (
    <section className="platform-messages">
      <header className="platform-message-heading">
        <div>
          <h1>消息</h1>
          <p>模型上新、下架、折扣和活动。</p>
        </div>
        {(owner || assistantTrigger) && <div className="platform-message-header-actions">
          {owner && <button type="button" className="platform-message-write" onClick={() => { setCompose({ revision: 0, draft: blankDraft() }); setSelectedId(null); setNotice(""); }}>写一条</button>}
          {assistantTrigger && <span className="xiaopai-inline-launcher">{assistantTrigger}</span>}
        </div>}
      </header>
      {owner && (
        <div className="platform-message-switch" role="tablist" aria-label="消息范围">
          <button type="button" aria-selected={pane === "inbox"} onClick={() => { setPane("inbox"); setCompose(null); }}>收件</button>
          <button type="button" aria-selected={pane === "sent"} onClick={() => { setPane("sent"); setFilter("all"); setCompose(null); }}>发出的</button>
        </div>
      )}
      <div className="platform-message-filters" aria-label="筛选消息">
        {filters.map(item => <button type="button" key={item.id} aria-pressed={filter === item.id} onClick={() => setFilter(item.id)}>{item.id === "unread" && unreadCount > 0 ? `未读 ${unreadCount}` : item.label}</button>)}
        {pane === "inbox" && items.some(item => !item.read) && <button type="button" className="platform-message-quiet" disabled={busy} onClick={() => void markPageRead()}>全部标为已读</button>}
      </div>
      {notice && <p className="platform-message-notice" role="status">{notice}</p>}
      <div className={`platform-message-layout${open ? " is-open" : ""}`}>
        <div className="platform-message-list">
          {state === "loading" && <p className="platform-message-empty">正在读取消息…</p>}
          {state === "error" && <p className="platform-message-empty">消息暂时读不出来。<button type="button" onClick={() => void load()}>重新读取</button></p>}
          {state === "ready" && visible.length === 0 && (
            <div className="platform-message-empty">
              <Mail size={22} />
              {filter === "unread" && (pane === "sent" ? managed.length : items.length) > 0 ? (
                <>
                  <h2>未读已经看完</h2>
                  <p>全部消息还在。</p>
                  <button type="button" onClick={() => setFilter("all")}>看全部</button>
                </>
              ) : (
                <>
                  <h2>{pane === "sent" ? "还没有写过消息" : "还没有给你的消息"}</h2>
                  <p>{owner ? "从上新、下架、折扣或活动写起。" : "上新、下架、折扣和活动会出现在这里。"}</p>
                </>
              )}
            </div>
          )}
          {visible.map(item => (
            <button type="button" key={item.id} className={`platform-message-row${item.id === selectedId ? " is-selected" : ""}${item.read ? "" : " is-unread"}`} aria-current={item.id === selectedId ? "true" : undefined} onClick={() => { setSelectedId(item.id); setCompose(null); }}>
              <span>
                {"pinned" in item && item.pinned && pane === "inbox" && <em>置顶</em>}
                {pane === "sent" && "status" in item && <em>{messagePhase(item as ManagedMessage)}</em>}
                <i data-kind={item.kind}>{messageKindLabel[item.kind]}</i>
              </span>
              <strong>{item.title}</strong>
              <small>{item.summary}</small>
              <time>{formatMessageWhen(shownWhen(item))}</time>
            </button>
          ))}
          {truncated && <p className="platform-message-note">还有更早的消息没有列在这里。</p>}
        </div>
        <div className="platform-message-reading">
          {compose ? (
            <MessageComposer compose={compose} busy={busy} onClose={() => setCompose(null)} onChange={draft => setCompose({ ...compose, draft })} onSave={publish => void save(publish)} />
          ) : selected ? (
            <article>
              <button type="button" className="platform-message-back" onClick={() => setSelectedId(null)}>返回</button>
              <p className="platform-message-kicker"><i data-kind={selected.kind}>{messageKindLabel[selected.kind]}</i>{selected.pinned && <span>置顶</span>}<time>{formatMessageWhen(shownWhen(selected))}</time></p>
              <h2>{selected.title}</h2>
              <p className="platform-message-summary">{selected.summary}</p>
              <MarkdownContent className="platform-message-body markdown-embedded" text={selected.body} />
              {selected.subject === "model" && selected.modelId && <p className="platform-message-model">关于 {catalogLabel(selected.modelId)}{selected.replacementModelId ? `，改用 ${catalogLabel(selected.replacementModelId)}` : ""}。这条消息不改菜单，也不改价目。</p>}
              {selected.subject === "membership" && <p className="platform-message-model">关于会员与积分。实际扣分仍按价目。</p>}
              {selected.endsAt && <p className="platform-message-model">到 {formatMessageWhen(selected.endsAt)}</p>}
              {managedSelected?.supersededBy && <p className="platform-message-model">已被后来的消息接上，收件箱里不再出现。</p>}
              {!selected.read && pane === "inbox" && <button type="button" className="platform-message-open" disabled={busy} onClick={() => void acknowledge(selected.id)}>知道了</button>}
              {selected.action !== "none" && <button type="button" className="platform-message-open" onClick={() => onOpen(selected.action)}>{messageActionLabel[selected.action]}</button>}
              {owner && managedSelected && managedSelected.status !== "archived" && (
                <div className="platform-message-actions">
                  <button type="button" disabled={busy} onClick={() => setCompose({ id: managedSelected.id, revision: managedSelected.revision, status: managedSelected.status, draft: draftFrom(managedSelected) })}>修改</button>
                  <button type="button" disabled={busy} onClick={() => void archive(managedSelected)}>归档</button>
                  {managedSelected.status === "draft" && <button type="button" className="is-send" disabled={busy} onClick={() => void issue(managedSelected)}>发出</button>}
                </div>
              )}
              {owner && managedSelected && <p className="platform-message-model">{managedSelected.readCount} / {readers} 人已读{managedSelected.status !== "published" || managedSelected.supersededBy ? ` · ${managedSelected.supersededBy ? "已接上" : messagePhase(managedSelected)}` : ""}</p>}
            </article>
          ) : (
            <div className="platform-message-empty is-reading"><p>选一条消息，在这里读完。</p></div>
          )}
        </div>
      </div>
    </section>
  );
}
