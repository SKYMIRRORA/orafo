"use client";

import { useEffect, useLayoutEffect, useMemo, useRef, useState } from "react";
import { ArrowLeft, BookOpen, Check, ChevronRight, FileText, Layers3, LoaderCircle, RefreshCw, Settings2, ShieldCheck, Square, Upload } from "lucide-react";
import type { Project } from "@/lib/studio";
import { FunctionHelp } from "@/components/function-help";
import { useSession } from "@/components/auth-gate";
import { EditorDraftStatus } from "@/components/editor-draft-status";
import { useLargeEditorDraft } from "@/lib/orafo/use-large-editor-draft";
import { useDraftPosition } from "@/lib/orafo/use-draft-position";
import { parseNovelPageDraft, restoreNovelPageDraft, sameNovelDraftValue, type NovelPageDraft } from "@/lib/orafo/novel-page-draft";
import { establishNovelPropMaterial, readNovelPropMaterials, type NovelPropMaterial } from "@/lib/orafo/novel-prop-materials";
import { handoffNovelEpisodeWithProps, linkNovelEpisodeFromHandoff } from "@/lib/orafo/novel-episode-props";
import { finishNovelEpisodeNavigation } from "@/lib/orafo/novel-episode-navigation";
import { type AnchorContext, type WorkspaceAnchor } from "@/lib/orafo/workspace-anchors";
import type { NovelScope, NovelWriteGuard } from "@/lib/orafo/novel-store";
import { novelRecordId } from "@/lib/orafo/novel-store";
import { getEntityRevision, listEntityRevisions, type EntityRevisionMeta, type EntityRevisionView } from "@/lib/orafo/entity-revisions";
import { getSessionScope } from '@/lib/orafo/session-scope';
import { DEFAULT_NOVEL_SETTINGS, mergeNovelCanonEntities, type NovelCanon, type NovelEntity, type NovelSettings } from "@/lib/orafo/novel-adaptation";
import { analyzeNovelBook, cancelNovelJob, importNovelSource, loadNovelWorkspace, novelBookChunks, outlineNovelBook, resumeNovelJob, reviewNovelCanon, saveNovelCanon, saveNovelEpisode, saveNovelSettings, updateNovelSource, writeNovelEpisodes, type NovelEditBaseline, type NovelEpisodeView, type NovelWorkspaceState } from "@/lib/orafo/novel-workflow";
import { novelSourceQuote, parseNovelSource, reviseNovelChapters, type NovelSource } from "@/lib/orafo/novel-source";
import { filterNovelChapters, pageNovelChapters, NOVEL_CHAPTER_PAGE_SIZE } from "@/lib/orafo/novel-chapter-list";
import { importNovelFile } from '@/lib/orafo/novel-file-import';
import type { NovelImportOrigin } from '@/lib/orafo/novel-import-origin';
import { useCacheScope } from '@/lib/orafo/cache/use-input-draft';
import { cacheScopeKey } from '@/lib/orafo/cache/scope';
import "./novel-workspace.css";

type Stage = "source" | "canon" | "settings" | "episodes" | "handoff";
type SourceCommit = { version: number; inputVersion: number | null; preview: NovelSource | null; saved: NovelSource; assertCurrent: NovelWriteGuard };

function EPUBImportEvidence({ origin }: { origin: Extract<NovelImportOrigin, { format: 'epub_spine_text' }> }) {
  return <>
    <p className="novel-muted">EPUB 文件 {origin.originalByteLength.toLocaleString()} 字节；仅支持无 CSS 依赖的 EPUB 3 纯正文，未渲染网页、样式、字体或版式。仅保存提取文本和文件指纹；EPUB原文件不会入库，请自行保留。</p>
    <p className="novel-muted">完整 spine 共 {origin.spine.length} 项，按原顺序提取，包含 {origin.spine.filter(item => !item.linear).length} 个非线性项（linear=no），没有跳过。段落间以两个换行连接；下列出处为提取原文的 Unicode 字符区间，不是 EPUB 二进制偏移。</p>
    <ol className="novel-muted" style={{ paddingLeft: 20, overflowWrap: 'anywhere' }}>{origin.spine.map(item => <li key={item.ordinal}>{item.part} · {item.linear ? '线性' : '非线性'} · 原文 {item.start}–{item.end} · 段落 {item.firstParagraph}–{item.lastParagraph}</li>)}</ol>
    <p className="novel-muted" style={{ overflowWrap: 'anywhere' }}>导航非小说正文，未提取：{origin.excludedNavigation.join('、')}。书名等 OPF 元数据也不拼进正文。未列入 spine 的额外正文、加密/DRM、CSS依赖、脚本、媒体、表格、自动列表及其他不支持结构会整本拒绝，不交部分预览。</p>
    <p className="novel-muted" style={{ overflowWrap: 'anywhere' }}>EPUB 二进制 SHA-256：{origin.binarySHA256}<br />转换：{origin.extractorVersion} · {origin.part}<br />{origin.paragraphs.length} 个原段落，出处覆盖全部提取文本。该预览不是通用 EPUB 阅读器。</p>
  </>;
}
export type NovelWorkspaceProps = { project: Project; branchId: string; isSuspended?: () => boolean; lifetimeSignal?: AbortSignal; suspended?: boolean; onBeforeMutation?: () => Promise<unknown>; onRefresh?: () => Promise<void>; onOpenPropReference?: (id: string) => void; onClose: () => void };
const STAGES = [
  { id: "source" as const, label: "原著与章节", Icon: BookOpen },
  { id: "canon" as const, label: "全书资料", Icon: Layers3 },
  { id: "settings" as const, label: "改编设定", Icon: Settings2 },
  { id: "episodes" as const, label: "全剧分集", Icon: FileText },
  { id: "handoff" as const, label: "进入制作", Icon: ChevronRight },
];
const JOB_STAGE: Record<string, string> = { analysis: "原著分析", summary: "全书汇总", outline: "全剧总纲", episode: "分集正文" };
const JOB_STATE: Record<string, string> = { prepared: "待提交", queued: "排队中", running: "进行中", pending: "待核对", unknown: "结果未知", succeeded: "运行成功", failed: "运行失败", cancelled: "已取消", interrupted: "已中断", rejected: "结果未采用", paused: "已暂停", waiting_external: "等待外部结果", waiting_input: "等待输入", waiting_approval: "等待确认", cancel_requested: "已请求取消" };
const KIND = { character: "人物", scene: "场景", prop: "道具", world: "背景" };
const emptyState = (): NovelWorkspaceState => ({ source: null, settings: { ...DEFAULT_NOVEL_SETTINGS }, analyses: [], canon: null, canonReviewed: false, outline: null, episodes: [], jobs: [] });

