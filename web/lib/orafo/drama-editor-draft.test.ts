import { describe, expect, it } from 'vitest';
import { parseDramaEditorDraft } from './drama-editor-draft';

describe('local drama requirements', () => {
  it.each(['episode.revise', 'episode.draft', 'script.audit', 'script.recheck', 'shot.plan', 'shot.revise'])('keeps the legal %s task and its full requirement', taskType => {
    expect(parseDramaEditorDraft({ taskType, instruction: '文'.repeat(4000) })).toEqual({ taskType, instruction: '文'.repeat(4000) });
  });
  it('never copies approval, memory, preparation or operation into the form draft', () => {
    expect(parseDramaEditorDraft({ taskType: 'script.audit', instruction: '保留输入', confirmed: true, humanConfirmed: true, memory: { selected: true }, prepared: { command: {} }, operation: { id: 'original' } })).toEqual({ taskType: 'script.audit', instruction: '保留输入' });
  });
  it('rejects unknown tasks and over-limit requirements, but keeps empty unfinished input legal', () => {
    expect(parseDramaEditorDraft({ taskType: 'execute', instruction: 'x' })).toBeNull();
    expect(parseDramaEditorDraft({ taskType: 'episode.revise', instruction: 'x'.repeat(4001) })).toBeNull();
    expect(parseDramaEditorDraft({ taskType: 'episode.revise', instruction: '' })).toEqual({ taskType: 'episode.revise', instruction: '' });
  });
});
