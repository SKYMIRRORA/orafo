import { filmShotSpec } from './orafo/film.ts';
import { scriptNodeSummary } from './orafo/script-document.ts';
import { replicaSkills } from './orafo/replica-skills.ts';
import { compileSkillDocument } from './orafo/skill-content.ts';
import { remapConversationMetadata } from './orafo/conversation-history.ts';
import { isFilmContinuity, parseFilmContinuity, type FilmContinuity, type FilmShotContinuity } from './orafo/film-continuity.ts';
import { parseFilmImageReviews } from './orafo/film-image-review-schema.ts';
import { resourceMatches } from './orafo/resource-tags.ts';

export type Mode = 'agent' | 'video' | 'image' | 'audio';
export type PosterCount = 1 | 4 | 6 | 9;
export type NodeKind = 'script' | 'character' | 'scene' | 'shot';
export type Point = { x: number; y: number };
export type ChatTurn = { role: 'user' | 'agent'; text: string };
export type NodeAssistantSession = { messages: ChatTurn[]; issues: string[]; proposal?: { title: string; prompt: string; sourceHash: string } };
export type ConversationEntry = { id: string; cardId: string; title: string; messages: ChatTurn[]; updatedAt?: number; kind?: string };
export type ConversationHead = { id: string; updatedAt?: number };
export type CanvasBoard = { id: string; name: string };
export type SequenceLink = { from: string; to: string };
export type ScriptStudioState = { mode: 'general' | 'screenwriter' | 'director'; section: string; issues: string[]; task?: 'original' | 'adaptation'; pendingInstruction?: string; paintFirst?: boolean; reveal?: boolean; canvasStarted?: boolean; onCanvas?: boolean; boards?: CanvasBoard[]; board?: string; boardNodes?: Record<string, string>; sequence?: SequenceLink[]; nodeSessions?: Record<string, NodeAssistantSession>; conversationHistory?: ConversationEntry[]; conversationHeads?: Record<string, ConversationHead> };
export type Generation = { model: string; responseId: string; requestId: string; promptVersion: string; createdAt: number; inputTokens: number; outputTokens: number };
export type FilmImageReview = { schemaVersion: 1; takeId: string; assetId: string; sha256: string; sourceDigest: string; decision: "approved" | "rejected"; issues: string[]; reviewedAt: string };
export type StoryCard = { id: string; title: string; prompt: string; image: string; takeId?: string; position?: Point; messages?: ChatTurn[]; generation?: Generation; scriptStudio?: ScriptStudioState; filmContinuity?: FilmContinuity; filmImageReviews?: FilmImageReview[] };
export type PosterBrandRef = { kitId: string; revisionId: string; revisionHash: string; variantId: string; sourceAssetId: string; assetId: string; sha256: string };
export type PosterElement = { id: string; type: string; x: number; y: number; width: number; height: number; opacity?: number; rotation?: number; text?: string; fontSize?: number; fontFamily?: string; fontWeight?: number; letterSpacing?: number; lineHeight?: number; color?: string; textAlign?: "left" | "center" | "right"; assetId?: string; url?: string; hidden?: boolean; brandRef?: PosterBrandRef };
export type PosterLayout = { width: number; height: number; background?: string; elements: PosterElement[] };
export type Shot = { id: string; title: string; prompt: string; duration: number; movement: string; image: string; video?: string; takeId?: string; position?: Point; messages?: ChatTurn[]; characters?: string[]; scenes?: string[]; propReferenceBasis?: string; generation?: Generation; kind?: 'poster'; layout?: PosterLayout; layouts?: Record<string, PosterLayout>; notes?: string; dialogueSpeakerId?: string | null; filmContinuity?: FilmContinuity; filmImageReviews?: FilmImageReview[] };
export type Workbook = { design: string; film: string; comic: string; method: string; typeface?: string };
export type ProjectReference = { entityId: string; takeId: string; assetId: string; url: string; sourceVersion?: { entityRevision: number; takeRevision: number; sha256: string; bindingId?: string; bindingRevision?: number; legacyBoardItemId?: string; legacyBoardItemRevision?: number } };
export type Project = { id: string; title: string; kind: Mode; style: string; ratio: string; prompt: string; cover: string; updatedAt: number; favorite: boolean; script: StoryCard; characters: StoryCard[]; scenes: StoryCard[]; shots: Shot[]; workbook?: Workbook; references?: ProjectReference[] };
export type Asset = { id: string; name: string; image: string; category: string; uploaded?: boolean };
export type GraphNode = { id: string; kind: NodeKind; title: string; prompt: string; image: string; video?: string; position: Point; width: number; height: number };
export type GraphEdge = { from: string; to: string };

