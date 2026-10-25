import {writeFile} from 'node:fs/promises';
import {expect,test} from '@playwright/test';
import {evidence,prepare,recordLedger} from './help-test-fixtures';

test.afterEach(recordLedger);
const original='顶栏核查保持这条未发送指令🙂';
for(const width of [1280,390,320])test(`canvas actions remain reachable by keyboard at ${width}`,async({page})=>{
 await page.setViewportSize({width,height:840});
 const state=await prepare(page,{project:true,savedDraft:original});
 const header=page.locator('.workspace-header'),actions=header.locator('.canvas-top-actions');
 await expect(header).toBeVisible();
 const records=[];
 for(const mode of ['故事板','工作流']){
  await page.getByRole('tab',{name:mode,exact:true}).click();
  const field=page.getByRole('textbox',{name:'给创作助手的要求',exact:true});
  await expect(field).toHaveValue(original);
  const controls=actions.locator('button:not([disabled]),[role="combobox"]:not([disabled])');
  const visible=[];
  for(const control of await controls.all())if(await control.isVisible())visible.push(control);
  expect(visible.length).toBeGreaterThan(3);
  await visible[0].focus();
  const focusRecords=[];
  for(let n=0;n<visible.length;n++){
   const control=visible[n];
   await expect(control).toBeFocused();
   await expect.poll(async()=>{
    const b=await control.boundingBox(),rail=await actions.boundingBox();
    return!!b&&!!rail&&b.x>=rail.x-.5&&b.x+b.width<=rail.x+rail.width+.5;
   }).toBe(true);
   const box=await control.boundingBox();expect(box).not.toBeNull();
   expect(box!.x).toBeGreaterThanOrEqual(0);expect(box!.x+box!.width).toBeLessThanOrEqual(width);
   const hit=await control.evaluate(element=>{const r=element.getBoundingClientRect(),hit=document.elementFromPoint(r.x+r.width/2,r.y+r.height/2);return!!hit&&element.contains(hit);});
   expect(hit).toBe(true);
   if(width<=390){expect(box!.width).toBeGreaterThanOrEqual(44);expect(box!.height).toBeGreaterThanOrEqual(44);}
   const focus=await control.evaluate(element=>{const style=getComputedStyle(element);return{visible:element.matches(':focus-visible'),width:parseFloat(style.outlineWidth)||0,offset:parseFloat(style.outlineOffset)||0};});
   if(width<=390&&focus.visible){
    const rail=await actions.boundingBox();expect(rail).not.toBeNull();
    const outside=Math.max(0,focus.width+focus.offset);
    expect(box!.y-outside).toBeGreaterThanOrEqual(rail!.y-.5);
    expect(box!.y+box!.height+outside).toBeLessThanOrEqual(rail!.y+rail!.height+.5);
   }
   focusRecords.push({label:await control.getAttribute('aria-label'),box,focus});
   if(n+1<visible.length)await page.keyboard.press('Tab');
  }
  const geometry=await header.evaluate(element=>{
   const r=element.getBoundingClientRect(),a=element.querySelector('.canvas-top-actions')!,ar=a.getBoundingClientRect();
   const project=element.querySelector('.canvas-project-bar')!.getBoundingClientRect();
   return{documentWidth:document.documentElement.scrollWidth,header:{left:r.left,right:r.right},actions:{left:ar.left,right:ar.right,width:a.clientWidth,scrollWidth:a.scrollWidth,scrollLeft:a.scrollLeft},project:{left:project.left,right:project.right}};
  });
  expect(geometry.documentWidth).toBeLessThanOrEqual(width);
  for(const bounds of [geometry.header,geometry.actions,geometry.project]){expect(bounds.left).toBeGreaterThanOrEqual(0);expect(bounds.right).toBeLessThanOrEqual(width);}
  if(geometry.actions.scrollWidth>geometry.actions.width+1)expect(geometry.actions.scrollLeft).toBeGreaterThan(0);
  records.push({mode,geometry,focusRecords});
  await page.screenshot({path:`${evidence}/header-${width}-${mode==='故事板'?'storyboard':'workflow'}-last-focus.png`});
 }
 await writeFile(`${evidence}/header-${width}.json`,JSON.stringify({records,ledger:state.ledger},null,2));
 expect(state.ledger.writes).toEqual([]);expect(state.ledger.unhandled).toEqual([]);expect(state.ledger.pageErrors).toEqual([]);
});
