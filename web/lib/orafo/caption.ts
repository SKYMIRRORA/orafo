import type { PlannedCommand } from "./diff";

const UUID = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;
const CAPTION_NAME = "orafo/film-speech-caption/v1";
const NARRATION_NAME = "orafo/film-narration/v1";

export type SpeechCaptionShot = { id: string; duration: number; kind?: string };
export type SpeechCaptionTrack = { id: string; kind?: string };
export type SpeechCaptionClip = { id: string; entityId?: string | null; trackId?: string; startTick?: number };
export type StoredCaption = { id: string; revision: number; startTick: number; endTick: number; text: string };

function rotl(value: number, shift: number) {
  return ((value << shift) | (value >>> (32 - shift))) >>> 0;
}

function sha1(message: Uint8Array) {
  const bitLength = message.length * 8;
  const length = ((message.length + 9 + 63) >> 6) << 6;
  const buffer = new ArrayBuffer(length);
  const bytes = new Uint8Array(buffer);
  bytes.set(message);
  bytes[message.length] = 0x80;
  const view = new DataView(buffer);
  view.setUint32(length - 8, Math.floor(bitLength / 0x100000000), false);
  view.setUint32(length - 4, bitLength >>> 0, false);
  let h0 = 0x67452301;
  let h1 = 0xefcdab89;
  let h2 = 0x98badcfe;
  let h3 = 0x10325476;
  let h4 = 0xc3d2e1f0;
  const words = new Uint32Array(80);
  for (let index = 0; index < length; index += 64) {
    for (let word = 0; word < 16; word += 1) words[word] = view.getUint32(index + word * 4, false);
    for (let word = 16; word < 80; word += 1) words[word] = rotl(words[word - 3] ^ words[word - 8] ^ words[word - 14] ^ words[word - 16], 1);
    let a = h0;
    let b = h1;
    let c = h2;
    let d = h3;
    let e = h4;
    for (let word = 0; word < 80; word += 1) {
      const f = word < 20 ? ((b & c) | (~b & d)) >>> 0 : word < 40 ? (b ^ c ^ d) >>> 0 : word < 60 ? ((b & c) | (b & d) | (c & d)) >>> 0 : (b ^ c ^ d) >>> 0;
      const k = word < 20 ? 0x5a827999 : word < 40 ? 0x6ed9eba1 : word < 60 ? 0x8f1bbcdc : 0xca62c1d6;
      const next = (rotl(a, 5) + f + e + k + words[word]) >>> 0;
      e = d;
      d = c;
      c = rotl(b, 30);
      b = a;
      a = next;
    }
    h0 = (h0 + a) >>> 0;
    h1 = (h1 + b) >>> 0;
    h2 = (h2 + c) >>> 0;
    h3 = (h3 + d) >>> 0;
    h4 = (h4 + e) >>> 0;
  }
  const out = new Uint8Array(20);
  const written = new DataView(out.buffer);
  written.setUint32(0, h0, false);
  written.setUint32(4, h1, false);
  written.setUint32(8, h2, false);
  written.setUint32(12, h3, false);
  written.setUint32(16, h4, false);
  return out;
}

function uuidBytes(id: string) {
  if (!UUID.test(id)) return null;
  const hex = id.replaceAll("-", "");
  const out = new Uint8Array(16);
  for (let index = 0; index < 16; index += 1) out[index] = Number.parseInt(hex.slice(index * 2, index * 2 + 2), 16);
  return out;
}

function formatUuid(bytes: Uint8Array) {
  const hex = [...bytes].map((byte) => byte.toString(16).padStart(2, "0")).join("");
  return `${hex.slice(0, 8)}-${hex.slice(8, 12)}-${hex.slice(12, 16)}-${hex.slice(16, 20)}-${hex.slice(20)}`;
}

// UUID v5. A result equal to the namespace is refused so a derived id cannot replace that id.
export function namedId(namespaceId: string, name: string): string | null {
  const namespace = uuidBytes(namespaceId);
  if (!namespace || name === "") return null;
  const encoded = new TextEncoder().encode(name);
  const material = new Uint8Array(namespace.length + encoded.length);
  material.set(namespace);
  material.set(encoded, namespace.length);
  const hashed = sha1(material).subarray(0, 16);
  hashed[6] = (hashed[6] & 0x0f) | 0x50;
  hashed[8] = (hashed[8] & 0x3f) | 0x80;
  const id = formatUuid(hashed);
  return id === namespaceId ? null : id;
}

// One caption id per shot. upsert stores this id, and the snapshot returns it.
export function speechCaptionId(shotId: string): string | null {
  return namedId(shotId, CAPTION_NAME);
}

