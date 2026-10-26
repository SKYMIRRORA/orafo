import { describe, expect, it, vi } from 'vitest';
import type { SessionScope } from './session-scope';
import { runTraceSessionIsCurrent } from './run-trace-context';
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
