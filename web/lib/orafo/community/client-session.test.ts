import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { createCommunityClient } from './client';
import { activateSessionScope, clearSessionScope, suspendSessionScope } from '../session-scope';
import type { Session } from '../types';

const session = (actor: string, workspace = 'community-workspace'): Session => ({
 user: { id: actor, name: actor, role: 'owner' }, workspace: { id: workspace, name: workspace, role: 'owner' }, role: 'owner', csrfToken: `csrf-${actor}`,
});
beforeEach(() => clearSessionScope());
afterEach(() => { vi.unstubAllGlobals(); clearSessionScope(); });

describe('community transport account binding', () => {
 it('rejects an old private read after the active account changed', async () => {
  const a = session('actor-A'), b = session('actor-B'); activateSessionScope(a);
  let finish!: (response: Response) => void;
  const fetcher = vi.fn((_input: RequestInfo | URL, _init?: RequestInit) => new Promise<Response>(resolve => { finish = resolve; })); vi.stubGlobal('fetch', fetcher);
  const client = createCommunityClient(a), pending = client.myProfile();
  activateSessionScope(b);
  finish(new Response(JSON.stringify({ id: b.user.id, bio: 'B private profile response must not enter A' }), { headers: { 'content-type': 'application/json' } }));
  await expect(pending).rejects.toMatchObject({ code: 'auth_scope_changed' });
  const init = fetcher.mock.calls[0][1] as RequestInit;
  expect(init.headers).toMatchObject({ 'X-ORAFO-Workspace-ID': a.workspace.id, 'X-ORAFO-Actor-ID': a.user.id });
 });
 it('does not send any request through a retained client after account or workspace changes', async () => {
  const a = session('actor-A'); activateSessionScope(a); const client = createCommunityClient(a);
  const fetcher = vi.fn(async () => new Response('{}', { headers: { 'content-type': 'application/json' } })); vi.stubGlobal('fetch', fetcher);
  activateSessionScope(session('actor-A', 'another-workspace'));
  await expect(client.myProfile()).rejects.toMatchObject({ code: 'auth_scope_changed' });
  await expect(client.request('PUT', '/me/profile', { displayName: 'old intent' })).rejects.toMatchObject({ code: 'auth_scope_changed' });
  expect(fetcher).not.toHaveBeenCalled();
 });
 it('does not accept a suspended account read and never sends a new write from it', async () => {
  const a = session('actor-A'); activateSessionScope(a); const client = createCommunityClient(a);
  const fetcher = vi.fn(async () => new Response('{}', { headers: { 'content-type': 'application/json' } })); vi.stubGlobal('fetch', fetcher);
  suspendSessionScope(true);
  await expect(client.myProfile()).rejects.toMatchObject({ code: 'auth_scope_changed' });
  await expect(client.request('POST', '/posts', { title: 'old draft' })).rejects.toMatchObject({ code: 'auth_scope_changed' });
  expect(fetcher).not.toHaveBeenCalled();
 });
 it('keeps public anonymous reading available without granting private account reads', async () => {
  const fetcher = vi.fn(async () => new Response(JSON.stringify({ items: [] }), { headers: { 'content-type': 'application/json' } })); vi.stubGlobal('fetch', fetcher);
  const client = createCommunityClient(null);
  await expect(client.feed()).resolves.toEqual({ items: [] });
  await expect(client.myProfile()).rejects.toMatchObject({ status: 401 });
  await expect(client.request('POST', '/events', { events: [] })).rejects.toMatchObject({ status: 401 });
  expect(fetcher).toHaveBeenCalledTimes(1);
 });
});
