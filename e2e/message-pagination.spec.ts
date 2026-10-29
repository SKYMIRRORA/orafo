import {expect,test,type Page} from '@playwright/test';

const origin='http://127.0.0.1:5446';
const rows=(page:Page)=>page.getByRole('complementary',{name:'消息列表'}).locator('button.platform-message-row');
const violations:string[]=[],errors:string[]=[],writes:{path:string;ids:string[]}[]=[];
test.beforeEach(async({context,page})=>{
 violations.length=0;errors.length=0;writes.length=0;
 page.on('pageerror',e=>errors.push(e.message));
 await context.route('**/*',route=>{
  const request=route.request(),url=new URL(request.url()),path=url.pathname;
  const known=url.origin===origin&&(request.method()==='GET'&&(path==='/'||path==='/e2e/message-pagination.html'||path.startsWith('/assets/')||path==='/__ready'||/^\/__fixture\/(select\/[AB]|stats)$/.test(path)||path==='/api/v1/messages'||path==='/api/v1/messages/manage'||/^\/api\/v1\/messages\/[0-9a-f-]{36}$/.test(path))||request.method()==='POST'&&path==='/api/v1/messages/read');
  if(!known){violations.push(request.method()+' '+request.url());return route.abort();}
  if(request.method()==='POST')writes.push({path,ids:request.postDataJSON().ids});
  return route.continue();
 });
});
test.afterEach(async()=>{expect(violations).toEqual([]);expect(errors).toEqual([]);});
async function open(page:Page){await page.goto('/');await expect(rows(page)).toHaveCount(100);await expect(page.getByRole('button',{name:'继续读取更早消息',exact:true})).toBeEnabled();}
async function loaded(page:Page,count:number){await expect(rows(page)).toHaveCount(count);}

test('real HTTP keyset loads all 225 tied rows, retaining pins and the selected original without read writes',async({page,request})=>{
 const baseline=await(await request.get('/__fixture/stats')).json();await open(page);
 await expect(rows(page).nth(0)).toContainText('A-003');await expect(rows(page).nth(1)).toContainText('A-002');await expect(rows(page).nth(2)).toContainText('A-001');
 await rows(page).filter({hasText:'A-225'}).click();await expect(page.getByRole('heading',{name:'A-225',exact:true})).toBeVisible();
 await page.getByRole('button',{name:'继续读取更早消息',exact:true}).click();await loaded(page,200);
 await expect(page.getByRole('heading',{name:'A-225',exact:true})).toBeVisible();
 await page.getByRole('button',{name:'继续读取更早消息',exact:true}).click();await loaded(page,225);
 const titles=await rows(page).locator('strong').allTextContents();expect(new Set(titles).size).toBe(225);expect(titles.at(-1)).toBe('A-004');
 await expect(page.getByRole('button',{name:'继续读取更早消息',exact:true})).toHaveCount(0);
 expect(writes).toEqual([]);expect((await(await request.get('/__fixture/stats')).json()).readsA).toBe(baseline.readsA);
});

test('searches an older body across the actual authorized range, retaining type/read/status filters',async({page})=>{
 await open(page);await expect(rows(page).filter({hasText:'A-004'})).toHaveCount(0);
 await page.getByRole('textbox',{name:'搜索消息',exact:true}).fill('deep-body-browser-needle');await loaded(page,1);await expect(rows(page)).toContainText('A-004');
 await page.getByRole('group',{name:'消息类型筛选'}).getByRole('button',{name:'上新',exact:true}).click();await loaded(page,0);
 await page.getByRole('group',{name:'消息类型筛选'}).getByRole('button',{name:'公告',exact:true}).click();await loaded(page,1);
 await page.getByRole('button',{name:'只看未读',exact:true}).click();await loaded(page,1);
 await page.getByRole('group',{name:'消息范围'}).getByRole('button',{name:'发布管理',exact:true}).click();await loaded(page,100);
 await page.getByLabel('发布状态',{exact:true}).selectOption('draft');await loaded(page,0);
 expect(writes).toEqual([]);
});

test('continuation failure retains the original page and selection and retries the same real cursor',async({page})=>{
 await open(page);await rows(page).filter({hasText:'A-225'}).click();
 let failed=0;const cursors:string[]=[];
 await page.route('**/api/v1/messages?*',async route=>{const url=new URL(route.request().url());if(url.searchParams.has('cursor')&&failed<2){failed++;cursors.push(url.searchParams.get('cursor')!);await route.abort('connectionreset');}else await route.fallback();});
 await page.getByRole('button',{name:'继续读取更早消息',exact:true}).click();await expect(page.getByRole('alert')).toContainText('已加载');await loaded(page,100);await expect(page.getByRole('heading',{name:'A-225',exact:true})).toBeVisible();
 expect(failed).toBe(2);expect(new Set(cursors).size).toBe(1);
 await page.getByRole('button',{name:'重试读取消息',exact:true}).click();await loaded(page,200);await expect(page.getByRole('heading',{name:'A-225',exact:true})).toBeVisible();expect(writes).toEqual([]);
});

