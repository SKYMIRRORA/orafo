import {expect,test} from '@playwright/test';
import {prepare} from './help-test-fixtures';

test('Skill header clears its back control at the 720px shell breakpoint',async({page},info)=>{
 await page.setViewportSize({width:720,height:900});
 const f=await prepare(page,{savedDraft:'',startPath:'/#skill/story-short'});
 const detail=page.locator('.skill-detail');await expect(detail.getByRole('heading',{level:1})).toBeVisible();
 const geometry=await detail.evaluate(element=>{
  const header=element.querySelector('.skill-head')!,copy=element.querySelector('.skill-head-copy')!,actions=element.querySelector('.skill-head-actions')!,back=element.querySelector('.skill-back')!,title=element.querySelector('h1')!;
  return{display:getComputedStyle(header).display,copyBottom:copy.getBoundingClientRect().bottom,actionsTop:actions.getBoundingClientRect().top,titleLeft:title.getBoundingClientRect().left+parseFloat(getComputedStyle(title).paddingLeft),backRight:back.getBoundingClientRect().right,width:document.documentElement.scrollWidth,viewport:innerWidth};
 });
 expect(geometry.display).toBe('block');expect(geometry.actionsTop).toBeGreaterThanOrEqual(geometry.copyBottom);expect(geometry.titleLeft).toBeGreaterThanOrEqual(geometry.backRight);expect(geometry.width).toBeLessThanOrEqual(geometry.viewport);
 await page.screenshot({path:info.outputPath('skill-header-720.png')});expect(f.ledger.writes).toEqual([]);expect(f.ledger.pageErrors).toEqual([]);expect(f.ledger.unhandled).toEqual([]);
});

test('message heading links remain visible below the sticky reading toolbar',async({page},info)=>{
 const f=await prepare(page,{savedDraft:''});
 const paragraph='这是原消息的完整阅读段落，检查滚动位置不会标记已读或改写正文。';
 const body='## 开始\n\n[跳到后段](#后段)\n\n'+Array(12).fill(paragraph).join('\n\n')+'\n\n## 后段\n\n'+Array(12).fill(paragraph).join('\n\n');
 const message={id:'a0260600-0000-4000-8000-000000000001',kind:'notice',title:'阅读锚点专项原消息',summary:'只读正文与固定工具栏',body,modelId:'',replacementModelId:'',subject:'studio',action:'none',pinned:false,publishedAt:'2026-10-26T00:00:00Z',read:true,revision:1};
 await page.route('**/api/v1/messages',route=>route.fulfill({json:{items:[message],unread:0,truncated:false}}));
 await page.evaluate(()=>{location.hash='messages';});
 await page.locator('.platform-message-row').filter({hasText:message.title}).click();
 const reading=page.locator('.platform-message-reading');
 await reading.getByRole('link',{name:'跳到后段',exact:true}).click();
 const heading=reading.getByRole('heading',{name:'后段',exact:true});await expect(heading).toBeVisible();
 const target=await heading.boundingBox(),toolbar=await reading.locator('.platform-message-reading-toolbar').boundingBox();
 expect(target).not.toBeNull();expect(toolbar).not.toBeNull();expect(target!.y).toBeGreaterThanOrEqual(toolbar!.y+toolbar!.height);
 await page.screenshot({path:info.outputPath('message-anchor-clearance.png')});expect(f.ledger.writes).toEqual([]);expect(f.ledger.pageErrors).toEqual([]);expect(f.ledger.unhandled).toEqual([]);
});