export const modeNames: Record<Mode, string> = { agent: '故事短片', video: '视频创作', image: '图像创作', audio: '声音设计' };
export const visualStyles = ['电影写实', '手绘动画', '3D 动画', '超现实', '商业广告', '吉卜力', '水墨国风', '赛璐璐', '粘土定格', '像素游戏'];
export const agentNames: Record<NodeKind, string> = { script: '编剧', character: '角色设计师', scene: '场景设计师', shot: '分镜师' };
export const nodeLabels: Record<NodeKind, string> = { script: '剧本', character: '角色', scene: '场景', shot: '分镜' };
export type SkillCategory = 'story' | 'remake' | 'character' | 'scene' | 'ad' | 'music' | 'social';
export type Skill = {
 id: string;
 name: string;
 category: SkillCategory;
 summary: string;
 scene: string;
 /** 用户会说、但使用场景原文里还没写出的触发词。空着就只按名称和场景匹配。 */
 fits?: string[];
 /** 用途标签只用于查找，不授予执行能力。 */
 tags?: readonly string[];
 description: string;
 image: string;
 prompt: string;
 kind: Mode;
 style: string;
 ratio: string;
 remake?: boolean;
 featured?: boolean;
 /** 首页/技能库入口实际能力：提示词模板会注入创作提示，不表示独立工具运行时。 */
 execution?: 'prompt-template' | 'tool';
 needs: string[];
 steps: { title: string; text: string }[];
 pipeline: string[];
 example: string;
};
export function isPromptTemplateSkill(skill: Pick<Skill, 'execution' | 'prompt'>): boolean {
 return skill.execution !== 'tool';
}
export const skillFilters = [
 { id: 'all', name: '推荐' },
 { id: 'story', name: '故事短片' },
 { id: 'remake', name: '拉片复刻' },
 { id: 'character', name: '角色' },
 { id: 'scene', name: '场景' },
 { id: 'ad', name: '商业广告' },
 { id: 'music', name: '音乐 MV' },
 { id: 'social', name: '社媒玩法' },
 { id: 'starred', name: '收藏' },
] as const;
export const skills: Skill[] = [
 {
  id: 'story-short',
  name: '故事短片',
  category: 'story',
  summary: '一句话变成剧本、角色、场景和分镜',
  scene: '想法还停在一句话，人物、场地和镜头都还没分开的时候用。',
  description: '故事进画布后，人物、场地和镜头会一起出现。哪一格不对，就改哪一格。',
  image: '/images/city.jpg',
  prompt: '把这段故事写成可拍的短片：先定人物与冲突，再落到角色、场景和连续分镜。每个镜头写清谁在场、景别、动作和情绪，保持人物与空间一致。',
  kind: 'agent',
  style: '电影写实',
  ratio: '16:9',
  featured: true,
  needs: ['一句话故事', '参考图可选'],
  steps: [
   { title: '剧本', text: '谁，在哪，发生什么' },
   { title: '角色', text: '外貌、衣服、一个标志物' },
   { title: '场景', text: '主场地和光线' },
   { title: '分镜', text: '景别、动作、情绪' },
  ],
  pipeline: ['剧本', '角色', '场景', '分镜'],
  example: '一个独居在海边的老人，每天都会收到一封来自未来的信。',
 },
 {
  id: 'remake',
  name: '拉片复刻',
  category: 'remake',
  summary: '拆参考片的结构，再换成你的人和故事',
  scene: '手里有参考画面，想留下原来的景别和节奏，换成自己的人和故事时用。',
  description: '先看原片怎么拍。人物、场地、景别和节奏会拆开铺上，你再把主体换进去。',
  image: '/images/ocean.jpg',
  prompt: '根据参考画面拆解角色、场景、镜头语言与节奏，重建一条可再创作的分镜。',
  kind: 'agent',
  style: '电影写实',
  ratio: '16:9',
  remake: true,
  featured: true,
  needs: ['参考画面', '要换进去的人'],
  steps: [
   { title: '参考', text: '原片的人物、场地、节奏' },
   { title: '换人', text: '把主体换成你的角色或产品' },
   { title: '换场', text: '结构留下，空间可以改' },
   { title: '分镜', text: '按原片景别往下拍' },
  ],
  pipeline: ['参考拆解', '角色替换', '场景替换', '分镜重建'],
  example: '用海边老人替换原片主角，保留原片的景别和剪辑节奏。',
 },
 {
  id: 'grid',
  name: '九宫格分镜',
  category: 'story',
  summary: '先出九格故事板，再挑几格往下生成',
  scene: '故事还散，不知道先拍哪几下的时候用。先压成九格，再挑能讲完的留下。',
  description: '想法还散的时候，先压成九个镜头。留下能讲清故事的格子，其余先放着。',
  image: '/images/dreamscape.jpg',
  prompt: '把这个想法拆成九个关键镜头，先出九宫格故事板，再选最稳的几格生成分镜。',
  kind: 'agent',
  style: '电影写实',
  ratio: '16:9',
  needs: ['一句想法'],
  steps: [
   { title: '九宫格', text: '起承转合压成九个镜头' },
   { title: '筛选', text: '留下四到六格' },
   { title: '角色', text: '人物跟着选定的格子走' },
   { title: '分镜', text: '从留下的格子往下生成' },
  ],
  pipeline: ['九宫格', '筛选', '角色', '分镜'],
  example: '雨夜，快递员把一封没有地址的信送到了错误的门前。',
 },
 {
  id: 'anime-twist',
  name: '二次元反转剧',
  category: 'story',
  summary: '先写反转和台词，再分段出片',
  scene: '要做竖屏反转短剧，台词短，结尾得翻过来的时候用。',
  description: '开头误会和最后翻过来的那句先定。台词短，分段生成，再在画布里接上。',
  image: '/images/forest.jpg',
  prompt: '按二次元反转短剧来做：先写短台词和翻转点，再设计吐槽角色与场景，最后按段落生成分镜并在画布里接起来。台词保持能一口说完，不要把语速挤满。',
  kind: 'agent',
  style: '赛璐璐',
  ratio: '9:16',
  featured: true,
  needs: ['反转点', '角色参考可选'],
  steps: [
   { title: '反转', text: '开头误会，结尾翻过来' },
   { title: '角色', text: '表情可以夸张，台词要短' },
   { title: '场景', text: '两三个能来回切的场地' },
   { title: '分段', text: '按段落出分镜，再接成一条' },
  ],
  pipeline: ['反转剧本', '角色', '场景', '分段分镜'],
  example: '社畜以为今天要被开，推门进去发现是庆功宴，桌上写着他的名字。',
 },
 {
  id: 'film-mood',
  name: '电影感短片',
  category: 'story',
  summary: '用光线、景别和停顿拍一段能停住的片子',
  scene: '少对白，想靠光线、景别和停顿把一段情绪拍住的时候用。',
  description: '少台词。每个镜头只做一件事，最后一格留给余韵。',
  image: '/images/city.jpg',
  prompt: '按电影短片来做：少台词，重光线、景别和停顿。先定情绪与空间，再写角色出入画的方式，分镜之间留出呼吸，用一个明确的收束镜头结束。',
  kind: 'agent',
  style: '电影写实',
  ratio: '2.35:1',
  needs: ['情绪或地点', '氛围参考可选'],
  steps: [
   { title: '情绪', text: '你希望留下的感觉' },
   { title: '主场景', text: '一个场地，光线不要跳' },
   { title: '镜头', text: '进入、停留或离开' },
   { title: '收束', text: '最后一格只留余韵' },
  ],
  pipeline: ['情绪', '主场景', '镜头语言', '收束'],
  example: '雨后的未来城市，一个人穿过霓虹倒影，镜头从全景慢慢推到背影。',
 },
 {
  id: 'turnaround',
  name: '角色三视图',
  category: 'character',
  summary: '正面、侧面、背视，把衣服和标志物锁住',
  scene: '后面还要出很多镜头，得先把衣服、配色和标志物锁住的时候用。',
  description: '后面要出多镜头时先做这个。三面同一套配色，不负责把故事拍完。',
  image: '/images/forest.jpg',
  prompt: '设计主角的正面、侧面和背视，锁定服装、配色与标志物。',
  kind: 'image',
  style: '手绘动画',
  ratio: '1:1',
  needs: ['角色一句话', '形象参考可选'],
  steps: [
   { title: '设定', text: '年龄、体态、衣服、标志物' },
   { title: '正面', text: '五官和配色的基准' },
   { title: '侧面', text: '轮廓和发型' },
   { title: '背视', text: '背包、衣服和后脑勺' },
  ],
  pipeline: ['设定', '正面', '侧面', '背视'],
  example: '好奇心旺盛的小机器人，圆润外形，旧红色背包，眼睛会发光。',
 },
 {
  id: 'merch',
  name: '周边设计',
  category: 'character',
  summary: '同一个形象，展开成海报、徽章和立牌',
  scene: '角色已经定了，要展开成海报、徽章和立牌，人还得认得出的时候用。',
  description: '已有角色时用。每张只换用途和构图，人还要能认出来。',
  image: '/images/perfume.jpg',
  prompt: '以已有角色形象做一套周边：海报、徽章、立牌和包装。保持五官、配色和标志物一致，每张只换用途和构图，不要改人设。',
  kind: 'image',
  style: '3D 动画',
  ratio: '1:1',
  needs: ['角色图或描述'],
  steps: [
   { title: '锁定', text: '五官、配色、标志物' },
   { title: '海报', text: '方形主视觉' },
   { title: '徽章', text: '剪出来仍能认出的头像' },
   { title: '立牌', text: '全身站姿' },
  ],
  pipeline: ['角色锁定', '用途展开', '系列画面'],
  example: '把发光眼睛的小机器人做成徽章、立牌和方形海报。',
 },
 {
  id: 'views',
  name: '多视角场景',
  category: 'scene',
  summary: '同一场地补正面、侧面和过肩',
  scene: '主场景定了，后面人要走进去，怕一换机位就换地方的时候用。',
  description: '先锁主场景，再补能接戏的机位。后面人物走进去才不会换地方。',
  image: '/images/desert.jpg',
  prompt: '先锁定主场景，再补正面、侧面与过肩三个视角，保证后续分镜空间连续。',
  kind: 'agent',
  style: '电影写实',
  ratio: '16:9',
  needs: ['场地描述', '环境参考可选'],
  steps: [
   { title: '主场景', text: '时间、天气、光源' },
   { title: '正面', text: '能代表这个空间的建立镜头' },
   { title: '侧面', text: '同一套陈设的另一个角度' },
   { title: '过肩', text: '人走进去时的机位' },
  ],
  pipeline: ['主场景', '正面', '侧面', '过肩'],
  example: '清晨雨停后，空巷里一家亮着暖灯的面包店。',
 },
 {
  id: 'product-ad',
  name: '商品展示',
  category: 'ad',
  summary: '产品图加一句卖点，走完展示短片',
  scene: '有产品图和一句卖点，要走完一条干净的展示短片时用。',
  fits: ['商品广告', '产品广告', '品牌广告'],
  description: '先抓住一句人能记住的话。再排产品特写、使用场景和收束。',
  image: '/images/perfume.jpg',
  prompt: '按商品展示短片来做：先抓住一个具体卖点，再安排产品特写、使用场景和人物反应。镜头干净，品牌信息只出现一次，不要堆旁白。',
  kind: 'video',
  style: '商业广告',
  ratio: '9:16',
  featured: true,
  needs: ['产品图', '一句卖点'],
  steps: [
   { title: '卖点', text: '一句人能记住的话' },
   { title: '特写', text: '产品本身' },
   { title: '使用', text: '谁在什么场合用它' },
   { title: '收束', text: '品牌信息只出现一次' },
  ],
  pipeline: ['卖点', '产品特写', '使用场景', '收束'],
  example: '这瓶香水主打雨后木质香，给下班后想把房间静下来的人。',
 },
 {
  id: 'game-ad',
  name: '游戏买量',
  category: 'social',
  summary: '三秒钩子、一次玩法、一个行动点',
  scene: '做投放素材，前三秒要停住人，中间只演示一次核心玩法的时候用。',
  fits: ['游戏广告'],
  description: '投放素材按这个骨架走。前三秒停住人，中间只演示一次核心操作。',
  image: '/images/desert.jpg',
  prompt: '按游戏买量短视频来做：前三秒给钩子，中间展示一次核心玩法或冲突，结尾留下明确行动点。节奏快，字幕短，角色和技能效果要一眼能看懂。',
  kind: 'video',
  style: '像素游戏',
  ratio: '9:16',
  needs: ['游戏类型或截图', '要卖的玩法'],
  steps: [
   { title: '钩子', text: '前三秒停住人' },
   { title: '玩法', text: '只演示一次核心操作' },
   { title: '爽点', text: '抽卡、过关、反杀或建造' },
   { title: '行动点', text: '下载、预约或看完的理由' },
  ],
  pipeline: ['钩子', '玩法演示', '爽点', '行动点'],
  example: '像素冒险里，小骑士在Boss抬手的瞬间完成完美格挡。',
 },
 {
  id: 'music-mv',
  name: '音乐 MV',
  category: 'music',
  summary: '按主歌副歌切画面，把歌唱成能拍的镜头',
  scene: '歌已经有了，要按主歌和副歌切画面，而不是把镜头平均铺开的时候用。',
  description: '节奏跟着段落走。副歌才拉开，间奏用空间。',
  image: '/images/dreamscape.jpg',
  prompt: '按音乐 MV 来做：先按主歌、副歌、桥段切画面，再为每段指定人物状态、场景和运镜。节奏跟着段落走，副歌才给大动作和空镜。',
  kind: 'video',
  style: '超现实',
  ratio: '16:9',
  needs: ['歌曲情绪或歌词', '人物参考可选'],
  steps: [
   { title: '段落', text: '主歌、副歌各在讲什么' },
   { title: '人物', text: '出镜的人，副歌时状态怎么变' },
   { title: '场景', text: '每段一个空间' },
   { title: '踩点', text: '运镜落在段落切换上' },
  ],
  pipeline: ['段落', '人物', '场景', '踩点分镜'],
  example: '一首关于离开的歌。主歌在房间，副歌走到被霓虹打湿的街上。',
 },
 {
  id: 'social-story',
  name: '自媒体故事',
  category: 'social',
  summary: '开头钩子加短字幕，把一件事讲完',
  scene: '有一件事要讲完，开头三秒得停住人，字幕一屏一句的时候用。',
  description: '先写发生了什么。开头能停住，每屏一句，画面跟着讲述走。',
  image: '/images/ocean.jpg',
  prompt: '按自媒体故事短片来做：开头三秒给钩子，中间用两到三个具体事件推进，字幕短、口吻固定。画面为讲述服务，不要让空镜抢走信息。',
  kind: 'agent',
  style: '手绘动画',
  ratio: '9:16',
  needs: ['一件真事或一个角度'],
  steps: [
   { title: '钩子', text: '开头三秒停住人' },
   { title: '讲述', text: '两三个具体事件' },
   { title: '画面', text: '为讲述服务，少空镜' },
   { title: '收束', text: '这件事为什么值得讲' },
  ],
  pipeline: ['钩子', '讲述', '关键画面', '收束'],
  example: '我在世界杯现场，一个十岁男孩翻过护栏冲进了草坪。',
 },
 ...replicaSkills,
];
export function getSkill(id: string) {
 return skills.find(skill => skill.id === id) ?? null;
}
export function relatedSkills(skill: Skill, list: Skill[], limit = 4) {
 const others = list.filter(item => item.id !== skill.id);
 const same = others.filter(item => item.category === skill.category);
 const rest = others.filter(item => item.category !== skill.category);
 return [...same, ...rest].slice(0, limit);
}
export function composeSkillPrompt(skill: Skill, idea = '') {
 if(Array.from(idea).length>600)throw new Error('创作要求超过 600 字，请精简后再使用');
 const text = idea.trim();
 const document = compileSkillDocument(skill);
 const prompt = text ? `${document}\n\n创作需求：${text}` : document;
 if(prompt.length>4000)throw new Error('技能与创作要求合计超过 4000 字符，请精简创作要求');
 return prompt;
}
const homeSkillGroups: Record<string, SkillCategory[]> = {
 故事: ['story', 'remake'],
 动画: ['character', 'scene'],
 广告: ['ad', 'social'],
 音乐: ['music'],
};
const animationStyles = new Set(['手绘动画', '3D 动画', '赛璐璐', '粘土定格']);
export function homeSkills(list: Skill[], limit = 8, category = '') {
 const ranked = [...list].sort((a, b) => Number(!!b.featured) - Number(!!a.featured));
 const groups = homeSkillGroups[category];
 if (!groups) return ranked.slice(0, limit);
 const matched = ranked.filter(skill => groups.includes(skill.category));
 const seen = new Set(matched.map(skill => skill.id));
 const related = category === '动画' ? ranked.filter(skill => animationStyles.has(skill.style) && !seen.has(skill.id)) : [];
 const picked = [...matched, ...related];
 if (picked.length >= limit) return picked.slice(0, limit);
 picked.forEach(skill => seen.add(skill.id));
 return [...picked, ...ranked.filter(skill => !seen.has(skill.id))].slice(0, limit);
}
export function skillDuration(skill: Skill) {
 if (skill.kind === 'image') return '静帧';
 if (skill.remake) return '6 镜';
 if (skill.ratio === '9:16') return '15–30 秒';
 if (skill.ratio === '2.35:1') return '30–60 秒';
 return '30–90 秒';
}
const skillCategoryTags: Record<SkillCategory, string> = { story: '剧本', remake: '改编', character: '人物', scene: '场景', ad: '广告营销', music: '音乐', social: '社媒内容' };
const skillPurposeTags: Record<string, readonly string[]> = {
 'story-short': ['分镜', '短片'], remake: ['分镜', '参考解析'], grid: ['分镜', '九宫格'],
 'anime-twist': ['动画', '反转'], 'film-mood': ['短片', '情绪'], turnaround: ['三视图', '视觉设定'],
 merch: ['周边设计'], views: ['多视角', '空间设计'], 'product-ad': ['商品展示'],
 'game-ad': ['广告营销', '游戏'], 'music-mv': ['视频创作'], 'social-story': ['故事创作'],
 'hit-writer': ['故事创作'], 'script-doctor': ['审校', '改稿'], 'cast-sheet': ['场景', '视觉设定'],
 'script-rewrite': ['对白', '改稿'], 'female-serial': ['短剧', '女性向'], 'eastern-epic': ['短剧', '国风'],
 'shot-prompt': ['分镜', '镜头设计'], 'micro-drama': ['短剧'],
};
/** Derived from the existing catalog; tags never alter the method or its execution path. */
export function skillTags(skill: Skill): string[] {
 const integrated = ['script-rewrite', 'cast-sheet', 'shot-prompt'].includes(skill.id);
 const kind = integrated ? '文字创作' : skill.kind === 'image' ? '图像创作' : skill.kind === 'video' ? '视频创作' : skill.kind === 'audio' ? '声音' : '故事创作';
 return [...new Set([skillCategoryTags[skill.category], ...(skillPurposeTags[skill.id] ?? []), kind, ...(skill.tags ?? [])].map(tag => tag.trim()).filter(Boolean))];
}
export function filterSkills(list: Skill[], filter: string, query: string, starred: string[], tag = '') {
 return list.filter(skill => {
  const inFilter = filter === 'all' || (filter === 'starred' ? starred.includes(skill.id) : skill.category === filter);
  if (!inFilter) return false;
  const tags = skillTags(skill);
  return (!tag || tags.includes(tag)) && resourceMatches([skill.name, skill.summary, skill.description, skill.example, skill.scene, skill.style, ...(skill.fits ?? []), ...tags], query);
 }).sort((a, b) => (filter === 'all' ? Number(!!b.featured) - Number(!!a.featured) : 0));
}
export const MEDIA_CARD_WIDTH = 640;
export const NODE_SIZE = { script: { width: 640, height: 220 }, character: { width: 320, height: 420 }, scene: { width: 520, height: 300 } };
export const NODE_LABEL = 30;
/** Empty script generator matches the square card. A written screenplay stays wide enough to read. */
export function scriptNodeBox(prompt: string) {
 const blank = scriptNodeSummary(prompt) === '还没有内容';
 const size = blank ? { width: 420, height: 300 } : NODE_SIZE.script;
 return { width: size.width, height: size.height + NODE_LABEL };
}
export const assetList: Asset[] = [
 { id: 'ocean', name: '潮汐 · 海浪', image: '/images/ocean.jpg', category: '自然' },
 { id: 'desert', name: '落日 · 沙海', image: '/images/desert.jpg', category: '自然' },
 { id: 'forest', name: '秘境 · 森林', image: '/images/forest.jpg', category: '自然' },
 { id: 'city', name: '未来 · 城市', image: '/images/city.jpg', category: '城市' },
 { id: 'dreamscape', name: '梦境 · 雪原', image: '/images/dreamscape.jpg', category: '自然' },
 { id: 'perfume', name: '浮光 · 香氛', image: '/images/perfume.jpg', category: '产品' },
];
export const ideas = [
 { id: 'blue-hour', title: '驶向蓝色时刻', category: 'film', label: '电影感', image: '/images/city.jpg', author: 'NEON Studio', duration: '00:42', prompt: '雨后的未来城市，蓝色霓虹倒映在湿润街道上。一位独行者穿过光影，镜头缓慢推进，从城市全景切换到人物背影。冷蓝色电影质感。' },
 { id: 'parallel', title: '在平行世界醒来', category: 'fantasy', label: '奇思妙想', image: '/images/dreamscape.jpg', author: '空想放映室', duration: '00:36', prompt: '一个人醒来，发现世界变成了粉色与淡蓝色的雪原。云朵低低漂浮，远山像柔软的棉花。以超现实的视觉语言，讲述一场温柔的梦。' },
 { id: 'undefined', title: '不被定义的颜色', category: 'ad', label: '创意广告', image: '/images/perfume.jpg', author: 'FORM / 形', duration: '00:15', prompt: '一支香水在暗色影棚中缓缓显现，琥珀色液体折射柔和光线。镜头围绕瓶身轻移，捕捉材质细节，以干净的特写结束。高级香氛品牌短片。' },
 { id: 'nature', title: '自然的另一种表达', category: 'anime', label: '动画世界', image: '/images/forest.jpg', author: '森屿动画', duration: '00:58', prompt: '把真实森林演绎为手绘动画。一封带着露水的信，随风穿过发光的苔藓与古树，最终来到住在树洞里的小精灵手中。温暖、细腻、充满想象。' },
 { id: 'tides', title: '听见海的回声', category: 'film', label: '电影感', image: '/images/ocean.jpg', author: '黑白叙事', duration: '00:32', prompt: '以黑白影像记录海浪，巨浪落下后细碎的泡沫铺满画面。从极远景过渡到水面特写，表现时间、孤独与平静。' },
 { id: 'mars', title: '落日之后，还有宇宙', category: 'fantasy', label: '奇思妙想', image: '/images/desert.jpg', author: '远方计划', duration: '00:48', prompt: '遥远星球上的橙红沙海，落日映照起伏的沙丘。一个微小的探险者走向天际，在无声世界里寻找新的信号。史诗科幻风格，宽银幕。' },
];
export type Idea = typeof ideas[number];
export const filters = [{ id: 'all', name: '为你推荐' }, { id: 'film', name: '电影感' }, { id: 'anime', name: '动画世界' }, { id: 'ad', name: '创意广告' }, { id: 'fantasy', name: '奇思妙想' }];
const shotTitles = ['建立世界', '故事发生', '情绪推进', '余韵与回响'];

