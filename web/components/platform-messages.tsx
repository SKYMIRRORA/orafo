"use client";

import { useCallback, useEffect, useState } from "react";
import { Mail } from "lucide-react";
import { MarkdownContent } from "./markdown-content";
import {
  MESSAGE_ACTIONS,
  MESSAGE_KINDS,
  MESSAGES_CHANGED,
  filterInbox,
  formatMessageWhen,
  fromMessageInputValue,
  messageActionLabel,
  messageError,
  messageKindLabel,
  messagePhase,
  notifyMessagesChanged,
  platformMessages,
  toMessageInputValue,
  validateMessageDraft,
  type InboxMessage,
  type ManagedMessage,
  type MessageAction,
  type MessageDraft,
  type MessageFilter,
  type MessageKind,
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

function shownWhen(item: InboxMessage | ManagedMessage) {
  if ("updatedAt" in item && !item.publishedAt) return item.updatedAt;
  return item.publishedAt;
}

function blankDraft(): MessageDraft {
  return { kind: "notice", title: "", summary: "", body: "", modelId: "", action: "none", pinned: false, startsAt: "", endsAt: "", publish: false };
}

function draftFrom(item: ManagedMessage): MessageDraft {
  return {
    kind: item.kind,
    title: item.title,
    summary: item.summary,
    body: item.body,
    modelId: item.modelId,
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

export default function PlatformMessages({ owner, onOpen }: { owner: boolean; onOpen: (action: MessageAction) => void }) {
  const [pane, setPane] = useState<"inbox" | "sent">("inbox");
  const [filter, setFilter] = useState<MessageFilter>("unread");
  const [items, setItems] = useState<InboxMessage[]>([]);
  const [managed, setManaged] = useState<ManagedMessage[]>([]);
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
  const selected = pane === "inbox" ? items.find(item => item.id === selectedId) : managed.find(item => item.id === selectedId);
  const open = Boolean(compose || selected);

  useEffect(() => {
    if (pane !== "inbox" || !selected || selected.read) return;
    let cancelled = false;
    platformMessages.read([selected.id]).then(() => {
      if (cancelled) return;
      setItems(current => current.map(item => item.id === selected.id ? { ...item, read: true } : item));
      notifyMessagesChanged();
    }).catch(error => { if (!cancelled) setNotice(messageError(error)); });
    return () => { cancelled = true; };
  }, [pane, selected]);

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
      setPane(publish || issued.status === "published" ? "inbox" : "sent");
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
        {owner && <button type="button" className="platform-message-write" onClick={() => { setCompose({ revision: 0, draft: blankDraft() }); setSelectedId(null); setNotice(""); }}>写一条</button>}
      </header>
      {owner && (
        <div className="platform-message-switch" role="tablist" aria-label="消息范围">
          <button type="button" aria-selected={pane === "inbox"} onClick={() => { setPane("inbox"); setCompose(null); }}>收件</button>
          <button type="button" aria-selected={pane === "sent"} onClick={() => { setPane("sent"); setFilter("all"); setCompose(null); }}>发出的</button>
        </div>
      )}
      <div className="platform-message-filters" aria-label="筛选消息">
        {filters.map(item => <button type="button" key={item.id} aria-pressed={filter === item.id} onClick={() => setFilter(item.id)}>{item.label}</button>)}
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
              <h2>{pane === "sent" ? "还没有写过消息" : "还没有给你的消息"}</h2>
              <p>{owner ? "上新、下架、折扣和活动从这里写给工作室里的人。" : "上新、下架、折扣和活动会出现在这里。"}</p>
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
            <form className="platform-message-form" onSubmit={event => { event.preventDefault(); void save(true); }}>
              <button type="button" className="platform-message-back" onClick={() => setCompose(null)}>返回</button>
              <h2>{compose.id ? "修改这条" : "写一条消息"}</h2>
              <label>类型<select aria-label="消息类型" value={compose.draft.kind} disabled={compose.status === "published" || busy} onChange={event => setCompose({ ...compose, draft: { ...compose.draft, kind: event.target.value as MessageKind } })}>{MESSAGE_KINDS.map(kind => <option key={kind} value={kind}>{messageKindLabel[kind]}</option>)}</select></label>
              <label>标题<input aria-label="标题" maxLength={80} value={compose.draft.title} disabled={busy || compose.status === "archived"} onChange={event => setCompose({ ...compose, draft: { ...compose.draft, title: event.target.value } })} /></label>
              <label>摘要<input aria-label="摘要" maxLength={160} value={compose.draft.summary} disabled={busy || compose.status === "archived"} onChange={event => setCompose({ ...compose, draft: { ...compose.draft, summary: event.target.value } })} /></label>
              <label>正文<textarea aria-label="正文" aria-describedby="platform-message-markdown-hint" maxLength={4000} value={compose.draft.body} disabled={busy || compose.status === "archived"} onChange={event => setCompose({ ...compose, draft: { ...compose.draft, body: event.target.value } })} /><span id="platform-message-markdown-hint" className="platform-message-field-hint">支持 Markdown 标题、列表、表格和链接。</span></label>
              <label>模型编号<input aria-label="模型编号" value={compose.draft.modelId} placeholder="上新和下架要填，例如 image-01" disabled={busy || compose.status === "archived"} onChange={event => setCompose({ ...compose, draft: { ...compose.draft, modelId: event.target.value } })} /></label>
              <label>打开<select aria-label="打开位置" value={compose.draft.action} disabled={busy || compose.status === "archived"} onChange={event => setCompose({ ...compose, draft: { ...compose.draft, action: event.target.value as MessageAction } })}>{MESSAGE_ACTIONS.map(action => <option key={action} value={action}>{messageActionLabel[action]}</option>)}</select></label>
              <div className="platform-message-times">
                <label>开始<input aria-label="开始时间" type="datetime-local" value={compose.draft.startsAt} disabled={busy || compose.status === "archived"} onChange={event => setCompose({ ...compose, draft: { ...compose.draft, startsAt: event.target.value } })} /></label>
                <label>结束<input aria-label="结束时间" type="datetime-local" value={compose.draft.endsAt} disabled={busy || compose.status === "archived"} onChange={event => setCompose({ ...compose, draft: { ...compose.draft, endsAt: event.target.value } })} /></label>
              </div>
              <label className="platform-message-pin"><input type="checkbox" checked={compose.draft.pinned} disabled={busy || compose.status === "archived"} onChange={event => setCompose({ ...compose, draft: { ...compose.draft, pinned: event.target.checked } })} />置顶，同时最多三条</label>
              {compose.status !== "archived" && (
                <div className="platform-message-actions">
                  <button type="button" disabled={busy} onClick={() => void save(false)}>{compose.status === "published" ? "保存" : "存为草稿"}</button>
                  {compose.status !== "published" && <button type="submit" className="is-send" disabled={busy}>发出</button>}
                </div>
              )}
            </form>
          ) : selected ? (
            <article>
              <button type="button" className="platform-message-back" onClick={() => setSelectedId(null)}>返回</button>
              <p className="platform-message-kicker"><i data-kind={selected.kind}>{messageKindLabel[selected.kind]}</i>{selected.pinned && <span>置顶</span>}<time>{formatMessageWhen(shownWhen(selected))}</time></p>
              <h2>{selected.title}</h2>
              <p className="platform-message-summary">{selected.summary}</p>
              <MarkdownContent className="platform-message-body" text={selected.body} />
              {selected.modelId && <p className="platform-message-model">模型 {selected.modelId}</p>}
              {selected.endsAt && <p className="platform-message-model">到 {formatMessageWhen(selected.endsAt)}</p>}
              {selected.action !== "none" && <button type="button" className="platform-message-open" onClick={() => onOpen(selected.action)}>{messageActionLabel[selected.action]}</button>}
              {owner && pane === "sent" && "status" in selected && selected.status !== "archived" && (
                <div className="platform-message-actions">
                  <button type="button" disabled={busy} onClick={() => setCompose({ id: selected.id, revision: selected.revision, status: (selected as ManagedMessage).status, draft: draftFrom(selected as ManagedMessage) })}>修改</button>
                  <button type="button" disabled={busy} onClick={() => void archive(selected as ManagedMessage)}>归档</button>
                  {(selected as ManagedMessage).status === "draft" && <button type="button" className="is-send" disabled={busy} onClick={() => void issue(selected as ManagedMessage)}>发出</button>}
                </div>
              )}
              {owner && pane === "sent" && "readCount" in selected && <p className="platform-message-model">{(selected as ManagedMessage).readCount} 人已读</p>}
            </article>
          ) : (
            <div className="platform-message-empty is-reading"><p>选一条消息，在这里读完。</p></div>
          )}
        </div>
      </div>
    </section>
  );
}
