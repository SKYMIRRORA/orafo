"use client";

import { useEffect, useLayoutEffect, useRef, useState, useSyncExternalStore, type KeyboardEvent as ReactKeyboardEvent, type PointerEvent as ReactPointerEvent, type ReactNode } from "react";
import { ArrowUp, AtSign, AudioCut, AudioLines, AudioSeparate, AudioSpeed, AudioSplit, BookOpen, Clapperboard, Copy, Download, Eraser, ExtractFrame, Film, ImageIcon, Images, ImageUpscale, LayoutGrid, Maximize2, Minimize2, Plus, Reference, RefreshCw, RemoveCaptions, Repaint, Scissors, SquareStack, Storyboard, Upload, VideoGenerate, X, Zap } from "./canvas-icons";
import { toast } from "sonner";
import { ComposerMic } from "@/components/canvas/composer-mic";
import { AudioOutputMenu, CameraButton, CiteButton, LookAdvanced, LookSettings, LookTries, ModelMenu, MovementPicker, RecipeButton, VideoModeMenu } from "@/components/canvas/node-look";
import { insertDictationText } from "@/lib/orafo/dictation";
import { getComposerModels, getComposerModelsServerSnapshot, subscribeComposerModels, writeComposerModel } from "@/lib/orafo/composer-picks";
import { generationQuoteLabel, quoteError, quoteGeneration, type GenerationQuote } from "@/lib/orafo/generation-quote";
import { audioCardModels, pickModel, STUDIO_LIMIT, studioHint, toggleIntent, useModelCatalog, type MediaComposeRequest } from "@/lib/orafo/model-catalog";
import { audioSpeechLanguage, DEFAULT_AUDIO_OUTPUT, polishAudioDescription, spokenAudioText, type AudioOutput } from "@/lib/orafo/node-look";
import { fillNodePrompt, isAudioNode, isEditNode, nodeStudioKind, referenceFacts, type NodeStudio } from "@/lib/orafo/node-studio";
import { ScriptDocumentCard } from "@/components/canvas/script-document-card";
import { scriptNodeSummary } from "@/lib/orafo/script-document";
import { ScriptSetterWorkspace, type ScriptSetterCastIntent, type ScriptSetterContext, type ScriptSetterSubmitResult } from "@/components/canvas/script-setter-workspace";
import { ScriptSetterWaiting } from "@/components/canvas/script-setter";
import type { ScriptSetterPreview, ScriptSetterSelectionV2 } from "@/lib/orafo/script-setter-v2";
import type { NodeKind } from "@/lib/studio";
import "./node-prompt.css";

const AUDIO_TOOLS = [
  { id: "trim", label: "剪取", text: "截取这一句里需要留下的一段。", icon: Scissors },
  { id: "rate", label: "变速", text: "调整这一句的语速。", icon: AudioSpeed },
  { id: "split", label: "智能切分", text: "按语句把这一段声音切开。", icon: AudioSplit },
  { id: "custom", label: "自定义切分", text: "按指定位置切开这一段声音。", icon: AudioCut },
];
const VIDEO_TOOLS = [
  { id: "hd", label: "高清", text: "在现有画面上提高清晰度。", icon: ImageUpscale },
  { id: "redraw", label: "片段重抽", text: "按这段描述重新做这一段。", icon: RefreshCw },
  { id: "frames", label: "逐帧拉片", text: "逐帧检查这一段。", icon: Film },
  { id: "captions", label: "智能去字幕", text: "去掉画面里的字幕。", icon: RemoveCaptions },
  { id: "split-av", label: "音视频分离", text: "把这一段的声音和画面分开。", icon: AudioSeparate },
  { id: "erase", label: "主体消除", text: "去掉画面里指定的主体。", icon: Eraser },
  { id: "title", label: "创意片头", text: "为这一段加一个片头。", icon: Clapperboard },
];
export function NodeMovementControl({ movement, onMovement }: { movement: string; onMovement: (value: string) => void }) {
  return <MovementPicker movement={movement} onMovement={onMovement} />;
}

