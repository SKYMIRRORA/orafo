import { describe, expect, it } from 'vitest';
import { exportDimensions, filmProductionNextStep, findDocumentMatches, indexedTitleMatches, matchesEpisodeState, recentProjectsWithoutResume } from './creation-page-navigation';

describe('read-only creation page navigation', () => {
 it('locates literal text with raw UTF-16 offsets across mixed newlines and emoji', () => {
  const text = '🎬开场\r\n她说 A+B。\r她说 A+B。\n尾声';
  const before = text;
  const matches = findDocumentMatches(text, 'a+b');
  expect(matches.map(match => text.slice(match.start,match.end))).toEqual(['A+B','A+B']);
  expect(matches.map(match => match.line)).toEqual([1,2]);
  expect(findDocumentMatches(text,'🎬')[0]).toEqual({ start:0,end:2,line:0 });
  expect(findDocumentMatches(text,'[')).toEqual([]);
  expect(findDocumentMatches(text,'')).toEqual([]);
  expect(text).toBe(before);
 });
 it('preserves original offsets for Unicode case matches whose lowercase length differs', () => {
  const text = 'İ开头\r\nKeep\nKEEP';
  expect(findDocumentMatches(text,'keep')).toEqual([{ start:5,end:9,line:1 },{ start:10,end:14,line:2 }]);
 });
 it('uses displayed directory ordinals without matching unintended hundreds', () => {
  expect(indexedTitleMatches('午夜来信', 99, '100')).toBe(true);
  expect(indexedTitleMatches('午夜来信', 999, '100')).toBe(false);
  expect(indexedTitleMatches('午夜来信', 5, ' 来信 ')).toBe(true);
 });
 it('keeps unavailable saved episodes separate from unwritten episodes', () => {
  const unavailable = { body:'',projectId:'original-child',documentStatus:'unavailable' };
  expect(matchesEpisodeState(unavailable,'unwritten')).toBe(false);
  expect(matchesEpisodeState(unavailable,'unavailable')).toBe(true);
  expect(matchesEpisodeState(unavailable,'written')).toBe(false);
  expect(matchesEpisodeState(unavailable,'handoff')).toBe(true);
  expect(matchesEpisodeState(undefined,'unwritten')).toBe(true);
  expect(matchesEpisodeState({body:'已保存稿'},'written')).toBe(true);
 });
 it('deduplicates resume projects before taking recent projects without mutating their order', () => {
  const original = [{id:'a',updatedAt:1},{id:'b',updatedAt:3},{id:'c',updatedAt:2}];
  expect(recentProjectsWithoutResume(original,['b'],1)).toEqual([{id:'c',updatedAt:2}]);
  expect(original.map(row=>row.id)).toEqual(['a','b','c']);
 });
 it('reports the existing even-sized export output for wide and portrait ratios', () => {
  expect(exportDimensions('16:9')).toEqual({width:1920,height:1080});
  expect(exportDimensions('9:16')).toEqual({width:1080,height:1920});
  expect(exportDimensions('2.35:1')).toEqual({width:2538,height:1080});
  for (const ratio of ['0:1','-1:2','Infinity:1','NaN:1']) expect(exportDimensions(ratio)).toEqual({width:1920,height:1080});
 });
 it('keeps plan and original-run recovery ahead of candidate adoption in the displayed next step', () => {
  const ready = { candidates:[{takeId:'candidate'}] };
  expect(filmProductionNextStep([ready],true).stage).toBe('plan');
  expect(filmProductionNextStep([{...ready,unknownRunId:'original'}],false).stage).toBe('recover');
  expect(filmProductionNextStep([ready],false).stage).toBe('review');
  expect(filmProductionNextStep([{adoptedTakeId:'candidate',candidates:[{takeId:'candidate'}]}],false).stage).toBe('timeline');
  expect(filmProductionNextStep([{candidates:[{takeId:'rejected',imageReview:'rejected'}]}],false).stage).toBe('generate');
 });
});
