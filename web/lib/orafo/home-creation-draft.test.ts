import { describe, expect, it } from 'vitest';
import { draftImageLink, isDraftResumeRoute, parseDraftImageLink, parseHomeCreationDraft, type HomeCreationDraft } from './home-creation-draft';

const imageId = '11111111-1111-4111-8111-111111111111';
const base = (): HomeCreationDraft => ({ mode: 'image', prompt: '  首页未发🙂\n', newOpen: true, draftMode: 'agent', title: '未完成工程', text: '表单内容\n', style: '电影写实', ratio: '16:9', cover: { id: imageId }, reference: { id: 'temporary-reference', name: '原参考.png', category: 'uploaded', image: { id: imageId } } });

describe('home creation draft boundary', () => {
  it('keeps exact unfinished content and local image pointers without an execution receipt', () => {
    const source = Object.assign(base(), { approved: true, runId: 'never-restore', commandId: 'never-replay' }); const value = parseHomeCreationDraft(source);
    expect(value).toEqual(base()); expect(value).not.toHaveProperty('runId'); expect(value).not.toHaveProperty('approved');
  });
  it.each(['mode', 'draftMode', 'prompt', 'newOpen', 'title', 'text', 'style', 'ratio', 'cover', 'reference'])('rejects damaged %s instead of inventing a replacement', key => {
    const source = { ...base(), [key]: undefined }; expect(parseHomeCreationDraft(source)).toBeNull();
  });
  it.each([['prompt', 4001], ['title', 61], ['text', 4001], ['style', 81], ['ratio', 21]] as const)('rejects oversized %s without truncating the original', (key, size) => {
    const source = { ...base(), [key]: '字'.repeat(size) }; expect(parseHomeCreationDraft(source)).toBeNull(); expect(source[key]).toHaveLength(size);
  });
  it.each(['data:image/png;base64,AAAA', 'blob:https://local/id', 'https://remote/private-signed.png', 'javascript:alert(1)'])('stores only a missing marker for non-durable image %s', source => {
    expect(draftImageLink(source)).toEqual({ missing: true }); expect(parseDraftImageLink({ path: source })).toBeNull();
  });
  it('links local image IDs and trusted static images without copying image bytes into text storage', () => {
    expect(draftImageLink('data:image/png;base64,AAAA', imageId)).toEqual({ id: imageId }); expect(draftImageLink('/images/example.png')).toEqual({ path: '/images/example.png' });
    expect(JSON.stringify(parseHomeCreationDraft(base()))).not.toContain('base64');
  });
  it.each(['/images/../private', '/images/%2e%2e/private', '//remote/images/x', '/images/x?token=private'])('rejects unsafe static path %s', path => {
    expect(draftImageLink(path)).toEqual({ missing: true }); expect(parseDraftImageLink({ path })).toBeNull();
  });
  it.each(['#home', '#projects', '#tools', '#tools/utility-regex-extract', `#editor/${imageId}`])('permits only known pure resume route %s', hash => expect(isDraftResumeRoute(hash)).toBe(true));
  it.each(['https://remote/#home', '#developer/agents', '#editor/not-a-project', '#tools/x?run=1', '#home/execute', '#messages'])('does not resume non-allowlisted route %s', hash => expect(isDraftResumeRoute(hash)).toBe(false));
});
