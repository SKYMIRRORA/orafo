import { beforeEach, describe, expect, it, vi } from 'vitest';
import { importNovelFile } from './novel-file-import';
import { validateNovelImportOrigin } from './novel-import-origin';
import { preparationHash } from './script-source';
import { activateSessionScope, clearSessionScope, suspendSessionScope } from './session-scope';
import { createHttp, type Http } from './http';
import type { Session } from './types';

const scope = { projectId: '11111111-1111-4111-8111-111111111111', branchId: '22222222-2222-4222-8222-222222222222', scriptId: '33333333-3333-4333-8333-333333333333' };
const session = { user: { id: '44444444-4444-4444-8444-444444444444' }, workspace: { id: '55555555-5555-4555-8555-555555555555' }, csrfToken: 'docx-csrf-a' } as Session;
const text = '第一章 雨🎬\n\n  保留空白\t与原文。\n\n';
async function fixture() {
  const file = new File(['synthetic-unit-binary'], '雨夜.docx');
  const hash = [...new Uint8Array(await crypto.subtle.digest('SHA-256', await file.arrayBuffer()))].map(n => n.toString(16).padStart(2, '0')).join('');
  const firstEnd = Array.from('第一章 雨🎬').length, end = Array.from(text).length;
  const packet = { schemaVersion: 1, scope, text, origin: { schemaVersion: 1, format: 'docx_main_text', originalName: file.name, originalByteLength: file.size, binarySHA256: hash, textSHA256: await preparationHash(text), extractorVersion: 'docx-main-text-v1', part: 'word/document.xml', originalStored: false, paragraphs: [{ ordinal: 1, start: 0, end: firstEnd }, { ordinal: 2, start: firstEnd + 2, end: end - 2 }, { ordinal: 3, start: end, end }] } };
  return { file, packet };
}
beforeEach(() => { clearSessionScope(); activateSessionScope(session); });

