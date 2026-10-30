"use client";

import type { TeamRecipeSelection } from '@/lib/orafo/team-recipe-selection';
import { useEffect, useMemo, useRef, useState } from "react";
import { useHelpPreservedOperation } from "@/components/function-help";
import { DramaProductionClient, type DramaScope } from "@/lib/orafo/drama-production";
import { readProjectContextPolicy, type ProjectContextPolicyReader, type ProjectContextTaskType } from '@/lib/orafo/drama-context-task';
import { DramaProjectMemoryClient, ProjectMemoryError, projectMemoryAccessDenied, projectMemoryDigest, projectMemoryFrameKey, projectMemoryGoalKey, type NewProjectMemory, type ProjectMemoryAction, type ProjectMemoryEntry, type ProjectMemoryOperation, type ProjectMemoryPolicy, type ProjectMemoryPreview, type ProjectMemoryRetrieval, type ProjectMemorySelection, type ProjectMemoryUsage } from "@/lib/orafo/drama-project-memory";
import "./drama-project-memory.css";
import { dramaSurfaceScopeNote } from "@/lib/orafo/drama-surface-honesty";

export type ConfirmedProjectMemory = { key: string; selection: ProjectMemorySelection };
const statusNames: Record<string, string> = { candidate: "待确认", confirmed: "已确认", disabled: "已停用", contested: "有争议", deleted: "已遗忘" };
const message = (error: unknown) => error instanceof Error ? error.message : "制作记忆暂时无法核对，请查询原操作。";
export function ProjectMemoryBatch({ preview }: { preview: ProjectMemoryPreview }) {
  const retrieval = preview.retrieval;
  return <section aria-label="本次完整记忆检索组" className="drama-memory-batch">
    <p className="drama-note">原检索 {retrieval.id} · {retrieval.digest.slice(0, 12)}。这是固定整组，不逐条删选后冒充原检索。</p>
    {retrieval.payloadDeleted ? <p role="status">这组记忆正文已被遗忘，仅保留原检索身份；不能再次准备或补回新内容。</p> : <>
      <h4>选入本组 · {retrieval.selected.length} 条</h4>
      {retrieval.selected.length ? <ol>{retrieval.selected.map(entry => <li key={entry.id}><strong>{entry.predicate}</strong><p>{entry.value}</p><small>来源：{entry.source} · {statusNames[entry.status] ?? entry.status} · 修订 {entry.revision}</small></li>)}</ol> : <p className="drama-note">没有选入条目；这不表示模型已经读取记忆。</p>}
      <details><summary>全部检索决定、排除与冲突 · {retrieval.decisions.length} 项</summary><ul>{retrieval.decisions.map((decision, index) => <li key={`${decision.memoryId}:${index}`}>{decision.memoryId} v{decision.revision} · {decision.decision} · {decision.code} · {decision.role}</li>)}</ul><p className="drama-note">过滤统计：{Object.entries(retrieval.filteredCounts ?? {}).map(([key, count]) => `${key} ${count}`).join("；") || "未报告"}</p></details>
    </>}
    {(!preview.usable || preview.blockingCodes.length > 0) && <p role="status">本组不可用于本批任务：{preview.blockingCodes.join("；") || "没有可用整组，或原检索已失效"}。不会静默过滤强制条目或来源固定项。</p>}
  </section>;
}

export function ProjectMemoryUsageView({ usage }: { usage: ProjectMemoryUsage }) {
  return <section className="drama-memory-usage" aria-label="原任务实际记忆读取">
    <h4>实际读取 · 第 {usage.generation} 代</h4><p className="drama-note">原 Run {usage.runId}。准备与选入不等于实际派发。</p>
    {usage.memoryPayloadDeleted ? <p role="status">原记忆正文已遗忘；仅显示历史身份与派发元信息，不能借最新条目继续。</p> : usage.memoryInvalidated && <p role="status">原记忆已失效，不能据此继续派发或采用；历史读取记录保留。</p>}
    <p className="drama-note">固定 {usage.memorySelections.length} 组 · {usage.memorySelections.reduce((count, value) => count + value.entries.length, 0)} 条引用</p>
    {usage.usages.length ? <ol>{usage.usages.map((value, index) => <li key={`${value.operationId}:${index}`}>第 {value.step} 步 · {value.attemptStatus} · {value.usageCertainty === "not_dispatched" ? "未派发，不能称已读取" : value.usageCertainty}<br /><small>原操作 {value.operationId} · 条目 {value.memoryIds.join("、") || "无"}</small></li>)}</ol> : <p className="drama-note">尚无实际 attempt 读取记录；不能从准备回执推定已使用。</p>}
    <details><summary>固定引用与原检索身份</summary>{usage.memorySelections.map(value => <div key={value.pin.id}><p>{value.pin.id} · {value.pin.digest}{value.inherited ? " · 候选来源沿袭，不再次注入记忆正文" : " · 作者整组确认"}</p><ul>{value.entries.map(entry => <li key={entry.memoryId}>{entry.memoryId} v{entry.revision} · {entry.valueSHA256}</li>)}</ul></div>)}</details>
  </section>;
}

