import { describe, expect, it } from 'vitest';
import { parseSkillFavorites, skillFavoritesKey } from './skill-favorites';
describe('scoped skill favorites', () => {
 it('does not collide across identities or delimiter-shaped IDs', () => {
  const keys = [skillFavoritesKey('w','u'), skillFavoritesKey('w','v'), skillFavoritesKey('x','u'), skillFavoritesKey('a:b','c'), skillFavoritesKey('a','b:c')];
  expect(new Set(keys).size).toBe(keys.length);
 });
 it('rejects damaged records so a reader cannot silently overwrite them with empty data', () => {
  expect(()=>parseSkillFavorites('{bad',[])).toThrow();
  expect(()=>parseSkillFavorites('{"x":1}',[])).toThrow();
  expect(()=>parseSkillFavorites('["a",7]',['a'])).toThrow();
 });
 it('normalizes only known IDs and leaves the caller-owned legacy source untouched', () => {
  const raw='["a","a","deleted"]';expect(parseSkillFavorites(raw,['a'])).toEqual(['a']);expect(raw).toBe('["a","a","deleted"]');
 });
});
