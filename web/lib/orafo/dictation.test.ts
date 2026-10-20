import { describe, expect, it } from "vitest";
import { OrafoApiError } from "./http";
import { DICTATION_SAMPLE_RATE, clipDictation, dictationFailure, encodeWavPcm16, insertDictationText, resampleLinear } from "./dictation";

describe("qwen dictation", () => {
  it("encodes 16-bit mono wav at the qwen sample rate", () => {
    const wav = new Uint8Array(encodeWavPcm16(new Float32Array([0, 1, -1]), DICTATION_SAMPLE_RATE));
    const view = new DataView(wav.buffer);
    expect(String.fromCharCode(...wav.slice(0, 4))).toBe("RIFF");
    expect(String.fromCharCode(...wav.slice(8, 12))).toBe("WAVE");
    expect(view.getUint16(20, true)).toBe(1);
    expect(view.getUint16(22, true)).toBe(1);
    expect(view.getUint32(24, true)).toBe(16000);
    expect(view.getUint16(34, true)).toBe(16);
    expect(view.getInt16(44, true)).toBe(0);
    expect(view.getInt16(46, true)).toBe(32767);
    expect(view.getInt16(48, true)).toBe(-32768);
  });

  it("resamples and clips a recording to three minutes", () => {
    const down = resampleLinear(new Float32Array([0, 1, 0, -1]), 8000, 16000);
    expect(down.length).toBe(8);
    const long = new Float32Array(DICTATION_SAMPLE_RATE * 181);
    const clipped = clipDictation(long);
    expect(clipped.capped).toBe(true);
    expect(clipped.samples.length).toBe(DICTATION_SAMPLE_RATE * 180);
  });

  it("inserts speech at the caret and keeps the field limit", () => {
    expect(insertDictationText("你好世界", 2, 2, -1, "港口")).toEqual({ value: "你好 港口世界", caret: 5, status: "inserted" });
    expect(insertDictationText("你好世界", 2, 4, -1, "  港口 ")).toEqual({ value: "你好 港口", caret: 5, status: "inserted" });
    expect(insertDictationText("", 0, 0, 2, "你好世界")).toEqual({ value: "你好", caret: 2, status: "truncated" });
    expect(insertDictationText("abcd", 4, 4, 4, "字")).toEqual({ value: "abcd", caret: 4, status: "full" });
    expect(insertDictationText("已有", 2, 2, -1, "   ")).toEqual({ value: "已有", caret: 2, status: "full" });
  });

  it("uses fixed chinese when qwen does not return text", () => {
    expect(dictationFailure(new OrafoApiError(503, { code: "capability_unavailable", message: "provider" }))).toContain("ORAFO_TTS_*");
    expect(dictationFailure(new OrafoApiError(502, { code: "http_502", message: "bad gateway" }))).toBe("千问这次没有返回文字，请再说一次");
    expect(dictationFailure(new Error("microphone"))).toBe("千问这次没有返回文字，请再说一次");
  });
});
