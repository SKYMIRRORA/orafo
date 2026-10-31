import { ModelPreferenceSync } from "./model-preference-sync";
"use client";

import { useEffect, useRef, useState, useSyncExternalStore, type ReactNode } from "react";
import { ArrowUp, Check, ChevronDown, GalleryHorizontal, Grid3x3, Maximize2, Music2, Play, SunMedium, SwatchBook, Video } from "lucide-react";
import { ModelMark } from "@/components/canvas/model-mark";
import { DropdownMenu, DropdownMenuContent, DropdownMenuItem, DropdownMenuTrigger } from "@/components/ui/dropdown-menu";
import { ComposerMic } from "@/components/canvas/composer-mic";
import { insertDictationText } from "@/lib/orafo/dictation";
import { RATIOS } from "@/lib/orafo/mapping";
import { getComposerModels, getComposerModelsServerSnapshot, subscribeComposerModels, writeComposerModel } from "@/lib/orafo/composer-picks";
import { activeIntents, IMAGE_INTENTS, pickModel, STUDIO_LIMIT, studioHint, toggleIntent, useModelCatalog, VIDEO_INTENTS, type CatalogModel, type MediaComposeRequest, type MediaKind } from "@/lib/orafo/model-catalog";
import type { WorkspaceAssetReference } from "@/lib/orafo/workspace-assets";
import { AiPreviewFrame } from "@/components/ai-preview-mark";
import "./media-studio.css";

const PLACEHOLDER: Record<MediaKind, string> = {
  image: "写这张图要怎么改，或直接重写画面",
  video: "写这一段的场面和动作",
  audio: "写一句样句，或说明这个声音",
};

const clock = (seconds: number) => {
  if (!Number.isFinite(seconds) || seconds < 0) return "00:00";
  return `${String(Math.floor(seconds / 60)).padStart(2, "0")}:${String(Math.floor(seconds % 60)).padStart(2, "0")}`;
};

function ModelMenu({ models, selected, onSelect }: { models: CatalogModel[]; selected?: CatalogModel; onSelect: (id: string) => void }) {
  return <DropdownMenu>
    <DropdownMenuTrigger className="media-model-trigger" aria-label="选择模型">{selected ? <ModelMark model={selected} size={15} /> : null}{selected?.name ?? "选择模型"}<ChevronDown size={13} /></DropdownMenuTrigger>
    <DropdownMenuContent className="canvas-menu media-model-menu" side="top" align="start" sideOffset={8}>
      <div className="media-model-menu-heading">{selected?.modality === "video" ? "视频" : selected?.modality === "audio" ? "音频" : "图片"}模型</div>
      {models.length === 0 ? <div className="media-model-empty" role="status">当前没有可用模型，请到模型管理配置后再发送。</div> : models.map(model => <DropdownMenuItem key={model.id} data-selected={selected?.id === model.id} onSelect={() => onSelect(model.id)}>
        <span className="media-model-mark" aria-hidden="true"><ModelMark model={model} size={16} /></span>
        <span><strong>{model.name}</strong>{model.summary && <small>{model.summary}</small>}</span>
        <em>{model.ready ? "已接入" : model.wait}</em>
        {selected?.id === model.id && <Check className="media-model-check" size={15} />}
      </DropdownMenuItem>)}
      <ModelPreferenceSync />
    </DropdownMenuContent>
  </DropdownMenu>;
}

