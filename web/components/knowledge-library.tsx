"use client";
import { FunctionHelp, useHelpPreservedOperation } from './function-help';

import { useCallback, useEffect, useMemo, useRef, useState, type FormEvent } from 'react';
import { BookOpen, Check, ChevronRight, Clapperboard, Copy, ExternalLink, Plus, RefreshCw, Search, X } from 'lucide-react';
import { OrafoApiError } from '@/lib/orafo/http';
import { createKnowledgeImportIntents, knowledgeImportSessionStorage } from '@/lib/orafo/knowledge-import-intent';
import { visualStyles } from '@/lib/studio';
import { readExpandPresentation } from '@/lib/orafo/read-expand-honesty';
import type { CreationStart } from '@/lib/orafo/creation-brief';
import { buildDramaCreativeBrief, evergreenDramaMechanisms, type DramaMemeSelection } from '@/lib/orafo/drama-creative';
import { effectiveMemeStatus, filterKnowledgeMemes, formatKnowledgeTime, isCertainKnowledgeRejection, knowledge, knowledgeContentMatches, knowledgeMemeSelection, knowledgeMemeModelSelection, knowledgeSingleLineList, knowledgeSourceStatus, mergeKnowledgeCatalog, parseKnowledgeSingleLineList, memeStatusNames, safeKnowledgeSourceUrl, validateKnowledgeInput, KnowledgePermissionClient, knowledgePermissionState, knowledgePermissionOperationsForCard, type KnowledgePermissionOperation, type KnowledgeLibrary as LibraryData, type KnowledgeMeme, type KnowledgeDocumentIndexStatusApi, type MemeFilter, type MemeImport } from '@/lib/orafo/knowledge';
import { knowledgeRetrieve, knowledgeRetrieveSurface, knowledgeRetrieveDeniedNote, knowledgeRetrieveIndexFailedNote, knowledgeRetrieveMatchStrategyNote, knowledgeLibraryListSurface, knowledgeListSearchBarSurface, knowledgeRetrieveCopy, normalizeRetrieveQuery, knowledgeManageCopy, knowledgeUploadFailureMessage, knowledgeIngestUploadProgress, knowledgeIngestUploadPhaseFromFailure, knowledgeGrantIngestProgress, knowledgeGrantIngestFailure, knowledgeDeleteFailureMessage, knowledgeRenameFailureMessage, knowledgeDetailSurface, knowledgeSoftArchiveSurface, knowledgeRestoreSurface, knowledgeRestoreFailureMessage, knowledgeUnimplementedManageNote, knowledgeCitationCopy, knowledgeCitationSurface, knowledgeRetrieveCitationChipSurface, knowledgeLibraryNamespaceScopeReset, knowledgeManageListCatalogHonesty, knowledgeDocumentIndexStatusBound, knowledgeManageIndexStatusBadge, knowledgeManageIndexVsListNote, knowledgeManageModelInputIndexBadge, knowledgeLibrariesSelectorSurface, knowledgeReindexEntrySurface, knowledgeChunksListSurface, classifyRetrieveQuery, knowledgeRetrieveContractAttr, type KnowledgeRetrieveHit, type KnowledgeRetrieveResponse, type KnowledgeManageIndexStatusBadge, type KnowledgeIngestUploadPhase, type KnowledgeManageFailureKind } from '@/lib/orafo/knowledge-retrieve';
import './knowledge-library.css';
import './canvas/drama-project-knowledge.css';

const filters: { id: MemeFilter; label: string }[] = [{ id: 'all', label: '全部' }, { id: 'verified', label: '已核验' }, { id: 'candidate', label: '待核验' }, { id: 'expired', label: '已过期' }, { id: 'archived', label: '归档' }];
const lines = (text: string) => text.split(/\n/).map(value => value.trim()).filter(Boolean);

