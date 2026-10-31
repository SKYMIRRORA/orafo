/** Studio shell mode: Agent (creation) vs Bot (personal assistant). P0-A + P1-D + P1-D5. */

export type StudioShellMode = 'agent' | 'bot';

export const STUDIO_SHELL_MODE_KEY = 'orafo:studio-shell-mode:v1';

export type BotRoute =
  | { kind: 'list'; hash: '#bot' }
  | { kind: 'admin'; hash: '#bot-admin' }
  | { kind: 'admin-new'; hash: '#bot-admin/bots/new' }
  | { kind: 'admin-supervise'; hash: '#bot-admin/supervise' }
  | { kind: 'admin-supervise-detail'; hash: string; superviseId: string }
  | { kind: 'local-assistant'; hash: '#bot/local-assistant' }
  | { kind: 'detail'; hash: string; botId: string }
  | { kind: 'not-open'; hash: string };

/** Server-minted bot UUID for #bot/:id preview (not local-assistant sentinel). */
const BOT_ID_RE = /^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$/i;

export function isBotRouteId(value: string): boolean {
  return BOT_ID_RE.test(value);
}

/** empty/missing ≠ fail: local prefs have no 401; fail = storage threw. */
export type StudioShellModeReadStatus = 'ok' | 'missing' | 'fail';

export type StudioShellModeRead = {
  mode: StudioShellMode;
  status: StudioShellModeReadStatus;
};

/** Write-path honesty; callers must not pretend prefs survived when false. */
export type StudioShellModePersistKind = 'write-fail' | 'read-fail';

const MODES: readonly StudioShellMode[] = ['agent', 'bot'];

export function parseStudioShellMode(value: unknown): StudioShellMode | null {
  return value === 'agent' || value === 'bot' ? value : null;
}

/** Distinguish ok / missing(empty|invalid) / fail. Fail must not look like unset. */
export function inspectStudioShellMode(
  storage: Pick<Storage, 'getItem'> | null | undefined = globalThis.localStorage,
): StudioShellModeRead {
  try {
    if (!storage) return { mode: 'agent', status: 'fail' };
    const raw = storage.getItem(STUDIO_SHELL_MODE_KEY);
    if (raw == null || raw === '') return { mode: 'agent', status: 'missing' };
    const parsed = parseStudioShellMode(raw);
    if (!parsed) return { mode: 'agent', status: 'missing' };
    return { mode: parsed, status: 'ok' };
  } catch {
    return { mode: 'agent', status: 'fail' };
  }
}

export function readStudioShellMode(
  storage: Pick<Storage, 'getItem'> | null | undefined = globalThis.localStorage,
): StudioShellMode {
  return inspectStudioShellMode(storage).mode;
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

export function studioShellModePersistCopy(kind: StudioShellModePersistKind): string {
  if (kind === 'read-fail') {
    return '模式偏好暂时读不出来，已按 Agent 显示。这不是未设置。';
  }
  return '模式偏好暂时存不进去，刷新后可能回到上次模式。这不是切换失败。';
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

/** Bot-mode routes. #bot list; #bot/:uuid detail preview; #bot/local-assistant = P1-D4 PA cross; #bot-admin / create; #bot-admin/supervise(/:id) = WO-01 P1-F supervise; else honest not-open. */
export function resolveBotRoute(hash: string): BotRoute | null {
  const { path } = splitHashRoute(hash);
  const clean = path.split('?')[0];
  if (clean === 'bot') return { kind: 'list', hash: '#bot' };
  if (clean === 'bot/local-assistant') return { kind: 'local-assistant', hash: '#bot/local-assistant' };
  if (clean === 'bot-admin') return { kind: 'admin', hash: '#bot-admin' };
  if (clean === 'bot-admin/bots/new') return { kind: 'admin-new', hash: '#bot-admin/bots/new' };
  if (clean === 'bot-admin/supervise') return { kind: 'admin-supervise', hash: '#bot-admin/supervise' };
  if (clean.startsWith('bot-admin/supervise/')) {
    const rest = clean.slice('bot-admin/supervise/'.length);
    if (rest && !rest.includes('/')) {
      return { kind: 'admin-supervise-detail', hash: '#' + clean, superviseId: rest };
    }
    return { kind: 'not-open', hash: '#' + clean };
  }
  if (clean.startsWith('bot-admin/')) {
    return { kind: 'not-open', hash: '#' + clean };
  }
  if (clean.startsWith('bot/')) {
    const rest = clean.slice('bot/'.length);
    if (rest && !rest.includes('/') && isBotRouteId(rest)) {
      return { kind: 'detail', hash: '#' + clean, botId: rest };
    }
    return { kind: 'not-open', hash: '#' + clean };
  }
  return null;
}

export function isStudioShellMode(value: string): value is StudioShellMode {
  return (MODES as readonly string[]).includes(value);
}


/** A18 WO-07/WO-08 align: home dual-mode surface — tab label, selected mode, visible content kind, hash destination. */
export type HomeDualModeContent = 'agent-studio' | 'bot-entry';

export type HomeDualModeSurface = {
  label: 'Agent' | 'Bot';
  selected: StudioShellMode;
  content: HomeDualModeContent;
  destination: string;
};

/**
 * Resolve the one consistent surface for Agent|Bot on home.
 * PA WO-07 contract (feat-a WO-08 reuse): agent → #home + agent-studio; bot → #home?mode=bot + bot-entry.
 */
export function resolveHomeDualModeSurface(mode: StudioShellMode): HomeDualModeSurface {
  const selected = parseStudioShellMode(mode) ?? 'agent';
  if (selected === 'bot') {
    return {
      label: 'Bot',
      selected: 'bot',
      content: 'bot-entry',
      destination: homeHashForMode('bot'),
    };
  }
  return {
    label: 'Agent',
    selected: 'agent',
    content: 'agent-studio',
    destination: homeHashForMode('agent'),
  };
}

/** True iff label/selected/content/destination agree with PA WO-07 contract for the mode. */
export function homeDualModeIsConsistent(surface: HomeDualModeSurface): boolean {
  const expected = resolveHomeDualModeSurface(surface.selected);
  return (
    surface.label === expected.label &&
    surface.selected === expected.selected &&
    surface.content === expected.content &&
    surface.destination === expected.destination
  );
}
