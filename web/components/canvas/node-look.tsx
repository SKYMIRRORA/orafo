"use client";

import { useEffect, useRef, useState, type ReactNode } from "react";
import { Aperture, Panorama, Turnaround, AudioLines, Box, Camera, CanvasMotionIcon, Check, ChevronDown, ChevronUp, Clapperboard, Clock, Crosshair, GridNine, GridTwentyFive, Image as ImageIcon, Layers, LayoutGrid, Lens, Link2, MapPin, Mic, Plus, Reference, RotateCcw, ScanFace, Search, ShotPlan, Sparkles, Star, Storyboard, SwatchBook, UserRound, Users, X, type CanvasIconComponent } from "./canvas-icons";
import { toast } from "sonner";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "@/components/ui/dialog";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/ui/popover";
import {
  CAMERA_APERTURES, CAMERA_BODIES, CAMERA_FOCALS, CAMERA_LENSES, DEFAULT_CAMERA, LOCKED_BACKGROUNDS, LOCKED_CLARITIES, LOCKED_QUALITIES, LOOK_RATIOS, MOVEMENTS, STYLE_NOTES, VIDEO_MODES,
  addName, applyRecipe, AUDIO_FORMATS, AUDIO_LANGUAGES, AUDIO_RATES, audioChip, countChoices, durationChoices, imageChip, readCamera, readList, readVideoMode, ratioEnabled, recipeGroups, rememberName, toggleName, videoChip, writeCamera, writeRecipe, writeVideoMode,
  type AudioOutput, type CameraPick, type LookStudio, type PromptRecipe,
} from "@/lib/orafo/node-look";
import type { CatalogModel } from "@/lib/orafo/model-catalog";
import { ModelMark } from "@/components/canvas/model-mark";
import { visualStyles } from "@/lib/studio";
import "./node-look.css";
import { ModelPreferenceSync } from "./model-preference-sync";

const STYLE_NAMES = new Set<string>(visualStyles);
const MOVEMENT_NAMES = new Set(MOVEMENTS.map(item => item.label));
const STYLE_STARS = "orafo.node-look.style-stars";
const STYLE_RECENT = "orafo.node-look.style-recent";
const MOVE_STARS = "orafo.node-look.movement-stars";
const MOVE_CUSTOM = "orafo.node-look.custom-movements";

function stopCanvas(event: { stopPropagation: () => void }) {
  event.stopPropagation();
}

function cycle<T>(list: readonly T[], current: T, step: number) {
  const index = Math.max(0, list.indexOf(current));
  return list[(index + step + list.length) % list.length];
}

function useStoredList(key: string, open: boolean, allow?: ReadonlySet<string>, limit = 24) {
  const [list, setList] = useState<string[]>([]);
  useEffect(() => {
    if (!open) return;
    try { setList(readList(localStorage.getItem(key), allow, limit)); } catch { setList([]); }
  }, [allow, key, limit, open]);
  const write = (next: string[]) => {
    setList(next);
    try { localStorage.setItem(key, JSON.stringify(next)); } catch { /* A saved list is optional. */ }
  };
  return [list, write] as const;
}

function RatioMark({ ratio, compact }: { ratio: string; compact?: boolean }) {
  const [width, height] = ratio.split(":").map(Number);
  const aspect = width > 0 && height > 0 ? width / height : 1;
  const max = compact ? 14 : 22;
  const boxWidth = aspect >= 1 ? max : Math.max(6, Math.round(max * aspect));
  const boxHeight = aspect >= 1 ? Math.max(6, Math.round(max / aspect)) : max;
  return <i className="node-look-ratio-mark" style={{ width: boxWidth, height: boxHeight }} />;
}

function RecipeGlyph() {
  return <LayoutGrid className="node-look-recipe-glyph" size={16} />;
}

function CameraArt({ kind }: { kind: "body" | "lens" | "iris" }) {
  const Icon = kind === "body" ? Camera : kind === "lens" ? Lens : Aperture;
  return <Icon className="node-look-camera-art" size={48} />;
}

function MotionGlyph({ glyph }: { glyph: string }) {
  return <CanvasMotionIcon glyph={glyph} className="node-look-glyph" size={48} />;
}

