import { useEffect, useLayoutEffect, useRef, useState } from 'react';
import { useEditorDraft } from '@/lib/orafo/use-editor-draft';
import { EditorDraftStatus } from './editor-draft-status';
import { useSession } from './auth-gate';
import { api } from '@/lib/orafo/http';
import { invalidateModelCatalog } from '@/lib/orafo/model-catalog';
import { editableModel, modelManagementError, modelSaveKey, modelSaveRejectedBeforeWrite, parsePendingModelSave, parseModelMetadataDraft, type ModelMetadata, type ModelMetadataSave, type ModelManagementView } from '@/lib/orafo/model-management';
import { getSessionScope } from '@/lib/orafo/session-scope';
import './model-management.css';

export default function ModelManagement() {
  const { session, refreshDeveloperAccess } = useSession();
  const scopeKey = `${session.workspace.id}:${session.user.id}`;
  const storageKey = modelSaveKey(session.workspace.id, session.user.id);
  const editingDraft = useEditorDraft([session.workspace.id, session.user.id, 'model-metadata-editor'], parseModelMetadataDraft);
  const [view, setView] = useState<ModelManagementView | null>(null);
  const [draft, setDraft] = useState<ModelMetadata | null>(null);
  const [query, setQuery] = useState('');
  const [message, setMessage] = useState('');
  const [pending, setPending] = useState<ModelMetadataSave | null>(() => { try { return parsePendingModelSave(localStorage.getItem(storageKey)); } catch { return null; } });
  const [busy, setBusy] = useState(false);
  const [loading, setLoading] = useState(true);
  useLayoutEffect(() => { if (draft) editingDraft.client.setValue(draft); }, [draft, editingDraft.client]);
  const openDraft = (next: ModelMetadata) => { if (editingDraft.client.getSnapshot().value && !editingDraft.client.checkpoint()) return; setDraft(next); };
  const locked = useRef(false);
  const alive = useRef(true);
  const epoch = useRef(0);
  useEffect(() => { alive.current = true; return () => { alive.current = false; epoch.current++; }; }, []);
  const current = (initial: ReturnType<typeof getSessionScope>) => alive.current && getSessionScope().generation === initial.generation && getSessionScope().phase === 'active' && getSessionScope().identity === scopeKey;
  async function reload() {
    const ticket = ++epoch.current;
    const initial = getSessionScope();
    setLoading(true);
    try {
      const next = await api.request<ModelManagementView>('GET', '/developer/models');
      if (ticket === epoch.current && current(initial)) setView(next);
    } catch (error) { if (ticket === epoch.current && current(initial)) setMessage(modelManagementError(error)); }
    finally { if (ticket === epoch.current && current(initial)) setLoading(false); }
  }
  useEffect(() => { void reload(); }, [scopeKey]);
  function remember(value: ModelMetadataSave | null) {
    if (value) localStorage.setItem(storageKey, JSON.stringify(value)); else localStorage.removeItem(storageKey);
    setPending(value);
  }
  async function perform(action: 'save' | 'recover' | 'retry', value?: ModelMetadata) {
    if (locked.current) return;
    locked.current = true; setBusy(true); setMessage('');
    const initial = getSessionScope();
    try {
      if (!await refreshDeveloperAccess() || !current(initial)) return;
      let request = pending;
      if (action === 'save' && value) {
        request = { commandId: crypto.randomUUID(), expectedRevision: value.revision, statusOnly: false, metadata: value };
        // Persist identity before the POST. Storage failure prevents submission.
        try { remember(request); }
        catch { setMessage('本浏览器未能保留原保存ID，本次没有提交。请先释放浏览器存储空间再试。'); return; }
      }
      if (!request) return;
      const saved = action === 'recover'
        ? await api.request<ModelMetadata>('GET', `/developer/models/commands/${encodeURIComponent(request.commandId)}`)
        : await api.request<ModelMetadata>('POST', '/developer/models', request);
      if (!current(initial)) return;
      if (saved.id !== request.metadata.id || saved.revision !== request.expectedRevision + 1) throw new Error('保存回执与原资料不一致，请保留原ID查询');
      remember(null); editingDraft.client.setValue(null); setDraft(null); invalidateModelCatalog();
      setMessage(`已保存「${saved.name}」第 ${saved.revision} 版。`);
      await reload();
    } catch (error) {
      if (!current(initial)) return;
      if (modelSaveRejectedBeforeWrite(action, error)) { try { remember(null); } catch { /* Keep the original local journal if cleanup is unavailable. */ } }
      setMessage(modelManagementError(error));
    } finally { locked.current = false; if (alive.current) setBusy(false); }
  }
  const models = view?.desk.models.filter(row => !row.missing && `${row.name} ${row.summary} ${row.tags} ${row.vendor} ${row.upstream ?? ''}`.toLowerCase().includes(query.toLowerCase())) ?? [];
  return <section className="model-management" aria-label="模型管理">
    <header><div><h1>模型管理</h1><p>维护模型名称、说明、标签和启停。通道凭据与价目独立管理。</p></div><button type="button" onClick={() => void reload()} disabled={busy}>刷新资料</button></header>
    <p className="model-management-boundary">启用仅解除资料层的新发送限制，配置、价目和商业连通仍须分别就绪。停用会阻止新的发送。历史任务、已确认报价和未知结果继续保留原ID，查询与结算照常。</p>
    {message && <p role="status">{message}</p>}
    <EditorDraftStatus snapshot={editingDraft.snapshot} onRestore={id => { editingDraft.client.restore(id); setDraft(editingDraft.client.getSnapshot().value); }} />
    {!draft && editingDraft.snapshot.value && <aside className="model-management-pending"><p>有未提交的模型资料草稿，未改变服务端配置。</p><button type="button" disabled={busy || !!pending} onClick={() => setDraft(editingDraft.snapshot.value)}>继续编辑本机草稿</button><button type="button" disabled={busy || !!pending} onClick={() => editingDraft.client.setValue(null)}>舍弃这份本机草稿</button></aside>}
    {pending && <aside className="model-management-pending"><strong>有一笔保存结果待核对</strong><p>原保存ID：<code>{pending.commandId}</code></p><button type="button" disabled={busy} onClick={() => void perform('recover')}>查询原保存结果</button><button type="button" disabled={busy} onClick={() => void perform('retry')}>使用原ID重新提交</button></aside>}
    {draft ? <form onSubmit={event => { event.preventDefault(); void perform('save', draft); }}>
      <h2>{draft.revision === 0 ? '登记或修改资料' : `修改资料 · 第 ${draft.revision} 版`}</h2>
      <p className="model-management-identity">{draft.id}{draft.upstream && ` · ${draft.endpoint} · ${draft.upstream}`}</p>
      <label>显示名称<input value={draft.name} required maxLength={120} disabled={busy || !!pending} onChange={event => setDraft({ ...draft, name: event.target.value })}/></label>
      <label>说明<textarea value={draft.summary} maxLength={2000} rows={4} disabled={busy || !!pending} onChange={event => setDraft({ ...draft, summary: event.target.value })}/></label>
      <label>标签<input value={draft.tags} maxLength={300} disabled={busy || !!pending} onChange={event => setDraft({ ...draft, tags: event.target.value })}/></label>
      <label className="model-management-toggle"><input type="checkbox" checked={draft.status === 1} disabled={busy || !!pending} onChange={event => setDraft({ ...draft, status: event.target.checked ? 1 : 0 })}/>允许新的请求使用此模型</label>
      <div className="model-management-actions"><button type="submit" disabled={busy || !!pending}>{busy ? '正在保存…' : '保存资料'}</button><button type="button" disabled={busy} onClick={() => setDraft(null)}>返回列表</button></div>
    </form> : <>
      <label className="model-management-search">搜索模型<input type="search" value={query} onChange={event => setQuery(event.target.value)} placeholder="名称、供应商或标签"/></label>
      {view && !models.length && <div role="status"><p>{query.trim() ? '没有匹配的模型资料' : '当前还没有已登记的模型资料'}</p>{query && <button type="button" onClick={() => setQuery('')}>清除搜索，查看全部</button>}</div>}
      {!view ? <p role="status">{loading ? '正在读取模型资料…' : '可以刷新后重新读取模型资料。'}</p> : <ul className="model-management-list">{models.map(row => <li key={row.id}><div><h2>{row.name}<span>{row.status === 0 ? '已停用' : row.ready ? '已接入' : '已记录'}</span></h2><p>{row.summary || '暂无说明'}</p><small>{row.vendor} · {row.modality} · {row.syncOfficial ? '内置资料' : `已保存 ${row.revision ?? 0} 版`}{row.tags && ` · ${row.tags}`}</small></div><button type="button" disabled={busy || !!pending} onClick={() => openDraft(editableModel(row))}>编辑</button></li>)}</ul>}
      {!!view?.missingMetadata.length && <section className="model-management-missing"><h2>通道上还没有资料</h2><p>补资料后仍按原适配器使用。语音输入与转写独立管理，连通和单价分别核对。</p><ul>{view.missingMetadata.map(row => <li key={row.id}><div><strong>{row.upstream}</strong><small>{row.endpoint}</small></div><button type="button" disabled={busy || !!pending} onClick={() => openDraft(row)}>补充资料</button></li>)}</ul></section>}
    </>}
  </section>;
}
