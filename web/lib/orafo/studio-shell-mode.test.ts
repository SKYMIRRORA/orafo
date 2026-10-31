import { afterEach, describe, expect, it, vi } from 'vitest';
import {
  homeDualModeIsConsistent,
  homeHashForMode,
  inspectStudioShellMode,
  parseStudioShellMode,
  readStudioShellMode,
  isBotRouteId,
  resolveBotRoute,
  resolveHomeDualModeSurface,
  shellModeFromHash,
  splitHashRoute,
  STUDIO_SHELL_MODE_KEY,
  studioShellModePersistCopy,
  writeStudioShellMode,
} from './studio-shell-mode';

function memoryStorage() {
  const values = new Map<string, string>();
  return {
    getItem: vi.fn((key: string) => values.get(key) ?? null),
    setItem: vi.fn((key: string, value: string) => { values.set(key, value); }),
    values,
  };
}

describe('studio-shell-mode prefs', () => {
  afterEach(() => { vi.unstubAllGlobals(); vi.clearAllMocks(); });

  it('parses only agent|bot', () => {
    expect(parseStudioShellMode('agent')).toBe('agent');
    expect(parseStudioShellMode('bot')).toBe('bot');
    expect(parseStudioShellMode('Agent')).toBeNull();
    expect(parseStudioShellMode('')).toBeNull();
    expect(parseStudioShellMode(null)).toBeNull();
  });

  it('reads and writes localStorage prefs; defaults to agent', () => {
    const storage = memoryStorage();
    expect(readStudioShellMode(storage)).toBe('agent');
    expect(writeStudioShellMode('bot', storage)).toBe(true);
    expect(storage.setItem).toHaveBeenCalledWith(STUDIO_SHELL_MODE_KEY, 'bot');
    expect(readStudioShellMode(storage)).toBe('bot');
    expect(writeStudioShellMode('agent', storage)).toBe(true);
    expect(readStudioShellMode(storage)).toBe('agent');
  });

  it('survives missing or throwing storage', () => {
    expect(readStudioShellMode(null)).toBe('agent');
    expect(writeStudioShellMode('bot', null)).toBe(false);
    const broken = {
      getItem: () => { throw new Error('blocked'); },
      setItem: () => { throw new Error('quota'); },
    };
    expect(readStudioShellMode(broken)).toBe('agent');
    expect(writeStudioShellMode('bot', broken)).toBe(false);
  });

  it('inspect distinguishes missing vs fail vs ok (empty≠fail; no 401 on local prefs)', () => {
    const storage = memoryStorage();
    expect(inspectStudioShellMode(storage)).toEqual({ mode: 'agent', status: 'missing' });
    expect(inspectStudioShellMode(null)).toEqual({ mode: 'agent', status: 'fail' });
    writeStudioShellMode('bot', storage);
    expect(inspectStudioShellMode(storage)).toEqual({ mode: 'bot', status: 'ok' });
    storage.values.set(STUDIO_SHELL_MODE_KEY, 'nope');
    expect(inspectStudioShellMode(storage)).toEqual({ mode: 'agent', status: 'missing' });
    const broken = { getItem: () => { throw new Error('blocked'); } };
    expect(inspectStudioShellMode(broken)).toEqual({ mode: 'agent', status: 'fail' });
  });

  it('persist copy separates read-fail from write-fail', () => {
    expect(studioShellModePersistCopy('read-fail')).toContain('读不出来');
    expect(studioShellModePersistCopy('read-fail')).toContain('不是未设置');
    expect(studioShellModePersistCopy('write-fail')).toContain('存不进去');
    expect(studioShellModePersistCopy('write-fail')).toContain('不是切换失败');
  });

  it('reads mode from #home?mode= query', () => {
    expect(shellModeFromHash('#home?mode=bot')).toBe('bot');
    expect(shellModeFromHash('#home?mode=agent')).toBe('agent');
    expect(shellModeFromHash('#home')).toBeNull();
    expect(shellModeFromHash('#projects?mode=bot')).toBeNull();
    expect(shellModeFromHash('#home?mode=other')).toBeNull();
    expect(homeHashForMode('bot')).toBe('#home?mode=bot');
    expect(homeHashForMode('agent')).toBe('#home');
  });

  it('splits hash path and query', () => {
    expect(splitHashRoute('#home?mode=bot')).toEqual({ path: 'home', query: 'mode=bot' });
    expect(splitHashRoute('bot/abc')).toEqual({ path: 'bot/abc', query: '' });
  });

  it('resolves #bot list vs not-open deep links', () => {
    expect(resolveBotRoute('#bot')).toEqual({ kind: 'list', hash: '#bot' });
    expect(resolveBotRoute('#bot?x=1')).toEqual({ kind: 'list', hash: '#bot' });
    expect(resolveBotRoute('#bot/uuid')).toEqual({ kind: 'not-open', hash: '#bot/uuid' });
    expect(resolveBotRoute('#bot/11111111-1111-4111-8111-111111111111')).toEqual({
      kind: 'detail',
      hash: '#bot/11111111-1111-4111-8111-111111111111',
      botId: '11111111-1111-4111-8111-111111111111',
    });
    expect(resolveBotRoute('#bot/11111111-1111-4111-8111-111111111111/goal/g1')).toEqual({
      kind: 'not-open',
      hash: '#bot/11111111-1111-4111-8111-111111111111/goal/g1',
    });
    expect(resolveBotRoute('#bot/uuid/goal/g1')).toEqual({ kind: 'not-open', hash: '#bot/uuid/goal/g1' });
    expect(resolveBotRoute('#home')).toBeNull();
    expect(resolveBotRoute('#projects')).toBeNull();
  });

  it('isBotRouteId accepts server UUID shape only', () => {
    expect(isBotRouteId('11111111-1111-4111-8111-111111111111')).toBe(true);
    expect(isBotRouteId('uuid')).toBe(false);
    expect(isBotRouteId('local-assistant')).toBe(false);
  });

  it('resolves P1-D4 #bot/local-assistant PA cross route', () => {
    expect(resolveBotRoute('#bot/local-assistant')).toEqual({
      kind: 'local-assistant',
      hash: '#bot/local-assistant',
    });
    expect(resolveBotRoute('#bot/local-assistant?x=1')).toEqual({
      kind: 'local-assistant',
      hash: '#bot/local-assistant',
    });
    expect(resolveBotRoute('#bot/local-assistant/extra')).toEqual({
      kind: 'not-open',
      hash: '#bot/local-assistant/extra',
    });
  });

  it('resolves WO-01 / P1-F #bot-admin/supervise list + detail routes', () => {
    expect(resolveBotRoute('#bot-admin/supervise')).toEqual({
      kind: 'admin-supervise',
      hash: '#bot-admin/supervise',
    });
    expect(resolveBotRoute('#bot-admin/supervise?tab=1')).toEqual({
      kind: 'admin-supervise',
      hash: '#bot-admin/supervise',
    });
    expect(resolveBotRoute('#bot-admin/supervise/obj-1')).toEqual({
      kind: 'admin-supervise-detail',
      hash: '#bot-admin/supervise/obj-1',
      superviseId: 'obj-1',
    });
    expect(resolveBotRoute('#bot-admin/supervise/aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa/extra')).toEqual({
      kind: 'not-open',
      hash: '#bot-admin/supervise/aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa/extra',
    });
    // supervise id is NOT bot registry id by default; route still parses, id remains superviseId
    expect(resolveBotRoute('#bot-admin/supervise/11111111-1111-4111-8111-111111111111')).toEqual({
      kind: 'admin-supervise-detail',
      hash: '#bot-admin/supervise/11111111-1111-4111-8111-111111111111',
      superviseId: '11111111-1111-4111-8111-111111111111',
    });
  });

  it('resolves P1-D #bot-admin shell and create form routes', () => {
    expect(resolveBotRoute('#bot-admin')).toEqual({ kind: 'admin', hash: '#bot-admin' });
    expect(resolveBotRoute('#bot-admin?tab=1')).toEqual({ kind: 'admin', hash: '#bot-admin' });
    expect(resolveBotRoute('#bot-admin/bots/new')).toEqual({ kind: 'admin-new', hash: '#bot-admin/bots/new' });
    expect(resolveBotRoute('#bot-admin/bots/new?draft=1')).toEqual({ kind: 'admin-new', hash: '#bot-admin/bots/new' });
    expect(resolveBotRoute('#bot-admin/other')).toEqual({ kind: 'not-open', hash: '#bot-admin/other' });
    expect(resolveBotRoute('#bot-admin/bots')).toEqual({ kind: 'not-open', hash: '#bot-admin/bots' });
  });
});

