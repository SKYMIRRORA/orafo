import {describe,it,expect} from 'vitest';
import {listPage,selectPage,searchWords} from './workspace-list';
describe('workspace large lists',()=>{
 it('clamps a page after filters without mutating the original list',()=>{const items=Array.from({length:101},(_,i)=>i);expect(listPage(items,9).items).toEqual([100]);expect(listPage([],9).current).toBe(1);expect(items).toHaveLength(101)});
 it('selects and deselects only the explicit page, preserving hidden selections and the batch limit',()=>{expect(selectPage(['hidden','a'],['a','b'],true)).toEqual(['hidden','a','b']);expect(selectPage(['hidden','a'],['a','b'],false)).toEqual(['hidden']);expect(selectPage(['a'],['b','c'],true,2)).toEqual(['a','b'])});
 it('matches all query words across metadata',()=>{expect(searchWords('海边 人物参考 版本二','人物 海边')).toBe(true);expect(searchWords('海边 人物','人物 室内')).toBe(false)});
});
