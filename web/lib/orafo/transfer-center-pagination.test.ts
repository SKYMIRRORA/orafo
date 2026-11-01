import { isValidElement, type ReactElement, type ReactNode } from 'react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import TransferCenter, { UploadTransferRow } from '../../components/transfer-center';
import { OrafoApiError } from './http';
import type { TransferUpload, TransferUploads } from './transfers';

type Effect = { deps?: readonly unknown[]; cleanup?: () => void };
const page = vi.hoisted(() => ({
  states: [] as unknown[], refs: [] as { current: unknown }[], effects: [] as Effect[],
  stateIndex: 0, refIndex: 0, effectIndex: 0, dirty: false,
  pending: [] as (() => void)[], load: vi.fn(),
  session: { workspace: { id: 'workspace' }, user: { id: 'user' } },
}));

// Like project-page-exit.test.ts, exercise the real component handlers in Node.
// Run dependency-based effect setup/cleanup too, to verify stale read guards.
// This deterministic hook harness does not claim browser or React scheduler QA.
vi.mock('react', async importOriginal => ({
  ...await importOriginal<typeof import('react')>(),
  useState: (initial: unknown) => {
    const index = page.stateIndex++;
    if (!Object.hasOwn(page.states, index)) page.states[index] = typeof initial === 'function' ? initial() : initial;
    return [page.states[index], (next: unknown) => {
      const value = typeof next === 'function' ? next(page.states[index]) : next;
      if (!Object.is(page.states[index], value)) { page.states[index] = value; page.dirty = true; }
    }];
  },
  useRef: (initial: unknown) => page.refs[page.refIndex++] ??= { current: initial },
  useMemo: (factory: () => unknown) => factory(),
  useEffect: (setup: () => void | (() => void), deps?: readonly unknown[]) => {
    const index = page.effectIndex++, old = page.effects[index];
    if (!old || !deps || deps.some((value, i) => !Object.is(value, old.deps?.[i]))) {
      page.pending.push(() => {
        old?.cleanup?.();
        page.effects[index] = { deps, cleanup: setup() || undefined };
      });
    }
  },
}));
vi.mock('../../components/auth-gate', () => ({ useSession: () => ({ session: page.session }) }));
vi.mock('./transfers', async importOriginal => ({
  ...await importOriginal<typeof import('./transfers')>(),
  loadTransferHistory: (...args: unknown[]) => page.load(...args),
  readDownloadHandoffs: () => [],
}));

function render(): ReactElement {
  for (let attempt = 0; attempt < 12; attempt++) {
    page.stateIndex = page.refIndex = page.effectIndex = 0;
    page.dirty = false;
    const tree = TransferCenter({ onOpenProject: vi.fn(), onOpenAssets: vi.fn() });
    page.pending.splice(0).forEach(run => run());
    if (!page.dirty) return tree;
  }
  throw new Error('Hook harness did not settle');
}
async function settled() {
  for (let i = 0; i < 8; i++) await Promise.resolve();
  return render();
}
function elements(node: ReactNode): ReactElement<Record<string, unknown>>[] {
  if (Array.isArray(node)) return node.flatMap(elements);
  if (!isValidElement<Record<string, unknown>>(node)) return [];
  return [node, ...elements(node.props.children as ReactNode)];
}
function text(node: ReactNode): string {
  return Array.isArray(node) ? node.map(text).join('') : isValidElement<{ children?: ReactNode }>(node) ? text(node.props.children) : typeof node === 'string' ? node : '';
}
function button(tree: ReactNode, label: string) {
  const found = elements(tree).find(node => node.type === 'button' && text(node.props.children as ReactNode) === label);
  expect(found, label).toBeDefined();
  return found!;
}
function click(tree: ReactNode, label: string) { (button(tree, label).props.onClick as () => void)(); }
function alertText(tree: ReactNode) { return elements(tree).filter(node => node.props.role === 'alert').map(node => text(node.props.children as ReactNode)).join(''); }
function rowIds(tree: ReactNode) { return elements(tree).filter(node => node.type === UploadTransferRow).map(node => (node.props.item as TransferUpload).id); }
const row = (id: string) => ({ id, name: `${id}.png`, projectId: 'project', projectName: '原项目', branchId: 'branch', state: 'completed', size: 100, receivedBytes: 100 }) as TransferUpload;
const listing = (ids = ['recent'], nextCursor = 'older-cursor'): TransferUploads => ({ items: ids.map(row), projects: [{ id: 'project', name: '原项目', branchId: 'branch' }], failures: [], possiblyTruncated: !!nextCursor, nextCursor });
function deferred<T>() {
  let resolve!: (value: T) => void, reject!: (error: unknown) => void;
  const promise = new Promise<T>((yes, no) => { resolve = yes; reject = no; });
  return { promise, resolve, reject };
}
async function mount() { page.load.mockResolvedValueOnce(listing()); render(); return settled(); }