function isPoint(value: unknown): value is Point {
 return !!value && typeof value === 'object' && Number.isFinite((value as Point).x) && Number.isFinite((value as Point).y);
}
export function isChatTurn(value: unknown): value is ChatTurn {
 return !!value && typeof value === 'object' && ((value as ChatTurn).role === 'user' || (value as ChatTurn).role === 'agent') && typeof (value as ChatTurn).text === 'string';
}
export function normalizeMessages(value: unknown): ChatTurn[] {
 if (!Array.isArray(value)) return [];
 return value.flatMap(item => {
  if (typeof item === 'string') return item.trim() ? [{ role: 'user' as const, text: item }] : [];
  if (isChatTurn(item) && item.text.trim()) return [{ role: item.role, text: item.text }];
  return [];
 });
}
function isMessageList(value: unknown) {
 return value === undefined || Array.isArray(value) && value.every(item => typeof item === 'string' || isChatTurn(item));
}
export function isStoryCard(value: unknown): value is StoryCard {
 if (!value || typeof value !== 'object') return false;
 const card = value as StoryCard;
 return typeof card.id === 'string' && typeof card.title === 'string' && typeof card.prompt === 'string' && typeof card.image === 'string' && (!card.position || isPoint(card.position)) && isMessageList(card.messages) && (card.filmContinuity === undefined || isFilmContinuity(card.filmContinuity));
}
function isShot(value: unknown): value is Shot {
 if (!value || typeof value !== 'object') return false;
 const shot = value as Shot;
 return typeof shot.id === 'string' && typeof shot.title === 'string' && typeof shot.prompt === 'string' && typeof shot.image === 'string' && typeof shot.movement === 'string' && Number.isFinite(shot.duration) && shot.duration > 0 && (!shot.position || isPoint(shot.position)) && isMessageList(shot.messages) && (shot.characters === undefined || Array.isArray(shot.characters) && shot.characters.every(item => typeof item === 'string')) && (shot.scenes === undefined || Array.isArray(shot.scenes) && shot.scenes.every(item => typeof item === 'string')) && (shot.filmContinuity === undefined || isFilmContinuity(shot.filmContinuity));
}
export function isProject(value: unknown): value is Project {
 if (!value || typeof value !== 'object') return false;
 const project = value as Project;
 return typeof project.id === 'string' && typeof project.title === 'string' && typeof project.prompt === 'string' && typeof project.style === 'string' && typeof project.ratio === 'string' && typeof project.cover === 'string' && typeof project.favorite === 'boolean' && typeof project.updatedAt === 'number' && Number.isFinite(project.updatedAt) && Object.keys(modeNames).includes(project.kind) && Array.isArray(project.shots) && project.shots.every(isShot) && (project.script === undefined || isStoryCard(project.script)) && (project.characters === undefined || Array.isArray(project.characters) && project.characters.every(isStoryCard)) && (project.scenes === undefined || Array.isArray(project.scenes) && project.scenes.every(isStoryCard));
}