export function DramaProjectMemoryUsage({ scope, planId, taskId, generation, runId }: { scope: DramaScope; planId: string; taskId: string; generation: number; runId: string }) {
  const client = useMemo(() => new DramaProjectMemoryClient(scope), [scope.workspaceId, scope.userId, scope.projectId, scope.branchId, scope.targetId]);
  const [usage, setUsage] = useState<ProjectMemoryUsage | null>(null), [error, setError] = useState(""), [busy, setBusy] = useState(false);
  const [original, setOriginal] = useState<ProjectMemoryRetrieval | null>(null);
  const epoch = useRef(0), alive = useRef(true);
  const usageBasis = useRef<string | null>(null);
  useHelpPreservedOperation(() => { alive.current = false; epoch.current++; });
  useEffect(() => { alive.current = true; const key = projectMemoryFrameKey(scope, `${planId}:${taskId}:${generation}:${runId}`, "", ""); if (usageBasis.current === key) return; usageBasis.current = key; epoch.current++; setUsage(null); setOriginal(null); setError(""); setBusy(false); }, [client, planId, taskId, generation, runId]);
  async function read() { const token = ++epoch.current; setBusy(true); setError(""); setOriginal(null); try { const next = await client.usage(planId, taskId, generation, runId); if (alive.current && token === epoch.current) setUsage(next); } catch (error) { if (alive.current && token === epoch.current) { setUsage(null); setError(message(error)); } } finally { if (alive.current && token === epoch.current) setBusy(false); } }
  async function readOriginal(pin: { id: string; digest: string }) { const token = ++epoch.current; setBusy(true); setError(""); setOriginal(null); try { const value = await client.originalRetrieval(pin); if (alive.current && token === epoch.current) setOriginal(value); } catch (error) { if (alive.current && token === epoch.current) { if (projectMemoryAccessDenied(error)) setUsage(null); setError(message(error)); } } finally { if (alive.current && token === epoch.current) setBusy(false); } }
  return <details className="drama-memory-trace"><summary>制作记忆读取记录</summary><button type="button" disabled={busy} onClick={() => void read()}>查询本代实际读取</button>{error && <p role="alert">{error}</p>}{usage && <><ProjectMemoryUsageView usage={usage} />{usage.memorySelections.map(value => <button type="button" key={value.pin.id} disabled={busy} onClick={() => void readOriginal(value.pin)}>读取原检索 {value.pin.id.slice(0, 8)}</button>)}</>}{original && <section aria-label="原检索正文"><p className="drama-note">仅回看原检索 {original.id}；不把历史内容重新选入新任务。</p>{original.payloadDeleted ? <p>原组正文已遗忘，只保留历史身份。</p> : <ol>{original.selected.map(entry => <li key={entry.id}><strong>{entry.predicate} · v{entry.revision}</strong><p style={{ whiteSpace: "pre-wrap", lineHeight: 1.85 }}>{entry.value}</p><small>来源：{entry.source}</small></li>)}</ol>}</section>}</details>;
}