export function NodePrompt(props: {
  nodeId: string;
  title: string;
  kind: NodeKind;
  value: string;
  poster?: boolean;
  image?: string;
  notes?: string;
  canDictate?: boolean;
  onChange: (value: string) => void;
  onGenerate: () => void;
  onDispatch?: (request: MediaComposeRequest) => void;
  generateBlocked?: string | null;
  quoteLabel?: string | null;
  quotePending?: boolean;
  quoteBlocked?: string | null;
  onOpenScript: () => void;
  onUpload?: () => void;
  onDuplicate?: () => void;
  onCopy?: () => void;
  onClear?: () => void;
  onStill?: () => void;
  onRepaint?: () => void;
  repaintBlocked?: string | null;
  onOpenStoryboard?: () => void;
  onOpenTimeline?: () => void;
  updatedAt?: number;
  links?: { id: string; title: string; kind: string; image?: string; text?: string }[];
  onLocate?: (id: string) => void;
  layoutToken: string;
  ratio?: string;
  onRatio?: (ratio: string) => void;
  count?: number;
  onCount?: (count: number) => void;
  projectStyle?: string;
  onProjectStyle?: (style: string) => void;
  styleLocked?: boolean;
  duration?: number;
  onDuration?: (seconds: number) => void;
  movement?: string;
  onMovement?: (movement: string) => void;
  onNotes?: (value: string) => void;
  suggestion?: string;
  onUseSuggestion?: () => void;
  continuity?: ReactNode;
  valueLimit?: number;
  valueHint?: string;
  /** Writing card. Keeps the image and video composers off this node. */
  text?: boolean;
  textModel?: string;
  referencePicking?: boolean;
  onReferencePick?: () => void;
  mentions?: { id: string; title: string; kind?: string }[];
  audioOutput?: AudioOutput;
  onAudioOutput?: (value: AudioOutput) => void;
  speechReady?: boolean;
  /** Draft for an empty script generator. Does not write the screenplay until send. */
  scriptAsk?: string;
  scriptSetterKey?: number;
  scriptSetterContext?: ScriptSetterContext | null;
  onScriptSetterPreview?: (selection: ScriptSetterSelectionV2) => Promise<ScriptSetterPreview>;
  onScriptSetterSubmit?: (selection: ScriptSetterSelectionV2, preview: ScriptSetterPreview) => Promise<ScriptSetterSubmitResult>;
  scriptSetterCastIntent?: ScriptSetterCastIntent;
  scriptSetterPendingRunId?: string;
  onScriptSetterRecover?: (runId: string) => Promise<ScriptSetterSubmitResult>;
  onScriptFromCast?: () => void;
  scriptBusy?: boolean;
  onScriptAsk?: (text: string) => void;
}) {
  const [lineMode, setLineMode] = useState(false);
  const [mentionOpen, setMentionOpen] = useState(false);
  const [mentionQuery, setMentionQuery] = useState("");
  const [mentionIndex, setMentionIndex] = useState(0);
  const [audioQuote, setAudioQuote] = useState<GenerationQuote | null>(null);
  const [audioQuoteError, setAudioQuoteError] = useState<string | null>(null);
  const [audioQuoteLoading, setAudioQuoteLoading] = useState(false);
  const audioCard = isAudioNode({ title: props.title, poster: props.poster });
  const studio = props.text ? "text" : nodeStudioKind({ kind: props.kind, poster: props.poster, line: lineMode, title: props.title });
  const lineStudio = studio === "audio" && !audioCard;
  const scriptEmpty = studio === "script" && scriptNodeSummary(props.value) === "还没有内容";
  const shown = lineStudio ? (props.notes ?? "") : props.value;
  const [ask, setAsk] = useState(props.scriptAsk ?? "");
  const [setterOpen, setSetterOpen] = useState(scriptEmpty);
  const setterLifecycle = useRef({ nodeId: props.nodeId, intent: props.scriptSetterKey, document: props.value });
  useEffect(() => { setAsk(props.scriptAsk ?? ""); }, [props.nodeId, props.scriptAsk]);
  useEffect(() => {
    const previous = setterLifecycle.current;
    setterLifecycle.current = { nodeId: props.nodeId, intent: props.scriptSetterKey, document: props.value };
    if (previous.intent !== props.scriptSetterKey) setSetterOpen(true);
    else if (previous.nodeId !== props.nodeId) setSetterOpen(scriptEmpty);
    else if (previous.document !== props.value && !scriptEmpty) setSetterOpen(false);
  }, [props.nodeId, props.scriptSetterKey, scriptEmpty, props.value]);
  const write = (next: string) => { if (lineStudio) props.onNotes?.(next); else props.onChange(next); };
  const [box, setBox] = useState<{ left: number; top: number; width: number; maxHeight?: number; fittedText: number; toolbarLeft: number; toolbarTop: number; toolbarMaxWidth: number; menuWidth: number; menuShift: number; menuAbove: boolean; menuOverlay: boolean; menuMaxHeight: number; menuTop: number; menuBottom: number } | null>(null);
  const [tools, setTools] = useState(false);
  const [expanded, setExpanded] = useState(false);
  const [textHeight, setTextHeight] = useState(96);
  const savedModels = useSyncExternalStore(subscribeComposerModels, getComposerModels, getComposerModelsServerSnapshot);
  const panel = useRef<HTMLElement>(null);
  const editbar = useRef<HTMLDivElement>(null);
  const field = useRef<HTMLTextAreaElement>(null);
  const models = useModelCatalog();
  const mediaKind = studio === "video" || studio === "audio" ? studio : "image";
  const catalogKind = studio === "audio" ? "audio" : studio === "video" ? "video" : "image";
  const cardModels = audioCardModels(models);
  const modelId = (audioCard || catalogKind === "audio") ? (savedModels.audio ?? "seed-audio-1.0") : savedModels[catalogKind];
  const model = audioCard ? (cardModels.find(item => item.id === modelId) ?? cardModels[0]) : pickModel(models, catalogKind, modelId);
  const chooseModel = (id: string) => {
    if (audioCard || catalogKind === "audio") writeComposerModel("audio", id);
    else if (catalogKind === "image" || catalogKind === "video") writeComposerModel(catalogKind, id);
  };
  const limit = audioCard ? 2000 : studio === "script" ? 24000 : studio === "text" ? 8000 : !lineStudio && props.valueLimit ? props.valueLimit : STUDIO_LIMIT[mediaKind];
  const speech = audioCard && !!model?.ready;
  const spokenLine = spokenAudioText(shown);
  const speechLimit = audioCard ? 2000 : 600;
  const speechTooLong = speech && Array.from(spokenLine).length > speechLimit;
  useEffect(() => {
    if (!speech || !spokenLine || speechTooLong) {
      setAudioQuote(null);
      setAudioQuoteError(speechTooLong ? (audioCard ? "音频描述最多 2000 字" : "配音一句最多 600 字") : null);
      setAudioQuoteLoading(false);
      return;
    }
    let cancelled = false;
    setAudioQuoteLoading(true);
    const timer = window.setTimeout(() => {
      void quoteGeneration([{ modality: "speech", calls: 1, characters: Array.from(spokenLine).length, ...(audioCard && model?.id ? { model: model.id } : {}) }]).then(quote => {
        if (cancelled) return;
        setAudioQuote(quote);
        setAudioQuoteError(null);
        setAudioQuoteLoading(false);
      }, error => {
        if (cancelled) return;
        setAudioQuote(null);
        setAudioQuoteError(quoteError(error));
        setAudioQuoteLoading(false);
      });
    }, 400);
    return () => { cancelled = true; window.clearTimeout(timer); };
  }, [speech, audioCard, model?.id, spokenLine, speechTooLong]);
  const spoken = (text: string) => {
    const previous = scriptEmpty ? ask : shown;
    const next = insertDictationText(previous, field.current?.selectionStart ?? previous.length, field.current?.selectionEnd ?? previous.length, limit, text);
    if (next.status === "full") { toast.error("这里已经写满了，语音没有写进去"); return; }
    if (scriptEmpty) setAsk(next.value);
    else write(next.value);
    requestAnimationFrame(() => field.current?.setSelectionRange(next.caret, next.caret));
  };
  const sendAsk = () => {
    const text = ask.trim();
    if (!text) { toast.info("先写下要生成的分镜脚本"); return; }
    if (props.scriptBusy) { toast.info("这一次还在写，请等它结束"); return; }
    props.onScriptAsk?.(text);
  };
  useEffect(() => { setLineMode(false); setTools(false); setMentionOpen(false); }, [props.nodeId]);
  const placeRef = useRef<() => void>(() => undefined);
  const mounted = box !== null;
  const hasBar = !audioCard && (studio === "video" || studio === "audio");
  const mentionItems = (props.mentions ?? []).filter(item => {
    const query = mentionQuery.trim().toLowerCase();
    return !query || item.title.toLowerCase().includes(query);
  }).slice(0, 8);
  const watchMention = (value: string, caret: number) => {
    const match = value.slice(0, caret).match(/@([^\s@]*)$/);
    if (!match) { setMentionOpen(false); return; }
    setMentionQuery(match[1]);
    setMentionIndex(0);
    setMentionOpen(true);
  };
  const pickMention = (item: { title: string }) => {
    const value = shown;
    const caret = field.current?.selectionStart ?? value.length;
    const before = value.slice(0, caret).replace(/@([^\s@]*)$/, () => `@${item.title} `);
    const next = Array.from(`${before}${value.slice(caret)}`).slice(0, limit).join("");
    write(next);
    setMentionOpen(false);
    const pos = Math.min(before.length, next.length);
    requestAnimationFrame(() => { field.current?.focus(); field.current?.setSelectionRange(pos, pos); });
  };
  const openMentions = () => {
    const value = shown;
    const caret = field.current?.selectionStart ?? value.length;
    const before = value.slice(0, caret);
    const insert = /@([^\s@]*)$/.test(before) ? "" : `${before && !before.endsWith(" ") ? " " : ""}@`;
    const next = Array.from(`${before}${insert}${value.slice(caret)}`).slice(0, limit).join("");
    if (next === value && insert) { toast.info("描述写满了，引用没有写进去"); return; }
    write(next);
    const pos = Math.min(before.length + insert.length, next.length);
    setMentionQuery("");
    setMentionIndex(0);
    setMentionOpen(true);
    requestAnimationFrame(() => { field.current?.focus(); field.current?.setSelectionRange(pos, pos); });
  };
  useEffect(() => {
    if (!mentionOpen) return;
    const close = (event: PointerEvent) => {
      const target = event.target;
      if (!(target instanceof Node)) return;
      if (field.current?.contains(target)) return;
      if (target instanceof Element && target.closest(".node-audio-mentions")) return;
      setMentionOpen(false);
    };
    document.addEventListener("pointerdown", close, true);
    return () => document.removeEventListener("pointerdown", close, true);
  }, [mentionOpen]);
  const onMentionKey = (event: ReactKeyboardEvent<HTMLTextAreaElement>) => {
    if (!audioCard) return;
    if (!mentionOpen) return;
    if (!mentionItems.length) {
      if (event.key === "Escape") { event.preventDefault(); setMentionOpen(false); }
      return;
    }
    const index = Math.min(mentionIndex, mentionItems.length - 1);
    if (event.key === "ArrowDown") { event.preventDefault(); setMentionIndex((index + 1) % mentionItems.length); }
    else if (event.key === "ArrowUp") { event.preventDefault(); setMentionIndex((index - 1 + mentionItems.length) % mentionItems.length); }
    else if (event.key === "Enter" || event.key === "Tab") { event.preventDefault(); pickMention(mentionItems[index]); }
    else if (event.key === "Escape") { event.preventDefault(); setMentionOpen(false); }
  };
  // Pan, zoom and node moves only re-measure, before paint, so the editor stays on its card.
  useLayoutEffect(() => {
    const place = () => {
      const node = document.querySelector<HTMLElement>(`article.free-node[data-node="${CSS.escape(props.nodeId)}"]`);
      const root = node?.closest<HTMLElement>(".free-workspace");
      if (!node || !root || root.getAttribute("data-view") !== "workflow") { setBox(null); return; }
      const nodeBox = (node.querySelector(".free-frame") ?? node).getBoundingClientRect();
      const canvas = root.querySelector<HTMLElement>(".workspace-main")?.getBoundingClientRect() ?? root.getBoundingClientRect();
      const leftLimit = Math.max(12, canvas.left + 12);
      let rightLimit = Math.min(window.innerWidth - 12, canvas.right - 12);
      const wideScript = props.kind === "script" && !scriptEmpty;
      const float = document.querySelector<HTMLElement>(".workspace-assistant.is-floating");
      const floatBox = float && getComputedStyle(float).display !== "none" ? float.getBoundingClientRect() : null;
      if (floatBox && floatBox.width > 0) rightLimit = Math.min(rightLimit, floatBox.left - 16);
      const availableWidth = Math.max(1, rightLimit - leftLimit);
      const width = Math.min(availableWidth, wideScript ? 860 : expanded ? 720 : Math.max(audioCard ? 560 : 520, nodeBox.width));
      const left = Math.max(leftLimit, Math.min(nodeBox.left, rightLimit - width));
      const mobileNav = root.querySelector<HTMLElement>(".workspace-mobile-nav");
      const headerHeight = Number.parseFloat(getComputedStyle(root).getPropertyValue("--workspace-header-height")) || 54;
      const viewSwitch = root.querySelector<HTMLElement>(".workspace-view-switch");
      const topLimit = Math.max(canvas.top + 12, root.getBoundingClientRect().top + headerHeight + 12, viewSwitch?.getBoundingClientRect().bottom ? viewSwitch.getBoundingClientRect().bottom + 12 : 0, mobileNav?.getBoundingClientRect().bottom ? mobileNav.getBoundingClientRect().bottom + 12 : 0);
      const canvasDock = root.querySelector<HTMLElement>(".canvas-tool-dock")?.getBoundingClientRect();
      const mobileDock = window.innerWidth <= 800 && canvasDock && canvasDock.width > canvasDock.height * 2;
      // Leave the shared bottom tools available when the editor crosses their row.
      const crossesDock = canvasDock && left < canvasDock.right && left + width > canvasDock.left;
      const canvasBottom = Math.min(window.innerHeight - 12, canvas.bottom - 12);
      const bottomLimit = mobileDock ? Math.min(canvasBottom, canvasDock.top - 72) : crossesDock ? Math.min(canvasBottom, canvasDock.top - 12) : canvasBottom;
      const roomBelow = Math.max(0, bottomLimit - nodeBox.bottom - 10);
      const roomAbove = Math.max(0, nodeBox.top - topLimit - 12);
      const wantedText = expanded ? Math.max(textHeight, 280) : textHeight;
      const natural = panel.current?.scrollHeight || 0;
      const fieldHeight = field.current?.offsetHeight || wantedText;
      const chrome = natural > fieldHeight ? natural - fieldHeight : 0;
      const room = Math.max(roomBelow, roomAbove);
      const fittedText = wideScript || chrome === 0 ? wantedText : Math.max(72, Math.min(wantedText, Math.floor(room - chrome)));
      const availableHeight = Math.max(0, bottomLimit - topLimit);
      const maxHeight = wideScript ? Math.min(640, availableHeight) : availableHeight;
      const height = Math.min(maxHeight, wideScript ? natural || 320 : Math.max(natural || 220, chrome + fittedText));
      const toolbarHeight = editbar.current?.getBoundingClientRect().height || 44;
      let top = nodeBox.bottom + 10;
      if (height > roomBelow && roomAbove >= roomBelow) top = nodeBox.top - height - 12;
      top = Math.max(topLimit, Math.min(top, Math.max(topLimit, bottomLimit - height)));
      const menuWidth = Math.min(560, availableWidth);
      const menuLeft = Math.max(leftLimit, Math.min(left, rightLimit - menuWidth));
      const spaceAbove = Math.max(0, top - topLimit - 12);
      const spaceBelow = Math.max(0, bottomLimit - top - height - 12);
      const menuAbove = spaceAbove >= spaceBelow;
      // A short viewport or expanded editor can leave neither side usable.
      // In that case, keep the independent menu inside the canvas's safe area.
      const menuOverlay = Math.max(spaceAbove, spaceBelow) < 160;
      const menuMaxHeight = Math.min(560, window.innerWidth <= 800 || menuOverlay ? Math.max(0, bottomLimit - topLimit) : menuAbove ? spaceAbove : spaceBelow);
      const toolbarMaxWidth = Math.min(720, availableWidth);
      const toolbarWidth = Math.min(toolbarMaxWidth, editbar.current?.getBoundingClientRect().width || toolbarMaxWidth);
      const next = {
        left, top, width, maxHeight, fittedText,
        toolbarLeft: Math.max(leftLimit, Math.min(nodeBox.left + nodeBox.width / 2 - toolbarWidth / 2, rightLimit - toolbarWidth)),
        toolbarTop: Math.max(topLimit, Math.min(nodeBox.top - toolbarHeight - 12, bottomLimit - toolbarHeight)),
        toolbarMaxWidth, menuWidth,
        menuShift: menuLeft - left,
        menuAbove, menuOverlay, menuMaxHeight,
        menuTop: topLimit,
        menuBottom: Math.max(12, window.innerHeight - bottomLimit),
      };
      setBox(previous => previous && Object.keys(next).every(key => previous[key as keyof typeof next] === next[key as keyof typeof next]) ? previous : next);
    };
    placeRef.current = place;
    place();
  }, [props.nodeId, props.kind, props.layoutToken, expanded, mounted, hasBar, scriptEmpty, audioCard, textHeight]);
  // Observers follow structure only, so panning no longer tears them down, and coalesce to one measurement per frame.
  useEffect(() => {
    let frame = 0;
    const schedule = () => { if (!frame) frame = requestAnimationFrame(() => { frame = 0; placeRef.current(); }); };
    const root = document.querySelector(".free-workspace");
    root?.addEventListener("scroll", schedule, true);
    window.addEventListener("resize", schedule);
    const observer = new MutationObserver(schedule);
    if (root) observer.observe(root, { attributes: true, attributeFilter: ["class"] });
    const size = new ResizeObserver(schedule);
    const canvas = root?.querySelector(".workspace-main");
    if (canvas) size.observe(canvas);
    if (panel.current) size.observe(panel.current);
    if (editbar.current) size.observe(editbar.current);
    return () => {
      cancelAnimationFrame(frame);
      observer.disconnect();
      size.disconnect();
      root?.removeEventListener("scroll", schedule, true);
      window.removeEventListener("resize", schedule);
    };
  }, [mounted, hasBar]);
  useEffect(() => { setTools(false); }, [props.nodeId]);
  const [autoCite, setAutoCite] = useState(false);
  useEffect(() => {
    try { setAutoCite(localStorage.getItem("orafo.node-look.auto-cite") === "1"); } catch { /* 这台浏览器可以不记 */ }
  }, []);
  const toggleCite = (on: boolean) => {
    setAutoCite(on);
    try { localStorage.setItem("orafo.node-look.auto-cite", on ? "1" : "0"); } catch { /* 这一页仍然记住 */ }
  };
  useEffect(() => {
    if (!tools) return;
    const close = (event: PointerEvent) => {
      const root = document.querySelector(".node-prompt");
      if (root && event.target instanceof Node && root.contains(event.target)) return;
      setTools(false);
    };
    const onKey = (event: KeyboardEvent) => { if (event.key === "Escape") setTools(false); };
    window.addEventListener("pointerdown", close, true);
    window.addEventListener("keydown", onKey);
    return () => { window.removeEventListener("pointerdown", close, true); window.removeEventListener("keydown", onKey); };
  }, [tools]);
  const audioCited = audioCard ? citedAudio(shown, props.mentions ?? []) : [];
  const dropMention = (title: string) => {
    const pattern = new RegExp(`@${title.replace(/[.*+?^${}()|[\]\\]/g, "\\$&")}(?=\\s|$)`);
    write(shown.replace(pattern, "").replace(/[ \t]{2,}/g, " ").replace(/\n{3,}/g, "\n").trim());
  };
  if (studio === "script" && props.onScriptSetterSubmit && setterOpen) {
    const context = props.scriptSetterContext;
    if (!context || !props.onScriptSetterPreview) return <ScriptSetterWaiting onClose={() => setSetterOpen(false)}><p role="status">正在核对当前账号、工程和设定服务，请稍候。</p></ScriptSetterWaiting>;
    const scopeKey = JSON.stringify([context.cacheScope.authorityId, context.cacheScope.dataEpoch, context.cacheScope.workspaceId, context.cacheScope.actorId, context.cacheScope.accessEpoch, context.projectId, context.branchId, context.nodeId]);
    return <ScriptSetterWorkspace key={scopeKey} context={context} seed={props.scriptAsk} busy={props.scriptBusy} onClose={() => setSetterOpen(false)} onPreview={props.onScriptSetterPreview} onSubmit={props.onScriptSetterSubmit} onWrite={() => { setSetterOpen(false); props.onOpenScript(); }} onFromCast={props.onScriptFromCast} canDictate={props.canDictate} castIntent={props.scriptSetterCastIntent} pendingRunId={props.scriptSetterPendingRunId} onRecover={props.onScriptSetterRecover} />;
  }
  if (scriptEmpty && props.onScriptSetterSubmit) return null;
  if (!box) return null;
  if (isEditNode({ title: props.title, poster: props.poster })) {
    return <section ref={panel} className="node-prompt canvas-surface is-edit" style={{ left: box.left, top: box.top, width: Math.min(box.width, 420) }} aria-label="智能剪辑">
      <p>用已有镜头和时间线来剪。这里不新生成成片。</p>
      <div className="node-prompt-chips">
        <button type="button" onClick={() => props.onOpenTimeline?.()}>打开时间线</button>
      </div>
    </section>;
  }
  const run = (action?: () => void) => { setTools(false); action?.(); };
  const nodeActions = [
    { label: "复制描述", detail: "复制到剪贴板", icon: <Copy size={16} />, action: props.onCopy },
    { label: "复制节点", detail: "在画布上再放一个", icon: <SquareStack size={16} />, action: props.onDuplicate },
    { label: "回到故事板", detail: "用对话和素材看这个节点", icon: <Storyboard size={16} />, action: props.onOpenStoryboard },
    ...(props.onClear ? [{ label: "去掉画面", detail: "描述和节点还在", icon: <Images size={16} />, action: props.onClear }] : []),
  ].filter(item => item.action);
  const bar = audioCard ? [] : studio === "video" ? VIDEO_TOOLS : lineStudio ? AUDIO_TOOLS : [];
  const active = shown.split("\n").map(row => row.trim());
  const citeLinks = (props.links ?? []).filter(link => !(studio === "script" && link.kind === "script"));
  const fill = () => {
    const next = fillNodePrompt(shown, referenceFacts(citeLinks), limit);
    if (!next.added) { toast.info("这些引用已经在描述里"); return; }
    write(next.text);
    toast.success(`已写入 ${next.added} 条引用`);
  };
  const send = () => {
    if (studio === "text") return;
    const cited = autoCite && (studio === "image" || studio === "video") ? fillNodePrompt(shown, referenceFacts(citeLinks), limit) : { text: shown, added: 0 };
    if (cited.added) write(cited.text);
    const text = cited.text.trim();
    if (!text) return;
    if (speech && (!props.speechReady || audioQuoteLoading || audioQuoteError || speechTooLong || !spokenLine)) return;
    if (props.onDispatch) {
      const output = props.audioOutput ?? DEFAULT_AUDIO_OUTPUT;
      props.onDispatch({ modality: studio === "audio" ? "audio" : studio === "video" ? "video" : "image", text, modelId: model?.id ?? "", modelName: model?.name ?? "", ready: !!model?.ready, capability: model?.capability, configuredModel: model?.configuredModel, cardId: props.nodeId, canFocus: true, ...(audioCard ? { audio: { language: audioSpeechLanguage(output.language), speech, model: model?.id, sampleRate: Number((output.rate || "24k").replace("k", "000")), format: output.format } } : {}) });
      return;
    }
    if (studio === "image") props.onGenerate();
  };
  const dispatch = () => {
    if (!shown.trim()) { toast.info(studio === "audio" ? "先写这一句台词" : studio === "video" ? "先写这一镜怎么动" : "先写画面描述"); return; }
    if (!model && (studio === "video" || studio === "audio" || (studio === "image" && props.onDispatch))) {
      toast.info(studio === "audio" ? "先选一个音频模型再发送" : studio === "video" ? "先选一个视频模型再发送" : "先选一个图片模型再发送");
      return;
    }
    if (model || studio !== "image") send();
    else props.onGenerate();
  };
  const picture: { label: string; detail: string; icon: ReactNode; disabled?: boolean; action?: () => void }[] = props.kind === "script"
    ? [{ label: "编辑", detail: "查看并修改详细内容", icon: <BookOpen size={16} />, action: props.onOpenScript }]
    : [{ label: studio === "audio" ? "配这一句" : studio === "video" ? "生成这一段" : "生成当前画面", detail: props.generateBlocked || props.quoteBlocked || (props.quotePending ? "正在核价" : props.quoteLabel ? `本次 ${props.quoteLabel}` : studio === "audio" ? "用当前配音读这句" : studio === "video" ? "按这段描述做这一镜" : "按这段描述出图"), icon: studio === "audio" ? <AudioLines size={16} /> : studio === "video" ? <VideoGenerate size={16} /> : <ImageIcon size={16} />, disabled: studio === "image" && (!!props.generateBlocked || !!props.quoteBlocked || !!props.quotePending), action: dispatch }];
  if (props.onUpload && props.kind !== "script") picture.push({ label: "上传画面", detail: "作为这个节点的参考", icon: <Upload size={16} />, action: props.onUpload });
  if (props.onStill) picture.push({ label: "抽出静帧", detail: "从已有视频取一帧", icon: <ExtractFrame size={16} />, action: props.onStill });
  if (props.onRepaint) picture.push({ label: "局部重绘", detail: props.repaintBlocked || "只改画面的一块", icon: <Repaint size={16} />, disabled: !!props.repaintBlocked, action: props.onRepaint });
  const opensTimeline = (id: string) => id === "frames" || id === "trim" || id === "rate" || id === "split" || id === "custom";
  const toggleTool = (item: { id: string; text: string }) => {
    if (opensTimeline(item.id) && props.onOpenTimeline) { props.onOpenTimeline(); return; }
    if (item.id === "redraw") { send(); return; }
    write(toggleIntent(shown, item.text, !active.includes(item.text), limit));
  };
  const resize = (event: ReactPointerEvent<HTMLButtonElement>) => {
    event.preventDefault();
    event.stopPropagation();
    const startY = event.clientY;
    const start = textHeight;
    const move = (pointer: PointerEvent) => setTextHeight(Math.max(72, Math.min(520, start + pointer.clientY - startY)));
    const up = () => { window.removeEventListener("pointermove", move); window.removeEventListener("pointerup", up); };
    window.addEventListener("pointermove", move);
    window.addEventListener("pointerup", up);
  };
  const freePrompt = !props.continuity;
  const pictureRefs = (props.links ?? []).filter(link => link.image);
  return <>
    {bar.length > 0 && <div ref={editbar} className="node-editbar" style={{ left: box.toolbarLeft, top: box.toolbarTop, maxWidth: box.toolbarMaxWidth }} role="toolbar" aria-label={studio === "audio" ? "声音调整" : "片段调整"}>
      {bar.map(item => {
        const Icon = item.icon;
        return <button type="button" key={item.id} className={active.includes(item.text) ? "is-on" : ""} aria-pressed={active.includes(item.text)} title={item.id === "redraw" ? "按当前描述重新生成这一段" : opensTimeline(item.id) && props.onOpenTimeline ? "打开时间线调整这一段" : "写进当前要求"} onClick={() => toggleTool(item)}><i aria-hidden="true"><Icon size={16} /></i>{item.label}</button>;
      })}
      {props.onStill && studio === "video" && <button type="button" onClick={props.onStill}><i aria-hidden="true"><ExtractFrame size={18} /></i>抽出静帧</button>}
      {props.image && <a href={props.image} download target="_blank" rel="noreferrer" aria-label="打开当前画面"><i aria-hidden="true"><Download size={18} /></i>打开画面</a>}
    </div>}
    <section ref={panel} className={`node-prompt canvas-surface is-${studio}${audioCard ? " is-sound" : ""}${expanded ? " is-expanded" : ""}${scriptEmpty ? " is-asking" : ""}`} style={{ left: box.left, top: box.top, width: box.width, maxHeight: box.maxHeight, ["--node-text" as string]: `${box.fittedText}px` }} data-studio={studio} aria-label={audioCard ? "音频节点" : scriptEmpty ? "脚本生成" : studioLabel(studio)}>
      {tools && studio !== "text" && !audioCard && <div className={`node-capability${box.menuAbove ? " is-above" : " is-below"}`} style={window.innerWidth > 800 ? { left: box.menuOverlay ? box.left + box.menuShift : box.menuShift, width: box.menuWidth, maxHeight: box.menuMaxHeight, position: box.menuOverlay ? "fixed" : undefined, top: box.menuOverlay ? box.menuTop : undefined, bottom: box.menuOverlay ? "auto" : undefined } : { bottom: box.menuBottom, maxHeight: box.menuMaxHeight }} role="dialog" aria-label="当前节点能力">
        <button type="button" className="node-capability-close" aria-label="关闭能力菜单" onClick={() => setTools(false)}><X size={16} /></button>
        <h3>画面</h3>
        <div className="node-capability-grid">{picture.map(item => <button type="button" key={item.label} disabled={item.disabled} title={item.disabled ? item.detail : undefined} onClick={() => run(item.action)}><span>{item.icon}</span><strong>{item.label}<small>{item.detail}</small></strong></button>)}</div>
        <h3>这个节点</h3>
        <div className="node-capability-grid">{nodeActions.map(item => <button type="button" key={item.label} onClick={() => run(item.action)}><span>{item.icon}</span><strong>{item.label}<small>{item.detail}</small></strong></button>)}</div>
      </div>}
      <div className="node-prompt-body">
      {(studio === "script" && !scriptEmpty || studio === "video" || lineStudio) && <header>
        {(studio === "video" || lineStudio) && <div className="node-prompt-modes" role="tablist" aria-label="这一镜的输入"><button type="button" role="tab" aria-selected={!lineMode} onClick={() => setLineMode(false)}>画面</button><button type="button" role="tab" aria-selected={lineMode} onClick={() => setLineMode(true)}>台词</button></div>}
        {studio === "script" && <button type="button" className="node-prompt-tools" aria-expanded={tools} aria-label="打开能力菜单" onClick={() => setTools(open => !open)}><LayoutGrid size={15} /></button>}
        {studio === "script" && props.onScriptSetterSubmit && <button type="button" className="node-prompt-setter" aria-label="打开剧本设定器" onClick={() => setSetterOpen(true)}>剧本设定</button>}
        <button type="button" aria-label={expanded ? "缩小节点对话" : "放大节点对话"} onClick={() => setExpanded(value => !value)}>{expanded ? <Minimize2 size={14} /> : <Maximize2 size={14} />}</button>
      </header>}
      {studio === "image" && <div className="node-prompt-top">
        <LookTries onUpload={props.onUpload} onRepaint={props.onRepaint} repaintBlocked={props.repaintBlocked} style={props.projectStyle} onStyle={props.onProjectStyle} styleLocked={props.styleLocked} />
        <button type="button" className="node-prompt-expand" aria-label={expanded ? "缩小节点对话" : "放大节点对话"} onClick={() => setExpanded(value => !value)}>{expanded ? <Minimize2 size={15} /> : <Maximize2 size={15} />}</button>
      </div>}
      {audioCard && <div className="node-prompt-top">
        <button type="button" className="node-audio-ref" aria-pressed={!!props.referencePicking} title="在当前画布中添加参考" onClick={() => props.onReferencePick?.()}><Plus size={14} />参考</button>
        <button type="button" className="node-prompt-expand" aria-label={expanded ? "缩小节点对话" : "放大节点对话"} onClick={() => setExpanded(value => !value)}>{expanded ? <Minimize2 size={15} /> : <Maximize2 size={15} />}</button>
      </div>}
      {audioCard && audioCited.length > 0 && <div className="node-audio-cited" aria-label="已引用">{audioCited.map(item => <span key={item.id}><button type="button" onClick={() => props.onLocate?.(item.id)}>{item.title}</button><button type="button" aria-label={`去掉对${item.title}的引用`} onClick={() => dropMention(item.title)}><X size={12} /></button></span>)}</div>}
      {studio !== "text" && !audioCard && !!pictureRefs.length && <div className="node-prompt-refs" aria-label="参考图">{pictureRefs.map((link, index) => <button type="button" key={link.id} onClick={() => props.onLocate?.(link.id)} title={link.title}><img src={link.image} alt="" /><b>{index + 1}</b></button>)}</div>}
      {studio !== "audio" && studio !== "text" && props.continuity}
      {studio === "script" && scriptEmpty ? <textarea ref={field} data-voice-ignore aria-label="分镜脚本要求" placeholder="写下要生成的分镜脚本" value={ask} maxLength={limit} onChange={event => setAsk(event.target.value)} /> : studio === "script" ? <ScriptDocumentCard title={props.title || "未命名剧本"} updatedAt={props.updatedAt} document={props.value} onEdit={props.onOpenScript} /> : <textarea ref={field} data-voice-ignore aria-label={audioCard ? "音频描述" : lineStudio ? "台词" : studio === "text" ? "节点文字" : "当前节点描述"} placeholder={audioCard ? "描述你想要的音频效果，可用 @ 引用音频" : placeholder(studio)} value={shown} maxLength={limit} onChange={event => { write(event.target.value); if (audioCard) watchMention(event.target.value, event.target.selectionStart ?? event.target.value.length); }} onKeyDown={onMentionKey} />}
      {audioCard && mentionOpen && <div className="node-audio-mentions" role="listbox" aria-label="引用节点">{mentionItems.length === 0 ? <p>没有名称相符的节点</p> : mentionItems.map((item, index) => <button type="button" role="option" aria-selected={index === Math.min(mentionIndex, mentionItems.length - 1)} key={item.id} onMouseDown={event => event.preventDefault()} onClick={() => pickMention(item)}>{item.title}</button>)}</div>}
      {studio !== "script" || scriptEmpty ? <button type="button" className="node-prompt-resize" aria-label="拖动调整输入高度" title="拖动或按上下方向键调整输入高度" onPointerDown={resize} onKeyDown={event => {
        if (event.key !== "ArrowUp" && event.key !== "ArrowDown") return;
        event.preventDefault();
        event.stopPropagation();
        setTextHeight(height => Math.max(72, Math.min(520, height + (event.key === "ArrowUp" ? -24 : 24))));
      }} /> : null}
      </div>
      {audioCard && <div className="node-prompt-controls">
        <div className="node-look-bar" role="group" aria-label="音频">
          <ModelMenu models={cardModels} selectedId={model?.id} onSelect={chooseModel} mark="wave" quiet />
          <AudioOutputMenu value={props.audioOutput ?? DEFAULT_AUDIO_OUTPUT} onChange={next => props.onAudioOutput?.(next)} />
          <div className="node-prompt-dispatch">
            <button type="button" className="node-audio-tool" title="整理音频描述" aria-label="整理音频描述" onClick={() => {
              const result = polishAudioDescription(shown);
              if (!result.changed) { toast.info("描述已经够清楚，没有改动。"); return; }
              write(result.text);
              toast.success("已整理描述");
            }}>文<sup>A</sup></button>
            <button type="button" className="node-audio-tool" aria-label="引用音频" title="用 @ 引用画布上的节点" onClick={openMentions}><AtSign size={15} /></button>
            <span className="node-audio-count">{Array.from(shown).length}/{limit}</span>
            {speech && audioQuote ? <span className="node-prompt-cost" title={generationQuoteLabel(audioQuote)}><Zap size={14} aria-hidden="true" />{generationQuoteLabel(audioQuote).match(/\d+/)?.[0]}</span> : null}
            <button type="button" className="node-prompt-run" aria-label={speech ? "发送到所选音频模型" : "发送音频描述"} disabled={!shown.trim() || (speech && (audioQuoteLoading || !!audioQuoteError || !spokenLine || speechTooLong))} title={audioSendTitle({ speech, ready: speech, loading: audioQuoteLoading, error: audioQuoteError, empty: !shown.trim(), unspoken: speech && !spokenLine, tooLong: speechTooLong, quote: audioQuote ? generationQuoteLabel(audioQuote) : "", model: studioHint(model) })} onClick={send}><ArrowUp size={14} /></button>
          </div>
        </div>
      </div>}
      {scriptEmpty && <div className="node-prompt-controls">
        <button type="button" className="node-prompt-expand" aria-label={expanded ? "缩小节点对话" : "放大节点对话"} onClick={() => setExpanded(value => !value)}>{expanded ? <Minimize2 size={15} /> : <Maximize2 size={15} />}</button>
        <div className="node-look-bar" role="group" aria-label="脚本生成">
          <span className="node-prompt-model" aria-label="文本模型" title={props.textModel ? `使用已配置的文字模型 ${props.textModel}` : "使用当前文字模型"}>{props.textModel || "文本"}</span>
          <div className="node-prompt-dispatch">
            <ComposerMic available={!!props.canDictate} onText={spoken} />
            <button type="button" className="node-prompt-run" aria-label="生成分镜脚本" disabled={!ask.trim() || !!props.scriptBusy} title={props.scriptBusy ? "这一次还在写" : ask.trim() ? "写入文稿" : "先写下要生成的分镜脚本"} onClick={sendAsk}><ArrowUp size={14} /></button>
          </div>
        </div>
      </div>}
      {studio === "text" && <div className="node-prompt-controls">
        <button type="button" className="node-prompt-expand" aria-label={expanded ? "缩小节点对话" : "放大节点对话"} onClick={() => setExpanded(value => !value)}>{expanded ? <Minimize2 size={15} /> : <Maximize2 size={15} />}</button>
        <div className="node-look-bar" role="group" aria-label="文字">
          <span className="node-prompt-model" aria-label="文本模型">{props.textModel || "文本"}</span>
          <div className="node-prompt-dispatch">
            <button type="button" className="node-prompt-run" aria-label="内容已在节点上" disabled={!shown.trim()} title={shown.trim() ? "输入即写入节点，无需再点发送" : "先写下这段内容"} onClick={() => { if (!shown.trim()) toast.info("先写下这段内容"); else toast.info("这段文字已在节点上，输入时就会写入，无需再点发送。"); }}><ArrowUp size={14} /></button>
          </div>
        </div>
      </div>}
      {studio !== "script" && studio !== "text" && !audioCard && <div className="node-prompt-controls">
        <div className="node-look-bar" role="group" aria-label="生成参数">
          <ModelMenu models={models.filter(item => item.modality === catalogKind)} selectedId={model?.id} onSelect={chooseModel} />
          {studio === "video" && freePrompt && <VideoModeMenu value={shown} limit={limit} onChange={write} />}
          {(studio === "image" || studio === "video") && <span className="node-look-split" aria-hidden="true" />}
          {(studio === "image" || studio === "video") && <LookSettings studio={studio} ratio={props.ratio} onRatio={props.onRatio} count={studio === "image" ? props.count : undefined} onCount={studio === "image" ? props.onCount : undefined} duration={studio === "video" ? props.duration : undefined} onDuration={studio === "video" && props.onDuration ? seconds => props.onDuration?.(Math.max(4, Math.min(15, seconds))) : undefined} />}
          {studio === "image" && freePrompt && <RecipeButton value={shown} limit={limit} onChange={write} onRatio={props.onRatio} onCount={props.onCount} />}
          {studio === "audio" && <AudioOutputMenu value={props.audioOutput ?? DEFAULT_AUDIO_OUTPUT} onChange={next => props.onAudioOutput?.(next)} />}
          {studio === "video" && props.movement !== undefined && props.onMovement && <NodeMovementControl movement={props.movement} onMovement={props.onMovement} />}
          {studio !== "image" && props.onUpload && <button type="button" className="node-prompt-model" onClick={props.onUpload}>参考</button>}
          <div className="node-prompt-dispatch">
            {studio === "image" && freePrompt && <CameraButton value={shown} limit={limit} onChange={write} />}
            {(studio === "image" || studio === "video") && <LookAdvanced linked={citeLinks.length > 0} on={autoCite} onToggle={toggleCite} />}
            {freePrompt && <CiteButton onClick={fill} />}
            <ComposerMic available={!!props.canDictate} onText={spoken} />
            {studio === "image" && quoteCount(props.quoteLabel) && <span className="node-prompt-cost" title={props.quoteLabel ?? undefined}><Zap size={14} aria-hidden="true" />{quoteCount(props.quoteLabel)}</span>}
            {studio !== "image" && props.kind !== "shot" && <button type="button" className="node-prompt-tools" aria-label={expanded ? "缩小节点对话" : "放大节点对话"} onClick={() => setExpanded(value => !value)}>{expanded ? <Minimize2 size={14} /> : <Maximize2 size={14} />}</button>}
            {!(studio === "image" && freePrompt) && <button type="button" className="node-prompt-tools" aria-expanded={tools} aria-label="打开能力菜单" onClick={() => setTools(open => !open)}><LayoutGrid size={15} /></button>}
            <button type="button" className="node-prompt-run" aria-label={studio === "image" && props.quoteLabel ? `发送，本次 ${props.quoteLabel}` : "发送节点描述"} disabled={!shown.trim() || (studio === "image" && (!!props.quoteBlocked || !!props.quotePending)) || (!props.onDispatch && !!props.generateBlocked)} title={studio === "image" && props.quoteBlocked ? props.quoteBlocked : studio === "image" && props.quoteLabel ? `本次 ${props.quoteLabel}` : studioHint(model) || "发送"} onClick={send}><ArrowUp size={14} /></button>
          </div>
        </div>
      </div>}
      {!audioCard && studio !== "script" && studio !== "text" && model && !model.ready && <p className="node-prompt-hint">{studioHint(model)}</p>}
    </section>
  </>;
}

