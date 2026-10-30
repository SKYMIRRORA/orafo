"use client";

import type { TeamRecipeSelection } from '@/lib/orafo/team-recipe-selection';
import { useEffect, useMemo, useRef, useState } from 'react';
import { useHelpPreservedOperation } from '@/components/function-help';
import { DramaProductionClient, type DramaScope } from '@/lib/orafo/drama-production';
import { readProjectContextPolicy, type ProjectContextPolicyReader, type ProjectContextTaskType } from '@/lib/orafo/drama-context-task';
import { DramaProjectKnowledgeClient, ProjectKnowledgeError, projectKnowledgeAccessDenied, projectKnowledgeDigest, projectKnowledgeFrameKey, projectKnowledgeGoalKey, sameKnowledgeReference, type ProjectKnowledgeOperation, type ProjectKnowledgePreview, type ProjectKnowledgePreviewMetadata, type ProjectKnowledgeReference, type ProjectKnowledgeSelection, type ProjectKnowledgeSource, type ProjectKnowledgeSourcePage, type ProjectKnowledgeUsage } from '@/lib/orafo/drama-project-knowledge';
import { knowledgeSourcesContinueAvailable, mergeKnowledgeSourcePages } from "@/lib/orafo/knowledge-source-pages";
import { formatKnowledgeTime, safeKnowledgeSourceUrl } from '@/lib/orafo/knowledge';
import './drama-project-knowledge.css';

export type ConfirmedProjectKnowledge = { key: string; selection: ProjectKnowledgeSelection };
const message = (error: unknown) => error instanceof Error ? error.message : '原知识参考暂时无法核对，请查询原 ID。';

export function ProjectKnowledgeSourceView({ source }: { source: ProjectKnowledgeSource }) {
  const { document, reference } = source;
  return <section className="drama-knowledge-source"><h4>{document.title}</h4><p className="drama-note">条目修订 {reference.revision} · 许可修订 {reference.permissionRevision} · 有效至 {formatKnowledgeTime(document.expiresAt)}</p><p>{document.summary}</p><dl><dt>剧情机制</dt><dd>{document.mechanism}</dd><dt>适用人物</dt><dd>{document.characters.join('、') || '未说明'}</dd><dt>用法</dt><dd><ul>{document.uses.map((value, index) => <li key={index}>{value}</li>)}</ul></dd><dt>避坑</dt><dd><ul>{document.pitfalls.map((value, index) => <li key={index}>{value}</li>)}</ul></dd><dt>模型输入许可依据</dt><dd>{document.modelInputPermission?.basis}</dd><dt>许可有效至</dt><dd>{formatKnowledgeTime(document.modelInputPermission?.validUntil ?? undefined)}</dd></dl><ul>{document.sources.map((entry, index) => { const url = safeKnowledgeSourceUrl(entry.url); return <li key={index}>{url ? <a href={url} target="_blank" rel="noopener noreferrer">{entry.title || '原始出处'}</a> : '来源链接不可用'}<small>发布 {formatKnowledgeTime(entry.publishedAt)} · 核验 {formatKnowledgeTime(entry.checkedAt)}</small></li>; })}</ul><details><summary>固定来源身份</summary><p>{reference.knowledgeId} · {reference.documentDigest}</p><p>许可摘要 {reference.permissionDigest}</p></details><details><summary>原知识卡完整记录</summary><pre className="drama-knowledge-raw">{JSON.stringify(document, null, 2)}</pre></details></section>;
}

export function ProjectKnowledgeBatch({ preview }: { preview: ProjectKnowledgePreview }) {
  return <section className="drama-knowledge-batch" aria-label="本次完整知识参考组"><p className="drama-note">原预览 {preview.selection.pin.id} · {preview.selection.pin.digest}。固定 {preview.selection.entries.length} 条，不以当前列表替换。</p>{preview.usable ? preview.sources.map(source => <ProjectKnowledgeSourceView key={source.reference.knowledgeId} source={source} />) : <p role="status">原组不可用于新任务：{preview.blockingCodes.join('；') || '来源或模型输入许可已失效'}。正文不可用，仅保留固定引用；没有改用新版本。</p>}<p className="drama-note">本次限额 {preview.caps.maxEntries} 条、{preview.caps.maxCharacters.toLocaleString()} 字符。只引用已整理知识卡；链接不表示网页已被读取。</p></section>;
}