describe('DOCX file adapter and provenance', () => {
  it('uses one scoped preview POST, separate binary/raw hashes and an internal txt name', async () => {
    const { file, packet } = await fixture(); const request = vi.fn(async () => packet) as unknown as Http['request'];
    const source = await importNovelFile(file, scope, { http: { request } });
    expect(request).toHaveBeenCalledOnce(); expect(vi.mocked(request).mock.calls[0][1]).toContain('/novel-source-preview?branchId=');
    expect(vi.mocked(request).mock.calls[0][2]).toBeInstanceOf(FormData);
    expect(source.fileName).toBe('雨夜.txt'); expect(source.importOrigin?.originalName).toBe('雨夜.docx');
    expect(source.rawText).toBe(text); expect(source.rawHash).toBe(packet.origin.textSHA256); expect(source.rawHash).not.toBe(packet.origin.binarySHA256);
    expect(source.importOrigin?.paragraphs[2]).toEqual(packet.origin.paragraphs[2]);
    expect(JSON.stringify(source)).not.toMatch(/base64|storageKey|assetId|synthetic-unit-binary/);
  });
  it('keeps old TXT entirely local and preserves BOM/CRLF/emoji normalization', async () => {
    const request = vi.fn(); const source = await importNovelFile(new File(['\ufeff第一章 雨\r\n🎬正文。'], 'old.txt'), scope, { http: { request } });
    expect(request).not.toHaveBeenCalled(); expect(source.rawText).toBe('\ufeff第一章 雨\r\n🎬正文。'); expect(source.normalizedText).toBe('第一章 雨\n🎬正文。'); expect(source.importOrigin).toBeUndefined();
  });
  it.each(['.pdf', '.epub', '.doc', '.docm'])('rejects unsupported %s without upload', async extension => { const request = vi.fn(); await expect(importNovelFile(new File(['unchanged'], `x${extension}`), scope, { http: { request } })).rejects.toThrow('支持'); expect(request).not.toHaveBeenCalled(); });
  it('rejects oversized input before reading or posting', async () => { const request = vi.fn(); const file = new File([new Uint8Array(8 * 1024 * 1024 + 1)], 'x.docx'); const read = vi.spyOn(file, 'arrayBuffer'); await expect(importNovelFile(file, scope, { http: { request } })).rejects.toThrow('8 MiB'); expect(read).not.toHaveBeenCalled(); expect(request).not.toHaveBeenCalled(); });
  it.each(['scope', 'binary', 'text', 'name', 'paragraph', 'extra', 'originalStored'])('rejects mismatched %s receipt before returning any source', async field => {
    const { file, packet } = await fixture(); const changed = structuredClone(packet);
    if (field === 'scope') changed.scope = { ...scope, branchId: scope.projectId };
    if (field === 'binary') changed.origin.binarySHA256 = 'a'.repeat(64);
    if (field === 'text') changed.text += 'changed';
    if (field === 'name') changed.origin.originalName = 'other.docx';
    if (field === 'paragraph') changed.origin.paragraphs[1].start++;
    if (field === 'extra') Object.assign(changed.origin, { base64: 'not-allowed' });
    if (field === 'originalStored') changed.origin.originalStored = true;
    const request = vi.fn(async () => changed) as unknown as Http['request']; await expect(importNovelFile(file, scope, { http: { request } })).rejects.toThrow();
  });
  it('does not accept a cancelled response even when transport finishes', async () => { const { file, packet } = await fixture(); const controller = new AbortController(); const request = vi.fn(async () => { controller.abort(); return packet; }) as unknown as Http['request']; await expect(importNovelFile(file, scope, { signal: controller.signal, http: { request } })).rejects.toMatchObject({ name: 'AbortError' }); });
  it.each(['account', 'same-actor-csrf', 'A-B-A', 'realm'])('drops late %s responses without changing the caller draft', async mode => { const { file, packet } = await fixture(); let current = true; const request = vi.fn(async () => { if (mode === 'account' || mode === 'A-B-A') activateSessionScope({ ...session, user: { ...session.user, id: scope.projectId }, csrfToken: 'b' }); if (mode === 'A-B-A') activateSessionScope(session); if (mode === 'same-actor-csrf') activateSessionScope({ ...session, csrfToken: 'new-csrf' }); if (mode === 'realm') current = false; return packet; }) as unknown as Http['request']; await expect(importNovelFile(file, scope, { isCurrent: () => current, http: { request } })).rejects.toMatchObject({ name: 'AbortError' }); });
  it('refuses an unverified session before POST and preserves the existing pending work', async () => { const { file } = await fixture(); suspendSessionScope(); const request = vi.fn(); await expect(importNovelFile(file, scope, { http: { request } })).rejects.toThrow('登录'); expect(request).not.toHaveBeenCalled(); });
  it('enforces the closed origin whitelist and complete scalar coverage on reload', async () => { const { packet } = await fixture(); expect(validateNovelImportOrigin(packet.origin, text, packet.origin.textSHA256)).toEqual(packet.origin); expect(() => validateNovelImportOrigin({ ...packet.origin, paragraphs: packet.origin.paragraphs.slice(0, 2) }, text, packet.origin.textSHA256)).toThrow('缺失'); expect(() => validateNovelImportOrigin({ ...packet.origin, url: 'private' }, text, packet.origin.textSHA256)).toThrow('无法核对'); });
  it('passes AbortSignal to real HTTP and never retries an aborted preview POST', async () => { const { file } = await fixture(); const controller = new AbortController(); const fetchImpl = vi.fn(async (_url, init) => { expect(init?.signal).toBe(controller.signal); controller.abort(); throw new DOMException('cancel', 'AbortError'); }) as unknown as typeof fetch; const http = createHttp({ fetchImpl, guardSessionScope: true }); await expect(importNovelFile(file, scope, { signal: controller.signal, http })).rejects.toMatchObject({ name: 'AbortError' }); expect(fetchImpl).toHaveBeenCalledOnce(); });
});
