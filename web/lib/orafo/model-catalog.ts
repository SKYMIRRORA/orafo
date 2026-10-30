import { useEffect, useState } from "react";
import { api } from "./http";

export type MediaKind = "image" | "video" | "audio";

export type CatalogModel = {
  id: string;
  modality: MediaKind;
  name: string;
  summary: string;
  wait: string;
  capability?: string;
  ready: boolean;
  /** Server may mark Ready demo/fixture rows; purchasable is the buy/dispatch gate (G-03/G-04). */
  purchasable?: boolean;
  fixtureOnly?: boolean;
  placeholder?: boolean;
  configuredModel?: string;
  verification?: string;
  recordedOn: string;
  /** A prediction from the configured primary channel; never a fallback policy. */
  billingModes?: string[];
  activeBilling?: string;
};

/** Older servers may still describe two stored tracks. Do not present them as
 * active routing or verified provider-account billing. */
export function modelBillingHint(row: { ready: boolean; status?: number; activeBilling?: string; billingModes?: string[] }) {
  if (!row.ready || row.status === 0) return null;
  const single = row.billingModes?.length === 1 && row.billingModes[0] === row.activeBilling;
  const mode = single && (row.activeBilling === 'subscription' || row.activeBilling === 'paygo') ? row.activeBilling : null;
  return {
    label: mode === 'subscription' ? '单通道 · 订阅推测' : mode === 'paygo' ? '单通道 · 按量推测' : '单通道 · 计费待核对',
    detail: mode
      ? '根据当前单通道的凭证格式和接入配置推测，尚未核对供应商账户、套餐余额或实际账单。发送仍需核对原报价；不会自动换到另一计费通道。'
      : '当前按已配置的单通道发送，计费方式尚不能确认。发送前核对通道配置与原报价；保存双轨配置不会启用自动兜底。',
  };
}

export type MediaComposeRequest = {
  modality: MediaKind;
  text: string;
  modelId: string;
  modelName: string;
  ready: boolean;
  capability?: string;
  configuredModel?: string;
  cardId?: string;
  canFocus?: boolean;
  /** Speech is the wired voice. Music models leave this false. */
  audio?: { language: "Chinese" | "English"; speech: boolean; model?: string; sampleRate?: number; format?: string };
};

export const MODEL_CATALOG_RECORDED_ON = "2026-10-28";

export const STUDIO_LIMIT: Record<MediaKind, number> = { image: 2000, video: 2000, audio: 600 };

export const IMAGE_INTENTS = [
  { id: "texture", label: "质感", text: "加强材质和表面细节，保持主体不变。" },
  { id: "wide", label: "全景", text: "改成更完整的全景，主体仍留在画面里。" },
  { id: "angles", label: "多角度", text: "给出同一主体的几个清晰角度。" },
  { id: "light", label: "打光", text: "调整光线方向和明暗，不改主体。" },
  { id: "grid", label: "九宫格", text: "排成九宫格，每格是同一主体的一种变化。" },
] as const;

export const VIDEO_INTENTS = [
  { id: "cut", label: "剪辑", text: "按这一段的动作重新组织镜头。" },
  { id: "hd", label: "高清", text: "在现有画面上提高清晰度。" },
] as const;

