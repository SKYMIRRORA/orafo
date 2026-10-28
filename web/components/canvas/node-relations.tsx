import { useEffect, useId, useMemo, useRef, useState, useSyncExternalStore } from 'react';
import { ArrowUpRight, ChevronDown, RefreshCw, Workflow, X } from 'lucide-react';
import { getSnapshot } from '@/lib/orafo/projects';
import { getSessionScope, onSessionScope } from '@/lib/orafo/session-scope';
import { projectNodeRelations, relationNeighborIds, RELATION_GROUPS, RELATION_STATUS, type NodeRelation, type NodeRelations, type RelationEndpoint, type RelationGroup } from '@/lib/orafo/node-relations';
import { projectNodeRelationNeighborhood, type NeighborhoodRelation, type NodeRelationNeighborhood, type RelationDepth } from '@/lib/orafo/node-relations-depth';
import type { Snapshot } from '@/lib/orafo/types';
import './node-relations.css';

const subscribeSession = (listener: () => void) => onSessionScope(() => listener());
function hasVisibleModal() {
  return [...document.querySelectorAll<HTMLElement>('[role="alertdialog"], [role="dialog"][aria-modal="true"]')]
    .some(element => element.getClientRects().length > 0 && getComputedStyle(element).visibility !== 'hidden');
}
export function NodeRelationsButton({ title, onClick }: { title: string; onClick: () => void }) {
  return <button type="button" data-node-relations-trigger className="node-relations-launcher" aria-label={`查看${title || '当前节点'}的关系`} onClick={onClick}><Workflow size={16} /><span>查看关系</span></button>;
}

function Endpoint({ endpoint }: { endpoint: RelationEndpoint }) {
  return <span className="node-relation-endpoint"><span>{endpoint.title}</span><small>{endpoint.kind === 'entity' ? '节点' : endpoint.kind === 'take' ? '候选' : endpoint.kind === 'asset' ? '原件' : endpoint.kind === 'clip' ? '片段' : '工程'}{endpoint.revision ? ` · 修订 ${endpoint.revision}` : ''}</small></span>;
}
function RelationRow({ row, locatableIds, onLocate }: { row: NeighborhoodRelation; locatableIds: readonly string[]; onLocate: (id: string) => void }) {
  const [expanded, setExpanded] = useState(false), id = useId();
  const locate = (endpoint: RelationEndpoint, side: string) => {
    const direct = endpoint.locateId && locatableIds.includes(endpoint.locateId) ? endpoint.locateId : undefined;
    const related = endpoint.entityIds.find(id => locatableIds.includes(id));
    return direct || related ? <button type="button" onClick={() => onLocate((direct || related)!)}><ArrowUpRight size={14} />{direct ? `定位${side}` : `定位${side}的关联节点`}</button> : <span className="node-relation-unplaced">{side}{endpoint.kind === 'project' ? '为工程范围，无单独画布节点' : '未挂到当前画布，原关联仍保留'}<small>对象编号：{endpoint.id}</small></span>;
  };
  return <li className="node-relation-row" data-relation-kind={row.kind} data-relation-hop={row.hop ?? 1}>
    <button type="button" className="node-relation-expand" aria-expanded={expanded} aria-controls={id} onClick={() => setExpanded(value => !value)}>
      <span className="node-relation-meta"><strong>{row.label}</strong><span className={`node-relation-status is-${row.status}`}>{RELATION_STATUS[row.status]}</span><ChevronDown size={15} /></span>
      <span className="node-relation-path"><Endpoint endpoint={row.from} /><span aria-label="指向" className="node-relation-arrow">→</span><Endpoint endpoint={row.to} /></span>
      {row.hop === 2 && row.via && <span className="node-relation-via">第2跳 · 经{row.via.title}</span>}
    </button>
    {expanded && <div id={id} className="node-relation-evidence"><p>{row.reason}</p>{row.path && <div className="node-relation-witness"><h4>两段原记录</h4><p>箭头按各条原记录方向；不表示起点与末端直接关联。</p><ol>{row.path.map((step, index) => <li key={`${index}:${step.id}`}><strong>{step.label} · {RELATION_STATUS[step.status]}</strong><span className="node-relation-path"><Endpoint endpoint={step.from} /><span aria-label="指向" className="node-relation-arrow">→</span><Endpoint endpoint={step.to} /></span><code>{step.id}</code></li>)}</ol></div>}<dl>{row.evidence.map((proof, index) => <div key={`${proof.label}:${index}`}><dt>{proof.label}</dt><dd>{proof.value}</dd></div>)}</dl><div className="node-relation-locate">{locate(row.from, '来源')}{locate(row.to, '去向')}</div></div>}
  </li>;
}