function studioLabel(studio: NodeStudio) {
  if (studio === "script") return "剧本";
  if (studio === "image") return "图片";
  if (studio === "audio") return "音频";
  if (studio === "text") return "文本";
  return "视频";
}

function placeholder(studio: NodeStudio) {
  if (studio === "script") return "改剧本，或打开文稿细写";
  if (studio === "audio") return "写这一句怎么说";
  if (studio === "video") return "描述你想要生成的画面内容，@引用素材";
  if (studio === "text") return "写下你想讲的故事、场景或角色设定。例如：一个来自未来的机器人，在城市屋顶看星星。";
  return "可直接文字生图，或上传图片输入文字指令对图片进行编辑，如：将背景改为雪夜";
}

function quoteCount(label?: string | null) {
  return label?.match(/\d+/)?.[0] ?? "";
}

function audioSendTitle(input: { speech: boolean; ready: boolean; loading: boolean; error: string | null; empty: boolean; unspoken: boolean; tooLong: boolean; quote: string; model: string }) {
  if (input.empty) return "先写下音频效果";
  if (!input.speech) return input.model || "这个模型已记录，生成通道还没接上。";
  if (!input.ready) return "这个模型还没有配上密钥";
  if (input.tooLong) return "配音一句最多 600 字";
  if (input.unspoken) return "先写下要读出的话。@ 引用不会读出来。";
  if (input.loading) return "正在核价";
  if (input.error) return input.error;
  return input.quote ? `用千问配音读出，${input.quote}` : "用千问配音读出";
}

function citedAudio(text: string, mentions: { id: string; title: string }[]) {
  const used = new Set<string>();
  return [...text.matchAll(/@([^\s@]+)/g)].flatMap(match => {
    const item = mentions.find(mention => mention.title === match[1] && !used.has(mention.id));
    if (!item) return [];
    used.add(item.id);
    return [item];
  });
}

export function AudioReferenceBanner({ onAssets, onBack, onClose }: { onAssets: () => void; onBack: () => void; onClose: () => void }) {
  return <div className="audio-ref-banner" role="status">
    <button type="button" className="audio-ref-lead" onClick={onAssets}><Reference size={15} />从画布或资产管理选择参考</button>
    <button type="button" className="audio-ref-back" onClick={onBack}>返回节点</button>
    <button type="button" className="audio-ref-close" aria-label="关闭参考选择" onClick={onClose}><X size={16} /></button>
  </div>;
}
