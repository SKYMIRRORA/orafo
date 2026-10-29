// In-document search for the script editor (R-1029-02 audit C12).
// Pure helpers so the 24,000-character editor can jump between hits without
// touching the document itself; offsets always refer to the raw textarea
// value so setSelectionRange can use them directly.
export type ScriptFindMatch = { start: number; end: number; line: number };

export function scriptFindMatches(document: string, query: string, limit = 500): ScriptFindMatch[] {
  if (!query) return [];
  const needle = query.toLocaleLowerCase();
  const haystack = document.toLocaleLowerCase();
  // Line numbers are counted on raw "\n" splits; parseDocument normalizes
  // CRLF the same way, so read-mode block lines stay aligned.
  const lineStarts: number[] = [0];
  for (let index = 0; index < document.length; index++) if (document.charCodeAt(index) === 10) lineStarts.push(index + 1);
  const matches: ScriptFindMatch[] = [];
  let from = 0;
  while (matches.length < limit) {
    const at = haystack.indexOf(needle, from);
    if (at < 0) break;
    let line = lineStarts.length - 1;
    while (line > 0 && lineStarts[line] > at) line--;
    matches.push({ start: at, end: at + query.length, line });
    from = at + Math.max(1, needle.length);
  }
  return matches;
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
