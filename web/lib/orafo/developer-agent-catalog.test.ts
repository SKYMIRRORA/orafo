import { createHash } from 'node:crypto';
import { readFileSync } from 'node:fs';
import { describe, expect, it } from 'vitest';
import { filterSystemAgents, SYSTEM_AGENT_CATALOG, SYSTEM_AGENT_CATALOG_REVISION, systemAgentTags } from './developer-agent-catalog';
import { resourceTagOptions } from './resource-tags';

type SourcePersona = { personaId: string; name: string; title: string; purpose: string; professionalPrompt: string };
type SourceSpecialtyProfile = { id: string; personaId: string; title: string; professionalPrompt: string; qualityChecklist: string[] };
const sourceText = readFileSync(new URL('../../../backend/internal/creativeteam/catalog.json', import.meta.url), 'utf8');
const source = JSON.parse(sourceText) as { personas: SourcePersona[]; specialtyProfiles: SourceSpecialtyProfile[] };

describe('read-only system agent definitions', () => {
  it('preserves every reviewed responsibility, professional prompt and specialty profile', () => {
    const expected = source.personas.map(({ personaId, name, title, purpose, professionalPrompt }) => ({
      personaId, name, title, purpose, professionalPrompt,
      specialtyProfiles: source.specialtyProfiles.filter(profile => profile.personaId === personaId)
        .map(({ id, title, professionalPrompt, qualityChecklist }) => ({ id, title, professionalPrompt, qualityChecklist })),
    }));
    expect(SYSTEM_AGENT_CATALOG).toHaveLength(36);
    expect(new Set(SYSTEM_AGENT_CATALOG.map(row => row.personaId)).size).toBe(36);
    expect(SYSTEM_AGENT_CATALOG).toEqual(expected);
    expect(SYSTEM_AGENT_CATALOG.flatMap(row => row.specialtyProfiles)).toHaveLength(3);
    expect(source.specialtyProfiles.every(profile => SYSTEM_AGENT_CATALOG.some(row => row.personaId === profile.personaId))).toBe(true);
  });

  it('identifies the LF-normalized authoritative source rather than a platform checkout convention', () => {
    const lf = sourceText.replace(/\r\n/g, '\n');
    const revision = (text: string) => createHash('sha256').update(text).digest('hex').slice(0, 12);
    expect(SYSTEM_AGENT_CATALOG_REVISION).toMatch(/^[a-f0-9]{12}$/);
    expect(SYSTEM_AGENT_CATALOG_REVISION).toBe(revision(lf));
    expect(revision(lf.replace(/\n/g, '\r\n').replace(/\r\n/g, '\n'))).toBe(revision(lf));
  });

  it('contains definition metadata without implying running, enabled or executable state', () => {
    for (const row of SYSTEM_AGENT_CATALOG) {
      expect(Object.keys(row).sort()).toEqual(['name', 'personaId', 'professionalPrompt', 'purpose', 'specialtyProfiles', 'title']);
      for (const profile of row.specialtyProfiles) {
        expect(Object.keys(profile).sort()).toEqual(['id', 'professionalPrompt', 'qualityChecklist', 'title']);
      }
    }
  });

  it('covers all reviewed definitions with purpose tags and rejects unknown or inherited identifiers', () => {
    for (const row of SYSTEM_AGENT_CATALOG) {
      const tags = systemAgentTags(row.personaId);
      expect(tags.length, row.personaId).toBeGreaterThanOrEqual(2);
      expect(new Set(tags).size, row.personaId).toBe(tags.length);
      expect(tags.every(tag => tag.trim() === tag && tag.length > 0)).toBe(true);
    }
    for (const id of ['future_role', '__proto__', 'toString', 'constructor']) expect(systemAgentTags(id)).toEqual([]);
    const options = resourceTagOptions(SYSTEM_AGENT_CATALOG.map(row => ({ tags: systemAgentTags(row.personaId) })));
    expect(options.find(row => row.tag === '声音')?.count).toBe(3);
  });

  it('combines every normalized search term with the selected purpose without mutating definitions', () => {
    const original = JSON.stringify(SYSTEM_AGENT_CATALOG);
    expect(filterSystemAgents(SYSTEM_AGENT_CATALOG, '', '声音').map(row => row.personaId)).toEqual(['sound', 'voice_director', 'music_supervisor']);
    expect(filterSystemAgents(SYSTEM_AGENT_CATALOG, '  ＥＰＩＳＯＤＥ＿ＷＲＩＴＥＲ　固定大纲 ', '剧本').map(row => row.personaId)).toEqual(['episode_writer']);
    expect(filterSystemAgents(SYSTEM_AGENT_CATALOG, '配音', '剧本')).toEqual([]);
    expect(filterSystemAgents(SYSTEM_AGENT_CATALOG, '没有这份系统定义')).toEqual([]);
    expect(filterSystemAgents(SYSTEM_AGENT_CATALOG, '', '不存在的标签')).toEqual([]);
    // Honest empty search: no fabricated rows when query/tag miss.
    expect(filterSystemAgents(SYSTEM_AGENT_CATALOG, 'zzz-no-such-agent-token')).toHaveLength(0);
    expect(filterSystemAgents(SYSTEM_AGENT_CATALOG, '，。！？')).toEqual(SYSTEM_AGENT_CATALOG);
    expect(filterSystemAgents(SYSTEM_AGENT_CATALOG, '', '声音').every(row => SYSTEM_AGENT_CATALOG.includes(row))).toBe(true);
    expect(JSON.stringify(SYSTEM_AGENT_CATALOG)).toBe(original);
  });
});
