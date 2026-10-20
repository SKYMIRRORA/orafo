import { useCallback, useEffect, useRef, useState, type PointerEvent as ReactPointerEvent } from "react";
import { FileImage, Headphones, Image, Package, Play, X, ArrowUpRight } from "lucide-react";
import { useSession } from "@/components/auth-gate";
import { auxiliaryDragPosition, auxiliaryLabels, collectAuxiliaryNodes, collectAuxiliaryReferenceLines, submitAuxiliaryMove, type AuxiliaryNode } from "@/lib/orafo/auxiliary-canvas";
import { getSnapshot } from "@/lib/orafo/projects";
import type { Snapshot } from "@/lib/orafo/types";
import type { GraphNode } from "@/lib/studio";
import { OrafoApiError } from "@/lib/orafo/http";
import "./auxiliary-canvas.css";

const icons = { prop: Package, reference: FileImage, audio: Headphones, video: Play, image: Image };
function Media({ node }: { node: AuxiliaryNode }) {
  if (!node.media) { const Icon = icons[node.type]; return <div className="auxiliary-empty"><Icon size={27} /><span>{node.description ? "文字参考" : "尚无媒体"}</span></div>; }
  const media = node.media;
  return <div className={`auxiliary-media auxiliary-media-${media.kind}`} onPointerDown={event => event.stopPropagation()} onDoubleClick={event => { if (media.kind !== "image") event.stopPropagation(); }}>
    {media.kind === "image" ? <img src={media.url} alt={node.title} draggable={false} /> : media.kind === "audio" ? <audio controls preload="metadata" src={media.url} aria-label={`${node.title}音频`} /> : <video controls preload="metadata" src={media.url} aria-label={`${node.title}视频`} />}
  </div>;
}

