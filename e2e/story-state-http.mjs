import fs from 'node:fs/promises';
import path from 'node:path';
import {fileURLToPath} from 'node:url';
import {build} from 'vite';
import react from '@vitejs/plugin-react';
import {chromium} from 'playwright';
const root=fileURLToPath(new URL('..',import.meta.url)),input=JSON.parse(await new Promise(resolve=>{let raw='';process.stdin.setEncoding('utf8');process.stdin.on('data',v=>raw+=v);process.stdin.on('end',()=>resolve(raw));}));
if(input.action==='build'){
  await build({configFile:false,envDir:false,root,plugins:[react()],resolve:{alias:{'@':path.join(root,'web')}},logLevel:'error',define:{'import.meta.env.VITE_ORAFO_DEV_AUTO_LOGIN':'"false"'},build:{outDir:input.directory,emptyOutDir:false,rollupOptions:{input:path.join(root,'e2e/story-state-http.html')}}});
  await fs.copyFile(path.join(input.directory,'e2e/story-state-http.html'),path.join(input.directory,'index.html'));
  process.stdout.write('story-state browser bundle built\n');
}else{
  const browser=await chromium.launch({...(process.platform==='win32'?{channel:'msedge'}:{}),headless:true});
  let page;const errors=[];
  try{
    const context=await browser.newContext({viewport:{width:1440,height:1000}});
    await context.addCookies([{name:input.cookie.name,value:input.cookie.value,url:input.baseURL,httpOnly:true,sameSite:'Lax'}]);
    await context.addInitScript(config=>{window.__STORY_STATE_TEST__=config;},{session:input.session,scope:input.scope});
    page=await context.newPage();page.on('pageerror',e=>errors.push(e.message));
    await page.goto(input.baseURL);await page.getByRole('button',{name:'故事状态',exact:true}).click();
    await page.getByLabel('事实内容',{exact:true}).fill('母亲来过');await page.getByLabel('事实依据',{exact:true}).selectOption(input.blocks[1]);await page.getByRole('button',{name:'加入本机草稿',exact:true}).click();
    await page.getByLabel('条目类型',{exact:true}).selectOption('knowledge');await page.getByLabel('对应事实',{exact:true}).selectOption({label:'母亲来过'});await page.getByLabel('知情或信念变化依据',{exact:true}).selectOption(input.blocks[1]);await page.getByLabel('使用这条信息的正文',{exact:true}).selectOption(input.blocks[0]);await page.getByLabel('知情故事时点',{exact:true}).fill('2');await page.getByLabel('使用故事时点',{exact:true}).fill('1');await page.getByRole('button',{name:'加入本机草稿',exact:true}).click();
    await page.getByRole('button',{name:'保存故事状态到工程',exact:true}).click();await page.getByText('故事状态已保存，正文没有改写。',{exact:true}).waitFor();await page.getByText('这里已使用信息，却早于所登记的知情或揭示位置',{exact:true}).waitFor();
    // A partially written second entry must survive reload and cannot be silently
    // cleared by saving other completed state rows.
    await page.getByLabel('条目类型',{exact:true}).selectOption('fact');await page.getByLabel('事实内容',{exact:true}).fill('尚未加入的半条草稿');
    if(await page.getByRole('button',{name:'保存故事状态到工程',exact:true}).isEnabled())throw new Error('unfinished form allowed save');
    await page.reload();await page.getByRole('button',{name:'故事状态',exact:true}).click();await page.getByLabel('事实内容',{exact:true}).waitFor();
    if(await page.getByLabel('事实内容',{exact:true}).inputValue()!=='尚未加入的半条草稿')throw new Error('unfinished form lost on reload');
    await page.getByRole('button',{name:'取消这项编辑',exact:true}).click();
    for(const width of [1440,390,320]){await page.setViewportSize({width,height:1000});await page.screenshot({path:path.join(input.directory,`story-state-${width}.png`),fullPage:true});const over=await page.evaluate(()=>{const d=document.querySelector('.story-state-dialog');return d&&d.scrollWidth>d.clientWidth+2;});if(over)throw new Error(`dialog overflow ${width}`);}
    if(errors.length)throw new Error(errors.join('\n'));
    process.stdout.write('actual browser -> native HTTP/PG -> original save -> reload/draft and 1440/390/320 passed\n');
  }catch(error){
    if(page&&!page.isClosed()){
      await Promise.allSettled([
        page.screenshot({path:path.join(input.directory,'story-state-failure.png'),fullPage:true}),
        page.content().then(html=>fs.writeFile(path.join(input.directory,'story-state-failure.html'),html)),
        page.evaluate(()=>({url:location.origin+location.pathname,controls:Array.from(document.querySelectorAll('input,select,textarea')).map(v=>({tag:v.tagName,ariaLabel:v.getAttribute('aria-label'),label:v.closest('label')?.textContent,disabled:v.disabled})),alerts:Array.from(document.querySelectorAll('[role=alert],[role=status]')).map(v=>v.textContent)})).then(dom=>fs.writeFile(path.join(input.directory,'story-state-failure.json'),JSON.stringify({error:String(error),pageErrors:errors,dom},null,2))),
      ]);
    }
    throw error;
  }finally{await browser.close();}
}
