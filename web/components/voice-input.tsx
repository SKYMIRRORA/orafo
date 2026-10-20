import { useEffect, useRef, useState } from "react";
import { createPortal } from "react-dom";
import { LoaderCircle, Mic, Square } from "lucide-react";
import { toast } from "sonner";
import { DICTATION_MAX_SECONDS, DICTATION_SAMPLE_RATE, clipDictation, dictationFailure, encodeWavPcm16, insertDictationText, resampleLinear, transcribeDictation } from "@/lib/orafo/dictation";
import "./voice-input.css";

type Field = HTMLInputElement | HTMLTextAreaElement;
type Phase = "idle" | "recording" | "sending";

const TEXT_TYPES = new Set(["text", "search", "url", "email", "tel"]);

function voiceField(node: EventTarget | null): node is Field {
  if (typeof HTMLInputElement === "undefined") return false;
  if (node instanceof HTMLTextAreaElement) return !node.disabled && !node.readOnly && !node.closest("[data-voice-ignore]");
  if (!(node instanceof HTMLInputElement) || node.disabled || node.readOnly || node.closest("[data-voice-ignore]")) return false;
  return TEXT_TYPES.has((node.type || "text").toLowerCase());
}

function place(rect: DOMRect) {
  const size = window.matchMedia("(pointer: coarse)").matches ? 44 : 36;
  const margin = 6;
  let top = rect.height <= 56 ? rect.top + (rect.height - size) / 2 : rect.bottom - size - margin;
  let left = rect.right - size - margin;
  left = Math.min(Math.max(8, left), window.innerWidth - size - 8);
  top = Math.min(Math.max(8, top), window.innerHeight - size - 8);
  return { left, top };
}

function writeField(field: Field, value: string, caret: number) {
  const prototype = field instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype;
  const setter = Object.getOwnPropertyDescriptor(prototype, "value")?.set;
  if (!setter) return;
  setter.call(field, value);
  field.dispatchEvent(new Event("input", { bubbles: true }));
  try { field.setSelectionRange(caret, caret); } catch { /* some inputs reject a range after the value event */ }
}