const FALLBACK: CatalogModel[] = [
  ["seedance-2.5", "video", "Seedance 2.5", "全能参考，音画同步最长约 30 秒", "2min"],
  ["seedance-2.5-sample", "video", "Seedance 2.5 样片", "样片模式", "1min"],
  ["seedance-2.0", "video", "Seedance 2.0", "音画同步最长约 15 秒", "2min"],
  ["wan-3.0", "video", "Wan 3.0", "视频生成", "3min"],
  ["wan-3.0-prime", "video", "Wan 3.0 Prime", "视频生成", "1min"],
  ["vidu-q4", "video", "Vidu Q4 Preview", "预览通道", "3min"],
  ["minimax-h3", "video", "Minimax H3", "当前视频通道", "2min"],
  ["minimax-h3-highspeed", "video", "Minimax H3 Highspeed", "质量与速度平衡，仅 768P", "2min"],
  ["minimax-h3-lite", "video", "Minimax H3 Lite", "轻量视频，480P/768P", "2min"],
  ["minimax-h3-max", "video", "Minimax H3 Max", "更长的动作和 480P", "2min"],
  ["seedream-5.0-pro", "image", "Seedream 5.0 Pro", "参考图与局部编辑", "20s"],
  ["image-01", "image", "image-01", "当前文字出图", ""],
  ["image-01-live", "image", "image-01-live", "MiniMax 参考图生图", "20s"],
  ["qwen-image-3.0-pro", "image", "千问图像 3.0 Pro", "文字出图和最多 3 张参考图", "40s"],
  ["qwen-image-3.0", "image", "千问图像 3.0", "更快的文字出图和参考图", "25s"],
  ["qwen-image-2.1", "image", "千问图像 2.1 Turbo 本机", "这台电脑上的文生图和图生图，长边 1024", "1min"],
  ["seed-audio-1.0", "audio", "Seed Audio 1.0", "多模态音频生成，支持人声、音效、音乐一体化创作", ""],
  ["minimax-speech-2.8-hd", "audio", "Minimax-speech-2.8-hd", "语音", ""],
  ["minimax-speech-2.8-turbo", "audio", "Minimax-speech-2.8-turbo", "语音", ""],
  ["minimax-speech-2.6-hd", "audio", "Minimax-speech-2.6-hd", "语音 2.6 HD", ""],
  ["minimax-speech-2.6-turbo", "audio", "Minimax-speech-2.6-turbo", "语音 2.6 Turbo", ""],
  ["eleven-v3", "audio", "Eleven V3", "语音", ""],
  ["eleven-music-v3", "audio", "Eleven Music V3", "音乐", ""],
  ["mureka-v8", "audio", "Mureka V8", "音乐", ""],
  ["qwen3-tts", "audio", "千问配音", "当前配音", ""],
].map(([id, modality, name, summary, wait]) => {
  // Match gateway.catalogModelFixtureOnly: demo/sample video rows may be Ready later but never purchasable (G-04).
  const fixtureOnly = id.startsWith("seedance-") || id.startsWith("wan-") || id.startsWith("vidu-");
  return {
    id,
    modality: modality as MediaKind,
    name,
    summary,
    wait,
    ready: false,
    fixtureOnly,
    purchasable: false,
    recordedOn: MODEL_CATALOG_RECORDED_ON,
  };
});

export function fallbackCatalog() {
  return FALLBACK.map(item => ({ ...item }));
}

