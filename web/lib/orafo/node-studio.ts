import type { NodeKind } from "@/lib/studio";

export type NodeStudio = "script" | "image" | "video" | "audio" | "text";

/** A poster titled「文本」or「文本节点…」is a writing card. Image posters keep their own titles. */
export function isTextNode(input: { title?: string; poster?: boolean } | null | undefined) {
  const title = (input?.title ?? "").trim();
  return !!input?.poster && (title === "文本" || title.startsWith("文本节点"));
}

/** A poster titled「音频」or「音频节点…」is a sound card. Shot lines stay on the video composer. */
export function isAudioNode(input: { title?: string; poster?: boolean } | null | undefined) {
  const title = (input?.title ?? "").trim();
  return !!input?.poster && (title === "音频" || title.startsWith("音频节点"));
}

/** A poster titled「智能剪辑」or「智能剪辑节点…」cuts existing shots. It does not generate a picture. */
export function isEditNode(input: { title?: string; poster?: boolean } | null | undefined) {
  const title = (input?.title ?? "").trim();
  return !!input?.poster && (title === "智能剪辑" || title.startsWith("智能剪辑节点"));
}

export function nodeStudioKind(input: { kind: NodeKind; poster?: boolean; line?: boolean; title?: string }): NodeStudio {
  if (input.kind === "script") return "script";
  if (isTextNode(input)) return "text";
  if (isAudioNode(input)) return "audio";
  if (input.kind === "character" || input.kind === "scene" || input.poster) return "image";
  if (input.line && input.kind === "shot") return "audio";
  return "video";
}

const REFERENCE_LABEL: Record<string, string> = {
  character: "角色",
  scene: "场景",
  script: "剧本",
  prop: "道具",
  pose: "站位",
  voice: "声线",
  audio: "音频",
  video: "视频",
  image: "画面",
};

export function referenceFacts(links: { title: string; kind: string; text?: string; image?: string }[]) {
  let picture = 0;
  return links.flatMap(link => {
    const name = link.title.trim();
    if (!name) return [];
    const label = REFERENCE_LABEL[link.kind] ?? "引用";
    const text = link.text?.trim();
    const mark = link.image?.trim() ? `图片${++picture}` : "";
    return [`${mark ? `${mark} ` : ""}${label} ${name}${text ? `：${Array.from(text).slice(0, 180).join("")}` : ""}`];
  });
}

export function fillNodePrompt(current: string, facts: string[], limit = 24000) {
  const missing = facts.map(item => item.trim()).filter((item, index, all) => item && !current.includes(item) && all.indexOf(item) === index);
  if (!missing.length) return { text: current, added: 0 };
  const next = current.trim() ? `${current.trim()}\n${missing.join("\n")}` : missing.join("\n");
  return { text: Array.from(next).slice(0, limit).join(""), added: missing.length };
}
