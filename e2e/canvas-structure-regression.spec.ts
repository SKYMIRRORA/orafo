import { expect,test } from '@playwright/test';
import { prepare } from './help-test-fixtures';
import { canvasStructureStressSnapshot } from './canvas-structure-stress.fixture';
test.setTimeout(45000);
test('render indexes retain script protection, multi-selection, linked roles and all displayed structure',async({page})=>{
 const draft='结构回归仍保留这份未发送要求。';const {snapshot,ledger}=await prepare(page,{project:true,savedDraft:draft,snapshot:canvasStructureStressSnapshot()});const original=JSON.stringify(snapshot);await page.getByRole('tab',{name:'工作流',exact:true}).click();
 // Locate through the real finder, then use the card's native keyboard menu.
 // Offscreen cards are not force-clicked or moved to make the test pass.
 await page.keyboard.press('Control+f');const finder=page.getByRole('dialog',{name:'查找画布节点',exact:true});await finder.getByRole('textbox',{name:'节点名称或描述',exact:true}).fill('原剧本');await finder.getByRole('option').first().click();
 const script=page.locator('.graph-script[data-node]').first();await script.focus();await page.keyboard.press('Shift+F10');await expect(page.getByRole('menuitem',{name:/^删除/})).toBeDisabled();await page.keyboard.press('Escape');await page.keyboard.press('Escape');
 const targets=await page.locator('.graph-node:not(.graph-script) .node-name strong').evaluateAll(elements=>elements.map(element=>{const r=element.getBoundingClientRect(),id=element.closest<HTMLElement>('[data-node]')!.dataset.node!;return {id,x:r.x+Math.min(r.width,100)/2,y:r.y+r.height/2};}).filter(p=>p.x>20&&p.y>100&&p.x<innerWidth-25&&p.y<innerHeight-45&&document.elementFromPoint(p.x,p.y)?.closest<HTMLElement>('[data-node]')?.dataset.node===p.id).slice(0,2));expect(targets).toHaveLength(2);
 await page.mouse.click(targets[0].x,targets[0].y);await page.keyboard.down('Shift');await page.mouse.click(targets[1].x,targets[1].y);await page.keyboard.up('Shift');await expect(page.locator('.graph-node.free-node-selected')).toHaveCount(1);await expect(page.locator('.graph-node.is-picked')).toHaveCount(1);await page.locator(`[data-node="${targets[1].id}"]`).focus();await page.keyboard.press('Shift+F10');await expect(page.getByRole('menuitem',{name:/^删除 2 个节点/})).toBeEnabled();await page.keyboard.press('Escape');
 await expect(page.locator('.graph-shot').first().locator('.node-links > i')).toHaveCount(3);
 await expect(page.locator('.graph-node[data-node]')).toHaveCount(200);await expect(page.locator('svg.graph-edges > path')).toHaveCount(500);await expect(page.getByRole('textbox',{name:'给创作助手的要求',exact:true})).toHaveValue(draft);expect(JSON.stringify(snapshot)).toBe(original);expect(ledger.writes).toEqual([]);expect(ledger.unhandled).toEqual([]);expect(ledger.pageErrors).toEqual([]);
});
