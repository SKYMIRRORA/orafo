import { beforeEach, expect, it, vi } from 'vitest';
import { StoryStateClient, emptyStoryState, parseStoryStateContext, rebindStoryStateAnchors, storyBlockAnchor, storyStateStaleConfirmNotice, type StoryStateContext } from './story-state';
import { activateSessionScope, clearSessionScope } from './session-scope';
import { operationSlotFake } from './browser-operation-slots.test-support';
import { OrafoApiError } from './http';
import type { Session } from './types';
const id=(n:number)=>`cb000000-0000-4000-8000-${String(n).padStart(12,'0')}`;
const scope={projectId:id(1),branchId:id(2),entityId:id(3)},session:Session={role:'owner',workspace:{id:id(4),name:'测试',role:'owner'},user:{id:id(5),name:'测试',role:'owner'},csrfToken:'owned-test'};
const context=():StoryStateContext=>({projectId:id(1),branchId:id(2),entityId:id(3),scriptId:id(6),revision:1,document:{schemaVersion:1,blocks:[{id:id(7),text:'🙂母亲来过。',contentRevision:1}]},projection:{facts:[],knowledge:[],obligations:[],issues:[]},characters:[]});
beforeEach(()=>{clearSessionScope();activateSessionScope(session);});
async function fixture(){const fake=operationSlotFake(),c=context(),anchor=await storyBlockAnchor(c,id(7)),state={...emptyStoryState(),facts:[{id:id(8),claim:'母亲来过',evidence:[anchor]}]},request=vi.fn(async(..._args:unknown[]):Promise<unknown>=>{throw new Error('lost ACK');});const deps={http:{request:request as never},slots:fake.slots,session:async()=>session,id:()=>id(9)};return {...fake,c,state,request,deps,client:new StoryStateClient(scope,deps),receipt:()=>({commandId:id(9),revisions:{[id(6)]:2},changes:[{resourceType:'scriptDocument',resourceId:id(6),after:{id:id(6),entity_id:id(3),branch_id:id(2),revision:2,document:{storyState:state}}}]})};}
it('uses exact native blockSha256 spelling and Unicode scalar anchors',async()=>{const c=context(),anchor=await storyBlockAnchor(c,id(7));expect(anchor.end).toBe(Array.from(c.document.blocks[0].text).length);expect(anchor).toHaveProperty('blockSha256');expect(anchor).not.toHaveProperty('blockSHA256');c.document.storyState={...emptyStoryState(),facts:[{id:id(8),claim:'来过',evidence:[anchor]}]};expect(parseStoryStateContext(JSON.parse(JSON.stringify(c)),scope)).toEqual(c);const wrong=JSON.parse(JSON.stringify(c));wrong.document.storyState.facts[0].evidence[0].blockSHA256=anchor.blockSha256;delete wrong.document.storyState.facts[0].evidence[0].blockSha256;expect(()=>parseStoryStateContext(wrong,scope)).toThrow();});
it('commits only metadata before one POST; remount recovers original GET with no resend',async()=>{const h=await fixture();h.request.mockImplementationOnce(async()=>{expect([...h.values.values()][0]).toContain(id(9));expect([...h.values.values()][0]).not.toContain('母亲');throw new Error('lost ACK');});await expect(h.client.save(h.c,h.state)).rejects.toThrow('lost ACK');expect((await h.client.pending())?.commandId).toBe(id(9));await expect(h.client.save(h.c,h.state)).rejects.toThrow('查询原操作');expect(h.request).toHaveBeenCalledTimes(1);h.request.mockResolvedValueOnce(h.receipt());await new StoryStateClient(scope,h.deps).recover();expect(h.request.mock.calls.map(v=>v[0])).toEqual(['POST','GET']);expect(await h.client.pending()).toBeNull();});
it('rejects wrong receipt contents and retains its original operation',async()=>{const h=await fixture();h.request.mockResolvedValueOnce({...h.receipt(),changes:[]});await expect(h.client.save(h.c,h.state)).rejects.toThrow('无法核对');expect((await h.client.pending())?.commandId).toBe(id(9));h.request.mockRejectedValueOnce(new OrafoApiError(404,{code:'not_found',message:'still unknown'}));await expect(h.client.recover()).rejects.toThrow('still unknown');expect((await h.client.pending())?.commandId).toBe(id(9));});
it('does not send when browser durable storage fails',async()=>{const h=await fixture();h.slots.compareAndSet=async()=>false;await expect(h.client.save(h.c,h.state)).rejects.toThrow();expect(h.request).not.toHaveBeenCalled();});
it('does not consume the old pointer after an account switch',async()=>{const h=await fixture();h.request.mockImplementationOnce(async()=>{activateSessionScope({...session,user:{...session.user,id:id(20)},csrfToken:'new'});return h.receipt();});await expect(h.client.save(h.c,h.state)).rejects.toThrow();expect([...h.values.values()][0]).toContain(id(9));});
it('rejects a same-entity DTO for another script than the original queried ID',async()=>{const h=await fixture();h.request.mockResolvedValueOnce({project:{id:scope.projectId,branchId:scope.branchId},scripts:[{id:id(6),entityId:scope.entityId}]}).mockResolvedValueOnce({...h.c,scriptId:id(99)});await expect(h.client.read()).rejects.toThrow('原剧本文档');expect(h.request).toHaveBeenCalledTimes(2);});

it('rebinds anchors to the current block text and lists missing blocks honestly', async () => {
  const c = context();
  const anchor = await storyBlockAnchor(c, id(7));
  const gone = id(70);
  const stale = { ...anchor, blockId: gone, blockSha256: 'b'.repeat(64), quote: '旧正文', sha256: 'b'.repeat(64) };
  c.document.blocks[0] = { ...c.document.blocks[0], text: '🙂母亲又来了。', contentRevision: 2 };
  c.revision = 2;
  const state = {
    ...emptyStoryState(),
    facts: [{ id: id(8), claim: '母亲来过', evidence: [anchor, stale] }],
    knowledge: [{ id: id(9), factId: id(8), subjectKind: 'audience' as const, state: 'known' as const, acquiredAt: anchor, uses: [stale] }],
    obligations: [{ id: id(10), promise: '会回来', setup: [anchor], payoffPlan: '', payoff: [], disposition: 'tracking' as const, reason: '' }],
  };
  const result = await rebindStoryStateAnchors(state, c);
  expect(result.missingBlockIds).toEqual([gone]);
  expect(result.rebound).toBeGreaterThan(0);
  expect(result.state.facts[0].evidence[0].quote).toBe('🙂母亲又来了。');
  expect(result.state.facts[0].evidence[0].scriptRevision).toBe(2);
  expect(result.state.facts[0].evidence[1].blockId).toBe(gone);
  expect(result.state.facts[0].evidence[1].quote).toBe('旧正文');
  expect(storyStateStaleConfirmNotice(result)).toContain('原文块已不在当前稿');
  expect(storyStateStaleConfirmNotice({ rebound: 2, missingBlockIds: [] })).toContain('重绑原文依据');
  expect(storyStateStaleConfirmNotice({ rebound: 0, missingBlockIds: [] })).toContain('已与草稿一致');
});
