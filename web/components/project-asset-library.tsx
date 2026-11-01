"use client";
import { FunctionHelp } from './function-help';

import { useCallback, useEffect, useRef, useState } from "react";
import { FolderOpen, RefreshCw } from "lucide-react";
import { useSession } from "@/components/auth-gate";
import { WorkspaceAssets } from "@/components/canvas/workspace-assets";
import { loadProjectAssetLibrary, recoverProjectAssetOperations, setProjectAssetReference } from "@/lib/orafo/project-asset-library";
import { projectAssetBindings, projectReferenceRemovalPlan } from "@/lib/orafo/project-asset-references";
import { snapshotReferences } from "@/lib/orafo/mapping";
import { libraryAssetSourceProject, libraryError } from "@/lib/orafo/media-library";
import { readOnlySelectDefaultId, sameNameReadOptionLabel } from "@/lib/orafo/same-name-read-select";
import type { Project } from "@/lib/studio";
import { projectListState, type ProjectListPhase } from "@/lib/orafo/project-list-state";
import type { WorkspaceAsset } from "@/lib/orafo/workspace-assets";
import "./project-asset-library.css";

type LoadedLibrary = Awaited<ReturnType<typeof loadProjectAssetLibrary>>;

export function ProjectAssetLibrary({ projects, projectId, loadingProjects, listError, listUnauthorized, listDenied, onRetryList, onSelectProject, onOpenProject, onRefreshProject, onCreateProject }: {
  projects: Project[]; projectId: string; loadingProjects?: boolean; listError?: boolean; listUnauthorized?: boolean; listDenied?: boolean; onRetryList?: () => void;
  onSelectProject: (id: string) => void;
  onOpenProject: (project: Project, isCurrent: () => boolean) => void | Promise<void>;
  onRefreshProject?: (id: string) => Promise<void>;
  onCreateProject: () => void;
}) {
  const listPhase: ProjectListPhase = listUnauthorized ? "unauthorized" : listDenied ? "forbidden" : listError ? "error" : loadingProjects ? "loading" : "ready";
  const projectEmpty = projectListState({ phase: listPhase, count: projects.length, query: "" });
  const { session } = useSession();
  const [loaded, setLoaded] = useState<LoadedLibrary | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [opening, setOpening] = useState(false);
  const [pending, setPending] = useState(false);
  const sequence = useRef(0);
  const openingSequence = useRef(0);
  const allowedIds = projects.map(project => project.id);
  const allowedKey = allowedIds.join(":");
  const scopeKey = `${session.workspace.id}:${session.user.id}:${projectId}`;
  const currentScope = useRef(scopeKey); currentScope.current = scopeKey;
  const selected = projects.find(project => project.id === projectId);
  const initializedScope = useRef<string | null>(null);
  const bindings = loaded ? projectAssetBindings(loaded.snapshot) : [];
  const bindingCounts: Record<string, number> = {};
  for (const sourceId of new Set([...(loaded?.snapshot.takes.map(row => row.entityId) ?? []), ...bindings.map(row => row.sourceId)])) {
    const plan = loaded ? projectReferenceRemovalPlan(loaded.snapshot, sourceId) : null;
    if (plan) bindingCounts[sourceId] = plan.bindings.length + plan.legacy.length;
  }

  useEffect(() => {
    const named = projects.map(project => ({ id: project.id, name: project.title }));
    const next = readOnlySelectDefaultId({ options: named, selectedId: projectId, preferFirstIfUniqueName: true, emptyFallback: "未命名项目" });
    if (next && next !== projectId) onSelectProject(next);
  }, [projectId, allowedKey, onSelectProject]);

  const refresh = useCallback(async (refreshHost = false) => {
    const turn = ++sequence.current;
    setLoading(true); setError("");
    try {
      if (refreshHost) await onRefreshProject?.(projectId);
      const next = await loadProjectAssetLibrary(projectId, allowedIds, () => currentScope.current === scopeKey && turn === sequence.current);
      if (currentScope.current !== scopeKey || turn !== sequence.current) return;
      setLoaded(next);
    } catch (failure) {
      if (currentScope.current !== scopeKey || turn !== sequence.current) return;
      setLoaded(null); setError(libraryError(failure));
      throw failure;
    } finally {
      if (currentScope.current === scopeKey && turn === sequence.current) setLoading(false);
    }
  }, [projectId, scopeKey, allowedKey, onRefreshProject]);

  useEffect(() => {
    const identity = `${scopeKey}:${!!selected}`;
    if (initializedScope.current !== identity) {
      initializedScope.current = identity;
      setLoaded(null); setError(""); setNotice(""); setPending(false);
    }
    setOpening(false); openingSequence.current++;
    if (projectId && selected) void refresh().catch(() => undefined);
    return () => { sequence.current += 1; openingSequence.current += 1; };
  }, [scopeKey, !!selected, refresh]);

  async function toggleReference(asset: WorkspaceAsset) {
    if (!loaded || pending || loaded.project.id !== projectId) return;
    const scope = scopeKey;
    const sameSource = projectAssetBindings(loaded.snapshot).filter(binding => binding.sourceId === asset.cardId);
    const enabled = sameSource.length <= 1 && !snapshotReferences(loaded.snapshot).some(reference => reference.assetId === asset.assetId);
    setPending(true); setError(""); setNotice("");
    try {
      await setProjectAssetReference({ session, projectId, branchId: loaded.snapshot.project.branchId, asset, enabled });
      if (currentScope.current !== scope) return;
      await refresh(true);
      if (currentScope.current === scope) setNotice(enabled ? "已保存为项目参考，使用同一份原件和固定版本。没有生成或自动采用。" : "已解除这份原件在本项目的全局图片参考，原件、候选和已有作品保持。");
    } catch (failure) {
      if (currentScope.current === scope) { await refresh(true).catch(() => undefined); setError(libraryError(failure)); }
    } finally { if (currentScope.current === scope) setPending(false); }
  }

  async function recover() {
    if (!loaded || pending) return;
    const scope = scopeKey;
    setPending(true); setError("");
    try {
      const count = await recoverProjectAssetOperations(session, projectId, loaded.snapshot.project.branchId);
      if (currentScope.current !== scope) return;
      await refresh(true);
      if (currentScope.current === scope) setNotice(count ? "已查询原参考操作，没有重新提交。" : "没有待核对的参考操作。");
    } catch (failure) { if (currentScope.current === scope) setError(libraryError(failure)); }
    finally { if (currentScope.current === scope) setPending(false); }
  }

  async function openProject() {
    if (!loaded || opening) return;
    const scope = scopeKey;
    const turn = ++openingSequence.current;
    const isCurrent = () => currentScope.current === scope && openingSequence.current === turn;
    setOpening(true); setError("");
    try { await onOpenProject(loaded.project, isCurrent); }
    catch (failure) { if (isCurrent()) setError(libraryError(failure)); }
    finally { if (isCurrent()) setOpening(false); }
  }

  return <section className="project-asset-library" aria-label="工作室项目素材">
    <header className="project-asset-scope">
      <div><h1>项目素材</h1><p>选择项目，查看与画布共用的真实原件、版本和使用位置。</p></div>
      <div className="project-asset-scope-actions"><FunctionHelp topic="assets" compact /><label>来源项目<select aria-label="素材来源项目" value={selected ? projectId : ""} disabled={loadingProjects || pending} onChange={event => onSelectProject(event.target.value)}><option value="" disabled>{listPhase === "loading" ? "正在读取项目" : listPhase === "unauthorized" ? "登录已失效" : listPhase === "forbidden" ? "没有权限" : listPhase === "error" ? "项目读不出来" : "选择项目"}</option>{projects.map(project => <option key={project.id} value={project.id}>{sameNameReadOptionLabel({ options: projects.map(row => ({ id: row.id, name: row.title })), id: project.id, name: project.title, emptyFallback: "未命名项目" })}</option>)}</select></label>{loaded && <button type="button" disabled={opening || pending} onClick={() => { void openProject(); }}><FolderOpen size={15}/>{opening ? "正在打开" : "进入项目画布"}</button>}</div>
    </header>
    {error && <p className="project-asset-error" role="alert">{error}</p>}
    {notice && <p className="project-asset-notice" role="status">{notice}</p>}
    {loaded && <div className="project-asset-recovery"><button type="button" disabled={pending} onClick={() => { void recover(); }}>查询待核对的参考操作</button></div>}
    {!projects.length ? <div className="empty-state" role={listPhase === "error" || listPhase === "unauthorized" || listPhase === "forbidden" ? "alert" : "status"}><FolderOpen size={30}/><h2>{projectEmpty?.title ?? "正在读取项目"}</h2>{listPhase === "error" ? <><p>素材仍在各自项目中，只是项目列表暂时读不出来。这不是空列表。</p><div className="empty-state-actions"><button type="button" className="secondary-button" onClick={onRetryList}><RefreshCw size={14}/>{projectEmpty?.action ?? "再试一次"}</button></div></> : listPhase === "unauthorized" ? <p>这不是空列表，也不是读取失败。请重新登录后再读取项目素材。</p> : listPhase === "forbidden" ? <p>这不是空列表，也不是读取失败。请核对工作室成员权限；有权限的项目素材仍保留在原处。</p> : listPhase === "ready" ? <><p>素材保存在所属项目中，上传后可在该项目画布继续使用。</p><div className="empty-state-actions"><button type="button" className="primary-button" onClick={onCreateProject}>创建项目</button></div></> : null}</div> : !selected ? <div className="empty-state"><h2>请选择当前工作室中的项目</h2><p>不会读取其他工作室或未获授权项目的素材。</p></div> : !loaded ? <div className="empty-state"><h2>{loading ? "正在读取项目原件" : "素材暂时无法读取"}</h2>{!loading && <div className="empty-state-actions"><button type="button" className="secondary-button" onClick={() => { void refresh().catch(() => undefined); }}><RefreshCw size={14}/>重新读取</button></div>}</div> : <WorkspaceAssets key={scopeKey} project={loaded.project} candidates={loaded.candidates} selectedId="" onFocus={() => { void openProject(); }} onOpenScript={() => { void openProject(); }} onOpenPoster={() => { void openProject(); }} onRefresh={() => refresh(true)} onToggleProjectReference={toggleReference} projectReferenceAssetIds={snapshotReferences(loaded.snapshot).map(row => row.assetId)} projectReferenceSourceCounts={bindingCounts} projectReferenceSourceProjects={Object.fromEntries(loaded.snapshot.assets.flatMap(asset => { const owner = libraryAssetSourceProject(loaded.snapshot, asset.id); return owner ? [[asset.id, owner]] : []; }))} referenceBusy={pending}/>
    }
  </section>;
}
