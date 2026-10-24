import { resourceMatches } from './resource-tags';

// Browsing metadata follows the reviewed responsibilities in creativeteam/catalog.json.
// These labels do not participate in definitions, permissions or execution availability.
const personaTags: Readonly<Record<string, readonly string[]>> = {
  producer: ['创作统筹', '交付'],
  topic_planner: ['策划', '资料研究'],
  source_analyst: ['改编', '资料研究'],
  head_writer: ['文字创作', '剧本', '策划'],
  episode_writer: ['文字创作', '剧本'],
  script_reviewer: ['剧本', '审校'],
  director: ['导演', '视频创作'],
  storyboard_artist: ['导演', '分镜'],
  performance_director: ['导演', '人物表演'],
  art: ['图像创作', '人物'],
  scene_designer: ['图像创作', '场景'],
  prop_designer: ['图像创作', '道具设计'],
  image_prompt_compiler: ['图像创作', '提示词'],
  video_prompt_compiler: ['视频创作', '提示词'],
  continuity: ['视频创作', '审校'],
  shot_execution: ['视频创作', '分镜'],
  sound: ['声音', '配音'],
  voice_director: ['声音', '配音', '人物表演'],
  music_supervisor: ['声音', '音乐'],
  edit_delivery: ['剪辑', '交付'],
  final_qc: ['审校', '交付'],
  release: ['交付', '权益'],
  research_rights: ['资料研究', '权益'],
  prose_editor: ['文字创作', '小说', '审校'],
  comic_layout: ['图像创作', '漫画'],
  commerce_director: ['策划', '广告营销'],
  knowledge_editor: ['资料研究', '审校'],
  asset_coordinator: ['素材管理', '图像创作'],
  spatial_previs: ['导演', '场景'],
  graphic_designer: ['平面设计', '广告营销'],
  animation_designer: ['动画', '视频创作'],
  compositor: ['图像创作', '视频创作'],
  colorist: ['图像创作', '视频创作'],
  localization_editor: ['文字创作', '多语'],
  accessibility_editor: ['无障碍', '交付'],
  audience_researcher: ['资料研究', '策划'],
};

const recipeTags: Readonly<Record<string, readonly string[]>> = {
  short_drama: ['剧本', '视频创作'],
  narrative_film: ['导演', '视频创作'],
  novel: ['文字创作', '小说'],
  comic: ['图像创作', '漫画'],
  audio_story: ['剧本', '声音'],
  commercial: ['广告营销', '平面设计'],
  documentary: ['资料研究', '视频创作'],
  music_video: ['音乐', '视频创作'],
};

export function teamPersonaTags(personaId: string): readonly string[] {
  return Object.hasOwn(personaTags, personaId) ? personaTags[personaId] : [];
}

export function teamRecipeTags(workType: string): readonly string[] {
  return Object.hasOwn(recipeTags, workType) ? recipeTags[workType] : [];
}

type PersonaEntry = { personaId: string; name: string; title: string; definition: { purpose: string } };
type RecipeEntry = { workType: string; displayName: string; description: string };

export function filterTeamPersonas<T extends PersonaEntry>(rows: readonly T[], query: string, tag = ''): T[] {
  return rows.filter(row => {
    const tags = teamPersonaTags(row.personaId);
    return (!tag || tags.includes(tag)) && resourceMatches([row.name, row.title, row.personaId, row.definition.purpose, ...tags], query);
  });
}

export function filterTeamRecipes<T extends RecipeEntry>(rows: readonly T[], query: string, tag = ''): T[] {
  return rows.filter(row => {
    const tags = teamRecipeTags(row.workType);
    return (!tag || tags.includes(tag)) && resourceMatches([row.displayName, row.workType, row.description, ...tags], query);
  });
}