export function ModelMenu({ models, selectedId, onSelect, mark, quiet }: { models: CatalogModel[]; selectedId?: string; onSelect: (id: string) => void; mark?: "wave"; quiet?: boolean }) {
  const [open, setOpen] = useState(false);
  const selected = models.find(model => model.id === selectedId) ?? models.find(model => model.ready) ?? models[0];
  return <Popover open={open} onOpenChange={setOpen}>
    <PopoverTrigger type="button" className="node-look-model" aria-label={selected ? `选择模型，当前 ${selected.name}` : "选择模型"}><span className="node-look-brand" aria-hidden="true"><ModelMark model={selected ?? { id: "" }} size={15} /></span>{selected?.name ?? "选择模型"}{open ? <ChevronUp size={13} /> : <ChevronDown size={13} />}</PopoverTrigger>
    <PopoverContent className={`node-look-popover node-look-model-menu canvas-surface${mark === "wave" ? " node-look-audio-models" : ""}`} side="top" align="start" sideOffset={10} onKeyDown={stopCanvas}>
      <div className={`node-look-menu${mark === "wave" ? " is-audio" : ""}`} role="listbox" aria-label="模型">
        {models.length === 0 && <p className="node-look-empty">这一类还没有模型</p>}
        {models.map(model => {
          const on = model.id === selected?.id;
          const state = model.wait || (model.ready ? "已接入" : "未接入");
          return <button type="button" role="option" aria-selected={on} key={model.id} onClick={() => { onSelect(model.id); setOpen(false); }}>
            <span className="node-look-mark" aria-hidden="true"><ModelMark model={model} size={16} /></span>
            <span><strong>{model.name}</strong>{on && model.summary ? <small>{model.summary}</small> : null}</span>
            {quiet ? null : <em>{state}</em>}
          </button>;
        })}
      </div>
      <ModelPreferenceSync />
    </PopoverContent>
  </Popover>;
}

export function AudioOutputPanel({ value, onChange }: { value: AudioOutput; onChange: (next: AudioOutput) => void }) {
  return <div className="node-look-settings">
    <div className="node-look-section">语种</div>
    <div className="node-look-pills is-pair" role="group" aria-label="语种">{AUDIO_LANGUAGES.map(item => <button type="button" key={item} aria-pressed={item === value.language} onClick={() => onChange({ ...value, language: item })}>{item}</button>)}</div>
    <div className="node-look-section">采样率</div>
    <div className="node-look-pills is-pair" role="group" aria-label="采样率">{AUDIO_RATES.map(item => <button type="button" key={item} aria-pressed={item === value.rate} onClick={() => onChange({ ...value, rate: item })}>{item}</button>)}</div>
    <div className="node-look-section">输出格式</div>
    <div className="node-look-pills is-pair" role="group" aria-label="输出格式">{AUDIO_FORMATS.map(item => <button type="button" key={item} aria-pressed={item === value.format} onClick={() => onChange({ ...value, format: item })}>{item}</button>)}</div>
    <p className="node-look-note">语种、采样率和格式会交给已接入的模型。MiniMax 只接受 8k、16k、24k。没有密钥或没有单价时不会发送。</p>
  </div>;
}

export function AudioOutputMenu({ value, onChange }: { value: AudioOutput; onChange: (next: AudioOutput) => void }) {
  const [open, setOpen] = useState(false);
  const label = audioChip(value);
  return <Popover open={open} onOpenChange={setOpen}>
    <PopoverTrigger type="button" className="node-look-chip" aria-label={`音频设置，${label}`}>{label}<ChevronDown size={13} /></PopoverTrigger>
    <PopoverContent className="node-look-popover node-look-audio-menu canvas-surface" side="top" align="start" sideOffset={10} onKeyDown={stopCanvas}>
      <AudioOutputPanel value={value} onChange={onChange} />
    </PopoverContent>
  </Popover>;
}

