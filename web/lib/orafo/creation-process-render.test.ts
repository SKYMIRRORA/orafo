import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe, expect, it, vi } from 'vitest';
import { CreationProcessList, CreationSharePreview, WorkspaceActivity } from '@/components/canvas/workspace-activity';
import type { CreationShare, ProcessStep } from './creation-process';

const step: ProcessStep = { id: 'step', kind: 'event', sourceId: 'original-receipt', runId: 'original-run', sequence: 12, time: '2026-10-21T08:00:00Z', title: '检查候选画面', state: 'waiting_external', objectIds: ['object'], artifactIds: [], operation: 'candidate.inspect', step: 3 };
describe('read only creation record views', () => {
  it('renders actual tool, original identity and unknown state without invoking callbacks', () => {
    const focus = vi.fn(), preview = vi.fn();
    const html = renderToStaticMarkup(createElement(CreationProcessList, { items: [step], objects: [{ id: 'object', title: '第三镜', located: true }], onFocus: focus, onPreview: preview }));
    for (const text of ['candidate.inspect', 'original-receipt', 'original-run', '结果待核对', '任务第 3 步', '回执序号 12', '第三镜']) expect(html).toContain(text);
    expect(html).not.toContain('重新生成'); expect(html).not.toContain('重试'); expect(focus).not.toHaveBeenCalled(); expect(preview).not.toHaveBeenCalled();
  });
  it('does not render private tool details, prompts, or raw request fields in the public preview', () => {
    const share = { id: 'share', versionId: 'version', mode: 'process', state: 'prepared', digest: 'digest', expiresAt: '2026-10-28T08:00:00Z', createdAt: step.time, manifest: { schemaVersion: 1, title: '可分享版本', mode: 'process', versionDigest: 'version-digest', createdAt: step.time, steps: [{ ...step, detail: 'PRIVATE_BODY', request: { token: 'SECRET_TOKEN' } }], media: [], omissions: [] } } as unknown as CreationShare;
    const html = renderToStaticMarkup(createElement(CreationSharePreview, { share }));
    expect(html).toContain('这次将公开的内容'); expect(html).toContain('candidate.inspect');
    for (const text of ['PRIVATE_BODY', 'SECRET_TOKEN', 'original-run', 'original-receipt']) expect(html).not.toContain(text);
    const resultOnly = renderToStaticMarkup(createElement(CreationSharePreview, { share: { ...share, mode: 'result', manifest: { ...share.manifest, mode: 'result' } } }));
    expect(resultOnly).toContain('仅结果'); expect(resultOnly).not.toContain('candidate.inspect');
  });

  it("A22-N04: missing actorId shows unknown attribution and never borrows currentViewerId", () => {
    const html = renderToStaticMarkup(createElement(CreationProcessList, {
      items: [step],
      currentViewerId: "viewer-should-not-appear",
    }));
    expect(html).toContain('data-attribution-kind="unknown"');
    expect(html).toContain("行为主体未知");
    expect(html).not.toContain("viewer-should-not-appear");
  });
  it("A22-N04: proven actorId is shown and stays stable when viewer changes", () => {
    const proven: ProcessStep = { ...step, actorId: "actor-original-9f2a" };
    const a = renderToStaticMarkup(createElement(CreationProcessList, { items: [proven], currentViewerId: "viewer-alice" }));
    const b = renderToStaticMarkup(createElement(CreationProcessList, { items: [proven], currentViewerId: "viewer-bob" }));
    expect(a).toContain('data-attribution-kind="proven"');
    expect(a).toContain("actor-original-9f2a");
    expect(a).not.toContain("viewer-alice");
    expect(b).not.toContain("viewer-bob");
    expect(a.replace(/viewer-[a-z]+/g, "")).toBe(b.replace(/viewer-[a-z]+/g, ""));
  });

  it('initial render does not save, copy, publish, or replay a project', () => {
    const save = vi.fn(), focus = vi.fn(), open = vi.fn();
    const html = renderToStaticMarkup(createElement(WorkspaceActivity, { projectId: 'project', branchId: 'branch', onSave: save, onFocus: focus, onOpenProject: open }));
    expect(html).toContain('创作过程'); expect(html).toContain('保存版本'); expect(html).toContain('分享');
    expect(html).not.toContain('最近 50 条'); expect(save).not.toHaveBeenCalled(); expect(focus).not.toHaveBeenCalled(); expect(open).not.toHaveBeenCalled();
  });
});
