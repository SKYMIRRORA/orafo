/** Validate the same public document URL in the app and the export command.
 * @param {unknown} value
 * @returns {string | null}
 */
export function resolveHelpUrl(value) {
  if (typeof value !== 'string' || !value || /[\u0000-\u0020\u007f]/.test(value)) return null;
  try {
    const url = new URL(value);
    if (url.protocol !== 'https:' || url.username || url.password) return null;
    const secret = /token|secret|password|authorization|api.?key|access.?key|credential|signature|^auth$|^key$|^session(?:[_-]?id)?$/i;
    if ([...url.searchParams.keys()].some(key => secret.test(key))) return null;
    return url.href;
  } catch { return null; }
}
