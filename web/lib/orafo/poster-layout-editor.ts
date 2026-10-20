import type { PosterElement } from "../studio";
import type { PosterSizes } from "./poster";
import type { PosterAssistantTarget } from "./poster-text-editor";
import { validateXiaopaiPosterLayoutProposal, type XiaopaiPosterLayoutLayer, type XiaopaiPosterLayoutSource } from "./poster-layout-contract";

const STALE_LAYOUT = "当前图文草稿已变化，请按当前排版与样式重新提出修改要求。";

/** Explicitly project editable local layers; media identities never enter AI context. */
export function posterLayoutSource(target: PosterAssistantTarget | undefined, sizes: PosterSizes, selectedId: string | null, revision: string): XiaopaiPosterLayoutSource | null {
  if (!target) return null;
  // Every real layer participates, including protected and non-editable ones.
  // Otherwise a shared id could apply one safe patch to an excluded image.
  const ids = new Set<string>();
  for (const element of sizes.layout.elements) {
    if (typeof element.id !== "string" || !element.id.trim() || ids.has(element.id)) return null;
    ids.add(element.id);
  }
  const layers: XiaopaiPosterLayoutLayer[] = sizes.layout.elements.flatMap((element) => {
    if ((element.type !== "text" && element.type !== "rect") || element.hidden || (element as PosterElement & { locked?: boolean }).locked) return [];
    const layer: XiaopaiPosterLayoutLayer = {
      id: element.id,
      type: element.type,
      x: element.x,
      y: element.y,
      width: element.width,
      height: element.height,
    };
    if (typeof element.opacity === "number") layer.opacity = element.opacity;
    if (typeof element.rotation === "number") layer.rotation = element.rotation;
    if (typeof element.color === "string") layer.color = element.color;
    if (element.type === "text") {
      layer.text = element.text ?? "";
      if (typeof element.fontSize === "number") layer.fontSize = element.fontSize;
      if (typeof element.fontFamily === "string") layer.fontFamily = element.fontFamily;
      if (typeof element.fontWeight === "number") layer.fontWeight = element.fontWeight;
      if (typeof element.letterSpacing === "number") layer.letterSpacing = element.letterSpacing;
      if (typeof element.lineHeight === "number") layer.lineHeight = element.lineHeight;
      if (element.textAlign === "left" || element.textAlign === "center" || element.textAlign === "right") layer.textAlign = element.textAlign;
    }
    return [layer];
  });
  return {
    projectId: target.projectId,
    cardId: target.cardId,
    revision,
    ratio: sizes.ratio,
    width: sizes.layout.width,
    height: sizes.layout.height,
    ...(typeof sizes.layout.background === "string" ? { background: sizes.layout.background } : {}),
    selectedLayerId: selectedId,
    layers,
  };
}

/** Validate the whole proposal before producing one immutable local-draft change. */
export function applyPosterLayoutDraft(target: PosterAssistantTarget | undefined, sizes: PosterSizes, selectedId: string | null, revision: string, proposal: unknown, original: XiaopaiPosterLayoutSource): PosterSizes {
  const current = posterLayoutSource(target, sizes, selectedId, revision);
  if (!current || JSON.stringify(current) !== JSON.stringify(original)) throw new Error(STALE_LAYOUT);
  const accepted = validateXiaopaiPosterLayoutProposal(proposal, current);
  const patches = new Map(accepted.changes.map((change) => [change.layerId, change.patch]));
  const elements = patches.size ? sizes.layout.elements.map((element) => {
    const patch = patches.get(element.id);
    return patch ? { ...element, ...patch } : element;
  }) : sizes.layout.elements;
  return {
    ...sizes,
    layout: {
      ...sizes.layout,
      elements,
      ...(accepted.background !== undefined ? { background: accepted.background } : {}),
    },
  };
}
