"use client";

import { useEffect, useRef, useState } from "react";
import { readNovelEpisodeProps, reuseNovelEpisodeProp, type NovelEpisodeProp, type NovelEpisodeProps } from "@/lib/orafo/novel-episode-props";
import { safeAnchorError, type AnchorContext, type WorkspaceAnchor } from "@/lib/orafo/workspace-anchors";

type Props = { ctx: AnchorContext; anchors: WorkspaceAnchor[]; busy: boolean; epoch: number; perform: (notice: string, action: () => Promise<unknown>) => Promise<void>; onSelect: (id: string) => void };

export function NovelEpisodePropSources({ ctx, anchors, busy, epoch, perform, onSelect }: Props) {
  const [value, setValue] = useState<NovelEpisodeProps | null>(null);
  const [error, setError] = useState("");
  const current = useRef(ctx); current.current = ctx;
  useEffect(() => {
    let alive = true; setValue(null); setError("");
    void readNovelEpisodeProps(ctx).then(result => { if (alive) setValue(result); }).catch(cause => { if (alive) setError(safeAnchorError(cause).message); });
    return () => { alive = false; };
  }, [ctx, epoch]);
  return <section className="anchor-bindings" aria-label="本集原著道具来源"><h3>本集原著道具来源</h3><p className="anchors-hint">从原分集交接核对来源，再明确关联同一原件为本集候选。候选需另行采用并确认本镜固定引用；关联不会复制原著采用状态或开始制作。</p>
    {error ? <p className="anchors-error" role="alert">{error}</p> : !value ? <p className="anchors-hint">正在核对原分集来源…</p> : !value.links.length ? <p className="anchors-hint">本集尚未关联原著道具来源。请在原著「小说改编 → 进入制作」中，明确点击「关联本集原著道具来源」。打开或刷新本页不会建立关联。</p> : <>
      {value.links.map(link => <article key={link.id}><strong>原著 · 第 {link.episodeNumber} 集</strong><p className="anchors-hint">{link.active ? "原交接来源已核对" : "原交接来源当前不可用"} · 来源关联修订 {link.revision}</p><p style={{ overflowWrap: "anywhere" }}>原著工程 {link.parentProjectId} · 原稿 {link.parentScriptId}</p><a href={`#editor/${link.parentProjectId}`}>打开原著项目</a>{value.props.filter(prop => prop.linkId === link.id).map(prop => <EpisodeProp key={prop.entity.id} prop={prop} anchors={anchors} busy={busy || !link.active} onReuse={(takeId, targetEntityId) => void perform("已关联原著同一原件为本集候选，请核对后另行采用", async () => {
        const take = prop.takes.find(take => take.id === takeId);
        const asset = prop.assets.find(asset => asset.id === take?.assetId);
        if (!take || !asset?.sha256 || current.current !== ctx) return;
        const target = anchors.find(anchor => anchor.id === targetEntityId);
        const id = await reuseNovelEpisodeProp(ctx, { linkId: link.id, linkRevision: link.revision, sourceEntityId: prop.entity.id, sourceRevision: prop.entity.revision, sourceTakeId: take.id, sourceTakeRevision: take.revision, assetId: asset.id, sha256: asset.sha256, ...(target ? { targetEntityId: target.id, targetRevision: target.revision } : {}) });
        if (current.current === ctx) onSelect(id);
      })} />)}{!value.props.some(prop => prop.linkId === link.id) && <p className="anchors-hint">原著暂无可供本集核对的道具。请先在原著全书资料建立原生道具，并准备真实图片。</p>}</article>)}
    </>}
  </section>;
}

export function EpisodeProp({ prop, anchors, busy, onReuse }: { prop: NovelEpisodeProp; anchors: WorkspaceAnchor[]; busy: boolean; onReuse: (takeId: string, targetId: string) => void }) {
  const [takeId, setTakeId] = useState("");
  const [targetId, setTargetId] = useState(prop.childEntityIds.length === 1 ? prop.childEntityIds[0] : "");
  const choices = prop.takes.filter(take => take.status !== "rejected" && prop.assets.some(asset => asset.id === take.assetId && ["image/png", "image/jpeg"].includes(asset.mimeType ?? "") && /^[a-f0-9]{64}$/i.test(asset.sha256 ?? "")));
  const take = choices.find(take => take.id === takeId);
  const asset = take && prop.assets.find(asset => asset.id === take.assetId);
  const missingTarget = !!targetId && !anchors.some(anchor => anchor.id === targetId && anchor.kind === "prop");
  return <section className="anchor-reference-editor" aria-label={`原著道具 ${prop.entity.title}`}><h4>{prop.entity.title}</h4><p style={{ whiteSpace: "pre-wrap" }}>{typeof prop.entity.content === "string" ? prop.entity.content : ""}</p><p className="anchors-hint">原著道具修订 {prop.entity.revision} · {prop.fresh ? "当前来源已核对" : "来源需重新核对"}</p>{!prop.fresh && <p className="anchors-error">{prop.reason || "原著资料或道具版本已变化，请回原著核对当前来源。"}</p>}
    <fieldset disabled={busy || !prop.fresh}><label>原著图片候选<select aria-label={`原著图片候选 ${prop.entity.title}`} value={takeId} onChange={event => setTakeId(event.target.value)}><option value="">明确选择原著原件</option>{choices.map(take => <option key={take.id} value={take.id}>{prop.assets.find(asset => asset.id === take.assetId)?.name || take.label || take.id} · {take.selected ? "原著已采用" : "原著候选"} · {take.id.slice(0, 8)}</option>)}</select></label>
      <label>本集道具<select aria-label={`本集道具 ${prop.entity.title}`} value={targetId} onChange={event => setTargetId(event.target.value)}><option value="">建立本集原生道具</option>{anchors.filter(anchor => anchor.kind === "prop").map(anchor => <option key={anchor.id} value={anchor.id}>{anchor.title}{prop.childEntityIds.includes(anchor.id) ? " · 已关联此原著道具" : ""}</option>)}{missingTarget && <option value={targetId}>原关联道具已不可用，请明确重选</option>}</select></label>
      {asset && <p className="anchors-hint" style={{ overflowWrap: "anywhere" }}>原件 {asset.id}<br />SHA-256 {asset.sha256}</p>}
      <p className="anchors-hint">已有本集道具保留手工说明和当前采用。新图片仅加入候选；不会自动换图或绑定镜头。</p><button type="button" disabled={!take || missingTarget} onClick={() => take && onReuse(take.id, targetId)}>关联为本集道具候选</button>
    </fieldset>{!choices.length && <p className="anchors-hint">原著尚无带原件校验值的可用 PNG/JPEG 候选。</p>}
  </section>;
}
