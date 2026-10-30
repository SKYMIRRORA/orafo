// In-document search for the script editor (R-1029-02 audit C12).
// Pure helpers so the 24,000-character editor can jump between hits without
// touching the document itself. Source offsets refer to the canonical text;
// scriptFindTextareaMatch maps them to the browser's normalized display value.
export type ScriptFindMatch = { start: number; end: number; line: number };

export function scriptFindMatches(document: string, query: string, limit = 500): ScriptFindMatch[] {
  if (!query) return [];
  const pattern = new RegExp(query.replace(/[.*+?^${}()|[\]\\]/g, '\\$&'), 'giu');
  // Line numbers are counted on raw "\n" splits; parseDocument normalizes
  // CRLF the same way, so read-mode block lines stay aligned.
  const lineStarts: number[] = [0];
  for (let index = 0; index < document.length; index++) if (document.charCodeAt(index) === 10) lineStarts.push(index + 1);
  const matches: ScriptFindMatch[] = [];
  while (matches.length < limit) {
    const match = pattern.exec(document);
    if (!match) break;
    const at = match.index;
    let line = lineStarts.length - 1;
    while (line > 0 && lineStarts[line] > at) line--;
    matches.push({ start: at, end: at + match[0].length, line });
  }
  return matches;
}

/** HTML textareas expose LF even when the canonical document contains CRLF.
 * Compare that display projection, then locate the same literal occurrence in
 * the actual DOM value. Neither string is changed or written back to the draft.
 */
export function scriptFindTextareaMatch(document: string, textareaValue: string, query: string, index: number): ScriptFindMatch | undefined {
  if (!Number.isSafeInteger(index) || index < 0 || document.replace(/\r\n?/g, '\n') !== textareaValue) return undefined;
  return scriptFindMatches(textareaValue, query)[index];
}

export function scriptFindStep(count: number, index: number, direction: 1 | -1, from?: number): number {
  if (count <= 0) return -1;
  const base = from ?? index;
  return ((base + direction) % count + count) % count;
}

export type ScriptFindState = { open: boolean; query: string; index: number };

export function scriptFindClamp(state: ScriptFindState, count: number): number {
  if (count <= 0) return 0;
  return state.index >= 0 && state.index < count ? state.index : 0;
}

// R-1029-05 D4-02：阅读态命中可能落在段落内部。选择 ≤ 命中行的最近块锚点；
// 命中行在所有块之前时退回第一个块；没有锚点时返回 undefined（由调用方提示）。
export function scriptFindAnchorLine(anchors: readonly number[], line: number): number | undefined {
  if (!anchors.length) return undefined;
  let target: number | undefined;
  for (const anchor of anchors) { if (anchor <= line) target = anchor; else break; }
  return target ?? anchors[0];
}