export default function KnowledgeLibrary({ onCreate, canManage = false, namespace }: { onCreate: (brief: CreationStart) => Promise<void>; canManage?: boolean; namespace: string }) {
 const [data, setData] = useState<LibraryData | null>(null);
 const [catalog, setCatalog] = useState<Record<string, KnowledgeMeme>>({});
 const [loadState, setLoadState] = useState<'loading' | 'ready' | 'error' | 'no-permission'>('loading');
 const [listError, setListError] = useState<unknown | null>(null);
 const [query, setQuery] = useState('');
 const [filter, setFilter] = useState<MemeFilter>('all');
 const [pagePosition, setPagePosition] = useState<{binding:string;cursor:string;previous:string[]}>({binding:'',cursor:'',previous:[]});
 const pageBinding = JSON.stringify([query, filter]);
 const pageCursor = pagePosition.binding === pageBinding ? pagePosition.cursor : '';
 const previousPages = pagePosition.binding === pageBinding ? pagePosition.previous : [];
 const [sourceFilter, setSourceFilter] = useState('');
 const [observedAfter, setObservedAfter] = useState('');
 const [resultPage, setResultPage] = useState(1);
 useEffect(() => { setResultPage(1); }, [query, filter, sourceFilter, observedAfter, pageCursor]);
 const [activeId, setActiveId] = useState<string | null>(null);
 const [detailLoadState, setDetailLoadState] = useState<'idle' | 'loading' | 'ready' | 'error' | 'no-permission' | 'missing'>('idle');
 const [detailError, setDetailError] = useState<unknown | null>(null);
 const detailFetchVersion = useRef(0);
 /** Batch28: Track A index-status API cache — one-shot fetch per visible id; never poll a fake pending queue. */
 type IndexStatusEntry = { loadState: 'idle' | 'loading' | 'ready' | 'error'; api: KnowledgeDocumentIndexStatusApi | null; error: unknown | null };
 const [indexStatusById, setIndexStatusById] = useState<Record<string, IndexStatusEntry>>({});
 const [indexStatusEpoch, setIndexStatusEpoch] = useState(0);
 const indexStatusFetchVersion = useRef(0);
 const [selectedIds, setSelectedIds] = useState<string[]>([]);
 const [permissionBlocks, setPermissionBlocks] = useState<string[]>([]);
 const [idea, setIdea] = useState('');
 const [audience, setAudience] = useState('');
 const [duration, setDuration] = useState<30 | 60 | 90>(30);
 const [style, setStyle] = useState('电影写实');
 const [ratio, setRatio] = useState('9:16');
 const [busy, setBusy] = useState('');
 const [notice, setNotice] = useState('');
 const [importOpen, setImportOpen] = useState(false);
 const [editing, setEditing] = useState<KnowledgeMeme | null>(null);
 const [restoredImport, setRestoredImport] = useState<MemeImport | null>(null);
 const [retrieveQuery, setRetrieveQuery] = useState('');
 const [retrieveSubmitted, setRetrieveSubmitted] = useState(false);
 const [retrieveLoading, setRetrieveLoading] = useState(false);
 const [retrieveResponse, setRetrieveResponse] = useState<KnowledgeRetrieveResponse | null>(null);
 const [retrieveError, setRetrieveError] = useState<unknown | null>(null);
 const retrieveVersion = useRef(0);
 const [briefOpen, setBriefOpen] = useState(false);
 const mounted = useRef(false);
 const readVersion = useRef(0);
 const responsePosition = useRef('');
 const queryRef = useRef<{q: string; status: MemeFilter; cursor: string; limit:number}>({q: '', status: 'all', cursor:'',limit:48});
 const editorRef = useRef<HTMLDivElement>(null);
 const receive = useCallback((next: LibraryData) => { setData(next); setCatalog(previous => mergeKnowledgeCatalog(previous, next.items)); }, []);
 const busyRef = useRef('');
 const creativeVersion = useRef(0);
 const selectedRevisions = useRef<Record<string, number>>({});
 const selectedPermissionRevisions = useRef<Record<string, number>>({});
 const currentNamespace = useRef(namespace);
 if (currentNamespace.current !== namespace) { currentNamespace.current = namespace; creativeVersion.current++; }
 const creativeRef = useRef<HTMLElement>(null);
 const detailRef = useRef<HTMLElement>(null);
 const restoredNamespace = useRef<string | null>(null);

 const load = useCallback(async (quiet = false) => {
  if (busyRef.current) return;
  const version = ++readVersion.current;
  if (!quiet) { setLoadState('loading'); setListError(null); }
  try {
   const position=JSON.stringify(queryRef.current);
   const next = await knowledge.list(queryRef.current);
   if (!mounted.current || version !== readVersion.current) return;
   responsePosition.current=position;receive(next); setListError(null); setLoadState('ready'); if (!quiet) setNotice('');
  } catch (error) {
   if (mounted.current && version === readVersion.current) {
    if (!quiet) {
     setListError(error);
     const denied = error instanceof OrafoApiError && ([401, 403].includes(error.status) || error.code === 'forbidden' || error.code === 'unauthorized' || error.code === 'unauthenticated' || error.code === 'auth_scope_changed');
     setLoadState(denied ? 'no-permission' : 'error');
    } else setNotice('暂时没有读到新记录，当前列表保留。不要把这次当作列表已刷新成功。');
   }
  }
 }, [receive]);

 useEffect(() => {
  mounted.current = true;
  const timer = window.setInterval(() => { if (document.visibilityState === 'visible') void load(true); }, 30_000);
  const focus = () => { void load(true); };
  window.addEventListener('focus', focus);
  return () => { mounted.current = false; readVersion.current++; window.clearInterval(timer); window.removeEventListener('focus', focus); };
 }, [load]);
 const scopeSeen = useRef<string | null>(null);
 useEffect(() => {
  // Batch19: workspace/user namespace switch must not leave prior library list/retrieve/detail painted as visible/owned.
  const previous = scopeSeen.current;
  scopeSeen.current = namespace;
  const reset = knowledgeLibraryNamespaceScopeReset({ previousNamespace: previous, namespace });
  if (!reset) return;
  readVersion.current++;
  retrieveVersion.current++;
  detailFetchVersion.current++;
  creativeVersion.current++;
  responsePosition.current = '';
  setData(null);
  setCatalog({});
  setLoadState(reset.nextListLoadState);
  setListError(null);
  setSelectedIds([]);
  selectedRevisions.current = {};
  selectedPermissionRevisions.current = {};
  setPermissionBlocks([]);
  setActiveId(null);
  setDetailLoadState('idle');
  setDetailError(null);
  indexStatusFetchVersion.current++;
  setIndexStatusById({});
  setIndexStatusEpoch(0);
  setRetrieveSubmitted(reset.nextRetrieveSubmitted);
  setRetrieveLoading(false);
  setRetrieveResponse(null);
  setRetrieveError(null);
  setImportOpen(false);
  setEditing(null);
  setNotice('');
  void load();
 }, [namespace, load]);
 useEffect(() => {
  if (restoredNamespace.current === namespace) return;
  restoredNamespace.current = namespace;
  const pending = createKnowledgeImportIntents(namespace, knowledgeImportSessionStorage()).read();
  setRestoredImport(pending);
  if (pending) { setEditing(null); setImportOpen(true); setNotice('已恢复上次未确认的导入。先核对记录，再决定是否重试同一次提交。这不是已入库，也不是上传失败，也没有入库队列。'); }
 }, [namespace]);
 useEffect(() => {
  queryRef.current = { q: query, status: filter,cursor:pageCursor,limit:48 };
  readVersion.current++;
  const timer = window.setTimeout(() => { void load(); }, query.trim() ? 250 : 0);
  return () => { window.clearTimeout(timer); readVersion.current++; };
 }, [query, filter, pageCursor,load]);
 useEffect(() => { if (activeId && window.matchMedia('(max-width: 700px)').matches) detailRef.current?.scrollIntoView({ behavior: 'smooth', block: 'start' }); }, [activeId]);
 useEffect(() => { if (importOpen) editorRef.current?.scrollIntoView({ behavior: 'smooth', block: 'start' }); }, [importOpen, editing?.id]);

 const perform = async (name: string, operation: () => Promise<LibraryData>, onError?: (error: unknown) => string) => {
  if (busyRef.current) return;
  busyRef.current = name; readVersion.current++; setBusy(name); setNotice('');
  try {
   const next = await operation();
   if (!mounted.current) return;
   receive(next);
   const filtered = await knowledge.list(queryRef.current);
   if (mounted.current) { receive(filtered); setListError(null); setLoadState('ready'); }
  } catch (error) {
   if (mounted.current) {
    if (onError) setNotice(onError(error));
    else if (name === 'refresh') setNotice('本次检查结果暂未确认，列表保留。可重新读取状态。不要把这次当作检查成功。');
    else setNotice('操作结果暂未确认，可重新读取状态后再操作。不要把这次当作已成功。');
   }
  } finally { busyRef.current = ''; if (mounted.current) setBusy(''); }
 };

 const items = (data?.items ?? []).map(item => catalog[item.id] ?? item);
 const visible = filterKnowledgeMemes(items, query, filter).filter(item => (!sourceFilter || item.sources.some(source => { try { return new URL(source.url).hostname === sourceFilter; } catch { return false; } })) && (!observedAfter || Date.parse(item.observedAt) >= Date.parse(observedAfter)));
 const sourceOptions = [...new Set(items.flatMap(item => item.sources.flatMap(source => { try { return [new URL(source.url).hostname]; } catch { return []; } })))];
 const totalPages = Math.max(1, Math.ceil(visible.length / 24)), currentPage = Math.min(resultPage, totalPages);
 const currentResponse = responsePosition.current === JSON.stringify({q:query,status:filter,cursor:pageCursor,limit:48});
 const pageItems = visible.slice((currentPage - 1) * 24, currentPage * 24);
 const active = activeId ? catalog[activeId] : undefined;
 const resolveIndexStatus = (id: string, opts?: { importIntentPending?: boolean; permissionOpPending?: boolean; meme?: KnowledgeMeme | null; indexBuildFailed?: boolean }) => {
  const entry = indexStatusById[id];
  const meme = opts?.meme ?? catalog[id];
  // Batch32: badge kind is backend ready|failed|unknown. Client pending is a flag, not a backend state.
  const bound = knowledgeDocumentIndexStatusBound({
    api: entry?.api ?? null,
    apiLoadState: entry?.loadState ?? 'loading',
    apiError: entry?.error ?? null,
    derived: meme ? {
      modelInputStatus: knowledgePermissionState(meme),
      modelInputValidUntil: meme.modelInputPermission?.validUntil ?? null,
      indexBuildFailed: opts?.indexBuildFailed,
    } : {
      indexBuildFailed: opts?.indexBuildFailed,
    },
  });
  return knowledgeManageIndexStatusBadge({
    bound,
    clientPending: !!(opts?.importIntentPending || opts?.permissionOpPending),
  });
 };
 // Batch28: one-shot bind list/detail badges to GET /knowledge/memes/{id}/index-status. No pending-queue polling.
 useEffect(() => {
  const ids = [...new Set([...pageItems.map(item => item.id), ...(activeId ? [activeId] : [])])];
  if (!ids.length) return;
  const version = ++indexStatusFetchVersion.current;
  const missing = ids.filter(id => {
    const entry = indexStatusById[id];
    return !entry || entry.loadState === 'idle';
  });
  if (!missing.length) return;
  setIndexStatusById(previous => {
    const next = { ...previous };
    for (const id of missing) {
      if (!next[id] || next[id].loadState === 'idle') next[id] = { loadState: 'loading', api: null, error: null };
    }
    return next;
  });
  void (async () => {
    const results = await Promise.all(missing.map(async id => {
      try {
        const api = await knowledge.indexStatus(id);
        return { id, ok: true as const, api };
      } catch (error) {
        return { id, ok: false as const, error };
      }
    }));
    if (!mounted.current || version !== indexStatusFetchVersion.current) return;
    setIndexStatusById(previous => {
      const next = { ...previous };
      for (const result of results) {
        next[result.id] = result.ok
          ? { loadState: 'ready', api: result.api, error: null }
          : { loadState: 'error', api: null, error: result.error };
      }
      return next;
    });
  })();
  // intentionally omit indexStatusById from deps — seed only idle/missing ids for current page/detail
  // eslint-disable-next-line react-hooks/exhaustive-deps
 }, [pageItems.map(item => item.id).join('|'), activeId, namespace, indexStatusEpoch]);

 const selected = selectedIds.flatMap(id => {
  const constant = evergreenDramaMechanisms.find(item => item.id === id);
  if (constant) return [constant];
  const meme = catalog[id];
  const pick = meme && knowledgeMemeSelection(meme);
  return pick ? [pick] : [];
 });
 const invalidSelection = selectedIds.length !== selected.length;
 const modelInputBlocked = selectedIds.some(id => !evergreenDramaMechanisms.some(item => item.id === id) && (permissionBlocks.includes(id) || !catalog[id] || catalog[id].revision !== selectedRevisions.current[id] || catalog[id].modelInputPermission?.revision !== selectedPermissionRevisions.current[id] || !knowledgeMemeModelSelection(catalog[id])));
 let brief = `视觉风格 ${style}\n画面比例 ${ratio}\n写下故事想法后，可以在这里查看完整创作要求。`;
 let previewInvalid = false;
 try { if (idea.trim()) brief = buildDramaCreativeBrief({ idea: idea.trim(), memes: selected, durationSeconds: duration, audience: audience.trim(), visualStyle: style, aspectRatio: ratio }); }
 catch { brief = '创作要求过长或灵感已失效，请缩短故事想法、减少所选灵感，并核对有效期。'; previewInvalid = true; }

 const toggleSelection = (pick: DramaMemeSelection) => {
  setNotice('');
  if (!selectedIds.includes(pick.id) && selectedIds.length >= 3) { setNotice('一次最多选 3 个灵感，先移除一个再加入。'); return; }
  creativeVersion.current++;
  if (selectedIds.includes(pick.id)) delete selectedRevisions.current[pick.id];
  else if (pick.revision !== undefined) selectedRevisions.current[pick.id] = pick.revision;
  if (selectedIds.includes(pick.id)) delete selectedPermissionRevisions.current[pick.id];
  else selectedPermissionRevisions.current[pick.id] = catalog[pick.id]?.modelInputPermission?.revision ?? 0;
  setSelectedIds(previous => previous.includes(pick.id) ? previous.filter(id => id !== pick.id) : previous.length >= 3 ? previous : [...previous, pick.id]);
 };
 const review = async (meme: KnowledgeMeme, status: 'candidate' | 'verified' | 'archived') => {
  // PATCH success must not be painted as review/archive/restore failure if only list refresh fails.
  // Batch21: soft-archive success applies catalog archived (active list drops row); failure keeps list/catalog (no 假消失).
  // Batch31: restore (archived → candidate|verified) applies catalog restored; never fake-trigger reindex (B29 stub KEEP).
  if (busyRef.current) return;
  const isRestore = meme.status === 'archived' && status !== 'archived';
  busyRef.current = 'review'; readVersion.current++; setBusy('review'); setNotice('');
  try {
   const updated = await knowledge.review(meme, status);
   if (!mounted.current) return;
   if (status === 'archived') {
    const honesty = knowledgeManageListCatalogHonesty('soft-archive-success');
    if (honesty.applyCatalogArchived) setCatalog(previous => mergeKnowledgeCatalog(previous, [updated]));
    if (honesty.removeFromActiveList) {
     setSelectedIds(ids => ids.filter(id => id !== updated.id));
     if (filter !== 'archived') { detailFetchVersion.current++; setActiveId(null); setDetailLoadState('idle'); setDetailError(null); }
    }
    // Soft-archive ≠ hard delete success; do not call reindex.
   } else if (isRestore) {
    const honesty = knowledgeManageListCatalogHonesty('restore-success');
    if (!honesty.catalogUnchanged) setCatalog(previous => mergeKnowledgeCatalog(previous, [updated]));
    if (filter === 'archived') { detailFetchVersion.current++; setActiveId(null); setDetailLoadState('idle'); setDetailError(null); }
    // Restore clears permission+chunks on Track A; refresh index-status honestly — NEVER call knowledge.reindex (still not-implemented).
    setIndexStatusById(previous => ({ ...previous, [updated.id]: { loadState: 'loading', api: null, error: null } }));
    void knowledge.indexStatus(updated.id).then(api => {
     if (!mounted.current) return;
     setIndexStatusById(previous => ({ ...previous, [updated.id]: { loadState: 'ready', api, error: null } }));
    }).catch(error => {
     if (!mounted.current) return;
     setIndexStatusById(previous => ({ ...previous, [updated.id]: { loadState: 'error', api: null, error } }));
    });
   } else {
    setCatalog(previous => mergeKnowledgeCatalog(previous, [updated]));
   }
   try {
    const listed = await knowledge.list(queryRef.current);
    if (mounted.current) { receive(listed); setListError(null); setLoadState('ready'); }
   } catch {
    if (mounted.current) {
     setNotice(status === 'archived'
      ? knowledgeManageCopy.softArchiveListRefreshUncertain
      : isRestore
       ? knowledgeManageCopy.restoreListRefreshUncertain
       : knowledgeManageCopy.reviewListRefreshUncertain);
    }
   }
  } catch (error) {
   if (mounted.current) {
    if (status === 'archived') {
     // Soft-archive failure: list/catalog honesty = unchanged (Batch21); show failure copy, never fake-remove.
     const honesty = knowledgeManageListCatalogHonesty('soft-archive-failure');
     setNotice(knowledgeDeleteFailureMessage(error).message || honesty.note);
    } else if (isRestore) {
     // Restore failure: list/catalog unchanged; never claim fake reindex or restore success.
     const honesty = knowledgeManageListCatalogHonesty('restore-failure');
     setNotice(knowledgeRestoreFailureMessage(error).message || honesty.note);
    } else if (error instanceof OrafoApiError && [401, 403].includes(error.status)) setNotice(knowledgeManageCopy.uploadCertainForbidden);
    else setNotice('核验结果暂未确认，可重新读取后再操作。不要把这次当作已成功。');
   }
  } finally { busyRef.current = ''; if (mounted.current) setBusy(''); }
 };
 const create = async () => {
  if (!idea.trim() || busyRef.current) return;
  const version = creativeVersion.current;
  const revisions = { ...selectedRevisions.current };
  const permissionRevisions = { ...selectedPermissionRevisions.current };
  const scope = namespace;
  busyRef.current = 'create'; setBusy('create'); setNotice('');
  try {
   // Re-read the original selection, without silently substituting a newer source or grant.
   readVersion.current++;
   const latest = await Promise.all(selectedIds.map(async id => {
    const constant = evergreenDramaMechanisms.find(item => item.id === id);
    if (constant) return { id, constant };
    const current = await knowledge.get(id);
    return { id, current };
   }));
   if (!mounted.current || currentNamespace.current !== scope) return;
   if (version !== creativeVersion.current) {
    setNotice('创作要求或灵感选择已变化，最新输入保留。请核对后再编写。');
    return;
   }
   if (selectedIds.some(id => !evergreenDramaMechanisms.some(item => item.id === id)) && new KnowledgePermissionClient(scope).operations().some(op => op.state === 'pending' && selectedIds.includes(op.knowledgeId))) {
    setNotice('所选知识的原许可操作结果待核对，尚未创建。故事和选择保留，请在原卡查询原许可操作。');
    return;
   }
   setCatalog(previous => mergeKnowledgeCatalog(previous, latest.flatMap(item => item.current?.id === item.id ? [item.current] : [])));
   const checkedAt = Date.now();
   const picks: DramaMemeSelection[] = [];
   for (const item of latest) {
    if (item.constant) { picks.push(item.constant); continue; }
    const current = item.current!;
    const pick = knowledgeMemeModelSelection(current, checkedAt);
    if (current.id !== item.id || current.revision !== revisions[item.id] || current.modelInputPermission?.revision !== permissionRevisions[item.id] || !pick) {
     setNotice('所选知识或模型输入许可已变化、失效或尚未确认。故事和选择保留；请核对原卡片，移除后重新选入可用版本。');
     return;
    }
    picks.push(pick);
   }
   const prompt = buildDramaCreativeBrief({ idea: idea.trim(), memes: picks, durationSeconds: duration, audience: audience.trim(), visualStyle: style, aspectRatio: ratio });
   await onCreate({ title: idea.trim().split(/[，。！？\n]/)[0].slice(0, 24) || '短剧创作', prompt, kind: 'agent', style, ratio, duration, mode: 'general', paintFirst: false, explicit: true, hold: false, summary: '从故事与所选灵感编写短剧', notice: '已创建短剧项目，正在编写文字方案' });
  } catch { if (mounted.current && currentNamespace.current === scope) setNotice('创作要求保留在这里，暂时没有创建成功，可以重试。'); }
  finally { busyRef.current = ''; if (mounted.current) setBusy(''); }
 };

 const openDetail = useCallback(async (id: string) => {
  setActiveId(id);
  // Catalog hit: ready immediately — never paint empty-corpus for a missing detail pane.
  if (catalog[id]) {
   setDetailLoadState('ready');
   setDetailError(null);
   return;
  }
  const version = ++detailFetchVersion.current;
  setDetailLoadState('loading');
  setDetailError(null);
  try {
   const meme = await knowledge.get(id);
   if (!mounted.current || version !== detailFetchVersion.current) return;
   setCatalog(previous => mergeKnowledgeCatalog(previous, [meme]));
   setDetailLoadState('ready');
   setDetailError(null);
  } catch (error) {
   if (!mounted.current || version !== detailFetchVersion.current) return;
   setDetailError(error);
   const denied = error instanceof OrafoApiError && ([401, 403].includes(error.status) || error.code === 'forbidden' || error.code === 'unauthorized' || error.code === 'unauthenticated' || error.code === 'auth_scope_changed');
   if (denied) setDetailLoadState('no-permission');
   else if (error instanceof OrafoApiError && (error.status === 404 || error.code === 'not_found' || error.code === 'http_404')) setDetailLoadState('missing');
   else setDetailLoadState('error');
  }
 }, [catalog]);

 const clearDetail = useCallback(() => {
  detailFetchVersion.current++;
  setActiveId(null);
  setDetailLoadState('idle');
  setDetailError(null);
 }, []);

 const clientFiltersActive = !!(sourceFilter || observedAfter);
  const listSurface = knowledgeLibraryListSurface({ loadState, hasData: !!data, visibleCount: visible.length, query, filterAll: filter === 'all', filterArchived: filter === 'archived', clientFiltersActive, error: listError, responseCurrent: currentResponse });
  const searchBar = knowledgeListSearchBarSurface(listSurface);
  const indexVsListNote = knowledgeManageIndexVsListNote(listSurface.kind);
 const retrieveResponseCurrent = !retrieveResponse || normalizeRetrieveQuery(String(retrieveResponse.query ?? '')) === normalizeRetrieveQuery(retrieveQuery);
 const retrieveSurface = knowledgeRetrieveSurface({ query: retrieveQuery, loading: retrieveLoading, response: retrieveResponse, error: retrieveError, submitted: retrieveSubmitted, responseCurrent: retrieveResponseCurrent });
 const retrieveDeniedNote = knowledgeRetrieveDeniedNote(retrieveResponse?.deniedOrUnknownMatched);
 const retrieveIndexFailedNote = knowledgeRetrieveIndexFailedNote(retrieveResponse?.indexFailedMatched);
 const retrieveMatchStrategyNote = (retrieveSurface.kind === 'ok' || retrieveSurface.kind === 'no-hit' || retrieveSurface.kind === 'unavailable')
  ? knowledgeRetrieveMatchStrategyNote(retrieveResponse?.matchStrategy)
  : null;
 const softArchiveUi = knowledgeSoftArchiveSurface();
 // Batch31: Track A Batch17 CLEAR — restore/un-archive via PATCH status=candidate; never fake reindex.
 const restoreUi = knowledgeRestoreSurface();
 // Batch27: Track A Batch12 CLEAR — multi-lib selector entry is honestly not-implemented (never fake-enable).
 const librariesSurface = knowledgeLibrariesSelectorSurface({ loadState: 'idle' });
 // Batch29: Track A Batch14 CLEAR — reindex entry is honestly not-implemented (never fake-enable / fake-queue).
 const reindexSurface = knowledgeReindexEntrySurface({ loadState: 'idle' });
 // Batch30: Track A Batch15 CLEAR - chunks list/detail/preview honestly not-implemented (never invent rows / fake paging).
 const chunksSurface = knowledgeChunksListSurface({ loadState: 'idle' });
 const detailSurface = knowledgeDetailSurface({ activeId, meme: active, loadState: detailLoadState, error: detailError });
 const runRetrieve = async () => {
  const version = ++retrieveVersion.current;
  setRetrieveSubmitted(true);
  // Blank / overlong stay on the page. Do not POST them and do not paint a server invalid_argument.
  if (classifyRetrieveQuery(retrieveQuery)) {
   setRetrieveLoading(false);
   setRetrieveError(null);
   setRetrieveResponse(null);
   return;
  }
  setRetrieveLoading(true);
  setRetrieveError(null);
  setRetrieveResponse(null);
  try {
   const next = await knowledgeRetrieve.retrieve({ query: retrieveQuery, limit: 8 });
   if (!mounted.current || version !== retrieveVersion.current) return;
   setRetrieveResponse(next);
  } catch (error) {
   if (mounted.current && version === retrieveVersion.current) setRetrieveError(error);
  } finally {
   if (mounted.current && version === retrieveVersion.current) setRetrieveLoading(false);
  }
 };
 const sourceStatus = knowledgeSourceStatus(data, notice);
 const briefExpand = readExpandPresentation(briefOpen, { whenCollapsed: '查看完整创作要求', whenExpanded: '收起创作要求', });
 return <div className="knowledge-library knowledge-library-editorial">
  <header className="knowledge-heading"><div><h1>热梗知识库</h1><details className="knowledge-heading-tip"><summary>使用说明</summary><p>核验出处和时效。选最多 3 个梗，写成短剧。</p><p className="knowledge-entry-note" role="note">{knowledgeManageCopy.discoveryEntryNote}</p></details></div><FunctionHelp topic="knowledge" /><button type="button" className="knowledge-create-link" onClick={() => creativeRef.current?.scrollIntoView({ behavior: 'smooth', block: 'start' })}><Clapperboard size={17} />写短剧</button></header>
  <section className="knowledge-discovery" aria-label="热梗更新状态">
   <div className="knowledge-discovery-copy"><strong>热梗观察</strong><span>{data?.refresh.lastSuccessAt ? `最近成功检查 ${formatKnowledgeTime(data.refresh.lastSuccessAt)}` : '尚未完成来源检查'}</span><small>来源检查时间不代表梗的流行时间，发现后需核验。</small></div>
   <div className="knowledge-refresh-actions"><label className="knowledge-auto"><input type="checkbox" role="switch" checked={data?.automation.enabled ?? false} disabled={!!busy || !data || !canManage} onChange={event => { const enabled = event.target.checked; void perform('automation', () => knowledge.automation(enabled)); }} /><span>自动发现<small>每 {data?.automation.intervalMinutes ?? 30} 分钟</small></span></label><button type="button" className="secondary-button" disabled={!!busy || !canManage} onClick={() => void perform('refresh', knowledge.refresh)}><RefreshCw size={15} className={busy === 'refresh' || data?.refresh.state === 'running' ? 'knowledge-spinning' : ''} />{busy === 'refresh' || data?.refresh.state === 'running' ? '正在检查来源' : '检查新梗'}</button></div>
  </section>
  {data && <details className="knowledge-sources"><summary>来源与更新记录<ChevronRight size={14} /><span>{data.sources.length} 个来源{data.sources.some(source => source.lastError) ? ' · 部分暂不可用' : ''}</span></summary><div>{data.sources.map(source => <div className="knowledge-source-row" key={source.id}><span><strong>{source.title}</strong><small>{source.lastError ? '最近检查失败，保留已有记录' : source.lastSuccessAt ? `成功检查 ${formatKnowledgeTime(source.lastSuccessAt)}` : '还没有成功检查记录'}</small><small>{source.freshness === 'observed_only' ? '该来源未提供整体更新时间，仅记录访问时间' : source.freshness === 'stale' ? '来源内容已超出新鲜度窗口' : source.freshness === 'unavailable' ? '来源暂不可用' : source.sourceUpdatedAt ? `来源更新时间 ${formatKnowledgeTime(source.sourceUpdatedAt)}` : ''}</small></span><span>{source.enabled ? '已启用' : '未启用'}</span></div>)}{data.automation.nextRefreshAt && <p>下次计划检查 {formatKnowledgeTime(data.automation.nextRefreshAt)} · 服务运行期间执行</p>}{!canManage && <p>工作室管理员可以更新来源、导入和核验记录。</p>}</div></details>}
  <div className="knowledge-message" role="status" aria-live="polite">{sourceStatus.text}{sourceStatus.reread && <button type="button" className="knowledge-text-button" disabled={!!busy} onClick={() => void load()}>重新读取</button>}</div>
  <div className="knowledge-toolbar" data-search-state={searchBar.state}><label className="knowledge-search" data-search-state={searchBar.state}><Search size={16} /><input aria-label="搜索热梗、人物或剧情机制" placeholder="搜索梗、人物、剧情机制" value={query} onChange={event => setQuery(event.target.value)} />{query && <button type="button" aria-label="清除搜索" onClick={() => setQuery('')}><X size={15} /></button>}</label>{searchBar.note ? <p className="knowledge-search-honesty" role="status" data-search-state={searchBar.state}>{searchBar.note}</p> : null}{canManage && <button type="button" className="knowledge-text-button knowledge-upload-entry" aria-expanded={importOpen} onClick={() => { setEditing(null); setImportOpen(value => !value); }}><Plus size={16} />带来源导入</button>}</div>{canManage && <details className="knowledge-upload-tip"><summary>管理能力说明</summary><p className="knowledge-upload-unimplemented-note" role="note" data-manage-stub="dedicated-upload">{knowledgeUnimplementedManageNote('dedicated-upload')}</p><p className="knowledge-upload-unimplemented-note" role="note" data-manage-stub="hard-delete">{knowledgeUnimplementedManageNote('hard-delete')}</p><p className="knowledge-upload-unimplemented-note" role="note" data-manage-stub="multi-library">{knowledgeUnimplementedManageNote('multi-library')}</p><p className="knowledge-upload-unimplemented-note" role="note" data-manage-stub="document-reindex">{knowledgeUnimplementedManageNote('document-reindex')}</p><p className="knowledge-upload-unimplemented-note" role="note" data-manage-stub="document-chunks">{knowledgeUnimplementedManageNote('document-chunks')}</p></details>}
  <div className="knowledge-libraries-selector-honesty" data-libraries-kind={librariesSurface.kind} data-libraries-can-select={librariesSurface.canSelect ? 'true' : 'false'} role="status" aria-live="polite">
   <span className="knowledge-libraries-selector-label">{librariesSurface.title}</span>
   <p className="knowledge-libraries-selector-note">{librariesSurface.detail}</p>
   {/* Never render an enabled multi-lib <select> while kind is not-implemented / deny / load-error / empty. */}
   {librariesSurface.showSelector && librariesSurface.canSelect ? null : <button type="button" className="knowledge-text-button knowledge-libraries-selector-disabled" disabled aria-disabled="true" title={librariesSurface.detail}>切换知识库（未实现）</button>}
  </div>
  <div ref={editorRef}>{importOpen && <MemeImportForm key={editing?.id ?? 'new'} meme={editing ?? undefined} namespace={namespace} restored={editing ? undefined : restoredImport ?? undefined} onPendingChange={setRestoredImport} onClose={() => { setImportOpen(false); setEditing(null); }} onOperationStart={id => { creativeVersion.current++; setPermissionBlocks(ids => ids.includes(id) ? ids : [...ids, id]); }} onImported={async updated => { creativeVersion.current++; setPermissionBlocks(ids => ids.filter(id => id !== updated.id)); setCatalog(previous => mergeKnowledgeCatalog(previous, [updated])); setIndexStatusById(previous => ({ ...previous, [updated.id]: { loadState: 'idle', api: null, error: null } })); setIndexStatusEpoch(value => value + 1); setImportOpen(false); setEditing(null); /* Import success must not be painted as list failure if only list refresh fails (Batch13). */ try { const listed = await knowledge.list(queryRef.current); if (mounted.current) { receive(listed); setListError(null); setLoadState('ready'); setNotice(`${knowledgeManageCopy.importSaved} ${knowledgeManageCopy.ingestSavedNotIndexed}`); } } catch { if (mounted.current) setNotice(knowledgeManageCopy.importListRefreshUncertain); } }} />}</div>
  {data?.truncated && <p className="knowledge-range-note">当前批次返回 {data.items.length} 条匹配。{data.nextCursor ? '可继续读取下一批，更早资料尚未读完。' : pageCursor ? '已读到当前条件下的最后一批；不是空库，也不是检索无命中。' : '当前服务返回范围有限，请缩小检索条件。'}</p>}
  {(data?.refresh.state === 'failed' || data?.sources.some(source => source.lastError)) && <button type="button" className="knowledge-text-button" disabled={!!busy} onClick={() => void load()}>只读重查来源状态与原记录</button>}
  <div className="knowledge-filters" aria-label="热梗状态筛选">{filters.map(item => <button type="button" aria-pressed={filter === item.id} className={filter === item.id ? 'is-active' : ''} key={item.id} onClick={() => { setFilter(item.id); clearDetail(); }}>{item.label}</button>)}</div>
  <div className="knowledge-filters"><label>来源站点<select aria-label="筛选知识来源站点" value={sourceFilter} onChange={event => setSourceFilter(event.target.value)}><option value="">当前返回的全部来源</option>{sourceOptions.map(source => <option key={source} value={source}>{source}</option>)}</select></label><label>发现于此日期之后<input type="date" aria-label="筛选知识发现日期" value={observedAfter} onChange={event => setObservedAfter(event.target.value)} /></label><p role="status" data-results-count={listSurface.kind}>{listSurface.kind === 'stale' ? '上一批仍留在页面上，还不是这次搜索的条数' : `当前返回范围内 ${visible.length} 条匹配`}</p>{(sourceFilter || observedAfter) && <button type="button" onClick={() => { setSourceFilter(''); setObservedAfter(''); }}>清除来源与日期筛选</button>}</div>
  <div className={`knowledge-reading${active ? ' has-detail' : ''}`}>
   <section className="knowledge-results" aria-label="热梗列表" data-results-kind={listSurface.kind} aria-busy={loadState === 'loading' || listSurface.kind === 'stale'}>
    {listSurface.kind === 'stale' && visible.length > 0 ? <p className="knowledge-results-stale" role="status" data-kind="stale">{listSurface.title}。{listSurface.detail}</p> : null}
    {listSurface.kind === 'loading' ? <div className="knowledge-empty" data-kind="loading"><RefreshCw size={24} className="knowledge-spinning" /><h2>{listSurface.title}</h2></div> : listSurface.kind === 'load-error' || listSurface.kind === 'no-permission' ? <div className="knowledge-empty" data-kind={listSurface.kind} data-auth-branch={listSurface.kind === 'no-permission' ? (listSurface.authBranch ?? '') : undefined}><BookOpen size={26} /><h2>{listSurface.title}</h2><p>{listSurface.detail}</p>{indexVsListNote ? <p className="knowledge-index-vs-list" data-index-vs-list={listSurface.kind} role="note">{indexVsListNote}</p> : null}{listSurface.kind === 'load-error' && <button type="button" className="secondary-button" onClick={() => void load()}>重新读取</button>}</div> : listSurface.kind !== 'ready' && !(listSurface.kind === 'stale' && visible.length > 0) ? <div className="knowledge-empty" data-kind={listSurface.kind}><Search size={26} /><h2>{listSurface.title}</h2><p>{listSurface.detail}</p>{indexVsListNote ? <p className="knowledge-index-vs-list" data-index-vs-list={listSurface.kind} role="note">{indexVsListNote}</p> : null}{canManage && (listSurface.kind === 'empty' || listSurface.kind === 'filtered-empty') && <button type="button" className="secondary-button knowledge-empty-import" onClick={() => { setEditing(null); setImportOpen(true); }}>带来源导入</button>}</div> : pageItems.map(meme => { /* Batch32: index-status failed stays on the row; never collapse failed into an empty library. */
     const status = effectiveMemeStatus(meme);
     const indexStatus = resolveIndexStatus(meme.id, {
       importIntentPending: !!(restoredImport && restoredImport.id === meme.id),
       permissionOpPending: permissionBlocks.includes(meme.id),
       meme,
     });
     return <article key={meme.id} className={`knowledge-meme${activeId === meme.id ? ' is-selected' : ''}`} data-index-status={indexStatus.kind} data-index-status-source={indexStatus.source} data-index-status-fetch={indexStatus.fetchFailureKind ?? ''} data-client-pending={indexStatus.clientPending ? 'true' : 'false'}><button type="button" className="knowledge-meme-open" aria-expanded={activeId === meme.id} onClick={() => { if (activeId === meme.id) clearDetail(); else void openDetail(meme.id); }}><div><span className="knowledge-status" data-status={status}>{memeStatusNames[status]}</span><span className="knowledge-index-status" data-index-status={indexStatus.kind} data-index-status-source={indexStatus.source} data-index-status-fetch={indexStatus.fetchFailureKind ?? ''} data-client-pending={indexStatus.clientPending ? 'true' : 'false'} title={indexStatus.note}>{indexStatus.label}</span><span className="knowledge-meme-date">发现 {formatKnowledgeTime(meme.observedAt)}</span></div><h2>{meme.title}</h2><p>{meme.summary}</p><footer><span>{meme.tags.slice(0, 3).join(' · ') || meme.mechanism || '待补充剧情机制'}</span><ChevronRight size={16} /></footer></button><span className="knowledge-meme-use">{selectedIds.includes(meme.id) && <Check size={13} />}有效至 {formatKnowledgeTime(meme.expiresAt)}</span></article>;
    })}
   </section>
   {detailSurface.kind !== 'idle' && detailSurface.kind !== 'ready' && <aside className="knowledge-detail knowledge-detail-honesty" data-kind={detailSurface.kind} role="status" aria-live="polite"><div className="knowledge-detail-top"><span>条目详情</span><button type="button" aria-label="关闭梗详情" onClick={() => clearDetail()}><X size={18} /></button></div><h2>{detailSurface.title}</h2><p className="knowledge-detail-summary">{detailSurface.detail}</p>{detailSurface.kind === 'load-error' && activeId && <button type="button" className="secondary-button" onClick={() => void openDetail(activeId)}>重新读取</button>}</aside>}
   {active && <aside ref={detailRef} className="knowledge-detail" aria-label={`${active.title}的创作拆解`}><div className="knowledge-detail-top"><span>创作拆解</span><button type="button" aria-label="关闭梗详情" onClick={() => clearDetail()}><X size={18} /></button></div><span className="knowledge-status" data-status={effectiveMemeStatus(active)}>{memeStatusNames[effectiveMemeStatus(active)]}</span>{(() => { const indexStatus = resolveIndexStatus(active.id, { importIntentPending: !!(restoredImport && restoredImport.id === active.id), permissionOpPending: permissionBlocks.includes(active.id), meme: active }); return <span className="knowledge-index-status" data-index-status={indexStatus.kind} data-index-status-source={indexStatus.source} data-index-status-fetch={indexStatus.fetchFailureKind ?? ''} data-client-pending={indexStatus.clientPending ? 'true' : 'false'} title={indexStatus.note} role="status">{indexStatus.label}</span>; })()}<h2>{active.title}</h2><p className="knowledge-detail-summary">{active.summary}</p><dl className="knowledge-dates"><div><dt>首次发现</dt><dd>{formatKnowledgeTime(active.observedAt)}</dd></div>{active.lastObservedAt && <div><dt>最近发现</dt><dd>{formatKnowledgeTime(active.lastObservedAt)}</dd></div>}<div><dt>核验</dt><dd>{formatKnowledgeTime(active.verifiedAt)}</dd></div><div><dt>有效至</dt><dd>{formatKnowledgeTime(active.expiresAt)}</dd></div></dl><DetailPart title="剧情机制" values={active.mechanism ? [active.mechanism] : []} /><DetailPart title="适合什么人物" values={active.characters} /><DetailPart title="怎么写进短剧" values={active.uses} /><DetailPart title="使用前想一想" values={active.pitfalls} /><section className="knowledge-detail-part"><h3>原始出处</h3>{(() => { const citation = knowledgeCitationSurface(active.sources); if (citation.kind === 'missing') return <p data-citation-kind="missing">{citation.message}</p>; if (citation.kind === 'link-unavailable') return <p data-citation-kind="link-unavailable">{citation.message}</p>; return active.sources.map((source, index) => { const url = safeKnowledgeSourceUrl(source.url); return <div className="knowledge-source-citation" key={`${source.url}-${index}`} data-citation-kind={url ? 'ready' : 'link-unavailable'}>{url ? <a href={url} target="_blank" rel="noopener noreferrer">{source.title || new URL(url).hostname}<ExternalLink size={12} /></a> : <span>{knowledgeCitationCopy.linkUnavailable}</span>}<small>发布 {formatKnowledgeTime(source.publishedAt)} · 检查 {formatKnowledgeTime(source.checkedAt)}</small></div>; }); })()}</section>{effectiveMemeStatus(active) === 'candidate' && <p className="knowledge-detail-note">这是待核验材料，可以阅读、暂存选择和预览创作要求。用于生成前须先核验，并由维护者单独确认模型输入许可。</p>}<KnowledgeModelInput key={namespace + ":" + active.id} meme={active} namespace={namespace} canManage={canManage} indexBadge={resolveIndexStatus(active.id, { importIntentPending: !!(restoredImport && restoredImport.id === active.id), permissionOpPending: permissionBlocks.includes(active.id), meme: active })} onOperationStart={() => { creativeVersion.current++; setPermissionBlocks(ids => ids.includes(active.id) ? ids : [...ids, active.id]); }} onUpdated={updated => { creativeVersion.current++; setPermissionBlocks(ids => ids.filter(id => id !== updated.id)); setCatalog(previous => mergeKnowledgeCatalog(previous, [updated])); setIndexStatusById(previous => ({ ...previous, [updated.id]: { loadState: 'loading', api: null, error: null } })); void knowledge.indexStatus(updated.id).then(api => { if (!mounted.current) return; setIndexStatusById(previous => ({ ...previous, [updated.id]: { loadState: 'ready', api, error: null } })); }).catch(error => { if (!mounted.current) return; setIndexStatusById(previous => ({ ...previous, [updated.id]: { loadState: 'error', api: null, error } })); }); }} />{canManage && active.status !== 'archived' && <p className="knowledge-detail-note knowledge-soft-archive-note" data-soft-archive-mode={softArchiveUi.mode} role="note">{softArchiveUi.note}</p>}{canManage && active.status === 'archived' && <p className="knowledge-detail-note knowledge-restore-note" data-restore-mode={restoreUi.mode} data-restore-can-submit={restoreUi.canSubmit ? 'true' : 'false'} role="note">{restoreUi.note} {restoreUi.noFakeReindexNote}</p>}<p className="knowledge-detail-note knowledge-detail-empty-honesty" role="note">{knowledgeManageCopy.detailEmptyPartsNote}</p><div className="knowledge-detail-actions"><button type="button" className="primary-button" disabled={!knowledgeMemeSelection(active) || !!busy} onClick={() => { const pick = knowledgeMemeSelection(active); if (pick) toggleSelection(pick); }}>{selectedIds.includes(active.id) ? <><Check size={15} />已加入 · 点击移除</> : <><Plus size={15} />加入短剧灵感</>}</button>{canManage && active.status !== 'archived' && <button type="button" className="secondary-button" disabled={!!busy} onClick={() => { setEditing(active); setImportOpen(true); }}>完善拆解与核验</button>}{canManage && active.status === 'verified' && <button type="button" className="knowledge-text-button" disabled={!!busy} onClick={() => void review(active, 'candidate')}>退回待核验</button>}{canManage && active.status !== 'archived' && (softArchiveUi.canSubmit ? <button type="button" className="knowledge-text-button" disabled={!!busy} onClick={() => void review(active, 'archived')}>{softArchiveUi.buttonLabel}</button> : <button type="button" className="knowledge-text-button knowledge-soft-archive-placeholder" disabled aria-disabled="true" title={softArchiveUi.waitingLabel}>{softArchiveUi.buttonLabel}</button>)}{canManage && active.status === 'archived' && restoreUi.canSubmit && <button type="button" className="knowledge-text-button knowledge-restore-entry" data-restore-target={restoreUi.targetStatus} disabled={!!busy} onClick={() => void review(active, restoreUi.targetStatus)} title={restoreUi.noFakeReindexNote}>{restoreUi.buttonLabel}</button>}{canManage && active.status !== 'archived' && <span className="knowledge-reindex-entry-honesty" data-reindex-kind={reindexSurface.kind} data-reindex-can-submit={reindexSurface.canSubmit ? 'true' : 'false'} role="status"><button type="button" className="knowledge-text-button knowledge-reindex-entry-disabled" disabled aria-disabled="true" title={reindexSurface.detail}>{reindexSurface.buttonLabel}</button></span>}{canManage && <span className="knowledge-chunks-entry-honesty" data-chunks-kind={chunksSurface.kind} data-chunks-can-browse={chunksSurface.canBrowse ? 'true' : 'false'} data-chunks-can-page={chunksSurface.canPage ? 'true' : 'false'} role="status"><button type="button" className="knowledge-text-button knowledge-chunks-entry-disabled" disabled aria-disabled="true" title={chunksSurface.detail}>{chunksSurface.buttonLabel}</button><button type="button" className="knowledge-text-button knowledge-chunks-preview-disabled" disabled aria-disabled="true" title={chunksSurface.detail}>{chunksSurface.previewLabel}</button></span>}{/* Batch31: restore never calls knowledge.reindex; restore success != fake reindex queue (B29 stub KEEP). */}
{/* Batch30: never render invented chunk rows or fake paging controls while Track A chunks stub remains not-implemented. */}</div></aside>}
  </div>
  {!!visible.length && <nav className="knowledge-filters" aria-label="知识结果分页"><button type="button" disabled={currentPage <= 1} onClick={() => setResultPage(currentPage - 1)}>上一页</button><span role="status">本批第 {currentPage} / {totalPages} 页 · 每页24条</span><button type="button" disabled={currentPage >= totalPages} onClick={() => setResultPage(currentPage + 1)}>下一页</button></nav>}
  <nav className="knowledge-filters" aria-label="服务端知识批次"><button type="button" disabled={!previousPages.length || loadState==='loading' || !currentResponse} onClick={() => setPagePosition({binding:pageBinding,cursor:previousPages.at(-1)??'',previous:previousPages.slice(0,-1)})}>读取上一批知识</button><span role="status">当前第 {previousPages.length+1} 批 · 原搜索条件不变{!currentResponse&&' · 正在核对本批，先保留上次结果'}</span><button type="button" disabled={!data?.nextCursor || loadState==='loading'||!currentResponse} onClick={() => { if(data?.nextCursor) setPagePosition({binding:pageBinding,cursor:data.nextCursor,previous:[...previousPages,pageCursor]}); }}>继续读取下一批知识</button>{pageCursor && <button type="button" onClick={() => setPagePosition({binding:pageBinding,cursor:'',previous:[]})}>从第一页重新读取</button>}</nav>
  <section className="knowledge-retrieve-panel" aria-label="知识检索对话">
   <header><span><Search size={18} /><h2>知识检索</h2></span><small>关键词检索替身（local_keyword_standin）· 不是向量检索 · 仅返回当前允许模型输入的片段 · 无用途切换</small></header>
   <form className="knowledge-retrieve-form" onSubmit={event => { event.preventDefault(); void runRetrieve(); }}>
    <label className="knowledge-search knowledge-retrieve-search" data-search-state={retrieveSurface.kind} data-auth-branch={retrieveSurface.authBranch ?? ''}><Search size={16} /><input aria-label="检索知识库问题" placeholder="例如：职场信息差怎么写进短剧" value={retrieveQuery} maxLength={200} onChange={event => { setRetrieveQuery(event.target.value); if (retrieveSubmitted) setRetrieveError(null); }} />{retrieveQuery && <button type="button" aria-label="清除检索内容" onClick={() => { setRetrieveQuery(''); setRetrieveSubmitted(false); setRetrieveResponse(null); setRetrieveError(null); }}><X size={15} /></button>}</label>
    <button type="submit" className="primary-button" disabled={retrieveLoading || !retrieveQuery.trim()}>{retrieveLoading ? '正在检索' : '检索'}</button>
   </form>
   <details className="knowledge-retrieve-purpose-tip"><summary>检索用途说明</summary><p className="knowledge-retrieve-purpose-note">{knowledgeRetrieveCopy.purposeFixedNote}</p></details>
   <div className={`knowledge-retrieve-status is-${retrieveSurface.kind}`} role="status" aria-live="polite" data-model-input-succeeded={retrieveSurface.modelInputSucceeded ? 'true' : 'false'} data-retrieve-kind={retrieveSurface.kind} data-retrieve-contract={knowledgeRetrieveContractAttr(retrieveSurface.kind)} data-empty-distinction={retrieveSurface.kind === 'no-hit' ? 'no_hit' : retrieveSurface.kind === 'unavailable' ? 'unavailable' : undefined}>
    <p>{retrieveSurface.message}</p>{retrieveSurface.authBranch === 'unauthenticated' ? <p data-auth-branch="unauthenticated">{knowledgeRetrieveCopy.unauthenticatedBranch}</p> : null}{retrieveSurface.authBranch === 'forbidden' ? <p data-auth-branch="forbidden">{knowledgeRetrieveCopy.forbiddenBranch}</p> : null}
    {retrieveSurface.showRetry && <button type="button" className="knowledge-text-button" disabled={retrieveLoading} onClick={() => void runRetrieve()}>重新检索</button>}
   </div>
   {retrieveMatchStrategyNote && <p className="knowledge-retrieve-match-strategy" role="note">{retrieveMatchStrategyNote}</p>}
   {retrieveSurface.showHits && retrieveResponse?.hits?.length ? <><p className="knowledge-retrieve-citation-note" role="note" data-citation-kind="fragment">{knowledgeCitationCopy.retrieveHitFragmentNote}</p><ul className="knowledge-retrieve-hits">{retrieveResponse.hits.map((hit: KnowledgeRetrieveHit) => { const hitCitation = knowledgeRetrieveCitationChipSurface(hit, { activeId, detailLoadState }); return <li key={hit.chunkId} data-citation-kind={hitCitation.kind}><header><span>{hit.field}</span><small>相关度 {hit.score}</small></header><p>{hit.text}</p><footer>{hitCitation.message ? <span className={hitCitation.kind === 'incomplete-reference' ? 'knowledge-retrieve-incomplete-citation' : 'knowledge-retrieve-citation-chip-status'} role="status" data-citation-kind={hitCitation.kind}>{hitCitation.message}</span> : null}{hitCitation.showOpenButton ? <button type="button" className="knowledge-text-button" data-citation-open={hitCitation.kind} onClick={() => void openDetail(hit.reference.knowledgeId)}>{hitCitation.kind === 'open-unavailable' ? '重试打开原条目' : hitCitation.kind === 'opened' ? '查看原条目' : '打开原条目'}</button> : null}</footer></li>; })}</ul>{retrieveDeniedNote && <p className="knowledge-retrieve-denied" role="status">{retrieveDeniedNote}</p>}{retrieveIndexFailedNote && <p className="knowledge-retrieve-index-failed" role="status">{retrieveIndexFailedNote}</p>}</> : null}
   {!retrieveSurface.showHits && retrieveIndexFailedNote ? <p className="knowledge-retrieve-index-failed" role="status">{retrieveIndexFailedNote}</p> : null}
  </section>
  <section className="knowledge-evergreen"><header><h2>常青创作机制</h2><span>公开简介里反复出现的写法，不代表热度或完播率</span></header><div>{evergreenDramaMechanisms.map(item => <button type="button" key={item.id} aria-pressed={selectedIds.includes(item.id)} onClick={() => toggleSelection(item)}><span className="knowledge-evergreen-icon">{selectedIds.includes(item.id) ? <Check size={16} /> : <Plus size={16} />}</span><span><strong>{item.title}</strong><small>{item.mechanism}</small></span></button>)}</div></section>
  <section className="knowledge-creative" ref={creativeRef} aria-label="短剧创作要求"><header><span><Clapperboard size={19} /><h2>编写短剧</h2></span><FunctionHelp topic="knowledge" /><small>最多选 3 个灵感</small></header><div className="knowledge-chosen">{selectedIds.length ? selectedIds.map(id => { const pick = selected.find(item => item.id === id); const previous = catalog[id]; return <button type="button" key={id} onClick={() => { creativeVersion.current++; delete selectedRevisions.current[id]; setSelectedIds(ids => ids.filter(value => value !== id)); }}>{pick?.title || previous?.title || '已失效灵感'}{pick?.status === 'candidate' ? ' · 待核验' : !pick ? ' · 请移除' : ''}<X size={13} /></button>; }) : <p>可以加入上面的梗或机制，也可以直接写下原创故事。</p>}</div><label className="knowledge-idea-label">故事想法<textarea value={idea} maxLength={1600} onChange={event => { creativeVersion.current++; setIdea(event.target.value); }} placeholder="例如，一位总替同事收拾烂摊子的新人，发现今天全公司都在等他犯错……" /></label><div className="knowledge-creative-options"><label>单集时长<select value={duration} onChange={event => { creativeVersion.current++; setDuration(Number(event.target.value) as 30 | 60 | 90); }}><option value={30}>30 秒</option><option value={60}>60 秒</option><option value={90}>90 秒</option></select></label><label>想给谁看<input value={audience} maxLength={100} onChange={event => { creativeVersion.current++; setAudience(event.target.value); }} placeholder="如 职场新人、悬疑爱好者" /></label></div><div className="knowledge-creative-options"><label>视觉风格<select aria-label="知识库视觉风格" value={style} onChange={event => { creativeVersion.current++; setStyle(event.target.value); }}>{visualStyles.map(value => <option key={value} value={value}>{value}</option>)}</select></label><label>画面比例<select aria-label="知识库画面比例" value={ratio} onChange={event => { creativeVersion.current++; setRatio(event.target.value); }}><option value="9:16">9:16 · 竖屏</option><option value="16:9">16:9 · 横屏</option><option value="1:1">1:1 · 方形</option><option value="2.35:1">2.35:1 · 宽银幕</option></select></label></div>{(previewInvalid || invalidSelection || modelInputBlocked) && <p className="knowledge-creative-error" role="alert">{previewInvalid ? brief : invalidSelection ? '有灵感已过期或归档，请从上方移除后再编写。' : '所选知识须已核验、模型输入许可仍有效且与选入版本一致。故事和选择保留；请在原知识卡核对许可或移除后重新选入。'}</p>}<details open={briefExpand.panelExpanded} className="knowledge-brief-preview" aria-expanded={briefExpand.ariaExpanded} onToggle={event => setBriefOpen(event.currentTarget.open)}><summary>{briefExpand.stateCopy}<ChevronRight size={14} /></summary><pre>{brief}</pre><button type="button" className="knowledge-text-button" disabled={!idea.trim() || previewInvalid || invalidSelection} onClick={async () => { try { await navigator.clipboard.writeText(brief); setNotice('创作要求已复制。'); } catch { setNotice('无法访问剪贴板，可以选中上方创作要求复制。'); } }}><Copy size={14} />复制创作要求</button></details><footer><details className="knowledge-create-tip"><summary>创作说明</summary><p>点击后创建新项目并生成文字方案。画面、视频与配音由你在画布中继续制作。</p></details><button type="button" className="primary-button" disabled={!idea.trim() || !!busy || invalidSelection || modelInputBlocked || previewInvalid} onClick={() => void create()}>{busy === 'create' ? '正在准备短剧' : '用这些灵感编写短剧'}</button></footer></section>
 </div>;
}