export function LookSettingsPanel({ studio, ratio, onRatio, count, onCount, duration, onDuration }: {
  studio: LookStudio; ratio: string; onRatio?: (ratio: string) => void; count?: number; onCount?: (count: number) => void; duration?: number; onDuration?: (seconds: number) => void;
}) {
  const counts = count === undefined ? [] : countChoices(count);
  const durations = duration === undefined ? [] : durationChoices(duration);
  return <div className="node-look-settings">
    <p className="node-look-note">{studio === "video" ? "视频按当前已接入模型的默认分辨率发送，画质和清晰度还不能单独改。" : "出图按已接入模型的固定规格发送，画质、清晰度和背景还不能单独改。"}</p>
    <fieldset disabled className="node-look-locked">
      <legend className="sr-only">尚未开放的画质选项</legend>
      <div className="node-look-section">画质</div>
      <div className="node-look-pills" role="group" aria-label="画质（尚未开放）">{LOCKED_QUALITIES.map(item => <button type="button" key={item} disabled aria-disabled="true">{item}</button>)}</div>
      <div className="node-look-section">清晰度</div>
      <div className="node-look-pills node-look-pills-3" role="group" aria-label="清晰度（尚未开放）">{LOCKED_CLARITIES.map(item => <button type="button" key={item} disabled aria-disabled="true">{item}</button>)}</div>
      {studio === "image" && <><div className="node-look-section">背景</div><div className="node-look-pills node-look-pills-3" role="group" aria-label="背景（尚未开放）">{LOCKED_BACKGROUNDS.map(item => <button type="button" key={item} disabled aria-disabled="true">{item}</button>)}</div></>}
    </fieldset>
    <div className="node-look-section">比例</div>
    {ratio && !ratioEnabled(studio, ratio) && <p className="node-look-note">{studio === "video" ? `项目现在是 ${ratio}，视频发送时会改成 16:9。` : `项目现在是 ${ratio}，出图会按 16:9 的尺寸发送。`}</p>}
    <div className="node-look-ratios" role="group" aria-label="画面比例">
      {LOOK_RATIOS.map(item => {
        const enabled = ratioEnabled(studio, item);
        return <button type="button" key={item} aria-pressed={enabled && item === ratio} disabled={!enabled || !onRatio} title={enabled ? undefined : "这个画幅这一路还不能发"} onClick={() => onRatio?.(item)}><RatioMark ratio={item} />{item}</button>;
      })}
    </div>
    {studio === "image" && count !== undefined && <><div className="node-look-section">生成数量</div><div className="node-look-pills" role="group" aria-label="生成数量">{counts.map(item => <button type="button" key={item} aria-pressed={item === count} disabled={!onCount} onClick={() => onCount?.(item)}>{item}张</button>)}</div></>}
    {studio === "video" && duration !== undefined && <><div className="node-look-section">时长</div><p className="node-look-note">已接入视频只接受 4 到 15 秒。</p><div className="node-look-pills" role="group" aria-label="镜头时长">{durations.map(item => <button type="button" key={item} aria-pressed={item === duration} disabled={!onDuration} onClick={() => onDuration?.(item)}>{item}秒</button>)}</div></>}
  </div>;
}

export function LookSettings(props: { studio: LookStudio; ratio?: string; onRatio?: (ratio: string) => void; count?: number; onCount?: (count: number) => void; duration?: number; onDuration?: (seconds: number) => void }) {
  const [open, setOpen] = useState(false);
  if (!props.ratio) return null;
  const label = props.studio === "video" ? (props.duration === undefined ? props.ratio : videoChip(props.ratio, props.duration)) : (props.count === undefined ? props.ratio : imageChip(props.ratio, props.count));
  return <Popover open={open} onOpenChange={setOpen}>
    <PopoverTrigger type="button" className="node-look-chip" aria-label={props.studio === "video" ? `视频设置，${label}` : `画面设置，${label}`}><RatioMark ratio={props.ratio} compact />{label}<ChevronDown size={13} /></PopoverTrigger>
    <PopoverContent className="node-look-popover node-look-settings-menu canvas-surface" side="top" align="start" sideOffset={10} onKeyDown={stopCanvas}>
      <LookSettingsPanel studio={props.studio} ratio={props.ratio} onRatio={props.onRatio} count={props.studio === "image" ? props.count : undefined} onCount={props.onCount} duration={props.studio === "video" ? props.duration : undefined} onDuration={props.onDuration} />
    </PopoverContent>
  </Popover>;
}

const RECIPE_ICONS: Record<string, CanvasIconComponent> = {
  schedule: ShotPlan,
  board: Storyboard,
  grid25: GridTwentyFive,
  grid4: LayoutGrid,
  after3: Clock,
  before5: RotateCcw,
  portrait: UserRound,
  grade: ImageIcon,
  pano: Panorama,
  nine: GridNine,
  face3: ScanFace,
  char: UserRound,
  turn: Turnaround,
  scene: MapPin,
  product: Box,
};