export function normalizeProject(project: Project): Project {
 const script = isStoryCard(project.script) ? project.script : { id: `${project.id}-script`, title: '剧本', prompt: project.prompt, image: '' };
 const pack = (card: StoryCard, kind?: FilmContinuity['kind']): StoryCard => ({ ...card, messages: normalizeMessages(card.messages), ...(card.filmContinuity === undefined ? {} : { filmContinuity: parseFilmContinuity(card.filmContinuity, kind) }), ...(card.filmImageReviews === undefined ? {} : { filmImageReviews: parseFilmImageReviews(card.filmImageReviews) }) });
 return {
  ...project,
  workbook: {
   design: project.workbook?.design ?? '',
   film: project.workbook?.film ?? '',
   comic: project.workbook?.comic ?? '',
   method: project.workbook?.method ?? '',
   typeface: project.workbook?.typeface === 'serif' || project.workbook?.typeface === 'sans-serif' ? project.workbook.typeface : '',
  },
  script: pack(script),
  characters: (Array.isArray(project.characters) ? project.characters : []).map(card => pack(card, 'character')),
  scenes: (Array.isArray(project.scenes) ? project.scenes : []).map(card => pack(card, 'scene')),
  shots: project.shots.map(shot => ({ ...shot, characters: shot.characters ?? [], scenes: shot.scenes ?? [], messages: normalizeMessages(shot.messages), ...(shot.filmContinuity === undefined ? {} : { filmContinuity: parseFilmContinuity(shot.filmContinuity, 'shot') }), ...(shot.filmImageReviews === undefined ? {} : { filmImageReviews: parseFilmImageReviews(shot.filmImageReviews) }) })),
 };
}

const POSTER_BOARDS: Record<string, { width: number; height: number }> = {
 '16:9': { width: 1920, height: 1080 },
 '9:16': { width: 1080, height: 1920 },
 '1:1': { width: 1080, height: 1080 },
 '3:4': { width: 1080, height: 1440 },
 '4:5': { width: 1080, height: 1350 },
 '4:3': { width: 1440, height: 1080 },
 '2.35:1': { width: 1920, height: 817 },
};
const STORY_RATIOS = ['16:9', '9:16', '1:1', '2.35:1'];
const POSTER_COUNT_ERROR = '请选择 1、4、6 或 9 张';

export function createProject(input: { title: string; prompt: string; kind: Mode; style: string; ratio: string; cover?: string; remake?: boolean; blank?: boolean; count?: PosterCount; duration?: 30 | 60 | 90 | 600 }): Project {
 const title = input.title.trim().slice(0, 60);
 if (!title) throw new Error('请为项目取一个名字');
 if (!Object.keys(modeNames).includes(input.kind)) throw new Error('不支持的创作类型');
 if (input.count !== undefined && input.count !== 1 && input.count !== 4 && input.count !== 6 && input.count !== 9) throw new Error(POSTER_COUNT_ERROR);
 const id = globalThis.crypto.randomUUID();
 const prompt = input.prompt.trim().slice(0, 4000);
 const cover = input.cover || '';
 const remake = !!input.remake;
 const poster = input.kind === 'image' && !remake;
 if (poster) {
  const board = POSTER_BOARDS[input.ratio];
  if (!board) throw new Error('不支持的画面比例');
  const count = input.count ?? 1;
  const script: StoryCard = { id: `${id}-script`, title: '故事', prompt: '', image: '', position: layoutScript(), messages: [], ...(input.blank === true ? { scriptStudio: { mode: 'general' as const, section: 'outline', issues: [], canvasStarted: false } } : {}) };
  const shots: Shot[] = Array.from({ length: count }, (_, index) => ({
   id: `${id}-${index}`,
   title: index === 0 ? '主图' : `内页 ${String(index + 1).padStart(2, '0')}`,
   prompt: count === 1 ? prompt : '',
   duration: 5,
   movement: ['缓慢推进', '固定镜头', '横向移动', '缓慢拉远'][index % 4],
   image: '',
   position: layoutShot({ id: '', title: '', prompt: '', duration: 5, movement: '', image: '' }, index, input.ratio, false),
   messages: [],
   characters: [],
   scenes: [],
   kind: 'poster',
   layout: { width: board.width, height: board.height, background: '#141414', elements: [] },
  }));
  return { id, title, prompt, kind: input.kind, style: input.style, ratio: input.ratio, cover, updatedAt: Date.now(), favorite: false, script, characters: [], scenes: [], shots, workbook: { design: '', film: '', comic: '', method: '', typeface: '' } };
 }
 if (!STORY_RATIOS.includes(input.ratio)) throw new Error('不支持的画面比例');
 const pipeline = !input.blank && input.kind !== 'audio' && (input.kind !== 'image' || remake || !!prompt);
 const script: StoryCard = { id: `${id}-script`, title: '故事', prompt: input.blank ? '' : prompt, image: '', position: layoutScript(), messages: [], ...(input.blank === true ? { scriptStudio: { mode: 'general' as const, section: 'outline', issues: [], canvasStarted: false } } : {}) };
 const characters = pipeline ? [
  { id: `${id}-char-0`, title: '人物 1', prompt: '', image: cover, position: layoutCharacter(0), messages: [] },
  ...(input.kind === 'image' && !remake ? [] : [{ id: `${id}-char-1`, title: '人物 2', prompt: '', image: '', position: layoutCharacter(1), messages: [] }]),
 ] : [];
 const scenes = pipeline ? [
  { id: `${id}-scene-0`, title: '场地 1', prompt: '', image: cover, position: layoutScene(0), messages: [] },
  ...(input.kind === 'image' && !remake ? [] : [{ id: `${id}-scene-1`, title: '场地 2', prompt: '', image: '', position: layoutScene(1), messages: [] }]),
 ] : [];
 const film = !input.blank && (input.kind === 'video' || (input.kind === 'agent' && !remake));
 const spec = film ? filmShotSpec(input.kind === 'video' ? 'video' : 'story', input.duration === 60 || input.duration === 90 || input.duration === 600 ? input.duration : 30) : null;
 const count = input.blank || input.kind === 'image' || input.kind === 'audio' ? 1 : remake ? 6 : spec ? spec.count : 3;
 const shots = Array.from({ length: count }, (_, index) => ({
  id: `${id}-${index}`,
  title: String(index + 1).padStart(2, '0'),
  prompt: spec ? '' : index === 0 ? prompt : '',
  duration: spec ? spec.seconds : 5,
  movement: ['缓慢推进', '固定镜头', '横向移动', '缓慢拉远'][index % 4],
  image: '',
  position: layoutShot({ id: '', title: '', prompt: '', duration: 5, movement: '', image: '' }, index, input.ratio, pipeline),
  messages: [],
  characters: characters.length ? [characters[index % characters.length].id] : [],
  scenes: scenes.length ? [scenes[index % scenes.length].id] : [],
 }));
 return { id, title, prompt, kind: input.kind, style: input.style, ratio: input.ratio, cover, updatedAt: Date.now(), favorite: false, script, characters, scenes, shots, workbook: { design: '', film: '', comic: '', method: '', typeface: '' } };
}

export function seedProjects(): Project[] {
 return ['潮汐之间', '最后一颗星球', '森林来信'].map((title, index) => {
  const image = assetList[index].image;
  const idea = ideas[[4, 5, 3][index]];
  const extras = [['海边老人', '送信的人'], ['探险者', '远方信号'], ['小精灵', '古树看守人']];
  const places = [['海岸小屋', '暮色海滩'], ['橙红沙海', '天线废墟'], ['发光苔藓', '树洞灯火']];
  const base = createProject({ title, prompt: idea.prompt, kind: 'agent', style: ['电影写实', '电影写实', '手绘动画'][index], ratio: '16:9', cover: image });
  const characters = extras[index].map((name, charIndex) => ({ ...base.characters[charIndex], id: `sample-${index}-char-${charIndex}`, title: name, image: assetList[[3, 5, 2][charIndex]].image, position: layoutCharacter(charIndex) }));
  const scenes = places[index].map((name, sceneIndex) => ({ ...base.scenes[sceneIndex], id: `sample-${index}-scene-${sceneIndex}`, title: name, image: assetList[[index, index + 3][sceneIndex]].image, position: layoutScene(sceneIndex) }));
  return {
   ...base,
   id: `sample-${index}`,
   script: { ...base.script, id: `sample-${index}-script`, title: '故事', prompt: idea.prompt },
   characters,
   scenes,
   updatedAt: Date.now() - [7_200_000, 86_400_000, 259_200_000][index],
   shots: Array.from({ length: [6, 8, 12][index] }, (_, shotIndex) => ({
    id: `sample-${index}-${shotIndex}`,
    title: shotTitles[shotIndex % 4],
    prompt: [idea.prompt, '切换到中景，表现光影与空间的关系。', '微距特写，捕捉画面中的细节与质感。', '镜头缓缓拉远，让情绪停留在画面之中。'][shotIndex % 4],
    duration: [5, 6, 4, 7][shotIndex % 4],
    movement: ['缓慢推进', '固定镜头', '横向移动', '缓慢拉远'][shotIndex % 4],
    image,
    position: layoutShot({ id: '', title: '', prompt: '', duration: 5, movement: '', image: '' }, shotIndex, '16:9', true),
    messages: [],
    characters: [characters[shotIndex % characters.length].id],
    scenes: [scenes[shotIndex % scenes.length].id],
   })),
  };
 });
}

