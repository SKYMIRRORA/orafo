import { beforeEach, describe, expect, it, vi } from 'vitest';
import { importNovelFile } from './novel-file-import';
import { validateNovelImportOrigin } from './novel-import-origin';
import { preparationHash } from './script-source';
import { activateSessionScope, clearSessionScope, suspendSessionScope } from './session-scope';
import type { Http } from './http';
import type { Session } from './types';

const scope = { projectId: '11111111-1111-4111-8111-111111111111', branchId: '22222222-2222-4222-8222-222222222222', scriptId: '33333333-3333-4333-8333-333333333333' };
const session = { user: { id: '44444444-4444-4444-8444-444444444444' }, workspace: { id: '55555555-5555-4555-8555-555555555555' }, csrfToken: 'epub-a' } as Session;
const paragraphs = ['第一章 雨🎬', '保留  原文。', '第二章 来信', '全部非线性正文。'];
const text = paragraphs.join('\n\n');
async function fixture() {
  const file = new File(['synthetic-EPUB-not-a-user-original'], '原书.epub');
  const hash = [...new Uint8Array(await crypto.subtle.digest('SHA-256', await file.arrayBuffer()))].map(n => n.toString(16).padStart(2, '0')).join('');
  let end = -2;
  const ranges = paragraphs.map((paragraph, index) => { const start = end + 2; end = start + Array.from(paragraph).length; return { ordinal: index + 1, start, end }; });
  const packet = { schemaVersion: 1, scope, text, origin: { schemaVersion: 1, format: 'epub_spine_text', originalName: file.name, originalByteLength: file.size, binarySHA256: hash, textSHA256: await preparationHash(text), extractorVersion: 'epub-spine-text-v1', part: 'EPUB/book.opf', originalStored: false, paragraphs: ranges, spine: [{ ordinal: 1, idref: 'first', part: 'EPUB/正文 一.xhtml', linear: true, start: 0, end: ranges[1].end, firstParagraph: 1, lastParagraph: 2 }, { ordinal: 2, idref: 'second', part: 'EPUB/二.xhtml', linear: false, start: ranges[2].start, end, firstParagraph: 3, lastParagraph: 4 }], excludedNavigation: ['EPUB/nav.xhtml'] } };
  return { file, packet };
}
beforeEach(() => { clearSessionScope(); activateSessionScope(session); });