/** The renderer is also used by isolated component verification. Every row
 * already passed the authorized snapshot projection; it never fetches IDs. */
export function NodeRelationsContents({ data, locatableIds, onLocate }: { data: NodeRelations | NodeRelationNeighborhood; locatableIds: readonly string[]; onLocate: (id: string) => void }) {
  const [filter, setFilter] = useState<RelationGroup | 'all'>('all'), [limit, setLimit] = useState(50);
  const rows = data.rows.filter(row => filter === 'all' || row.group === filter), shown = rows.slice(0, limit);
  const neighborhood = 'depth' in data ? data as NodeRelationNeighborhood : undefined;
  return <>
    <p className="node-relations-scope">当前方案的已保存快照 · 工程修订 {data.projectRevision} · {neighborhood?.depth === 2 ? '两跳' : '一跳'}</p>
    {neighborhood?.depth === 2 && <p className="node-relations-coverage" role="status">本次纳入 {neighborhood.readableObjectCount} 个可读对象、{data.rows.length} 条记录。{neighborhood.truncated ? `已到两跳范围上限（${neighborhood.limits!.nodes}个对象 / ${neighborhood.limits!.records}条记录），仍有本快照内记录未纳入；可回一跳或更换起点。` : '范围限于当前已读快照。'}第2跳仅沿原记录的实体节点连接延伸；分组与箭头按各条记录，不是完整路径或影响分析。</p>}
    <div className="node-relations-filters" role="group" aria-label="关系类别">{[{ id: 'all', title: '全部' }, ...RELATION_GROUPS].map(group => <button type="button" key={group.id} aria-pressed={filter === group.id} onClick={() => { setFilter(group.id as RelationGroup | 'all'); setLimit(50); }}>{group.title}<span>{group.id === 'all' ? data.rows.length : data.rows.filter(row => row.group === group.id).length}</span></button>)}</div>
    {!data.target ? <p className="node-relations-empty">当前节点尚无可读取的已保存对象记录。</p> : !rows.length ? <p className="node-relations-empty">尚无已记录的联系。只显示当前工程中有权读取的对象。</p> : <>{RELATION_GROUPS.map(group => {
      const items = shown.filter(row => row.group === group.id);
      return items.length ? <section className="node-relations-group" key={group.id}><h3>{group.title}</h3><ul>{items.map(row => <RelationRow key={row.id} row={row} locatableIds={locatableIds} onLocate={onLocate} />)}</ul></section> : null;
    })}<p className="node-relations-range">已显示 {shown.length} / {rows.length} 条{neighborhood?.depth === 2 ? '本次纳入' : '已读取'}记录</p>{shown.length < rows.length && <button type="button" className="node-relations-more" onClick={() => setLimit(value => value + 50)}>加载更多关系</button>}</>}
    <p className="node-relations-boundary">关联、计划、原产物记录、采用和时间线分别列示。来源记录不证明模型实际读取，也不表示已渲染交付。范围限于这份工程快照，不是全工程历史或完整路径。</p>
  </>;
}