describe('A18 WO-07/WO-08 home dual-mode consistency (PA contract)', () => {
  it('agent surface: Agent label + agent-studio content + #home', () => {
    const surface = resolveHomeDualModeSurface('agent');
    expect(surface).toEqual({
      label: 'Agent',
      selected: 'agent',
      content: 'agent-studio',
      destination: '#home',
    });
    expect(homeDualModeIsConsistent(surface)).toBe(true);
  });

  it('bot surface: Bot label + bot-entry content + #home?mode=bot', () => {
    const surface = resolveHomeDualModeSurface('bot');
    expect(surface).toEqual({
      label: 'Bot',
      selected: 'bot',
      content: 'bot-entry',
      destination: '#home?mode=bot',
    });
    expect(homeDualModeIsConsistent(surface)).toBe(true);
  });

  it('rejects mismatched tab/content/destination combinations', () => {
    expect(homeDualModeIsConsistent({
      label: 'Agent',
      selected: 'bot',
      content: 'bot-entry',
      destination: '#home?mode=bot',
    })).toBe(false);
    expect(homeDualModeIsConsistent({
      label: 'Bot',
      selected: 'bot',
      content: 'agent-studio',
      destination: '#home?mode=bot',
    })).toBe(false);
    expect(homeDualModeIsConsistent({
      label: 'Bot',
      selected: 'bot',
      content: 'bot-entry',
      destination: '#home',
    })).toBe(false);
    expect(homeDualModeIsConsistent({
      label: 'Agent',
      selected: 'agent',
      content: 'agent-studio',
      destination: '#home?mode=bot',
    })).toBe(false);
  });

  it('homeHashForMode destinations match resolveHomeDualModeSurface', () => {
    expect(resolveHomeDualModeSurface('agent').destination).toBe(homeHashForMode('agent'));
    expect(resolveHomeDualModeSurface('bot').destination).toBe(homeHashForMode('bot'));
    expect(shellModeFromHash(resolveHomeDualModeSurface('bot').destination)).toBe('bot');
    expect(shellModeFromHash(resolveHomeDualModeSurface('agent').destination)).toBeNull();
  });

  it('deep #bot / #bot-admin routes stay bot-mode entry (not broken by home dual-mode)', () => {
    expect(resolveBotRoute('#bot')?.kind).toBe('list');
    expect(resolveBotRoute('#bot-admin')?.kind).toBe('admin');
    expect(resolveBotRoute('#bot-admin/bots/new')?.kind).toBe('admin-new');
    expect(resolveBotRoute('#bot-admin/supervise')?.kind).toBe('admin-supervise');
    // home dual-mode destination never aliases deep bot routes
    expect(resolveHomeDualModeSurface('bot').destination).toBe('#home?mode=bot');
    expect(resolveHomeDualModeSurface('agent').destination).toBe('#home');
  });
});