export function StudioCompose({ kind, value, onChange, onSubmit, ratio, onRatio, canDictate, busy, models, modelId, onModel, showTools = true, focusToken = 0 }: {
  kind: MediaKind; value: string; onChange: (value: string) => void; onSubmit: (request: MediaComposeRequest) => void;
  ratio?: string; onRatio?: (ratio: string) => void; canDictate?: boolean; busy?: boolean;
  models: CatalogModel[]; modelId?: string; onModel: (id: string) => void; showTools?: boolean; focusToken?: number;
}) {
  const box = useRef<HTMLTextAreaElement>(null);
  const composing = useRef(false);
  useEffect(() => { if (focusToken) box.current?.focus(); }, [focusToken, kind]);
  const limit = STUDIO_LIMIT[kind];
  const list = models.filter(item => item.modality === kind);
  const selected = pickModel(list, kind, modelId);
  const intents = kind === "image" ? IMAGE_INTENTS : kind === "video" ? VIDEO_INTENTS : [];
  const active = activeIntents(value, intents);
  const ready = value.trim().length > 0 && value.trim().length <= limit && !busy && !!selected;
  const submit = () => {
    if (!ready || !selected) return;
    onSubmit({ modality: kind, text: value.trim(), modelId: selected.id, modelName: selected.name, ready: selected.ready, capability: selected.capability, configuredModel: selected.configuredModel });
  };
  return <form className="media-studio-compose" data-studio={kind} onSubmit={event => { event.preventDefault(); submit(); }}>
    {showTools && intents.length > 0 && <div className="media-studio-tools" role="group" aria-label={kind === "video" ? "视频调整" : "画面调整"}>{intents.map(item => {
      const Icon = item.id === "texture" ? SwatchBook : item.id === "wide" ? Maximize2 : item.id === "angles" ? GalleryHorizontal : item.id === "light" ? SunMedium : item.id === "grid" ? Grid3x3 : undefined;
      const on = active.includes(item.id);
      return <button type="button" key={item.id} aria-pressed={on} className={on ? "is-on" : ""} onClick={() => onChange(toggleIntent(value, item.text, !on, limit))}>{Icon && <Icon size={13} />}{item.label}</button>;
    })}</div>}
    <div className="media-studio-box">
      <textarea ref={box} data-voice-ignore aria-label={kind === "image" ? "画面要求" : kind === "video" ? "视频要求" : "声音要求"} placeholder={PLACEHOLDER[kind]} maxLength={limit} value={value} onChange={event => onChange(event.target.value)} onCompositionStart={() => { composing.current = true; }} onCompositionEnd={() => { composing.current = false; }} onKeyDown={event => {
        if (event.key === "Enter" && !event.shiftKey && !event.nativeEvent.isComposing && !composing.current && event.nativeEvent.keyCode !== 229) { event.preventDefault(); submit(); }
      }} />
      <div className="media-studio-controls">
        <div className="media-studio-parameters" role="group" aria-label="生成参数">
        <ModelMenu models={list} selected={selected} onSelect={onModel} />
        {kind === "image" && ratio && (onRatio ? <DropdownMenu>
          <DropdownMenuTrigger className="media-ratio-trigger" aria-label="画面比例">{ratio}<ChevronDown size={13} /></DropdownMenuTrigger>
          <DropdownMenuContent className="canvas-menu media-ratio-menu" side="top" align="start">
            {RATIOS.map(item => <DropdownMenuItem key={item} data-selected={ratio === item} onSelect={() => onRatio(item)}>{item}{ratio === item && <Check size={14} />}</DropdownMenuItem>)}
          </DropdownMenuContent>
        </DropdownMenu> : <span className="media-ratio-trigger">{ratio}</span>)}
        {kind === "audio" && <span className="media-ratio-trigger">中文</span>}
        </div>
        <div className="media-studio-dispatch">
        <ComposerMic available={!!canDictate} disabled={!!busy} onText={spoken => {
          const next = insertDictationText(value, box.current?.selectionStart ?? value.length, box.current?.selectionEnd ?? value.length, limit, spoken);
          if (next.status !== "full") onChange(next.value);
        }} />
        <span className={`media-studio-count${value.length >= limit ? " is-full" : ""}`}>{value.length}/{limit}</span>
        <button type="submit" className="media-studio-send" disabled={!ready} aria-label="发送"><ArrowUp size={16} /></button>
        </div>
      </div>
    </div>
    {(() => {
      // Honesty empty/config when no/unready model; omit always-on tip when selection is already clear from UI.
      const honesty = !selected
        ? (list.length === 0 ? "当前没有可用的图片/视频/音频模型，请到模型管理配置后再发送。" : "请先选择一个模型再发送。")
        : (selected.placeholder || selected.fixtureOnly || selected.purchasable === false || !selected.ready)
          ? studioHint(selected)
          : null;
      return honesty ? <p className="media-studio-hint">{honesty}</p> : null;
    })()}
  </form>;
}