export function NovelWorkspace(props: NovelWorkspaceProps) {
  const { session } = useSession();
  const verified = useCacheScope(), importRealm = verified ? cacheScopeKey(verified) : '';
  const liveImportRealm = useRef(importRealm); liveImportRealm.current = importRealm;
  const scope = useMemo<NovelScope>(() => ({ projectId: props.project.id, branchId: props.branchId, scriptId: props.project.script.id }), [props.project.id, props.branchId, props.project.script.id]);
  const [state, setState] = useState<NovelWorkspaceState>(emptyState);
  const [stage, setStage] = useState<Stage>("source");
  const [loading, setLoading] = useState(true);
  const [busy, setBusy] = useState("");
  const [progress, setProgress] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [invalidateConfirm, setInvalidateConfirm] = useState<null | { label: string; detail: string; run: () => void }>(null);
  const [inputTitle, setInputTitle] = useState("");
  const [inputText, setInputText] = useState("");
  const [showPaste, setShowPaste] = useState(false);
  const [preview, setPreview] = useState<NovelSource | null>(null);
  const [chapterIndex, setChapterIndex] = useState(0);
  const [chapterQuery, setChapterQuery] = useState("");
  const [chapterPage, setChapterPage] = useState(0);
  const [chapterTitle, setChapterTitle] = useState("");
  const [splitPosition, setSplitPosition] = useState("");
  const sourceEdits = useRef(0);
  const sourceInputEdits = useRef(0);
  // Only producing a preview can bind its name/text inputs. Saving an older
  // preview must never claim a different draft already present at click time.
  // Restored previews have no in-memory ownership proof, so preserve inputs.
  const previewInputOwner = useRef<{ preview: NovelSource; version: number } | null>(null);
  const [settings, setSettings] = useState<NovelSettings>({ ...DEFAULT_NOVEL_SETTINGS });
  const [canonDraft, setCanonDraft] = useState<NovelCanon | null>(null);
  const [canonDirty, setCanonDirty] = useState(false);
  const [reviewed, setReviewed] = useState(false);
  const [questionNotes, setQuestionNotes] = useState<Record<string, string>>({});
  const [episodeNumber, setEpisodeNumber] = useState(1);
  const [episodeBody, setEpisodeBody] = useState("");
  const [episodeDirty, setEpisodeDirty] = useState(false);
  const [editBaseline, setEditBaseline] = useState<NovelEditBaseline>({ sourceRevision: null, settingsRevision: null });
  const [baselineSettings, setBaselineSettings] = useState<NovelSettings>({ ...DEFAULT_NOVEL_SETTINGS });
  const [baselineEpisode, setBaselineEpisode] = useState<NovelEpisodeView | null>(null);
  const durableScope = [session.workspace.id, session.user.id, props.project.id, props.branchId || "local", props.project.script.id, "novel"];
  const ownerScope = JSON.stringify(durableScope);
  const localDraft = useLargeEditorDraft(durableScope, parseNovelPageDraft), root = useRef<HTMLElement>(null);
  const [hydratedScope, setHydratedScope] = useState("");
  const formReady = hydratedScope === ownerScope;
  const fileInput = useRef<HTMLInputElement>(null);
  const mainPanel = useRef<HTMLElement>(null);
  const action = useRef<AbortController | null>(null);
  const lock = useRef(false);
  const mounted = useRef(true);
  const navigationEpoch = useRef(0);
  const live = useRef({ props, scope, ownerScope, draftClient: localDraft.client });
  live.current = { props, scope, ownerScope, draftClient: localDraft.client };
  const currentDraft = useRef<NovelPageDraft | null>(null);
  if (formReady) currentDraft.current = { stage, inputTitle, inputText, showPaste, preview, chapterIndex, chapterTitle, splitPosition, settings, baselineSettings, editBaseline, canonDraft, canonDirty, questionNotes, episodeNumber, episodeBody, episodeDirty, baselineEpisode };
  else currentDraft.current = null;
  const positionError = useDraftPosition([...durableScope, stage], root, !loading && hydratedScope === ownerScope);
  useLayoutEffect(() => {
    if (hydratedScope !== ownerScope || !currentDraft.current) return;
    const next = currentDraft.current;
    if (JSON.stringify(localDraft.client.getSnapshot().value) !== JSON.stringify(next)) localDraft.client.setValue(next);
  }, [hydratedScope, ownerScope, stage, inputTitle, inputText, showPaste, preview, chapterIndex, chapterTitle, splitPosition, settings, baselineSettings, editBaseline, canonDraft, canonDirty, questionNotes, episodeNumber, episodeBody, episodeDirty, baselineEpisode, localDraft.client]);
  function acceptDraft(next: NovelWorkspaceState, saved: NovelPageDraft | null, clearSource = false) {
    const restored = saved && restoreNovelPageDraft(saved, next);
    setSettings(restored?.settings ?? next.settings); setBaselineSettings(restored?.baselineSettings ?? next.settings); setEditBaseline(restored?.editBaseline ?? next.editBaseline ?? { sourceRevision: null, settingsRevision: null });
    setCanonDraft(restored ? restored.canonDraft : next.canon); setCanonDirty(restored?.canonDirty ?? false); setReviewed(false);
    const number = restored?.episodeNumber ?? 1, original = next.episodes.find(episode => episode.number === number) ?? null;
    setEpisodeNumber(number); setEpisodeBody(restored ? restored.episodeBody : original?.body ?? ""); setEpisodeDirty(restored?.episodeDirty ?? false); setBaselineEpisode(restored ? restored.baselineEpisode : original);
    setQuestionNotes(restored?.questionNotes ?? {});
    if (saved && !clearSource) {
      if (previewInputOwner.current?.preview !== saved.preview) previewInputOwner.current = null;
      setStage(saved.stage); setInputTitle(saved.inputTitle); setInputText(saved.inputText); setShowPaste(saved.showPaste); setPreview(saved.preview);
      setChapterIndex(saved.chapterIndex); setChapterTitle(saved.chapterTitle); setSplitPosition(saved.splitPosition);
      // The chapter effect must not erase an unsaved name during hydration.
      editedChapter.current = saved.preview?.chapters[saved.chapterIndex] ?? next.source?.chapters[saved.chapterIndex] ?? next.source?.chapters[0];
    } else if (clearSource) {
      previewInputOwner.current = null;
      setPreview(null); setInputText(""); setInputTitle(""); setShowPaste(false); setEditBaseline(value => ({ ...value, sourceRevision: next.editBaseline?.sourceRevision ?? null }));
      editedChapter.current = undefined;
    }
    if (restored && (restored.sourceConflict || restored.settingsConflict || restored.canonConflict || restored.episodeConflict)) setError("工程已有新版。本机填写和原保存基线已保留，保存前请逐项核对；不会自动覆盖新版本。");
  }

  async function refresh(resetDrafts = true, clearSource = false, sourceCommit?: SourceCommit) {
    const current = live.current.scope, currentOwner = live.current.ownerScope, draftClient = live.current.draftClient;
    const [next] = await Promise.all([loadNovelWorkspace(current), draftClient.hydrated]);
    if (!mounted.current || current !== live.current.scope || currentOwner !== live.current.ownerScope || draftClient !== live.current.draftClient) return;
    sourceCommit?.assertCurrent();
    setState(next);
    if (resetDrafts || hydratedScope !== currentOwner) {
      let saved = currentDraft.current ?? draftClient.getSnapshot().value;
      const confirmedSource = !!sourceCommit && sameNovelDraftValue(next.source, sourceCommit.saved);
      const ownsSourcePreview = confirmedSource && sourceEdits.current === sourceCommit!.version && saved?.preview === sourceCommit!.preview;
      const ownsSourceInput = ownsSourcePreview && sourceCommit!.inputVersion !== null && sourceInputEdits.current === sourceCommit!.inputVersion;
      // A confirmed own save can advance its known CAS basis. Later editable
      // inputs remain separate; an unrelated fresh source never grants this.
      if (confirmedSource && saved) {
        saved = { ...saved, editBaseline: { ...saved.editBaseline, sourceRevision: next.editBaseline?.sourceRevision ?? null } };
        // Retire only the confirmed preview/chapter edit. Independent pasted
        // name/text remain mounted, including drafts typed before Save.
        if (ownsSourcePreview && !ownsSourceInput) saved = { ...saved, preview: null, chapterTitle: next.source?.chapters[saved.chapterIndex]?.title ?? next.source?.chapters[0]?.title ?? '', splitPosition: '' };
      }
      acceptDraft(next, saved, clearSource && ownsSourceInput);
    }
    loadedScope.current = currentOwner; setHydratedScope(currentOwner);
  }
  const loadedScope = useRef<string | null>(null);
  useEffect(() => {
    mounted.current = true; let active = true;
    const restored = loadedScope.current === ownerScope;
    if (!lock.current) { setBusy(""); setProgress(""); }
    if (!restored) {
     const draftClient = localDraft.client;
     setLoading(true); setHydratedScope(""); setError(""); setState(emptyState()); setPreview(null); setInputText(""); setInputTitle(""); setStage("source");
     previewInputOwner.current = null;
     void Promise.all([loadNovelWorkspace(scope), draftClient.hydrated]).then(([next]) => {
      if (!active || scope !== live.current.scope || ownerScope !== live.current.ownerScope || draftClient !== live.current.draftClient) return;
      loadedScope.current = ownerScope;
      setState(next); acceptDraft(next, draftClient.getSnapshot().value); setHydratedScope(ownerScope);
     }).catch(caught => { if (active) setError(message(caught)); }).finally(() => { if (active) setLoading(false); });
    }
    return () => { active = false; mounted.current = false; navigationEpoch.current++; if (!(live.current.props.isSuspended?.() ?? live.current.props.suspended)) action.current?.abort(); };
  }, [scope, ownerScope]);
  const source = preview ?? state.source;
  const chunks = useMemo(() => source ? novelBookChunks(source) : [], [source]);
  const savedChunks = useMemo(() => state.source ? novelBookChunks(state.source) : [], [state.source]);
  const chapter = source?.chapters[chapterIndex] ?? source?.chapters[0];
  const chapterDirectory = useMemo(() => {
    const filtered = filterNovelChapters(source?.chapters ?? [], chapterQuery);
    const paged = pageNovelChapters(filtered, chapterPage);
    return { filtered, ...paged };
  }, [source?.chapters, chapterQuery, chapterPage]);
  useEffect(() => { setChapterPage(0); }, [chapterQuery, source?.id]);
  const chapterText = useMemo(() => source && chapter ? novelSourceQuote(source, chapter) : "", [source, chapter]);
  const editedChapter = useRef<typeof chapter>(undefined);
  useEffect(() => { if (editedChapter.current === chapter) return; editedChapter.current = chapter; setChapterTitle(chapter?.title ?? ""); setSplitPosition(""); }, [chapter]);
  const displayedStage = useRef<Stage | null>(null);
  useEffect(() => { if (displayedStage.current === stage) return; displayedStage.current = stage; mainPanel.current?.scrollTo({ top: 0 }); }, [stage]);
  const episode = state.episodes.find(item => item.number === episodeNumber) ?? (episodeDirty ? baselineEpisode : null);
  const selectedPlan = state.outline?.episodes.find(item => item.number === episodeNumber);
  const settingsDirty = JSON.stringify(settings) !== JSON.stringify(baselineSettings);
  const settingsValid = Number.isInteger(settings.episodeCount) && settings.episodeCount >= 2 && settings.episodeCount <= 100 && [settings.audience, settings.genre, settings.era, settings.style, settings.structure, settings.preserve].every(value => value.trim());
  const duplicateGroups = useMemo(() => {
    const groups = new Map<string, NovelEntity[]>();
    for (const entity of canonDraft?.entities ?? []) { const key = `${entity.kind}:${entity.name}`; groups.set(key, [...(groups.get(key) ?? []), entity]); }
    return [...groups.values()].filter(items => items.length > 1);
  }, [canonDraft]);
  const validEpisodes = state.episodes.filter(item => item.sourceHash === state.source?.normalizedHash);
  const totalEpisodes = state.outline?.episodes.length ?? state.settings.episodeCount;

  function perform(label: string, work: (signal: AbortSignal) => Promise<void>, sourceOperation = false) {
    if (lock.current || live.current.props.lifetimeSignal?.aborted) return;
    const controller = new AbortController(); const current = live.current.scope, currentOwner = live.current.ownerScope;
    lock.current = true; action.current = controller; setBusy(label); setProgress(""); setError(""); setNotice("");
    const owner = live.current.props.lifetimeSignal;
    const signal = owner ? AbortSignal.any([controller.signal, owner]) : controller.signal;
    const sourceSession = getSessionScope(), realm = liveImportRealm.current;
    const ownsHost = () => mounted.current && current === live.current.scope && currentOwner === live.current.ownerScope;
    const ownsView = () => ownsHost() && (!sourceOperation || realm === liveImportRealm.current && sourceSession.generation === getSessionScope().generation && getSessionScope().phase === 'active');
    void work(signal).catch(caught => {
      if (!ownsView()) return;
      if (caught instanceof Error && caught.name === "AbortError") setNotice(/文件|Word/.test(label) ? "文件读取已取消，旧预览和未保存内容保持不变。" : sourceOperation ? "已停止后续保存准备；如已有原写入受理，请在原账号工程重新读取核对。当前手稿保留，没有回滚原写入。" : "已停止等待。已受理的文字任务保留，可查询原任务。");
      else setError(message(caught));
    }).finally(() => {
      const ownsAction = action.current === controller;
      if (ownsAction) { lock.current = false; action.current = null; }
      if (ownsAction && ownsHost()) { setBusy(""); setProgress(""); if (ownsView() && currentDraft.current) void refresh(false).catch(() => {}); }
    });
  }
  const report = (text: string) => { if (mounted.current) setProgress(text); };
  async function beforeMutation() { await live.current.props.onBeforeMutation?.(); }
  function editSourceField(setValue: (value: string) => void, value: string) { sourceEdits.current++; setValue(value); }
  function editSourceInput(setValue: (value: string) => void, value: string) { sourceInputEdits.current++; editSourceField(setValue, value); }
  function sourceWriteGuard(signal: AbortSignal, requireRealm = true): NovelWriteGuard {
    const current = live.current.scope, currentOwner = live.current.ownerScope, realm = liveImportRealm.current, original = getSessionScope(), expectedSession = session;
    if (requireRealm && !realm) throw new Error('尚未核对当前存档服务与账号，没有保存原著；当前手稿保留。');
    const assertCurrent: NovelWriteGuard = resolved => {
      const now = getSessionScope();
      if (signal.aborted || !mounted.current || current !== live.current.scope || currentOwner !== live.current.ownerScope || realm !== liveImportRealm.current || live.current.props.lifetimeSignal?.aborted || (live.current.props.isSuspended?.() ?? live.current.props.suspended) || original.phase !== 'active' || now.phase !== 'active' || now.generation !== original.generation || now.identity !== original.identity || original.identity !== `${expectedSession.workspace.id}:${expectedSession.user.id}` || resolved && (resolved.user.id !== expectedSession.user.id || resolved.workspace.id !== expectedSession.workspace.id || resolved.csrfToken !== expectedSession.csrfToken)) throw new DOMException('原著保存的原账号、服务或页面已变化；未继续新写入。', 'AbortError');
    };
    assertCurrent(); return assertCurrent;
  }
  function chooseEpisode(number: number) {
    if (episodeDirty) { setError("当前集有未保存的正文，请先保存再切换。"); return; }
    const selected = state.episodes.find(item => item.number === number) ?? null;
    setEpisodeNumber(number); setEpisodeBody(selected?.body ?? ""); setBaselineEpisode(selected);
  }
  function updateEntity(id: string, patch: Partial<NovelEntity>) {
    if (!canonDraft) return;
    setCanonDraft({ ...canonDraft, entities: canonDraft.entities.map(entity => entity.id === id ? { ...entity, ...patch } : entity) }); setCanonDirty(true); setReviewed(false);
  }
  function resolveQuestion(question: string) {
    const resolution = questionNotes[question]?.trim();
    if (!canonDraft || !resolution) return;
    setCanonDraft({ ...canonDraft, questions: canonDraft.questions.filter(item => item !== question), resolutions: [...(canonDraft.resolutions ?? []), { question, resolution }] }); setCanonDirty(true); setReviewed(false);
  }
  function mergeGroup(items: NovelEntity[], question: string) {
    const resolution = questionNotes[question]?.trim();
    if (!canonDraft || !question || !resolution || resolution.length < 2) return;
    try {
      const next = mergeNovelCanonEntities(canonDraft, items.map(item => item.id), resolution);
      setCanonDraft(next); setCanonDirty(true); setReviewed(false); setError(""); setNotice("同名资料已在草稿中合并，原文依据保留。请保存资料修改后重新核对。");
    } catch (caught) { setError(message(caught)); }
  }
  const importFile = (file: File) => perform(/\.docx$/i.test(file.name) ? "正在由当前 ORAFO 服务解析 Word" : /\.epub$/i.test(file.name) ? "正在由当前 ORAFO 服务解析 EPUB 文件" : "正在读取本地文件", async signal => {
    const current = live.current.scope, owner = live.current.ownerScope, realm = liveImportRealm.current;
    const version = sourceEdits.current, originalPreview = currentDraft.current?.preview;
    if (/\.(docx|epub)$/i.test(file.name) && !realm) throw new Error('尚未核对当前数据服务，没有发送原著文件；旧预览保持不变。');
    const isCurrent = () => mounted.current && current === live.current.scope && owner === live.current.ownerScope && realm === liveImportRealm.current;
    const next = await importNovelFile(file, current, { signal, isCurrent });
    if (!isCurrent() || signal.aborted) return;
    if (sourceEdits.current !== version || currentDraft.current?.preview !== originalPreview) { setNotice('文件提取已完成，但期间手稿已有编辑，未替换当前输入或预览。当前手稿仍未保存；需要该文件时请重新选择。'); return; }
    previewInputOwner.current = { preview: next, version: sourceInputEdits.current };
    setPreview(next); setInputTitle(file.name.replace(/\.[^.]+$/, "")); setInputText(""); setShowPaste(false); setChapterIndex(0);
    setNotice(next.importOrigin ? `${next.importOrigin.format === 'epub_spine_text' ? 'EPUB' : 'Word'} 提取文本已放入预览。请核对处理范围与章节后再保存；原文件不会入库，也未启动分析。` : "已在本机识别章节。核对后点击保存原著，才写入当前工程。");
  }, true);
  const saveSource = () => { if (preview) perform("正在保存原著", async signal => {
    const submitted = preview, version = sourceEdits.current, assertCurrent = sourceWriteGuard(signal);
    const inputVersion = previewInputOwner.current?.preview === submitted ? previewInputOwner.current.version : null;
    await beforeMutation(); assertCurrent();
    await importNovelSource(scope, submitted, { revision: editBaseline.sourceRevision }, assertCurrent); assertCurrent();
    await refresh(true, true, { version, inputVersion, preview: submitted, saved: submitted, assertCurrent }); assertCurrent();
    setNotice(sourceEdits.current === version && inputVersion !== null && sourceInputEdits.current === inputVersion ? "原著与章节已保存。接下来可以分析全书资料。" : "原著与章节已保存；当前另行填写的输入已单独保留，没有当作本次保存内容，请核对后另行预览与保存。");
  }, true); };
  const previewPastedSource = () => perform('正在识别章节', async signal => {
    const version = sourceEdits.current, originalPreview = preview, assertCurrent = sourceWriteGuard(signal, false);
    const next = await parseNovelSource(inputText, { fileName: `${inputTitle.trim()}.txt` }); assertCurrent();
    if (sourceEdits.current !== version || currentDraft.current?.preview !== originalPreview) { setNotice('识别期间手稿已有编辑，当前输入和预览保留，请重新核对。'); return; }
    previewInputOwner.current = { preview: next, version: sourceInputEdits.current };
    setPreview(next); setChapterIndex(0); setNotice('章节已在本机识别，请先核对再保存原著。');
  }, true);
  const mutateChapters = (mutate: (value: NovelSource) => NovelSource | Promise<NovelSource>) => {
    if (!source) return;
    // Preview path only rewrites local draft; do not claim「保存」or invalidate outline.
    if (preview) {
      perform("正在调整本机预览章界", async signal => {
        const version = sourceEdits.current, originalPreview = preview, assertCurrent = sourceWriteGuard(signal, false);
        const next = await mutate(source);
        assertCurrent();
        if (sourceEdits.current !== version || currentDraft.current?.preview !== originalPreview) { setNotice('章界处理期间手稿已有编辑，当前输入与预览保留，请重新核对。'); return; }
        const owner = previewInputOwner.current;
        previewInputOwner.current = owner?.preview === originalPreview ? { preview: next, version: owner.version } : null;
        setPreview(next);
        setChapterIndex(Math.min(chapterIndex, next.chapters.length - 1));
        setNotice("本机预览章界已更新，尚未写入工程。请点「保存原著与章节」后再分析。");
      }, true);
      return;
    }
    askInvalidate("保存章界", () => {
      perform("正在保存章界", async signal => {
        const version = sourceEdits.current, originalPreview = preview, assertCurrent = sourceWriteGuard(signal, true);
        const next = await mutate(source);
        assertCurrent();
        await beforeMutation(); assertCurrent();
        await updateNovelSource(scope, next, { revision: editBaseline.sourceRevision }, assertCurrent); assertCurrent();
        await refresh(true, true, { version, inputVersion: null, preview: originalPreview, saved: next, assertCurrent }); assertCurrent();
        setChapterIndex(Math.min(chapterIndex, next.chapters.length - 1));
        setNotice("章界已写入工程，原著字句保留。相关分析按新版本核对。");
      }, true);
    });
  };
  const startAnalysis = () => { if (state.source) perform("正在分析全书", async signal => {
    await beforeMutation(); await analyzeNovelBook(scope, state.source!, report, signal); await refresh(); setNotice("本轮已保存的章节分析和全书资料已重新读取，请逐项核对。");
  }); };
  const saveCanon = () => { if (canonDraft) askInvalidate("保存资料修改", () => perform("正在保存资料修改", async () => {
    await beforeMutation(); await saveNovelCanon(scope, canonDraft); await refresh(); setNotice("资料修改已保存，请重新核对这一版。");
  })); };
  // R-1029-05 D5-01：保存会改变总纲依据（改编设定/资料/章界）前，先确认
  // 「总纲与已写分集将失联」，不再出现成功提示后正文整体消失的假空态。
  const invalidateDetail = "当前总纲与已写分集是按上一版生成的。继续保存后，它们会与新版本失联：正文仍保留在服务器原记录中，但页面不再按旧总纲展示，需要按新版本重新生成总纲与分集。";
  const askInvalidate = (label: string, run: () => void) => { if (state.outline) { setInvalidateConfirm({ label, detail: invalidateDetail, run }); return; } run(); };
  const confirmCanon = () => perform("正在保存核对决定", async () => {
    await beforeMutation(); await reviewNovelCanon(scope); await refresh(); setNotice("当前资料版本的核对决定已保存，可以设置改编方向。");
  });
  const saveSettingsNow = () => perform("正在保存改编设定", async () => {
    await beforeMutation(); await saveNovelSettings(scope, settings, { revision: editBaseline.settingsRevision }); await refresh(); setNotice("改编设定已保存。生成总纲会使用这一版设定。");
  });
  const saveSettings = () => askInvalidate("保存改编设定", saveSettingsNow);
  const startOutline = () => { if (state.source) perform("正在生成全剧总纲", async signal => {
    await beforeMutation(); await outlineNovelBook(scope, state.source!, state.settings, report, signal); await refresh(); setStage("episodes"); setNotice("全剧总纲已保存，请阅读各集安排与待确认项。");
  }); };
  const startEpisodes = () => { if (state.source) perform("正在写全部分集", async signal => {
    await beforeMutation(); await writeNovelEpisodes(scope, state.source!, state.settings, report, signal); await refresh(); setNotice("已重新读取实际分集正文，完成数量以下方记录为准。");
  }); };
  const saveEpisode = () => { if (baselineEpisode) perform("正在保存本集正文", async () => {
    await beforeMutation(); await saveNovelEpisode(scope, baselineEpisode, episodeBody); await refresh(); setNotice("本集正文已保存。");
  }); };
  const closeWorkspace = () => { navigationEpoch.current++; action.current?.abort(); props.onClose(); };
  const episodeNavigation = (signal: AbortSignal) => {
    const epoch = ++navigationEpoch.current, route = window.location.hash;
    return {
      isCurrent: () => mounted.current && !signal.aborted && live.current.scope === scope && navigationEpoch.current === epoch && window.location.hash === route,
      refresh: async () => { await props.onRefresh?.(); },
      navigate: (result: { projectId: string }) => { window.location.hash = `#editor/${result.projectId}`; props.onClose(); },
    };
  };
  const associateEpisode = async (number: number, signal: AbortSignal) => {
    const item = state.episodes.find(item => item.number === number);
    if (!item) throw new Error("本集的原交接记录尚未确认，请重新读取。");
    const navigation = episodeNavigation(signal);
    await finishNovelEpisodeNavigation({ ...navigation, prepare: async () => {
      await beforeMutation();
      if (!navigation.isCurrent()) throw new DOMException("已离开原交接页面。", "AbortError");
      return linkNovelEpisodeFromHandoff({ session, projectId: scope.projectId, branchId: scope.branchId }, scope, item);
    } });
  };
  const handoff = (number: number) => perform("正在建立本集制作并关联原著", async signal => {
    const item = state.episodes.find(item => item.number === number);
    if (!item) throw new Error("本集原稿尚未保存。");
    const navigation = episodeNavigation(signal);
    await finishNovelEpisodeNavigation({ ...navigation, prepare: async () => {
      await beforeMutation();
      if (!navigation.isCurrent()) throw new DOMException("已离开原交接页面。", "AbortError");
      return handoffNovelEpisodeWithProps({ session, projectId: scope.projectId, branchId: scope.branchId }, scope, item);
    } });
  });

  const countLabels: Record<Stage, string> = {
    source: state.source ? `${chapterCount(state.source)} 章已保存${state.source.chapters.some(item => item.kind === "frontmatter") ? " · 含前言" : ""}` : "等待原著",
    canon: state.canonReviewed ? "当前资料已核对" : `${state.analyses.length} 块分析已保存`,
    settings: state.outline ? "已有全剧总纲" : `${state.settings.episodeCount} 集目标`,
    episodes: `${validEpisodes.length} / ${totalEpisodes} 集有正文`,
    handoff: `${validEpisodes.filter(item => item.projectId).length} 集已交接`,
  };

  return <section ref={root} className="novel-workspace canvas-surface" aria-label="小说改编工作区">
    <header className="novel-topbar" style={{ flexWrap: "wrap" }}><div><h1>小说改编</h1><p>{props.project.title} · 从整本原著到全部分集正文</p></div><span className="novel-status">{busy || (loading ? "正在读取" : formReady ? "工程记录" : "尚未恢复")}</span><FunctionHelp topic="novel" compact /><button type="button" disabled={!!busy || loading} onClick={() => perform("正在重新读取", async () => { await refresh(); })}><RefreshCw size={15} /><span>重新读取</span></button><button type="button" onClick={closeWorkspace}><ArrowLeft size={15} /><span>返回画布</span></button></header>
    {invalidateConfirm && <div className="novel-invalidate-confirm" role="alertdialog" aria-label={invalidateConfirm.label}><p><strong>{invalidateConfirm.label}</strong>{invalidateConfirm.detail}</p><div><button type="button" onClick={() => setInvalidateConfirm(null)}>取消，保持旧设定</button><button type="button" className="novel-primary" onClick={() => { const run = invalidateConfirm.run; setInvalidateConfirm(null); run(); }}>继续保存</button></div></div>}
    <fieldset className="novel-layout" disabled={!formReady} style={{ border: 0, margin: 0, padding: 0, minWidth: 0 }}><nav className="novel-nav" aria-label="小说改编阶段">{STAGES.map(item => <button type="button" key={item.id} className={stage === item.id ? "is-active" : ""} aria-current={stage === item.id ? "step" : undefined} onClick={() => setStage(item.id)}><item.Icon size={17} /><span className="novel-nav-copy"><span>{item.label}</span><small>{countLabels[item.id]}</small></span></button>)}<p className="novel-nav-note">原著、资料、改编正文分别保存。文字完成后，图片、视频与声音仍在制作项目中逐批确认。</p></nav>
    <main data-draft-scroll={`novel-main-${stage}`} className="novel-main" ref={mainPanel}><div className="novel-content">
      {formReady && <EditorDraftStatus snapshot={localDraft.snapshot} onRestore={id => {
        if (loading || busy) return;
        perform("正在恢复窗口草稿", async () => {
          if (!await localDraft.client.restore(id)) return;
          const saved = localDraft.client.getSnapshot().value;
          const fresh = await loadNovelWorkspace(scope);
          if (!mounted.current || live.current.scope !== scope || live.current.ownerScope !== ownerScope || localDraft.client.getSnapshot().value !== saved) return;
          setState(fresh); acceptDraft(fresh, saved);
        });
      }} />}
      {!formReady && !loading && <p role="alert">尚未完成当前工程读取与权限核对，本机草稿尚未恢复；不会覆盖或清除已存副本。请点击顶部“重新读取”后继续。</p>}
      {positionError && <p role="alert">{positionError}</p>}
      {formReady && localDraft.snapshot.value && <button type="button" disabled={loading || !!busy} onClick={() => perform("正在重新读取", async () => { const before = localDraft.client.getSnapshot().value; const fresh = await loadNovelWorkspace(scope); if (!mounted.current || live.current.scope !== scope || live.current.ownerScope !== ownerScope || localDraft.client.getSnapshot().value !== before) return; localDraft.client.setValue(null); setState(fresh); acceptDraft(fresh, null, true); setStage("source"); setChapterIndex(0); setSplitPosition(""); setError(""); setNotice("已放弃本机填写，重新读取工程保存版本。"); })}>放弃本机填写并重新读取</button>}
      {(error || notice) && <p className={`novel-alert${error ? " is-error" : ""}`} role={error ? "alert" : "status"}>{error || notice}</p>}
      {busy && <div className="novel-actions" role="status"><LoaderCircle className="novel-spinner" size={16} /><span>{progress || busy}</span><button type="button" onClick={() => action.current?.abort()}><Square size={12} />停止等待</button></div>}
      {loading ? <div className="novel-empty"><LoaderCircle className="novel-spinner" size={24} /><p>正在读取当前工程保存的原著、资料与分集。</p></div> : <>
      {stage === "source" && <>
        <SectionHeading title="先把原著完整留下" description="导入 UTF-8 文本、Word 纯段落或纯文字 EPUB，预览章节。人物资料和改编稿会使用这份提取原文作为依据。" />
        {!source && <div className="novel-empty"><BookOpen size={32} /><h3>从一本小说开始</h3><p>支持 TXT、Markdown、Fountain、DOCX 主正文纯段落与无 CSS 依赖的 EPUB 3 纯正文；文件不超过 8 MiB、正文不超过 100 万个 Unicode 字符。复杂 Word、加密/DRM、CSS依赖、脚本、媒体、表格及自动列表等 EPUB 会整本拒绝；PDF、DOC、DOCM 请先转为纯文本。</p></div>}
        <p className="novel-muted">选择 DOCX 或 EPUB 会把文件发送到当前 ORAFO 服务解析，不调用模型。仅保存提取文本和文件指纹；Word原文件不会入库，请自行保留。EPUB原文件同样不会入库，请自行保留。EPUB按完整spine顺序提取（含linear=no），导航/元数据不是小说正文，不渲染样式或执行脚本。文本文件和章节识别在本机处理，预览、保存与分析分别操作。</p>
        <div className="novel-actions"><button type="button" disabled={!!busy} onClick={() => fileInput.current?.click()}><Upload size={15} />选择原著文件</button><button type="button" disabled={!!busy} onClick={() => setShowPaste(value => !value)}>粘贴原著</button><input ref={fileInput} className="novel-file-input" type="file" accept=".txt,.md,.markdown,.fountain,.docx,.epub,text/plain,text/markdown,application/vnd.openxmlformats-officedocument.wordprocessingml.document,application/epub+zip" aria-label="选择小说原著" onChange={event => { const file = event.target.files?.[0]; if (file) importFile(file); event.target.value = ""; }} />{source && <span>{preview ? "本机预览，尚未保存" : "当前工程中的原著"}</span>}</div>
        {(!source || showPaste) && <div style={{ marginTop: 24 }}><label className="novel-field">小说名称<input data-draft-field="novel-input-title" value={inputTitle} maxLength={200} onChange={event => editSourceInput(setInputTitle, event.target.value)} placeholder="填写原著名称" /></label><label className="novel-field">粘贴原著全文<textarea data-draft-field="novel-input-text" className="novel-source-input" value={inputText} onChange={event => editSourceInput(setInputText, event.target.value)} placeholder="按原文粘贴，章节标题会参与识别。" /></label><button type="button" className="novel-primary" disabled={!!busy || !inputText.trim() || !inputTitle.trim()} onClick={previewPastedSource}>预览章节</button></div>}
        {source && <>
          <div className="novel-source-meta"><span>{source.importOrigin?.originalName ?? source.fileName}</span>{source.importOrigin && <span>{source.importOrigin.format === 'epub_spine_text' ? 'EPUB' : 'Word'} 提取文本</span>}<span>{chapterCount(source)} 章</span>{source.chapters.some(item => item.kind === "frontmatter") && <span>{source.chapters.filter(item => item.kind === "frontmatter").length} 段书名或前言</span>}{source.chapters.some(item => item.kind === "volume") && <span>{source.chapters.filter(item => item.kind === "volume").length} 卷</span>}<span>{source.scalarLength.toLocaleString()} 字符</span><span>{chunks.length} 个分析块</span></div>
          {source.issues.length > 0 && <div className="novel-alert">{source.issues.map((item, index) => <p key={`${item.code}-${index}`}>{item.message}</p>)}</div>}
          <details className="novel-evidence"><summary>原文件与处理范围</summary>{source.importOrigin?.format === 'epub_spine_text' ? <EPUBImportEvidence origin={source.importOrigin} /> : source.importOrigin ? <><p className="novel-muted">Word 文件 {source.importOrigin.originalByteLength.toLocaleString()} 字节；仅提取主正文纯段落，以两个换行连接，保留段内文字、空白、制表符与显式换行。字体、样式和链接目标不导入。仅保存提取文本和文件指纹；Word原文件不会入库，请自行保留。</p><p className="novel-muted" style={{ overflowWrap: 'anywhere' }}>Word 二进制 SHA-256：{source.importOrigin.binarySHA256}<br />转换：{source.importOrigin.extractorVersion} · {source.importOrigin.part}<br />{source.importOrigin.paragraphs.length} 个原段落，出处按提取原文 Unicode 字符计数。</p></> : null}<p className="novel-muted">{source.importOrigin ? '提取原文' : '原文件'} {source.rawByteLength.toLocaleString()} 字节；全文 {source.scalarLength.toLocaleString()} 个 Unicode 字符。只统一换行并移除文本开头的编码标记，原始文本另行保留。以下章节阅读使用统一后的全文，所有章界覆盖全文。</p><p className="novel-muted" style={{ overflowWrap: "anywhere" }}>{source.importOrigin ? '提取原文' : '原文件'} SHA-256：{source.rawHash}<br />处理全文 SHA-256：{source.normalizedHash}</p></details>
          {preview && <div className="novel-actions"><button type="button" className="novel-primary" disabled={!!busy} onClick={saveSource}><Check size={15} />{state.source ? "保存为当前原著版本" : "保存原著与章节"}</button><button type="button" disabled={!!busy} onClick={() => { setPreview(null); }}>取消预览</button></div>}
          <div className="novel-split"><div className="novel-chapters" aria-label="原著章节目录"><label className="novel-field">定位章节<input aria-label="搜索或跳转章节" value={chapterQuery} maxLength={100} placeholder="章名或序号" onChange={event => setChapterQuery(event.target.value)} /></label><p className="novel-muted" role="status">目录 {chapterDirectory.total.toLocaleString()} / {source.chapters.length.toLocaleString()} 章 · 第 {chapterDirectory.page + 1}/{chapterDirectory.pageCount} 页（每页 {NOVEL_CHAPTER_PAGE_SIZE}）</p>{chapterDirectory.items.map(({ item, index }) => <button type="button" key={item.id} className={chapter?.id === item.id ? "is-active" : ""} onClick={() => setChapterIndex(index)}><span>{item.title}</span><small>{item.kind === "frontmatter" ? "书名/前言 · " : item.kind === "volume" ? "卷名 · " : ""}{(item.end - item.start).toLocaleString()} 字</small></button>)}{chapterDirectory.pageCount > 1 && <div className="novel-actions"><button type="button" disabled={chapterDirectory.page <= 0} onClick={() => setChapterPage(value => Math.max(0, value - 1))}>上一页</button><button type="button" disabled={chapterDirectory.page >= chapterDirectory.pageCount - 1} onClick={() => setChapterPage(value => value + 1)}>下一页</button></div>}</div>{chapter && <article className="novel-chapter-reader"><h3>{chapter.title}</h3><p className="novel-inline-count">原文区间 {chapter.start}–{chapter.end} · {preview ? "预览" : "已保存"}</p><pre data-draft-scroll={`novel-source-${chapter.id}`} className="novel-original is-scroll">{chapterText}</pre><div className="novel-chapter-tools"><label className="novel-field">章节名<input data-draft-field={`novel-chapter-title-${chapter.id}`} value={chapterTitle} maxLength={200} onChange={event => editSourceField(setChapterTitle, event.target.value)} /></label><button type="button" disabled={!!busy || !chapterTitle.trim() || chapterTitle === chapter.title} onClick={() => mutateChapters(value => reviseNovelChapters(value, [{ type: "rename", chapterId: chapter.id, title: chapterTitle.trim() }]))}>{preview ? "更新预览章名" : "保存章名"}</button><button type="button" disabled={!!busy || chapterIndex >= source.chapters.length - 1} onClick={() => mutateChapters(value => reviseNovelChapters(value, [{ type: "merge", chapterIds: [chapter.id, value.chapters[chapterIndex + 1].id] }]))}>{preview ? "预览合并下一章" : "与下一章合并"}</button><label className="novel-field">按本章第几个字符拆开<input data-draft-field={`novel-chapter-split-${chapter.id}`} type="number" min={1} max={chapter.end - chapter.start - 1} value={splitPosition} onChange={event => editSourceField(setSplitPosition, event.target.value)} /></label><button type="button" disabled={!!busy || !splitPosition || Number(splitPosition) <= 0 || Number(splitPosition) >= chapter.end - chapter.start} onClick={() => mutateChapters(value => reviseNovelChapters(value, [{ type: "split", chapterId: chapter.id, at: chapter.start + Number(splitPosition) }]))}>{preview ? "预览拆成两章" : "拆成两章"}</button></div></article>}</div>
          {!preview && <div className="novel-actions"><button type="button" className="novel-primary" disabled={!!busy} onClick={() => setStage("canon")}>核对完成，整理全书资料<ChevronRight size={15} /></button></div>}
        </>}
      </>}
      {stage === "canon" && <>
        <SectionHeading title="把事实落实到原文" description="逐块分析人物、背景、场景、道具与事件，再归并全书资料。未说明的细节保留待确认。" />
        <div className="novel-actions"><button type="button" className="novel-primary" disabled={!!busy || !state.source || !!state.canon} onClick={startAnalysis}>{state.canon ? "全书分析已完成" : state.analyses.length ? "继续全书分析" : "开始全书分析"}</button><span>逐块使用文字模型，已保存结果会保留；不生成媒体</span></div>
        <div className="novel-progress"><span><strong>{state.analyses.length}</strong> / {savedChunks.length} 块已保存分析</span><span>{state.canonReviewed ? "当前资料已核对" : "资料待核对"}</span><div className="novel-progress-track"><span style={{ width: `${Math.min(100, state.source ? state.analyses.length / Math.max(1, savedChunks.length) * 100 : 0)}%` }} /></div></div>
        {!canonDraft ? <Empty title="全书资料尚未形成" text={state.source ? "开始分析后，每块结果分别保存。完成全部块后在这里核对全书资料。" : "先在原著与章节中保存小说全文。"} /> : <>
          <label className="novel-field">全书梗概<textarea data-draft-field="novel-canon-summary" rows={5} value={canonDraft.summary} onChange={event => { setCanonDraft({ ...canonDraft, summary: event.target.value }); setCanonDirty(true); setReviewed(false); }} /></label>
          <div className="novel-data-list">{canonDraft.entities.map(entity => <article key={entity.id}><header><h3>{entity.name}</h3><small>{KIND[entity.kind]} · 原著资料</small></header><div className="novel-settings-grid"><label className="novel-field">名称<input data-draft-field={`novel-entity-${entity.id}-name`} value={entity.name} maxLength={200} onChange={event => updateEntity(entity.id, { name: event.target.value })} /></label><label className="novel-field">别名，以顿号分开<input data-draft-field={`novel-entity-${entity.id}-aliases`} value={entity.aliases.join("、")} onChange={event => updateEntity(entity.id, { aliases: event.target.value.split(/[、,，]/).map(item => item.trim()).filter(Boolean) })} /></label></div><label className="novel-field">资料说明<textarea data-draft-field={`novel-entity-${entity.id}-description`} rows={3} value={entity.description} onChange={event => updateEntity(entity.id, { description: event.target.value })} /></label>{(() => { const group = duplicateGroups.find(items => items[0].id === entity.id); if (!group) return null; const question = canonDraft.questions.find(item => item.includes(`「${entity.name}」`) && item.includes("重复")) ?? ""; return <div className="novel-actions"><button type="button" disabled={!!busy || !question || (questionNotes[question]?.trim().length ?? 0) < 2} onClick={() => mergeGroup(group, question)}>合并同名资料（{group.length} 条）</button><span>先在下方同名问题中写明身份依据；合并保留全部引文，仍需保存。</span></div>; })()}<details className="novel-evidence"><summary>{entity.evidence.length} 条原文依据</summary>{entity.evidence.map((item, index) => <blockquote key={`${item.start}-${index}`}>{item.quote}<br /><small>原文字符 {item.start}–{item.end}</small></blockquote>)}</details></article>)}</div>
          <NovelPropMaterials scope={scope} state={state} disabled={!!busy || canonDirty || !!preview} onBeforeMutation={props.onBeforeMutation} onRefresh={props.onRefresh} onOpen={props.onOpenPropReference} />
          {canonDraft.events.length > 0 && <details className="novel-evidence" style={{ marginTop: 24 }}><summary>{canonDraft.events.length} 条事件记录</summary><pre className="novel-original">{canonDraft.events.map(event => `${event.title}\n${event.description}`).join("\n\n")}</pre></details>}
          {canonDraft.questions.length > 0 && <div className="novel-outline"><h3>先处理这些待确认问题</h3>{canonDraft.questions.map(question => <article key={question} style={{ marginTop: 20 }}><p>{question}</p><label className="novel-field">处理说明<textarea data-draft-field={`novel-question-${question}`} rows={2} value={questionNotes[question] ?? ""} onChange={event => setQuestionNotes(previous => ({ ...previous, [question]: event.target.value }))} placeholder="说明依据或明确的创作决定" /></label><div className="novel-actions">{(() => { const group = duplicateGroups.find(items => question.includes(`「${items[0].name}」`) && question.includes("重复")); return group ? <><button type="button" className="novel-primary" disabled={!!busy || (questionNotes[question]?.trim().length ?? 0) < 2} onClick={() => mergeGroup(group, question)}>合并同名资料并记录说明</button><button type="button" disabled={!!busy || (questionNotes[question]?.trim().length ?? 0) < 2} onClick={() => resolveQuestion(question)}>保留不同条目并解决</button></> : <button type="button" disabled={!!busy || (questionNotes[question]?.trim().length ?? 0) < 2} onClick={() => resolveQuestion(question)}>记录说明并解决</button>; })()}</div></article>)}</div>}
          {!!canonDraft.resolutions?.length && <details className="novel-evidence"><summary>已记录 {canonDraft.resolutions.length} 项问题处理</summary>{canonDraft.resolutions.map((item, index) => <blockquote key={index}>{item.question}<br />{item.resolution}</blockquote>)}</details>}
          <div className="novel-actions"><button type="button" disabled={!!busy || !canonDirty} onClick={saveCanon}>保存资料修改</button><span>{canonDirty ? "修改尚未保存" : "当前显示已保存资料"}</span></div>
          <label className="novel-check"><input type="checkbox" checked={reviewed} disabled={!!busy || canonDirty || !!canonDraft.questions.length} onChange={event => setReviewed(event.target.checked)} /><span>我已逐项核对原文依据、同名别名、事件顺序和待确认问题。</span></label><div className="novel-actions"><button type="button" className="novel-primary" disabled={!!busy || !reviewed || canonDirty || !!canonDraft.questions.length} onClick={confirmCanon}><ShieldCheck size={15} />保存本版核对决定</button>{state.canonReviewed && <button type="button" onClick={() => setStage("settings")}>设置改编方向<ChevronRight size={15} /></button>}</div>
        </>}
      </>}
      {stage === "settings" && <>
        <SectionHeading title="确定整部短剧怎样改" description="先明确目标集数、单集长度与必须保留的内容。总纲为全部目标集安排剧情和接续状态。" />
        <div className="novel-settings-grid"><label className="novel-field">改编方向<select value={settings.direction} onChange={event => setSettings({ ...settings, direction: event.target.value as NovelSettings["direction"] })}><option value="condense">剧本浓缩</option><option value="expand">故事扩写</option><option value="conflict">强化冲突</option><option value="hook">强化钩子</option></select></label><label className="novel-field">目标集数<input data-draft-field="novel-settings-count" type="number" min={2} max={100} value={settings.episodeCount} onChange={event => setSettings({ ...settings, episodeCount: Number(event.target.value) })} /></label><label className="novel-field">每集目标时长<select value={settings.secondsPerEpisode} onChange={event => setSettings({ ...settings, secondsPerEpisode: Number(event.target.value) as 30 | 60 | 90 })}><option value={30}>30 秒</option><option value={60}>60 秒</option><option value={90}>90 秒</option></select></label><SettingField label="受众" value={settings.audience} onChange={value => setSettings({ ...settings, audience: value })} /><SettingField label="题材" value={settings.genre} onChange={value => setSettings({ ...settings, genre: value })} /><SettingField label="时代" value={settings.era} onChange={value => setSettings({ ...settings, era: value })} /><SettingField label="视觉风格" value={settings.style} onChange={value => setSettings({ ...settings, style: value })} /><SettingField label="剧本结构" value={settings.structure} onChange={value => setSettings({ ...settings, structure: value })} /><label className="novel-field is-wide">必须保留与允许改动<textarea data-draft-field="novel-settings-preserve" rows={5} maxLength={4000} value={settings.preserve} onChange={event => setSettings({ ...settings, preserve: event.target.value })} placeholder="例如保留人物关系、事件因果与结局；允许合并支线和场景。" /></label></div>
        <div className="novel-actions"><button type="button" disabled={!!busy || !settingsDirty || !settingsValid} onClick={saveSettings}>保存改编设定</button><button type="button" className="novel-primary" disabled={!!busy || !state.source || !state.canonReviewed || settingsDirty} onClick={startOutline}>{state.outline ? "按当前设定生成新总纲" : "生成全剧总纲"}</button><span>{!settingsValid ? "集数需为 2–100 的整数，并填写全部改编设定" : settingsDirty ? "先保存当前设定" : !state.canonReviewed ? "先完成全书资料核对" : "这一步使用文字模型"}</span></div>
      </>}
      {stage === "episodes" && <>
        <SectionHeading title="每一集都有完整正文" description="先看全剧总纲，再写全部目标集。已保存的有效集会跳过，手工改过的正文会保留。" />
        {!state.outline ? <div><Empty title={state.episodes.length ? "总纲与当前设定已失联" : "还没有全剧总纲"} text={state.episodes.length ? "改编设定、资料或章界已保存为新版本。已写正文保留在服务器原记录中，请回「改编设定」按新版本重新生成总纲，再逐集核对正文。" : "先保存改编设定并生成覆盖全部目标集的总纲。"} />{state.episodes.length > 0 && <NovelOutlineRevisionRevisit scope={scope} />}</div> : <>
          <h3>{state.outline.title}</h3><p className="novel-muted" style={{ marginTop: 8 }}>{state.outline.logline}</p><details className="novel-evidence"><summary>查看改编决定和全剧分集</summary><div className="novel-outline">{state.outline.decisions.map((item, index) => <p key={index}>{item}</p>)}{state.outline.episodes.map(item => <article key={item.number} className="novel-episode-bar"><div><h3>第 {item.number} 集 · {item.title}</h3><p className="novel-muted">{item.summary}</p><small className="novel-muted">结尾钩子：{item.hook}</small></div></article>)}</div></details>
          {!!state.outline.questions.length && <p className="novel-alert is-error">总纲仍有待确认项：{state.outline.questions.join("；")}</p>}
          <div className="novel-progress"><span><strong>{validEpisodes.length}</strong> / {totalEpisodes} 集已保存正文</span><span>{validEpisodes.length === totalEpisodes ? "目标集数已齐，仍需逐集审阅" : `还缺 ${Math.max(0, totalEpisodes - validEpisodes.length)} 集正文`}</span></div>
          <div className="novel-actions"><button type="button" className="novel-primary" disabled={!!busy || !!state.outline.questions.length || episodeDirty} onClick={startEpisodes}>{validEpisodes.length ? "继续写完全部分集" : "开始写全部分集"}</button><span>逐集使用文字模型，每集完成即保存</span></div>
          <div className="novel-episode-bar"><select aria-label="选择分集正文" value={episodeNumber} onChange={event => chooseEpisode(Number(event.target.value))}>{state.outline.episodes.map(item => <option key={item.number} value={item.number}>第 {item.number} 集 · {item.title}{state.episodes.some(episode => episode.number === item.number) ? "（有正文）" : "（待写）"}</option>)}</select><span className="novel-muted">{episodeDirty ? "本集有未保存修改" : episode ? "已保存正文" : "尚无正文"}</span></div>
          {selectedPlan && <div className="novel-outline"><p>{selectedPlan.summary}</p><details className="novel-evidence"><summary>本集前后连续性</summary><p className="novel-muted">开场：{selectedPlan.continuityIn}</p><p className="novel-muted">结尾：{selectedPlan.continuityOut}</p></details></div>}
          {episode ? <>{episode.documentStatus && <p className="novel-alert">{episode.documentStatus === "read-only" ? "本集制作稿已结构化。这里仅显示原文档的只读文字投影；场次、块身份和制作信息保留，请在本集制作项目继续编辑。" : "本集制作稿暂不可读取，原交接身份保留。请检查原项目和权限，不会新建另一份或覆盖正文。"}</p>}<label className="novel-field">改编正文<textarea data-draft-field={`novel-episode-${episodeNumber}`} className="novel-episode-editor" readOnly={!!episode.documentStatus} value={episodeBody} onChange={event => { if (!episode.documentStatus) { setEpisodeBody(event.target.value); setEpisodeDirty(true); } }} /></label><div className="novel-actions">{!episode.documentStatus && <button type="button" disabled={!!busy || !episodeDirty || !episodeBody.trim()} onClick={saveEpisode}>保存本集正文</button>}<button type="button" disabled={!!busy || episodeDirty} onClick={() => setStage("handoff")}>进入本集制作<ChevronRight size={15} /></button></div></> : <Empty title="这一集还没有正文" text="开始写全部分集后，已完成的各集会依次保存在这里。" />}
        </>}
      </>}
      {stage === "handoff" && <>
        <SectionHeading title="从单集正文进入制作" description="每集建立独立制作项目，正文成为该集剧本文稿。之后在画布中准备镜头、人物场景道具与提示词，再逐批确认媒体制作。" />
        <p className="novel-muted">建立并关联只登记原分集来源，不生成图片、视频或声音，不复制采用或镜头引用。进入本集「创作参考」后，仍需明确选择原著图片为候选、人工采用并确认本镜引用。打开已有项目不写入。</p>
        {!state.outline ? <Empty title="先完成分集正文" text="全剧总纲和各集正文保存后，在这里逐集交接。" /> : <div className="novel-data-list">{state.outline.episodes.map(plan => { const item = validEpisodes.find(episode => episode.number === plan.number); return <article key={plan.number}><header><div><h3>第 {plan.number} 集 · {plan.title}</h3><small>{item?.documentStatus === "unavailable" ? "原制作稿暂不可读取，交接身份保留" : item ? `${Array.from(item.body).length.toLocaleString()} 字符${item.documentStatus ? "只读制作稿" : "改编正文"}` : "正文尚未完成"}</small></div><button type="button" className={item && !item.projectId ? "novel-primary" : ""} disabled={!!busy || !item} onClick={() => { if (item?.projectId) { navigationEpoch.current++; window.location.hash = `#editor/${item.projectId}`; props.onClose(); } else handoff(plan.number); }}>{item?.projectId ? "打开本集制作项目" : "建立本集制作并关联原著"}<ChevronRight size={14} /></button>{item?.projectId && <button type="button" disabled={!!busy} onClick={() => perform("正在核对本集原著来源", signal => associateEpisode(plan.number, signal))}>关联本集原著道具来源</button>}</header><p className="novel-muted">{plan.summary}</p></article>; })}</div>}
      </>}
      </>}
      {state.jobs.length > 0 && <details className="novel-jobs"><summary>文字任务记录 · {state.jobs.length} 条</summary><p className="novel-muted">结果未知时查询原任务，不再次提交。同一任务的运行编号保留。</p>{state.jobs.map(job => <div className="novel-job-row" key={job.key}><span>{JOB_STAGE[job.stage] ?? "文字任务"} · {JOB_STATE[job.state] ?? "待核对"}</span><code>{job.runId}</code><button type="button" disabled={!!busy} onClick={() => perform("正在查询原任务", async signal => { await resumeNovelJob(scope, job.key, signal); await refresh(); setNotice("已读取原任务并核对保存，没有重新提交文字请求。"); })}>查询原任务</button>{!["succeeded", "failed", "cancelled", "rejected"].includes(job.state) && <button type="button" disabled={!!busy} onClick={() => perform("正在取消原任务", async () => { await cancelNovelJob(scope, job.key); await refresh(); setNotice("已请求取消原任务，请继续查询其最终状态。"); })}>取消任务</button>}</div>)}</details>}
    </div></main></fieldset>
  </section>;
}

