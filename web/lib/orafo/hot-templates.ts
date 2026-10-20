import { getSkill } from '../studio';
import { directorPresets, type DirectorPreset } from './director-stage';

export type HotFilter = 'recommend' | 'drama' | 'film' | 'ad' | 'play' | 'music';

export type HotTemplate = {
 id: string;
 title: string;
 summary: string;
 category: Exclude<HotFilter, 'recommend'>;
 featured: boolean;
 wide?: boolean;
 action: { type: 'director'; preset: DirectorPreset } | { type: 'skill'; skillId: string };
};

export const hotFilters: { id: HotFilter; name: string }[] = [
 { id: 'recommend', name: '推荐' },
 { id: 'drama', name: '短漫剧' },
 { id: 'film', name: '电影' },
 { id: 'ad', name: '商业广告' },
 { id: 'play', name: '创意玩法' },
 { id: 'music', name: '音乐' },
];

const presetSummary = Object.fromEntries(directorPresets.map(item => [item.id, item.summary])) as Record<DirectorPreset, string>;

function stage(id: string, preset: DirectorPreset, title: string, category: HotTemplate['category'], featured: boolean, wide = false): HotTemplate {
 return { id, title, summary: presetSummary[preset], category, featured, wide, action: { type: 'director', preset } };
}

function skill(id: string, skillId: string, category: HotTemplate['category'], featured: boolean): HotTemplate {
 const item = getSkill(skillId);
 return { id, title: item?.name ?? skillId, summary: item?.summary ?? '', category, featured, action: { type: 'skill', skillId } };
}

export const hotTemplates: HotTemplate[] = [
 stage('stage-duel', 'duel', '双人肩后', 'drama', true, true),
 skill('skill-story', 'story-short', 'drama', true),
 skill('skill-grid', 'grid', 'drama', false),
 skill('skill-twist', 'anime-twist', 'drama', false),
 stage('stage-multi', 'multi', '同一场多机位', 'film', true),
 stage('stage-line', 'line', '四人队列', 'film', true),
 skill('skill-mood', 'film-mood', 'film', true),
 skill('skill-remake', 'remake', 'film', false),
 skill('skill-ad', 'product-ad', 'ad', true),
 skill('skill-game', 'game-ad', 'ad', false),
 stage('stage-push', 'push', '推近轨迹', 'play', true),
 stage('stage-blank', 'blank', '空白导演台', 'play', false),
 skill('skill-social', 'social-story', 'play', true),
 skill('skill-music', 'music-mv', 'music', true),
];

export function visibleHotTemplates(filter: HotFilter): HotTemplate[] {
 if (filter === 'recommend') return hotTemplates.filter(item => item.featured);
 return hotTemplates.filter(item => item.category === filter);
}

export function hotTemplateImage(template: HotTemplate): string | null {
 if (template.action.type !== 'skill') return null;
 return getSkill(template.action.skillId)?.image ?? null;
}