/** New-entry drafts live in author-scoped component RAM; durable journals contain no private bodies. */
export function DramaProjectMemoryPanel({ scope, taskType, goal, basisKey = "", disabled = false, onSelection, onAccessDenied, onMemoryChanged, readPolicy, teamRecipeSelection }: { teamRecipeSelection?:TeamRecipeSelection; scope: DramaScope; taskType: ProjectContextTaskType; goal: string; basisKey?: string; disabled?: boolean; onSelection: (value: ConfirmedProjectMemory | null) => void; onAccessDenied: () => void; onMemoryChanged?: () => Promise<void>; readPolicy?: ProjectContextPolicyReader }) {
  const client = useMemo(() => new DramaProjectMemoryClient(scope), [scope.workspaceId, scope.userId, scope.projectId, scope.branchId, scope.targetId]);
  const production = useMemo(() => new DramaProductionClient(scope), [scope.workspaceId, scope.userId, scope.projectId, scope.branchId, scope.targetId]);
  const [items, setItems] = useState<ProjectMemoryEntry[]>([]), [cursor, setCursor] = useState(""), [hasMore, setHasMore] = useState(false);
  const [policy, setPolicy] = useState<ProjectMemoryPolicy | null>(null), [preview, setPreview] = useState<ProjectMemoryPreview | null>(null), [previewKey, setPreviewKey] = useState("");
  const [operations, setOperations] = useState<ProjectMemoryOperation[]>([]), [confirmed, setConfirmed] = useState(false), [busy, setBusy] = useState(false), [error, setError] = useState(""), [notice, setNotice] = useState("");
  const [draft, setDraft] = useState<NewProjectMemory>({ kind: "preference", predicate: "", value: "", source: "", status: "candidate" });
  const alive = useRef(true), epoch = useRef(0), lock = useRef<DramaProjectMemoryClient | null>(null), draftRevision = useRef(0), pendingDraft = useRef<{ commandId: string; revision: number } | null>(null);
  const activeClient = useRef(client), initializedClient = useRef<DramaProjectMemoryClient | null>(null), selectionBasis = useRef<string | null>(null);
  const callbacks = useRef({ onSelection, onAccessDenied, onMemoryChanged }); callbacks.current = { onSelection, onAccessDenied, onMemoryChanged };
  const key = projectMemoryFrameKey(scope, taskType, goal, basisKey), latestKey = useRef(key); latestKey.current = key;
  const pending = operations.some(value => value.state === "pending");
  function revoke() { setConfirmed(false); callbacks.current.onSelection(null); }
  useEffect(() => { if (selectionBasis.current === key) return; selectionBasis.current = key; revoke(); setPreviewKey(""); }, [key]);
  // Teardown ends local continuations, not the parent's retained user choice.
  // Real frame/scope changes clear that choice through the identity baselines;
  // Activity/StrictMode effect cleanup must not leave a checked group unbound.
  useHelpPreservedOperation(() => { alive.current = false; epoch.current++; });
  useEffect(() => {
    alive.current = true;
    if (activeClient.current !== client) { activeClient.current = client; epoch.current++; draftRevision.current++; pendingDraft.current = null; setCursor(""); setHasMore(false); setError(""); setNotice(""); setItems([]); setPolicy(null); setPreview(null); setOperations([]); setDraft({ kind: "preference", predicate: "", value: "", source: "", status: "candidate" }); revoke(); }
    if (initializedClient.current === client) { if (lock.current !== client) setBusy(false); return; }
    const token = ++epoch.current;
    queueMicrotask(() => { if (!alive.current || activeClient.current !== client || token !== epoch.current) return; void perform(async () => { await reload(false, token); if (alive.current && activeClient.current === client && token === epoch.current) initializedClient.current = client; }); });
  }, [client]);
  function fail(error: unknown) { if (!alive.current || activeClient.current !== client) return; if (projectMemoryAccessDenied(error)) { setItems([]); setPreview(null); setPolicy(null); setDraft({ kind: "preference", predicate: "", value: "", source: "", status: "candidate" }); revoke(); callbacks.current.onAccessDenied(); } setError(message(error)); }
  async function perform(action: () => Promise<void>) { if (lock.current === client) return; lock.current = client; setBusy(true); setError(""); setNotice(""); try { await action(); } catch (error) { if (activeClient.current === client) fail(error); } finally { if (alive.current && activeClient.current === client) { try { setOperations(client.operations()); } catch (error) { fail(error); } setBusy(false); } if (lock.current === client) lock.current = null; } }
  async function reload(more = false, token = epoch.current) { const next = await client.list(more ? cursor : ""); if (!alive.current || activeClient.current !== client || token !== epoch.current) return; setItems(old => more ? [...old, ...next.items.filter(entry => !old.some(value => value.id === entry.id))] : next.items); setCursor(next.nextCursor); setHasMore(next.hasMore); }
  function edit(value: Partial<NewProjectMemory>) { draftRevision.current++; setDraft(old => ({ ...old, ...value })); }
  function clearOriginalDraft(commandId: string) { if (pendingDraft.current?.commandId !== commandId) return; if (pendingDraft.current.revision === draftRevision.current) { draftRevision.current++; setDraft({ kind: "preference", predicate: "", value: "", source: "", status: "candidate" }); } pendingDraft.current = null; }
  async function mutate(action: ProjectMemoryAction, entry: NewProjectMemory | ProjectMemoryEntry) { revoke(); setPreview(null); const revision = draftRevision.current; try { const receipt = await client.command(action, entry); if (!alive.current || activeClient.current !== client) return; if (action === "create" && revision === draftRevision.current) { draftRevision.current++; setDraft({ kind: "preference", predicate: "", value: "", source: "", status: "candidate" }); } pendingDraft.current = null; await reload(); await callbacks.current.onMemoryChanged?.(); if (alive.current) setNotice(`原操作已保存：${receipt.commandId} · ${statusNames[receipt.status] ?? receipt.status}`); } catch (error) { if (action === "create") { const original = client.operations().at(-1); if (original?.state === "pending" && original.action === "create") pendingDraft.current = { commandId: original.id, revision }; } throw error; } }
  async function retrieve() { revoke(); setPreview(null); const originalKey = key, normalized = goal.trim(); const nextPolicy = await readProjectContextPolicy(taskType, readPolicy, value => production.preparePolicy(value)); if (!alive.current || activeClient.current !== client || originalKey !== latestKey.current) return; setPolicy(nextPolicy.memoryPolicy ?? { mode: "disabled" }); if (nextPolicy.memoryPolicy?.mode !== "confirmed_project") throw new ProjectMemoryError("invalid", "当前生效岗位没有启用项目制作记忆；可先管理条目，检索与新任务选入须由开发者明确配置。"); const result = await client.preview(taskType, normalized, teamRecipeSelection); if (!alive.current || activeClient.current !== client) return; setPreview(result); setPreviewKey(originalKey); if (originalKey !== latestKey.current) setNotice("要求或工作类型已变化，旧检索只供回看，请按当前要求重新检索。"); }
  async function recover(operation: ProjectMemoryOperation) { revoke(); const originalKey = key, originalTask = taskType, originalGoal = goal.trim(); const result = await client.recover(operation); if (!alive.current || activeClient.current !== client) return; if (result.receipt) { clearOriginalDraft(result.receipt.commandId); await reload(); await callbacks.current.onMemoryChanged?.(); if (alive.current) setNotice(`已恢复原操作 ${result.receipt.commandId}，没有重新提交。`); } if (result.preview) { setPreview(result.preview); const matches = operation.taskType === originalTask && operation.queryDigest === await projectMemoryDigest(originalGoal) && originalKey === latestKey.current; if (!alive.current || activeClient.current !== client) return; setPreviewKey(matches ? originalKey : ""); setNotice(matches ? "原检索已恢复，仍须重新明确确认整组。" : "原检索已恢复，当前任务或要求不同，只能回看；没有拿新要求替换原请求。"); } }
  const current = previewKey === key;
  return <details className="drama-project-memory"><summary>项目制作记忆 · 偏好与经验</summary>
    <p className="drama-note" role="note">{dramaSurfaceScopeNote()}</p>
    <p className="drama-note">条目共享于本工程的当前分支与文稿。这里只管理软性偏好和制作经验，不是岗位私库或完整项目知识；不会改写剧情事实。新建草稿只在当前页面暂存。</p>
    {error && <p role="alert" className="drama-memory-error">{error}</p>}{notice && <p role="status" className="drama-note">{notice}</p>}
    <fieldset disabled={busy || disabled} className="drama-memory-form"><legend>新增本稿记忆</legend><label>类型<select aria-label="制作记忆类型" value={draft.kind} onChange={event => edit({ kind: event.target.value as NewProjectMemory["kind"] })}><option value="preference">创作偏好</option><option value="lesson">制作经验</option></select></label><label>简述<input aria-label="制作记忆简述" maxLength={200} value={draft.predicate} onChange={event => edit({ predicate: event.target.value })} /></label><label>具体内容<textarea aria-label="制作记忆内容" rows={3} maxLength={4000} value={draft.value} onChange={event => edit({ value: event.target.value })} /></label><label>来源说明<input aria-label="制作记忆来源" maxLength={500} value={draft.source} onChange={event => edit({ source: event.target.value })} /></label><button type="button" disabled={pending || !draft.predicate.trim() || !draft.value.trim() || !draft.source.trim()} onClick={() => void perform(() => mutate("create", draft))}>保存为待确认记忆</button></fieldset>
    <div className="drama-memory-actions"><button type="button" disabled={busy || disabled} onClick={() => void perform(() => reload())}>刷新本稿记忆</button><span className="drama-note">已加载 {items.length} 条{hasMore ? "，还有下一页" : "，当前查询已读完"}</span></div>
    <ol className="drama-memory-list">{items.map(entry => <li key={entry.id}><header><strong>{entry.predicate}</strong><span>{statusNames[entry.status] ?? entry.status} · v{entry.revision}</span></header>{entry.status === "deleted" ? <p className="drama-note">正文已遗忘，仅保留身份 {entry.id}。</p> : <><p>{entry.value}</p><small>来源：{entry.source}</small><div className="drama-memory-actions">{entry.status !== "confirmed" && <button type="button" disabled={busy || disabled || pending} onClick={() => void perform(() => mutate("confirm", entry))}>确认此记忆</button>}{entry.status !== "disabled" && <button type="button" disabled={busy || disabled || pending} onClick={() => void perform(() => mutate("disable", entry))}>停用</button>}{entry.status !== "contested" && <button type="button" disabled={busy || disabled || pending} onClick={() => void perform(() => mutate("contested", entry))}>标记争议</button>}<button type="button" disabled={busy || disabled || pending} onClick={() => { if (window.confirm("遗忘将移除这条记忆及其派生私有正文，历史任务不能借新内容继续。已人工采用到原稿的正文仍保留。确认遗忘？")) void perform(() => mutate("forget", entry)); }}>遗忘正文</button></div></>}</li>)}</ol>
    {hasMore && <button type="button" disabled={busy || disabled} onClick={() => void perform(() => reload(true))}>读取下一页记忆</button>}
    <section className="drama-memory-retrieve"><h4>为本次要求检索整组</h4><p className="drama-note">检索不派发模型。强制条目或带来源固定项的整批不能沿本入口选入，不会悄悄删掉后继续。</p><button type="button" disabled={busy || disabled || pending || !goal.trim()} onClick={() => void perform(retrieve)}>检索本次制作记忆</button>{policy && <p className="drama-note">当前岗位：{policy.mode === "confirmed_project" ? `允许作者整组确认；最多 ${policy.maxEntries ?? "服务端默认"} 条、${policy.maxCharacters ?? "服务端默认"} 字` : "未启用项目制作记忆"}</p>}{preview && <><ProjectMemoryBatch preview={preview} />{!current && <p role="status">当前要求或工作类型已变化，旧组只供回看，请重新检索。</p>}<label className="drama-memory-confirm"><input type="checkbox" aria-label="确认本次整组制作记忆" checked={confirmed && current} disabled={busy || disabled || !current || !preview.usable || !preview.selection || preview.retrieval.payloadDeleted} onChange={event => { const checked = event.target.checked; setConfirmed(checked); callbacks.current.onSelection(checked && preview.selection ? { key: projectMemoryGoalKey(taskType, goal), selection: preview.selection } : null); }} />我已核对完整选入内容、排除与冲突，确认这组固定记忆用于当前任务和要求。</label></>}</section>
    {operations.length > 0 && <details><summary>原记忆操作与检索记录 · {operations.length} 项</summary><ol>{[...operations].reverse().map(operation => <li key={operation.id}><p>{operation.kind === "preview" ? "整组检索" : operation.action} · {operation.state === "pending" ? "结果待核对" : operation.state === "accepted" ? "已记录" : "原请求被拒绝"} · {operation.id}</p><button type="button" disabled={busy || disabled} onClick={() => void perform(() => recover(operation))}>查询此原操作</button></li>)}</ol></details>}
  </details>;
}
