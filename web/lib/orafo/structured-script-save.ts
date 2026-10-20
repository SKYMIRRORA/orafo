import type { PlannedCommand } from "./diff";
import { OrafoApiError } from "./http";

export type StructuredScriptBlock = { id: string; kind: string; text: string; contentRevision: number; [key: string]: unknown };
export type StructuredScriptState = { id: string; revision: number; blocks: StructuredScriptBlock[]; scenes: unknown[]; text: string; plainEditable: boolean };
const object = (value: unknown): value is Record<string, unknown> => !!value && typeof value === "object" && !Array.isArray(value);
const uuid = /^[0-9a-f]{8}-[0-9a-f]{4}-[1-5][0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$/i;

export function readStructuredScriptState(row: unknown): StructuredScriptState | undefined {
  if (!object(row) || typeof row.id !== "string" || !uuid.test(row.id) || !Number.isSafeInteger(row.revision) || Number(row.revision) < 1 || !object(row.document) || row.document.schemaVersion !== 1 || !Array.isArray(row.document.blocks) || !Array.isArray(row.document.scenes)) return undefined;
  const blocks = row.document.blocks;
  if (!blocks.every((block): block is StructuredScriptBlock => object(block) && typeof block.id === "string" && uuid.test(block.id) && typeof block.kind === "string" && typeof block.text === "string" && Number.isSafeInteger(block.contentRevision) && Number(block.contentRevision) > 0)) return undefined;
  return { id: row.id, revision: Number(row.revision), blocks: structuredClone(blocks), scenes: structuredClone(row.document.scenes), text: blocks.map((block) => block.text).join("\n\n"), plainEditable: blocks.length === 1 && blocks[0].kind === "raw" && !blocks[0].sceneId && row.document.scenes.length === 0 };
}

export function structuredScriptConflict(): OrafoApiError {
  return new OrafoApiError(409, { code: "structured_script_conflict", message: "分集正文已在别处更新，已载入最新版本；请核对后重新编辑。" });
}

export function structuredScriptSave(input: { entityId: string; entityRevision: number; state?: StructuredScriptState; before: string; text: string }): PlannedCommand | null {
  const { state } = input;
  if (!state?.plainEditable) return null;
  if (state.text !== input.before) throw structuredScriptConflict();
  if (Array.from(input.text).length > 100000 || input.text.includes("\u0000")) throw new OrafoApiError(422, { code: "script_text_invalid", message: "当前分集正文最多100,000个字符且不能含空字符，请缩小单集后保存。" });
  return { type: "script.save", payload: { id: state.id, blocks: [{ ...state.blocks[0], text: input.text }], scenes: structuredClone(state.scenes) }, entityIds: [input.entityId], expected: { [input.entityId]: input.entityRevision, [state.id]: state.revision }, refetchAfter: true };
}

// A generic field-wise rebase may preserve a local string over somebody else's
// new string. Structured canonical script edits require a new author decision.
export function assertStructuredScriptRebase(before: string, target: string, remote: string, structured: boolean) {
  if (structured && target !== before && remote !== before && target !== remote) throw structuredScriptConflict();
}
