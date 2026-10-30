import { useEffect, useMemo, useRef, useState, type ReactNode } from 'react';
import { useSession } from './auth-gate';
import { api } from '@/lib/orafo/http';
import { invalidateModelCatalog, type ManagedModel } from '@/lib/orafo/model-catalog';
import {
  OPEN_FILTERS, STATE_LABEL, MODALITY_LABEL, MODALITY_ORDER, NAME_RULE,
  billingKind, billingLabel, billingFilterKey, channelKeyError, editableModel, emptyFilterMessage, modelDraftDiscardNotice, modelDraftIsDirty,
  linkableMissingNames, matchedLiveUpstreams,
  groupModelsByVendorModality, matchesModelFilters, modelDeskStats, modelManagementError, modelSaveKey,
  modelSaveRejectedBeforeWrite, modelState, modelStateExplanation, modelUpstreamAlias,
  parsePendingModelSave, splitModelTags,
  type ChannelKeySlot, type ChannelKeyUpdate, type ModelFilters, type ModelMetadata,
  type ModelMetadataSave, type ModelManagementView,
} from '@/lib/orafo/model-management';
import { getSessionScope } from '@/lib/orafo/session-scope';
import { navigateHash } from '@/lib/orafo/community-routing';
import { modelDeskHonestyLead } from '@/lib/orafo/billing-ledger-honesty';
import { ResourceTags } from './resource-tags';
import './model-management.css';
import DecisionWorkbench from './decision-workbench';