export function VoiceInput({ available }: { available: boolean }) {
  const fieldRef = useRef<Field | null>(null);
  const phaseRef = useRef<Phase>("idle");
  const sessionRef = useRef<{ stop: (reason: "user" | "limit" | "cancel") => void } | null>(null);
  const openingRef = useRef(false);
  const mountedRef = useRef(true);
  const [phase, setPhase] = useState<Phase>("idle");
  const [box, setBox] = useState<{ left: number; top: number } | null>(null);
  phaseRef.current = phase;

  useEffect(() => {
    if (!available) return;
    const update = () => {
      const field = fieldRef.current;
      if (!field || !field.isConnected) {
        if (phaseRef.current !== "recording") setBox(null);
        return;
      }
      const rect = field.getBoundingClientRect();
      if (rect.width <= 0 || rect.height <= 0) {
        setBox(null);
        return;
      }
      setBox(place(rect));
    };
    const remember = (node: EventTarget | null) => {
      if (phaseRef.current === "recording" || phaseRef.current === "sending") return;
      if (!voiceField(node)) return;
      fieldRef.current = node;
      update();
    };
    const onFocus = (event: FocusEvent) => remember(event.target);
    const onBlur = (event: FocusEvent) => {
      if (phaseRef.current !== "idle") return;
      const next = event.relatedTarget;
      if (next instanceof Element && next.closest(".voice-input")) return;
      if (voiceField(document.activeElement)) {
        fieldRef.current = document.activeElement;
        update();
        return;
      }
      fieldRef.current = null;
      setBox(null);
    };
    if (voiceField(document.activeElement)) fieldRef.current = document.activeElement;
    update();
    document.addEventListener("focusin", onFocus);
    document.addEventListener("focusout", onBlur);
    window.addEventListener("resize", update);
    document.addEventListener("scroll", update, true);
    return () => {
      document.removeEventListener("focusin", onFocus);
      document.removeEventListener("focusout", onBlur);
      window.removeEventListener("resize", update);
      document.removeEventListener("scroll", update, true);
    };
  }, [available]);

  useEffect(() => () => { mountedRef.current = false; sessionRef.current?.stop("cancel"); }, []);

  function setLive(next: Phase) {
    if (!mountedRef.current) return;
    setPhase(next);
  }

  async function start() {
    const field = fieldRef.current;
    if (!field || !field.isConnected || phaseRef.current !== "idle" || openingRef.current) return;
    openingRef.current = true;
    if (!navigator.mediaDevices?.getUserMedia || typeof MediaRecorder === "undefined") {
      openingRef.current = false;
      toast.error("当前页面不能使用麦克风");
      return;
    }
    let stream: MediaStream;
    try {
      stream = await navigator.mediaDevices.getUserMedia({ audio: { channelCount: 1, echoCancellation: true, noiseSuppression: true } });
    } catch (error) {
      openingRef.current = false;
      const name = error instanceof DOMException ? error.name : "";
      toast.error(name === "NotAllowedError" || name === "SecurityError" ? "需要允许使用麦克风，才能语音输入" : name === "NotFoundError" ? "没有找到麦克风" : "麦克风没有打开，请再试一次");
      return;
    }
    if (!mountedRef.current || !field.isConnected || phaseRef.current !== "idle") {
      openingRef.current = false;
      stream.getTracks().forEach(track => track.stop());
      return;
    }
    const mime = ["audio/webm;codecs=opus", "audio/webm", "audio/mp4"].find(item => MediaRecorder.isTypeSupported(item));
    let recorder: MediaRecorder;
    try {
      recorder = mime ? new MediaRecorder(stream, { mimeType: mime }) : new MediaRecorder(stream);
    } catch {
      openingRef.current = false;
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
    try { recorder.start(); } catch {
      openingRef.current = false;
      window.clearTimeout(timer);
      sessionRef.current = null;
      stream.getTracks().forEach(track => track.stop());
      toast.error("这个浏览器还不能在这里录音");
      return;
    }
    openingRef.current = false;
    setLive("recording");
    await stopped;
    window.clearTimeout(timer);
    sessionRef.current = null;
    stream.getTracks().forEach(track => track.stop());
    if (outcome.reason === "cancel" || !mountedRef.current) {
      setLive("idle");
      return;
    }
    if (!field.isConnected) {
      setLive("idle");
      toast.error("输入框已经关闭，这次语音没有写入");
      return;
    }
    setLive("sending");
    try {
      const blob = new Blob(chunks, { type: recorder.mimeType || mime || "audio/webm" });
      if (blob.size < 100) {
        toast.error("说得太短了，请再说一句");
        return;
      }
      const context = new AudioContext();
      try {
        const decoded = await context.decodeAudioData(await blob.arrayBuffer());
        const channel = decoded.getChannelData(0);
        const speech = clipDictation(resampleLinear(channel, decoded.sampleRate, DICTATION_SAMPLE_RATE));
        if (speech.samples.length < DICTATION_SAMPLE_RATE / 3) {
          toast.error("说得太短了，请再说一句");
          return;
        }
        if (outcome.reason === "limit" || speech.capped) toast.message("已录满三分钟，正在识别");
        const wav = new Blob([encodeWavPcm16(speech.samples, DICTATION_SAMPLE_RATE)], { type: "audio/wav" });
        const text = (await transcribeDictation(wav)).trim();
        if (!field.isConnected) {
          toast.error("输入框已经关闭，这次语音没有写入");
          return;
        }
        if (!text) {
          toast.error("没有听清，请再说一次");
          return;
        }
        const next = insertDictationText(field.value, field.selectionStart ?? field.value.length, field.selectionEnd ?? field.value.length, field.maxLength, text);
        if (next.status === "full") {
          toast.error("这里已经写满了，语音没有写进去");
          return;
        }
        writeField(field, next.value, next.caret);
        field.focus();
        if (next.status === "truncated") toast.message("有一部分没有写进去，这个输入框已经到字数上限");
      } finally {
        await context.close();
      }
    } catch (error) {
      toast.error(dictationFailure(error));
    } finally {
      setLive("idle");
    }
  }

  function press() {
    if (phaseRef.current === "sending") return;
    if (phaseRef.current === "recording") {
      sessionRef.current?.stop("user");
      return;
    }
    void start();
  }

  useEffect(() => {
    if (!available) return;
    const onKey = (event: KeyboardEvent) => {
      if (event.key === "Escape" && phaseRef.current === "recording") {
        event.preventDefault();
        sessionRef.current?.stop("cancel");
      }
    };
    window.addEventListener("keydown", onKey);
    return () => window.removeEventListener("keydown", onKey);
  }, [available]);

  if (!available || !box || typeof document === "undefined") return null;
  const label = phase === "recording" ? "停止并识别" : phase === "sending" ? "正在识别" : "语音输入";
  return createPortal(
    <button
      type="button"
      className={`voice-input${phase === "recording" ? " is-recording" : ""}${phase === "sending" ? " is-sending" : ""}`}
      style={{ left: box.left, top: box.top }}
      aria-label={label}
      title={phase === "idle" ? "语音输入，使用千问识别" : label}
      disabled={phase === "sending"}
      onPointerDown={event => { event.preventDefault(); event.currentTarget.setPointerCapture(event.pointerId); }}
      onPointerUp={event => { if (event.currentTarget.hasPointerCapture(event.pointerId)) event.currentTarget.releasePointerCapture(event.pointerId); press(); }}
      onClick={event => { if (event.detail === 0) press(); }}
    >
      {phase === "sending" ? <LoaderCircle size={16} /> : phase === "recording" ? <Square size={14} /> : <Mic size={16} />}
    </button>,
    document.body,
  );
}
