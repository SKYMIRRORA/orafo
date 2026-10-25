import { expect,test,type Page } from '@playwright/test';
import { ids,prepare,recordLedger } from './help-test-fixtures';

const topicA='df771621-2095-423a-a101-014c96b71a11',topicB='df771621-2095-423a-a101-014c96b71a12';
const textA='甲节点原旧话题，不能出现在别的节点。',textB='乙节点原旧话题，只属于乙节点。',draftC='丙节点原未发送要求，不接甲节点的旧话题范围。';
test.afterEach(recordLedger);
const assistant=(page:Page)=>page.getByRole('complementary',{name:'创作助手',exact:true});
async function setup(page:Page){return prepare(page,{project:true,savedDraft:scope=>scope.targetObjectId===ids.shot3&&!scope.threadId?draftC:'原范围未发送要求',mutateSnapshot(snapshot){
 const story=snapshot.entities.find(entity=>entity.id===ids.story)!;
 story.content=JSON.stringify({format:'orafo-script-v1',text:'原剧本',messages:[],studio:{mode:'general',section:'outline',issues:[],canvasStarted:true,onCanvas:true,conversationHeads:{[ids.shot1]:{id:topicA,updatedAt:1792886400000},[ids.shot2]:{id:topicB,updatedAt:1792886400000}},nodeSessions:{[ids.shot1]:{messages:[{role:'user',text:textA}],issues:[]},[ids.shot2]:{messages:[{role:'user',text:textB}],issues:[]}}}});story.revision++;
 for(const [id,title]of[[ids.shot1,'甲节点'],[ids.shot2,'乙节点'],[ids.shot3,'丙节点']])snapshot.entities.find(entity=>entity.id===id)!.title=title;
 for(const [n,item]of snapshot.boardItems.entries()){const shot=[ids.shot1,ids.shot2,ids.shot3].indexOf(item.entityId);item.x=shot>=0?100+shot*600:100+n*600;item.y=shot>=0?600:80;}
 }});}
async function locate(page:Page,name:string){await page.locator('.graph-node.free-node-selected').first().focus();await page.keyboard.press('Control+f');const finder=page.getByRole('dialog',{name:'查找画布节点',exact:true});await finder.getByRole('textbox',{name:'节点名称或描述',exact:true}).fill(name);await finder.getByRole('option').first().click();}
async function explicitA(page:Page){await assistant(page).getByRole('button',{name:'历史对话',exact:true}).click();await page.locator('.workspace-history-item').filter({hasText:textA}).click();await expect(assistant(page).getByText(textA,{exact:true})).toBeVisible();await expect(assistant(page).getByRole('textbox',{name:'给创作助手的要求',exact:true})).toHaveAttribute('data-draft-field',`assistant-input-legacy:${topicA}`);}

test('explicit legacy selection follows its exact target when native canvas selection changes',async({page})=>{
 const {ledger}=await setup(page);await page.getByRole('tab',{name:'工作流',exact:true}).click();
 // Keep B in the real viewport, then explicitly reopen A through history. That
 // action changes selection without moving the camera. The next native title
 // click therefore exercises beginNode rather than a forced offscreen click.
 await locate(page,'乙节点');await explicitA(page);const b=page.locator(`[data-node="${ids.shot2}"] .node-name strong`);await b.click();await expect(page.locator(`[data-node="${ids.shot2}"].free-node-selected`)).toHaveCount(1);
 await expect(assistant(page).getByText(textA,{exact:true})).toHaveCount(0);await expect(assistant(page).getByText(textB,{exact:true})).toBeVisible();await expect(assistant(page).getByRole('textbox',{name:'给创作助手的要求',exact:true})).toHaveAttribute('data-draft-field',`assistant-input-legacy:${topicB}`);
 await locate(page,'丙节点');await explicitA(page);await page.locator(`[data-node="${ids.shot3}"] .node-name strong`).click();const input=assistant(page).getByRole('textbox',{name:'给创作助手的要求',exact:true});await expect(assistant(page).getByText(textA,{exact:true})).toHaveCount(0);await expect(input).toHaveValue(draftC);await expect(input).toBeEnabled();expect(ledger.writes).toEqual([]);expect(ledger.unhandled).toEqual([]);expect(ledger.pageErrors).toEqual([]);
});

test('a deleted-target server history retains its detached read-only transcript',async({page})=>{
 const {ledger,snapshot}=await setup(page),thread='df771621-2095-423a-a101-014c96b71a13',missing='df771621-2095-423a-a101-014c96b71a14',notice='原节点已删除，这条历史不能借当前节点编辑或发送。';expect(snapshot.entities.some(entity=>entity.id===missing)).toBe(false);
 const head={id:thread,workspaceId:'be5a394e-780c-4c2a-b8c1-c96ddf2b9459',projectId:ids.project,branchId:ids.branch,targetObjectId:missing,targetKind:'shot',targetTitle:'已删除原节点',title:'孤立历史回执',headOrder:'1',sourceAvailable:false,readOnly:true,coverage:'complete',createdAt:'2026-10-25T00:00:00Z',updatedAt:'2026-10-25T00:00:00Z'};
 await page.route('**/api/v1/runtime/node-conversations**',route=>{const request=route.request(),url=new URL(request.url());if(request.method()!=='GET')return route.fallback();if(url.pathname==='/api/v1/runtime/node-conversations')return route.fulfill({json:{q:url.searchParams.get('q')??'',conversations:[head],nextCursor:null}});if(url.pathname===`/api/v1/runtime/node-conversations/${thread}`)return route.fulfill({json:{conversation:head,turns:[{id:'df771621-2095-423a-a101-014c96b71a15',conversationId:thread,historyOrder:'1',kind:'client_notice',instruction:'',createdAt:head.createdAt,notice:{kind:'general_prerequisite',text:notice,issues:[]}}],olderCursor:null}});return route.fallback();});
 await page.reload();await page.getByRole('tab',{name:'工作流',exact:true}).click();await explicitA(page);await assistant(page).getByRole('button',{name:'历史对话',exact:true}).click();await page.locator('.workspace-history-item').filter({hasText:'孤立历史回执'}).click();const readOnly=page.getByRole('region',{name:'原节点只读对话',exact:true});await expect(readOnly).toBeVisible();await expect(readOnly.getByText(notice,{exact:true})).toBeVisible();await expect(readOnly.getByRole('textbox')).toHaveCount(0);await expect(readOnly.getByRole('button',{name:'发送',exact:true})).toHaveCount(0);expect(ledger.writes).toEqual([]);expect(ledger.unhandled).toEqual([]);expect(ledger.pageErrors).toEqual([]);
});