export function formatDuration(seconds: number) {
 const value = Math.max(0, Math.floor(seconds));
 return `${Math.floor(value / 60).toString().padStart(2, '0')}:${(value % 60).toString().padStart(2, '0')}`;
}
export function relativeTime(time: number) {
 const hours = Math.max(0, (Date.now() - time) / 3_600_000);
 return hours < 1 ? '刚刚编辑' : hours < 24 ? `${Math.floor(hours)} 小时前编辑` : hours < 48 ? '昨天编辑' : `${Math.floor(hours / 24)} 天前编辑`;
}
export function displayTitle(title: string) {
 const next = title.replace(/^示例\s*[·•.\s]*/, '').replace(/[（(]导入[）)]/g, '').replace(/\s{2,}/g, ' ').trim();
 return next || title.trim();
}
export function curateProjects(projects: Project[]) {
 const real = projects.filter(project => !project.id.startsWith('sample-'));
 const source = real.length ? real : projects;
 const quiet = (project: Project) => /^(竖幅图片|横幅图片|未命名作品|图片|\d+)$/.test(displayTitle(project.title));
 return [...source].sort((a, b) => Number(quiet(a)) - Number(quiet(b)) || b.updatedAt - a.updatedAt);
}
export function reorderShots(shots: Shot[], source: string, target: string) {
 const from = shots.findIndex(shot => shot.id === source);
 const to = shots.findIndex(shot => shot.id === target);
 if (from < 0 || to < 0 || from === to) return shots;
 const copy = [...shots];
 const [moved] = copy.splice(from, 1);
 copy.splice(to, 0, moved);
 return copy;
}

export function serializeProjects(projects: Project[]): string {
 const images: string[] = [];
 const keys = new Map<string, string>();
 const encode = (image: string) => {
  if (!image) return '';
  let key = keys.get(image);
  if (key) return key;
  key = `@${images.length}`;
  images.push(image);
  keys.set(image, key);
  return key;
 };
 const packCard = (card: StoryCard) => ({ ...card, image: encode(card.image) });
 return JSON.stringify({
  version: 1,
  images,
  projects: projects.map(project => {
   const next = normalizeProject(project);
   return { ...next, cover: encode(next.cover), script: packCard(next.script), characters: next.characters.map(packCard), scenes: next.scenes.map(packCard), shots: next.shots.map(shot => ({ ...shot, image: encode(shot.image) })) };
  }),
 });
}
export function parseProjects(raw: string): Project[] {
 const data = JSON.parse(raw);
 const decodeList = (projects: Project[], images?: string[]) => {
  if (!projects.every(isProject)) throw Error('草稿格式无效');
  if (!images) return projects.map(normalizeProject);
  const decode = (key: string) => {
   if (key === '') return '';
   if (!/^@\d+$/.test(key)) throw Error('无效的图片引用');
   const image = images[Number(key.slice(1))];
   if (typeof image !== 'string') throw Error('图片引用不存在');
   return image;
  };
  const unpack = (card: StoryCard) => ({ ...card, image: decode(card.image) });
  return projects.map(project => {
   const next = normalizeProject(project);
   return { ...next, cover: decode(next.cover), script: unpack(next.script), characters: next.characters.map(unpack), scenes: next.scenes.map(unpack), shots: next.shots.map(shot => ({ ...shot, image: decode(shot.image) })) };
  });
 };
 if (Array.isArray(data)) return decodeList(data);
 if (!data || data.version !== 1 || !Array.isArray(data.images) || !data.images.every((item: unknown) => typeof item === 'string') || !Array.isArray(data.projects)) throw Error('草稿格式无效');
 return decodeList(data.projects, data.images);
}

export function shotFrameHeight(ratio: string): number {
 const [width, height] = ratio.split(':').map(Number);
 const aspect = width > 0 && height > 0 ? width / height : 16 / 9;
 return Math.round(Math.min(400, Math.max(240, MEDIA_CARD_WIDTH / aspect)));
}
export function shotNodeSize(ratio: string) {
 const height = shotFrameHeight(ratio);
 const [width, ratioHeight] = ratio.split(':').map(Number);
 const aspect = width > 0 && ratioHeight > 0 ? width / ratioHeight : 16 / 9;
 return { width: Math.round(Math.min(MEDIA_CARD_WIDTH, height * aspect)), height };
}
export function layoutScript(): Point { return { x: 24, y: 24 }; }
export function layoutCharacter(index: number): Point { return { x: 24 + index * 360, y: 200 }; }
export function layoutScene(index: number): Point { return { x: 24 + index * 560, y: 680 }; }
export function layoutShot(shot: Shot, index: number, ratio: string, pipeline = false): Point {
 const size = shotNodeSize(ratio);
 return shot.position ?? { x: (index % 3) * (size.width + 48), y: (pipeline ? 724 : 200) + Math.floor(index / 3) * (size.height + 120) };
}
// 新分镜卡与已有卡的横向步长。竖幅卡自身只有 225 宽，按自身宽度步进会把新卡挤进第三列，
// 所以这里用固定步长；判定也按同一步长，保证新卡落在空位上。见 scripts/test-studio.mjs 的 "New shots must occupy an empty area"。
export const SHOT_NEW_CARD_PITCH = 320;
export function nextShotPosition(origin: Point, occupied: Point[], ratio: string): Point {
 const size = shotNodeSize(ratio);
 const pitch = Math.max(size.width + 48, SHOT_NEW_CARD_PITCH);
 const separation = size.height + 120;
 const next = { x: origin.x + pitch, y: origin.y };
 for (let attempts = 0; attempts <= occupied.length; attempts++) {
  if (!occupied.some(point => Math.abs(point.x - next.x) < pitch && Math.abs(point.y - next.y) < separation)) return next;
  next.x += pitch;
 }
 return next;
}
export function nextCardPosition(kind: 'character' | 'scene', occupied: Point[]): Point {
 const place = kind === 'character' ? layoutCharacter : layoutScene;
 const width = kind === 'character' ? 220 : 268;
 let index = occupied.length;
 for (let attempts = 0; attempts <= occupied.length + 2; attempts++) {
  const next = place(index);
  if (!occupied.some(point => Math.abs(point.x - next.x) < width && Math.abs(point.y - next.y) < 80)) return next;
  index += 1;
 }
 return place(index);
}
export function hasPipeline(project: Project) {
 const next = normalizeProject(project);
 return next.characters.length + next.scenes.length > 0;
}
export function fillMissingPositions(project: Project): Project {
 const next = normalizeProject(project);
 const pipeline = hasPipeline(next);
 return {
  ...next,
  script: { ...next.script, position: next.script.position ?? layoutScript() },
  characters: next.characters.map((card, index) => ({ ...card, position: card.position ?? layoutCharacter(index) })),
  scenes: next.scenes.map((card, index) => ({ ...card, position: card.position ?? layoutScene(index) })),
  shots: next.shots.map((shot, index) => ({ ...shot, position: shot.position ?? layoutShot({ ...shot, position: undefined }, index, next.ratio, pipeline) })),
 };
}
export function arrangePipeline(project: Project): Project {
 const next = normalizeProject(project);
 const pipeline = hasPipeline(next);
 return {
  ...next,
  script: { ...next.script, position: layoutScript() },
  characters: next.characters.map((card, index) => ({ ...card, position: layoutCharacter(index) })),
  scenes: next.scenes.map((card, index) => ({ ...card, position: layoutScene(index) })),
  shots: next.shots.map((shot, index) => ({ ...shot, position: layoutShot({ ...shot, position: undefined }, index, next.ratio, pipeline) })),
  updatedAt: Date.now(),
 };
}
export function collectGraph(project: Project): GraphNode[] {
 const next = normalizeProject(project);
 const shotSize = shotNodeSize(next.ratio);
 const pipeline = hasPipeline(next);
 return [
  { id: next.script.id, kind: 'script', title: next.script.title, prompt: next.script.prompt, image: next.script.image, position: next.script.position ?? layoutScript(), ...scriptNodeBox(next.script.prompt) },
  ...next.characters.map((card, index) => ({ id: card.id, kind: 'character' as const, title: card.title, prompt: card.prompt, image: card.image, position: card.position ?? layoutCharacter(index), width: NODE_SIZE.character.width, height: NODE_SIZE.character.height + NODE_LABEL })),
  ...next.scenes.map((card, index) => ({ id: card.id, kind: 'scene' as const, title: card.title, prompt: card.prompt, image: card.image, position: card.position ?? layoutScene(index), width: NODE_SIZE.scene.width, height: NODE_SIZE.scene.height + NODE_LABEL })),
  ...next.shots.map((shot, index) => ({ id: shot.id, kind: 'shot' as const, title: shot.title, prompt: shot.prompt, image: shot.image, video: shot.video, position: layoutShot(shot, index, next.ratio, pipeline), width: shotSize.width, height: shotSize.height + NODE_LABEL })),
 ];
}
export function relatedEdges(project: Project, selectedId: string): GraphEdge[] {
 return graphEdges(project).filter(edge => edge.from === selectedId || edge.to === selectedId);
}
export function graphEdges(project: Project): GraphEdge[] {
 const next = normalizeProject(project);
 const edges: GraphEdge[] = [];
 for (const card of next.characters) edges.push({ from: next.script.id, to: card.id });
 for (const card of next.scenes) edges.push({ from: next.script.id, to: card.id });
 for (const shot of next.shots) {
  const characters = shot.characters ?? [];
  const scenes = shot.scenes ?? [];
  for (const id of characters) if (next.characters.some(card => card.id === id)) edges.push({ from: id, to: shot.id });
  for (const id of scenes) if (next.scenes.some(card => card.id === id)) edges.push({ from: id, to: shot.id });
  if (!characters.length && !scenes.length) edges.push({ from: next.script.id, to: shot.id });
 }
 const known = new Set([next.script.id, ...next.characters.map(card => card.id), ...next.scenes.map(card => card.id), ...next.shots.map(shot => shot.id)]);
 for (const link of next.script.scriptStudio?.sequence ?? []) {
  if (!known.has(link.from) || !known.has(link.to) || link.from === link.to) continue;
  if (edges.some(edge => edge.from === link.from && edge.to === link.to)) continue;
  edges.push({ from: link.from, to: link.to });
 }
 return edges;
}
/**
 * Edges leave and enter on the side the two cards actually face.
 * A card placed left of its reference used to draw a line that looped back
 * through its own frame; picking the outward side keeps the line readable.
 */