const RECIPE_COLUMNS = [
  ["分镜叙事", "质感调节"],
  ["空间与机位", "设定图"],
] as const;

export function RecipeButton({ value, limit, onChange, onRatio, onCount }: { value: string; limit: number; onChange: (value: string) => void; onRatio?: (ratio: string) => void; onCount?: (count: number) => void }) {
  const [open, setOpen] = useState(false);
  const groups = recipeGroups();
  const use = (item: PromptRecipe) => {
    const next = writeRecipe(value, item, limit);
    if (!next.added) toast.info(next.text === value || next.text.startsWith(`画面方案：${item.label}`) ? "这个方案已经在描述里" : "描述写满了，这个方案没有写进去");
    else {
      onChange(next.text);
      if (item.ratio) onRatio?.(item.ratio);
      if (item.count) onCount?.(item.count);
    }
    setOpen(false);
  };
  return <Popover open={open} onOpenChange={setOpen}>
    <PopoverTrigger type="button" className="node-look-icon" aria-label="画面菜单" title="画面菜单"><RecipeGlyph /></PopoverTrigger>
    <PopoverContent className="node-look-popover node-look-recipe-menu canvas-surface" side="top" align="end" sideOffset={10} onKeyDown={stopCanvas}>
      <div className="node-look-recipes" role="menu" aria-label="画面菜单">
        {RECIPE_COLUMNS.map(names => <div className="node-look-recipe-col" key={names[0]}>
          {names.map(name => {
            const group = groups.find(item => item.name === name);
            if (!group) return null;
            return <section key={name}><h3>{name}</h3>{group.items.map(item => {
              const Icon = RECIPE_ICONS[item.id] ?? Sparkles;
              return <button type="button" role="menuitem" key={item.id} onClick={() => use(item)}><i aria-hidden="true"><Icon size={18} /></i>{item.label}</button>;
            })}</section>;
          })}
        </div>)}
      </div>
    </PopoverContent>
  </Popover>;
}

function CameraColumn({ label, value, onPrev, onNext, children }: { label: string; value: string; onPrev: () => void; onNext: () => void; children: ReactNode }) {
  return <div className="node-look-camera-col"><span>{label}</span><button type="button" aria-label={`${label}上一个`} onClick={onPrev}><ChevronUp size={16} /></button><div className="node-look-camera-card">{children}</div><button type="button" aria-label={`${label}下一个`} onClick={onNext}><ChevronDown size={16} /></button><strong>{value}</strong></div>;
}

