"use client";

import { useSyncExternalStore, type ReactNode } from "react";
import { readAccountControls, subscribeAccountControls, DEFAULT_ACCOUNT_CONTROLS } from "@/lib/orafo/account-controls";

export function AiPreviewMark({ media }: { media: "image" | "video" | "audio" | "other" }) {
  const controls = useSyncExternalStore(subscribeAccountControls, readAccountControls, () => DEFAULT_ACCOUNT_CONTROLS);
  if (!controls.watermark.show || (media !== "image" && media !== "video")) return null;
  return <span className="ai-preview-mark">{controls.watermark.text}</span>;
}

export function AiPreviewFrame({ media, children }: { media: "image" | "video" | "audio" | "other"; children: ReactNode }) {
  return <div className="ai-preview-frame">{children}<AiPreviewMark media={media} /></div>;
}
