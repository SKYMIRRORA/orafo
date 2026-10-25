import { chromium } from 'playwright-core';
const count=Number(process.env.ORAFO_WEB_CHUNKS);
if(!Number.isInteger(count)||count<1||count>200)throw Error('invalid frozen input');
let encoded='';for(let i=0;i<count;i++)encoded+=process.env[`ORAFO_WEB_${i}`]??'';
const html=Buffer.from(encoded,'base64').toString('utf8');
for(const key of Object.keys(process.env))if(key.startsWith('ORAFO_WEB_'))delete process.env[key];
if(Buffer.byteLength(html)>1048576)throw Error('input limit');
const browser=await chromium.launch({headless:true,chromiumSandbox:false,args:['--disable-dev-shm-usage','--disable-background-networking','--disable-component-update','--disable-sync','--no-first-run']});
try {
 const context=await browser.newContext({javaScriptEnabled:false,offline:true,viewport:{width:1280,height:800},serviceWorkers:'block',acceptDownloads:false});
 let blocked=0;await context.route('**/*',route=>{blocked++;return route.abort('blockedbyclient');});
 const page=await context.newPage();
 await page.setContent(html,{waitUntil:'domcontentloaded',timeout:10000});
 const result=await page.evaluate(()=>({title:document.title,text:document.body?.innerText??'',dom:document.documentElement.outerHTML}));
 const raw=Buffer.from(result.text),text=raw.subarray(0,65536).toString('utf8').replace(/\uFFFD$/,'');
 const png=await page.screenshot({type:'png',fullPage:false,timeout:10000});
 if(Buffer.byteLength(result.dom)>2097152)throw Error('DOM limit');
 console.log(JSON.stringify({title:result.title.slice(0,512),dom:result.dom,text,textDroppedBytes:Math.max(0,raw.length-Buffer.byteLength(text)),png:png.toString('base64'),javascriptEnabled:false,subresourceRequests:blocked}));
 await context.close();
} finally {await browser.close();}