function modelPageId() {
  const match = location.hash.match(/^#developer\/models\/([^/]+)$/);
  if (!match) return null;
  try {
    const id = decodeURIComponent(match[1]).trim();
    return id || null;
  } catch {
    return null;
  }
}

const ENDPOINT_IO: Record<string, { input: string; output: string }> = {
  'image.generate': { input: '文字。这条端点不接收参考图。', output: '候选图片。' },
  'image.live': { input: '文字和参考图。', output: '候选图片。' },
  'image.multireference': { input: '文字和参考图。', output: '候选图片。' },
  'image.edit': { input: '要修改的画面。', output: '候选图片。' },
  'image.qwen-pro': { input: '文字，最多三张参考图。', output: '候选图片。' },
  'image.qwen': { input: '文字和参考图。', output: '候选图片。' },
  'image.local': { input: '这台电脑上的文字或图片，长边 1024。', output: '候选图片。' },
  'video.generate': { input: '镜头说明。要不要首帧写在这条模型的说明里。', output: '候选视频。' },
  'audio.seed': { input: '音频效果说明。', output: '候选人声、音效或音乐。' },
  'audio.minimax-hd': { input: '要读出的文字。', output: '候选语音。' },
  'audio.minimax-turbo': { input: '要读出的文字。', output: '候选语音。' },
  'audio.eleven': { input: '要读出的文字。', output: '候选语音。' },
  'audio.eleven-music': { input: '音乐说明。', output: '候选音乐。' },
  'audio.mureka': { input: '音乐说明。', output: '候选音乐。' },
  'decision.systemone': { input: '结构化 state + choice/noul/score 问题', output: '概率/置信度答案（不生成文本）' },
  'decision.choose': { input: '结构化 state + 可枚举选项', output: 'choice + probabilities' },
  'decision.score': { input: '结构化 state + 序数等级', output: 'score + confidence' },
  'audio.tts': { input: '一句台词。', output: '候选配音。' },
  'text.generate': { input: '对话或指令文本。', output: '模型回复文本。' },
  'audio.asr': { input: '音频文件。', output: '转写文本。' },
  'audio.dictate': { input: '音频流或文件。', output: '听写文本。' },
};

type FilterOption = { id: string; label: string; count: number };

function ToolbarSelect({
  label, value, options, onChange, mark,
}: {
  label: string;
  value: string;
  options: FilterOption[];
  onChange: (id: string) => void;
  mark?: (id: string) => ReactNode;
}) {
  const active = options.find(option => option.id === value);
  return (
    <label className="model-management-select">
      <span>{label}</span>
      <span className="model-management-select-face" aria-hidden="true">
        {value !== 'all' && mark?.(value)}
        <em>{active?.label ?? '全部'}</em>
        {active && value !== 'all' ? <small>{active.count}</small> : null}
        <svg viewBox="0 0 16 16"><path d="M4 6.5 8 10.5 12 6.5"/></svg>
      </span>
      <select value={value} aria-label={label} onChange={event => onChange(event.target.value)}>
        {options.map(option => (
          <option key={option.id} value={option.id}>
            {option.label}{option.id === 'all' ? '' : ` (${option.count})`}
          </option>
        ))}
      </select>
    </label>
  );
}

export default function ModelManagement() {
  const { session, refreshDeveloperAccess } = useSession();
  const scopeKey = `${session.workspace.id}:${session.user.id}`;
  const storageKey = modelSaveKey(session.workspace.id, session.user.id);
  const [view, setView] = useState<ModelManagementView | null>(null);
  const [draft, setDraft] = useState<ModelMetadata | null>(null);
  const [draftBaseline, setDraftBaseline] = useState<ModelMetadata | null>(null);
  const [discardNotice, setDiscardNotice] = useState('');
  const [openedId, setOpenedId] = useState<string | null>(() => modelPageId());
  const [query, setQuery] = useState('');
  const [filters, setFilters] = useState<ModelFilters>(OPEN_FILTERS);
  const [message, setMessage] = useState('');
  const [pending, setPending] = useState<ModelMetadataSave | null>(() => {
    try { return parsePendingModelSave(localStorage.getItem(storageKey)); } catch { return null; }
  });
  const [busy, setBusy] = useState(false);
  const [loading, setLoading] = useState(true);
  const [missingOpen, setMissingOpen] = useState(false);
  const [missingQuery, setMissingQuery] = useState('');
  const [keysOpen, setKeysOpen] = useState(false);
  const [keySlots, setKeySlots] = useState<ChannelKeySlot[] | null>(null);
  const [keysStatus, setKeysStatus] = useState<{ kind: 'error' | 'ok'; text: string } | null>(null);
  const [keyDrafts, setKeyDrafts] = useState<Record<string, string>>({});
  const [keysLoading, setKeysLoading] = useState(false);
  const [mobileFiltersOpen, setMobileFiltersOpen] = useState(false);
  const [checkingChannel, setCheckingChannel] = useState<string | null>(null);
  const [channelChecks, setChannelChecks] = useState<Record<string, string>>({});
  const locked = useRef(false);
  const alive = useRef(true);
  const epoch = useRef(0);

  useEffect(() => { alive.current = true; return () => { alive.current = false; epoch.current++; }; }, []);
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (!(event.metaKey || event.ctrlKey) || event.key.toLowerCase() !== 'k') return;
      const field = document.getElementById('model-management-search');
      if (!(field instanceof HTMLInputElement)) return;
      event.preventDefault();
      field.focus();
    };
    document.addEventListener('keydown', onKey);
    return () => document.removeEventListener('keydown', onKey);
  }, []);

  useEffect(() => {
    const sync = () => setOpenedId(modelPageId());
    window.addEventListener('hashchange', sync);
    window.addEventListener('popstate', sync);
    return () => {
      window.removeEventListener('hashchange', sync);
      window.removeEventListener('popstate', sync);
    };
  }, []);

  useEffect(() => {
    if (!openedId || !view) return;
    const known = (view.desk?.models ?? []).some(row => row.id === openedId && !row.missing);
    if (!known) {
      setOpenedId(null);
      navigateHash('developer/models');
    }
  }, [openedId, view]);

  const current = (initial: ReturnType<typeof getSessionScope>) =>
    alive.current
    && getSessionScope().generation === initial.generation
    && getSessionScope().phase === 'active'
    && getSessionScope().identity === scopeKey;

  async function reload() {
    const ticket = ++epoch.current;
    const initial = getSessionScope();
    setLoading(true);
    try {
      const next = await api.request<ModelManagementView>('GET', '/developer/models');
      if (ticket === epoch.current && current(initial)) setView(next);
    } catch (error) {
      if (ticket === epoch.current && current(initial)) setMessage(modelManagementError(error));
    } finally {
      if (ticket === epoch.current && current(initial)) setLoading(false);
    }
  }

  useEffect(() => { void reload(); }, [scopeKey]);

  async function loadKeys() {
    const ticket = ++epoch.current;
    const initial = getSessionScope();
    setKeysLoading(true); setMessage('');
    try {
      const next = await api.request<{ slots: ChannelKeySlot[] }>('GET', '/developer/models/channel-keys');
      if (ticket === epoch.current && current(initial)) {
        setKeySlots(next.slots ?? []);
        setKeyDrafts({});
        setKeysStatus(null);
      }
    } catch (error) {
      if (ticket === epoch.current && current(initial)) { setMessage(channelKeyError(error)); setKeySlots([]); setKeysStatus({ kind: 'error', text: channelKeyError(error) }); }
    } finally {
      if (ticket === epoch.current && current(initial)) setKeysLoading(false);
    }
  }

  async function saveKeys() {
    if (locked.current || !keySlots) return;
    const updates: ChannelKeyUpdate[] = Object.entries(keyDrafts)
      .filter(([, value]) => value.trim() !== '')
      .map(([envVar, value]) => ({ envVar, value: value.trim() }));
    if (updates.length === 0) { setMessage('没有要保存的钥匙变更。留空表示保持原值。'); return; }
    if (!await refreshDeveloperAccess()) return;
    locked.current = true; setBusy(true); setMessage('');
    const initial = getSessionScope();
    try {
      const next = await api.request<{ slots: ChannelKeySlot[] }>('PUT', '/developer/models/channel-keys', { updates });
      if (!current(initial)) return;
      setKeySlots(next.slots ?? []);
      setKeyDrafts({});
      setKeysStatus({ kind: 'ok', text: `已更新 ${updates.length} 个通道钥匙槽（仅掩码回显）。` });
      setMessage(`已更新 ${updates.length} 个通道钥匙槽（仅掩码回显）。`);
      await reload();
    } catch (error) {
      if (current(initial)) { setMessage(channelKeyError(error)); setKeysStatus({ kind: 'error', text: channelKeyError(error) }); }
    } finally {
      locked.current = false; if (alive.current) setBusy(false);
    }
  }

  async function openKeys() {
    setKeysOpen(true);
    setKeysStatus(null);
    await loadKeys();
  }
  async function checkChannel(channel: string) {
    if (checkingChannel || busy) return;
    const initial = getSessionScope();
    setCheckingChannel(channel);
    try {
      const result = await api.request<{ channel: string; message: string; verification: string }>('GET', `/developer/models/channels/${encodeURIComponent(channel)}/transport-check`);
      if (!current(initial)) return;
      if (result.channel !== channel || result.verification !== 'transport_only_no_provider_request') throw new Error('网络检查回执无法核对');
      setChannelChecks(value => ({ ...value, [channel]: result.message }));
    } catch (error) { if (current(initial)) setChannelChecks(value => ({ ...value, [channel]: channelKeyError(error) })); }
    finally { if (alive.current) setCheckingChannel(null); }
  }
  function remember(value: ModelMetadataSave | null) {
    if (value) localStorage.setItem(storageKey, JSON.stringify(value)); else localStorage.removeItem(storageKey);
    setPending(value);
  }

  async function perform(action: 'save' | 'recover' | 'retry', value?: ModelMetadata, opts?: { statusOnly?: boolean }) {
    if (locked.current) return;
    locked.current = true; setBusy(true); setMessage('');
    const initial = getSessionScope();
    try {
      if (!await refreshDeveloperAccess() || !current(initial)) return;
      let request = pending;
      if (action === 'save' && value) {
        request = { commandId: crypto.randomUUID(), expectedRevision: value.revision, statusOnly: !!opts?.statusOnly, metadata: value };
        try { remember(request); }
        catch { setMessage('本浏览器未能保留原保存ID，本次没有提交。请先释放浏览器存储空间再试。'); return; }
      }
      if (!request) return;
      const saved = action === 'recover'
        ? await api.request<ModelMetadata>('GET', `/developer/models/commands/${encodeURIComponent(request.commandId)}`)
        : await api.request<ModelMetadata>('POST', '/developer/models', request);
      if (!current(initial)) return;
      if (saved.id !== request.metadata.id || saved.revision !== request.expectedRevision + 1) throw new Error('保存回执与原资料不一致，请保留原ID查询');
      remember(null); setDraft(null); setDraftBaseline(null); setDiscardNotice(''); invalidateModelCatalog();
      setMessage(`已保存「${saved.name}」第 ${saved.revision} 版。`);
      await reload();
    } catch (error) {
      if (!current(initial)) return;
      if (modelSaveRejectedBeforeWrite(action, error)) { try { remember(null); } catch { /* keep journal */ } }
      setMessage(modelManagementError(error));
    } finally { locked.current = false; if (alive.current) setBusy(false); }
  }

  const catalog = useMemo(() => view?.desk.models.filter(row => !row.missing) ?? [], [view]);
  const vendorName = (id: string) => view?.desk.vendors.find(item => item.id === id)?.name || id || '未标供应商';
  const narrowed = catalog.filter(row => matchesModelFilters(row, filters, query, vendorName));
  const vendorOrder = useMemo(() => view?.desk.vendors.map(item => item.id) ?? [], [view]);
  const groups = useMemo(
    () => groupModelsByVendorModality(narrowed, vendorName, vendorOrder),
    [narrowed, view, vendorOrder],
  );
  const stats = useMemo(() => modelDeskStats(catalog), [catalog]);
  const vendorOptions = filterOptions(catalog, row => row.vendor, id => vendorName(id), view?.desk.vendors.map(item => item.id) ?? []);
  const modalityOptions = filterOptions(catalog, row => row.modality, id => MODALITY_LABEL[id] ?? id, [...MODALITY_ORDER]);
  const tagOptions = filterOptions(catalog.flatMap(row => splitModelTags(row.tags)), tag => tag, tag => tag, []);
  const billingChoices = ([
    { id: 'dual', label: '双计费' },
    { id: 'subscription', label: '订阅' },
    { id: 'paygo', label: '按量' },
    { id: 'none', label: '未标计费' },
  ] as const).map(item => ({ ...item, count: catalog.filter(row => billingFilterKey(row) === item.id).length })).filter(item => item.count > 0);
  const editLocked = busy || !!pending;
  const filterCount = [filters.vendor, filters.modality, filters.state, filters.billing, filters.tag].filter(value => value !== 'all').length;
  const stateChoices = (['ready', 'partial', 'recorded', 'stopped'] as const).map(id => ({
    id, label: STATE_LABEL[id], count: catalog.filter(row => modelState(row) === id).length,
  }));
  const opened = catalog.find(row => row.id === openedId) ?? null;

  function openModel(id: string) {
    setOpenedId(id);
    navigateHash(`developer/models/${encodeURIComponent(id)}`);
  }

  function closeModel() {
    setOpenedId(null);
    navigateHash('developer/models');
  }

  function beginEdit(row: ManagedModel) {
    setOpenedId(null);
    const next = editableModel(row); setDraft(next); setDraftBaseline(next); setDiscardNotice('');
    navigateHash('developer/models');
  }

  function beginMissingEdit(row: ModelMetadata) {
    setOpenedId(null);
    setDraft(row);
    setDraftBaseline(row);
    setDiscardNotice('');
    navigateHash('developer/models');
  }

  async function toggleStatus(row: ManagedModel) {
    const next = { ...editableModel(row), status: row.status === 1 ? 0 : 1 };
    await perform('save', next, { statusOnly: true });
  }
  const missingRows = view?.missingMetadata ?? [];
  const filteredMissing = missingRows.filter(row => {
    const needle = missingQuery.trim().toLowerCase();
    if (!needle) return true;
    return [row.name, row.upstream, row.endpoint, row.id, row.modality, MODALITY_LABEL[row.modality] ?? ''].join('\n').toLowerCase().includes(needle);
  });

  const filterControls = (
    <>
      <ToolbarSelect
        label="供应商"
        value={filters.vendor}
        options={[{ id: 'all', label: '全部', count: catalog.length }, ...vendorOptions]}
        onChange={vendor => setFilters(currentFilters => ({ ...currentFilters, vendor }))}
        mark={id => <VendorMark id={id}/>}
      />
      <ToolbarSelect
        label="类型"
        value={filters.modality}
        options={[{ id: 'all', label: '全部', count: catalog.length }, ...modalityOptions]}
        onChange={modality => setFilters(currentFilters => ({ ...currentFilters, modality }))}
        mark={id => <ModalityMark id={id}/>}
      />
      <ToolbarSelect
        label="状态"
        value={filters.state}
        options={[{ id: 'all', label: '全部', count: catalog.length }, ...stateChoices]}
        onChange={state => setFilters(currentFilters => ({ ...currentFilters, state }))}
        mark={id => <i className={`model-management-dot is-${id}`}/>}
      />
      {billingChoices.length > 0 && (
        <ToolbarSelect
          label="计费"
          value={filters.billing}
          options={[{ id: 'all', label: '全部', count: catalog.length }, ...billingChoices]}
          onChange={billing => setFilters(currentFilters => ({ ...currentFilters, billing }))}
        />
      )}
      {tagOptions.length > 0 && (
        <ToolbarSelect
          label="标签"
          value={filters.tag}
          options={[{ id: 'all', label: '全部', count: catalog.length }, ...tagOptions]}
          onChange={tag => setFilters(currentFilters => ({ ...currentFilters, tag }))}
        />
      )}
      <button
        type="button"
        className="model-management-reset"
        onClick={() => setFilters(OPEN_FILTERS)}
        disabled={filterCount === 0}
      >
        重置筛选{filterCount > 0 ? ` · ${filterCount}` : ''}
      </button>
    </>
  );

  const primaryActions = !draft && !opened ? (
    <div className="model-management-primary-actions">
      {missingRows.length > 0 && (
        <button
          type="button"
          className="model-management-missing-trigger"
          onClick={() => { setMissingOpen(true); setMissingQuery(''); }}
          disabled={busy}
        >
          缺失模型<small>{missingRows.length}</small>
        </button>
      )}
      <button type="button" onClick={() => void openKeys()} disabled={busy}>通道钥匙</button>
      <button type="button" className="is-primary" onClick={() => void reload()} disabled={busy || loading}>
        {loading ? '刷新中…' : '刷新资料'}
      </button>
    </div>
  ) : null;

  return (
    <section
      className={draft ? 'model-management is-editing' : opened ? 'model-management is-detail' : 'model-management'}
      aria-label="模型管理"
    >
      <header className="model-management-hero">
        <div className="model-management-hero-copy">
          <h1>模型管理</h1>
          {!draft && !opened && (
            <>
              <p className="model-management-lead">
                {modelDeskHonestyLead()}
              </p>
              <p className="model-management-count">
                {view
                  ? <><strong>{catalog.length}</strong> 个模型 · 列表展示 <strong>{narrowed.length}</strong></>
                  : loading ? '正在读取模型资料…' : '模型资料待读取'}
              </p>
            </>
          )}
        </div>
        {primaryActions}
      </header>

      {message && <p className="model-management-message" role="status">{message}</p>}
      {pending && (
        <aside className="model-management-pending">
          <strong>有一笔保存结果待核对</strong>
          <p>原保存ID：<code>{pending.commandId}</code></p>
          <button type="button" disabled={busy} onClick={() => void perform('recover')}>查询原保存结果</button>
          <button type="button" disabled={busy} onClick={() => void perform('retry')}>使用原ID重新提交</button>
        </aside>
      )}

      {draft ? (
        <form
          className="model-management-editor"
          onSubmit={event => { event.preventDefault(); void perform('save', draft); }}
        >
          <h2>{draft.revision === 0 ? '登记或修改资料' : `修改资料 · 第 ${draft.revision} 版`}</h2>
          <p className="model-management-identity">
            {draft.id}{draft.upstream && ` · ${draft.endpoint} · ${draft.upstream}`}
          </p>
          <label>显示名称
            <input value={draft.name} required maxLength={120} disabled={editLocked} onChange={event => setDraft({ ...draft, name: event.target.value })}/>
          </label>
          <label>说明
            <textarea value={draft.summary} maxLength={2000} rows={4} disabled={editLocked} onChange={event => setDraft({ ...draft, summary: event.target.value })}/>
          </label>
          <label>标签
            <input value={draft.tags} maxLength={300} disabled={editLocked} onChange={event => setDraft({ ...draft, tags: event.target.value })} placeholder="用逗号分开，最多随资料一起保存"/>
          </label>
          <label className="model-management-toggle">
            <input type="checkbox" checked={draft.status === 1} disabled={editLocked} onChange={event => setDraft({ ...draft, status: event.target.checked ? 1 : 0 })}/>
            允许新的请求使用此模型
          </label>
          <div className="model-management-actions">
            <button type="submit" disabled={editLocked}>{busy ? '正在保存…' : '保存资料'}</button>
            <button type="button" disabled={busy} onClick={() => {
              if (draft && draftBaseline && modelDraftIsDirty(draft, draftBaseline)) {
                setDiscardNotice(modelDraftDiscardNotice());
                return;
              }
              setDraft(null); setDraftBaseline(null); setDiscardNotice('');
            }}>返回列表</button>
            {discardNotice && <p role="status" className="model-management-discard-notice">{discardNotice} <button type="button" disabled={busy} onClick={() => { setDraft(null); setDraftBaseline(null); setDiscardNotice(''); }}>仍要舍弃</button></p>}
          </div>
        </form>
      ) : opened ? (
        <ModelDetail
          row={opened}
          desk={view!.desk}
          vendor={vendorName(opened.vendor)}
          vendorId={opened.vendor}
          locked={editLocked}
          busy={busy}
          missing={view?.missingMetadata ?? []}
          onBack={closeModel}
          onEdit={() => beginEdit(opened)}
          onToggleStatus={() => void toggleStatus(opened)}
          onLinkMissing={row => beginMissingEdit(row)}
        />
      ) : (
        <div className="model-management-square">
          {!view ? (
            <div className="model-management-loading" role="status">
              <div className="model-management-loading-pulse" aria-hidden="true"/>
              <p>{loading ? '正在读取模型资料…' : '可以刷新后重新读取模型资料。'}</p>
              {!loading && <button type="button" onClick={() => void reload()}>刷新资料</button>}
            </div>
          ) : (
            <div className="model-management-desk">
              <div className="model-management-toolbar">
                <div className="model-management-search">
                  <label>
                    <span>搜索模型</span>
                    <svg viewBox="0 0 16 16" aria-hidden="true"><circle cx="7" cy="7" r="4.25"/><path d="M10.5 10.5 14 14"/></svg>
                    <input
                      id="model-management-search"
                      type="search"
                      value={query}
                      onChange={event => setQuery(event.target.value)}
                      placeholder="搜索名称、供应商、上游别名、端点或标签"
                    />
                  </label>
                  {query
                    ? <button type="button" aria-label="清除搜索" onClick={() => setQuery('')}><svg viewBox="0 0 16 16" aria-hidden="true"><path d="M4 4l8 8M12 4l-8 8"/></svg></button>
                    : <kbd>Ctrl K</kbd>}
                </div>
                <div className="model-management-filters-inline" aria-label="筛选模型">
                  {filterControls}
                </div>
                <details
                  className="model-management-filters-drawer"
                  open={mobileFiltersOpen}
                  onToggle={event => setMobileFiltersOpen((event.target as HTMLDetailsElement).open)}
                >
                  <summary>
                    <span>筛选</span>
                    {filterCount > 0 && <small>{filterCount}</small>}
                  </summary>
                  <div className="model-management-filters-drawer-body">{filterControls}</div>
                </details>
              </div>

              {catalog.length > 0 && (
                <ul className="model-management-stats" aria-label="模型概览">
                  <li><i className="model-management-dot is-ready"/><span>已接入</span><strong>{stats.ready}</strong></li>
                  <li><i className="model-management-dot is-partial"/><span>部分就绪</span><strong>{stats.partial}</strong></li>
                  <li><i className="model-management-dot is-recorded"/><span>已记录</span><strong>{stats.recorded}</strong></li>
                  <li><i className="model-management-dot is-stopped"/><span>已停用</span><strong>{stats.stopped}</strong></li>
                  {stats.dual > 0 && <li><span>双计费</span><strong>{stats.dual}</strong></li>}
                  {stats.decision > 0 && <li><ModalityMark id="decision"/><span>决策</span><strong>{stats.decision}</strong></li>}
                </ul>
              )}

              {narrowed.length === 0 ? (
                <div className="model-management-empty" role="status">
                  <p>
                    {catalog.length === 0
                      ? (view.missingMetadata.length
                        ? '当前还没有可显示的模型资料。可从「缺失模型」为已有通道补充资料。'
                        : '当前还没有可显示的模型资料，可以刷新后重新读取。')
                      : emptyFilterMessage(filters, query, false)}
                  </p>
                  <div className="model-management-empty-actions">
                    {filterCount > 0 && <button type="button" onClick={() => setFilters(OPEN_FILTERS)}>重置筛选</button>}
                    {query && <button type="button" onClick={() => setQuery('')}>清除搜索</button>}
                    {catalog.length === 0 && missingRows.length > 0 && (
                      <button type="button" onClick={() => { setMissingOpen(true); setMissingQuery(''); }}>查看缺失模型</button>
                    )}
                  </div>
                </div>
              ) : (
                <div className="model-management-groups" role="list">
                  {groups.map(group => (
                    <section key={group.vendorId || 'unknown'} className="model-management-vendor" aria-label={group.vendorName}>
                      <header className="model-management-vendor-head">
                        <span className={`model-management-mark${group.vendorId ? ` is-${group.vendorId}` : ''}`} aria-hidden="true">
                          {group.vendorId ? <VendorMark id={group.vendorId}/> : '?'}
                        </span>
                        <div>
                          <h2>{group.vendorName}</h2>
                          <p>{group.modalities.reduce((n, m) => n + m.models.length, 0)} 个模型</p>
                        </div>
                      </header>
                      {group.modalities.map(mod => (
                        <div key={mod.modality} className="model-management-modality" role="group" aria-label={mod.label}>
                          <h3 className="model-management-modality-head">
                            <ModalityMark id={mod.modality}/>
                            <span>{mod.label}</span>
                            <small>{mod.models.length}</small>
                          </h3>
                          <div className="model-management-capsules skill-capsules" role="list">
                            {mod.models.map(row => (
                              <ModelCapsule
                                key={row.id}
                                row={row}
                                vendor={group.vendorName}
                                vendorId={row.vendor}
                                locked={editLocked}
                                onOpen={() => openModel(row.id)}
                                onEdit={() => beginEdit(row)}
                              />
                            ))}
                          </div>
                        </div>
                      ))}
                    </section>
                  ))}
                </div>
              )}
            </div>
          )}
        </div>
      )}

      {missingOpen && (
        <div className="model-management-dialog" role="dialog" aria-modal="true" aria-label="缺失模型">
          <div className="model-management-dialog-card">
            <header>
              <div>
                <h2>缺失模型</h2>
                <p>通道侧已公布、但本地资料尚未覆盖的上游名称。补充说明仍走原「补充资料」保存路径，不会虚构价目或可用性。</p>
              </div>
              <button type="button" onClick={() => setMissingOpen(false)}>关闭</button>
            </header>
            <label className="model-management-dialog-search">
              <span>搜索缺失名字</span>
              <input type="search" value={missingQuery} onChange={event => setMissingQuery(event.target.value)} placeholder="搜索上游名字、端点或类型"/>
            </label>
            {filteredMissing.length === 0 ? (
              <p className="model-management-empty" role="status">
                {missingRows.length === 0 ? '当前没有缺失的上游名字。' : '没有匹配的缺失名字。'}
              </p>
            ) : (
              <ul className="model-management-missing-list">
                {filteredMissing.map(row => (
                  <li key={row.id}>
                    <div>
                      <strong>{row.upstream || row.name}</strong>
                      <small>{row.endpoint || '未填写端点'}{row.modality ? ` · ${MODALITY_LABEL[row.modality] ?? row.modality}` : ''}</small>
                    </div>
                    <button type="button" disabled={editLocked} onClick={() => { setMissingOpen(false); setDraft(row); setDraftBaseline(row); setDiscardNotice(''); }}>补充资料</button>
                  </li>
                ))}
              </ul>
            )}
          </div>
        </div>
      )}

      {keysOpen && (
        <div className="model-management-dialog" role="dialog" aria-modal="true" aria-label="通道钥匙">
          <div className="model-management-dialog-card is-keys">
            <header>
              <div>
                <h2>通道钥匙</h2>
                <p>列表只显示掩码。网络检查仅建立 TCP/TLS 连接，不发送钥匙或生成请求，不验证鉴权、余额或模型可用性。</p>
              </div>
              <button type="button" onClick={() => setKeysOpen(false)}>关闭</button>
            </header>
            {keysLoading || !keySlots ? (
              <p role="status">正在读取钥匙槽…</p>
            ) : keysStatus?.kind === 'error' ? (
              <div role="alert" className="model-management-key-error"><p>{keysStatus.text}</p><button type="button" disabled={keysLoading} onClick={() => { void loadKeys(); }}>重新读取钥匙槽</button></div>
            ) : (
              <ul className="model-management-key-slots">
                {keySlots.map(slot => (
                  <li key={slot.id}>
                    <div>
                      <strong>{slot.label}</strong>
                      <small>
                        {slot.envVar} · {slot.vendor} · {slot.side}
                        {slot.billingMode ? ` · ${slot.billingMode === 'subscription' ? '订阅' : slot.billingMode === 'paygo' ? '按量' : slot.billingMode}` : ''}
                      </small>
                      <p>{slot.configured ? <code title="掩码">{slot.mask}</code> : <em>未配置</em>} · 提示 {slot.prefixHint}</p>
                      {slot.side === 'primary' && ['text', 'image', 'video', 'tts', 'asr', 'audio-minimax', 'qwen-image', 'decision'].includes(slot.channel) && <><button type="button" disabled={busy || checkingChannel !== null} onClick={() => void checkChannel(slot.channel)}>{checkingChannel === slot.channel ? '正在检查网络…' : '检查运行通道网络'}</button>{channelChecks[slot.channel] && <p role="status">{channelChecks[slot.channel]}</p>}</>}
                    </div>
                    <label>
                      新值（留空表示不改）
                      <input
                        type="password"
                        autoComplete="off"
                        spellCheck={false}
                        disabled={busy}
                        placeholder={slot.configured ? '••••' : slot.prefixHint}
                        value={keyDrafts[slot.envVar] ?? ''}
                        onChange={event => setKeyDrafts(currentDrafts => ({ ...currentDrafts, [slot.envVar]: event.target.value }))}
                      />
                    </label>
                  </li>
                ))}
              </ul>
            )}
            {keysStatus?.kind === 'ok' && <p role="status">{keysStatus.text}</p>}
            <div className="model-management-actions">
              <button type="button" disabled={busy || keysLoading} onClick={() => void saveKeys()}>{busy ? '正在保存…' : '保存钥匙'}</button>
              <button type="button" disabled={busy} onClick={() => void loadKeys()}>重新读取掩码</button>
            </div>
          </div>
        </div>
      )}
    </section>
  );
}