export function CameraButton({ value, limit, onChange }: { value: string; limit: number; onChange: (value: string) => void }) {
  const saved = readCamera(value);
  const [open, setOpen] = useState(false);
  const [on, setOn] = useState(!!saved);
  const [pick, setPick] = useState<CameraPick>(saved ?? DEFAULT_CAMERA);
  useEffect(() => {
    const next = readCamera(value);
    setOn(!!next);
    if (next) setPick(next);
  }, [value]);
  const commit = (nextOn: boolean, nextPick: CameraPick) => {
    const saved = readCamera(value);
    const wanted = nextOn ? `${nextPick.body}，${nextPick.lens}，${nextPick.focal}mm，${nextPick.aperture}。` : "";
    const current = saved ? `${saved.body}，${saved.lens}，${saved.focal}mm，${saved.aperture}。` : "";
    if (wanted === current) return;
    const text = writeCamera(value, nextOn ? nextPick : null, limit);
    if (text === value) {
      toast.info(nextOn ? "描述写满了，摄像机这行没有写进去" : "描述写满了，摄像机这行没有去掉");
      setOn(!!saved);
      if (saved) setPick(saved);
      return;
    }
    onChange(text);
  };
  const choose = (next: CameraPick) => { setPick(next); if (on) commit(true, next); };
  return <Popover open={open} onOpenChange={setOpen}>
    <PopoverTrigger type="button" className="node-look-icon is-round" aria-label="摄像机" title="把摄像机选择写入描述" data-on={on}><Camera size={15} /></PopoverTrigger>
    <PopoverContent className="node-look-popover node-look-camera-menu canvas-surface" side="top" align="end" sideOffset={10} onKeyDown={stopCanvas}>
      <header className="node-look-camera-head"><strong>摄像机</strong><button type="button" aria-label="关闭摄像机" onClick={() => setOpen(false)}><X size={16} /></button></header>
      <div className="node-look-camera-grid">
        <CameraColumn label="相机" value={pick.body} onPrev={() => choose({ ...pick, body: cycle(CAMERA_BODIES, pick.body, -1) })} onNext={() => choose({ ...pick, body: cycle(CAMERA_BODIES, pick.body, 1) })}><CameraArt kind="body" /></CameraColumn>
        <CameraColumn label="镜头" value={pick.lens} onPrev={() => choose({ ...pick, lens: cycle(CAMERA_LENSES, pick.lens, -1) })} onNext={() => choose({ ...pick, lens: cycle(CAMERA_LENSES, pick.lens, 1) })}><CameraArt kind="lens" /></CameraColumn>
        <CameraColumn label="焦距" value="mm" onPrev={() => choose({ ...pick, focal: cycle(CAMERA_FOCALS, pick.focal, -1) })} onNext={() => choose({ ...pick, focal: cycle(CAMERA_FOCALS, pick.focal, 1) })}><b>{pick.focal}</b></CameraColumn>
        <CameraColumn label="光圈" value={pick.aperture} onPrev={() => choose({ ...pick, aperture: cycle(CAMERA_APERTURES, pick.aperture, -1) })} onNext={() => choose({ ...pick, aperture: cycle(CAMERA_APERTURES, pick.aperture, 1) })}><CameraArt kind="iris" /></CameraColumn>
      </div>
      <label className="node-look-switch" title="打开后写成一行描述。单位是 mm。模型只把它当成成像语言。"><span>{on ? "写入描述" : "关闭"}</span><input type="checkbox" checked={on} aria-label="把摄像机选择写入描述" onChange={event => { const next = event.target.checked; setOn(next); commit(next, pick); }} /><i aria-hidden="true" /></label>
    </PopoverContent>
  </Popover>;
}

export function VideoModeMenu({ value, limit, onChange }: { value: string; limit: number; onChange: (value: string) => void }) {
  const [open, setOpen] = useState(false);
  const current = readVideoMode(value);
  const selected = VIDEO_MODES.find(mode => mode.id === current) ?? VIDEO_MODES[0];
  const icons = { default: Sparkles, explain: AudioLines, ads: Layers, talk: Mic, mix: Clapperboard };
  return <Popover open={open} onOpenChange={setOpen}>
    <PopoverTrigger type="button" className="node-look-model" aria-label={`成片方式，当前 ${selected.label}`}>{selected.label}<ChevronDown size={13} /></PopoverTrigger>
    <PopoverContent className="node-look-popover node-look-mode-menu canvas-surface" side="top" align="start" sideOffset={10} onKeyDown={stopCanvas}>
      <div className="node-look-modes" role="listbox" aria-label="成片方式">
        {VIDEO_MODES.map(mode => {
          const Icon = icons[mode.id];
          const on = mode.id === current;
          return <button type="button" role="option" aria-selected={on} key={mode.id} onClick={() => { const next = writeVideoMode(value, mode.id, limit); if (next === value && mode.id !== current) toast.info("描述写满了，成片方式没有写进去"); else onChange(next); setOpen(false); }}><Icon size={15} /><span><strong>{mode.label}</strong><small>{mode.detail}</small></span>{on && <Check size={14} />}</button>;
        })}
      </div>
    </PopoverContent>
  </Popover>;
}

