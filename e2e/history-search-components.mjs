import {chromium} from '@playwright/test';
import fs from 'node:fs';
import path from 'node:path';
import {fileURLToPath} from 'node:url';
const root=fileURLToPath(new URL('..',import.meta.url));
process.chdir(root);
const target=path.join(root,'web/history-search-fixture'),source=path.join(root,'e2e/fixtures/history-search');
if(fs.existsSync(target))throw new Error('Refuse to overwrite an existing fixture directory: '+target);
const base=process.env.ORAFO_HISTORY_TEST_URL??'http://127.0.0.1:5197';
if(!['127.0.0.1','localhost','[::1]'].includes(new URL(base).hostname))throw new Error('Loopback static fixture origin required');
fs.mkdirSync('.local/history-search',{recursive:true});
fs.mkdirSync(target);for(const name of ['index.html','main.tsx'])fs.copyFileSync(path.join(source,name),path.join(target,name));
let browser;
const report={cases:[],backendNetwork:[],errors:[]};
try{
 browser=await chromium.launch({headless:true,executablePath:process.env.ORAFO_TEST_BROWSER??'C:/Program Files/Google/Chrome/Application/chrome.exe'});
 const context=await browser.newContext({viewport:{width:1280,height:900}});
 await context.route('**/*',route=>{const u=new URL(route.request().url());if(u.pathname.startsWith('/api/')||u.pathname.startsWith('/runtime/')||u.origin!==new URL(base).origin){report.backendNetwork.push(route.request().url());return route.abort()}return route.continue()});
 const page=await context.newPage();page.on('pageerror',e=>report.errors.push(e.message));
 // Chromium's input insertion path respects maxlength, unlike JS assigning
 // value. It simulates pasted text without reading or writing OS clipboard.
 const insert=async(locator,text)=>{await locator.focus();await locator.press('Control+A');await page.keyboard.insertText(text)};
 for(const width of [1280,390,320]){
  await page.setViewportSize({width,height:900});await page.goto(new URL('/history-search-fixture/index.html',base).href);
  await page.waitForFunction(()=>window.__historyFixture?.state?.nodeSelected&&window.__historyFixture?.state?.personalSelected);
  const draft=`原节点输入保持 ${width}🙂`;await page.locator('#node-draft').fill(draft);
  const personal=page.locator('.personal-agent-workspace');const personalDraft=`个人原输入保持 ${width}🙂`;
  await personal.getByRole('textbox',{name:'给个人智能体的请求',exact:true}).fill(personalDraft);
  await page.locator('#node-host').getByRole('button',{name:'历史对话',exact:true}).click();
  await page.locator('.workspace-history-list').getByText('本机旧记录',{exact:true}).waitFor();
  const search=page.getByRole('searchbox',{name:'搜索对话全文',exact:true});await search.fill('慢词');await search.press('Enter');await search.fill('海风');await search.press('Enter');
  await page.waitForFunction(()=>window.__historyFixture.state.nodeQuery==='海风'&&document.querySelector('.workspace-history-list')?.textContent?.includes('正文命中的另一对话'));
  await page.waitForTimeout(700);
  if(!await page.locator('.workspace-history-list').getByText('正文命中的另一对话',{exact:true}).isVisible())throw new Error('late query replaced result');
  if(await page.locator('.workspace-history-list').getByText('本机旧记录',{exact:true}).count())throw new Error('unpersisted local legacy topic was claimed as a server search match');
  const before=await page.evaluate(()=>window.__historyFixture);
  if(before.parentSubmits!==0||before.state.nodeSelected!=='11111111-1111-4111-8111-000000000004'||await page.locator('#node-draft').inputValue()!==draft)throw new Error('search submitted parent form or changed current draft/selection');
  if(await page.evaluate(()=>document.documentElement.scrollWidth>innerWidth))throw new Error('horizontal overflow at '+width);
  await search.fill('🌊'.repeat(200));await search.press('Enter');await page.waitForFunction(()=>window.__historyFixture.state.nodeQuery==='🌊'.repeat(200));
  const requestCount=await page.evaluate(()=>window.__historyFixture.requests.length);
  if(await search.getAttribute('maxlength')!==null)throw new Error('search must not silently truncate Unicode input');
  await search.evaluate(input=>input.setAttribute('maxlength','400'));
  await insert(search,'🌊'.repeat(201));
  if(await search.inputValue()!=='🌊'.repeat(200))throw new Error('negative control did not reproduce browser UTF16 maxlength truncation');
  await search.evaluate(input=>input.removeAttribute('maxlength'));
  await insert(search,'🌊'.repeat(201));await search.press('Enter');await page.getByRole('alert').getByText(/最多 200 字/).waitFor();
  if(await search.inputValue()!=='🌊'.repeat(201)||await page.evaluate(()=>window.__historyFixture.requests.length)!==requestCount)throw new Error('overlong pasted emoji search lost input or sent a request');
  await page.locator('.workspace-history-search').getByRole('button',{name:'清除',exact:true}).click();await page.waitForFunction(()=>window.__historyFixture.state.nodeQuery==='');
  await page.locator('.workspace-history-list').getByText('本机旧记录',{exact:true}).waitFor();
  await page.locator('#node-draft').click();
  const historyButtons=personal.getByRole('button',{name:/历史/});if(await historyButtons.count()!==1)throw new Error('personal history button inventory '+JSON.stringify(await personal.locator('button').evaluateAll(rows=>rows.map(r=>({a:r.getAttribute('aria-label'),t:r.getAttribute('title'),text:r.textContent})))));
  const personalSearch=personal.getByRole('searchbox',{name:'搜索个人对话全文',exact:true});if(!await personalSearch.isVisible())await historyButtons.click();
  await personalSearch.fill('海风');await personalSearch.press('Enter');await page.waitForFunction(()=>window.__historyFixture.state.personalQuery==='海风');
  await personal.locator('.paw-history nav').getByText('正文命中的另一对话',{exact:true}).waitFor();
  await personalSearch.fill('错误');await personalSearch.press('Enter');await personal.getByRole('alert').getByText(/全文搜索暂不可用/).waitFor();
  if(!await personal.locator('.paw-history nav').getByText('正文命中的另一对话',{exact:true}).isVisible())throw new Error('unavailable became empty list');
  await insert(personalSearch,'🌊'.repeat(200));await personalSearch.press('Enter');await page.waitForFunction(()=>window.__historyFixture.state.personalQuery==='🌊'.repeat(200));
  const personalCount=await page.evaluate(()=>window.__historyFixture.requests.length);
  await insert(personalSearch,'🌊'.repeat(201));await personalSearch.press('Enter');await personal.getByRole('alert').getByText(/最多 200 字/).waitFor();
  if(await personalSearch.inputValue()!=='🌊'.repeat(201)||await page.evaluate(()=>window.__historyFixture.requests.length)!==personalCount)throw new Error('personal pasted emoji input was truncated or sent');
  const state=await page.evaluate(()=>window.__historyFixture);
  if(state.parentSubmits||state.state.personalSelected!=='11111111-1111-4111-8111-000000000004'||state.state.personalDraft!==personalDraft||state.requests.some(r=>r.method!=='GET'))throw new Error('history search changed draft, selection or issued a write');
  await page.screenshot({path:`.local/history-search/ui-${width}.png`,fullPage:true});
  report.cases.push({width,parentSubmits:state.parentSubmits,methods:[...new Set(state.requests.map(r=>r.method))],selected:state.state.nodeSelected,personalSelected:state.state.personalSelected,personalDraft:state.state.personalDraft,nodeDraft:await page.locator('#node-draft').inputValue(),searchErrorRetainedList:true,nodeAndPersonalEmoji200:true,keyboardInsertText201EmojiRetainedWithoutRequest:true,oldMaxlength400ActuallyTruncated201To200:true,clipboardAccess:false,overflow:await page.evaluate(()=>document.documentElement.scrollWidth>innerWidth)});
 }
 await context.close();
}finally{await browser?.close();for(const name of ['index.html','main.tsx'])fs.unlinkSync(path.join(target,name));fs.rmdirSync(target);fs.writeFileSync('.local/history-search/ui-receipt.json',JSON.stringify(report,null,2));}
if(report.errors.length||report.backendNetwork.length)throw new Error(JSON.stringify(report));console.log(JSON.stringify(report));