function filterOptions<T>(rows: T[], keyOf: (row: T) => string, labelOf: (id: string) => string, order: string[]) {
  const counts = new Map<string, number>();
  for (const row of rows) {
    const key = keyOf(row);
    if (!key) continue;
    counts.set(key, (counts.get(key) ?? 0) + 1);
  }
  const keys = [...order.filter(key => counts.has(key)), ...[...counts.keys()].filter(key => !order.includes(key))];
  return keys.map(id => ({ id, label: labelOf(id), count: counts.get(id) ?? 0 }));
}

function ModelCapsule({
  row, vendor, vendorId, locked, onOpen, onEdit,
}: {
  row: ManagedModel;
  vendor: string;
  vendorId: string;
  locked: boolean;
  onOpen: () => void;
  onEdit: () => void;
}) {
  const state = modelState(row);
  const tags = splitModelTags(row.tags);
  const upstream = modelUpstreamAlias(row);
  const billing = billingLabel(row);
  const billKind = billingKind(row);
  const statusNote = modelStateExplanation(row);
  const summary = (row.summary || '').trim() || '尚未填写说明';
  const summaryLine = upstream ? `${summary} · ${upstream}` : summary;
  // R-1029-05 H-05：复制模型编号的成功/失败都要有落地反馈。
  const [copied, setCopied] = useState(false);
  const [copyFailed, setCopyFailed] = useState('');

  return (
    <article className={`skill-row model-management-capsule is-${state}${row.modality === 'decision' ? ' is-decision' : ''}`} role="listitem">
      <button type="button" className="skill-row-open" onClick={onOpen} aria-label={`${row.name}，查看模型详情`}>
        <span className={`skill-row-art model-management-capsule-art${vendorId ? ` is-${vendorId}` : ''}`} aria-hidden="true">
          {vendorId ? <VendorMark id={vendorId}/> : Array.from(row.name || '?')[0]}
        </span>
        <span className="skill-row-copy">
          <strong title={row.name}>{row.name}</strong>
          <small title={summaryLine}>{summaryLine}</small>
          <span className="model-management-capsule-meta">
            <span className="model-management-modality-chip">
              <ModalityMark id={row.modality}/>
              {MODALITY_LABEL[row.modality] ?? row.modality}
            </span>
            <span className={`model-management-status is-${state}`} title={statusNote}>
              <i className={`model-management-dot is-${state}`} aria-hidden="true"/>
              {STATE_LABEL[state]}
            </span>
            {billing
              ? <span className={`model-management-billing is-${billKind}`}>{billing}</span>
              : null}
          </span>
          <ResourceTags tags={tags} />
        </span>
      </button>
      <span className="skill-row-actions">
        <span className="sr-only" role="status" aria-live="polite">{copied ? `已复制 ${row.id}` : copyFailed}</span>
        <button
          type="button"
          className="model-management-copy"
          aria-label={copied ? '已复制模型编号' : '复制模型编号'}
          title={copied ? '已复制' : row.id}
          onClick={() => { const id = row.id; void navigator.clipboard.writeText(id).then(() => { setCopyFailed(''); setCopied(true); window.setTimeout(() => setCopied(false), 1500); }).catch(() => { setCopied(false); setCopyFailed('浏览器不允许写剪贴板，请手动选中复制'); }); }}
        >
          {copied ? <svg viewBox="0 0 16 16" aria-hidden="true"><path d="M3 8.5l3.5 3.5L13 4.5" fill="none" stroke="currentColor" strokeWidth="2" strokeLinecap="round" strokeLinejoin="round" /></svg> : <svg viewBox="0 0 16 16" aria-hidden="true"><rect x="5.5" y="5.5" width="8" height="8" rx="1.5"/><path d="M10.5 5.5V3.5A1.5 1.5 0 0 0 9 2H3.5A1.5 1.5 0 0 0 2 3.5V9A1.5 1.5 0 0 0 3.5 10.5H5.5"/></svg>}
        </button>
        <button type="button" className="skill-try" disabled={locked} onClick={onEdit}>编辑</button>
      </span>
    </article>
  );
}