export function facingAnchors(from: GraphNode, to: GraphNode): { start: Point; end: Point } {
 const fromMid = { x: from.position.x + from.width / 2, y: from.position.y + NODE_LABEL + (from.height - NODE_LABEL) / 2 };
 const toMid = { x: to.position.x + to.width / 2, y: to.position.y + NODE_LABEL + (to.height - NODE_LABEL) / 2 };
 const ahead = toMid.x >= fromMid.x;
 return {
  start: nodeAnchor(from, ahead ? 'right' : 'left'),
  end: nodeAnchor(to, ahead ? 'left' : 'right'),
 };
}
export function nodeAnchor(node: GraphNode, side: 'top' | 'bottom' | 'left' | 'right'): Point {
 const frameTop = node.position.y + NODE_LABEL;
 const frameBottom = node.position.y + Math.max(node.height, frameTop + 1);
 const midY = (frameTop + frameBottom) / 2;
 const midX = node.position.x + node.width / 2;
 if (side === 'left') return { x: node.position.x, y: midY };
 if (side === 'right') return { x: node.position.x + node.width, y: midY };
 if (side === 'top') return { x: midX, y: frameTop };
 return { x: midX, y: frameBottom };
}
export function edgePath(from: Point, to: Point) {
 const dx = Math.max(36, Math.abs(to.x - from.x) * 0.45);
 const sign = to.x >= from.x ? 1 : -1;
 return `M ${from.x} ${from.y} C ${from.x + dx * sign} ${from.y}, ${to.x - dx * sign} ${to.y}, ${to.x} ${to.y}`;
}
export function linkedShotCount(project: Project, cardId: string) {
 return project.shots.filter(shot => shot.characters?.includes(cardId) || shot.scenes?.includes(cardId)).length;
}
export function snapPoint(point: Point, size = 16): Point {
 return { x: Math.round(point.x / size) * size, y: Math.round(point.y / size) * size };
}
export type Box = { x: number; y: number; w: number; h: number };
export function boxFromPoints(a: Point, b: Point): Box {
 const x = Math.min(a.x, b.x);
 const y = Math.min(a.y, b.y);
 return { x, y, w: Math.abs(a.x - b.x), h: Math.abs(a.y - b.y) };
}
export function nodeBox(node: GraphNode): Box {
 return { x: node.position.x, y: node.position.y, w: node.width, h: node.height };
}
export function boxesOverlap(a: Box, b: Box) {
 return a.x < b.x + b.w && a.x + a.w > b.x && a.y < b.y + b.h && a.y + a.h > b.y;
}
export function movedFar(a: Point, b: Point, min = 4) {
 return Math.hypot(a.x - b.x, a.y - b.y) >= min;
}
export function nodesInBox(nodes: GraphNode[], from: Point, to: Point) {
 const box = boxFromPoints(from, to);
 if (box.w < 8 && box.h < 8) return [];
 return nodes.filter(node => boxesOverlap(nodeBox(node), box)).map(node => node.id);
}
export type GuideLine = { axis: 'x' | 'y'; at: number; from: number; to: number };
type AlignRect = { x: number; y: number; w: number; h: number };
function alignEdges(rect: AlignRect, axis: 'x' | 'y') {
 return axis === 'x' ? [rect.x, rect.x + rect.w / 2, rect.x + rect.w] : [rect.y, rect.y + rect.h / 2, rect.y + rect.h];
}
/** Move a group by one shared delta so an edge or center meets a still node. */
export function alignMove(moving: AlignRect[], still: AlignRect[], threshold = 8): { dx: number; dy: number; guides: GuideLine[] } {
 const snap = (axis: 'x' | 'y') => {
  let best: { delta: number; at: number; from: number; to: number } | null = null;
  for (const source of moving) {
   for (const value of alignEdges(source, axis)) {
    for (const target of still) {
     for (const at of alignEdges(target, axis)) {
      const delta = at - value;
      if (Math.abs(delta) > threshold) continue;
      if (best && Math.abs(delta) >= Math.abs(best.delta) - 0.01) continue;
      const start = axis === 'x' ? Math.min(source.y, target.y) : Math.min(source.x, target.x);
      const end = axis === 'x' ? Math.max(source.y + source.h, target.y + target.h) : Math.max(source.x + source.w, target.x + target.w);
      best = { delta, at, from: start - 16, to: end + 16 };
     }
    }
   }
  }
  return best;
 };
 const x = snap('x');
 const y = snap('y');
 return {
  dx: x?.delta ?? 0,
  dy: y?.delta ?? 0,
  guides: [
   ...(x ? [{ axis: 'x' as const, at: x.at, from: x.from, to: x.to }] : []),
   ...(y ? [{ axis: 'y' as const, at: y.at, from: y.from, to: y.to }] : []),
  ],
 };
}
export function canLinkNodes(project: Project, first: string, second: string) {
 if (first === second) return false;
 const next = normalizeProject(project);
 const a = findNode(next, first);
 const b = findNode(next, second);
 if (!a || !b) return false;
 const other = a.kind === 'shot' ? b : a;
 return (a.kind === 'shot' || b.kind === 'shot') && (other.kind === 'character' || other.kind === 'scene');
}
export function linkRefusal(project: Project, first: string, second: string) {
 if (canLinkNodes(project, first, second)) return '';
 const a = findNode(project, first);
 const b = findNode(project, second);
 if (!a || !b) return '这里接不上';
 if (a.kind === 'script' || b.kind === 'script') return '剧本不连线，把人物或场地拖到分镜上';
 if (a.kind === 'shot' && b.kind === 'shot') return '两个分镜之间不连线';
 if (a.kind !== 'shot' && b.kind !== 'shot') return '人物和场地要连到分镜上';
 return '只能把人物或场地连到分镜';
}
export function moveNodes(project: Project, positions: Record<string, Point>): Project {
 let next = project;
 for (const [id, position] of Object.entries(positions)) next = moveNode(next, id, position);
 return next;
}
/** Pointer drags land where they were released. Keyboard nudges use the same exact offset. */
export function placeNodes(project: Project, positions: Record<string, Point>): Project {
 let next = project;
 for (const [id, position] of Object.entries(positions)) next = updateNode(next, id, { position: { x: Math.round(position.x), y: Math.round(position.y) } });
 return next;
}
export type AlignEdge = 'left' | 'center' | 'right' | 'top' | 'middle' | 'bottom';
/**
 * Align a multi-selection against its own bounding box. Only cards named in
 * `ids` move; everything else on the board keeps its place. One command, so
 * one undo step restores the whole alignment.
 */
export function alignSelection(project: Project, ids: string[], edge: AlignEdge): Record<string, Point> {
 const picked = collectGraph(project).filter(node => ids.includes(node.id));
 if (picked.length < 2) return {};
 const left = Math.min(...picked.map(node => node.position.x));
 const right = Math.max(...picked.map(node => node.position.x + node.width));
 const top = Math.min(...picked.map(node => node.position.y));
 const bottom = Math.max(...picked.map(node => node.position.y + node.height));
 const out: Record<string, Point> = {};
 for (const node of picked) {
  const x = edge === 'left' ? left : edge === 'right' ? right - node.width : edge === 'center' ? left + (right - left - node.width) / 2 : node.position.x;
  const y = edge === 'top' ? top : edge === 'bottom' ? bottom - node.height : edge === 'middle' ? top + (bottom - top - node.height) / 2 : node.position.y;
  out[node.id] = { x: Math.round(x), y: Math.round(y) };
 }
 return out;
}
/**
 * Even gaps between the first and last card on an axis. Cards are ordered by
 * their current position, so distributing never reorders the artistic layout
 * the user already made (#1 stays left-most). Needs at least three cards.
 * A selection wider than the space between its outer cards keeps a zero gap
 * rather than overlapping, which would reverse the order on screen.
 */
export function distributeSelection(project: Project, ids: string[], axis: 'x' | 'y'): Record<string, Point> {
 const picked = collectGraph(project).filter(node => ids.includes(node.id));
 if (picked.length < 3) return {};
 const size = (node: GraphNode) => axis === 'x' ? node.width : node.height;
 const sorted = [...picked].sort((a, b) => (axis === 'x' ? a.position.x - b.position.x : a.position.y - b.position.y));
 const start = sorted[0].position[axis];
 const end = sorted[sorted.length - 1].position[axis] + size(sorted[sorted.length - 1]);
 const span = sorted.reduce((sum, node) => sum + size(node), 0);
 const gap = Math.max(0, (end - start - span) / (sorted.length - 1));
 const out: Record<string, Point> = {};
 let cursor = start;
 for (const node of sorted) {
  out[node.id] = axis === 'x' ? { x: Math.round(cursor), y: node.position.y } : { x: node.position.x, y: Math.round(cursor) };
  cursor += size(node) + gap;
 }
 return out;
}
export function emptyImageIds(project: Project) {
 const next = normalizeProject(project);
 if (next.kind === 'audio') return [];
 return [
  ...next.characters.filter(card => !card.image).map(card => card.id),
  ...next.scenes.filter(card => !card.image).map(card => card.id),
  ...next.shots.filter(shot => !shot.image).map(shot => shot.id),
 ];
}
export function neighborShot(project: Project, id: string, step: number) {
 const shots = normalizeProject(project).shots;
 const index = shots.findIndex(shot => shot.id === id);
 if (!shots.length) return null;
 if (index < 0) return shots[step > 0 ? 0 : shots.length - 1].id;
 const next = index + step;
 if (next < 0 || next >= shots.length) return null;
 return shots[next].id;
}
/** Cards that can leave the board. The story card stays, even inside a multi-selection. */
export function canvasNodeIds(project: Project, ids: string[]): string[] {
 const next = normalizeProject(project);
 const known = new Set([...next.characters, ...next.scenes, ...next.shots].map(card => card.id));
 const seen = new Set<string>();
 const out: string[] = [];
 for (const id of ids) {
  if (seen.has(id) || !known.has(id)) continue;
  seen.add(id);
  out.push(id);
 }
 return out;
}
export function removeNodes(project: Project, ids: string[]): Project {
 const next = normalizeProject(project);
 const remove = new Set(canvasNodeIds(next, ids));
 if (!remove.size) return project;
 return {
  ...next,
  characters: next.characters.filter(card => !remove.has(card.id)),
  scenes: next.scenes.filter(card => !remove.has(card.id)),
  shots: next.shots.filter(shot => !remove.has(shot.id)).map(shot => ({ ...shot, characters: shot.characters?.filter(id => !remove.has(id)), scenes: shot.scenes?.filter(id => !remove.has(id)) })),
  updatedAt: Date.now(),
 };
}
/** Plain-text marker written to the system clipboard so the next paste is a node paste, not a leftover image. */
export const NODE_CLIPBOARD_MARKER = "orafo-nodes";
const PASTE_STEP = 48;
type CopiedCard = {
 kind: "character" | "scene";
 sourceId: string;
 title: string;
 prompt: string;
 position: Point;
 messages: ChatTurn[];
 filmContinuity?: FilmContinuity;
};
type CopiedShot = {
 kind: "shot";
 sourceId: string;
 title: string;
 prompt: string;
 duration: number;
 movement: string;
 position: Point;
 messages: ChatTurn[];
 characters: string[];
 scenes: string[];
 notes?: string;
 poster: boolean;
 layout?: PosterLayout;
 layouts?: Record<string, PosterLayout>;
 dialogueSpeakerId?: string | null;
 filmContinuity?: FilmContinuity;
};
export type NodeClipboard = { items: Array<CopiedCard | CopiedShot>; pastes: number };

