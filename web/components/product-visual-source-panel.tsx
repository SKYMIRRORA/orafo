"use client";

import { useEffect, useMemo, useRef, useState } from "react";
import { useSession } from "./auth-gate";
import { ProductVisualSourceClient, type ProductDetailBody, type ProductDetails, type ProductSourceOperation, type ProductSourceSnapshot } from "@/lib/orafo/product-visual-source";
import { ProductVisualClient, productVisualMessage, productVisualSame, type ProductVisualScope, type ProductVisualSource } from "@/lib/orafo/product-visual";
import { runProductVisualIntent } from "@/lib/orafo/product-visual-intent";
import { restoreProductVisualSourceOperation } from "@/lib/orafo/product-visual-source-recovery";
import { associateProductVisualLibraryCandidate, productVisualLibraryChoices } from "@/lib/orafo/product-visual-library";
import { assetUrl } from "@/lib/orafo/mapping";

type Props = { scope: ProductVisualScope; disabled: boolean; onBeforeMutation: () => Promise<unknown>; onRefresh: () => Promise<unknown>; onSource: (source: ProductVisualSource | null) => void };
const kindNames = { identity: "商品身份与功能事实", productVariant: "材质与包装文字" };
type DetailKind = keyof typeof kindNames;
function bodyFor(details: ProductDetails, kind: DetailKind): ProductDetailBody {
  const doc = details.documents.find(d => d.kind === kind), version = details.versions.find(v => v.id === doc?.draftVersionId);
  if (version) return structuredClone(version.body);
  return { schemaVersion: 1, name: kindNames[kind], fields: Object.fromEntries((details.definitions[kind]?.fields ?? []).map(f => [f.key, { knowledge: "unknown", value: "" }])), sourceNature: "unspecified", sourceNote: "" };
}
function confirmed(details: ProductDetails, kind: DetailKind) {
  const doc = details.documents.find(d => d.kind === kind);
  if (!doc?.confirmedVersionId) return null;
  const version = details.versions.find(v => v.id === doc.confirmedVersionId), decision = details.decisions.filter(d => d.versionId === doc.confirmedVersionId).sort((a, b) => b.decisionNumber - a.decisionNumber)[0];
  return version && decision?.action === "confirmed" ? { documentId: doc.id, versionId: version.id, contentHash: version.contentHash } : null;
}