export function StyleButton({ style, onStyle, disabled }: { style?: string; onStyle?: (style: string) => void; disabled?: boolean }) {
  const [open, setOpen] = useState(false);
  const trigger = useRef<HTMLButtonElement>(null);
  const [tab, setTab] = useState<"ready" | "starred" | "recent">("ready");
  const [query, setQuery] = useState("");
  const [stars, writeStars] = useStoredList(STYLE_STARS, open, STYLE_NAMES);
  const [recent, writeRecent] = useStoredList(STYLE_RECENT, open, STYLE_NAMES, 8);
  if (!onStyle && !disabled) return null;
  const source = tab === "starred" ? stars : tab === "recent" ? recent : [...visualStyles];
  const visible = source.filter(item => !query.trim() || item.includes(query.trim()));
  const choose = (item: string) => { onStyle?.(item); writeRecent(rememberName(recent, item)); setOpen(false); };
  return <>
    <button ref={trigger} type="button" className="node-look-try" disabled={disabled || !onStyle} title={disabled ? "这一卡的画面风格写在连续性设定里" : "选择画面风格"} onClick={() => { setTab("ready"); setQuery(""); setOpen(true); }}><SwatchBook size={14} />风格</button>
    {open && <Dialog open onOpenChange={setOpen}><DialogContent className="node-look-dialog canvas-surface" showCloseButton={false} aria-label="画面风格" onCloseAutoFocus={event => { if (trigger.current?.isConnected) { event.preventDefault(); trigger.current.focus(); } }}>
      <DialogTitle className="sr-only">画面风格</DialogTitle>
      <header className="node-look-library-head">
        <div className="node-look-tabs" role="tablist" aria-label="风格范围">
          {([["ready", "可用"], ["starred", "收藏"], ["recent", "最近"]] as const).map(([id, label]) => <button type="button" role="tab" aria-selected={tab === id} key={id} onClick={() => setTab(id)}>{label}</button>)}
        </div>
        <label className="node-look-search"><Search size={14} /><input aria-label="搜索风格" placeholder="搜索风格" value={query} onChange={event => setQuery(event.target.value)} /></label>
        <button type="button" aria-label="关闭画面风格" onClick={() => setOpen(false)}><X size={18} /></button>
      </header>
      <DialogDescription className="node-look-note">这里是项目里可用的风格。选中后写在出图开头，不会换成别人的素材。</DialogDescription>
      <div className="node-look-library" role="listbox" aria-label="画面风格">
        {visible.length === 0 && <p className="node-look-empty">{tab === "starred" ? "还没有收藏的风格" : tab === "recent" ? "还没有用过的风格" : "没有匹配的风格"}</p>}
        {visible.map(item => <div className="node-look-style" data-selected={item === style} key={item}>
          <button type="button" role="option" aria-selected={item === style} onClick={() => choose(item)}><i className="node-look-swatch" style={{ background: STYLE_NOTES[item]?.ink ?? "#888" }} /><strong>{item}</strong><small>{STYLE_NOTES[item]?.note ?? "项目风格"}</small></button>
          <button type="button" className="node-look-star" aria-pressed={stars.includes(item)} aria-label={stars.includes(item) ? `取消收藏${item}` : `收藏${item}`} onClick={() => writeStars(toggleName(stars, item))}><Star size={14} /></button>
        </div>)}
      </div>
    </DialogContent></Dialog>}
  </>;
}