export function ProjectKnowledgeUsageView({ usage }: { usage: ProjectKnowledgeUsage }) {
  return <section className="drama-knowledge-usage" aria-label="原任务实际知识输入"><h4>知识输入记录 · 第 {usage.generation} 代</h4><p className="drama-note">原 Run {usage.runId}。选择与准备不等于实际发送，发送也不证明模型理解或网页读取。</p>{usage.knowledgePayloadDeleted ? <p role="status">原知识派生正文已清除，仅显示原引用与实际派发元信息。</p> : usage.knowledgeInvalidated && <p role="status">原知识参考已失效，不能继续派发或采用；历史记录保留。</p>}<details><summary>固定知识引用 · {usage.knowledgeSelections.length} 组</summary>{usage.knowledgeSelections.map(selection => <div key={selection.pin.id}><p>{selection.pin.id} · {selection.pin.digest}{selection.inherited ? ' · 候选来源沿袭，不再次注入正文' : ' · 作者本次明确确认'}</p><ul>{selection.entries.map(entry => <li key={entry.knowledgeId}>{entry.knowledgeId} v{entry.revision} · 许可 v{entry.permissionRevision}<br />{entry.documentDigest}<br />{entry.permissionDigest}</li>)}</ul></div>)}</details>{usage.usages.length ? <ol>{usage.usages.map((entry, index) => <li key={`${entry.operationId}:${index}`}>第 {entry.step} 步 · {entry.attemptStatus} · {entry.usageCertainty === 'not_dispatched' ? '未派发，不称已发送' : entry.usageCertainty}<small>原操作 {entry.operationId}<br />知识 {entry.knowledgeIds.join('、') || '无'}</small>{entry.selections.some(selection => selection.inherited) && <small>包含继承来源，仅作谱系追踪。</small>}</li>)}</ol> : <p className="drama-note">尚无实际 attempt 记录，不能从准备推定已使用知识。</p>}</section>;
}

export function DramaProjectKnowledgeUsage({ scope, planId, taskId, generation, runId }: { scope: DramaScope; planId: string; taskId: string; generation: number; runId: string }) {
  const client = useMemo(() => new DramaProjectKnowledgeClient(scope), [scope.workspaceId, scope.userId, scope.projectId, scope.branchId, scope.targetId]);
  const [usage, setUsage] = useState<ProjectKnowledgeUsage | null>(null), [busy, setBusy] = useState(false), [error, setError] = useState('');
  const [original, setOriginal] = useState<ProjectKnowledgePreview | null>(null);
  const alive = useRef(true), epoch = useRef(0), baseline = useRef('');
  useHelpPreservedOperation(() => { alive.current = false; epoch.current++; });
  useEffect(() => { alive.current = true; const key = projectKnowledgeFrameKey(scope, `${planId}:${taskId}:${generation}:${runId}`, '', ''); if (baseline.current === key) return; baseline.current = key; epoch.current++; setUsage(null); setOriginal(null); setError(''); setBusy(false); }, [client, planId, taskId, generation, runId]);
  async function read() { const token = ++epoch.current; setBusy(true); setError(''); setOriginal(null); try { const next = await client.usage(planId, taskId, generation, runId); if (alive.current && token === epoch.current) setUsage(next); } catch (error) { if (alive.current && token === epoch.current) { setUsage(null); setError(message(error)); } } finally { if (alive.current && token === epoch.current) setBusy(false); } }
  async function readOriginal(metadata: ProjectKnowledgePreviewMetadata) { const selection = usage?.knowledgeSelections.find(value => value.pin.id === metadata.pin.id && value.pin.digest === metadata.pin.digest); if (!selection) return; const token = ++epoch.current; setBusy(true); setError(''); setOriginal(null); try { const value = await client.originalPreview(metadata, selection); if (alive.current && token === epoch.current) setOriginal(value); } catch (error) { if (alive.current && token === epoch.current) { if (projectKnowledgeAccessDenied(error)) setUsage(null); setError(message(error)); } } finally { if (alive.current && token === epoch.current) setBusy(false); } }
  return <details className="drama-knowledge-trace"><summary>知识输入与原来源记录</summary><button type="button" disabled={busy} onClick={() => void read()}>查询本代实际知识输入</button>{error && <p role="alert">{error}</p>}{usage && <><ProjectKnowledgeUsageView usage={usage} />{usage.previews.map(metadata => <button type="button" key={metadata.pin.id} disabled={busy} onClick={() => void readOriginal(metadata)}>查看原知识组 {metadata.pin.id.slice(0, 8)}</button>)}</>}{original && <section aria-label="原知识组回看"><p className="drama-note">只回看原预览，不将其重新选入当前任务。</p><ProjectKnowledgeBatch preview={original} /></section>}</details>;
}

