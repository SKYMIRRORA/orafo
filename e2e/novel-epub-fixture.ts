import { createHash, randomUUID } from 'node:crypto';
import { readFileSync } from 'node:fs';
import { expect, type Page } from '@playwright/test';
import { novelDocxFixture } from './novel-docx-fixture';

const files = JSON.parse(readFileSync(new URL('./novel-epub-book.json', import.meta.url), 'utf8')) as Record<string, string>;
const sha = (bytes: Buffer | string) => createHash('sha256').update(bytes).digest('hex');
export const epubParagraphs = ['第一章 雨夜', '🎬周宁保留  原句\t与标点。', '第二章 来信', '她收起信件。'];
export const epubText = epubParagraphs.join('\n\n');
function crc32(bytes: Buffer) { let c = 0xffffffff; for (const value of bytes) { c ^= value; for (let n = 0; n < 8; n++) c = (c >>> 1) ^ ((c & 1) ? 0xedb88320 : 0); } return (c ^ 0xffffffff) >>> 0; }
// Stored ZIP with the physical mimetype first. No binary fixture is committed.
function zip(parts: Record<string, string>) {
  const local: Buffer[] = [], central: Buffer[] = []; let offset = 0;
  for (const [name, value] of Object.entries(parts)) {
    const n = Buffer.from(name), bytes = Buffer.from(value), crc = crc32(bytes), h = Buffer.alloc(30);
    h.writeUInt32LE(0x04034b50); h.writeUInt16LE(20, 4); h.writeUInt16LE(0x800, 6); h.writeUInt32LE(crc, 14); h.writeUInt32LE(bytes.length, 18); h.writeUInt32LE(bytes.length, 22); h.writeUInt16LE(n.length, 26); local.push(h, n, bytes);
    const d = Buffer.alloc(46); d.writeUInt32LE(0x02014b50); d.writeUInt16LE(20, 4); d.writeUInt16LE(20, 6); d.writeUInt16LE(0x800, 8); d.writeUInt32LE(crc, 16); d.writeUInt32LE(bytes.length, 20); d.writeUInt32LE(bytes.length, 24); d.writeUInt16LE(n.length, 28); d.writeUInt32LE(offset, 42); central.push(d, n); offset += h.length + n.length + bytes.length;
  }
  const directory = Buffer.concat(central), end = Buffer.alloc(22); end.writeUInt32LE(0x06054b50); end.writeUInt16LE(Object.keys(parts).length, 8); end.writeUInt16LE(Object.keys(parts).length, 10); end.writeUInt32LE(directory.length, 12); end.writeUInt32LE(offset, 16);
  return Buffer.concat([...local, directory, end]);
}
export const epubBinary = zip({ mimetype: 'application/epub+zip', ...files });
export function epubOrigin(fileName: string) {
  let end = -2;
  const paragraphs = epubParagraphs.map((text, index) => { const start = end + 2; end = start + Array.from(text).length; return { ordinal: index + 1, start, end }; });
  return { schemaVersion: 1, format: 'epub_spine_text', originalName: fileName, originalByteLength: epubBinary.length, binarySHA256: sha(epubBinary), textSHA256: sha(epubText), extractorVersion: 'epub-spine-text-v1', part: 'EPUB/book.opf', originalStored: false, paragraphs, spine: [{ ordinal: 1, idref: 'one', part: 'EPUB/正文 一.xhtml', linear: true, start: 0, end: paragraphs[1].end, firstParagraph: 1, lastParagraph: 2 }, { ordinal: 2, idref: 'two', part: 'EPUB/a-second.xhtml', linear: false, start: paragraphs[2].start, end, firstParagraph: 3, lastParagraph: 4 }], excludedNavigation: ['EPUB/nav.xhtml'] };
}
export async function novelEPUBFixture(page: Page) {
  // Reuse the old ordinary App GET/note-CAS fixture without changing its DOCX
  // parser expectations; DOCX requests explicitly fall through to that route.
  const f = await novelDocxFixture(page), docxPreviews = f.previews;
  const previews: { actor?: string; fileName: string; bytes: number; hash: string }[] = [];
  let paused = false, arrived: (() => void) | undefined, release: (() => void) | undefined;
  let mutateNext: ((packet: { origin: ReturnType<typeof epubOrigin>; text: string }) => void) | undefined;
  let commandArrived: (() => void) | undefined, commandRelease: (() => void) | undefined, holdCommand = false;
  const commandRequests: { type: string; actorId: string; commandId: string }[] = [];
  await page.route(`**/api/v1/projects/${f.snapshot.project.id}/commands`, async route => {
    const request = route.request(), body = request.postDataJSON();
    commandRequests.push({ type: body.type, actorId: body.actor.id, commandId: body.commandId });
    if (body.actor.id !== f.session.user.id) { f.ledger.writes.push(`POST /commands ${body.type}`); return route.fulfill({ status: 403, json: { code: 'forbidden', message: 'fixture captured an old save attempting a new actor command' } }); }
    if (!holdCommand) return route.fallback();
    holdCommand = false;
    expect(request.method()).toBe('POST'); expect(body.actor.id).toBe(f.session.user.id); expect(body.type).toBe('entity.create'); expect(body.payload.type).toBe('note');
    f.commands.push(body.type); f.ledger.writes.push(`POST /commands ${body.type}`);
    const payload = body.payload;
    f.snapshot.entities.push({ id: payload.id, type: 'note', title: payload.title, content: payload.content, properties: payload.properties, revision: 1 });
    f.snapshot.boardItems.push({ id: randomUUID(), entityId: payload.id, x: payload.x, y: payload.y, revision: 1 });
    commandArrived?.(); await new Promise<void>(resolve => { commandRelease = resolve; });
    await route.fulfill({ json: { commandId: body.commandId, status: 'applied', revisions: { [payload.id]: 1 } } }).catch(() => {});
  });
  await page.route(`**/api/v1/projects/${f.snapshot.project.id}/novel-source-preview?*`, async route => {
    const r = route.request(); expect(r.method()).toBe('POST');
    const form = await new Response(r.postDataBuffer(), { headers: { 'content-type': r.headers()['content-type'] } }).formData();
    expect([...form.keys()]).toEqual(['file']); const file = form.get('file') as File;
    if (/\.docx$/i.test(file.name)) return route.fallback();
    const bytes = Buffer.from(await file.arrayBuffer()); f.ledger.writes.push('POST /novel-source-preview');
    previews.push({ actor: r.headers()['x-orafo-actor-id'], fileName: file.name, bytes: bytes.length, hash: sha(bytes) });
    const url = new URL(r.url()), scriptId = f.snapshot.entities.find(entity => ['text', 'script'].includes(entity.type))!.id;
    expect([...url.searchParams.keys()].sort()).toEqual(['branchId', 'scriptId']); expect(url.searchParams.get('branchId')).toBe(f.snapshot.project.branchId); expect(url.searchParams.get('scriptId')).toBe(scriptId);
    if (paused) { arrived?.(); await new Promise<void>(resolve => { release = resolve; }); }
    if (file.name === '拒绝.epub') return route.fulfill({ status: 400, json: { code: 'invalid_argument', message: '无 CSS 依赖纯正文 EPUB；该书含表格，整本未导入，旧预览保持不变' } });
    expect(bytes.equals(epubBinary)).toBe(true);
    const packet = { schemaVersion: 1, scope: { projectId: f.snapshot.project.id, branchId: f.snapshot.project.branchId, scriptId }, text: epubText, origin: epubOrigin(file.name) };
    mutateNext?.(packet); mutateNext = undefined;
    await route.fulfill({ json: packet }).catch(() => {});
  });
  return { ...f, docxPreviews, previews, commandRequests, pauseCommandACK() { holdCommand = true; return new Promise<void>(resolve => { commandArrived = resolve; }); }, releaseCommandACK() { commandRelease?.(); }, changeNextReply(change: NonNullable<typeof mutateNext>) { mutateNext = change; }, pause() { paused = true; return new Promise<void>(resolve => { arrived = resolve; }); }, release() { paused = false; release?.(); } };
}
