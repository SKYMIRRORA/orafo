"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { TimelineCommandJournal, TIMELINE_HISTORY_LIMIT, timelineUndoCommand, type TimelineCommandOperation, type TimelineCommandScope } from "@/lib/orafo/timeline-command-journal";
import { timelineRedoUnavailableNotice } from "@/lib/orafo/film-timeline-feedback";
import type { PlannedCommand } from "@/lib/orafo/diff";

export function TimelineRecoveryContent({ rows, disabled, message, more, onRecover, onMore, onUndo }: { rows: TimelineCommandOperation[]; disabled: boolean; message: string; more: boolean; onRecover: (id: string) => void; onMore: () => void; onUndo?: (id: string) => void }) {
  const pending = rows.some(row => row.state === "pending");
  return <details className="film-edit-preview" aria-label="剪辑原操作与恢复" open={pending || undefined}><summary>剪辑原操作与恢复{pending ? " · 有修改待核对" : ""}</summary><p className="film-tool-note">本机最近 {TIMELINE_HISTORY_LIMIT} 条已核记录，待核对身份保留。只查询原命令，不重新发送，也不自动续发顺序批次。撤销是另一次明确修改，仍由原服务端核对当前版本。</p><p className="film-tool-note" role="note">{timelineRedoUnavailableNotice()}</p>{message && <p role="status">{message}</p>}{rows.map(op => <div key={op.id} data-timeline-command={op.id}><span>{op.request.type} · {op.undoneBy ? "原修改已撤销" : op.state === "pending" ? "待核对" : op.state === "accepted" ? "原修改已保存" : op.state === "not_sent" ? "本机已确认未派发" : "原修改未提交"}</span><code>{op.id}</code>{op.state !== "not_sent" && <button type="button" disabled={disabled} onClick={() => onRecover(op.id)}>查询原剪辑操作</button>}{onUndo && timelineUndoCommand(op) && <button type="button" disabled={disabled || pending} onClick={() => onUndo(op.id)}>撤销这次剪辑</button>}{op.undoneBy && <small>撤销原命令：{op.undoneBy}</small>}</div>)}{more && <button type="button" disabled={disabled} onClick={onMore}>更多本机剪辑记录</button>}{!rows.length && <p className="film-tool-note">本机没有此账号与工程的剪辑操作记录。</p>}</details>;
}

export function TimelineRecovery({ scope, busy, onRecovered, onPendingChange, onUndo }: { scope: TimelineCommandScope; busy: boolean; onRecovered?: () => Promise<unknown>; onPendingChange?: (count: number) => void; onUndo?: (command: PlannedCommand) => Promise<unknown> }) {
  const identity = Object.values(scope).join(":"), journal = useMemo(() => new TimelineCommandJournal(scope), [identity]); // eslint-disable-line react-hooks/exhaustive-deps
  const [rows, setRows] = useState<TimelineCommandOperation[]>([]), [cursor, setCursor] = useState<string>(), [more, setMore] = useState(false), [working, setWorking] = useState(false), [message, setMessage] = useState("");
  const live = useRef({ mounted: true, identity, route: typeof location === "undefined" ? "" : location.hash, epoch: 0 }), lock = useRef(false);
  const current = (epoch: number) => live.current.mounted && live.current.identity === identity && live.current.epoch === epoch && live.current.route === location.hash;
  const show = (append = false) => {
    const page = journal.page({ cursor: append ? cursor : undefined });
    setRows(old => append ? [...old, ...page.operations.filter(row => !old.some(existing => existing.id === row.id))] : page.operations); setCursor(page.nextCursor); setMore(page.hasMore); onPendingChange?.(page.pendingCount);
  };
  useEffect(() => {
    live.current = { mounted: true, identity, route: location.hash, epoch: live.current.epoch + 1 };
    const read = () => { try { show(); } catch (error) { setMessage(error instanceof Error ? error.message : "本机原剪辑记录暂不可读。"); onPendingChange?.(1); } };
    read(); window.addEventListener("storage", read); window.addEventListener("orafo:timeline-command", read);
    return () => { live.current.mounted = false; live.current.epoch += 1; window.removeEventListener("storage", read); window.removeEventListener("orafo:timeline-command", read); };
  }, [journal]); // eslint-disable-line react-hooks/exhaustive-deps
  async function recover(id: string) {
    if (busy || lock.current) return;
    const epoch = live.current.epoch; if (!current(epoch)) return; lock.current = true; setWorking(true); setMessage("");
    try { const op = await journal.recover(id, () => current(epoch)); if (!current(epoch)) return; show(); await onRecovered?.(); if (current(epoch)) setMessage(op.state === "accepted" ? onRecovered ? "已查询到原修改成功回执，并回读当前剪辑；未续发批次余项。" : "已查询到原修改成功回执；未续发批次余项。" : "原修改未提交，请核对当前剪辑后明确重新编辑。"); }
    catch (error) { if (current(epoch)) { try { show(); } catch { onPendingChange?.(1); } setMessage(error instanceof Error ? error.message : "原剪辑状态仍待核对，没有重新发送。"); } }
    finally { lock.current = false; if (current(epoch)) setWorking(false); }
  }
  async function undo(id: string) {
    if (!onUndo || busy || lock.current) return;
    const epoch = live.current.epoch; if (!current(epoch)) return; lock.current = true; setWorking(true); setMessage("");
    try { if (journal.entries().some(row => row.state === "pending")) throw new Error("原剪辑操作仍待核对，没有继续撤销。"); const op = await journal.recover(id, () => current(epoch)); if (!current(epoch)) return; const command = timelineUndoCommand(op); if (!command) throw new Error("原操作已撤销或无法按完整回执撤销，没有发送。"); await onUndo(command); if (!current(epoch)) return; const original = await journal.recover(id, () => current(epoch)); if (!original.undoneBy) throw new Error("原撤销结果仍待核对，没有再次发送。"); if (!current(epoch)) return; show(); await onRecovered?.(); if (current(epoch)) setMessage("已核对原撤销回执并回读剪辑；没有覆盖后来修改。"); }
    catch (error) { if (current(epoch)) { try { show(); } catch { onPendingChange?.(1); } setMessage(error instanceof Error ? error.message : "撤销仍待核对，请查询原剪辑操作。"); } }
    finally { lock.current = false; if (current(epoch)) setWorking(false); }
  }
  return <TimelineRecoveryContent rows={rows} disabled={busy || working} message={message} more={more} onRecover={id => { void recover(id); }} onUndo={onUndo ? id => { void undo(id); } : undefined} onMore={() => { try { show(true); } catch (error) { setMessage(error instanceof Error ? error.message : "本机历史暂不可读。"); } }} />;
}
