import { expect, type Page, type Route } from '@playwright/test';
import { createHash, randomUUID } from 'node:crypto';
import { prepare } from './help-test-fixtures';

export type MemoryRow = { id: string; messageId: string; text: string; revision: number; status: 'active' | 'inactive' | 'deleted'; createdAt: string; updatedAt: string; supersedesId?: string; projectId?: string };
type Command = { actor: string; method: string; path: string; body: Record<string, unknown> };
export async function memoryFixture(page: Page, seeded = false) {
  const f = await prepare(page, { savedDraft: '' });
  const now = '2026-10-25T00:00:00Z', byActor = new Map<string, MemoryRow[]>(), profiles = new Map<string, { revision: number; name: string; instructions: string }>();
  const original = { id: randomUUID(), messageId: randomUUID(), text: '最初偏好自然光', revision: 2, status: 'inactive' as const, createdAt: now, updatedAt: now };
  const corrected = { id: randomUUID(), messageId: randomUUID(), text: '当前偏好侧光', revision: 1, status: 'active' as const, createdAt: now, updatedAt: now, supersedesId: original.id };
  let realm = 'original';
  const actorKey = (actor:string) => `${realm}:${actor}`;
  byActor.set(actorKey(f.session.user.id), seeded ? [original, corrected] : []);
  const commands: Command[] = [], receipts = new Map<string, { command: Command; target: string; profile: boolean }>();
  const drafts = new Map<string, unknown>();
  let readFailure = 0, rejectCAS = false, loseWrite = false, receiptStatus = 200;
  type Gate = { started: Promise<void>; received: () => void; waiting: Promise<void>; release: () => void };
  const gate = (): Gate => { let received!: () => void, release!: () => void; return { started: new Promise(resolve => { received = resolve; }), get received() { return received; }, waiting: new Promise(resolve => { release = resolve; }), get release() { return release; } }; };
  let nextRead: Gate | undefined, nextWrite: Gate | undefined, nextReceipt: Gate | undefined;
  const rows = (actor: string) => { const key=actorKey(actor); if (!byActor.has(key)) byActor.set(key, []); return byActor.get(key)!; };
  const profile = (actor: string) => { const key=actorKey(actor); if (!profiles.has(key)) profiles.set(key, { revision: 0, name: '小拍', instructions: '' }); return profiles.get(key)!; };
  const identity = (route: Route) => { const actor = route.request().headers()['x-orafo-actor-id']; expect(actor).toBeTruthy(); return actor; };
  const refusal = (route: Route, currentRevision?: number) => route.fulfill({ status: 409, json: { code: 'revision_conflict', message: currentRevision === undefined ? '同一更正链中已有启用的记忆，请先核对并停用当前值' : '个人资料已更新，请重新读取后核对', ...(currentRevision === undefined ? {} : { currentRevision }) } });
  await page.route('**/api/v1/personal-agent/**', async route => {
    const req = route.request(), actor = identity(route), path = new URL(req.url()).pathname, method = req.method();
    if (method === 'GET') {
      f.ledger.reads.push(path);
      if (path.includes('/commands/')) {
        const messageId = path.split('/').at(-1)!, stored = receipts.get(`${actorKey(actor)}:${messageId}`), held = nextReceipt; nextReceipt = undefined;
        const status = stored ? receiptStatus : 404;
        const canonical = stored ? JSON.stringify(stored.command.body).replace(/[<>&\u2028\u2029]/gu, value => `\\u${value.charCodeAt(0).toString(16).padStart(4,'0')}`) : '';
        const kind = stored?.profile ? 'profile' : stored?.command.method === 'POST' ? 'memory.create' : stored?.command.method === 'DELETE' ? 'memory.delete' : 'memory.patch';
        const response = stored && status === 200 ? { schemaVersion:1, workspaceId:f.session.workspace.id, actorId:actor, messageId, kind, ...(stored.profile ? {} : {targetId:stored.target}), requestDigest:createHash('sha256').update(canonical).digest('hex'), appliedAt:now } : {code:'unavailable',message:'Original receipt unavailable'};
        if(held) { held.received(); await held.waiting; }
        return route.fulfill({ status, json:response });
      }
      if (path.endsWith('/profile')) return route.fulfill({ json: profile(actor) });
      if (path.endsWith('/memories')) {
        const response = structuredClone(rows(actor).filter(value => value.status !== 'deleted')), held = nextRead; nextRead = undefined;
        if (held) { held.received(); await held.waiting; }
        return route.fulfill({ status: readFailure || 200, json: readFailure ? { code: 'unavailable', message: '测试读取失败' } : { memories: response } });
      }
      return route.fallback();
    }
    const memoryID = /^\/api\/v1\/personal-agent\/memories\/([a-f0-9-]+)$/.exec(path)?.[1];
    const allowed = path.endsWith('/profile') && method === 'PATCH' || path.endsWith('/memories') && method === 'POST' || !!memoryID && ['PATCH', 'DELETE'].includes(method);
    if (!allowed) { f.ledger.unhandled.push(`${method} ${path}`); return route.abort('blockedbyclient'); }
    f.ledger.writes.push(`${method} ${path}`);
    const body = req.postDataJSON(), command = { actor, method, path, body };
    commands.push(command);
    expect(typeof body.messageId).toBe('string');
    const receiptKey = `${actorKey(actor)}:${body.messageId}`, previous = receipts.get(receiptKey);
    let result: unknown;
    if (previous) {
      expect(command).toEqual(previous.command); result = previous.profile ? profile(actor) : rows(actor).find(value => value.id === previous.target);
    } else if (path.endsWith('/profile')) {
      const current = profile(actor); if (body.expectedRevision !== current.revision) return refusal(route, current.revision);
      Object.assign(current, { name: body.name, instructions: body.instructions, revision: current.revision + 1 }); result = current;
      receipts.set(receiptKey, { command, target: '', profile: true });
    } else if (method === 'POST') {
      const current = body.supersedesId ? rows(actor).find(value => value.id === body.supersedesId) : undefined;
      if (body.supersedesId && (!current || current.status !== 'active' || current.revision !== body.supersedesRevision)) return refusal(route);
      if (current) { current.status = 'inactive'; current.revision++; }
      const created: MemoryRow = { id: body.id, messageId: body.messageId, text: body.text, revision: 1, status: 'active', createdAt: now, updatedAt: now, ...(body.supersedesId ? { supersedesId: body.supersedesId } : {}), ...(body.projectId ? { projectId: body.projectId } : {}) };
      rows(actor).push(created); result = created; receipts.set(receiptKey, { command, target: created.id, profile: false });
    } else {
      const current = rows(actor).find(value => value.id === memoryID); expect(current).toBeTruthy();
      if (rejectCAS) { rejectCAS = false; current!.revision++; return refusal(route, current!.revision); }
      if (body.expectedRevision !== current!.revision) return refusal(route, current!.revision);
      if (body.status === 'active' && rows(actor).some(value => value.id !== current!.id && value.status === 'active' && (value.supersedesId === current!.id || current!.supersedesId === value.id))) return refusal(route);
      if (method === 'DELETE') { current!.text = ''; current!.status = 'deleted'; }
      else { if (body.text !== undefined) current!.text = body.text; if (body.status !== undefined) current!.status = body.status; }
      current!.revision++; result = current; receipts.set(receiptKey, { command, target: current!.id, profile: false });
    }
    const held = nextWrite; nextWrite = undefined;
    if (held) { held.received(); await held.waiting; }
    if (loseWrite) { loseWrite = false; return route.abort('failed'); }
    return route.fulfill({ status: method === 'POST' ? 201 : 200, json: result });
  });
  await page.route('**/api/v1/cache/drafts?*', async route => {
    expect(route.request().method()).toBe('GET'); const actor = identity(route), url = new URL(route.request().url()), scope = Object.fromEntries(url.searchParams);
    return route.fulfill({ json: { draft: drafts.get(`${actorKey(actor)}:${JSON.stringify(scope)}`) ?? null } });
  });
  await page.route('**/api/v1/cache/drafts', async route => {
    if (route.request().method() !== 'PUT') return route.fallback();
    const actor = identity(route), body = route.request().postDataJSON(); expect(body.scope.kind).toBe('personal'); expect(body.classification).toBe('user_input');
    f.ledger.writes.push('PUT /api/v1/cache/drafts');
    const draft = { id: randomUUID(), authorityId: body.authorityId, dataEpoch: body.dataEpoch, workspaceId: route.request().headers()['x-orafo-workspace-id'], actorId: actor, revision: String(Number(body.expectedRevision) + 1), scope: body.scope, text: body.text, classification: body.classification, sourceRefs: body.sourceRefs, deviceId: body.deviceId, updatedAt: now };
    drafts.set(`${actorKey(actor)}:${JSON.stringify(body.scope)}`, draft); return route.fulfill({ json: { draft } });
  });
  return { ...f, commands, receipts, original, corrected, rows, profile, setRealm(value:string) { realm=value; }, failReads(status = 0) { readFailure = status; }, failNextCAS() { rejectCAS = true; }, loseNextWrite() { loseWrite = true; }, receiptStatus(status:number) { receiptStatus=status; }, holdReceipt() { nextReceipt=gate(); return nextReceipt; }, holdRead() { nextRead = gate(); return nextRead; }, holdWrite() { nextWrite = gate(); return nextWrite; } };
}
