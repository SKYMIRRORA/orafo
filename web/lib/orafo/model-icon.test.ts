import { readFileSync } from "node:fs";
import { describe, expect, it } from "vitest";
import { fallbackCatalog } from "./model-catalog";
import { modelIconSrc, resolveModelIcon } from "./model-icon";

const marks: Record<string, string | null> = {
  "seedance-2.5": "jimeng",
  "seedance-2.5-sample": "jimeng",
  "seedance-2.0": "jimeng",
  "wan-3.0": "wan",
  "wan-3.0-prime": "wan",
  "vidu-q4": "vidu",
  "minimax-h3": "minimax",
  "minimax-h3-highspeed": "minimax",
  "minimax-h3-lite": "minimax",
  "minimax-h3-max": "minimax",
  "seedream-5.0-pro": "jimeng",
  "image-01": "minimax",
  "image-01-live": "minimax",
  "qwen-image-3.0-pro": "qwen",
  "qwen-image-3.0": "qwen",
  "qwen-image-2.1": "qwen",
  "seed-audio-1.0": "bytedance",
  "minimax-speech-2.8-hd": "minimax",
  "minimax-speech-2.8-turbo": "minimax",
  "minimax-speech-2.6-hd": "minimax",
  "minimax-speech-2.6-turbo": "minimax",
  "eleven-v3": "elevenlabs",
  "eleven-music-v3": "elevenlabs",
  "mureka-v8": null,
  "qwen3-tts": "qwen",
};

describe("model icons", () => {
  it("assigns a supplier mark to every recorded model that has one", () => {
    const list = fallbackCatalog();
    expect(list.map(model => model.id).sort()).toEqual(Object.keys(marks).sort());
    for (const model of list) expect(resolveModelIcon(model)).toBe(marks[model.id]);
  });

  it("keeps a later channel model on its own supplier", () => {
    // Desk-only nil-endpoint placeholders (G-03) are not in fallbackCatalog; icons stay unset.
    expect(resolveModelIcon("lib-image")).toBeNull();
    expect(resolveModelIcon("general-image-pro")).toBeNull();
    expect(resolveModelIcon("minimax-h3-max")).toBe("minimax");
    expect(resolveModelIcon("wan3.0-video")).toBe("wan");
    expect(resolveModelIcon("doubao-seedance-2-5-260628")).toBe("jimeng");
    expect(resolveModelIcon({ id: "configured-video", name: "kling-v2", configuredModel: "kling-v2" })).toBe("kling");
    expect(resolveModelIcon("gpt-4o")).toBe("openai");
    expect(resolveModelIcon("claude-sonnet")).toBe("claude");
    expect(resolveModelIcon("gemini-2.5-flash")).toBe("gemini");
    expect(resolveModelIcon("music_v2_5")).toBeNull();
    expect(resolveModelIcon("studio-image")).toBeNull();
    expect(resolveModelIcon("configured-image")).toBeNull();
    expect(resolveModelIcon("udio-120")).toBe("udio");
    expect(resolveModelIcon("")).toBeNull();
  });

  it("points each assigned mark at a local file", () => {
    const icons = new Set(Object.values(marks).filter((icon): icon is string => !!icon));
    icons.add("kling");
    icons.add("openai");
    for (const icon of icons) {
      const file = new URL(`../../public${modelIconSrc(icon)}`, import.meta.url);
      const bytes = readFileSync(file);
      expect(bytes.byteLength).toBeGreaterThan(32);
      if (icon !== "wan") expect(bytes.toString("utf8").toLowerCase()).not.toContain("currentcolor");
    }
  });
});
