import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it, vi } from 'vitest';
import { RunTraceContent } from '@/components/run-trace-dialog';
import { CreationProcessList } from '@/components/canvas/workspace-activity';
import type { RunTrace } from './run-trace';
import type { ProcessStep } from './creation-process';

const id = (n: number) => `00000000-0000-4000-8000-${String(n).padStart(12, '0')}`;
function trace(): RunTrace { return { schemaVersion: 1, identity: { workspaceId: id(1), actorId: id(2), projectId: id(3), branchId: id(4), runId: id(5) }, run: { revision: 2, state: 'succeeded', modality: 'image', createdAt: '2026-10-26T00:00:00Z' }, source: { available: true, readOnly: false, targets: [{ entityId: id(6), revision: 1 }] }, outputs: [{ entityId: id(6), takeId: id(7), takeRevision: 2, assetId: id(8), sha256: 'b'.repeat(64), selected: false, status: 'candidate', registration: { commandId: id(9), eventId: 10 }, adoption: { commandId: id(13), eventId: 14 }, usages: [{ usageId: id(11), takeId: id(7), revision: 3, targetEntityId: id(6), trackId: id(12), kind: 'media', startTick: 48, durationTick: 48, sourceInTick: 0, timebase: 24, sourceTimebase: 24, playbackRate: { numerator: 1, denominator: 1 } }] }], omissions: [] }; }

describe('private original result navigation', () => {
  it('offers original conversation navigation only with its single proved current source and an explicit receiver', () => {
    const value = trace(); value.nodeConversation = { threadId: id(30), turnId: id(31) }; const onOpenConversation = vi.fn();
    expect(renderToStaticMarkup(createElement(RunTraceContent, { trace: value, onOpenConversation }))).toContain('打开原会话');
    expect(renderToStaticMarkup(createElement(RunTraceContent, { trace: value }))).not.toContain('打开原会话');
    value.source.targets.push({ entityId: id(32), revision: 1 });
    expect(renderToStaticMarkup(createElement(RunTraceContent, { trace: value, onOpenConversation }))).not.toContain('打开原会话');
    expect(onOpenConversation).not.toHaveBeenCalled();
  });
  it('shows exact Take/Asset/command/usage identities while separating adoption from usage', () => {
    const onOpenUsage = vi.fn(), onFocusEntity = vi.fn(), html = renderToStaticMarkup(createElement(RunTraceContent, { trace: trace(), onOpenUsage, onFocusEntity }));
    for (const label of ['当前节点未采用此 Take', '片段使用独立于节点采用', '原 Take', '原 Asset', 'SHA256', '可核采用命令', '定位这处剪辑', '时间线 2秒', '时长 2秒']) expect(html).toContain(label);
    for (const [field, value] of [['run', 5], ['take', 7], ['asset', 8], ['command', 9], ['adoption', 13], ['usage', 11]] as const) expect(html).toContain(`data-trace-${field}="${id(value)}"`);
    for (const forbidden of ['>采用</button>', '>生成</button>', '>插入</button>', '>确认修改</button>', '<img', '<video', 'PRIVATE_PROMPT']) expect(html).not.toContain(forbidden);
    expect(onOpenUsage).not.toHaveBeenCalled(); expect(onFocusEntity).not.toHaveBeenCalled();
  });
  it('does not substitute another node or imply a successful Run has verified outputs', () => {
    const value = trace(); value.source = { available: false, readOnly: true, targets: [] }; value.outputs = []; value.omissions = ['原产物登记无法核实'];
    const html = renderToStaticMarkup(createElement(RunTraceContent, { trace: value, onOpenUsage: vi.fn(), onFocusEntity: vi.fn() }));
    expect(html).toContain('尚无可核实的结果'); expect(html).toContain('不借用当前选中节点'); expect(html).toContain('原产物登记无法核实'); expect(html).not.toContain('定位这处剪辑'); expect(html).not.toContain('定位原节点');
  });
  it('shows removed usages truthfully and does not fabricate adoption commands', () => {
    const value = trace(); value.outputs[0].usages = []; delete value.outputs[0].adoption;
    const html = renderToStaticMarkup(createElement(RunTraceContent, { trace: value, onOpenUsage: vi.fn() }));
    expect(html).toContain('不代表它从未被使用'); expect(html).toContain('当前没有可核实的采用命令'); expect(html).not.toContain('data-trace-usage'); expect(html).not.toContain('data-trace-adoption');
  });
  it('offers a callback only for current private process rows; a fixed historical list remains plain identity text', () => {
    const onOpenRun = vi.fn(), items: ProcessStep[] = [{ id: 'run:original', kind: 'run', sourceId: id(5), runId: id(5), time: '2026-10-26T00:00:00Z', title: '原图片任务', state: 'succeeded', objectIds: [], artifactIds: [] }];
    const current = renderToStaticMarkup(createElement(CreationProcessList, { items, onOpenRun }));
    const historical = renderToStaticMarkup(createElement(CreationProcessList, { items }));
    expect(current).toContain('查看原任务去向'); expect(current).toContain(`data-trace-run="${id(5)}"`);
    expect(historical).not.toContain('查看原任务去向'); expect(historical).toContain(`原任务 ${id(5)}`); expect(onOpenRun).not.toHaveBeenCalled();
  });
});