function ModelDetail({
  row, desk, vendor, vendorId, locked, busy, missing, onBack, onEdit, onToggleStatus, onLinkMissing,
}: {
  row: ManagedModel;
  desk: NonNullable<ModelManagementView['desk']>;
  vendor: string;
  vendorId: string;
  locked: boolean;
  busy: boolean;
  missing: ModelMetadata[];
  onBack: () => void;
  onEdit: () => void;
  onToggleStatus: () => void;
  onLinkMissing: (row: ModelMetadata) => void;
}) {
  const state = modelState(row);
  const endpoints = row.endpoints?.filter(Boolean) ?? [];
  const patterns = row.patterns?.filter(Boolean) ?? [];
  const channels = row.boundChannels?.filter(item => item.name) ?? [];
  const tags = splitModelTags(row.tags);
  const upstream = modelUpstreamAlias(row) || row.upstream || '';
  const billing = billingLabel(row);
  const billKind = billingKind(row);
  const statusNote = modelStateExplanation(row);
  const billingNote = !billing
    ? '这条资料没有登记双计费或按量/订阅模式。'
    : `资料标明「${billing}」。这里仅展示登记分类和优先标记，不选择通道或触发计费。实际资格、报价和执行结果仍需各自核对。`;
  const liveUpstreams = matchedLiveUpstreams(row, desk);
  const linkable = linkableMissingNames(row, desk);
  const linkableRows = missing.filter(item => linkable.includes((item.upstream || item.name || '').trim()));

  return (
    <article className={`model-management-detail is-${state}${row.modality === 'decision' ? ' is-decision' : ''}`} aria-label={`${row.name} 的详情`}>
      <div className="model-management-detail-bar">
        <button type="button" className="skill-back" onClick={onBack}>返回列表</button>
        <button type="button" className="skill-try" disabled={locked || busy} onClick={onEdit}>编辑资料</button>
        <button
          type="button"
          className={row.status === 1 ? 'model-management-status-toggle is-on' : 'model-management-status-toggle is-off'}
          disabled={locked || busy}
          onClick={onToggleStatus}
          title="仅改启停状态，说明和标签保持原样"
        >
          {busy ? '正在保存…' : row.status === 1 ? '停用模型' : '启用模型'}
        </button>
      </div>
      <header className="model-management-detail-id">
        <span className={`model-management-mark${vendorId ? ` is-${vendorId}` : ''}`} aria-hidden="true">
          {vendorId ? <VendorMark id={vendorId}/> : Array.from(row.name || '?')[0]}
        </span>
        <div>
          <h2>{row.name}</h2>
          <p>{vendor || '未标供应商'} · {MODALITY_LABEL[row.modality] ?? row.modality}{upstream ? ` · ${upstream}` : ''}</p>
        </div>
        <span className={`model-management-status is-${state}`}>
          <i className={`model-management-dot is-${state}`}/>
          {STATE_LABEL[state]}
        </span>
      </header>
      <p className="model-management-detail-summary">{row.summary || '尚未填写说明'}</p>
      {row.wait?.trim() ? <p className="model-management-detail-wait" role="note">{row.wait.trim()}</p> : null}
      <div className="model-management-detail-grid">
        <section>
          <h3>供应商</h3>
          <dl>
            <div><dt>名称</dt><dd>{vendor || '未标供应商'}</dd></div>
            <div><dt>编号</dt><dd>{vendorId || '未填写'}</dd></div>
          </dl>
        </section>
        <section>
          <h3>接入状态</h3>
          <dl>
            <div><dt>当前</dt><dd>{STATE_LABEL[state]}</dd></div>
            <div><dt>含义</dt><dd>{statusNote}</dd></div>
            {row.verification && <div><dt>验证范围</dt><dd>{row.verification === 'adapter_implemented_live_unverified' ? '适配器已实现；真实供应商执行和作品质量尚未在此确认。' : row.verification}</dd></div>}
          </dl>
          <p>启用只放开资料这一层的新发送。结果不自动采用。这页不写单价金额。</p>
        </section>
        <section className="is-wide">
          <h3>连接（只读）</h3>
          <dl>
            <div><dt>能力端点</dt><dd>{endpoints.length ? endpoints.join('、') : '未填写'}</dd></div>
            <div><dt>绑定通道</dt><dd>{channels.length ? channels.map(item => `${item.name}${item.type ? ` · ${item.type}` : ''}`).join('、') : '还没有绑到活着的通道'}</dd></div>
            <div><dt>匹配到的上游</dt><dd>{liveUpstreams.length ? liveUpstreams.join('、') : '暂无按名称规则匹配到的活上游'}</dd></div>
          </dl>
          {linkableRows.length > 0 && (
            <div className="model-management-linkable">
              <p>可关联的缺失名字（按本行名称规则）：</p>
              <ul>
                {linkableRows.map(item => (
                  <li key={item.id}>
                    <span>{item.upstream || item.name}</span>
                    <button type="button" disabled={locked} onClick={() => onLinkMissing(item)}>补充资料</button>
                  </li>
                ))}
              </ul>
            </div>
          )}
          <p>只读展示。不改选路、优先级或权重。密钥和地址不出现在这页。能力对上才算已接入。</p>
        </section>
        <section>
          <h3>计费模式</h3>
          <dl>
            <div><dt>展示</dt><dd>{billing ? <span className={`model-management-billing is-${billKind}`}>{billing}</span> : '未标计费'}</dd></div>
            <div><dt>登记模式</dt><dd>{(row.billingModes ?? []).length ? (row.billingModes ?? []).map(mode => mode === 'subscription' ? '订阅' : mode === 'paygo' ? '按量' : mode).join('、') : '无'}</dd></div>
            <div><dt>当前优先</dt><dd>{row.activeBilling === 'subscription' ? '订阅' : row.activeBilling === 'paygo' ? '按量' : '未激活'}</dd></div>
          </dl>
          <p>{billingNote}</p>
        </section>
        <section>
          <h3>配置信息</h3>
          <dl>
            <div><dt>菜单编号</dt><dd>{row.id}</dd></div>
            <div><dt>资料</dt><dd>{row.syncOfficial ? '内置资料' : `第 ${row.revision ?? 0} 版`}</dd></div>
            <div><dt>标签</dt><dd>{tags.length ? tags.join('、') : '没有标签'}</dd></div>
            <div><dt>登记</dt><dd>{row.missing ? '通道上有这个名字，资料还没补上' : '资料已登记'}</dd></div>
          </dl>
        </section>
        <section>
          <h3>模型参数</h3>
          <dl>
            <div><dt>类型</dt><dd>{MODALITY_LABEL[row.modality] ?? row.modality}</dd></div>
            <div><dt>上游模型名</dt><dd>{upstream || '未对上'}</dd></div>
            <div><dt>名称规则</dt><dd>{NAME_RULE[row.nameRule] ?? '未填写'}</dd></div>
            <div><dt>匹配名字</dt><dd>{patterns.length ? patterns.join('、') : '未填写'}</dd></div>
          </dl>
          <p>尺寸、步数和单价金额不记在这张资料上。</p>
        </section>
        <section className="is-wide">
          <h3>输入输出</h3>
          {endpoints.length === 0 ? (
            <p>没有端点，不接收生成请求，也不返回文件。</p>
          ) : (
            <ul>
              {endpoints.map(endpoint => {
                const io = ENDPOINT_IO[endpoint];
                return (
                  <li key={endpoint}>
                    <strong>{endpoint}</strong>
                    <dl>
                      <div><dt>输入</dt><dd>{io?.input ?? '这条端点没有单独的输入说明。'}</dd></div>
                      <div><dt>输出</dt><dd>{io?.output ?? '未采用的候选结果。'}</dd></div>
                    </dl>
                  </li>
                );
              })}
            </ul>
          )}
          <p>候选结果不自动采用。</p>
        </section>
      </div>
      {row.modality === 'decision' && <DecisionWorkbench model={row} />}
    </article>
  );
}