function DetailPart({ title, values }: { title: string; values: string[] }) {
 return <section className="knowledge-detail-part"><h3>{title}</h3>{values.length ? <ul>{values.map((value, index) => <li key={index}>{value}</li>)}</ul> : <p>待补充</p>}</section>;
}

function dateLocal(value: Date) { return new Date(value.getTime() - value.getTimezoneOffset() * 60_000).toISOString().slice(0, 16); }

export function KnowledgeModelInput({ meme, namespace, canManage, onUpdated, onOperationStart, indexBadge }: { meme: KnowledgeMeme; namespace: string; canManage: boolean; onUpdated: (value: KnowledgeMeme) => void; onOperationStart?: () => void; indexBadge?: KnowledgeManageIndexStatusBadge | null }) {
 const identity = useRef(namespace); identity.current = namespace;
 const alive = useRef(true), epoch = useRef(0), lock = useRef(false);
 const client = useMemo(() => new KnowledgePermissionClient(namespace, { current: () => alive.current ? identity.current : '' }), [namespace]);
 const activeClient = useRef(client), baseline = useRef('');
 const [basis, setBasis] = useState(''), [until, setUntil] = useState(() => dateLocal(new Date(meme.expiresAt))), [confirmed, setConfirmed] = useState(false);
 const [operations, setOperations] = useState<KnowledgePermissionOperation[]>([]), [busy, setBusy] = useState(false), [error, setError] = useState(''), [grantProgress, setGrantProgress] = useState(() => knowledgeGrantIngestProgress({ phase: 'idle' })), [denied, setDenied] = useState(false);
 const callbacks = useRef(onUpdated); callbacks.current = onUpdated;
 useHelpPreservedOperation(() => { alive.current = false; epoch.current++; });
 useEffect(() => { alive.current = true; if (activeClient.current !== client) { activeClient.current = client; epoch.current++; setBasis(''); setConfirmed(false); setOperations([]); setError(''); setGrantProgress(knowledgeGrantIngestProgress({ phase: 'idle' })); setDenied(false); } try { setOperations(client.operations()); } catch (error) { setError(error instanceof Error ? error.message : '原许可记录暂不可读。'); } }, [client]);
 useEffect(() => { const key = `${namespace}:${meme.id}:${meme.revision}:${meme.modelInputPermission?.revision ?? 0}`; if (baseline.current === key) return; baseline.current = key; setConfirmed(false); }, [namespace, meme.id, meme.revision, meme.modelInputPermission?.revision]);
 const status = knowledgePermissionState(meme), permission = meme.modelInputPermission;
 const statusName = status === 'allowed' && permission?.validUntil && Date.parse(permission.validUntil) <= Date.now() ? '模型输入许可已过期' : { allowed: '已允许模型输入', revoked: '模型输入许可已撤回', unknown: '模型输入许可未确认' }[status];
 const pending = operations.some(op => op.state === 'pending');
 const visibleOperations = knowledgePermissionOperationsForCard(operations, meme.id);
 async function perform(intent: 'grant' | 'withdraw' | 'recover', operation: () => Promise<{ action?: string }>) {
  if (lock.current) return;
  lock.current = true; setBusy(true); setError(''); setGrantProgress(knowledgeGrantIngestProgress({ phase: 'loading' })); const token = epoch.current;
  onOperationStart?.();
  try {
   const receipt = await operation();
   if (!alive.current || activeClient.current !== client || token !== epoch.current) return;
   let updated: KnowledgeMeme;
   try { updated = await knowledge.get(meme.id); }
   catch {
    if (alive.current && activeClient.current === client && token === epoch.current) setGrantProgress(knowledgeGrantIngestProgress({ phase: 'card-reread-uncertain' }));
    return;
   }
   if (!alive.current || activeClient.current !== client || token !== epoch.current) return;
   callbacks.current(updated); setConfirmed(false);
   const action = receipt?.action === 'withdraw' || (receipt?.action !== 'grant' && intent === 'withdraw') ? 'withdraw' : 'grant';
   setGrantProgress(knowledgeGrantIngestProgress({ phase: action === 'withdraw' ? 'withdraw-accepted' : 'grant-accepted' }));
  } catch (error) {
   if (alive.current && activeClient.current === client && token === epoch.current) {
    if (error instanceof OrafoApiError && ([401, 403].includes(error.status) || error.code === 'auth_scope_changed')) { setDenied(true); setBasis(''); setConfirmed(false); }
    setGrantProgress(knowledgeGrantIngestFailure(error));
   }
  } finally { if (alive.current && activeClient.current === client && token === epoch.current) { setBusy(false); try { setOperations(client.operations()); } catch (error) { setError(error instanceof Error ? error.message : '原许可记录暂不可读。'); } } lock.current = false; }
 }
 return <section className="knowledge-model-input" aria-label="知识模型输入许可">
  <h3>模型输入许可</h3><p role="status">{statusName} · 许可修订 {permission?.revision ?? 0}</p>{(() => { const indexStatus = knowledgeManageModelInputIndexBadge({ permissionOpPending: pending, badge: indexBadge }); return <p className="knowledge-index-status knowledge-index-status-model-input" data-index-status={indexStatus.kind} data-index-status-source={indexStatus.source} data-index-status-fetch={indexStatus.fetchFailureKind ?? ''} data-client-pending={indexStatus.clientPending ? 'true' : 'false'} role="status">{indexStatus.label} — {indexStatus.note}</p>; })()}<p className="knowledge-detail-note">人工核验与模型输入许可分别确认。这里只声明本条整理内容能否送入模型；不证明链接网页已读取，也不授予改编、音乐或发布权。</p>
  {permission?.basis && <p style={{ whiteSpace: 'pre-wrap', overflowWrap: 'anywhere' }}>许可依据：{permission.basis}</p>}{permission?.validUntil && <p>许可有效至 {formatKnowledgeTime(permission.validUntil)}</p>}
  {canManage && <details><summary>维护这条知识的模型输入许可</summary><FunctionHelp topic="knowledge" />{error && <p role="alert">{error}</p>}{grantProgress.message ? <p className="knowledge-ingest-progress" role={grantProgress.failed ? 'alert' : 'status'} data-grant-ingest-phase={grantProgress.phase} data-grant-ingest-failed={grantProgress.failed ? 'true' : 'false'} data-grant-ingest-sent={grantProgress.sent ? 'true' : 'false'} data-grant-ingest-queue="false" data-grant-ingest-file-upload="false" data-grant-ingest-ready="false">{grantProgress.message}</p> : null}
   <fieldset disabled={busy || denied || pending} style={{ minWidth: 0 }}><label className="knowledge-idea-label">许可依据<textarea aria-label="知识模型输入许可依据" value={basis} maxLength={1000} rows={3} onChange={event => { setBasis(event.target.value); setConfirmed(false); }} /></label><label className="knowledge-idea-label">许可有效至<input aria-label="知识模型输入许可有效期" type="datetime-local" value={until} max={dateLocal(new Date(meme.expiresAt))} onChange={event => { setUntil(event.target.value); setConfirmed(false); }} /></label><label className="knowledge-review-check"><input type="checkbox" checked={confirmed} onChange={event => setConfirmed(event.target.checked)} />我已核对当前条目与模型输入许可依据</label><div className="knowledge-detail-actions"><button type="button" disabled={!confirmed || !basis.trim() || !until || effectiveMemeStatus(meme) !== 'verified'} onClick={() => void perform('grant', () => client.command(meme, 'grant', { basis, validUntil: new Date(until).toISOString() }))}>允许本条模型输入</button><button type="button" disabled={!confirmed} onClick={() => void perform('withdraw', () => client.command(meme, 'withdraw'))}>撤回模型输入许可</button></div></fieldset>
   <details open={pending}><summary>原许可操作记录 · {visibleOperations.length} 项</summary><ul>{visibleOperations.map(op => <li key={op.commandId} style={{ overflowWrap: 'anywhere' }}><p>{op.action === 'grant' ? '允许模型输入' : '撤回许可'} · {op.state === 'pending' ? '结果待核对' : op.state === 'accepted' ? '已记录' : '已拒绝'}<br />{op.commandId}{op.knowledgeId !== meme.id && <><br />其他知识卡的未决原操作：{op.knowledgeId}</>}</p><button type="button" disabled={busy || denied} onClick={() => void perform('recover', () => client.recover(op))}>查询此原许可操作</button></li>)}</ul></details>
  </details>}
 </section>;
}