function copiedMessages(messages: ChatTurn[] | undefined): ChatTurn[] {
 return normalizeMessages(messages).slice(-40).map(message => ({ role: message.role, text: message.text.slice(0, 4000) }));
}
function copiedTitle(title: string) {
 const trimmed = title.trim() || "未命名";
 const named = trimmed.endsWith("副本") ? trimmed : `${trimmed} 副本`;
 return named.slice(0, 50);
}
function cloneContinuity(value: FilmContinuity | undefined): FilmContinuity | undefined {
 if (!value) return undefined;
 try { return parseFilmContinuity(structuredClone(value)); } catch { return undefined; }
}
function cloneLayout(value: PosterLayout | undefined): PosterLayout | undefined {
 if (!value) return undefined;
 try { return structuredClone(value); } catch { return undefined; }
}
function remapContinuity(value: FilmContinuity | undefined, ids: Map<string, string>): FilmContinuity | undefined {
 if (!value) return undefined;
 const copy = structuredClone(value);
 if (copy.kind === "shot") {
  const shot = copy as FilmShotContinuity;
  shot.sceneId = ids.get(shot.sceneId) ?? shot.sceneId;
  const mapActors = (actors: FilmShotContinuity["startState"]["actors"]) => actors.map(actor => ({ ...actor, actorId: ids.get(actor.actorId) ?? actor.actorId }));
  shot.startState = { ...shot.startState, actors: mapActors(shot.startState.actors) };
  shot.endState = { ...shot.endState, actors: mapActors(shot.endState.actors) };
  if (shot.action.actorId) shot.action = { ...shot.action, actorId: ids.get(shot.action.actorId) ?? shot.action.actorId };
  if (shot.action.target?.kind === "actor") shot.action = { ...shot.action, target: { kind: "actor", id: ids.get(shot.action.target.id) ?? shot.action.target.id } };
 }
 try { return parseFilmContinuity(copy); } catch { return undefined; }
}
/**
 * Snapshot of the selected cards. The adopted picture and its take stay on the
 * original; a paste is a new card with the same writing, links and layout.
 */