export function NodeRelationsPanel({ projectId, branchId, entityId, locatableIds, onLocate, onClose, onRelatedIds, isSuspended }: { projectId: string; branchId: string; entityId: string; locatableIds: readonly string[]; onLocate: (id: string) => void; onClose: () => void; onRelatedIds?: (ids: string[]) => void; isSuspended?: () => boolean }) {
  const session = useSyncExternalStore(subscribeSession, getSessionScope, getSessionScope);
  const key = `${session.generation}:${session.phase}:${projectId}:${branchId}:${entityId}`;
  const [refresh, setRefresh] = useState(0), [state, setState] = useState<{ key: string; snapshot?: Snapshot; data?: NodeRelations; error?: boolean }>({ key });
  const [depthChoice, setDepthChoice] = useState<{ key: string; depth: RelationDepth }>({ key, depth: 1 });
  const depth = depthChoice.key === key ? depthChoice.depth : 1;
  const panel = useRef<HTMLElement>(null), closeButton = useRef<HTMLButtonElement>(null), restoreFocus = useRef(true);
  const close = useRef(onClose); close.current = onClose;
  const related = useRef(onRelatedIds); related.current = onRelatedIds;
  const unavailable = useRef(isSuspended); unavailable.current = isSuspended;
  const titleId = useId(), active = session.phase === 'active', current = state.key === key ? state : { key };
  const projection = useMemo(() => {
    if (depth === 1 || !current.snapshot || !current.data) return { data: current.data };
    try { return { data: projectNodeRelationNeighborhood(current.snapshot, { projectId, branchId, entityId }, { depth }) }; }
    catch { return { error: true }; }
  }, [current.snapshot, current.data, key, depth]);
  useEffect(() => {
    let currentRequest = true;
    setState({ key });
    related.current?.([]);
    if (!active || unavailable.current?.()) return;
    void getSnapshot(projectId).then(snapshot => {
      if (!currentRequest || unavailable.current?.() || getSessionScope().generation !== session.generation || getSessionScope().phase !== 'active') return;
      const data = projectNodeRelations(snapshot, { projectId, branchId, entityId });
      setState({ key, data, snapshot });
    }).catch(() => { if (currentRequest && !unavailable.current?.() && getSessionScope().generation === session.generation) setState({ key, error: true }); });
    return () => { currentRequest = false; related.current?.([]); };
  }, [key, refresh]);
  useEffect(() => {
    related.current?.(active && !unavailable.current?.() && projection.data ? relationNeighborIds(projection.data) : []);
    return () => related.current?.([]);
  }, [key, active, projection.data]);
  useEffect(() => {
    const original = document.activeElement;
    closeButton.current?.focus({ preventScroll: true });
    const outside = (event: PointerEvent) => {
      if (!(event.target instanceof Element) || panel.current?.contains(event.target) || event.target.closest('[data-node-relations-trigger]') || event.target.closest('[role="dialog"][aria-modal="true"], [role="alertdialog"]')) return;
      restoreFocus.current = false; close.current();
    };
    const escape = (event: KeyboardEvent) => {
      if (event.key !== 'Escape' || event.defaultPrevented || hasVisibleModal()) return;
      event.preventDefault(); event.stopPropagation(); close.current();
    };
    // Capture observes outside controls even when they own a drag gesture; it
    // never cancels the event, so that control still performs its own action.
    // A locator can focus a canvas node outside this nonmodal panel. Capture
    // Escape before the canvas shortcut consumes it and clears selection.
    window.addEventListener('pointerdown', outside, true); window.addEventListener('keydown', escape, true);
    return () => { window.removeEventListener('pointerdown', outside, true); window.removeEventListener('keydown', escape, true); if (restoreFocus.current && original instanceof HTMLElement && original.isConnected) original.focus({ preventScroll: true }); };
  }, []);
  return <aside ref={panel} role="dialog" aria-modal="false" aria-labelledby={titleId} className="node-relations-panel" onKeyDown={event => { if (event.key === 'Escape' && !event.defaultPrevented && !hasVisibleModal()) { event.preventDefault(); event.stopPropagation(); onClose(); } }}>
    <header><div><h2 id={titleId}>节点关系</h2>{active && current.data?.target && <p>{current.data.target.title}</p>}<div className="node-relations-depth" role="group" aria-label="关系深度"><button type="button" aria-pressed={depth === 1} onClick={() => setDepthChoice({ key, depth: 1 })}>仅一跳</button><button type="button" aria-pressed={depth === 2} disabled={!active || !current.data?.target} onClick={() => setDepthChoice({ key, depth: 2 })}>查看两跳</button></div></div><button ref={closeButton} type="button" aria-label="关闭节点关系" onClick={onClose}><X size={19} /></button></header>
    <div className="node-relations-body">{!active ? <p role="status">登录状态已变化，请先核对当前账号。</p> : current.error || projection.error ? <div className="node-relations-error" role="alert"><p>关系暂时没有读出来，原节点与草稿保持。</p><button type="button" onClick={() => setRefresh(value => value + 1)}><RefreshCw size={14} />重新读取关系</button></div> : projection.data ? <NodeRelationsContents key={`${key}:${depth}`} data={projection.data} locatableIds={locatableIds} onLocate={id => { if (!unavailable.current?.() && getSessionScope().generation === session.generation && getSessionScope().phase === 'active' && locatableIds.includes(id)) onLocate(id); }} /> : <p role="status">正在读取当前工程关系…</p>}</div>
    <footer><span>只读查看</span><button type="button" disabled={!active || !current.data && !current.error} onClick={() => setRefresh(value => value + 1)}><RefreshCw size={14} />刷新记录</button></footer>
  </aside>;
}