type Props = { projectId: string; version: number; zoom: number; selectedId: string; onSelect: (id: string) => void; onOpenAnchor: (id: string) => void; onNodes: (nodes: AuxiliaryNode[]) => void; onRefresh?: () => Promise<void>; targets?: GraphNode[] };
export function AuxiliaryCanvas({ projectId, version, zoom, selectedId, onSelect, onOpenAnchor, onNodes, onRefresh, targets = [] }: Props) {
  const { session } = useSession();
  const [state, setState] = useState<{ projectId: string; snapshot: Snapshot | null; nodes: AuxiliaryNode[] }>({ projectId, snapshot: null, nodes: [] });
  const [notice, setNotice] = useState("");
  const snapshotRef = useRef<Snapshot | null>(null);
  const projectRef = useRef(projectId); projectRef.current = projectId;
  const sequence = useRef(0);
  const onNodesRef = useRef(onNodes); onNodesRef.current = onNodes;
  const busy = useRef(new Set<string>());
  const [moving, setMoving] = useState<string[]>([]);
  const nodes = state.projectId === projectId ? state.nodes : [];
  const snapshot = state.projectId === projectId ? state.snapshot : null;
  const reload = useCallback(async () => {
    const ticket = ++sequence.current;
    const next = await getSnapshot(projectId);
    if (projectRef.current !== projectId || ticket !== sequence.current) return null;
    if (next.project.id !== projectId) throw new Error("项目来源无法核对");
    snapshotRef.current = next;
    setState({ projectId, snapshot: next, nodes: collectAuxiliaryNodes(next) });
    return next;
  }, [projectId]);
  useEffect(() => {
    if (snapshotRef.current?.project.id !== projectId) {
      snapshotRef.current = null; setNotice(""); busy.current.clear(); setMoving([]);
      setState({ projectId, snapshot: null, nodes: [] }); onNodesRef.current([]);
    }
    void reload().catch(() => { if (projectRef.current === projectId) setNotice("创作参考暂时没有读到，请刷新后重试。"); });
    return () => { sequence.current += 1; };
  }, [projectId, version, reload]);
  useEffect(() => { onNodesRef.current(nodes); }, [state, projectId]);

  function beginDrag(event: ReactPointerEvent<HTMLElement>, node: AuxiliaryNode) {
    if (event.button !== 0 || busy.current.has(node.id)) return;
    event.preventDefault(); event.stopPropagation(); onSelect(node.id);
    const source = snapshotRef.current;
    if (!source || source.project.id !== projectId) return;
    const surface = event.currentTarget;
    const pointerId = event.pointerId;
    const origin = { x: event.clientX, y: event.clientY };
    let position = node.position;
    surface.setPointerCapture(pointerId);
    const move = (next: PointerEvent) => {
      if (next.pointerId !== pointerId) return;
      position = auxiliaryDragPosition(node.position, { x: next.clientX - origin.x, y: next.clientY - origin.y }, zoom);
      if (projectRef.current === projectId) setState(current => ({ ...current, nodes: current.nodes.map(item => item.id === node.id ? { ...item, position } : item) }));
    };
    const finish = (next: PointerEvent) => {
      if (next.pointerId !== pointerId) return;
      surface.removeEventListener("pointermove", move); surface.removeEventListener("pointerup", finish); surface.removeEventListener("pointercancel", cancel);
      if (surface.hasPointerCapture(pointerId)) surface.releasePointerCapture(pointerId);
      if (next.type !== "pointercancel") position = auxiliaryDragPosition(node.position, { x: next.clientX - origin.x, y: next.clientY - origin.y }, zoom);
      if (projectRef.current !== projectId || position.x === node.position.x && position.y === node.position.y) return;
      setState(current => ({ ...current, nodes: current.nodes.map(item => item.id === node.id ? { ...item, position } : item) }));
      busy.current.add(node.id); setMoving([...busy.current]); setNotice("");
      // Start the keepalive POST on pointerup, before any refresh can delay it.
      const sent = submitAuxiliaryMove(session, source, node, position);
      void sent.then(async result => {
        if (projectRef.current !== projectId) return;
        const revision = result.revisions[node.boardItemId];
        if (Number.isSafeInteger(revision)) source.boardItems = source.boardItems.map(item => item.id === node.boardItemId ? { ...item, ...position, revision } : item);
        try { await reload(); } catch { if (projectRef.current === projectId) setNotice("位置已保存，暂时无法读取最新画布；请稍后刷新核对。"); }
        try { await onRefresh?.(); } catch { /* The saved command remains accepted. */ }
      }).catch(async error => {
        if (projectRef.current !== projectId) return;
        const rejected = error instanceof OrafoApiError && [400, 401, 403, 404, 409, 422].includes(error.status);
        let current: Snapshot | null = null;
        try { current = await reload(); } catch { /* No write is repeated. */ }
        if (projectRef.current !== projectId) return;
        const actual = current?.boardItems.find(item => item.id === node.boardItemId && item.entityId === node.id);
        setNotice(rejected ? current ? "位置没有保存，已刷新当前版本。请核对后再移动。" : "位置保存被拒绝，暂时无法读取最新版本。请刷新后核对。" : actual?.x === position.x && actual.y === position.y ? "已查询当前位置，与刚才移动的位置一致。" : current ? "位置提交结果待核对，已查询当前保存位置；没有重复提交。请刷新后核对。" : "位置提交结果待核对，暂时无法读取保存位置；没有重复提交。请查询当前位置。");
      }).finally(() => { if (projectRef.current === projectId) { busy.current.delete(node.id); setMoving([...busy.current]); } });
    };
    const cancel = (next: PointerEvent) => { if (next.pointerId === pointerId) { position = node.position; finish(next); if (projectRef.current === projectId) setState(current => ({ ...current, nodes: current.nodes.map(item => item.id === node.id ? { ...item, position: node.position } : item) })); } };
    surface.addEventListener("pointermove", move); surface.addEventListener("pointerup", finish); surface.addEventListener("pointercancel", cancel);
  }
  const lines = snapshot ? collectAuxiliaryReferenceLines(snapshot, nodes, targets) : [];
  return <>
    {lines.length > 0 && <svg className="auxiliary-lines" aria-label="已确认的参考关系">{lines.map(line => <path key={line.id} d={`M${line.from.x},${line.from.y} C${line.from.x},${line.from.y + 70} ${line.to.x},${line.to.y - 70} ${line.to.x},${line.to.y}`}><title>{line.label} · 已确认关系</title></path>)}</svg>}
    {nodes.map(node => { const Icon = icons[node.type]; return <article key={node.id} className={`free-node auxiliary-node${selectedId === node.id ? " free-node-selected" : ""}`} data-node={node.id} style={{ left: node.position.x, top: node.position.y, width: node.width, height: node.height }} onPointerDown={event => { event.stopPropagation(); onSelect(node.id); }} onClick={event => { event.stopPropagation(); onSelect(node.id); }} onDoubleClick={() => node.anchor ? onOpenAnchor(node.id) : onSelect(node.id)} aria-label={`${auxiliaryLabels[node.type]} ${node.title}`}>
      <header className="auxiliary-node-head" onPointerDown={event => beginDrag(event, node)}><Icon size={13} /><span>{auxiliaryLabels[node.type]}</span><small>{moving.includes(node.id) ? "保存位置中" : node.media ? node.media.adopted ? "已采用" : "候选 · 未采用" : "文字"}</small></header>
      <Media node={node} />
      <div className="auxiliary-node-copy"><strong>{node.title}</strong>{node.description && <p>{node.description}</p>}</div>
      {node.anchor && <button className="auxiliary-open" onClick={() => onOpenAnchor(node.id)} aria-label={`配置${node.title}`}><ArrowUpRight size={12} /> 配置参考</button>}
    </article>; })}
    {notice && <div className="auxiliary-notice" role="status" onPointerDown={event => event.stopPropagation()}>{notice}<button onClick={() => { void reload().then(() => setNotice("")).catch(() => setNotice("暂时无法查询，请稍后刷新。")); }}>查询当前位置</button></div>}
  </>;
}

export function AuxiliaryInspector({ node, onClose, onOpenAnchor }: { node: AuxiliaryNode; onClose: () => void; onOpenAnchor: (id: string) => void }) {
  const Icon = icons[node.type];
  return <aside className="workspace-assistant auxiliary-inspector" aria-label="节点详情">
    <header className="workspace-assistant-head"><div><Icon size={15} /><strong>{auxiliaryLabels[node.type]}</strong></div><button onClick={onClose} aria-label="关闭节点详情"><X size={17} /></button></header>
    <div className="auxiliary-inspector-body"><h2>{node.title}</h2><p className="auxiliary-inspector-status">{node.media ? node.media.adopted ? "当前已采用的媒体" : "最新可预览候选 · 尚未采用" : "尚无媒体候选"}</p><Media node={node} />
      <h3>说明</h3><p className="auxiliary-description">{node.description || "还没有填写说明。"}</p>
      {node.media && <dl><dt>媒体类型</dt><dd>{node.media.asset.mimeType}</dd>{node.media.asset.width && node.media.asset.height ? <><dt>实际尺寸</dt><dd>{node.media.asset.width} × {node.media.asset.height}</dd></> : null}{node.media.asset.durationMs ? <><dt>时长</dt><dd>{(node.media.asset.durationMs / 1000).toFixed(1)} 秒</dd></> : null}</dl>}
      {node.anchor && <button className="auxiliary-edit-anchor" onClick={() => onOpenAnchor(node.id)}>配置创作参考 <ArrowUpRight size={14} /></button>}
    </div>
  </aside>;
}
