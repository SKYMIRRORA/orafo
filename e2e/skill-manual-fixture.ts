import { expect, type Page } from '@playwright/test';
import { randomUUID } from 'node:crypto';
import { prepare } from './help-test-fixtures';

export async function manualSkillFixture(page: Page, lost = false) {
  const f = await prepare(page, { savedDraft: '' });
  const snapshot = structuredClone(f.snapshot);
  // The real PG/HTTP companion test verifies this ordinary, empty project
  // creation contract. This static transport records every allowed write.
  const scriptId = f.snapshot.entities.find(value => value.type === 'text' || value.type === 'script')!.id;
  snapshot.entities = [{ id: scriptId, type: 'script', title: '故事脚本', content: '', properties: {}, revision: 1 }];
  snapshot.boardItems = f.snapshot.boardItems.filter(value => value.entityId === scriptId);
  snapshot.relations = []; snapshot.takes = []; snapshot.assets = []; snapshot.clips = [];
  snapshot.project.revision = 1; snapshot.project.tags = []; snapshot.project.status = 'active';
  snapshot.brief = { id: snapshot.brief.id, revision: 1, goal: '', style: '', aspectRatio: '16:9', durationSeconds: 0 };
  let created = false, getStatus = 200, pausePost = false, releasePost: (() => void) | undefined;
  const posts: { operationId: string | undefined; body: Record<string, string> }[] = [], commands: string[] = [], gets: string[] = [];
  let receipt: Record<string, unknown> | undefined;
  let receiptGate: {started:()=>void;waiting:Promise<void>} | undefined;
  await page.route('**/api/v1/projects', async route => {
    const request = route.request();
    if (request.method() !== 'POST') return route.fallback();
    f.ledger.writes.push('POST /api/v1/projects');
    const body = request.postDataJSON() as Record<string, string>, operationId = request.headers()['idempotency-key'];
    posts.push({ operationId, body });
    expect(operationId).toMatch(/^[a-f0-9-]{36}$/);
    snapshot.project.name = body.name; snapshot.project.kind = body.kind; snapshot.project.description = body.description; snapshot.brief.goal = body.description;
    created = true;
    receipt = { schemaVersion: 1, type: 'project.create', operationId, actorId: f.session.user.id, workspaceId: f.session.workspace.id, projectId: snapshot.project.id, commandId: randomUUID(), request: { name: body.name, kind: body.kind, description: body.description }, project: structuredClone(snapshot.project) };
    if (pausePost) await new Promise<void>(resolve => { releasePost = resolve; });
    if (lost) return route.abort('failed');
    return route.fulfill({ status: 201, json: snapshot.project });
  });
  await page.route('**/api/v1/project-creation-requests/*', async route => {
    expect(route.request().method()).toBe('GET');
    const path = new URL(route.request().url()).pathname; gets.push(path); f.ledger.reads.push(path);
    const gate=receiptGate;receiptGate=undefined;if(gate){gate.started();await gate.waiting;}
    if (!receipt || !path.endsWith('/' + receipt.operationId)) return route.fulfill({ status: 404, json: { code: 'not_found', message: 'Original receipt unavailable' } });
    return route.fulfill({ status: getStatus, json: getStatus === 200 ? receipt : { code: 'not_found', message: 'Original receipt unavailable' } });
  });
  await page.route('**/api/v1/projects/page?*', async route => { f.ledger.reads.push('/api/v1/projects/page'); return route.fulfill({ json: { projects: created && route.request().headers()['x-orafo-actor-id'] === f.session.user.id ? [snapshot.project] : [], hasMore: false } }); });
  await page.route(`**/api/v1/projects/${snapshot.project.id}`, async route => { if (route.request().method() !== 'GET') return route.fallback(); f.ledger.reads.push(`/api/v1/projects/${snapshot.project.id}`); return route.fulfill({ json: snapshot }); });
  await page.route(`**/api/v1/projects/${snapshot.project.id}/commands`, async route => {
    expect(route.request().method()).toBe('POST');
    const command = route.request().postDataJSON(), payload = command.payload, type = command.type as string;
    const allowed = ['entity.create', 'entity.update', 'board.item.update', 'board.item.delete', 'board.move', 'project.update', 'brief.revise', 'relation.create', 'relation.delete'];
    if (!allowed.includes(type)) { f.ledger.unhandled.push(`unexpected command ${type}`); return route.abort('blockedbyclient'); }
    commands.push(type); f.ledger.writes.push(`POST /commands ${type}`);
    const revisions: Record<string, number> = {};
    if (type === 'entity.create') {
      expect(['text', 'script', 'character', 'location', 'shot', 'note', 'design']).toContain(payload.type);
      snapshot.entities.push({ id: payload.id, type: payload.type, title: payload.title, content: payload.content ?? '', properties: payload.properties ?? {}, revision: 1 });
      const boardItem = { id: randomUUID(), entityId: payload.id, x: payload.x ?? 0, y: payload.y ?? 0, revision: 1 }; snapshot.boardItems.push(boardItem); revisions[payload.id] = 1; revisions[boardItem.id] = 1;
    } else if (type === 'entity.update') {
      const entity = snapshot.entities.find(value => value.id === payload.id)!; expect(entity).toBeTruthy(); Object.assign(entity, payload); entity.revision++; revisions[entity.id] = entity.revision;
    } else if (type === 'board.item.delete') {
      snapshot.boardItems = snapshot.boardItems.filter(value => value.id !== payload.id);
    } else if (type === 'board.item.update') {
      const item = snapshot.boardItems.find(value => value.id === payload.id)!; expect(item).toBeTruthy(); Object.assign(item, payload); item.revision++; revisions[item.id] = item.revision;
    } else if (type === 'board.move') {
      for (const update of payload.items) { const item = snapshot.boardItems.find(value => value.id === update.id)!; expect(item).toBeTruthy(); Object.assign(item, update); item.revision++; revisions[item.id] = item.revision; }
    } else if (type === 'relation.create') {
      expect(['character_in_shot', 'location_in_shot']).toContain(payload.type);
      const id = payload.id ?? randomUUID(); snapshot.relations.push({ id, sourceId: payload.sourceId, targetId: payload.targetId, type: payload.type, revision: 1 }); revisions[id] = 1;
    } else if (type === 'relation.delete') snapshot.relations = snapshot.relations.filter(value => value.id !== payload.id);
    else if (type === 'brief.revise') { Object.assign(snapshot.brief, payload); snapshot.brief.revision++; revisions[snapshot.brief.id] = snapshot.brief.revision; }
    else if (type === 'project.update') Object.assign(snapshot.project, payload);
    snapshot.project.revision++;
    return route.fulfill({ json: { commandId: command.commandId, projectRevision: snapshot.project.revision, revisions } });
  });
  return { ...f, posts, commands, gets, snapshot, holdReceipt(){let started!:()=>void,release!:()=>void;const received=new Promise<void>(resolve=>{started=resolve;}),waiting=new Promise<void>(resolve=>{release=resolve;});receiptGate={started,waiting};return{started:received,release};}, missing(status: number) { getStatus = status; }, pause() { pausePost = true; }, release() { releasePost?.(); } };
}
