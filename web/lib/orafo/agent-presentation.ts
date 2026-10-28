const agentTones = [['#35433f', '#b4e4d1'], ['#3d343e', '#d6b9dc'], ['#303c48', '#a4c7e9'], ['#353b35', '#d3dfb9']] as const;
export function agentTone(id: string) {
 let n = 0;
 for (const ch of id) n = (n + ch.charCodeAt(0)) % agentTones.length;
 return agentTones[n];
}
export function agentMark(title: string) { return title.replace(/\s/g, '').slice(0, 2); }
const roleLines: Record<string, string> = {
 producer: '把创作目标拆成能交付的任务。',
 topic_planner: '把题材收成能比较的故事方案。',
 source_analyst: '核对原著里能改编的事实。',
 head_writer: '写出全剧的人物和故事骨架。',
 episode_writer: '按大纲写这一集的对白和动作。',
 script_reviewer: '独立检查剧本里不成立的地方。',
 director: '把审过的剧本排成场面和镜头。',
 storyboard_artist: '把导演意图画成分镜。',
 performance_director: '定角色怎么演、怎么说。',
 art: '定人物和全片的视觉样子。',
 scene_designer: '设计这场戏发生的空间。',
 prop_designer: '设计戏里要用的道具。',
 image_prompt_compiler: '把画面要求写成出图提示。',
 video_prompt_compiler: '把镜头要求写成出视频提示。',
 continuity: '核对前后镜头有没有穿帮。',
 shot_execution: '按审过的镜头去制作并回执。',
 sound: '安排对白、效果和混音。',
 voice_director: '指导每句对白怎么配。',
 music_supervisor: '按情绪和授权挑选音乐。',
 edit_delivery: '把素材剪成能看的成片。',
 final_qc: '独立检查成片能不能交付。',
 release: '按选定渠道整理待发布的包。',
 research_rights: '核对事实和材料能不能用。',
 prose_editor: '在指定范围内改小说正文。',
 comic_layout: '把故事排成漫画分页。',
 commerce_director: '按商品事实定广告画面。',
 knowledge_editor: '核对知识条目和出处。',
 asset_coordinator: '对齐人物、场景和道具版本。',
 spatial_previs: '先把空间和机位预演出来。',
 graphic_designer: '排品牌画面和图层文字。',
 animation_designer: '设计动作和关键帧。',
 compositor: '把画面层合成到一起。',
 colorist: '统一全片的色彩。',
 localization_editor: '做成目标语言的版本。',
 accessibility_editor: '补上字幕和口述。',
 audience_researcher: '根据获准数据看观众反应。',
};

export function agentCardLine(personaId: string, fallback = '') { return roleLines[personaId] ?? fallback.split(/[。\n]/u)[0]; }
