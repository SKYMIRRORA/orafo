import { createElement, isValidElement, type ReactElement, type ReactNode } from 'react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import Home from '@/app/page';
import BillingCenter from '@/components/billing-center';
import { StudioTopbar } from '@/components/studio-topbar';
import { WorkspaceSessionBoundary } from '@/components/workspace-session-boundary';
import {AppearanceController} from '@/components/appearance-controller';
import type { PersonalCenterActions } from '@/components/personal-center';
import type { ProjectStore } from './store';
import { activateSessionScope } from './session-scope';
import type { Session } from './types';

const page = vi.hoisted(() => ({ states: [] as unknown[], refs: [] as { current: unknown }[], stateIndex: 0, refIndex: 0, store: null as unknown, signOut: vi.fn(async () => undefined), error: vi.fn() }));

// Exercise the real page element handlers with deterministic hook state. The
// effect-free harness starts with a loaded store and does not claim browser QA.
vi.mock('react', async importOriginal => ({
 ...await importOriginal<typeof import('react')>(),
 useState: (initial: unknown) => {
  const index = page.stateIndex++;
  if (!Object.hasOwn(page.states, index)) page.states[index] = typeof initial === 'function' ? initial() : initial;
  return [page.states[index], (next: unknown) => { page.states[index] = typeof next === 'function' ? next(page.states[index]) : next; }];
 },
 useRef: (initial: unknown) => { const index = page.refIndex++; return page.refs[index] ??= { current: initial }; },
 useEffect: () => undefined,
 useLayoutEffect: () => undefined,
 useMemo: (factory: () => unknown) => factory(),
 useSyncExternalStore: (_subscribe: unknown, getSnapshot: () => unknown) => getSnapshot(),
 useCallback: (callback: unknown) => callback,
}));
vi.mock('@/components/auth-gate', () => ({ useSession: () => ({ session: { role: 'owner', developer: false, workspace: { id: 'workspace', name: '工作室' }, user: { id: 'user', name: '创作者' }, csrfToken: 'retained' }, signOut: page.signOut }) }));
// The page handler harness starts after a verified bootstrap. Network bootstrap
// and subscription lifecycles are covered by cache/session tests and browser QA.
vi.mock('@/lib/orafo/cache', () => ({
 useCacheScope: () => null,
 cacheScopeKey: () => '',
 CacheScopeProvider: ({children}: {children: ReactNode}) => children,
 useCacheBootstrap: ({workspaceId,userId}: {workspaceId:string;userId:string}) => ({scope:{schemaVersion:1,authorityId:'11111111-1111-4111-8111-111111111111',dataEpoch:'1',workspaceId,actorId:userId,accessEpoch:'1',serverTime:'2026-10-24T00:00:00Z'},loading:false,error:null,refresh:vi.fn(async()=>undefined)}),
}));
vi.mock('@/components/assistant/xiaopai', () => ({ XiaopaiProvider: () => null, XiaopaiPersonalSettings: () => null, useXiaopaiHost: () => ({ trigger: null }) }));
vi.mock('@/components/platform-messages', () => ({ default: () => null, useMessageUnread: () => 0 }));
vi.mock('@/components/billing-center', () => ({ default: () => null }));
vi.mock('sonner', () => ({ toast: { error: page.error, success: vi.fn() }, Toaster: () => null }));

function renderPage(): ReactNode {
 page.stateIndex = 0; page.refIndex = 0;
 const bootstrap = Home() as ReactElement<{ children: ReactElement<{children: ReactNode}> }>;
 const children=bootstrap.props.children.props.children;
 // Appearance is now a sibling effect, not the workspace whose exit handlers
 // this effect-free harness exercises. Keep using the real workspace handlers.
 const content=(Array.isArray(children)?children:[children]).find(element=>isValidElement(element)&&element.type!==AppearanceController) as ReactElement;
 const tree = (content.type as () => ReactNode)();
 expect(page.refs[0].current).not.toBe(page.store);
 expect(page.refs[1]).toBeDefined(); page.refs[1].current = page.store;
 return tree;
}
function find(node: ReactNode, matches: (element: ReactElement<Record<string, unknown>>) => boolean): ReactElement<Record<string, unknown>> | undefined {
 if (Array.isArray(node)) return node.map(child => find(child, matches)).find(Boolean);
 if (!isValidElement<Record<string, unknown>>(node)) return;
 if (matches(node)) return node;
 // Execute the actual authority boundary, as React does, after the harness has
 // established its verified session. A render callback is deliberately lazy.
 if (node.type === WorkspaceSessionBoundary) return find(WorkspaceSessionBoundary(node.props as Parameters<typeof WorkspaceSessionBoundary>[0]), matches);
 if (node.type === StudioTopbar) {
  const props = node.props as Parameters<typeof StudioTopbar>[0];
  const billing = find(createElement(BillingCenter, { profile: props.billingProfile, owner: props.owner, navigationRequest: props.billingNavigationRequest }), matches);
  if (billing) return billing;
 }
 return find(node.props.children as ReactNode, matches);
}
function text(node: ReactNode): string { return Array.isArray(node) ? node.map(text).join('') : isValidElement<{ children?: ReactNode }>(node) ? text(node.props.children) : typeof node === 'string' ? node : ''; }
function actions() {
 const tree = renderPage(), billing = find(tree, element => element.type === BillingCenter)!;
 const profile = billing.props.profile as PersonalCenterActions;
 profile.onSettings();
 const accountTree = renderPage(), modalExit = find(accountTree, element => element.type === 'button' && text(element.props.children as ReactNode) === '退出登录')!;
 return { profileExit: profile.onSignOut, modalExit: modalExit.props.onClick as () => void };
}
beforeEach(() => {
 activateSessionScope({ workspace: { id: 'workspace' }, user: { id: 'user' }, csrfToken: 'retained' } as Session);
 page.states = []; page.refs = []; page.signOut.mockClear(); page.error.mockClear();
});

describe('actual page sign-out entry wiring', () => {
 it.each(['profile', 'settings'] as const)('keeps the account open when saving fails through the %s exit', async entry => {
  const store = { pendingProjectIds: () => ['dirty-project'], save: vi.fn().mockRejectedValue(new Error('保存被拒绝')), flushAll: vi.fn() };
  page.store = store as unknown as ProjectStore;
  const handlers = actions();
  if (entry === 'profile') await expect(handlers.profileExit()).rejects.toThrow('保存被拒绝');
  else { handlers.modalExit(); await vi.waitFor(() => expect(page.error).toHaveBeenCalledOnce()); }
  expect(store.save).toHaveBeenCalledExactlyOnceWith('dirty-project'); expect(store.flushAll).not.toHaveBeenCalled(); expect(page.signOut).not.toHaveBeenCalled();
 });
 it('shares one synchronous saving lock between the profile and settings exits', async () => {
  let reject!: (error: Error) => void;
  const store = { pendingProjectIds: () => ['dirty-project'], save: vi.fn(() => new Promise<never>((_resolve, failure) => { reject = failure; })), flushAll: vi.fn() };
  page.store = store as unknown as ProjectStore;
  const handlers = actions(), leaving = handlers.profileExit().catch(error => error);
  handlers.modalExit(); expect(store.save).toHaveBeenCalledTimes(1); reject(new Error('保存失败'));
  expect((await leaving).message).toBe('保存失败'); expect(page.signOut).not.toHaveBeenCalled(); expect(store.flushAll).not.toHaveBeenCalled();
 });
});
