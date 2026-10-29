import { describe, expect, it, vi } from 'vitest';
import type { SessionScope } from './session-scope';
import { readRunTraceFocus, runTraceFocusIsCurrent, runTraceSessionIsCurrent, type RunTraceFocusContext } from './run-trace-context';
describe('late original-usage reads and immediate session events', () => {
  const identity = { workspaceId: 'workspace', actorId: 'author' };
  it('does not navigate after session generation changes before a UI render', async () => {
    let session: SessionScope = { identity: 'workspace:author', generation: 7, phase: 'active' };
    let finish!: () => void;
    const reply = new Promise<void>(resolve => { finish = resolve; }), navigate = vi.fn();
    const continuation = (async () => { await reply; if (runTraceSessionIsCurrent(identity, 7, session)) navigate(); })();
    session = { ...session, generation: 8 }; finish(); await continuation;
    expect(navigate).not.toHaveBeenCalled();
  });
  it('rejects replacement accounts while a rendered frame has the original identity', () => {
    expect(runTraceSessionIsCurrent(identity, 7, { identity: 'workspace:another-author', generation: 7, phase: 'active' })).toBe(false);
    expect(runTraceSessionIsCurrent(identity, 7, { identity: 'another-workspace:author', generation: 7, phase: 'active' })).toBe(false);
  });
  it('only allows the verified original active session', () => {
    for (const phase of ['unknown', 'suspended', 'anonymous'] as const) expect(runTraceSessionIsCurrent(identity, 7, { identity: 'workspace:author', generation: 7, phase })).toBe(false);
    expect(runTraceSessionIsCurrent(identity, 7, { identity: 'workspace:author', generation: 7, phase: 'active' })).toBe(true);
  });
});

describe('deferred trace focus after closing its dialog', () => {
  function setup() {
    const original: RunTraceFocusContext = { identity: { workspaceId: 'workspace', actorId: 'author' }, contextKey: 'workspace:author:project-a:branch-a:7', sessionGeneration: 7, route: '#project-a' };
    const live = { contextKey: original.contextKey, route: original.route, session: { identity: 'workspace:author', generation: 7, phase: 'active' } as SessionScope, alive: true, suspended: false };
    const lifetime = new AbortController();
    const current = () => runTraceFocusIsCurrent(original, { ...live, enabled: live.alive && !live.suspended && !lifetime.signal.aborted });
    let finish!: (value: { entityId: string }) => void;
    const reply = new Promise<{ entityId: string }>(resolve => { finish = resolve; });
    const read = vi.fn(() => reply), focus = vi.fn();
    return { original, live, lifetime, current, finish, read, focus };
  }

  it('keeps the captured identity valid after the dialog clears, and applies only the returned node', async () => {
    const context = setup();
    let dialog: RunTraceFocusContext | null = context.original;
    const focusing = readRunTraceFocus(context.read, context.current, context.focus);
    dialog = null;
    context.finish({ entityId: 'original-auxiliary' });
    await expect(focusing).resolves.toBe(true);
    expect(dialog).toBeNull();
    expect(context.read).toHaveBeenCalledTimes(1);
    expect(context.focus).toHaveBeenCalledExactlyOnceWith({ entityId: 'original-auxiliary' });
  });

  it.each(['unmounted', 'lifetime-aborted', 'help-suspended', 'session-generation', 'account', 'project', 'branch', 'route'] as const)('does not apply a late snapshot after %s', async condition => {
    const context = setup(), focusing = readRunTraceFocus(context.read, context.current, context.focus);
    if (condition === 'unmounted') context.live.alive = false;
    if (condition === 'lifetime-aborted') context.lifetime.abort();
    if (condition === 'help-suspended') context.live.suspended = true;
    if (condition === 'session-generation') context.live.session = { ...context.live.session, generation: 8 };
    if (condition === 'account') context.live.session = { ...context.live.session, identity: 'workspace:another-author' };
    if (condition === 'project') context.live.contextKey = 'workspace:author:project-b:branch-a:7';
    if (condition === 'branch') context.live.contextKey = 'workspace:author:project-a:branch-b:7';
    if (condition === 'route') context.live.route = '#help';
    context.finish({ entityId: 'original-auxiliary' });
    await expect(focusing).resolves.toBe(false);
    expect(context.read).toHaveBeenCalledTimes(1);
    expect(context.focus).not.toHaveBeenCalled();
  });

  it('does not begin a read when the captured workspace is already inactive', async () => {
    const context = setup(); context.lifetime.abort();
    await expect(readRunTraceFocus(context.read, context.current, context.focus)).resolves.toBe(false);
    expect(context.read).not.toHaveBeenCalled(); expect(context.focus).not.toHaveBeenCalled();
  });

  it('does not let an older auxiliary read replace a newer focus in the same workspace', async () => {
    const context = setup();
    let epoch = 1;
    const firstEpoch = epoch;
    const first = readRunTraceFocus(context.read, () => epoch === firstEpoch && context.current(), context.focus);
    epoch++;
    const latestEpoch = epoch;
    await expect(readRunTraceFocus(async () => ({ entityId: 'latest-node' }), () => epoch === latestEpoch && context.current(), context.focus)).resolves.toBe(true);
    context.finish({ entityId: 'original-auxiliary' });
    await expect(first).resolves.toBe(false);
    expect(context.focus).toHaveBeenCalledExactlyOnceWith({ entityId: 'latest-node' });
  });
});
