/** Studio shell mode: Agent (creation) vs Bot (personal assistant). P0-A. */

export type StudioShellMode = 'agent' | 'bot';

export const STUDIO_SHELL_MODE_KEY = 'orafo:studio-shell-mode:v1';

export type BotRoute =
  | { kind: 'list'; hash: '#bot' }
  | { kind: 'not-open'; hash: string };

const MODES: readonly StudioShellMode[] = ['agent', 'bot'];

export function parseStudioShellMode(value: unknown): StudioShellMode | null {
  return value === 'agent' || value === 'bot' ? value : null;
}

export function readStudioShellMode(storage: Pick<Storage, 'getItem'> | null | undefined = globalThis.localStorage): StudioShellMode {
  try {
    const raw = storage?.getItem(STUDIO_SHELL_MODE_KEY);
    return parseStudioShellMode(raw) ?? 'agent';
  } catch {
    return 'agent';
  }
}

export function writeStudioShellMode(
  mode: StudioShellMode,
  storage: Pick<Storage, 'setItem'> | null | undefined = globalThis.localStorage,
): boolean {
  const next = parseStudioShellMode(mode) ?? 'agent';
  try {
    if (!storage) return false;
    storage.setItem(STUDIO_SHELL_MODE_KEY, next);
    return true;
  } catch {
    return false;
  }
}

/** Strip leading # and split path + query from a location.hash-like string. */
export function splitHashRoute(hash: string): { path: string; query: string } {
  const raw = hash.replace(/^#/, '');
  const q = raw.indexOf('?');
  if (q < 0) return { path: raw, query: '' };
  return { path: raw.slice(0, q), query: raw.slice(q + 1) };
}

export function shellModeFromHash(hash: string): StudioShellMode | null {
  const { path, query } = splitHashRoute(hash);
  if (path !== 'home' && path !== '') return null;
  if (!query) return null;
  try {
    const mode = new URLSearchParams(query).get('mode');
    return parseStudioShellMode(mode);
  } catch {
    return null;
  }
}

export function homeHashForMode(mode: StudioShellMode): string {
  return mode === 'bot' ? '#home?mode=bot' : '#home';
}

/** Bot-mode routes. #bot is the P0-A shell; deeper bot routes are honest not-open. */
export function resolveBotRoute(hash: string): BotRoute | null {
  const { path } = splitHashRoute(hash);
  if (path === 'bot') return { kind: 'list', hash: '#bot' };
  if (path === 'bot-admin' || path.startsWith('bot-admin/')) {
    return { kind: 'not-open', hash: '#' + path.split('?')[0] };
  }
  if (path.startsWith('bot/')) {
    return { kind: 'not-open', hash: '#' + path.split('?')[0] };
  }
  return null;
}

export function isStudioShellMode(value: string): value is StudioShellMode {
  return (MODES as readonly string[]).includes(value);
}