function VendorMark({ id }: { id: string }) {
  const shape = VENDOR_SHAPE[id] ?? <path d="M3.5 4.5h9v7h-9z"/>;
  return <svg className={`model-management-glyph is-vendor is-${id || 'unknown'}`} viewBox="0 0 16 16" aria-hidden="true">{shape}</svg>;
}

function ModalityMark({ id }: { id: string }) {
  return <svg className={`model-management-glyph is-modality is-${id || 'unknown'}`} viewBox="0 0 16 16" aria-hidden="true">{MODALITY_SHAPE[id] ?? <path d="M3.5 4.5h9M3.5 8h9M3.5 11.5h6"/>}</svg>;
}

const VENDOR_SHAPE: Record<string, ReactNode> = {
  minimax: <><circle cx="6.4" cy="8" r="3.1"/><circle cx="9.8" cy="8" r="3.1"/></>,
  volcengine: <path d="M2.4 12.4 8 3.2l5.6 9.2M5.6 12.4 8 8.6l2.4 3.8"/>,
  aliyun: <path d="M4.6 11.4h7a2.3 2.3 0 0 0 .2-4.6 3.1 3.1 0 0 0-5.9-1A2.2 2.2 0 0 0 4.6 11.4Z"/>,
  vidu: <path d="M5.2 3.6v8.8L12.6 8Z"/>,
  bytedance: <path d="M4.8 3.4h4.4L12.6 6.8v5.8H4.8Z"/>,
  eleven: <path d="M4 10.6V6.2M8 12.6V3.4M12 10.2V6.8"/>,
  mureka: <><path d="M10.4 3.2v7.4M10.4 5.2h2.3"/><circle cx="8" cy="11.2" r="1.7"/></>,
  lib: <path d="M3 3.6h4.4v8.8H4.2A1.2 1.2 0 0 1 3 11.2ZM8.6 3.6H13v7.6a1.2 1.2 0 0 1-1.2 1.2H8.6Z"/>,
  general: <path d="M8 2.2 9.1 6.9 13.8 8 9.1 9.1 8 13.8 6.9 9.1 2.2 8 6.9 6.9Z"/>,
  typesafe: <path d="M3.2 8h9.6M8 3.2v9.6M4.8 4.8l6.4 6.4M11.2 4.8 4.8 11.2"/>,
  custom: <rect x="3.2" y="3.2" width="9.6" height="9.6" rx="1.6" strokeDasharray="2.2 1.6"/>,
};

const MODALITY_SHAPE: Record<string, ReactNode> = {
  image: <><rect x="2.6" y="3.4" width="10.8" height="9.2" rx="1.4"/><path d="m2.8 10.6 3.2-2.8 2.3 1.8 2.2-2.2 2.7 2.4"/></>,
  video: <><rect x="2.4" y="4" width="8.2" height="8" rx="1.4"/><path d="M10.6 6.4 13.6 5v6l-3-1.4Z"/></>,
  audio: <path d="M2.2 8h1.1M4.6 5.4v5.2M7.2 3.6v8.8M9.8 5.8v4.4M12.2 4.6v6.8M14 8h-.8"/>,
  text: <path d="M3.4 4.4h9.2M3.4 8h9.2M3.4 11.6h6"/>,
  dictation: <><rect x="6" y="2.4" width="4" height="6.6" rx="2"/><path d="M4.4 7.8a3.6 3.6 0 0 0 7.2 0M8 11.4V13.8"/></>,
  transcription: <path d="M3 4.4h6.6M3 8h6.6M3 11.6h3.6M10.6 10.2 12 11.6 14.4 8.6"/>,
  decision: <path d="M8 2.8 13.2 12.4H2.8Zm0 3.2v3.2M8 11.2h.01"/>,
};