// Audio adoption writes a sound usage, leaving the visual selected Take alone.
export function speechClipCommand(input: {
  shotId: string; takeId: string; durationMs: number; startTick: number; trackId: string;
  existing?: { id: string; revision: number; startTick?: number; volume?: number };
}): PlannedCommand | null {
  const id = input.existing?.id ?? namedId(input.shotId, NARRATION_NAME);
  if (!id || !UUID.test(input.takeId) || !UUID.test(input.trackId) || !Number.isSafeInteger(input.durationMs) || input.durationMs <= 0 || !Number.isSafeInteger(input.startTick) || input.startTick < 0) return null;
  return {
    type: "clip.upsert",
    payload: { id, entityId: input.shotId, kind: "media", trackId: input.trackId, takeId: input.takeId, startTick: input.existing?.startTick ?? input.startTick, durationTick: input.durationMs, sourceInTick: 0, sourceTimebase: 1000, timebase: 1000, playbackRate: { numerator: 1, denominator: 1 }, volume: input.existing?.volume ?? 1 },
    entityIds: [input.shotId], usageIds: input.existing ? [id] : [],
    expected: input.existing ? { [id]: input.existing.revision } : {}, refetchAfter: true,
  };
}

function tick(value: number) {
  return Number.isSafeInteger(value) && value >= 0 ? value : null;
}

function pictureStart(shotId: string, tracks: SpeechCaptionTrack[], clips: SpeechCaptionClip[]) {
  const picture = new Set(tracks.filter((track) => track.kind === "video" || track.kind === "image").map((track) => track.id));
  const found = clips.filter((clip) => clip.entityId === shotId && !!clip.trackId && picture.has(clip.trackId) && tick(clip.startTick ?? -1) != null);
  found.sort((left, right) => (left.startTick ?? 0) - (right.startTick ?? 0) || left.id.localeCompare(right.id));
  return found.length ? tick(found[0].startTick ?? -1) : null;
}

function summedStart(shotId: string, shots: SpeechCaptionShot[]) {
  let ticks = 0;
  for (const shot of shots) {
    if (shot.id === shotId) return tick(ticks);
    if (shot.kind === "poster") continue;
    const part = shot.duration * 1000;
    if (!Number.isFinite(shot.duration) || shot.duration <= 0 || tick(part) == null) return null;
    ticks += part;
    if (tick(ticks) == null) return null;
  }
  return null;
}

function upsert(id: string, startTick: number, endTick: number, text: string, revision: number | null): PlannedCommand | null {
  if (!UUID.test(id) || tick(startTick) == null || tick(endTick) == null || endTick <= startTick || text === "") return null;
  return {
    type: "caption.upsert",
    payload: { id, startTick, endTick, timebase: 1000, text },
    entityIds: [],
    expected: revision == null ? {} : { [id]: revision },
    refetchAfter: true,
  };
}

export function speechCaptionCommand(input: {
  shotId: string;
  notes: string;
  durationMs?: number | null;
  shots: SpeechCaptionShot[];
  tracks?: SpeechCaptionTrack[];
  clips?: SpeechCaptionClip[];
  captionId: string;
  existing?: StoredCaption | null;
}): PlannedCommand | null {
  const target = input.shots.find((shot) => shot.id === input.shotId);
  if (!target || target.kind === "poster") return null;
  if (typeof input.notes !== "string" || input.notes === "") return null;
  if (typeof input.durationMs !== "number" || !Number.isSafeInteger(input.durationMs) || input.durationMs <= 0) return null;
  if (input.existing && input.existing.id !== input.captionId) return null;
  const start = pictureStart(input.shotId, input.tracks ?? [], input.clips ?? []) ?? summedStart(input.shotId, input.shots);
  if (start == null) return null;
  const end = start + input.durationMs;
  if (!Number.isSafeInteger(end)) return null;
  return upsert(input.captionId, start, end, input.notes, input.existing ? input.existing.revision : null);
}

export function captionEditCommand(input: { caption: StoredCaption; text: string; startTick: number; endTick: number }): PlannedCommand | null {
  if (input.text === input.caption.text && input.startTick === input.caption.startTick && input.endTick === input.caption.endTick) return null;
  return upsert(input.caption.id, input.startTick, input.endTick, input.text, input.caption.revision);
}

export type SpeechTakeRef = { id: string; entityId: string; selected: boolean };

export function speechWillSelect(takes: SpeechTakeRef[], shotId: string, speech: { id: string; selected: boolean }) {
  if (speech.selected) return false;
  return !takes.some((take) => take.entityId === shotId && take.selected && take.id !== speech.id);
}

export function speechWriteCommands(input: {
  shotId: string;
  entityRevision: number;
  speech: { id: string; selected: boolean; revision: number };
  takes: SpeechTakeRef[];
  caption: PlannedCommand | null;
}): PlannedCommand[] {
  const commands: PlannedCommand[] = [];
  if (speechWillSelect(input.takes, input.shotId, input.speech)) {
    commands.push({
      type: "take.select",
      payload: { id: input.speech.id },
      entityIds: [input.shotId],
      expected: { [input.speech.id]: input.speech.revision, [input.shotId]: input.entityRevision },
      refetchAfter: true,
    });
  }
  if (input.caption) commands.push(input.caption);
  return commands;
}