function AudioStage({ src, label, onPlay, onBroken }: { src: string; label: string; onPlay: (element: HTMLMediaElement) => void; onBroken: () => void }) {
  const audio = useRef<HTMLAudioElement>(null);
  const [peaks, setPeaks] = useState<number[] | null>(null);
  const [now, setNow] = useState(0);
  const [total, setTotal] = useState(0);
  const [playing, setPlaying] = useState(false);
  useEffect(() => {
    let dead = false;
    const context = new AudioContext();
    fetch(src).then(response => { if (!response.ok) throw new Error("audio"); return response.arrayBuffer(); }).then(buffer => context.decodeAudioData(buffer)).then(decoded => {
      const channel = decoded.getChannelData(0);
      const bars = 84;
      const size = Math.max(1, Math.floor(channel.length / bars));
      const next: number[] = [];
      let max = 0;
      for (let index = 0; index < bars; index += 1) {
        const start = index * size;
        const end = Math.min(channel.length, start + size);
        let sum = 0;
        for (let cursor = start; cursor < end; cursor += 1) sum += Math.abs(channel[cursor]);
        const value = sum / Math.max(1, end - start);
        if (value > max) max = value;
        next.push(value);
      }
      if (!dead) setPeaks(next.map(value => max > 0 ? Math.max(0.08, value / max) : 0.08));
    }).catch(() => { if (!dead) setPeaks([]); }).finally(() => { void context.close(); });
    return () => { dead = true; };
  }, [src]);
  const toggle = () => {
    const element = audio.current;
    if (!element) return;
    if (element.paused) void element.play().catch(onBroken);
    else element.pause();
  };
  if (!peaks || peaks.length === 0) return <div className="media-wave is-native"><audio controls preload="metadata" src={src} aria-label={`播放${label}`} onPlay={event => onPlay(event.currentTarget)} onError={onBroken} /></div>;
  return <div className="media-wave">
    <button type="button" className="media-wave-play" aria-label={playing ? `暂停${label}` : `播放${label}`} onClick={toggle}>{playing ? <span aria-hidden>■</span> : <Play size={16} fill="currentColor" />}</button>
    <div className="media-wave-bars" aria-hidden="true">{peaks.map((peak, index) => <i key={index} style={{ ["--h" as string]: peak }} />)}</div>
    <time>{clock(now)} / {clock(total)}</time>
    <audio ref={audio} className="sr-only" preload="metadata" src={src} aria-label={`播放${label}`} onPlay={event => { setPlaying(true); onPlay(event.currentTarget); }} onPause={() => setPlaying(false)} onTimeUpdate={event => setNow(event.currentTarget.currentTime)} onLoadedMetadata={event => setTotal(event.currentTarget.duration)} onError={onBroken} />
  </div>;
}

function ReferenceStrip({ references }: { references: WorkspaceAssetReference[] }) {
  if (!references.length) return null;
  return <div className="media-studio-refs" aria-label="参考素材">{references.map((reference, index) => <figure key={reference.assetId}>
    {reference.media === "image" ? <img src={reference.url} alt={reference.title || `参考 ${index + 1}`} /> : <div className="is-file">{reference.media === "audio" ? <Music2 size={16} /> : <Video size={16} />}</div>}
    <figcaption title={reference.title || `参考 ${index + 1}`}><span>{index + 1}</span>{reference.title || `参考 ${index + 1}`}</figcaption>
  </figure>)}</div>;
}

