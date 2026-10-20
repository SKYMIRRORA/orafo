import { z } from "zod";

export type XiaopaiPosterLayoutLayer = {
  id: string; type: "text" | "rect"; x: number; y: number; width: number; height: number;
  opacity?: number; rotation?: number; text?: string; fontSize?: number; fontFamily?: string;
  fontWeight?: number; letterSpacing?: number; lineHeight?: number; color?: string;
  textAlign?: "left" | "center" | "right";
};

export type XiaopaiPosterLayoutSource = {
  projectId: string; cardId: string; revision: string; ratio: string | null;
  width: number; height: number; background?: string; selectedLayerId: string | null;
  layers: XiaopaiPosterLayoutLayer[];
};

const color = z.string().regex(/^#[0-9a-fA-F]{6}$/);
const finite = z.number().finite();
const patchSchema = z.object({
  x: finite.min(0).optional(), y: finite.min(0).optional(),
  width: finite.min(1).optional(), height: finite.min(1).optional(),
  opacity: finite.min(0).max(1).optional(), rotation: finite.min(-180).max(180).optional(),
  fontSize: finite.min(1).max(1024).optional(),
  fontFamily: z.enum(["sans-serif", "serif", "monospace"]).optional(),
  fontWeight: finite.int().min(100).max(900).optional(),
  letterSpacing: finite.min(-20).max(200).optional(), lineHeight: finite.min(0.5).max(4).optional(),
  color: color.optional(), textAlign: z.enum(["left", "center", "right"]).optional(),
}).strict().refine((patch) => Object.values(patch).some((value) => value !== undefined))
  .transform((patch) => Object.fromEntries(Object.entries(patch).filter(([, value]) => value !== undefined)) as typeof patch);

export const posterLayoutProposalSchema = z.object({
  kind: z.literal("poster_layout"), cardId: z.string().trim().min(1).max(120),
  changes: z.array(z.object({ layerId: z.string().trim().min(1).max(120), patch: patchSchema }).strict()).max(40),
  background: color.optional(),
}).strict().refine((proposal) => proposal.changes.length > 0 || proposal.background !== undefined);

export type XiaopaiPosterLayoutProposal = z.infer<typeof posterLayoutProposalSchema>;

const TEXT_STYLE_KEYS = new Set(["fontSize", "fontFamily", "fontWeight", "letterSpacing", "lineHeight", "textAlign"]);
const FRAME_KEYS = new Set(["x", "y", "width", "height"]);

/** Recheck the entire patch atomically before touching a local draft. */
export function validateXiaopaiPosterLayoutProposal(proposal: unknown, source: XiaopaiPosterLayoutSource): XiaopaiPosterLayoutProposal {
  const parsed = posterLayoutProposalSchema.parse(proposal);
  const fail = () => { throw new Error("图文排版提案与当前草稿无法核对，请按当前内容重新提出修改要求。"); };
  if (parsed.cardId !== source.cardId || !Number.isFinite(source.width) || !Number.isFinite(source.height) || source.width < 1 || source.height < 1) fail();
  const layers = new Map(source.layers.map((layer) => [layer.id, layer]));
  if (layers.size !== source.layers.length) fail();
  const changed = new Set<string>();
  let meaningful = parsed.background !== undefined && parsed.background !== source.background;
  for (const change of parsed.changes) {
    const layer = layers.get(change.layerId);
    if (!layer || changed.has(change.layerId) || !["text", "rect"].includes(layer.type)) fail();
    changed.add(change.layerId);
    const keys = Object.keys(change.patch).filter((key) => change.patch[key as keyof typeof change.patch] !== undefined);
    if (layer!.type === "rect" && keys.some((key) => TEXT_STYLE_KEYS.has(key))) fail();
    if (keys.some((key) => FRAME_KEYS.has(key))) {
      const { x, y, width, height } = { ...layer!, ...change.patch };
      if (![x, y, width, height].every(Number.isFinite) || x < 0 || y < 0 || width < 1 || height < 1 || x + width > source.width || y + height > source.height) fail();
    }
    meaningful ||= keys.some((key) => change.patch[key as keyof typeof change.patch] !== layer![key as keyof XiaopaiPosterLayoutLayer]);
  }
  if (!meaningful) fail();
  return parsed;
}

/** Explicit projection: never serialize private media or runtime extras. */
export function projectXiaopaiPosterLayoutSource(source: XiaopaiPosterLayoutSource): XiaopaiPosterLayoutSource {
  return {
    projectId: source.projectId, cardId: source.cardId, revision: source.revision, ratio: source.ratio,
    width: source.width, height: source.height, ...(source.background === undefined ? {} : { background: source.background }),
    selectedLayerId: source.selectedLayerId,
    layers: source.layers.map((layer) => ({
      id: layer.id, type: layer.type, x: layer.x, y: layer.y, width: layer.width, height: layer.height,
      ...(layer.opacity === undefined ? {} : { opacity: layer.opacity }), ...(layer.rotation === undefined ? {} : { rotation: layer.rotation }),
      ...(layer.color === undefined ? {} : { color: layer.color }),
      ...(layer.type !== "text" ? {} : {
        ...(layer.text === undefined ? {} : { text: layer.text }), ...(layer.fontSize === undefined ? {} : { fontSize: layer.fontSize }),
        ...(layer.fontFamily === undefined ? {} : { fontFamily: layer.fontFamily }), ...(layer.fontWeight === undefined ? {} : { fontWeight: layer.fontWeight }),
        ...(layer.letterSpacing === undefined ? {} : { letterSpacing: layer.letterSpacing }), ...(layer.lineHeight === undefined ? {} : { lineHeight: layer.lineHeight }),
        ...(layer.textAlign === undefined ? {} : { textAlign: layer.textAlign }),
      }),
    })),
  };
}
