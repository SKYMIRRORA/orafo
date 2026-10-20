"use client";

import { useEffect, useRef, useState } from "react";
import { LoaderCircle, Mic, Square } from "lucide-react";
import { toast } from "sonner";
import { DICTATION_MAX_SECONDS, DICTATION_SAMPLE_RATE, clipDictation, dictationFailure, encodeWavPcm16, resampleLinear, transcribeDictation } from "@/lib/orafo/dictation";
import { OrafoApiError } from "@/lib/orafo/http";

type Phase = "idle" | "recording" | "sending";

export function ComposerMic({ available, disabled, onText }: { available: boolean; disabled?: boolean; onText: (text: string) => void }) {
  const [phase, setPhase] = useState<Phase>("idle");
  const phaseRef = useRef<Phase>("idle");
  const sessionRef = useRef<{ stop: (reason: "user" | "limit" | "cancel") => void } | null>(null);
  const mounted = useRef(true);
  phaseRef.current = phase;

  useEffect(() => () => { mounted.current = false; sessionRef.current?.stop("cancel"); }, []);

  async function start() {
    if (phaseRef.current !== "idle") return;
    if (!navigator.mediaDevices?.getUserMedia || typeof MediaRecorder === "undefined") {
      toast.error("当前页面不能使用麦克风");
      return;
    }
    let stream: MediaStream;
    try {
      stream = await navigator.mediaDevices.getUserMedia({ audio: { channelCount: 1, echoCancellation: true, noiseSuppression: true } });
    } catch (error) {
      const name = error instanceof DOMException ? error.name : "";
      toast.error(name === "NotAllowedError" || name === "SecurityError" ? "需要允许使用麦克风，才能语音输入" : name === "NotFoundError" ? "没有找到麦克风" : "麦克风没有打开，请再试一次");
      return;
    }
    if (!mounted.current || phaseRef.current !== "idle") {
      stream.getTracks().forEach(track => track.stop());
      return;
    }
    const mime = ["audio/webm;codecs=opus", "audio/webm", "audio/mp4"].find(item => MediaRecorder.isTypeSupported(item));
    let recorder: MediaRecorder;
    try { recorder = mime ? new MediaRecorder(stream, { mimeType: mime }) : new MediaRecorder(stream); }
    catch {
      stream.getTracks().forEach(track => track.stop());
      toast.error("这个浏览器还不能在这里录音");
      return;
    }
    const chunks: Blob[] = [];
    recorder.addEventListener("dataavailable", event => { if (event.data.size) chunks.push(event.data); });
    const outcome: { reason: "user" | "limit" | "cancel" } = { reason: "user" };
    const stopped = new Promise<void>(resolve => recorder.addEventListener("stop", () => resolve(), { once: true }));
    const timer = window.setTimeout(() => sessionRef.current?.stop("limit"), DICTATION_MAX_SECONDS * 1000);
    sessionRef.current = { stop(next) { outcome.reason = next; if (recorder.state !== "inactive") recorder.stop(); } };
    try { recorder.start(); }
    catch {
      window.clearTimeout(timer);
      sessionRef.current = null;
      stream.getTracks().forEach(track => track.stop());
      toast.error("这个浏览器还不能在这里录音");
      return;
    }
    setPhase("recording");
    await stopped;
    window.clearTimeout(timer);
    sessionRef.current = null;
    stream.getTracks().forEach(track => track.stop());
    if (outcome.reason === "cancel" || !mounted.current) { setPhase("idle"); return; }
    setPhase("sending");
    try {
      const blob = new Blob(chunks, { type: recorder.mimeType || mime || "audio/webm" });
      if (blob.size < 100) { toast.error("说得太短了，请再说一句"); return; }
      const context = new AudioContext();
      try {
        const decoded = await context.decodeAudioData(await blob.arrayBuffer());
        const speech = clipDictation(resampleLinear(decoded.getChannelData(0), decoded.sampleRate, DICTATION_SAMPLE_RATE));
        if (speech.samples.length < DICTATION_SAMPLE_RATE / 3) { toast.error("说得太短了，请再说一句"); return; }
        if (outcome.reason === "limit" || speech.capped) toast.message("已录满三分钟，正在识别");
        const text = (await transcribeDictation(new Blob([encodeWavPcm16(speech.samples, DICTATION_SAMPLE_RATE)], { type: "audio/wav" }))).trim();
        if (!mounted.current) return;
        if (!text) { toast.error("没有听清，请再说一次"); return; }
        onText(text);
      } finally { await context.close(); }
    } catch (error) {
      toast.error(dictationFailure(error));
    } finally { if (mounted.current) setPhase("idle"); }
  }

  function press() {
    if (disabled || phaseRef.current === "sending") return;
    if (!available) {
      toast.error(dictationFailure(new OrafoApiError(503, { code: "capability_unavailable", message: "dictation" })));
      return;
    }
    if (phaseRef.current === "recording") { sessionRef.current?.stop("user"); return; }
    void start();
  }

  const label = phase === "recording" ? "停止并识别" : phase === "sending" ? "正在识别" : "语音输入";
  return <button type="button" className={`composer-mic${phase === "recording" ? " is-recording" : ""}${phase === "sending" ? " is-sending" : ""}`} aria-label={label} title={label} disabled={disabled || phase === "sending"} onClick={press}>
    {phase === "sending" ? <LoaderCircle size={16} /> : phase === "recording" ? <Square size={14} /> : <Mic size={16} />}
  </button>;
}