function SectionHeading({ title, description }: { title: string; description: string }) { return <header className="novel-section-heading"><div><h2>{title}</h2><p>{description}</p></div></header>; }

function NovelPropMaterials({ scope, state, disabled, onBeforeMutation, onRefresh, onOpen }: { scope: NovelScope; state: NovelWorkspaceState; disabled: boolean; onBeforeMutation?: () => Promise<unknown>; onRefresh?: () => Promise<void>; onOpen?: (id: string) => void }) {
  const { session } = useSession();
  const beforeMutation = useRef(onBeforeMutation); beforeMutation.current = onBeforeMutation;
  const ctx = useMemo<AnchorContext>(() => ({ session, projectId: scope.projectId, branchId: scope.branchId, onBeforeMutation: async () => { await beforeMutation.current?.(); } }), [session, scope.projectId, scope.branchId, scope.scriptId]);
  const [materials, setMaterials] = useState<NovelPropMaterial[]>([]);
  const [anchors, setAnchors] = useState<WorkspaceAnchor[]>([]);
  const [targets, setTargets] = useState<Record<string, string>>({});
  const [pending, setPending] = useState("");
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const lock = useRef(false);
  const current = useRef(ctx); current.current = ctx;
  const reload = async () => { const value = await readNovelPropMaterials(ctx, scope, state); if (current.current !== ctx) return; setMaterials(value.materials); setAnchors(value.anchors); };
  useEffect(() => { let alive = true; setError(""); void readNovelPropMaterials(ctx, scope, state).then(value => { if (alive) { setMaterials(value.materials); setAnchors(value.anchors); } }).catch(cause => { if (alive) setError(message(cause)); }); return () => { alive = false; }; }, [ctx, scope, state]);
  const ready = !disabled && state.canonReviewed && !state.canon?.questions.length;
  async function establish(row: NovelPropMaterial) {
    if (lock.current || !ready || !state.canon?.basisHash) return;
    lock.current = true; setPending(row.entity.id); setError(""); setNotice("");
    try {
      await establishNovelPropMaterial(ctx, scope, { canonEntityId: row.entity.id, canonHash: state.canon.basisHash, ...(targets[row.entity.id] ? { targetEntityId: targets[row.entity.id] } : {}) });
      await onRefresh?.(); await reload(); if (current.current === ctx) setNotice("正史来源已关联原生道具。下一步打开道具参考，核对真实素材并明确采用，再为本工程镜头保存固定引用。");
    } catch (cause) { if (current.current === ctx) { setError(message(cause)); await reload().catch(() => {}); } }
    finally { lock.current = false; if (current.current === ctx) setPending(""); }
  }
  if (!state.canon?.entities.some(entity => entity.kind === "prop")) return null;
  return <section className="novel-outline" aria-label="正史道具与制作参考"><h3>正史道具与制作参考</h3><p className="novel-muted">按原著条目身份建立或明确关联本道具，保留来源版本和原文依据。同名不会自动合并。只在本工程连接素材与镜头；分集子工程不会自动复制素材或采用。</p>{!ready && <p className="novel-muted">先保存资料修改并完成本版核对，再建立或关联道具。</p>}{error && <p className="novel-alert is-error" role="alert">{error}</p>}{notice && <p className="novel-alert" role="status">{notice}</p>}{materials.map(row => <article key={row.entity.id} style={{ marginTop: 20 }}><h4>{row.entity.name}</h4><p className="novel-muted">{row.status === "current" ? `已关联道具 ${row.anchor!.title}` : row.status === "stale" ? "关联的正史版本已变化，请重新核对来源；原说明和采用保留。" : row.status === "ambiguous" ? "此正史身份有多个关联，需核对后继续。" : "尚未关联制作道具"}</p><div className="novel-actions">{!row.anchor && <label className="novel-field">关联已有道具<select aria-label={`关联已有道具 ${row.entity.name}`} value={targets[row.entity.id] || ""} disabled={!ready || !!pending} onChange={event => setTargets(previous => ({ ...previous, [row.entity.id]: event.target.value }))}><option value="">建立独立的新道具</option>{anchors.map(anchor => <option key={anchor.id} value={anchor.id}>{anchor.title} · {anchor.id.slice(0, 8)}</option>)}</select></label>}{row.status !== "current" && <button type="button" disabled={!ready || !!pending || row.status === "ambiguous"} onClick={() => void establish(row)}>{pending === row.entity.id ? "正在保存来源关联" : row.status === "stale" ? "核对并更新道具来源" : targets[row.entity.id] ? "确认关联此道具" : "建立正史道具"}</button>}{row.anchor && onOpen && <button type="button" disabled={!!pending || disabled} onClick={() => onOpen(row.anchor!.id)}>打开道具参考 {row.entity.name}</button>}</div><details className="novel-evidence"><summary>来源身份与原文依据</summary><p className="novel-muted" style={{ overflowWrap: "anywhere" }}>条目 {row.entity.id}<br />原著 {state.source?.normalizedHash}<br />章界 {state.source?.chapterRevision} · 资料 {state.canon?.basisHash}</p>{row.entity.evidence.map((item, index) => <blockquote key={index}>{item.quote}<br /><small>原文字符 {item.start}–{item.end}</small></blockquote>)}</details></article>)}</section>;
}
function SettingField({ label, value, onChange }: { label: string; value: string; onChange: (value: string) => void }) { return <label className="novel-field">{label}<input data-draft-field={`novel-settings-${label}`} value={value} maxLength={300} onChange={event => onChange(event.target.value)} /></label>; }

