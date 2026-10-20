import { OrafoApiError, api } from "./http";

export const DICTATION_SAMPLE_RATE = 16000;
export const DICTATION_MAX_SECONDS = 180;

export type DictationInsert = { value: string; caret: number; status: "inserted" | "truncated" | "full" };

export function resampleLinear(input: Float32Array, fromRate: number, toRate: number): Float32Array {
  if (fromRate === toRate || input.length === 0) return input;
  const length = Math.max(1, Math.round(input.length * toRate / fromRate));
  const out = new Float32Array(length);
  const last = input.length - 1;
  for (let i = 0; i < length; i++) {
    const position = i * fromRate / toRate;
    const index = Math.min(Math.floor(position), last);
    const next = Math.min(index + 1, last);
    const frac = position - index;
    out[i] = input[index] + (input[next] - input[index]) * frac;
  }
  return out;
}

export function encodeWavPcm16(samples: Float32Array, sampleRate: number): ArrayBuffer {
  const bytes = 44 + samples.length * 2;
  const view = new DataView(new ArrayBuffer(bytes));
  const write = (offset: number, text: string) => {
    for (let i = 0; i < text.length; i++) view.setUint8(offset + i, text.charCodeAt(i));
  };
  write(0, "RIFF");
  view.setUint32(4, bytes - 8, true);
  write(8, "WAVE");
  write(12, "fmt ");
  view.setUint32(16, 16, true);
  view.setUint16(20, 1, true);
  view.setUint16(22, 1, true);
  view.setUint32(24, sampleRate, true);
  view.setUint32(28, sampleRate * 2, true);
  view.setUint16(32, 2, true);
  view.setUint16(34, 16, true);
  write(36, "data");
  view.setUint32(40, samples.length * 2, true);
  let offset = 44;
  for (let i = 0; i < samples.length; i++) {
    const clamped = Math.max(-1, Math.min(1, samples[i] ?? 0));
    view.setInt16(offset, clamped < 0 ? clamped * 0x8000 : clamped * 0x7fff, true);
    offset += 2;
  }
  return view.buffer;
}

export function clipDictation(samples: Float32Array): { samples: Float32Array; capped: boolean } {
  const max = DICTATION_SAMPLE_RATE * DICTATION_MAX_SECONDS;
  if (samples.length <= max) return { samples, capped: false };
  return { samples: samples.subarray(0, max), capped: true };
}

export function insertDictationText(value: string, start: number, end: number, maxLength: number, transcript: string): DictationInsert {
  const spoken = transcript.replace(/\s+/g, " ").trim();
  const safeStart = Math.min(Math.max(start, 0), value.length);
  const safeEnd = Math.min(Math.max(end, safeStart), value.length);
  if (!spoken) return { value, caret: safeStart, status: "full" };
  const before = value.slice(0, safeStart);
  const after = value.slice(safeEnd);
  const lead = before.length > 0 && !/\s$/.test(before) ? " " : "";
  let piece = lead + spoken;
  const limit = maxLength >= 0 ? maxLength : Number.POSITIVE_INFINITY;
  const room = limit - before.length - after.length;
  let status: DictationInsert["status"] = "inserted";
  if (piece.length > room) {
    piece = piece.slice(0, Math.max(0, room));
    const last = piece.charCodeAt(piece.length - 1);
    if (last >= 0xd800 && last <= 0xdbff) piece = piece.slice(0, -1);
    status = piece.length === 0 ? "full" : "truncated";
  }
  if (!piece) return { value, caret: safeStart, status: "full" };
  return { value: before + piece + after, caret: before.length + piece.length, status };
}

export function dictationFailure(error: unknown): string {
  if (error instanceof OrafoApiError) {
    if (error.code === "capability_unavailable") return "语音输入还没有接上千问。在 backend/.env.local 填写 ORAFO_TTS_* 后重新运行 npm run dev";
    if (error.code === "file_too_large") return "这段语音超过三分钟，请说短一些再试";
    if (error.code === "invalid_argument") return "这段录音无法识别，请再用语音按钮说一次";
    if (error.status === 0) return "无法连接本机服务，请确认已运行 npm run dev";
  }
  return "千问这次没有返回文字，请再说一次";
}

export async function transcribeDictation(wav: Blob): Promise<string> {
  const body = new FormData();
  body.append("audio", wav, "dictation.wav");
  const result = await api.request<{ text?: unknown }>("POST", "/dictation", body);
  return typeof result.text === "string" ? result.text : "";
}