// Fallback only. The managed list is the server catalog: a metadata row stays
// on the menu, and ready follows a live channel ability.
const WIRED: Record<string, { capability: string; models: string[] }[]> = {
  "image-01": [{ capability: "image.generate", models: ["image-01"] }],
  "image-01-live": [{ capability: "image.live", models: ["image-01-live"] }],
  "qwen-image-3.0-pro": [{ capability: "image.qwen-pro", models: ["qwen-image-3.0-pro"] }],
  "qwen-image-3.0": [{ capability: "image.qwen", models: ["qwen-image-3.0"] }],
  "qwen-image-2.1": [{ capability: "image.local", models: ["qwen-image-2.1"] }],
  "minimax-h3": [{ capability: "video.generate", models: ["MiniMax-H3"] }],
  "minimax-h3-highspeed": [{ capability: "video.generate", models: ["MiniMax-H3-Highspeed"] }],
  "minimax-h3-lite": [{ capability: "video.generate", models: ["MiniMax-H3-Lite"] }],
  "minimax-h3-max": [{ capability: "video.generate", models: ["MiniMax-H3-Max"] }],
  "wan-3.0": [{ capability: "video.generate", models: ["wan3.0-video"] }],
  "wan-3.0-prime": [{ capability: "video.generate", models: ["wan3.0-video-prime"] }],
  "seedance-2.5": [{ capability: "video.generate", models: ["doubao-seedance-2-5-260628"] }],
  "seedance-2.0": [{ capability: "video.generate", models: ["doubao-seedance-2-0-260128"] }],
  "vidu-q4": [{ capability: "video.generate", models: ["viduq4-preview"] }],
  "seedream-5.0-pro": [{ capability: "image.multireference", models: ["doubao-seedream-5-0-pro-260628"] }, { capability: "image.edit", models: ["doubao-seedream-5-0-pro-260628"] }],
  "qwen3-tts": [{ capability: "audio.tts", models: ["qwen3-tts-flash", "qwen-audio-3.0-tts-plus"] }],
  "seed-audio-1.0": [{ capability: "audio.seed", models: ["seed-audio-1.0"] }],
  "minimax-speech-2.8-hd": [{ capability: "audio.minimax-hd", models: ["speech-2.8-hd"] }],
  "minimax-speech-2.8-turbo": [{ capability: "audio.minimax-turbo", models: ["speech-2.8-turbo"] }],
  "minimax-speech-2.6-hd": [{ capability: "audio.minimax-2.6-hd", models: ["speech-2.6-hd"] }],
  "minimax-speech-2.6-turbo": [{ capability: "audio.minimax-2.6-turbo", models: ["speech-2.6-turbo"] }],
  "eleven-v3": [{ capability: "audio.eleven", models: ["eleven_v3"] }],
  "eleven-music-v3": [{ capability: "audio.eleven-music", models: ["music_v2_5"] }],
  "mureka-v8": [{ capability: "audio.mureka", models: ["mureka-8"] }],
};

export function applyCatalog(remote: CatalogModel[] | undefined | null, capabilities?: { id?: string; model?: string; available?: boolean }[]): CatalogModel[] {
  const list = (remote ?? []).filter(item => item?.id && (item.modality === "image" || item.modality === "video" || item.modality === "audio"));
  const authoritative = Array.isArray(remote) && (remote.length === 0 || remote.some(item => typeof item?.ready === 'boolean'));
  const base = (authoritative ? list : list.length ? list : fallbackCatalog()).map(item => {
    const fixtureOnly = !!item.fixtureOnly || item.id.startsWith("seedance-") || item.id.startsWith("wan-") || item.id.startsWith("vidu-");
    // G-03: nil-endpoint placeholders stay off the public menu (server already omits them; filter if a stale client cache sends them).
    const placeholder = !!item.placeholder || item.id.startsWith("lib-image") || item.id.startsWith("general-image");
    const ready = !!item.ready && !placeholder;
    // Prefer explicit server purchasable; otherwise Ready && !fixture && !placeholder (G-04).
    const purchasable = item.purchasable === true ? true : item.purchasable === false ? false : ready && !fixtureOnly && !placeholder;
    return {
      ...item,
      summary: item.summary ?? "",
      wait: item.wait ?? "",
      ready,
      fixtureOnly,
      placeholder,
      purchasable,
      recordedOn: item.recordedOn || MODEL_CATALOG_RECORDED_ON,
    };
  }).filter(item => !item.placeholder);
  if (authoritative) return base;
  if (base.some(item => item.ready) || !capabilities?.length) return base;
  const next: CatalogModel[] = base.map(item => {
    for (const check of WIRED[item.id] ?? []) {
      const capability = capabilities.find(entry => entry.id === check.capability && entry.available && entry.model && check.models.includes(entry.model));
      if (capability?.id && capability.model) return { ...item, ready: true, capability: capability.id, configuredModel: capability.model };
    }
    return item;
  });
  for (const extra of [
    { modality: "image" as const, capability: "image.generate", id: "configured-image", summary: "当前已接入的出图模型" },
    { modality: "video" as const, capability: "video.generate", id: "configured-video", summary: "当前已接入的视频模型" },
    { modality: "audio" as const, capability: "audio.tts", id: "configured-audio", summary: "当前已接入的配音模型" },
  ]) {
    const capability = capabilities.find(entry => entry.id === extra.capability && entry.available && entry.model);
    if (!capability?.model || next.some(item => item.ready && item.capability === extra.capability && item.configuredModel === capability.model)) continue;
    const row: CatalogModel = { id: extra.id, modality: extra.modality, name: capability.model, summary: extra.summary, wait: "", ready: true, capability: extra.capability, configuredModel: capability.model, recordedOn: MODEL_CATALOG_RECORDED_ON };
    let last = -1;
    next.forEach((item, index) => { if (item.modality === extra.modality) last = index; });
    next.splice(last + 1, 0, row);
  }
  return next;
}

