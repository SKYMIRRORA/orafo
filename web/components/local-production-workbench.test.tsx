import { beforeEach, expect, it, vi } from 'vitest';
import { renderToStaticMarkup } from 'react-dom/server';
import { activateSessionScope, clearSessionScope } from '@/lib/orafo/session-scope';
import type { Session, Snapshot } from '@/lib/orafo/types';
import type { CacheScope } from '@/lib/orafo/cache/scope';
import { LocalProductionWorkbench } from './local-production-workbench';

const id=(n:number)=>`20000000-0000-4000-8000-${n.toString(16).padStart(12,'0')}`;
const scope:CacheScope={schemaVersion:1,authorityId:id(90),dataEpoch:'1',accessEpoch:'1',workspaceId:id(1),actorId:id(2),serverTime:'2026-10-27T00:00:00Z'};
let session:Session={user:{id:id(2),name:'test-owner',role:'owner'},workspace:{id:id(1),name:'test-workspace',role:'owner'},role:'owner',csrfToken:'not-a-real-credential'};
const snapshot={project:{id:id(3),branchId:id(4),name:'本地验收',kind:'agent',revision:1,updatedAt:'2026-10-27T00:00:00Z'},brief:{id:id(9),revision:1,goal:'已有目标'},boardItems:[{id:id(10),entityId:id(5),x:0,y:0,revision:1},{id:id(11),entityId:id(6),x:0,y:200,revision:1}],relations:[],entities:[{id:id(5),revision:2,type:'design',title:'文本节点 1',content:'已有完整文稿'},{id:id(6),revision:1,type:'shot',title:'镜头'}],takes:[{id:id(7),entityId:id(6),assetId:id(8),revision:1,selected:false}],assets:[{id:id(8),mimeType:'image/png',sha256:'a'.repeat(64),name:'原图.png'}]} as unknown as Snapshot;
let draft={noteId:id(5),takeId:id(7),planId:''};
vi.mock('@/components/auth-gate',()=>({useSession:()=>({session})}));
vi.mock('@/components/editor-draft-status',()=>({EditorDraftStatus:()=>null}));
vi.mock('@/components/assistant/execution-workbench',()=>({executionState:(state:string)=>state}));
vi.mock('@/lib/orafo/use-execution-form-draft',()=>({useExecutionFormDraft:()=>({value:draft,set:vi.fn(),root:{current:null},snapshot:{},restore:vi.fn(),positionError:null})}));
beforeEach(()=>{clearSessionScope();session={...session,user:{...session.user,id:id(2)}};activateSessionScope(session);draft={noteId:id(5),takeId:id(7),planId:''};});
const render=(extra:Record<string,unknown>={})=>renderToStaticMarkup(<LocalProductionWorkbench verified={scope} project={{projectId:id(3),branchId:id(4)}} snapshot={snapshot} canWrite visible onClose={()=>{}} onChanged={async()=>{}} {...extra}/>);

it('labels the deterministic path and requires a fresh explicit start confirmation',()=>{
  const html=render();expect(html).toContain('整理文稿与检查素材');expect(html).toContain('两项都是本地工具，不调用模型');expect(html).toContain('服务端会在启动事务中固定实际版本');expect(html).toMatch(/<button[^>]*disabled=""[^>]*>开始整理与检查<\/button>/);expect(html).toContain('确认启动两项本地工具');expect(html).not.toContain('确认并运行此岗位');
});
it('keeps read-only roles from starting and does not turn a membership tier into an execution permission',()=>{const html=render({canWrite:false});expect(html).toContain('当前角色只能读取原结果');expect(html).toMatch(/<select[^>]*aria-label="本地工具文稿"[^>]*disabled=""/);expect(html).toMatch(/<button[^>]*disabled=""[^>]*>开始整理与检查<\/button>/);});
it('missing real sources produces an actionable empty state rather than sample artifacts',()=>{const html=render({snapshot:{...snapshot,entities:[],takes:[],assets:[]}});expect(html).toContain('需要工程中已保存的文稿和真实 PNG 候选');expect(html).not.toContain('实际文稿候选全文');expect(html).not.toContain('签收这一项候选');});
it('a foreign active identity receives no private source controls or result body',()=>{activateSessionScope({...session,user:{...session.user,id:id(33)},csrfToken:'new-user'});const html=render();expect(html).toContain('账号或工程范围已变化');expect(html).not.toContain('文本节点 1');expect(html).not.toContain('原图.png');});
it('the local panel is hidden outside its tab until explicitly opened or pending recovery exists',()=>{const html=render({visible:false});expect(html).toMatch(/<section[^>]*aria-label="文稿与素材本地工具"[^>]*hidden=""/);});
it('offers the actual plain design text node without presenting arbitrary image boards as prose',()=>{const html=render();expect(html).toContain('文本节点 1');expect(html).toContain('添加文本节点');const imageBoard={...snapshot,entities:snapshot.entities.map(row=>row.id===id(5)?{...row,title:'海报版面'}:row)};const rejected=render({snapshot:imageBoard});expect(rejected).not.toContain('<option value="'+id(5)+'"');});
