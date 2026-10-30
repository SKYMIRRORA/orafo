import { describe, expect, it } from "vitest";
import { DEFAULT_AUDIO_OUTPUT } from "./node-look";
import { studioComposeAudioField } from "./media-studio-audio";

describe("studioComposeAudioField (D3-03)", () => {
  it("puts language/rate/format into the compose audio field from the real selector", () => {
    const field = studioComposeAudioField(
      { language: "英文", rate: "16k", format: "mp3" },
      { id: "minimax-speech-2.8-hd", ready: true, capability: "audio.tts" },
    );
    expect(field).toEqual({
      language: "English",
      speech: true,
      model: "minimax-speech-2.8-hd",
      sampleRate: 16000,
      format: "mp3",
    });
  });

  it("defaults Chinese and marks non-ready models as non-speech", () => {
    const field = studioComposeAudioField(DEFAULT_AUDIO_OUTPUT, { id: "seed-audio-1.0", ready: false });
    expect(field.language).toBe("Chinese");
    expect(field.speech).toBe(false);
    expect(field.sampleRate).toBe(24000);
    expect(field.format).toBe("wav");
  });
});