test('loading older records preserves the unsaved local composer input without submitting it',async({page})=>{
 await open(page);await page.getByRole('button',{name:'写消息',exact:true}).click();
 await page.getByRole('textbox',{name:'标题',exact:true}).fill('Unsubmitted original draft');await page.getByRole('textbox',{name:'正文',exact:true}).fill('Private draft\nkeep exact input');
 await page.getByRole('button',{name:'继续读取更早消息',exact:true}).click();await loaded(page,200);
 await expect(page.getByRole('textbox',{name:'标题',exact:true})).toHaveValue('Unsubmitted original draft');await expect(page.getByRole('textbox',{name:'正文',exact:true})).toHaveValue('Private draft\nkeep exact input');expect(writes).toEqual([]);
});

test('an actor/workspace A→B→A retires an already-read delayed A continuation',async({page})=>{
 await open(page);let release!:()=>void,held!:()=>void,delivered!:()=>void;const gate=new Promise<void>(r=>{release=r;}),started=new Promise<void>(r=>{held=r;}),finished=new Promise<void>(r=>{delivered=r;});let intercepted=false;
 await page.route('**/api/v1/messages?*',async route=>{const url=new URL(route.request().url());if(!intercepted&&url.searchParams.has('cursor')){intercepted=true;const real=await route.fetch();held();await gate;await route.fulfill({response:real});delivered();}else await route.fallback();});
 await page.getByRole('button',{name:'继续读取更早消息',exact:true}).click();await started;
 await page.evaluate(()=>window.messagePaginationFixture.select('B'));await loaded(page,4);await expect(rows(page).first()).toContainText('B-003');
 await page.evaluate(()=>window.messagePaginationFixture.select('A'));await loaded(page,100);release();await finished;await page.evaluate(()=>new Promise<void>(resolve=>requestAnimationFrame(()=>requestAnimationFrame(()=>resolve()))));
 await expect(page.getByRole('button',{name:'继续读取更早消息',exact:true})).toBeEnabled();await loaded(page,100);await expect(rows(page).filter({hasText:'B-'})).toHaveCount(0);expect(writes).toEqual([]);
});

test('query A→B→A does not accept the retired first A result',async({page,request})=>{
 await open(page);let release!:()=>void,held!:()=>void,delivered!:()=>void;const gate=new Promise<void>(r=>{release=r;}),started=new Promise<void>(r=>{held=r;}),finished=new Promise<void>(r=>{delivered=r;});let intercepted=false;
 await page.route('**/api/v1/messages?*',async route=>{const url=new URL(route.request().url());if(!intercepted&&url.searchParams.get('q')==='A-004'){intercepted=true;const real=await route.fetch();held();await gate;await route.fulfill({response:real});delivered();}else await route.fallback();});
 const search=page.getByRole('textbox',{name:'搜索消息',exact:true});await search.fill('A-004');await started;
 await search.fill('A-225');await loaded(page,1);await expect(rows(page)).toContainText('A-225');
 expect((await request.post('/__fixture/edit-A-004')).status()).toBe(204);
 await search.fill('A-004');await loaded(page,1);await expect(rows(page)).toContainText('A-004');await rows(page).click();await expect(page.getByText('fresh-query-revision',{exact:true})).toBeVisible();release();await finished;await page.evaluate(()=>new Promise<void>(resolve=>requestAnimationFrame(()=>requestAnimationFrame(()=>resolve()))));
 await expect(search).toHaveValue('A-004');await loaded(page,1);await expect(page.getByText('fresh-query-revision',{exact:true})).toBeVisible();expect(writes).toEqual([]);
});

test('explicit batch read freezes only the loaded 100 identities and respects each real 40-ID limit',async({page,request})=>{
 const first=page.waitForResponse(response=>response.url()===origin+'/api/v1/messages'&&response.request().method()==='GET');
 await open(page);const expectedIDs=((await(await first).json()).items as {id:string}[]).map(item=>item.id);const baseline=await(await request.get('/__fixture/stats')).json();
 let release!:()=>void,held!:()=>void;const gate=new Promise<void>(r=>{release=r;}),started=new Promise<void>(r=>{held=r;});let intercepted=false;
 await page.route('**/api/v1/messages/read',async route=>{if(!intercepted){intercepted=true;held();await gate;}await route.fallback();});
 await page.getByRole('button',{name:'本页已读',exact:true}).click();await started;await expect(page.getByRole('button',{name:'继续读取更早消息',exact:true})).toBeDisabled();release();
 await expect(page.getByRole('button',{name:'刷新消息',exact:true})).toBeEnabled();expect(writes.map(x=>x.ids.length)).toEqual([40,40,20]);expect(writes.flatMap(x=>x.ids)).toEqual(expectedIDs);expect(new Set(expectedIDs).size).toBe(100);
 const after=await(await request.get('/__fixture/stats')).json();expect(after.readsA-baseline.readsA).toBe(100);expect(after.readsB).toBe(baseline.readsB);
 await page.getByRole('button',{name:'继续读取更早消息',exact:true}).click();await loaded(page,200);expect((await(await request.get('/__fixture/stats')).json()).readsA).toBe(after.readsA);
});