export function DramaProjectKnowledgePanel({ scope, taskType, goal, basisKey, disabled = false, onSelection, onAccessDenied, readPolicy, teamRecipeSelection }: { scope: DramaScope; taskType: ProjectContextTaskType; goal: string; basisKey: string; disabled?: boolean; onSelection: (value: ConfirmedProjectKnowledge | null) => void; onAccessDenied: () => void; readPolicy?: ProjectContextPolicyReader; teamRecipeSelection?:TeamRecipeSelection }) {
  const client = useMemo(() => new DramaProjectKnowledgeClient(scope,{teamRecipeSelection}), [scope.workspaceId, scope.userId, scope.projectId, scope.branchId, scope.targetId, JSON.stringify(teamRecipeSelection)]);
  const production = useMemo(() => new DramaProductionClient(scope), [scope.workspaceId, scope.userId, scope.projectId, scope.branchId, scope.targetId]);
  const [query, setQuery] = useState(''), [page, setPage] = useState<ProjectKnowledgeSourcePage | null>(null), [selected, setSelected] = useState<ProjectKnowledgeReference[]>([]);
  const [preview, setPreview] = useState<ProjectKnowledgePreview | null>(null), [previewKey, setPreviewKey] = useState(''), [confirmed, setConfirmed] = useState(false), [operations, setOperations] = useState<ProjectKnowledgeOperation[]>([]);
  const [busy, setBusy] = useState(false), [error, setError] = useState(''), [notice, setNotice] = useState('');
  const alive = useRef(true), epoch = useRef(0), activeClient = useRef(client), lock = useRef<DramaProjectKnowledgeClient | null>(null), baseline = useRef('');
  const callbacks = useRef({ onSelection, onAccessDenied }); callbacks.current = { onSelection, onAccessDenied };
  const key = projectKnowledgeFrameKey(scope, taskType, goal, basisKey), latestKey = useRef(key); latestKey.current = key;
  const pending = operations.some(operation => operation.state === 'pending');
  function revoke() { setConfirmed(false); callbacks.current.onSelection(null); }
  useHelpPreservedOperation(() => { alive.current = false; epoch.current++; });
  useEffect(() => { alive.current = true; if (activeClient.current !== client) { activeClient.current = client; epoch.current++; setPage(null); setSelected([]); setPreview(null); setPreviewKey(''); setQuery(''); setNotice(''); setError(''); revoke(); } try { setOperations(client.operations()); } catch (error) { setError(message(error)); } }, [client]);
  useEffect(() => { if (baseline.current === key) return; baseline.current = key; revoke(); setPreviewKey(''); }, [key]);
  function fail(error: unknown) { if (projectKnowledgeAccessDenied(error) || error instanceof ProjectKnowledgeError && error.code === 'scope') { setPage(null); setSelected([]); setPreview(null); revoke(); callbacks.current.onAccessDenied(); } setError(message(error)); }
  async function perform(action: () => Promise<void>) { if (lock.current === client) return; lock.current = client; const token = epoch.current; setBusy(true); setError(''); setNotice(''); try { await action(); } catch (error) { if (alive.current && activeClient.current === client && token === epoch.current) fail(error); } finally { if (alive.current && activeClient.current === client && token === epoch.current) { setBusy(false); try { setOperations(client.operations()); } catch (error) { fail(error); } } if (lock.current === client) lock.current = null; } }
  async function load() {
    const originalKey = key, policy = await readProjectContextPolicy(taskType, readPolicy, value => production.preparePolicy(value)); if (!alive.current || activeClient.current !== client || originalKey !== latestKey.current) return;
    if (policy.knowledgePolicy?.mode !== 'confirmed_workspace') throw new ProjectKnowledgeError('invalid', '当前生效岗位未启用工作室知识参考。开发者可配置入口；本次没有选择来源或派发模型。');
    const next = await client.sources(taskType, query); if (!alive.current || activeClient.current !== client || originalKey !== latestKey.current) return;
    if (selected.some(ref => next.sources.some(source => source.reference.knowledgeId === ref.knowledgeId && !sameKnowledgeReference(source.reference, ref)))) { revoke(); setPreviewKey(''); setNotice('已选来源有新修订，请移除旧引用并明确选择当前版本；没有自动替换。'); }
    setPage(next);
  }
  async function loadMore() {
    if (!knowledgeSourcesContinueAvailable(page) || !page?.nextCursor) throw new ProjectKnowledgeError('invalid', '当前没有可续读的知识来源页；请先读取或缩小查询。');
    const originalKey = key, cursor = page.nextCursor;
    const next = await client.sources(taskType, query, cursor); if (!alive.current || activeClient.current !== client || originalKey !== latestKey.current) return;
    if (selected.some(ref => next.sources.some(source => source.reference.knowledgeId === ref.knowledgeId && !sameKnowledgeReference(source.reference, ref)))) { revoke(); setPreviewKey(''); setNotice('已选来源有新修订，请移除旧引用并明确选择当前版本；没有自动替换。'); }
    setPage(prev => {
      const merged = mergeKnowledgeSourcePages(prev, next);
      return { ...next, sources: merged.sources, truncated: merged.truncated, hasMore: merged.hasMore, nextCursor: merged.nextCursor };
    });
  }
  function toggle(reference: ProjectKnowledgeReference) { revoke(); setPreviewKey(''); setSelected(old => old.some(ref => sameKnowledgeReference(ref, reference)) ? old.filter(ref => ref.knowledgeId !== reference.knowledgeId) : [...old.filter(ref => ref.knowledgeId !== reference.knowledgeId), reference]); }
  async function createPreview() { revoke(); const originalKey = key, value = await client.preview(taskType, goal, selected); if (!alive.current || activeClient.current !== client) return; setPreview(value); setPreviewKey(originalKey); if (originalKey !== latestKey.current) setNotice('任务、要求或原稿已经变化，旧预览只供回看，请按当前来源重新确认。'); }
  async function recover(operation: ProjectKnowledgeOperation) { const originalKey = key, matches = operation.taskType === taskType && operation.queryDigest === await projectKnowledgeDigest(goal.trim()); const value = await client.recover(operation); if (!alive.current || activeClient.current !== client) return; revoke(); setPreview(value); setPreviewKey(matches && originalKey === latestKey.current ? originalKey : ''); if (!matches) setNotice('当前要求或工作类型已变化，原知识预览仅供回看；没有替换原查询。'); }
  const usable = !!preview?.usable && previewKey === key && !preview.selection.inherited;
  return <details className="drama-project-knowledge"><summary>本次知识参考</summary><p className="drama-note">从本工作室已核验、未过期且明确允许模型输入的原知识卡中选择。最多三条；网页链接仅作出处，不能据此声称网页已读。</p>{error && <p role="alert">{error}</p>}{notice && <p role="status">{notice}</p>}
    <fieldset disabled={disabled || busy || pending}><label className="drama-knowledge-search">查找已许可知识<input aria-label="查找已许可知识" maxLength={200} value={query} onChange={event => setQuery(event.target.value)} /></label><button type="button" onClick={() => void perform(load)}>读取可用知识来源</button>
      {page && <><p className="drama-note">本次读取 {page.sources.length} 条，{page.hasMore ? '仍有后续页可续读（或缩小查询）；不是完整知识库' : page.truncated ? '仍有未覆盖结果，请缩小查询；不是完整知识库' : '当前查询结果已读完'}。本岗最多 {page.caps.maxEntries} 条、{page.caps.maxCharacters.toLocaleString()} 字符。</p>{knowledgeSourcesContinueAvailable(page) && <p><button type="button" disabled={busy || disabled || pending} onClick={() => void perform(loadMore)}>加载更多知识来源</button></p>}<ul className="drama-knowledge-options">{page.sources.map(source => { const checked = selected.some(ref => sameKnowledgeReference(ref, source.reference)); return <li key={source.reference.knowledgeId}><label><input type="checkbox" aria-label={`选择知识 ${source.document.title}`} checked={checked} disabled={!checked && !selected.some(ref => ref.knowledgeId === source.reference.knowledgeId) && selected.length >= page.caps.maxEntries} onChange={() => toggle(source.reference)} /><span><strong>{source.document.title}</strong><small>已核验 · 允许模型输入 · 原条目 v{source.reference.revision} / 许可 v{source.reference.permissionRevision}</small></span></label><details><summary>核对知识内容与出处</summary><ProjectKnowledgeSourceView source={source} /></details></li>; })}</ul>{!page.sources.length && <p>当前查询没有可用来源。可在原知识库核验内容并维护模型输入许可；这里不会替你导入或授权。</p>}</>}
      {selected.length > 0 && <section aria-label="已选固定知识引用"><h4>已选 {selected.length} 条</h4><ul>{selected.map(reference => <li key={reference.knowledgeId}>{reference.knowledgeId} v{reference.revision} · 许可 v{reference.permissionRevision}<button type="button" onClick={() => { revoke(); setPreviewKey(''); setSelected(old => old.filter(ref => ref.knowledgeId !== reference.knowledgeId)); }}>移除此知识引用</button></li>)}</ul></section>}
      <button type="button" disabled={!selected.length || !goal.trim()} onClick={() => void perform(createPreview)}>固定并预览本次知识组</button>
    </fieldset>
    {preview && <><ProjectKnowledgeBatch preview={preview} />{previewKey !== key && <p role="status">当前任务、要求或原稿已变化，原知识组只供回看，请重新预览确认。</p>}<label className="drama-knowledge-confirm"><input type="checkbox" aria-label="确认本次完整知识参考组" checked={confirmed} disabled={disabled || busy || !usable} onChange={event => { setConfirmed(event.target.checked); callbacks.current.onSelection(event.target.checked && usable ? { key: projectKnowledgeGoalKey(taskType, goal), selection: preview.selection } : null); }} />我已核对完整内容、出处和模型输入许可，确认这组固定知识用于本次任务。</label></>}
    <details open={pending}><summary>原知识预览记录 · {operations.length} 项</summary><ul>{operations.map(operation => <li key={operation.id}>{operation.taskType} · {operation.state === 'pending' ? '结果待核对' : operation.state === 'accepted' ? '已记录' : '已拒绝'}<br />{operation.id}<button type="button" disabled={busy} onClick={() => void perform(() => recover(operation))}>查询此原知识预览</button></li>)}</ul></details>
  </details>;
}