export function MediaStudio({ kind, title, url, prompt, mediaError, references, meta, ratio, onRatio, canDictate, onSubmit, onPlay, onMeasure, onBroken, docked, children, readOnly }: {
  kind: MediaKind; title: string; url: string; prompt: string; mediaError?: boolean; references: WorkspaceAssetReference[];
  meta?: string; ratio?: string; onRatio?: (ratio: string) => void; canDictate?: boolean;
  onSubmit: (request: MediaComposeRequest) => void; onPlay: (element: HTMLMediaElement) => void;
  onMeasure?: (image: HTMLImageElement) => void; onBroken: () => void; docked?: boolean; children?: ReactNode; readOnly?: boolean;
}) {
  const models = useModelCatalog();
  const savedModels = useSyncExternalStore(subscribeComposerModels, getComposerModels, getComposerModelsServerSnapshot);
  const [draft, setDraft] = useState(prompt);
  const [audioModelId, setAudioModelId] = useState<string>();
  const draftSource = useRef<{ url: string; prompt: string } | null>(null);
  const modelSource = useRef<{ url: string; kind: typeof kind } | null>(null);
  useEffect(() => { if (draftSource.current?.url === url && draftSource.current.prompt === prompt) return; draftSource.current = { url, prompt }; setDraft(prompt); }, [url, prompt]);
  useEffect(() => { if (modelSource.current?.url === url && modelSource.current.kind === kind) return; modelSource.current = { url, kind }; setAudioModelId(undefined); }, [url, kind]);
  const modelId = kind === "audio" ? audioModelId : savedModels[kind];
  const imageTools = kind === "image" ? IMAGE_INTENTS : [];
  return <section className={`media-studio${docked ? " is-docked" : ""}`} data-studio={kind} aria-label={readOnly ? "素材预览" : kind === "image" ? "图片创作" : kind === "video" ? "视频创作" : "音频创作"}>
    <div className="media-studio-scroll">
      <div className={`media-studio-stage is-${kind}`}>
        {mediaError ? <p>浏览器暂时无法读取这个原件</p> : kind === "video" ? <div className="media-studio-video">
          <AiPreviewFrame media="video"><video key={url} controls playsInline preload="metadata" src={url} aria-label={`播放${title}`} onPlay={event => onPlay(event.currentTarget)} onError={onBroken} /></AiPreviewFrame>
          {!readOnly && <div className="media-studio-video-tools" role="group" aria-label="视频调整">{VIDEO_INTENTS.map(item => {
            const on = activeIntents(draft, VIDEO_INTENTS).includes(item.id);
            return <button type="button" key={item.id} aria-pressed={on} className={on ? "is-on" : ""} onClick={() => setDraft(toggleIntent(draft, item.text, !on, STUDIO_LIMIT.video))}>{item.label}</button>;
          })}</div>}
        </div> : kind === "audio" ? <AudioStage src={url} label={title} onPlay={onPlay} onBroken={onBroken} /> : <AiPreviewFrame media="image"><img key={url} src={url} alt={title} onLoad={event => onMeasure?.(event.currentTarget)} onError={onBroken} /></AiPreviewFrame>}
      </div>
      {meta && <p className="media-studio-meta">{meta}</p>}
      {!readOnly && imageTools.length > 0 && <div className="media-studio-tools" role="group" aria-label="画面调整">{imageTools.map(item => {
        const Icon = item.id === "texture" ? SwatchBook : item.id === "wide" ? Maximize2 : item.id === "angles" ? GalleryHorizontal : item.id === "light" ? SunMedium : Grid3x3;
        const on = activeIntents(draft, IMAGE_INTENTS).includes(item.id);
        return <button type="button" key={item.id} aria-pressed={on} className={on ? "is-on" : ""} onClick={() => setDraft(toggleIntent(draft, item.text, !on, STUDIO_LIMIT.image))}><Icon size={13} />{item.label}</button>;
      })}</div>}
      {(docked || kind === "video") && <ReferenceStrip references={references} />}
      {children}
    </div>
    {!readOnly && <StudioCompose kind={kind} value={draft} onChange={setDraft} onSubmit={onSubmit} ratio={ratio} onRatio={onRatio} canDictate={canDictate} models={models} modelId={modelId} onModel={id => { if (kind === "audio") setAudioModelId(id); else writeComposerModel(kind, id); }} showTools={false} />}
  </section>;
}
