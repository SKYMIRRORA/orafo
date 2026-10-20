import { updateTextLayer, type PosterSizes } from "./poster";
import type { XiaopaiPosterTextProposal, XiaopaiPosterTextSource } from "./xiaopai-protocol";

export type PosterAssistantTarget = { projectId: string; cardId: string };

export function posterTextSource(target: PosterAssistantTarget | undefined, sizes: PosterSizes, selectedId: string | null, revision: string): XiaopaiPosterTextSource | null {
  if (!target || !selectedId) return null;
  const layer = sizes.layout.elements.find(element => element.id === selectedId);
  if (!layer || layer.type !== "text" || layer.hidden || (layer as typeof layer & { locked?: boolean }).locked) return null;
  return { ...target, layerId: layer.id, ratio: sizes.ratio, text: layer.text ?? "", revision };
}

/** Only the selected draft text may change; saved layouts remain untouched. */
export function applyPosterTextDraft(target: PosterAssistantTarget | undefined, sizes: PosterSizes, selectedId: string | null, revision: string, proposal: XiaopaiPosterTextProposal, original: XiaopaiPosterTextSource): PosterSizes {
  const current = posterTextSource(target, sizes, selectedId, revision);
  if (!current || proposal.kind !== "poster_text" || proposal.cardId !== current.cardId || proposal.layerId !== current.layerId || typeof proposal.text !== "string" || !proposal.text.trim() || proposal.text.length > 4000 ||
    current.projectId !== original.projectId || current.cardId !== original.cardId || current.layerId !== original.layerId || current.ratio !== original.ratio || current.text !== original.text || current.revision !== original.revision) {
    throw new Error("选中的文字层或图文草稿已变化，请按当前内容重新提出修改要求。");
  }
  const layout = updateTextLayer(sizes.layout, current.layerId, { text: proposal.text });
  return layout === sizes.layout ? sizes : { ...sizes, layout };
}