export const AUDIO_CARD_IDS = ["seed-audio-1.0", "minimax-speech-2.8-hd", "minimax-speech-2.8-turbo", "eleven-v3", "eleven-music-v3", "mureka-v8"] as const;

const AUDIO_CARD_SUMMARY: Record<string, string> = {
  "seed-audio-1.0": "多模态音频生成，支持人声、音效、音乐一体化创作",
};

/** The six names on an audio card. Wired speech stays on the shot line, not in this menu. */
export function audioCardModels(models: CatalogModel[]) {
  const live = new Map(models.filter(item => item.modality === "audio").map(item => [item.id, item]));
  return AUDIO_CARD_IDS.flatMap(id => {
    const item = live.get(id);
    if (!item) return [];
    const summary = AUDIO_CARD_SUMMARY[id] ?? item.summary;
    return [summary === item.summary ? item : { ...item, summary }];
  });
}

export function isPurchasableModel(model: CatalogModel | undefined) {
  if (!model) return false;
  if (model.placeholder) return false;
  if (model.purchasable === false) return false;
  if (model.purchasable === true) return true;
  return !!model.ready && !model.fixtureOnly;
}

export function pickModel(models: CatalogModel[], modality: MediaKind, selectedId?: string) {
  const list = models.filter(item => item.modality === modality && !item.placeholder);
  return list.find(item => item.id === selectedId) ?? list.find(item => isPurchasableModel(item)) ?? list.find(item => item.ready) ?? list[0];
}

export function toggleIntent(draft: string, text: string, on: boolean, limit: number) {
  const rows = draft.split("\n");
  const has = rows.some(row => row.trim() === text);
  let next = draft;
  if (on && !has) next = draft.trim() ? `${text}\n${draft.trim()}` : text;
  else if (!on && has) next = rows.filter(row => row.trim() !== text).join("\n").trim();
  return Array.from(next).slice(0, limit).join("");
}

export function activeIntents(draft: string, intents: readonly { id: string; text: string }[]) {
  const rows = draft.split("\n").map(row => row.trim());
  return intents.filter(item => rows.includes(item.text)).map(item => item.id);
}

export function studioHint(model: CatalogModel | undefined) {
  if (!model) return "当前没有可用模型，请到模型管理配置后再发送。";
  if (model.placeholder) return "这个条目只是目录占位，没有真实调用端点，不能发送。";
  if (model.fixtureOnly || model.purchasable === false) return "这个模型仅用于演示/样片校验，未完成可购真实输出验收，不能按可购通道发送。";
  if (!model.ready) return "这个模型已记录，生成通道还没接上。发送只会留下这句话。";
  if (model.capability === "image.generate" || model.capability === "image.qwen" || model.capability === "image.qwen-pro") return "发送后按这句话出图。有参考图时一并带上。";
  if (model.capability === "image.live") return "发送后按这句话和一张参考图出图。";
  if (model.capability === "image.local") return "发送后用这台电脑上的千问图像 2.1 Turbo 出图。有参考图时按图生图。";
  if (model.capability === "image.multireference" || model.capability === "image.edit") return "发送后写入描述。参考图和局部编辑走这条通道。";
  if (model.capability === "video.generate") return "发送后用已接入的视频模型做这一段。";
  if (model.capability === "audio.tts") return "发送后用千问配音读这句台词。";
  if (model.capability?.startsWith("audio.")) return "发送后用已接入的这个音频模型。没有公开单价时不会发出。";
  return "这个模型已记录。";
}

