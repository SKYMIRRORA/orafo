/** Pagination changes presentation only; it never expands a submitted selection. */
export function listPage<T>(items: readonly T[], page: number, size = 50) {
  const pages = Math.max(1, Math.ceil(items.length / size));
  const current = Math.max(1, Math.min(pages, Number.isFinite(page) ? Math.floor(page) : 1));
  return { items: items.slice((current - 1) * size, current * size), current, pages, total: items.length };
}
export function selectPage(selected: readonly string[], page: readonly string[], checked: boolean, maximum = 2000) {
  const wanted = new Set(page);
  return checked ? [...new Set([...selected, ...page])].slice(0, maximum) : selected.filter(id => !wanted.has(id));
}
export function searchWords(value: string, query: string) {
  const haystack = value.toLocaleLowerCase();
  return query.trim().toLocaleLowerCase().split(/\s+/).every(word => haystack.includes(word));
}
