/** Help-center reading shortcuts: visible chord labels that mirror existing bindings. */

export function isApplePlatform(platform: string): boolean {
  return /Mac|iPhone|iPad|iPod/.test(platform);
}

/**
 * kbd label for help search open (ctrlKey || metaKey)+K.
 * Matches the document listener in help-center; does not invent a new chord.
 * Returns null when the support pane owns the help shell (binding intentionally off).
 */
export function helpSearchOpenHint(platform: string, supportActive = false): string | null {
  if (supportActive) return null;
  return isApplePlatform(platform) ? "⌘ K" : "Ctrl K";
}