export type ModelDesk = {
  vendors: { id: string; name: string; count: number }[];
  models: ManagedModel[];
  missing: string[];
};

export type ManagedModel = Omit<CatalogModel, 'modality' | 'wait' | 'recordedOn'> & {
  modality: MediaKind | 'text' | 'dictation' | 'transcription' | 'decision';
  /** Management responses omit catalog-only timing fields. Accept public
   * explanatory projections when a compatible server supplies them. */
  wait?: string;
  recordedOn?: string;
  revision?: number;
  patterns?: string[];
  vendor: string;
  tags: string;
  nameRule: number;
  status: number;
  syncOfficial: number;
  endpoints: string[];
  upstream?: string;
  boundChannels: { name: string; type: string }[];
  missing: boolean;
  billingModes?: string[];
  activeBilling?: string;
};

export function readyUpstream(models: CatalogModel[], id?: string) {
  return models.find(item => item.id === id && isPurchasableModel(item) && item.configuredModel)?.configuredModel;
}

export function deskSections(desk: ModelDesk) {
  return desk.vendors.map(vendor => ({ ...vendor, models: desk.models.filter(model => model.vendor === vendor.id && !model.missing) })).filter(section => section.models.length > 0);
}

export function useModelCatalog() {
  const [models, setModels] = useState<CatalogModel[]>([]);
  useEffect(() => {
    let alive = true;
    let turn = 0;
    const refresh = () => { const ticket = ++turn; void loadModelCatalog().then(list => { if (alive && ticket === turn) setModels(list); }); };
    refresh();
    window.addEventListener('orafo:model-catalog-change', refresh);
    window.addEventListener('focus', refresh);
    return () => { alive = false; window.removeEventListener('orafo:model-catalog-change', refresh); window.removeEventListener('focus', refresh); };
  }, []);
  return models;
}

let capabilitiesRequest: Promise<{ models?: CatalogModel[]; capabilities?: { id?: string; model?: string; available?: boolean }[]; modelDesk?: ModelDesk }> | null = null;
let capabilitiesAt = 0;

export function invalidateModelCatalog() {
  capabilitiesRequest = null;
  if (typeof window !== 'undefined') window.dispatchEvent(new Event('orafo:model-catalog-change'));
}

export function loadCapabilitiesPayload() {
  if (Date.now() - capabilitiesAt > 5000) capabilitiesRequest = null;
  if (!capabilitiesRequest) capabilitiesAt = Date.now();
  capabilitiesRequest ??= api.request<{ models?: CatalogModel[]; capabilities?: { id?: string; model?: string; available?: boolean }[]; modelDesk?: ModelDesk }>("GET", "/runtime/capabilities").then(body => body ?? {}, () => ({}));
  return capabilitiesRequest;
}

export function loadModelCatalog() {
  return loadCapabilitiesPayload().then(body => applyCatalog(body.models, body.capabilities));
}

export function useModelDesk() {
  const [desk, setDesk] = useState<ModelDesk | null>(null);
  useEffect(() => {
    let alive = true;
    let turn = 0;
    const refresh = () => { const ticket = ++turn; void loadCapabilitiesPayload().then(body => { if (alive && ticket === turn) setDesk(body.modelDesk ?? null); }); };
    refresh();
    window.addEventListener('orafo:model-catalog-change', refresh);
    window.addEventListener('focus', refresh);
    return () => { alive = false; window.removeEventListener('orafo:model-catalog-change', refresh); window.removeEventListener('focus', refresh); };
  }, []);
  return desk;
}