function MemeImportForm({ meme, namespace, restored, onPendingChange, onClose, onImported, onOperationStart }: { meme?: KnowledgeMeme; namespace: string; restored?: MemeImport; onPendingChange: (content: MemeImport | null) => void; onClose: () => void; onImported: (updated: KnowledgeMeme) => Promise<void>; onOperationStart?: (id: string) => void }) {
 const initial = restored ?? meme;
 const intents = createKnowledgeImportIntents(namespace, knowledgeImportSessionStorage());
 const [fields, setFields] = useState(() => ({ title: initial?.title ?? '', summary: initial?.summary ?? '', source: initial?.sources.map(item => item.url).join('\n') ?? '', mechanism: initial?.mechanism ?? '', characters: knowledgeSingleLineList(initial?.characters ?? []), uses: initial?.uses.join('\n') ?? '', pitfalls: initial?.pitfalls.join('\n') ?? '', tags: knowledgeSingleLineList(initial?.tags ?? []), observedAt: dateLocal(new Date(initial?.observedAt ?? Date.now())), expiresAt: dateLocal(new Date(initial?.expiresAt ?? Date.now() + 7 * 86400_000)) }));
 const [frozen, setFrozen] = useState<{ content: MemeImport; status: 'candidate' | 'verified' } | null>(() => restored ? { content: restored, status: 'candidate' } : null);
 const [checked, setChecked] = useState(false);
 const importSaveIntent = frozen?.status ?? (meme && checked ? 'verified' : 'candidate');
 const [busy, setBusy] = useState(false);
 const [ingestPhase, setIngestPhase] = useState<KnowledgeIngestUploadPhase>(restored ? 'stale' : 'idle');
 const [ingestDetail, setIngestDetail] = useState(restored ? '已恢复上次未确认的导入。内容与编号保持原样，请先核对保存记录。' : '');
 const [ingestFailureKind, setIngestFailureKind] = useState<KnowledgeManageFailureKind | null>(null);
 const showIngest = (phase: KnowledgeIngestUploadPhase, detail = '', failureKind: KnowledgeManageFailureKind | null = null) => { setIngestPhase(phase); setIngestDetail(detail); setIngestFailureKind(failureKind); };
 const lock = useRef(false);
 const set = (key: keyof typeof fields, value: string) => { setFields(previous => ({ ...previous, [key]: value })); setChecked(false); };
 const submit = async (event: FormEvent) => {
  event.preventDefault();
  if (lock.current) return;
  const sourceUrls = fields.source.split('\n').map(value => value.trim()).filter(Boolean);
  const preserveDate = (value: string, original?: string) => original && value === dateLocal(new Date(original)) ? original : new Date(value).toISOString();
  if (!Number.isFinite(Date.parse(fields.observedAt)) || !Number.isFinite(Date.parse(fields.expiresAt))) { showIngest('empty', '请填写完整的发现时间和有效期。'); return; }
  const content: MemeImport = frozen?.content ?? { id: meme?.id ?? crypto.randomUUID(), title: fields.title.trim(), summary: fields.summary.trim(), mechanism: fields.mechanism.trim(), characters: parseKnowledgeSingleLineList(fields.characters), uses: lines(fields.uses), pitfalls: lines(fields.pitfalls), tags: parseKnowledgeSingleLineList(fields.tags), observedAt: preserveDate(fields.observedAt, meme?.observedAt), expiresAt: preserveDate(fields.expiresAt, meme?.expiresAt), sources: sourceUrls.map(url => { const original = meme?.sources.find(item => item.url === url); return { title: original?.title ?? '用户提供的出处', url, ...(original?.publishedAt ? { publishedAt: original.publishedAt } : {}) }; }) };
  const validation = validateKnowledgeInput(content, Date.now(), meme?.lastObservedAt);
  if (validation) { showIngest('empty', validation); return; }
  const status = frozen?.status ?? (meme && checked ? 'verified' : 'candidate');
  if (status === 'verified' && (!content.mechanism || !content.uses.length || !content.pitfalls.length || Date.parse(content.expiresAt) <= Date.now())) { showIngest('empty', '核验前请补充剧情机制、用法和避坑，并更新有效期。'); return; }
  if (!meme) {
   if (!intents.save(content)) { showIngest('session-blocked'); return; }
   onPendingChange(content);
  }
  lock.current = true; setBusy(true); setFrozen({ content, status }); showIngest('loading');
  onOperationStart?.(content.id);
  try {
   const updated = meme ? await knowledge.review(meme, status, content) : await knowledge.import(content);
   if (!meme) { intents.clear(content.id); onPendingChange(null); }
   await onImported(updated);
  } catch (error) {
   // Batch17: edit/rename path must not reuse import-success wording or paint fake save success.
   const failure = meme ? knowledgeRenameFailureMessage(error) : knowledgeUploadFailureMessage(error);
   const phase = knowledgeIngestUploadPhaseFromFailure(failure);
   if (isCertainKnowledgeRejection(error)) {
    if (!meme) { intents.clear(content.id); onPendingChange(null); }
    setFrozen(null);
    showIngest(phase, failure.message, failure.kind);
   } else showIngest(phase, failure.message, failure.kind);
  } finally { lock.current = false; setBusy(false); }
 };
 const progress = knowledgeIngestUploadProgress({ phase: ingestPhase, detail: ingestDetail, failureKind: ingestFailureKind });
 return <form className="knowledge-import" onSubmit={event => void submit(event)}>
  <header><h2>{meme ? '完善拆解与核验' : '带来源导入'}</h2><FunctionHelp topic="knowledge" /><button type="button" aria-label="关闭编辑表单" disabled={busy} onClick={onClose}><X size={18} /></button></header>
  <p>{meme ? '先打开出处核对内容与时间，把热点整理成能演出来的情节。保存拆解会退回待核验；勾选核对后可保存并核验。' : '先收录为待核验。出处、剧情机制、用法和避坑会一起保存。'}有效期最长为最近一次真实发现后的 7 天。</p>
  {meme && <div className="knowledge-editor-links">{meme.sources.map((source, index) => { const url = safeKnowledgeSourceUrl(source.url); return url ? <a key={index} href={url} target="_blank" rel="noopener noreferrer">{source.title || '查看出处'}<ExternalLink size={12} /></a> : null; })}</div>}
  <fieldset disabled={!!frozen || busy}>
   <label>梗的名称<input required={knowledgeImportRequiredMark('title', importSaveIntent)} maxLength={120} value={fields.title} onChange={event => set('title', event.target.value)} /></label>
   <label>出处链接 · 每行一个，最多 8 个<textarea required={knowledgeImportRequiredMark('source', importSaveIntent)} maxLength={16500} value={fields.source} onChange={event => set('source', event.target.value)} placeholder="https://" /></label>
   <label>内容简述<textarea required={knowledgeImportRequiredMark('summary', importSaveIntent)} maxLength={2000} value={fields.summary} onChange={event => set('summary', event.target.value)} /></label>
   <div className="knowledge-import-grid"><label>{meme ? '首次发现时间' : '发现时间'}<input required={knowledgeImportRequiredMark('observedAt', importSaveIntent)} readOnly={!!meme} type="datetime-local" value={fields.observedAt} onChange={event => set('observedAt', event.target.value)} /></label><label>有效至<input required={knowledgeImportRequiredMark('expiresAt', importSaveIntent)} type="datetime-local" value={fields.expiresAt} onChange={event => set('expiresAt', event.target.value)} /></label></div>
   <label>剧情机制 · 最多 1000 字<textarea required={knowledgeImportRequiredMark('mechanism', importSaveIntent)} maxLength={1000} value={fields.mechanism} onChange={event => set('mechanism', event.target.value)} placeholder="它通过什么信息差、人物欲望或反转让人想看下去？" /></label>
   <div className="knowledge-import-grid"><label>适用人物<input maxLength={2000} value={fields.characters} onChange={event => set('characters', event.target.value)} placeholder="用逗号或换行分隔" /></label><label>标签<input maxLength={1000} value={fields.tags} onChange={event => set('tags', event.target.value)} placeholder="如 职场、反差、家庭" /></label></div>
   <label>短剧用法 · 每行一项，最多 16 项<textarea required={knowledgeImportRequiredMark('uses', importSaveIntent)} maxLength={8100} value={fields.uses} onChange={event => set('uses', event.target.value)} placeholder="每行一个可演出来的情节，每项不超过 500 字" /></label>
   <label>使用避坑 · 每行一项，最多 16 项<textarea required={knowledgeImportRequiredMark('pitfalls', importSaveIntent)} maxLength={8100} value={fields.pitfalls} onChange={event => set('pitfalls', event.target.value)} placeholder="出处、人物伤害、过时表达或套用风险，每项不超过 500 字" /></label>
   {meme && <label className="knowledge-review-check"><input type="checkbox" checked={checked} onChange={event => setChecked(event.target.checked)} />我已核对全部出处、发布时间和上述拆解</label>}
  </fieldset>
  {progress.message ? <p role="status" className="knowledge-ingest-progress" data-ingest-phase={progress.phase} data-ingest-failed={progress.failed ? 'true' : 'false'} data-ingest-sent={progress.sent ? 'true' : 'false'} data-ingest-queue="false" data-ingest-file-upload="false" data-ingest-ready="false" data-ingest-reason={progress.reason}>{progress.message}</p> : null}
  <footer>{frozen && <button type="button" className="secondary-button" disabled={busy} onClick={async () => { setBusy(true); showIngest('loading', knowledgeManageCopy.ingestReconcileLoading); try { const current = await knowledge.get(frozen.content.id); if (knowledgeContentMatches(current, frozen.content, meme ? frozen.status : undefined)) { if (!meme) { intents.clear(frozen.content.id); onPendingChange(null); } await onImported(current); } else if (meme && current.revision !== meme.revision) { setFrozen(null); showIngest('fail', knowledgeManageCopy.ingestReconcileConflict, 'conflict'); } else showIngest('uncertain', knowledgeManageCopy.ingestReconcileMismatch); } catch (error) { showIngest('uncertain', error instanceof OrafoApiError && error.status === 404 ? knowledgeManageCopy.ingestReconcileMissing : knowledgeManageCopy.ingestReconcileUncertain); } finally { setBusy(false); } }}>核对保存记录</button>}<button type="submit" className="primary-button" disabled={busy}>{busy ? '正在保存' : frozen ? '重试同一次保存' : meme ? checked ? '保存并标为已核验' : '保存拆解 · 待核验' : '保存为待核验'}</button></footer>
 </form>;
}
