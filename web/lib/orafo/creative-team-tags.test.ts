import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { filterTeamPersonas, filterTeamRecipes, teamPersonaTags, teamRecipeTags } from './creative-team-tags';
import { resourceTagOptions } from './resource-tags';

const catalog = JSON.parse(readFileSync(new URL('../../../backend/internal/creativeteam/catalog.json', import.meta.url), 'utf8')) as {
  personas: { personaId: string; name: string; title: string; purpose: string }[];
};
const personas = catalog.personas.map(row => ({ ...row, definition: { purpose: row.purpose }, available: row.personaId === 'episode_writer' || row.personaId === 'script_reviewer' }));

describe('creative team browsing tags', () => {
  it('covers every reviewed persona with short Chinese uses without changing their execution state', () => {
    expect(personas).toHaveLength(36);
    for (const row of personas) {
      const tags = teamPersonaTags(row.personaId);
      expect(tags.length, row.personaId).toBeGreaterThanOrEqual(2);
      expect(new Set(tags).size).toBe(tags.length);
      expect(tags.every(tag => /^[\u4e00-\u9fff]{2,6}$/.test(tag))).toBe(true);
    }
    const matching = filterTeamPersonas(personas, '', '声音');
    expect(matching.map(row => row.personaId)).toEqual(['sound', 'voice_director', 'music_supervisor']);
    expect(matching.every(row => !row.available && personas.includes(row))).toBe(true);
    expect(teamPersonaTags('future_role')).toEqual([]);
    expect(teamPersonaTags('__proto__')).toEqual([]);
  });

  it('combines tag and every query term across name, purpose and tags', () => {
    expect(filterTeamPersonas(personas, '明镜 审校', '剧本').map(row => row.personaId)).toEqual(['head_writer', 'script_reviewer']);
    expect(filterTeamPersonas(personas, '对白锚点 配音', '声音').map(row => row.personaId)).toEqual(['voice_director']);
    expect(filterTeamPersonas(personas, '  ＥＰＩＳＯＤＥ＿ＷＲＩＴＥＲ   固定大纲 ', '文字创作').map(row => row.personaId)).toEqual(['episode_writer']);
    expect(filterTeamPersonas(personas, '配音', '剧本')).toEqual([]);
    expect(filterTeamPersonas(personas, '', '不存在')).toEqual([]);
    expect(filterTeamPersonas(personas, '', '')).toEqual(personas);
  });

  it('counts uses from the authoritative displayed personas without including unrelated recipes', () => {
    const options = resourceTagOptions(personas.map(row => ({ tags: teamPersonaTags(row.personaId) })));
    expect(options.find(option => option.tag === '剧本')?.count).toBe(3);
    expect(options.find(option => option.tag === '声音')?.count).toBe(3);
  });

  it('covers the eight existing recipe templates and searches descriptions in the tag intersection', () => {
    const ids = ['short_drama', 'narrative_film', 'novel', 'comic', 'audio_story', 'commercial', 'documentary', 'music_video'];
    for (const id of ids) expect(teamRecipeTags(id).length, id).toBeGreaterThanOrEqual(2);
    const recipes = [
      { workType: 'novel', displayName: '小说与连载', description: '权威正文、视角、叙述声音、伏笔及全目标覆盖的草案，不强制音视频。' },
      { workType: 'audio_story', displayName: '广播剧与有声故事', description: '角色声音、对白环境音乐分轨与实听的草案；声音适配器未就绪。' },
    ];
    expect(filterTeamRecipes(recipes, '伏笔 文字创作', '小说')).toEqual([recipes[0]]);
    expect(filterTeamRecipes(recipes, '实听 声音', '剧本')).toEqual([recipes[1]]);
    expect(filterTeamRecipes(recipes, '伏笔', '声音')).toEqual([]);
    expect(teamRecipeTags('future_recipe')).toEqual([]);
  });
});
