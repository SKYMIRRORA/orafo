import { audioSpeechLanguage, type AudioOutput } from "./node-look";

/** Build MediaComposeRequest.audio from the studio AudioOutputMenu selection. */
export function studioComposeAudioField(
  output: AudioOutput,
  selected: { id: string; ready: boolean; capability?: string },
) {
  return {
    language: audioSpeechLanguage(output.language),
    speech: !!selected.ready,
    model: selected.id,
    sampleRate: Number((output.rate || "24k").replace("k", "000")),
    format: output.format,
  };
}
