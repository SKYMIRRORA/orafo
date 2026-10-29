/** Same Unicode whitespace and 200-code-point bound as the history API. */
export class HistorySearchError extends Error {}
export function normalizeHistorySearch(value: string): string {
  if (value.includes('\0') || /[\uD800-\uDBFF](?![\uDC00-\uDFFF])|(?<![\uD800-\uDBFF])[\uDC00-\uDFFF]/u.test(value)) throw new HistorySearchError('搜索文字须为有效 Unicode，不能含 NUL。');
  const query = value.replace(/^\p{White_Space}+|\p{White_Space}+$/gu, '');
  if ([...query].length > 200) throw new HistorySearchError('搜索文字最多 200 字。');
  return query;
}
export function historySearchURL(path: string, query: string): string { return query ? `${path}${path.includes('?') ? '&' : '?'}q=${encodeURIComponent(query)}` : path; }
export function verifyHistorySearchEcho(body: Record<string, unknown>, query: string) {
  // Missing q is compatible only with an ordinary, unfiltered old endpoint.
  if (body.q !== query && !(query === '' && body.q === undefined)) throw new HistorySearchError('服务器返回的搜索范围无法核对，请重新读取；已保留当前对话。');
}
