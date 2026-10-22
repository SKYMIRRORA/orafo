import { describe, expect, it } from 'vitest';
import type { Project } from '@/lib/studio';
import { snapshotFixture } from './fixtures';
import { snapshotToProject } from './mapping';
import { withoutImportedLaunchIntent } from './project-import-safety';

describe('legacy JSON drafts never resume a saved launch instruction on import', () => {
  it('removes executable markers without mutating narrative text, boards, or the source', () => {
    const base = snapshotToProject(snapshotFixture()).project;
    const source: Project = { ...base, script: { ...base.script, prompt: '正文里出现 pendingInstruction 和 paintFirst 都是原文。', scriptStudio: { mode: 'general', section: 'outline', issues: ['保留创作问题'], pendingInstruction: '不得自动发送', paintFirst: true, reveal: true, canvasStarted: true, boards: [{ id: 'board-local', name: '原画布' }], board: 'board-local', boardNodes: { [base.script.id]: 'board-local' } } } };
    const imported = withoutImportedLaunchIntent(source);
    expect(imported.script.prompt).toBe(source.script.prompt);
    expect(imported.script.scriptStudio).toEqual({ mode: 'general', section: 'outline', issues: ['保留创作问题'], canvasStarted: true, boards: [{ id: 'board-local', name: '原画布' }], board: 'board-local', boardNodes: { [base.script.id]: 'board-local' } });
    expect(source.script.scriptStudio).toMatchObject({ pendingInstruction: '不得自动发送', paintFirst: true, reveal: true });
  });
  it('leaves an ordinary draft unchanged', () => {
    const source = snapshotToProject(snapshotFixture()).project;
    expect(withoutImportedLaunchIntent(source)).toBe(source);
  });
});