export function MovementPicker({ movement, onMovement }: { movement: string; onMovement: (value: string) => void }) {
  const [open, setOpen] = useState(false);
  const trigger = useRef<HTMLButtonElement>(null);
  const [tab, setTab] = useState<"all" | "starred" | "mine">("all");
  const [query, setQuery] = useState("");
  const [draft, setDraft] = useState("");
  const [stars, writeStars] = useStoredList(MOVE_STARS, open, MOVEMENT_NAMES);
  const [custom, writeCustom] = useStoredList(MOVE_CUSTOM, open);
  const catalog = MOVEMENTS.filter(item => !query.trim() || item.label.includes(query.trim()));
  const starred = catalog.filter(item => stars.includes(item.label));
  const mine = custom.filter(item => !query.trim() || item.includes(query.trim()));
  const choose = (value: string) => { onMovement(value); setOpen(false); };
  const create = () => {
    const next = addName(custom, draft);
    if (!next.ok) { toast.info(next.reason); return; }
    writeCustom(next.names);
    setDraft("");
    choose(draft.trim());
  };
  return <>
    <button ref={trigger} type="button" className="node-prompt-model" aria-label="镜头运动" onClick={() => { setTab("all"); setQuery(""); setOpen(true); }}>{movement}<ChevronDown size={13} /></button>
    {open && <Dialog open onOpenChange={setOpen}><DialogContent className="node-look-dialog canvas-surface" showCloseButton={false} aria-label="运镜" onCloseAutoFocus={event => { if (trigger.current?.isConnected) { event.preventDefault(); trigger.current.focus(); } }}>
      <DialogTitle className="sr-only">运镜</DialogTitle>
      <header className="node-look-library-head">
        <div className="node-look-tabs" role="tablist" aria-label="运镜范围">
          {([["all", "运镜"], ["starred", "收藏"], ["mine", "我的"]] as const).map(([id, label]) => <button type="button" role="tab" aria-selected={tab === id} key={id} onClick={() => setTab(id)}>{label}</button>)}
        </div>
        <label className="node-look-search"><Search size={14} /><input aria-label="搜索运镜" placeholder="搜索运镜名称" value={query} onChange={event => setQuery(event.target.value)} /></label>
        <button type="button" aria-label="关闭运镜" onClick={() => setOpen(false)}><X size={18} /></button>
      </header>
      <DialogDescription className="node-look-note">选中后记到这一镜。这里没有运镜成片，图示只说明运动方向。</DialogDescription>
      {tab === "mine" ? <div className="node-look-library">
        <button type="button" className="node-look-create" onClick={() => document.getElementById("node-look-movement-name")?.focus()}><Plus size={22} /><span>新建运镜</span></button>
        {mine.length === 0 && <p className="node-look-empty">还没有自己的运镜</p>}
        {mine.map(item => <button type="button" className="node-look-mine" aria-pressed={item === movement} key={item} onClick={() => choose(item)}>{item}</button>)}
        <form className="node-look-create-form" onSubmit={event => { event.preventDefault(); create(); }}>
          <input id="node-look-movement-name" aria-label="新运镜名称" maxLength={16} placeholder="写一个名称，例如斜向推近" value={draft} onChange={event => setDraft(event.target.value)} />
          <button type="submit">保存并使用</button>
        </form>
      </div> : <div className="node-look-library node-look-motions">
        {(tab === "starred" ? starred : catalog).length === 0 && <p className="node-look-empty">{tab === "starred" ? "还没有收藏的运镜" : "没有匹配的运镜"}</p>}
        {(tab === "starred" ? starred : catalog).map(item => <div className="node-look-tile" data-selected={item.label === movement} key={item.id}>
          <button type="button" aria-pressed={item.label === movement} onClick={() => choose(item.label)}><span className="node-look-tile-art"><MotionGlyph glyph={item.label === "盘旋抬升" ? "orbit-up" : item.label === "盘旋下降" ? "orbit-down" : item.glyph} /></span>{item.label}</button>
          <button type="button" className="node-look-star" aria-pressed={stars.includes(item.label)} aria-label={stars.includes(item.label) ? `取消收藏${item.label}` : `收藏${item.label}`} onClick={() => writeStars(toggleName(stars, item.label))}><Star size={14} /></button>
        </div>)}
      </div>}
    </DialogContent></Dialog>}
  </>;
}

export function LookTries({ onUpload, onRepaint, repaintBlocked, style, onStyle, styleLocked }: {
  onUpload?: () => void; onRepaint?: () => void; repaintBlocked?: string | null; style?: string; onStyle?: (style: string) => void; styleLocked?: boolean;
}) {
  return <div className="node-look-tries" role="group" aria-label="画面入口">
    {onUpload && <button type="button" onClick={onUpload}><Plus size={14} />参考</button>}
    <button type="button" disabled={!onRepaint || !!repaintBlocked} title={repaintBlocked || (onRepaint ? "在画面上标出要改的一块" : "这一卡还不能局部重绘")} onClick={onRepaint}><Crosshair size={14} />标记</button>
    <StyleButton style={style} onStyle={onStyle} disabled={styleLocked} />
  </div>;
}

export function LookAdvanced({ linked, on, onToggle }: { linked: boolean; on: boolean; onToggle: (on: boolean) => void }) {
  const title = linked ? "打开后，发送时把已连接的角色、场景和画面写进描述。" : "先把角色或场景连到这张卡，发送时才能带上引用。";
  return <button type="button" className="node-look-icon" aria-pressed={on} data-on={on} disabled={!linked && !on} aria-label="智能引用" title={title} onClick={() => onToggle(!on)}><Reference size={15} /></button>;
}

export function CiteButton({ onClick }: { onClick: () => void }) {
  return <button type="button" className="node-look-icon" aria-label="按引用填写" title="按引用填写" onClick={onClick}><Link2 size={15} /></button>;
}
