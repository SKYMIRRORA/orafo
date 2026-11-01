"use client";

import { useEffect, useRef, useState } from "react";
import { Check, LoaderCircle, RefreshCw } from "lucide-react";
import { useSession } from "./auth-gate";
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from "./ui/dialog";
import { listProjectRows } from "@/lib/orafo/projects";
import { projectListPhaseFromError, projectListState, type ProjectListPhase } from "@/lib/orafo/project-list-state";
import { libraryError } from "@/lib/orafo/media-library";
import { assetReuseStorageKey, parseAssetReusePending, readAssetReuse, submitAssetReuse, type AssetReusePending, type AssetReuseReceipt } from "@/lib/orafo/asset-reuse";
import { storageBytes, type StorageFile } from "@/lib/orafo/storage-space";
import type { ProjectRow } from "@/lib/orafo/types";
import { sameNameReadOptionLabel } from "@/lib/orafo/same-name-read-select";
import { OrafoApiError } from "@/lib/orafo/http";
import {useOriginalReadRecovery} from "@/lib/orafo/use-original-read-recovery";
import "./asset-reuse.css";

export function AssetReuseDialog({ file, open, onOpenChange, onReused }: { file: StorageFile; open: boolean; onOpenChange: (open: boolean) => void; onReused?: (receipt: AssetReuseReceipt) => void }) {
  const { session } = useSession();
  const [projects, setProjects] = useState<ProjectRow[]>([]);
  const [projectId, setProjectId] = useState("");
  const [loading, setLoading] = useState(true);
  const [listPhase, setListPhase] = useState<ProjectListPhase>("loading");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [pending, setPending] = useState<AssetReusePending | null>(null);
  const [receipt, setReceipt] = useState<AssetReuseReceipt | null>(null);
  const [version, setVersion] = useState(0);
  const [localBlocked, setLocalBlocked] = useState(false);
  const [canChangeTarget, setCanChangeTarget] = useState(false);
  const lock = useRef(false);
  const epoch = useRef(0);
  const key = assetReuseStorageKey(session.workspace.id, session.user.id, file.id);
  const writable = session.role === "owner" || session.role === "editor";

  useEffect(() => {
    const current = ++epoch.current;
    if (!open) return;
    setLoading(true); setListPhase("loading"); setError(""); setReceipt(null); setPending(null); setProjectId(""); setProjects([]); setBusy(false); setLocalBlocked(false); setCanChangeTarget(false); lock.current = false;
    try {
      const saved = parseAssetReusePending(localStorage.getItem(key), file.id);
      if (saved) {
        setPending(saved); setProjectId(saved.targetProjectId); setBusy(true); lock.current = true;
        void readAssetReuse(saved).then(value => { if (current === epoch.current) setReceipt(value); })
          .catch(cause => { if (current === epoch.current) setError(`${libraryError(cause)} 原请求仍保留，读取回执不会执行复用。`); })
          .finally(() => { if (current === epoch.current) { setBusy(false); lock.current = false; } });
      }
    } catch (cause) { setLocalBlocked(true); setError(libraryError(cause)); }
    void listProjectRows("active").then(rows => {
      if (current !== epoch.current) return;
      setProjects(rows.filter(row => row.id !== file.projectId));
      setListPhase("ready");
    }).catch(cause => {
      if (current !== epoch.current) return;
      setListPhase(projectListPhaseFromError(cause));
      setError(libraryError(cause));
    }).finally(() => { if (current === epoch.current) setLoading(false); });
    return () => { epoch.current++; };
  }, [open, key, version, file.id, file.projectId]);

  const selected = projects.find(project => project.id === projectId);
  const listEmpty = projectListState({ phase: listPhase, count: projects.length, query: "" });
  function saveOriginal(value: AssetReusePending) {
    const existing = parseAssetReusePending(localStorage.getItem(key), file.id);
    if (existing && existing.requestId !== value.requestId) throw new Error("另一个窗口已保存原复用请求，本次未提交。请关闭重开，先核对原回执。");
    const raw = JSON.stringify(value);
    localStorage.setItem(key, raw);
    if (localStorage.getItem(key) !== raw) throw new Error("无法保存原复用请求身份，本次未提交。请检查浏览器存储后重试。");
    setPending(value);
  }
  function complete(value: AssetReuseReceipt) {
    setReceipt(value); setError(""); onReused?.(value);
  }
  function newTarget() {
    if ((!receipt && !canChangeTarget) || busy || !pending) return;
    try {
      const existing = parseAssetReusePending(localStorage.getItem(key), file.id);
      if (existing && existing.requestId !== pending.requestId) throw new Error("另一窗口已更新原请求，已保留现场。请关闭重开后核对。");
      localStorage.removeItem(key); setPending(null); setReceipt(null); setProjectId(""); setError(""); setCanChangeTarget(false);
    }
    catch (cause) { setError(libraryError(cause)); }
  }
  async function recover() {
    if (!pending || lock.current) return;
    lock.current = true; setBusy(true); setError(""); const current = epoch.current;
    try { const value = await readAssetReuse(pending); if (current === epoch.current) complete(value); }
    catch (cause) { if (current === epoch.current) setError(`${libraryError(cause)} 请保留同一请求身份；读取回执不会执行复用。`); }
    finally { if (current === epoch.current) { setBusy(false); lock.current = false; } }
  }
  async function confirm() {
    if (!writable || lock.current || localBlocked || (!pending && !selected) || receipt) return;
    const current = epoch.current;
    const fresh = !pending;
    lock.current = true; setBusy(true); setError(""); setCanChangeTarget(false);
    try {
      const original = pending ?? { requestId: crypto.randomUUID(), sourceAssetId: file.id, targetProjectId: selected!.id, targetBranchId: selected!.branchId };
      if (!pending) saveOriginal(original);
      const value = await submitAssetReuse(original);
      if (current === epoch.current) complete(value);
    } catch (cause) { if (current === epoch.current) { setError(libraryError(cause)); if (fresh && cause instanceof OrafoApiError && cause.status >= 400 && cause.status < 500 && ![408, 429].includes(cause.status)) setCanChangeTarget(true); } }
    finally { if (current === epoch.current) { setBusy(false); lock.current = false; } }
  }
  useOriginalReadRecovery(open&&pending&&!receipt?key+pending.requestId:null,recover);
  return <Dialog open={open} onOpenChange={next => { if (!busy) onOpenChange(next); }}><DialogContent className="asset-reuse-dialog" onPointerDownOutside={event => event.preventDefault()} onEscapeKeyDown={event => event.preventDefault()}><DialogHeader><DialogTitle>复用到其他项目</DialogTitle><DialogDescription>保存一份有来源的参考原件，供另一个项目继续使用。</DialogDescription></DialogHeader>
    <div className="asset-reuse-source"><strong>{file.name || "未命名原件"}</strong><span>{file.projectName} · {storageBytes(file.size)}</span></div>
    {receipt ? <div className="asset-reuse-success" role="status"><Check size={20} /><div><strong>已复用到目标项目</strong><p>参考对象和候选已保存，尚未采用。来源使用条件保留，已登记声明仍需目标项目确认。没有启动生成。</p><small>原请求 {receipt.requestId}</small></div></div> : <><label className="asset-reuse-target"><span>目标项目</span><select value={projectId} disabled={loading || busy || !!pending || !writable} onChange={event => setProjectId(event.target.value)}><option value="">选择一个活动项目</option>{pending && !selected && <option value={pending.targetProjectId}>原请求的目标项目</option>}{projects.map(project => <option key={project.id} value={project.id}>{sameNameReadOptionLabel({ options: projects.map(row => ({ id: row.id, name: row.name })), id: project.id, name: project.name, emptyFallback: '未命名项目' })}</option>)}</select></label>
      <p className="asset-reuse-note">目标会新增 {storageBytes(file.size)} 登记占用。原件来源、校验与使用条件保留；来源声明需在目标项目核对，共享文件字节不等于免计空间。</p>
      {pending && <p className="asset-reuse-pending">保留原请求 {pending.requestId}。已固定原件与目标，重试沿同一身份恢复。</p>}
      {!pending && listEmpty && listPhase === "loading" && <p className="asset-reuse-note" role="status">{listEmpty.title}</p>}
      {!pending && listEmpty && listPhase === "unauthorized" && <p className="asset-reuse-note" role="alert">{listEmpty.title}</p>}
      {!pending && listEmpty && listPhase === "forbidden" && <p className="asset-reuse-note" role="alert">{listEmpty.title}。这不是空列表，也不是读取失败。</p>}
      {!pending && listEmpty && listPhase === "ready" && <p className="asset-reuse-note" role="status">{listEmpty.title}。请先创建或恢复目标项目。</p>}
      {!writable && <p className="asset-reuse-note">当前身份只可查看，不能向目标项目添加原件。</p>}</>}
    {error && <p className="asset-reuse-error" role="alert">{error}</p>}
    <div className="asset-reuse-actions">{receipt ? <><button type="button" onClick={newTarget}>选择其他项目继续复用</button><button type="button" className="primary-button" onClick={() => onOpenChange(false)}>完成</button></> : <><button type="button" disabled={busy} onClick={() => onOpenChange(false)}>暂不复用</button>{canChangeTarget && <button type="button" disabled={busy} onClick={newTarget}>修改目标</button>}{pending && <button type="button" disabled={busy} onClick={() => void recover()}><RefreshCw size={14} />读取原回执</button>}{!pending && listPhase === "error" && <button type="button" disabled={busy} onClick={() => setVersion(value => value + 1)}>{listEmpty?.action ?? "再试一次"}</button>}<button type="button" className="primary-button" disabled={busy || loading || localBlocked || !writable || (!pending && !selected)} onClick={() => void confirm()}>{busy ? <LoaderCircle size={15} className="asset-reuse-spin" /> : null}{busy ? "正在核对原请求…" : pending ? "重试原请求" : "确认复用"}</button></>}</div>
  </DialogContent></Dialog>;
}