export function ProductVisualSourcePanel(props: Props) {
  const { session } = useSession(), identity = Object.values(props.scope).join(":");
  const client = useMemo(() => new ProductVisualSourceClient(props.scope, { session }), [identity, session]); // eslint-disable-line react-hooks/exhaustive-deps
  const method = useMemo(() => new ProductVisualClient(props.scope), [identity]); // eslint-disable-line react-hooks/exhaustive-deps
  const [snapshot, setSnapshot] = useState<ProductSourceSnapshot | null>(null), [details, setDetails] = useState<ProductDetails | null>(null), [selected, setSelected] = useState("");
  const [title, setTitle] = useState(""), [bodies, setBodies] = useState<Partial<Record<DetailKind, ProductDetailBody>>>({}), [reason, setReason] = useState("");
  const [libraryTakeId, setLibraryTakeId] = useState("");
  const [ops, setOps] = useState<ProductSourceOperation[]>([]), [error, setError] = useState(""), [notice, setNotice] = useState(""), [busy, setBusy] = useState(false), [dirtyKinds, setDirtyKinds] = useState<Partial<Record<DetailKind, boolean>>>({}), [stale, setStale] = useState(false), [held, setHeld] = useState<unknown>(null);
  const dirty = Object.values(dirtyKinds).some(Boolean);
  const drafts = useRef(new Map<string, { bodies: typeof bodies; dirtyKinds: typeof dirtyKinds; documents: ProductDetails["documents"]; stale: boolean; held: unknown }>());
  const live = useRef({ mounted: true, identity, epoch: 0, route: typeof location === "undefined" ? "" : location.hash }), lock = useRef(false), selectedRef = useRef(selected), detailsRef = useRef(details), dirtyRef = useRef(dirty);
  selectedRef.current = selected; detailsRef.current = details; dirtyRef.current = dirty;
  const current = (epoch: number) => live.current.mounted && live.current.identity === identity && live.current.epoch === epoch && live.current.route === location.hash;
  function guard(epoch: number) { if (!current(epoch)) throw new Error("已离开原商品来源，没有继续发送。"); }
  function displayedDetails(): ProductDetails | null { return detailsRef.current; }
  async function load(epoch: number, target = selectedRef.current, reset = false) {
    const next = await client.snapshot(); guard(epoch); setSnapshot(next);
    if (target) {
      if (!next.entities.some(e => e.id === target && e.type === "product")) { setDetails(null); props.onSource(null); setNotice("原商品已不可用，保留输入；请明确选择其他商品。"); return; }
      const nextDetails = await client.details(target); guard(epoch);
      const before = detailsRef.current;
      if (dirtyRef.current && before && !reset && !productVisualSame(before.documents, nextDetails.documents)) { setStale(true); props.onSource(null); }
      setDetails(nextDetails);
      detailsRef.current = nextDetails;
      if (reset || !before || before.entity.id !== target) { setBodies({ identity: bodyFor(nextDetails, "identity"), productVariant: bodyFor(nextDetails, "productVariant") }); setDirtyKinds({}); setStale(false); }
    }
    setOps(client.operations());
  }
  useEffect(() => { live.current = { mounted: true, identity, epoch: live.current.epoch + 1, route: location.hash }; const epoch = live.current.epoch; void load(epoch).catch(cause => { if (current(epoch)) setError(productVisualMessage(cause)); }); return () => { live.current.mounted = false; live.current.epoch += 1; }; }, [client]); // eslint-disable-line react-hooks/exhaustive-deps
  async function perform(fn: (epoch: number) => Promise<void>, mutation = false) {
    if (lock.current || !current(live.current.epoch)) return; lock.current = true; setBusy(true); setError(""); setNotice(""); const epoch = live.current.epoch;
    try { if (mutation) props.onSource(null); await runProductVisualIntent({ before: mutation ? props.onBeforeMutation : undefined, current: () => current(epoch), action: () => fn(epoch) }); }
    catch (cause) { if (current(epoch)) setError(productVisualMessage(cause)); }
    finally { lock.current = false; if (current(epoch)) { setBusy(false); try { setOps(client.operations()); } catch (cause) { setError(productVisualMessage(cause)); } } }
  }
  const products = snapshot?.entities.filter(e => e.type === "product") ?? [], product = products.find(e => e.id === selected);
  const takes = snapshot?.takes.filter(t => t.entityId === selected && t.status !== "rejected" && snapshot.assets.some(a => a.id === t.assetId && ["image/png", "image/jpeg"].includes(a.mimeType ?? ""))) ?? [];
  const original = takes.find(t => t.selected), asset = snapshot?.assets.find(a => a.id === original?.assetId);
  const libraryChoices = productVisualLibraryChoices(props.scope, snapshot, selected), libraryChoice = libraryChoices.find(row => row.sourceTakeId === libraryTakeId);
  const blocked = props.disabled || busy || ops.some(op => op.state === "pending");
  function edit(kind: DetailKind, next: ProductDetailBody) { setBodies(old => ({ ...old, [kind]: next })); setDirtyKinds(old => ({ ...old, [kind]: true })); props.onSource(null); }
  function preserveDraft() { if (selectedRef.current && detailsRef.current) drafts.current.set(selectedRef.current, { bodies: structuredClone(bodies), dirtyKinds: { ...dirtyKinds }, documents: structuredClone(detailsRef.current.documents), stale, held }); }
  async function selectAndRead(id: string, epoch: number) {
    guard(epoch); const saved = drafts.current.get(id);
    setSelected(id); selectedRef.current = id; props.onSource(null); setDetails(null); setBodies({}); setDirtyKinds({}); setStale(false); setHeld(null); setLibraryTakeId(""); detailsRef.current = null; dirtyRef.current = false;
    await load(epoch, id, true); guard(epoch);
    const currentDetails = displayedDetails();
    if (saved && currentDetails) { setBodies(saved.bodies); setDirtyKinds(saved.dirtyKinds); setHeld(saved.held); setStale(saved.stale || Object.values(saved.dirtyKinds).some(Boolean) && !productVisualSame(saved.documents, currentDetails.documents)); }
  }
  async function choose(id: string) { await perform(async epoch => { preserveDraft(); await selectAndRead(id, epoch); }); }
  async function readySource() {
    await perform(async epoch => {
      if (!details || !product || !original || !asset?.sha256) throw new Error("请选择原商品，并明确采用实际 PNG/JPEG 原件。");
      const identityPin = confirmed(details, "identity"), variant = confirmed(details, "productVariant");
      if (!identityPin) throw new Error("商品身份资料尚未保存并明确确认。");
      const selection: ProductVisualSource = { schemaVersion: 1, branchId: props.scope.branchId, product: { entityId: product.id, revision: product.revision }, identity: identityPin, ...(variant ? { variant } : {}), original: { takeId: original.id, takeRevision: original.revision, assetId: asset.id, sha256: asset.sha256 } };
      const frozen = await method.sourcePreview(selection); guard(epoch); props.onSource(frozen.selection); setNotice("已核对真实商品原件与已确认资料版本；新制作仍需预览和明确确认。");
    });
  }
  return <section className="pv-section" aria-label="商品原件与事实"><h2>商品原件与事实</h2>
    {error && <p className="pv-error" role="alert">{error}</p>}{notice && <p role="status">{notice}</p>}
    <div className="pv-row"><label>已有原生商品<select value={selected} disabled={busy} onChange={e => { void choose(e.target.value); }}><option value="">请选择商品</option>{products.map(p => <option key={p.id} value={p.id}>{p.title}</option>)}</select></label><button className="secondary-button" disabled={busy} onClick={() => { void perform(epoch => load(epoch)); }}>刷新商品来源</button></div>
    <div className="pv-row"><label>新商品名称<input maxLength={300} value={title} onChange={e => setTitle(e.target.value)} /></label><button className="secondary-button" disabled={blocked || !title.trim()} onClick={() => { void perform(async epoch => { const id = await client.create(title); guard(epoch); setSelected(id); selectedRef.current = id; setLibraryTakeId(""); detailsRef.current = null; dirtyRef.current = false; await load(epoch, id, true); guard(epoch); await props.onRefresh(); guard(epoch); }, true); }}>建立原生商品</button></div>
    {selected && !product && <p>原商品来源不可用。输入保留，请明确选另一个商品。</p>}
    {product && <><label>上传这件商品的实际原图<input type="file" accept="image/png,image/jpeg" disabled={blocked} onChange={e => { const file = e.target.files?.[0]; e.target.value = ""; if (!file) return; void perform(async epoch => { await client.upload(product.id, file); guard(epoch); await load(epoch); guard(epoch); await props.onRefresh(); guard(epoch); setNotice("原图已成为候选，仍需你明确采用。"); }, true); }} /></label>
    <fieldset><legend>复用本项目原件</legend><p className="pv-note">直接关联同一份 PNG/JPEG 原件，不复制文件，也不复制原对象的采用决定。跨工程来源不在这里提供。</p><label>项目内原件<select value={libraryTakeId} disabled={blocked} onChange={e => setLibraryTakeId(e.target.value)}><option value="">请明确选择原件</option>{libraryChoices.map(choice => <option key={choice.sourceTakeId} value={choice.sourceTakeId}>{choice.title} · {choice.name} · {choice.selected ? "来源已采用" : "来源未采用"} · {choice.sha256.slice(0, 8)}</option>)}</select></label>{libraryTakeId && !libraryChoice && <p className="pv-note">原选择已不可用，或本商品已有这份原件。请刷新后明确重新选择。</p>}{libraryChoice && <div className="pv-origin"><img src={assetUrl(libraryChoice.assetId)} alt="选择的项目原件" /><div><p>{libraryChoice.title} · {libraryChoice.name}</p><code>{libraryChoice.sha256}</code></div></div>}<button className="secondary-button" disabled={blocked || !libraryChoice} onClick={() => { if (!libraryChoice) return; const sourceTakeId = libraryChoice.sourceTakeId; void perform(async epoch => { await associateProductVisualLibraryCandidate({ scope: props.scope, snapshot, productId: product.id, sourceTakeId, current: () => current(epoch), reuse: async (target, take) => { const result = await client.reuse(target, take); guard(epoch); setLibraryTakeId(""); return result; }, refresh: async () => { await load(epoch, product.id); guard(epoch); await props.onRefresh(); guard(epoch); } }); guard(epoch); setNotice("已关联同一原件为商品候选，仍需你明确采用。"); }, true); }}>关联为商品候选</button>{!libraryChoices.length && <p className="pv-note">当前没有其他可关联的项目原件；也可以使用上方原上传入口。</p>}</fieldset>
    <div className="pv-source-takes">{takes.map(take => <article key={take.id}><img src={assetUrl(take.assetId)} alt={`${product.title} 原件候选`} /><p>{take.selected ? "已人工采用的原件" : "未采用候选"}</p><button className="secondary-button" disabled={blocked || take.selected} onClick={() => { void perform(async epoch => { await client.adopt(product.id, take.id); guard(epoch); await load(epoch); guard(epoch); await props.onRefresh(); guard(epoch); }, true); }}>明确采用这张原件</button></article>)}</div>
    {details && <><p className="pv-note">“未知”“明确无”和“已知”分别保存，不用图片替代事实。包装文字若未明确，后续检查不能自动通过；无包装文字也需要作者明确选择“明确无”。保存不自动确认。</p>
      {stale && <div className="pv-error"><p>资料版本已改变，原输入保留，暂不覆盖新稿。</p><button className="secondary-button" onClick={() => { setHeld(structuredClone(bodies)); setBodies({ identity: bodyFor(details, "identity"), productVariant: bodyFor(details, "productVariant") }); setDirtyKinds({}); setStale(false); props.onSource(null); }}>载入当前资料，保留原草稿副本</button></div>}
      {held !== null && <details><summary>保留的原草稿副本</summary><pre>{JSON.stringify(held, null, 2)}</pre></details>}
      {(["identity", "productVariant"] as const).map(kind => { const body = bodies[kind], doc = details.documents.find(d => d.kind === kind), version = details.versions.find(v => v.id === doc?.draftVersionId); return body && <fieldset key={kind} disabled={busy}><legend>{kindNames[kind]}</legend><label>资料名称<input maxLength={100} value={body.name} onChange={e => edit(kind, { ...body, name: e.target.value })} /></label>{details.definitions[kind]?.fields.map(field => { const value = body.fields[field.key] ?? { knowledge: "unknown", value: "" }; return <div key={field.key}><div className="pv-row"><label>{field.label}<select value={value.knowledge} onChange={e => edit(kind, { ...body, fields: { ...body.fields, [field.key]: { knowledge: e.target.value, value: e.target.value === "known" ? value.value : "" } } })}><option value="unknown">未知</option><option value="known">已知</option><option value="none">明确无</option></select></label>{value.knowledge === "known" && <label>具体事实<input maxLength={4000} value={value.value} onChange={e => edit(kind, { ...body, fields: { ...body.fields, [field.key]: { ...value, value: e.target.value } } })} /></label>}</div></div>; })}<label>来源性质<select value={body.sourceNature} onChange={e => edit(kind, { ...body, sourceNature: e.target.value })}><option value="unspecified">尚未说明</option><option value="recorded">记录或实物资料</option><option value="creative">作者创作设定</option></select></label><label>依据说明<textarea maxLength={4000} value={body.sourceNote} onChange={e => edit(kind, { ...body, sourceNote: e.target.value })} /></label><p className="pv-note">当前资料：{confirmed(details, kind) ? "已有明确确认版本" : "尚未确认"}；草稿与确认分开。</p><div className="pv-actions"><button className="secondary-button" disabled={blocked || stale} onClick={() => { void perform(async epoch => { await client.save(product.id, kind, { ...body, ...(original ? { sourceTakeId: original.id } : {}) }, doc?.id); guard(epoch); setDirtyKinds(old => ({ ...old, [kind]: false })); dirtyRef.current = false; await load(epoch, product.id); }, true); }}>保存{kindNames[kind]}</button><button className="secondary-button" disabled={blocked || stale || dirty || !doc || !version || !reason.trim() || confirmed(details, kind)?.versionId === version.id} onClick={() => { if (!doc || !version) return; void perform(async epoch => { await client.confirm(product.id, doc.id, version.id, reason); guard(epoch); await load(epoch); }, true); }}>明确确认{kindNames[kind]}</button></div></fieldset>; })}
      <label>本次资料确认说明<input maxLength={1000} value={reason} onChange={e => setReason(e.target.value)} /></label><button className="primary-button" disabled={blocked || stale || dirty || !original || !confirmed(details, "identity")} onClick={() => { void readySource(); }}>核对这份商品来源</button>
    </>}
    </>}
    {!!ops.length && <details><summary>商品来源原操作与恢复</summary>{ops.map(op => <div className="pv-operation" key={op.id}><span>{op.type} · {op.state === "pending" ? "待核对" : op.state === "accepted" ? "已保存" : "未通过"}<code>{op.id}</code></span><button className="secondary-button" disabled={busy} onClick={() => { void perform(async epoch => { await restoreProductVisualSourceOperation({ productId: op.productId, current: () => current(epoch), preserveDraft, recover: () => client.recover(op.id), selectAndRead: id => selectAndRead(id, epoch) }); guard(epoch); setNotice("已读取原操作回执，没有重新发送。"); }); }}>查询来源原操作</button></div>)}</details>}
  </section>;
}