function NovelOutlineRevisionRevisit({ scope }: { scope: NovelScope }) {
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [rows, setRows] = useState<EntityRevisionMeta[] | null>(null);
  const [view, setView] = useState<EntityRevisionView | null>(null);
  const load = async () => {
    setBusy(true); setError(""); setView(null);
    try {
      const entityId = await novelRecordId(scope, "outline", "active");
      const revisions = await listEntityRevisions({ projectId: scope.projectId, branchId: scope.branchId, entityId });
      setRows(revisions);
      if (!revisions.length) setError("服务器没有可回看的旧总纲修订。正文仍在原记录中，需要按新版本重新生成总纲。");
    } catch (err) {
      setRows(null);
      setError(message(err) || "旧总纲修订暂时读不到，请稍后重试。不会改写当前工程。");
    } finally { setBusy(false); }
  };
  const openOne = async (revision: number) => {
    setBusy(true); setError("");
    try {
      const entityId = await novelRecordId(scope, "outline", "active");
      const one = await getEntityRevision({ projectId: scope.projectId, branchId: scope.branchId, entityId }, revision);
      setView(one);
    } catch (err) {
      setView(null);
      setError(message(err) || "这一版总纲读不到，原记录保留。");
    } finally { setBusy(false); }
  };
  const snap = view?.snapshot;
  const title = snap && typeof snap === "object" && snap !== null && "value" in snap && (snap as { value?: { title?: unknown } }).value?.title;
  const shownTitle = typeof title === "string" && title.trim() ? title.trim() : null;
  return <div className="novel-outline-revisit" style={{ marginTop: 16 }} role="region" aria-label="回看旧总纲">
    <p className="novel-muted">只读回看服务器上的旧总纲修订，不会恢复成当前总纲，也不会改写已写分集。</p>
    <div className="novel-actions"><button type="button" disabled={busy} onClick={() => { void load(); }}>{busy && rows === null ? "正在读取修订列表" : "回看旧总纲修订"}</button></div>
    {error && <p className="novel-alert is-error" role="alert">{error}</p>}
    {rows && rows.length > 0 && <ul className="novel-data-list" style={{ marginTop: 12 }}>{rows.map(row => <li key={row.revision}><button type="button" disabled={busy || !row.hasSnapshot} onClick={() => { void openOne(row.revision); }}>修订 {row.revision} · {new Date(row.createdAt).toLocaleString("zh-CN", { timeZone: "Asia/Singapore" })}{row.hasSnapshot ? "" : " · 无快照"}</button></li>)}</ul>}
    {view && <details className="novel-evidence" open style={{ marginTop: 12 }}><summary>修订 {view.revision} 快照（只读）{shownTitle ? ` · ${shownTitle}` : ""}</summary><pre className="novel-original" style={{ whiteSpace: "pre-wrap", maxHeight: 320, overflow: "auto" }}>{view.snapshot === null ? "（删除修订，无快照正文）" : JSON.stringify(view.snapshot, null, 2)}</pre></details>}
  </div>;
}

function Empty({ title, text }: { title: string; text: string }) { return <div className="novel-empty"><FileText size={28} /><h3>{title}</h3><p>{text}</p></div>; }
function message(error: unknown): string { const text = error instanceof Error ? error.message : ""; return text && text.length < 400 && !/https?:|token|api.?key|Bearer|sk-/i.test(text) && /[\u4e00-\u9fff]/.test(text) ? text : "这一步尚未确认完成。原记录保留，请重新读取或查询原任务。"; }

function chapterCount(source: NovelSource) { return source.chapters.filter(item => item.kind !== "frontmatter" && item.kind !== "volume").length; }