beforeEach(() => {
  page.states = []; page.refs = []; page.effects = []; page.pending = [];
  page.load.mockReset(); page.session = { workspace: { id: 'workspace' }, user: { id: 'user' } };
  vi.stubGlobal('window', { addEventListener: vi.fn(), removeEventListener: vi.fn() });
});
afterEach(() => { page.effects.forEach(effect => effect.cleanup?.()); vi.unstubAllGlobals(); });

describe('TransferCenter older upload reads', () => {
  it.each([[500, '上传记录暂时读不出来'], [401, '登录已失效'], [403, '当前账户无权读取']] as const)(
    'keeps loaded rows and the same retry cursor after HTTP %i', async (status, reason) => {
      let tree = await mount();
      page.load.mockRejectedValueOnce(new OrafoApiError(status, { code: 'read_failed', message: 'private server detail' }));
      click(tree, '加载更早上传'); tree = await settled();
      expect(rowIds(tree)).toEqual(['recent']);
      expect(alertText(tree)).toContain('更早的上传记录未读到');
      expect(alertText(tree)).toContain(reason);
      expect(alertText(tree)).toContain('当前列表不完整');
      expect(alertText(tree)).not.toContain('private server detail');
      expect(text(tree)).not.toContain('还没有读到上传记录');
      expect(button(tree, '加载更早上传').props.disabled).toBe(false);

      const retry = deferred<TransferUploads>();
      page.load.mockReturnValueOnce(retry.promise);
      click(tree, '加载更早上传'); tree = render();
      expect(alertText(tree)).toBe('');
      expect(button(tree, '正在读取…').props.disabled).toBe(true);
      retry.resolve(listing(['recent', 'older'], '')); tree = await settled();
      expect(rowIds(tree)).toEqual(['recent', 'older']);
      expect(alertText(tree)).toBe('');
      expect(page.load.mock.calls.slice(1)).toEqual([
        [{ scope: 'active', q: '', before: 'older-cursor', projectId: undefined }],
        [{ scope: 'active', q: '', before: 'older-cursor', projectId: undefined }],
      ]);
      expect(elements(tree).some(node => node.type === 'button' && text(node.props.children as ReactNode) === '加载更早上传')).toBe(false);
    },
  );

  it('clears a previous older-page failure when refreshing the first page', async () => {
    let tree = await mount();
    page.load.mockRejectedValueOnce(new Error('offline')); click(tree, '加载更早上传'); tree = await settled();
    expect(alertText(tree)).toContain('更早的上传记录未读到');
    page.load.mockResolvedValueOnce(listing(['refreshed'])); click(tree, '刷新记录'); render(); tree = await settled();
    expect(rowIds(tree)).toEqual(['refreshed']); expect(alertText(tree)).toBe('');
  });

  it.each(['success', 'failure'] as const)('ignores an older scope response (%s) while the new page is loading older rows', async outcome => {
    let tree = await mount();
    const old = deferred<TransferUploads>(), current = deferred<TransferUploads>();
    page.load.mockReturnValueOnce(old.promise); click(tree, '加载更早上传');
    page.load.mockResolvedValueOnce(listing(['archived'], 'archive-cursor'));
    const scope = elements(render()).find(node => node.props['aria-label'] === '上传工程范围')!;
    (scope.props.onChange as (event: unknown) => void)({ target: { value: 'archived' } });
    render(); tree = await settled();
    expect(button(tree, '加载更早上传').props.disabled).toBe(false);
    page.load.mockReturnValueOnce(current.promise); click(tree, '加载更早上传');
    if (outcome === 'success') old.resolve(listing(['wrong-scope'], ''));
    else old.reject(new OrafoApiError(403, { code: 'forbidden', message: 'old scope' }));
    tree = await settled();
    expect(rowIds(tree)).toEqual(['archived']); expect(alertText(tree)).toBe('');
    expect(button(tree, '正在读取…').props.disabled).toBe(true);
    current.resolve(listing(['older-archived'], '')); tree = await settled();
    expect(rowIds(tree)).toEqual(['archived', 'older-archived']);
  });

  it('clears the pagination failure on identity change and ignores a failure after unmount', async () => {
    let tree = await mount();
    page.load.mockRejectedValueOnce(new Error('offline')); click(tree, '加载更早上传'); tree = await settled();
    expect(alertText(tree)).toContain('更早的上传记录未读到');
    page.session = { workspace: { id: 'other-workspace' }, user: { id: 'other-user' } };
    page.load.mockResolvedValueOnce(listing(['other-account'])); render(); tree = await settled();
    expect(alertText(tree)).toBe(''); expect(rowIds(tree)).toEqual(['other-account']);
    const pending = deferred<TransferUploads>(); page.load.mockReturnValueOnce(pending.promise);
    click(tree, '加载更早上传'); render(); page.effects.forEach(effect => effect.cleanup?.());
    page.dirty = false; pending.reject(new Error('late offline'));
    for (let i = 0; i < 8; i++) await Promise.resolve();
    expect(page.dirty).toBe(false);
  });
});
