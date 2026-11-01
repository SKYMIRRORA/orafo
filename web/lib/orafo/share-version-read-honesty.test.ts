import { isValidElement, type ReactElement, type ReactNode } from 'react';
import { beforeEach, describe, expect, it, vi } from 'vitest';
import { WorkspaceActivity } from '@/components/canvas/workspace-activity';
import { softPreviewSaveLabel } from './soft-preview-save-honesty';

const view = vi.hoisted(() => ({
  states: [] as unknown[], refs: [] as { current: unknown }[],
  stateIndex: 0, refIndex: 0,
}));
const api = vi.hoisted(() => ({
  process: vi.fn(), versions: vi.fn(), shares: vi.fn(), snapshot: vi.fn(),
  prepare: vi.fn(), publish: vi.fn(), revoke: vi.fn(),
}));

// Exercise the real page's refresh/tab handlers and resulting element tree.
// Effects and browser layout are outside this deterministic handler harness.
vi.mock('react', async original => ({
  ...await original<typeof import('react')>(),
  useState: (initial: unknown) => {
    const index = view.stateIndex++;
    if (!Object.hasOwn(view.states, index)) view.states[index] = typeof initial === 'function' ? initial() : initial;
    return [view.states[index], (next: unknown) => {
      view.states[index] = typeof next === 'function' ? next(view.states[index]) : next;
    }];
  },
  useRef: (initial: unknown) => view.refs[view.refIndex++] ??= { current: initial },
  useEffect: () => undefined,
}));
vi.mock('@/components/function-help', () => ({ FunctionHelp: () => null, useHelpPreservedOperation: () => undefined }));
vi.mock('./projects', async original => ({ ...await original<typeof import('./projects')>(), getSnapshot: api.snapshot }));
vi.mock('./creation-process', async original => ({
  ...await original<typeof import('./creation-process')>(),
  getCreationProcess: api.process, listCreationVersions: api.versions, listCreationShares: api.shares,
  prepareCreationShare: api.prepare, publishCreationShare: api.publish, revokeCreationShare: api.revoke,
}));

type Element = ReactElement<Record<string, unknown>>;
function render(): ReactNode {
  view.stateIndex = 0; view.refIndex = 0;
  const scope = WorkspaceActivity({ projectId: 'project', branchId: 'branch', onFocus: vi.fn() });
  return (scope.type as (props: unknown) => ReactNode)(scope.props);
}
function elements(node: ReactNode): Element[] {
  if (Array.isArray(node)) return node.flatMap(elements);
  if (!isValidElement<Record<string, unknown>>(node)) return [];
  return [node, ...elements(node.props.children as ReactNode)];
}
function content(node: ReactNode): string {
  if (Array.isArray(node)) return node.map(content).join('');
  if (isValidElement<{ children?: ReactNode }>(node)) return content(node.props.children);
  return typeof node === 'string' ? node : '';
}
function click(label: string) {
  const button = elements(render()).find(node => node.type === 'button' && content(node) === label);
  expect(button, label).toBeDefined();
  (button!.props.onClick as () => void)();
}
function shareSettings(): Element {
  return elements(render()).find(node => node.props.className === 'creation-share-settings')!;
}
function deferred<T>() {
  let resolve!: (value: T) => void, reject!: (reason: unknown) => void;
  const promise = new Promise<T>((yes, no) => { resolve = yes; reject = no; });
  return { promise, resolve, reject };
}
async function settled() {
  await vi.waitFor(() => {
    const refresh = elements(render()).find(node => node.type === 'button' && content(node) === '刷新记录');
    expect(refresh!.props.disabled).toBe(false);
  });
}

beforeEach(() => {
  view.states = []; view.refs = []; vi.resetAllMocks();
  api.process.mockResolvedValue({ items: [] }); api.versions.mockResolvedValue([]);
  api.shares.mockResolvedValue([]); api.snapshot.mockResolvedValue({ project: { branchId: 'branch' }, entities: [], boardItems: [], assets: [] });
  click('分享');
});

describe('share preparation version-list read honesty', () => {
  it('does not call an unread or still-loading list empty', async () => {
    const pending = deferred<unknown[]>(); api.versions.mockReturnValue(pending.promise);
    expect(content(shareSettings())).not.toContain(softPreviewSaveLabel('share', 'empty'));
    expect(content(shareSettings())).toContain('正在读取保存版本');
    click('刷新记录');
    expect(content(shareSettings())).not.toContain(softPreviewSaveLabel('share', 'empty'));
    pending.resolve([]); await settled();
    expect(content(shareSettings())).toContain(softPreviewSaveLabel('share', 'empty'));
  });

  it.each([401, 403, 500])('keeps a failed %s read distinct from a verified empty list, then retries via refresh', async status => {
    api.versions.mockRejectedValue({ status }); click('刷新记录'); await settled();
    const settings = shareSettings();
    expect(content(settings)).not.toContain(softPreviewSaveLabel('share', 'empty'));
    expect(elements(settings).some(node => node.props.role === 'alert' && content(node).includes('保存版本暂时无法读取'))).toBe(true);
    expect(content(settings)).toContain('刷新记录');
    api.versions.mockResolvedValue([]); click('刷新记录'); await settled();
    expect(content(shareSettings())).toContain(softPreviewSaveLabel('share', 'empty'));
    expect(api.versions).toHaveBeenCalledTimes(2);
    expect(api.prepare).not.toHaveBeenCalled(); expect(api.publish).not.toHaveBeenCalled(); expect(api.revoke).not.toHaveBeenCalled();
  });

  it('uses the version read itself, even when an unrelated process read fails', async () => {
    api.process.mockRejectedValue(new Error('process unavailable'));
    click('刷新记录'); await settled();
    expect(content(shareSettings())).toContain(softPreviewSaveLabel('share', 'empty'));
    expect(content(shareSettings())).not.toContain('保存版本暂时无法读取');
  });

  it('retains known version options on a failed refresh without claiming the list is current or empty', async () => {
    api.versions.mockResolvedValue([{ id: 'version', name: '已确认版本' }]);
    click('刷新记录'); await settled();
    expect(content(shareSettings())).toContain('已确认版本');
    expect(content(shareSettings())).toContain(softPreviewSaveLabel('share', 'notReady'));
    api.versions.mockRejectedValue(new Error('offline')); click('刷新记录'); await settled();
    expect(content(shareSettings())).toContain('已确认版本');
    expect(content(shareSettings())).toContain('保存版本暂时无法读取');
    expect(content(shareSettings())).not.toContain(softPreviewSaveLabel('share', 'empty'));
    expect(content(shareSettings())).not.toContain(softPreviewSaveLabel('share', 'notReady'));
  });
});