export function captureNodeClipboard(project: Project, ids: string[]): NodeClipboard | null {
 const next = normalizeProject(project);
 const graph = collectGraph(next);
 const items: NodeClipboard["items"] = [];
 for (const id of canvasNodeIds(next, ids)) {
  const position = graph.find(node => node.id === id)?.position ?? { x: 40, y: 40 };
  const character = next.characters.find(card => card.id === id);
  const scene = next.scenes.find(card => card.id === id);
  const card = character ?? scene;
  if (card) {
   const continuity = cloneContinuity(card.filmContinuity);
   items.push({
    kind: character ? "character" : "scene",
    sourceId: id,
    title: card.title,
    prompt: card.prompt,
    position: { ...position },
    messages: copiedMessages(card.messages),
    ...(continuity ? { filmContinuity: continuity } : {}),
   });
   continue;
  }
  const shot = next.shots.find(item => item.id === id);
  if (!shot) continue;
  const continuity = cloneContinuity(shot.filmContinuity);
  const layout = shot.kind === "poster" ? cloneLayout(shot.layout) : undefined;
  const layouts = shot.kind === "poster" && shot.layouts ? cloneLayoutMap(shot.layouts) : undefined;
  items.push({
   kind: "shot",
   sourceId: id,
   title: shot.title,
   prompt: shot.prompt,
   duration: shot.duration > 0 ? shot.duration : 5,
   movement: shot.movement || "固定镜头",
   position: { ...position },
   messages: copiedMessages(shot.messages),
   characters: [...(shot.characters ?? [])],
   scenes: [...(shot.scenes ?? [])],
   ...(shot.notes ? { notes: shot.notes.slice(0, 600) } : {}),
   poster: shot.kind === "poster",
   ...(layout ? { layout } : {}),
   ...(layouts ? { layouts } : {}),
   ...(shot.dialogueSpeakerId !== undefined ? { dialogueSpeakerId: shot.dialogueSpeakerId } : {}),
   ...(continuity ? { filmContinuity: continuity } : {}),
  });
 }
 return items.length ? { items, pastes: 0 } : null;
}
function cloneLayoutMap(layouts: Record<string, PosterLayout>): Record<string, PosterLayout> | undefined {
 try { return structuredClone(layouts); } catch { return undefined; }
}
function pasteShift(clipboard: NodeClipboard, at?: Point): Point {
 const minX = Math.min(...clipboard.items.map(item => item.position.x));
 const minY = Math.min(...clipboard.items.map(item => item.position.y));
 if (at) return { x: at.x - minX, y: at.y - minY };
 const step = PASTE_STEP * (clipboard.pastes + 1);
 return { x: step, y: step };
}
/** Place a fresh copy of the clipboard. Each paste steps further down-right so repeats do not stack. */
export function pasteNodeClipboard(project: Project, clipboard: NodeClipboard, at?: Point): { project: Project; created: string[]; clipboard: NodeClipboard } {
 if (!clipboard.items.length) return { project, created: [], clipboard };
 const next = normalizeProject(project);
 const ids = new Map(clipboard.items.map(item => [item.sourceId, globalThis.crypto.randomUUID()]));
 const shift = pasteShift(clipboard, at);
 const mapRef = (id: string) => ids.get(id) ?? id;
 const keepCharacter = (id: string) => ids.has(id) || next.characters.some(card => card.id === id);
 const keepScene = (id: string) => ids.has(id) || next.scenes.some(card => card.id === id);
 const characters = [...next.characters];
 const scenes = [...next.scenes];
 const shots = [...next.shots];
 const created: string[] = [];
 for (const item of clipboard.items) {
  const newId = ids.get(item.sourceId);
  if (!newId) continue;
  const position = snapPoint({ x: item.position.x + shift.x, y: item.position.y + shift.y });
  const messages = item.messages.map(message => ({ ...message }));
  const continuity = remapContinuity(item.filmContinuity, ids);
  if (item.kind === "character" || item.kind === "scene") {
   const card: StoryCard = {
    id: newId,
    title: copiedTitle(item.title),
    prompt: item.prompt.slice(0, 24000),
    image: "",
    position,
    messages,
    ...(continuity ? { filmContinuity: continuity } : {}),
   };
   if (item.kind === "character") characters.push(card);
   else scenes.push(card);
  } else if (item.kind === "shot") {
   let dialogueSpeakerId = item.dialogueSpeakerId;
   if (dialogueSpeakerId) {
    if (ids.has(dialogueSpeakerId)) dialogueSpeakerId = ids.get(dialogueSpeakerId) ?? null;
    else if (!keepCharacter(dialogueSpeakerId)) dialogueSpeakerId = null;
   }
   const shot: Shot = {
    id: newId,
    title: copiedTitle(item.title),
    prompt: item.prompt.slice(0, 24000),
    duration: item.duration > 0 ? item.duration : 5,
    movement: item.movement || "固定镜头",
    image: "",
    position,
    messages,
    characters: item.characters.filter(keepCharacter).map(mapRef),
    scenes: item.scenes.filter(keepScene).map(mapRef),
    ...(item.notes ? { notes: item.notes } : {}),
    ...(item.poster ? { kind: "poster" as const } : {}),
    ...(item.layout ? { layout: structuredClone(item.layout) } : {}),
    ...(item.layouts ? { layouts: structuredClone(item.layouts) } : {}),
    ...(dialogueSpeakerId !== undefined ? { dialogueSpeakerId } : {}),
    ...(continuity ? { filmContinuity: continuity } : {}),
   };
   shots.push(shot);
  }
  created.push(newId);
 }
 if (!created.length) return { project, created: [], clipboard };
 return {
  project: { ...next, characters, scenes, shots, updatedAt: Date.now() },
  created,
  clipboard: { items: clipboard.items, pastes: clipboard.pastes + 1 },
 };
}
export function duplicateNodes(project: Project, ids: string[]): { project: Project; created: string[] } {
 let next = normalizeProject(project);
 const created: string[] = [];
 const graph = collectGraph(next);
 ids.forEach((id, index) => {
  const meta = findNode(next, id);
  if (!meta || meta.kind === 'script') return;
  const newId = globalThis.crypto.randomUUID();
  const origin = graph.find(node => node.id === id)?.position ?? { x: 40, y: 40 };
  const position = snapPoint({ x: origin.x + 48 + index * 16, y: origin.y + 48 + index * 16 });
  if (meta.kind === 'shot') {
   const source = next.shots.find(shot => shot.id === id);
   if (!source) return;
   const copy: Shot = { ...source, id: newId, title: `${source.title} 副本`.slice(0, 50), image: '', position, messages: [...(source.messages ?? [])] };
   delete copy.takeId;
   next = { ...next, shots: [...next.shots, copy], updatedAt: Date.now() };
   created.push(newId);
   return;
  }
  const card = { id: newId, title: meta.title, prompt: meta.prompt, image: '', position, messages: [...meta.messages] };
  next = meta.kind === 'character'
   ? { ...next, characters: [...next.characters, card], updatedAt: Date.now() }
   : { ...next, scenes: [...next.scenes, card], updatedAt: Date.now() };
  created.push(newId);
 });
 return { project: next, created };
}
export function findNode(project: Project, id: string): { kind: NodeKind; title: string; prompt: string; image: string; messages: ChatTurn[] } | null {
 const next = normalizeProject(project);
 if (next.script.id === id) return { kind: 'script', title: next.script.title, prompt: next.script.prompt, image: next.script.image, messages: next.script.messages ?? [] };
 const character = next.characters.find(card => card.id === id);
 if (character) return { kind: 'character', title: character.title, prompt: character.prompt, image: character.image, messages: character.messages ?? [] };
 const scene = next.scenes.find(card => card.id === id);
 if (scene) return { kind: 'scene', title: scene.title, prompt: scene.prompt, image: scene.image, messages: scene.messages ?? [] };
 const shot = next.shots.find(item => item.id === id);
 if (shot) return { kind: 'shot', title: shot.title, prompt: shot.prompt, image: shot.image, messages: shot.messages ?? [] };
 return null;
}
export function updateNode(project: Project, id: string, change: Partial<StoryCard & Shot>): Project {
 const next = normalizeProject(project);
 if (next.script.id === id) return { ...next, script: { ...next.script, ...change }, prompt: change.prompt ?? next.prompt, updatedAt: Date.now() };
 if (next.characters.some(card => card.id === id)) return { ...next, characters: next.characters.map(card => card.id === id ? { ...card, ...change } : card), updatedAt: Date.now() };
 if (next.scenes.some(card => card.id === id)) return { ...next, scenes: next.scenes.map(card => card.id === id ? { ...card, ...change } : card), updatedAt: Date.now() };
 return { ...next, shots: next.shots.map(shot => shot.id === id ? { ...shot, ...change } : shot), updatedAt: Date.now() };
}
export function moveNode(project: Project, id: string, position: Point): Project {
 return updateNode(project, id, { position: snapPoint(position) });
}
export function unlinkSequence(project: Project, a: string, b: string): Project {
 const next = normalizeProject(project);
 const studio = next.script.scriptStudio;
 const sequence = studio?.sequence ?? [];
 if (!sequence.some(link => (link.from === a && link.to === b) || (link.from === b && link.to === a))) return project;
 return { ...next, script: { ...next.script, scriptStudio: { ...studio!, sequence: sequence.filter(link => !((link.from === a && link.to === b) || (link.from === b && link.to === a))) } }, updatedAt: Date.now() };
}
export function linkSequence(project: Project, from: string, to: string): Project {
 if (!from || !to || from === to) return project;
 const next = normalizeProject(project);
 if (!findNode(next, from) || !findNode(next, to)) return project;
 const studio = next.script.scriptStudio ?? { mode: 'general' as const, section: 'outline', issues: [] as string[] };
 const sequence = studio.sequence ?? [];
 if (sequence.some(link => link.from === from && link.to === to)) return project;
 return { ...next, script: { ...next.script, scriptStudio: { ...studio, sequence: [...sequence, { from, to }].slice(-200) } }, updatedAt: Date.now() };
}
export function toggleNodeLink(project: Project, first: string, second: string): Project {
 if (first === second) return project;
 const next = normalizeProject(project);
 const a = findNode(next, first);
 const b = findNode(next, second);
 if (!a || !b) return project;
 const shot = a.kind === 'shot' ? next.shots.find(item => item.id === first) : b.kind === 'shot' ? next.shots.find(item => item.id === second) : null;
 const other = a.kind === 'shot' ? b : a;
 const otherId = a.kind === 'shot' ? second : first;
 if (!shot || (other.kind !== 'character' && other.kind !== 'scene')) return project;
 const key = other.kind === 'character' ? 'characters' : 'scenes';
 const current = shot[key] ?? [];
 const linked = current.includes(otherId) ? current.filter(id => id !== otherId) : [...current, otherId];
 return { ...next, shots: next.shots.map(item => item.id === shot.id ? { ...item, [key]: linked } : item), updatedAt: Date.now() };
}
export function seedEmptyPrompts(project: Project, idea?: string): Project {
 const next = normalizeProject(project);
 const story = (idea || next.script.prompt || next.prompt).trim();
 if (!story) return next;
 const clip = story.replace(/\s+/g, ' ').slice(0, 72);
 return {
  ...next,
  characters: next.characters.map((card, index) => card.prompt.trim() ? card : { ...card, prompt: `根据「${clip}」设定人物 ${index + 1} 的外貌、衣服和标志物。` }),
  scenes: next.scenes.map((card, index) => card.prompt.trim() ? card : { ...card, prompt: `根据「${clip}」设定场地 ${index + 1} 的空间、光线和天气。` }),
  shots: next.shots.map((shot, index) => shot.prompt.trim() ? shot : { ...shot, prompt: `第 ${index + 1} 镜，承接「${clip}」。写清谁在场、景别、动作和情绪。运镜：${shot.movement}。` }),
  updatedAt: Date.now(),
 };
}
export function applyAgentNote(project: Project, id: string, request: string): Project {
 const text = request.trim();
 if (!text) return project;
 const meta = findNode(project, id);
 if (!meta) return project;
 const reply = meta.kind === 'script'
  ? `记下了。我会按「${text.slice(0, 24)}」收故事，人物和场地跟着这条线走。`
  : meta.kind === 'character'
   ? `「${meta.title}」按你的补充改。关联分镜里还没出图的，会跟这张设定走。`
   : meta.kind === 'scene'
    ? `场地「${meta.title}」记下了。光线、空间和天气会带到还没填的分镜。`
    : `这一镜按「${text.slice(0, 24)}」改。人物和场地还连着的话，会一起看。`;
 const messages: ChatTurn[] = [...meta.messages, { role: 'user', text }, { role: 'agent', text: reply }];
 const prompt = meta.prompt.trim() ? `${meta.prompt}\n补充要求：${text}` : text;
 let next = updateNode(project, id, { messages, prompt });
 if (meta.kind === 'script') next = seedEmptyPrompts(next, text);
 return next;
}
export function parseImportedProject(raw: string): Project {
 let project: Project | undefined;
 const data = JSON.parse(raw);
 if (isProject(data)) project = normalizeProject(data);
 else {
  const list = parseProjects(raw);
  project = list[0];
 }
 if (!project) throw new Error('文件里没有项目');
 return duplicateProject(project, '导入');
}
export function duplicateProject(project: Project, suffix = '副本'): Project {
 const next = normalizeProject(project);
 const ids = new Map<string, string>();
 const fresh = (id: string) => {
  const value = globalThis.crypto.randomUUID();
  ids.set(id, value);
  return value;
 };
 const script = { ...next.script, id: fresh(next.script.id), messages: [...(next.script.messages ?? [])] };
 const characters = next.characters.map(card => ({ ...card, id: fresh(card.id), messages: [...(card.messages ?? [])], filmImageReviews: undefined }));
 const scenes = next.scenes.map(card => ({ ...card, id: fresh(card.id), messages: [...(card.messages ?? [])], filmImageReviews: undefined }));
 const shots = next.shots.map(shot => ({
  ...shot,
  id: fresh(shot.id),
  filmImageReviews: undefined,
  messages: [...(shot.messages ?? [])],
  characters: (shot.characters ?? []).map(id => ids.get(id) ?? id),
  scenes: (shot.scenes ?? []).map(id => ids.get(id) ?? id),
  ...(shot.filmContinuity?.kind === 'shot' ? { filmContinuity: {
   ...structuredClone(shot.filmContinuity), sceneId: ids.get(shot.filmContinuity.sceneId) ?? shot.filmContinuity.sceneId,
   startState: { ...structuredClone(shot.filmContinuity.startState), actors: shot.filmContinuity.startState.actors.map(actor => ({ ...actor, actorId: ids.get(actor.actorId) ?? actor.actorId })) },
   endState: { ...structuredClone(shot.filmContinuity.endState), actors: shot.filmContinuity.endState.actors.map(actor => ({ ...actor, actorId: ids.get(actor.actorId) ?? actor.actorId })) },
   action: { ...shot.filmContinuity.action, ...(shot.filmContinuity.action.actorId ? { actorId: ids.get(shot.filmContinuity.action.actorId) ?? shot.filmContinuity.action.actorId } : {}), ...(shot.filmContinuity.action.target?.kind === 'actor' ? { target: { kind: 'actor' as const, id: ids.get(shot.filmContinuity.action.target.id) ?? shot.filmContinuity.action.target.id } } : {}) },
  } } : {}),
 }));
 if (script.scriptStudio?.nodeSessions) {
  const nodeSessions = Object.fromEntries(Object.entries(script.scriptStudio.nodeSessions).flatMap(([id, session]) => {
   const copiedId = ids.get(id);
   return copiedId ? [[copiedId, { messages: normalizeMessages(session.messages).slice(-40).map(message => ({ ...message, text: message.text.slice(0, 4000) })), issues: [...session.issues] }]] : [];
  }));
  script.scriptStudio = { ...script.scriptStudio, nodeSessions };
 }
 if (script.scriptStudio) {
  const { conversationHistory: _history, conversationHeads: _heads, ...studio } = script.scriptStudio;
  script.scriptStudio = { ...studio, ...remapConversationMetadata(script.scriptStudio, ids) };
 }
 return { ...next, id: globalThis.crypto.randomUUID(), title: `${next.title} ${suffix}`.slice(0, 60), updatedAt: Date.now(), favorite: false, script, characters, scenes, shots };
}