describe('EPUB file adapter and closed complete-spine provenance', () => {
  it('uses the original preview route once with the exact file and returns full ordered scalar evidence', async () => {
    const { file, packet } = await fixture(), request = vi.fn(async () => packet) as unknown as Http['request'];
    const source = await importNovelFile(file, scope, { http: { request } });
    expect(request).toHaveBeenCalledOnce(); const [method, url, body] = vi.mocked(request).mock.calls[0];
    expect(method).toBe('POST'); expect(url).toBe(`/projects/${scope.projectId}/novel-source-preview?branchId=${scope.branchId}&scriptId=${scope.scriptId}`);
    const sent = (body as FormData).get('file') as File;
    expect(sent.name).toBe(file.name); expect(sent.type).toBe('application/epub+zip'); expect(await sent.text()).toBe(await file.text());
    expect(source.fileName).toBe('原书.txt'); expect(source.rawText).toBe(text); expect(source.rawHash).toBe(packet.origin.textSHA256);
    expect(source.importOrigin).toEqual(packet.origin); expect(source.importOrigin?.format).toBe('epub_spine_text');
    expect(JSON.stringify(source)).not.toMatch(/base64|rawXML|storageKey|assetId|synthetic-EPUB-not-a-user-original/);
  });
  it.each(['scope', 'binary', 'text', 'name', 'bytes', 'format', 'version', 'extra', 'stored', 'paragraph', 'spine-order', 'spine-missing', 'part-duplicate', 'id-duplicate', 'greek-path-alias', 'dotted-i-path-alias', 'nonlinear-omitted', 'all-nonlinear', 'nav-overlap', 'bad-path', 'double-encoded-path'])('rejects mismatched %s before returning a source', async field => {
    const { file, packet } = await fixture(); const changed = structuredClone(packet);
    if (field === 'scope') changed.scope.branchId = scope.projectId;
    if (field === 'binary') changed.origin.binarySHA256 = 'a'.repeat(64);
    if (field === 'text') changed.text += 'changed';
    if (field === 'name') changed.origin.originalName = 'other.epub';
    if (field === 'bytes') changed.origin.originalByteLength++;
    if (field === 'format') changed.origin.format = 'docx_main_text';
    if (field === 'version') changed.origin.extractorVersion = 'future';
    if (field === 'extra') Object.assign(changed.origin, { rawXML: 'forbidden' });
    if (field === 'stored') changed.origin.originalStored = true;
    if (field === 'paragraph') changed.origin.paragraphs[1].start++;
    if (field === 'spine-order') changed.origin.spine.reverse();
    if (field === 'spine-missing' || field === 'nonlinear-omitted') changed.origin.spine.pop();
    if (field === 'part-duplicate') changed.origin.spine[1].part = changed.origin.spine[0].part.toUpperCase();
    if (field === 'id-duplicate') changed.origin.spine[1].idref = changed.origin.spine[0].idref.toUpperCase();
    if (field === 'greek-path-alias') { changed.origin.spine[0].part = 'EPUB/ΟΣ.xhtml'; changed.origin.spine[1].part = 'EPUB/οσ.xhtml'; }
    if (field === 'dotted-i-path-alias') { changed.origin.spine[0].part = 'EPUB/İ.xhtml'; changed.origin.spine[1].part = 'EPUB/i.xhtml'; }
    if (field === 'all-nonlinear') changed.origin.spine.forEach(entry => { entry.linear = false; });
    if (field === 'nav-overlap') changed.origin.excludedNavigation = [changed.origin.spine[0].part];
    if (field === 'bad-path') changed.origin.spine[0].part = '../escape.xhtml';
    if (field === 'double-encoded-path') changed.origin.spine[0].part = 'EPUB/%252e.xhtml';
    const request = vi.fn(async () => changed) as unknown as Http['request'];
    await expect(importNovelFile(file, scope, { http: { request } })).rejects.toThrow(); expect(request).toHaveBeenCalledOnce();
  });
  it('checks the exact format even if the returned alternative has a valid independent DOCX origin', async () => {
    const { file, packet } = await fixture(); const origin = { ...packet.origin, format: 'docx_main_text', extractorVersion: 'docx-main-text-v1', part: 'word/document.xml' } as Record<string, unknown>;
    delete origin.spine; delete origin.excludedNavigation;
    const request = vi.fn(async () => ({ ...packet, origin })) as unknown as Http['request'];
    await expect(importNovelFile(file, scope, { http: { request } })).rejects.toThrow();
  });
  it.each(['cancel', 'account', 'same-actor-csrf', 'A-B-A', 'realm'])('rejects a late %s EPUB response and does not retry it', async mode => {
    const { file, packet } = await fixture(), controller = new AbortController(); let current = true;
    const request = vi.fn(async () => {
      if (mode === 'cancel') controller.abort();
      if (mode === 'account' || mode === 'A-B-A') activateSessionScope({ ...session, user: { ...session.user, id: scope.projectId }, csrfToken: 'B' });
      if (mode === 'A-B-A') activateSessionScope(session);
      if (mode === 'same-actor-csrf') activateSessionScope({ ...session, csrfToken: 'new-A' });
      if (mode === 'realm') current = false;
      return packet;
    }) as unknown as Http['request'];
    await expect(importNovelFile(file, scope, { signal: controller.signal, isCurrent: () => current, http: { request } })).rejects.toMatchObject({ name: 'AbortError' }); expect(request).toHaveBeenCalledOnce();
  });
  it('requires a verified active browser identity before uploading an EPUB', async () => {
    const { file } = await fixture(); suspendSessionScope(); const request = vi.fn();
    await expect(importNovelFile(file, scope, { http: { request } })).rejects.toThrow('登录'); expect(request).not.toHaveBeenCalled();
  });
  it('rejects an invalid persisted EPUB spine even with a matching text digest', async () => {
    const { packet } = await fixture(); expect(validateNovelImportOrigin(packet.origin, text, packet.origin.textSHA256)).toEqual(packet.origin);
    const corrupt = structuredClone(packet.origin); corrupt.spine[0].lastParagraph = 1;
    expect(() => validateNovelImportOrigin(corrupt, text, corrupt.textSHA256)).toThrow('spine');
  });
});
