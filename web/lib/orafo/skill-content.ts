import type { Skill } from '../studio.ts';
import { BRAND_NAME } from '../brand';
import { markStaticSampleDraft } from './static-sample-example-attrs-honesty';

export type SkillGuide = {
 outcome: string;
 inputs: { name: string; required: boolean; help: string }[];
 outputs: { title: string; detail: string }[];
 checks: string[];
 boundaries: string[];
 example: { presentation: 'proposal' | 'sequence' | 'columns' | 'grid' | 'prose'; input: string; output: string; isExample: true; sample: true };
 source: { label: string; url?: string; note: string };
};

type GuideDefinition = Omit<SkillGuide, 'source'> & { source?: SkillGuide['source'] };

export const skillUseNotice = '使用后创建项目并带入文字创作规则；不会自动调用模型。图片、视频、音频生成与收费需另行确认，结果审阅后才采用。';

const sharedBoundaries = [
 '本页提供文字创作方法。媒体、首帧、剪辑和成片按现有入口与闸门执行；有真实文件并核对后才称交付。',
 '付费调用须另行确认，候选审阅后采用。失败或未知只查原任务 ID，不换 ID 重发，不自动扩大预算或覆盖活跃稿。',
 '先写清本轮材料和处理范围，逐项列出完成与缺口；未读材料和未验结果不计入完成。',
];

const builtinSource: SkillGuide['source'] = {
 label: `${BRAND_NAME} 内置方法`,
 note: '按当前创作工序编写；下方输入与输出为原创静态示意，未调用模型或生成媒体。',
};
const rewrittenSource: SkillGuide['source'] = {
 label: '公开创作流程改写',
 note: '依据公开流程重新编写，非原包，原始出处待补。示例为本页编写的静态示意，未运行生成。',
};

const definitions: Record<string, GuideDefinition> = {
 'story-short': {
  outcome: '把一句故事拆成可审阅的剧本、角色表、场景表和连续分镜方案。',
  inputs: [
   { name: '故事想法', required: true, help: '谁想得到什么、被什么阻碍；一句话即可。' },
   { name: '时长与结尾', required: false, help: '说明目标片长和希望留下的情绪；缺少时先提出可改的假设。' },
   { name: '形象参考', required: false, help: '有参考就说明它锁住脸、服装还是空间。' },
  ],
  outputs: [{ title: '短片剧本', detail: '人物目标、冲突、逐场动作与对白。' }, { title: '制作拆解', detail: '角色、场景与逐镜的景别、动作、情绪和衔接。' }],
  checks: ['人物的决定推动冲突和结尾。', '每镜只承载一个主要动作，人物与场地能前后对上。', '对白、动作与停顿能放进目标片长，超时先缩事件。'],
  boundaries: ['先交文字方案；角色图、分镜图和短片文件各自经过生成与审阅。', '用户没有给参考时，不声称已锁定真实人物形象。'],
  example: { presentation: 'sequence', input: '海边老人收到未来的信，30 秒，无对白，结尾温暖。', output: '结构示意\nSC01 海边小屋：老人发现信封。\nSC02 信纸：明天会开花。\nSC03 次日窗前：他为一盆枯枝浇水。\n再分别列人物、场景和衔接表，尚无画面文件。' },
 },
 remake: {
  outcome: '把可读取的参考拆成镜头结构，再写出替换主体后的再创作方案。',
  inputs: [
   { name: '参考材料', required: true, help: '可读取的视频、连续截图或带时间码的描述；链接打不开需补材料。' },
   { name: '替换主体', required: true, help: '给角色或产品资料，并列出必须保留的识别点。' },
   { name: '保留与改动', required: false, help: '点名要保留的景别、节奏、转场和希望改掉的内容。' },
  ],
  outputs: [{ title: '参考拆解表', detail: '按可见片段记录时间、景别、运动、动作及节奏；观察和推断分列。' }, { title: '再创作分镜', detail: '每镜对照保留项、替换项和新的连续性要求。' }],
  checks: ['每条参考判断能回到画面或时间码。', '替换后动作仍有因果，空间和目光方向能接上。', '参考没有提供的声音与镜头不被写成已观察。'],
  boundaries: ['参考不可读就先交缺料清单，不凭片名猜全片。', '复刻的是结构分析方法，不承诺逐像素还原或生成成功。'],
  example: { presentation: 'sequence', input: '给三张连续截图。保留全景→手部特写→背影，主角换成海边老人。', output: '对照示意\n01 全景：保留进门方向，换成老人回屋。\n02 特写：保留手部动作，替换为拆信。\n03 背影：保留停顿，替换为望向海面。\n未提供原片，剪辑时长待补。' },
 },
 grid: {
  outcome: '用九个关键镜头把故事结构看清，再提出有理由的筛选方案。',
  inputs: [{ name: '故事想法', required: true, help: '说明主角、事件与结尾；不确定的部分可留作问题。' }, { name: '时长与保留点', required: false, help: '要压成多长，哪一个动作或反转必须留下。' }],
  outputs: [{ title: '九格文字故事板', detail: '01–09 编号，每格一件事，包含景别、人物和衔接。' }, { title: '筛选说明', detail: '建议留下的四至六格、舍弃理由及删后如何接续。' }],
  checks: ['九格有开端、升级、转折和收束，不是九个同义画面。', '格间人物、道具与动作有来路。', '缩到四至六格后仍能看懂关键因果。'],
  boundaries: ['九格先交文字结构；未生成图片不称九宫格图已完成。', '筛选是建议，后续分镜以用户选择的格子为准。'],
  example: { presentation: 'grid', input: '快递员雨夜送错信，发现门后的人正等这封信。先拆九格。', output: '结构示意\n01 找门牌；02 信封受潮；03 敲错门；04 门内停顿；05 旧照片；06 认出笔迹；07 递信；08 收信人落泪；09 快递员离开。\n建议保留 01/03/05/07/09，照片的因果仍需交代。' },
 },
 'anime-twist': {
  outcome: '先让误会与揭晓成立，再写适合竖屏的短对白和段落分镜。',
  inputs: [{ name: '误会与反转', required: true, help: '观众开始相信什么，结尾揭开什么；可先给一个方向。' }, { name: '角色与语气', required: false, help: '角色关系、吐槽程度、形象参考和不能改的设定。' }, { name: '目标时长', required: false, help: '不提供时先建议段落分配，不把对白塞满。' }],
  outputs: [{ title: '反转剧本', detail: '开头误会、埋入的线索、揭晓与简短对白。' }, { title: '段落分镜', detail: '按开端、升级、揭晓写表情、场景与动作。' }],
  checks: ['反转前有可回看的线索，揭晓不靠新人物临时解释。', '主要台词能一口说完，给表情留时间。', '9:16 里主要人物和反转物件能同时被看懂。'],
  boundaries: ['不把段落分镜或画布连线当成已合成短片。', '角色夸张表情服从既定身份，不用无关反转替换用户主题。'],
  example: { presentation: 'sequence', input: '社畜以为要被开除，结果是庆功宴；20 秒，克制吐槽。', output: '结构示意\n0–5 秒：抱纸箱进门，问“现在就走？”\n5–12 秒：同事默默让出通道。\n12–20 秒：灯亮，蛋糕写着他的名字；他说“那箱子先借我装蛋糕。”\n这是对白与分段草案。' },
 },
 'film-mood': {
  outcome: '把一种情绪变成有进入、停留和收束的镜头方案。',
  inputs: [{ name: '情绪或地点', required: true, help: '给一个具体空间，或说希望观众带走什么感觉。' }, { name: '光线与节奏参考', required: false, help: '说明时间、天气、片长及参考中的具体可见特征。' }],
  outputs: [{ title: '视觉基准', detail: '空间、主光方向、色温、人物入画方式和对白上限。' }, { title: '情绪分镜', detail: '每镜一个动作，写停顿长度、景别变化和最后的落点。' }],
  checks: ['情绪由动作、光和停留产生，不靠连续形容词。', '同一空间的光源和人物行进方向一致。', '收束镜头能结束这一段，而非重复开场空镜。'],
  boundaries: ['只描述已给参考中能核对的视觉特征，不编作者意图。', '镜头方案不代表运镜、光影或媒体文件已生成。'],
  example: { presentation: 'sequence', input: '雨后未来城市，孤独但不绝望，25 秒，无对白。', output: '分镜示意\n远景：一个人走进雨停的街道。\n中景：他停在仍亮着灯的店前。\n背影：门被推开，暖光照到鞋边；停两秒。\n基准为冷街道与单一暖光源，尚无视频。' },
 },
 turnaround: {
  outcome: '建立同一个角色的正、侧、背三面设定与不变项清单。',
  inputs: [{ name: '角色描述', required: true, help: '年龄感、体态、服装、主色及最重要的识别物。' }, { name: '形象参考', required: false, help: '指定哪张图是基准，参考只锁指定特征。' }],
  outputs: [{ title: '角色基准', detail: '轮廓、比例、配色、服装结构和标志物的位置。' }, { title: '三面出图说明', detail: '正面、侧面、背面分别写可见结构与统一构图要求。' }],
  checks: ['三面的身高比例、服装颜色与配件数量一致。', '侧面交代轮廓，背面交代服装与配件结构。', '不把某一面隐藏的结构编成已由参考确认。'],
  boundaries: ['无图片时交设定与提示词；实际三视图候选需生成后逐面审阅。', '不扩展剧情或额外换装，隐藏结构的设计标为新增。'],
  example: { presentation: 'columns', input: '圆润小机器人，发光双眼，旧红背包，三面同一比例。', output: '设定示意\n正：双眼同高，背带从双肩落下。\n侧：圆腹轮廓，背包厚度待设计。\n背：红背包居中，左右肩带相接。\n背包厚度标为新增设定，尚无三视图文件。' },
 },
 merch: {
  outcome: '把已定角色展开成用途不同、识别一致的系列周边方案。',
  inputs: [{ name: '角色基准', required: true, help: '角色图或明确描述，列五官、配色与不可换的标志物。' }, { name: '周边用途', required: false, help: '选择海报、徽章、立牌或包装，以及需要的尺寸。' }],
  outputs: [{ title: '系列一致性表', detail: '所有画面共用的脸、主色、形态和标志物。' }, { title: '用途设计说明', detail: '逐项写构图、留白、裁切与展示重点，尺寸不明则注明。' }],
  checks: ['缩成徽章后仍能认出角色。', '立牌的全身轮廓完整，海报文字区有明确留白。', '系列只变用途和构图，不悄悄改变人设。'],
  boundaries: ['展示方案不等于可直接生产的刀模或印刷文件。', '缺尺寸、材质和出血要求时不声称满足工厂交付。'],
  example: { presentation: 'columns', input: '沿用红背包机器人，做徽章、立牌与方形海报。', output: '用途示意\n徽章：头肩像，双眼与红背带仍可见。\n立牌：完整站姿，背包露出侧缘。\n海报：人物靠下，标题区留空。\n印刷尺寸与刀模尚未提供。' },
 },
 views: {
  outcome: '把同一空间写成可以对照的正面、侧面和过肩机位。',
  inputs: [{ name: '场地描述', required: true, help: '门窗、主要陈设、出入口和人物活动区。' }, { name: '环境基准', required: false, help: '主场景图、时间、天气与光源方向。' }],
  outputs: [{ title: '空间基准表', detail: '固定建筑结构、陈设相对位置与主光方向。' }, { title: '三机位说明', detail: '建立、侧向和过肩视角的朝向、可见区域与遮挡关系。' }],
  checks: ['换机位后门窗与主要陈设的相对位置一致。', '人物过肩方向与对视轴线能解释。', '每张参考未显示的区域单列待设计，不假装已知。'],
  boundaries: ['多视角说明不等于可度量三维重建。', '新机位图须审阅，不能仅凭文字认为空间已一致。'],
  example: { presentation: 'columns', input: '清晨雨后面包店，门在左，柜台靠右，后墙一盏暖灯。', output: '机位示意\n正面：左门、右柜台同框。\n侧面：沿柜台向门拍，暖灯仍在后墙。\n过肩：顾客肩后看店员，门位于画外左侧。\n屋内深度未测量。' },
 },
 'product-ad': {
  outcome: '围绕一个有依据的卖点，写清产品特写、使用情境与收束。',
  inputs: [{ name: '产品基准图', required: true, help: '包装、形制、颜色与标志以此为准；无图先补材料。' }, { name: '卖点与依据', required: true, help: '一句主卖点，注明来自产品资料还是创意表达。' }, { name: '受众和投放规格', required: false, help: '使用人群、渠道、片长、比例和行动点。' }],
  outputs: [{ title: '广告创意简报', detail: '受众、单一卖点、使用情境与不能改的产品特征。' }, { title: '展示分镜与文案', detail: '产品特写、使用动作、人物反应和一次品牌收束。' }],
  checks: ['卖点能回到产品资料，感受描写不冒充性能数据。', '每镜产品形制、文字与色彩保持一致。', '品牌信息和行动点清楚，旁白不重复画面。'],
  boundaries: ['不编疗效、销量、折扣或测试成绩。', '广告方案不等于已生成视频，也不构成品牌发布授权。'],
  example: { presentation: 'sequence', input: '产品图已给，木质香调香水，面向下班后想安静一下的人。15 秒。', output: '创意示意\n0–4 秒：瓶身特写，保留原包装。\n4–11 秒：玄关放下钥匙，空间安静下来。\n11–15 秒：产品与品牌一次收束。\n“安静下来”是氛围表达，不写功效承诺。' },
 },
 'game-ad': {
  outcome: '以一个真实核心操作，组织三秒钩子、玩法证明和行动点。',
  inputs: [{ name: '游戏资料', required: true, help: '截图、录屏或规则描述，注明哪些是实际玩法。' }, { name: '主推操作', required: true, help: '只选一个核心玩法与对应爽点。' }, { name: '投放规格', required: false, help: '片长、渠道、画幅以及下载或预约动作。' }],
  outputs: [{ title: '投放结构', detail: '钩子、一次核心操作、明确反馈与结束行动点。' }, { title: '画面字幕表', detail: '每段的游戏状态、动作结果、短字幕与时间分配。' }],
  checks: ['广告展示的操作与提供的游戏规则一致。', '不懂游戏的人能看懂操作前后变化。', '结尾行动点只有一个，字幕不挡住关键反馈。'],
  boundaries: ['不把概念动画伪装成真实实机或保证收益。', '没有录屏时只交结构草案，玩法表现标为待核对。'],
  example: { presentation: 'sequence', input: '像素冒险，核心是 Boss 抬手瞬间格挡。12 秒，结尾预约。', output: '投放示意\n0–3 秒：低血量，Boss 抬手。\n3–8 秒：一次格挡触发反击，按已给规则标反馈。\n8–12 秒：结果停留与预约文字。\n未给录屏，动作效果待核对。' },
 },
 'music-mv': {
  outcome: '根据歌曲段落安排人物状态、空间变化与镜头节奏。',
  inputs: [{ name: '歌曲材料', required: true, help: '歌曲、歌词或情绪说明；只有歌词时不能测真实节拍。' }, { name: '人物与视觉方向', required: false, help: '出镜形象、场景参考与希望保留的意象。' }, { name: '选段与时长', required: false, help: '说明做全曲还是片段，提供段落时间码更准确。' }],
  outputs: [{ title: '歌曲段落表', detail: '已知的主歌、副歌、桥段与情绪变化，未测时间单独标注。' }, { title: 'MV 分镜方案', detail: '每段人物状态、空间、运动与段落切换的视觉落点。' }],
  checks: ['副歌的变化有铺垫，不让每段都同样激烈。', '歌词意象与视觉方案对应，避免逐字机械画图。', '未读取音频时不声称已准确踩点或核对声音。'],
  boundaries: ['只有情绪或歌词时交视觉草案，节拍与时码待真实音频核对。', '不替换用户歌曲，不自动生成配乐或上传音频。'],
  example: { presentation: 'sequence', input: '一首关于离开的歌，主歌在房间，副歌走到霓虹街上；暂无音频。', output: '段落示意\n主歌：收拾抽屉，镜头近且慢。\n副歌：走到街上，空间拉开。\n桥段：回望空房。\n这是视觉段落草案，节拍与准确时码待音频。' },
 },
 'social-story': {
  outcome: '把有来源的一件事写成钩子、具体事件和简短字幕组成的讲述。',
  inputs: [{ name: '事件材料或创意', required: true, help: '真事给事实与来源；虚构明确注明，不替用户编亲历。' }, { name: '讲述口吻', required: false, help: '谁在讲、给谁看，以及哪些话不能替他说。' }, { name: '平台与时长', required: false, help: '说明片长、字幕要求和要保留的细节。' }],
  outputs: [{ title: '讲述稿', detail: '开头钩子、两至三个推进事件与收束，事实和补写分开。' }, { title: '字幕画面表', detail: '每屏一句，画面逐段服务讲述，标明来源与待补素材。' }],
  checks: ['钩子得到正文回应，不用不存在的悬念。', '真实事件、引语与个人经历均有输入依据。', '字幕一屏只承载一个意思，语气前后一致。'],
  boundaries: ['不编热度、播放量、亲历细节和人物原话。', '材料不足时先缩小讲述范围或列问题，不用空镜和重复补足时长。'],
  example: { presentation: 'sequence', input: '虚构故事：社区修鞋师傅把一双遗失的童鞋留了十年。40 秒，平静口吻。', output: '结构示意\n钩子：这双鞋，他没有放进失物箱。\n推进：每年换一次纸袋；新店开张仍留原位。\n收束：长大的孩子认出鞋底记号。\n明确标注虚构，尚无配音或视频。' },
 },
 'hit-writer': {
  outcome: '先比较方向与创意，再按选定路径写到用户指定的交付版本。',
  inputs: [{ name: '题材或目标', required: true, help: '可以只说目标，让它先给五个方向。' }, { name: '受众与时长', required: false, help: '面向谁、预计多长、希望留下哪种情绪。' }, { name: '交付版本', required: false, help: '开发版、纯剧本版或制作版；交付前确认。' }],
  outputs: [{ title: '当前阶段选项', detail: '五个方向或三个创意，按用户已确认的阶段交付。' }, { title: '选定版本剧本', detail: '逐场动作对白，或包含结构人物的开发稿，或下一棒所需资产清单。' }],
  checks: ['候选的核心冲突和观众情绪能明确区分。', '高概念能一句说清，人物决定与结构转折相接。', '只输出已选交付版本，问题落到具体场次。'],
  boundaries: ['方向未选就停，不提前完成后续阶段。', '“爆款”是方法名称，不保证流量或商业表现。'],
  example: { presentation: 'proposal', input: '都市短剧，想写中年重新找工作，先只给方向。', output: `中年再就业 · 五个故事方向
A：应聘遇到昔日下属，身份倒置。
曾经由他决定别人的去留，如今需要等待昔日下属的评价。一张面试桌，让两个人重新面对当年的一次裁员。

B：培训班同学争一个岗位，友谊受考验。
两个互相帮忙改简历的中年人，收到同一家公司的终面通知。说好一起上岸，却只有一个名额。

C：家人以为他仍在上班，坦白失业需要勇气。
他每天照常出门，在便利店投简历。孩子想去他的公司参观，他必须决定，这场“正常上班”还要演多久。

D：重回学徒岗位，经验与新规则冲突。
做了二十年主管，他在新行业重新当学徒。第一次被年轻师傅纠正，他要先放下“以前都是我说了算”。

E：与旧同事创业，先面对自己曾经的管理错误。
几个离职的老同事合伙接下小订单。项目刚有起色，过去那套压人的管理方式，又从他的口中冒了出来。

选择前不写剧本。` }, source: rewrittenSource,
 },
 'script-doctor': {
  outcome: '在点名范围内列出有原文依据的问题，只按授权编号改稿。',
  inputs: [{ name: '剧本正文', required: true, help: '提供可读正文和版本；没有版本号标未编号。' }, { name: '检查范围', required: true, help: '全本或明确场次，写是否允许改字。' }, { name: '目标片长', required: true, help: '用于判断节奏与拍摄负担。' }],
  outputs: [{ title: '逐场事实与诊断', detail: 'SC 场次解析、事实/推断分列、CR 问题分级与原文证据。' }, { title: '授权修订记录', detail: '只在获得授权后给修订、影响场次和检查方法；保留原稿。' }],
  checks: ['每个 CR 都有场次、原文和影响。', '客观矛盾、连续性风险与可选优化分开。', '未授权原句保持，锁定需要明确版本号。'],
  boundaries: ['缺正文、范围或片长先问，不猜作品全貌。', '用户只要求诊断时不输出新稿，不自动覆盖活跃稿。'],
  example: { presentation: 'prose', input: '第三稿 SC01–SC06，目标 3 分钟。只看动机，禁止改字。', output: '诊断格式示意\nCR01｜SC03｜客观矛盾｜引用原句后再说明问题。\n事实与推断分别记录。\n未提供正文，不能判定真实问题；不生成修订稿。' }, source: rewrittenSource,
 },
 'cast-sheet': {
  outcome: '把当前剧本中的人物与空间整理成可审阅、可继续出图的真实卡片提案。',
  inputs: [{ name: '当前剧本正文', required: true, help: '选择已有工程，点名要整理的人物、场次与不能改的设定。' }, { name: '已有视觉方向', required: false, help: '沿工程画风和已确认外观；未给图片时只依据文字。' }],
  outputs: [{ title: '人物设定提案', detail: '身份、轮廓、识别点、服装与不变项；已有卡沿用原ID。' }, { title: '场地设定提案', detail: '出入口、光源、陈设及道具归属和状态；审阅后新增或更新卡片。' }],
  checks: ['原文事实、已有设定与新增设计可区分。', '已有对象不换名、不重复建同名卡；全剧画风一致。', '跨镜服装、空间与持物状态能逐项对照。'],
  boundaries: ['没有剧本先补正文；一次最多24张人物和场景卡。', '结构化连续性目标沿正式制作编辑器修改；旧媒体保留，生成和采用另走原入口。'],
  example: { presentation: 'columns', input: '动画短剧，修鞋师傅穿蓝围裙，孩子来取红童鞋。整理人物和店门口。', output: '卡片提案示意\n师傅：保留蓝围裙，口袋位置作为待选设计。\n孩子：只沿正文确定身份，未写年龄先列问题。\n修鞋铺：门在左；红童鞋初始放柜台，递还后归孩子。\n这是原创文字设定，尚无图片文件。' },
  source: { label: `参考 short-drama-assets · ${BRAND_NAME} 适配`, url: 'https://github.com/zenstory-ai/drama-skills/tree/fdb7b7c58017e3eae64eca382c2a85ede368dab0/skills/short-drama-assets', note: 'MIT；参考时点 fdb7b7c，方法与示意为原创改写，非原包；未执行上游脚本。' },
 },
 'script-rewrite': {
  outcome: '围绕人物此刻的目的和潜台词，逐句打磨原对白并保留其他正文。',
  inputs: [{ name: '当前剧本原对白', required: true, help: '选已有工程，说明只处理哪场或哪句；原句需在正文唯一定位。' }, { name: '人物意图与口吻', required: false, help: '补充已有关系、此刻目的和不能改的事实，不必先补完整大纲。' }],
  outputs: [{ title: '逐句修改对照', detail: '原句、替换句与改法说明；审阅后只替换对应原句。' }, { title: '未决问题', detail: '动机或事实不足时提出具体问题，原文保持。' }],
  checks: ['每个原句精确且唯一，替换范围不重叠。', '人物目标、事实和关系保留，语言习惯能区分角色。', '动作、旁白和未点名对白保持，不把局改变成整稿重写。'],
  boundaries: ['一次最多40处原句替换；重复原句需先由作者区分定位。', '不改镜头台词字段或配音；结构化多块正文需逐段在正式编辑器处理。'],
  example: { presentation: 'prose', input: '原稿已写师傅再次给鞋底补胶；原句“我一直在等你回来拿鞋。”，他不肯承认惦记，其他对白与动作保持。', output: '原创改法示意\n原句：我一直在等你回来拿鞋。\n替换句：鞋底又粘了一遍。试试。\n说明：把直说的惦记藏在原稿已写的补胶里；师傅仍在还鞋，没有补写新情节。' },
  source: { label: `参考 sw-dialogue · ${BRAND_NAME} 适配`, url: 'https://github.com/jtydhr88/screenwriting-skills/tree/51115f18d160aa8b2ac5813e4432b6f0b425358f/plugins/screenwriting/skills/sw-dialogue', note: 'MIT原创方法部分；参考时点 51115f1。方法与示意原创改写，未复制书籍、剧本或译文引文。' },
 },
 'female-serial': {
  outcome: '把提供的女频材料切成有连续性依据的竖屏分集与逐镜制作方案。',
  inputs: [{ name: '原文或大纲', required: true, help: '给可读材料并标范围；全书与片段分别说明。' }, { name: '目标集数和时长', required: true, help: '明确本轮写哪些集；局部样稿不替代全部目标集。' }, { name: '题材方向', required: false, help: '甜宠、逆袭或虐恋；未指定时说明依据。' }],
  outputs: [{ title: '分集卡', detail: '每集一件事、开头冲突、结尾未完成动作和下一集因果。' }, { title: '资产与竖屏分镜', detail: '人物、场地及每集 4–8 镜的时长、动作、原文台词。' }],
  checks: ['每个情节和台词能回到已给材料，不补身世结局。', '目标集逐项列完成与未完成，不能用前三集代替整季。', '同一人衣服、物件与场地跨镜一致。'],
  boundaries: ['沿用名称中的“一键成片”不代表当前按钮能直接交付视频。', '原文太散先列关键疑问，未读全书不宣称全书梳理完成。'],
  example: { presentation: 'prose', input: '给甜宠原文，只规划前三集，每集一分钟；不生成媒体。', output: '交付结构示意\nEP01–EP03 分别列本集事件、开头三秒、结尾动作和来源位置。\n人物表与场地表后接逐镜表。\n范围仅为前三集规划，原文未给处保持待补。' }, source: rewrittenSource,
 },
 'eastern-epic': {
  outcome: '先固定国风人物、建筑和道具，再写能逐镜对照连续性的分镜。',
  inputs: [{ name: '想法或剧本', required: true, help: '时代或世界观、场次目标、已有对白。' }, { name: '人物与服装参考', required: false, help: '指定参考锁脸还是锁衣服，不拿外观参考推断情节。' }, { name: '范围与时长', required: false, help: '点名本轮场次，说明画幅和目标片长。' }],
  outputs: [{ title: '国风资产卡', detail: '人物外观、道具形制与归属、建筑材料和光源。' }, { title: '连续分镜表', detail: '每镜时长、景别、运镜、台词原句及承接状态，尾帧供下一镜接。' }],
  checks: ['资产表先于分镜，未锁定项标待定。', '衣服主色、左右站位与道具持有者跨镜可追。', '木构、砖石、地面和光源具体，不以“东方感”代替设计。'],
  boundaries: ['没有原台词就写无对白，不补金句。', '先交资产与分镜文字；逐镜生成和成片仍需真实文件及审阅。'],
  example: { presentation: 'sequence', input: '雨夜宫门，废皇子把旧钥匙交给看门人，无对白。', output: '结构示意\n资产：皇子深灰衣；钥匙材质待定；木宫门，灯在右。\n镜 01 皇子右手持钥匙；镜 02 看门人左手接住。\n尾帧：钥匙已在看门人左手，下一镜沿用。' }, source: rewrittenSource,
 },
 'shot-prompt': {
  outcome: '把当前剧本落成有职责、时长和空间衔接的分镜，并引用真实人物场景卡。',
  inputs: [{ name: '当前剧本与场次', required: true, help: '说明本轮范围和时长；保留已有事实与原对白。' }, { name: '现有人物与场景', required: true, help: '引用本工程卡片ID；至少一个场景，空镜可以无人。' }],
  outputs: [{ title: '逐镜导演方案', detail: '镜头职责、景别机位、运镜、时长、起止状态与衔接。' }, { title: '真实分镜提案', detail: '审阅后更新原镜或新增分镜，关联只使用当前实际卡片。' }],
  checks: ['每镜一个主要动作或信息变化，时长可容纳。', '人物视线、左右、光源与道具持有者跨镜接续。', '引用ID真实，已有镜头名称、关联、对白和媒体保留。'],
  boundaries: ['缺任一必要卡就列问题，不能编ID；一次最多40镜。', '已有结构化连续性沿正式制作编辑器修改；本次不生成视频或首帧。'],
  example: { presentation: 'sequence', input: '师傅递还童鞋，15秒；师傅、孩子、修鞋铺卡已在工程，原对白保持。', output: '原创分镜示意\n01 中景5秒：师傅把童鞋推到柜台前，孩子在画面右。\n02 近景4秒：孩子伸手接鞋，鞋从左向右移动。\n03 双人中景6秒：孩子抱鞋抬头，师傅收回手；沿用原对白。\n引用原卡，尚无分镜图或视频文件。' },
  source: { label: `参考 short-drama-storyboard · ${BRAND_NAME} 适配`, url: 'https://github.com/zenstory-ai/drama-skills/tree/fdb7b7c58017e3eae64eca382c2a85ede368dab0/skills/short-drama-storyboard', note: 'MIT；参考时点 fdb7b7c。方法与示意为原创改写，未复制脚本；文字方案不代表首帧已采用。' },
 },
 'micro-drama': {
  outcome: '把多集开发拆成可确认的阶段，点名哪一集后才写该集正文。',
  inputs: [{ name: '题材或一句话', required: true, help: '观众情绪、核心关系、故事方向。' }, { name: '集数与单集时长', required: false, help: '立项前明确，确定全剧范围。' }, { name: '语言与市场', required: false, help: '中文或出海，说明目标语境与表达习惯。' }],
  outputs: [{ title: '当前开发阶段', detail: '题材选择、立项、人物或分集大纲，只推进已确认步骤。' }, { title: '点名单集与自检', detail: '每集三至五场，动作对白、末镜及必须改/建议分列。' }],
  checks: ['每集一件事，下一集用得上上一集结果。', '人物声纹、动机和已写集数一致；人物变更列影响范围。', '自检按钩子、冲突、声纹、前后矛盾和结尾逐项给证据。'],
  boundaries: ['只给一句话先停在题材；未点名的集数不提前写正文。', '分集索引不等于所有单集正文完成，文本不等于整季成片。'],
  example: { presentation: 'proposal', input: '战神回家，12 集，每集一分钟。先选题，不写第 1 集。', output: '题材选项示意\n方向 A：家庭误解，情绪是重新取得信任。\n\n方向 B：旧友重逢，情绪是身份与责任冲突。\n\n等待选题后再立项，EP01–EP12 正文均未写。' }, source: rewrittenSource,
 },
};

/** 每个目录条目必须有独立的方法合同，缺项不可用通用文案掩盖。 */
export function getSkillGuide(skill: Skill): SkillGuide {
 const definition = definitions[skill.id];
 if (!definition) throw new Error(`Skill ${skill.id} 尚未编写创作标准`);
 return {
  ...definition,
  inputs: definition.inputs.map(input => ({ ...input })),
  outputs: definition.outputs.map(output => ({ ...output })),
  checks: [...definition.checks],
  boundaries: [...definition.boundaries, ...sharedBoundaries],
  example: markStaticSampleDraft({ ...definition.example }),
  source: { ...(definition.source ?? builtinSource) },
 };
}

/** 同一份可读正文供详情与创作输入复用；长度超限必须显式处理，不截掉原方法。 */
export function compileSkillDocument(skill: Skill): string {
 const guide = getSkillGuide(skill);
 const document = [
  `# ${skill.name}`,
  `## 做什么\n${guide.outcome}\n\n适用场景：${skill.scene}`,
  `## 需要什么输入\n${guide.inputs.map(input => `- ${input.name}（${input.required ? '必填' : '选填'}）：${input.help}`).join('\n')}`,
  `## 核心方法\n${skill.prompt}`,
  `## 执行步骤\n${skill.steps.map((step, index) => `${index + 1}. ${step.title}：${step.text}`).join('\n')}\n\n步骤中的媒体工作仅描述后续顺序，实际调用仍须满足下方确认条件。`,
  `## 交付什么\n${guide.outputs.map(output => `- ${output.title}：${output.detail}`).join('\n')}`,
  `## 怎样检查\n${guide.checks.map(check => `- ${check}`).join('\n')}`,
  `## 停止与确认\n${guide.boundaries.map(boundary => `- ${boundary}`).join('\n')}`,
  `## 输入输出示意\n以下是原创静态结构示意，未实际运行。\n\n输入\n${guide.example.input}\n\n输出\n${guide.example.output}`,
  `## 来源\n${guide.source.label}${guide.source.url ? `\n${guide.source.url}` : ''}\n${guide.source.note}`,
 ].join('\n\n');
 if (document.length > 3200) throw new Error(`Skill ${skill.id} 正文为 ${document.length} 字符，超过 3200 字符，请精简说明并保留完整核心方法`);
 return document;
}

export const skillAuthoringRules: { title: string; text: string }[] = [
 { title: '把任务写窄', text: '名称写任务，一句话说明从什么输入到什么结果；场景写什么时候用，不能只重复分类。' },
 { title: '给最小输入', text: '区分必填与选填，给可用例子、默认值、材料范围和缺料时怎么处理。' },
 { title: '写具体方法', text: '每一步有动作与产物。按任务写独立方法，避免所有技能只替换风格形容词。' },
 { title: '明确交付层级', text: '文字方案、提示词、候选媒体、已采用资产和最终文件分别写清，名称不能替代当前能力。' },
 { title: '让质量可检查', text: '至少三条能对照结果的检查项，分别指出怎么查结构、连续性、来源或规格。' },
 { title: '给完整示例', text: '一份输入对应一份输出结构。示意明确标注，实测要有真实记录；不编播放量或效果。' },
 { title: '保留边界', text: '写出停止、询问、授权改稿与失败处理。技能文字不扩大付费、工具、采用或覆盖权限。' },
 { title: '说清来源与版本', text: '引用写出处，改写写改写，未知不编。版本描述变了什么；保留原稿、原任务和未完成范围。' },
];

export const skillAuthoringTemplate = `# Skill 名称

## 做什么
把［最小输入］变成［明确产物］。适用于［具体情境］。

## 需要什么输入
- 必填：［材料与最小可用例子］
- 选填：［偏好、规格及默认值］
- 范围：［全文或片段、场次、目标集数］
- 缺料处理：［缺什么就停在哪一步］

## 核心方法
1. 核对输入与范围，区分事实、推断和新增设计。
2. ［执行任务特有动作，写出本步产物］
3. ［检查前后依赖，说明何时继续或询问］

## 交付什么
- ［产物一及固定字段］
- ［产物二及当前层级：方案、提示词或真实文件］

## 怎样检查
- ［结构或因果检查］
- ［来源或连续性检查］
- ［规格与完整范围检查］

## 停止与确认
［哪些改动要先确认，缺料或失败时怎么处理］
付费生成另行确认，候选审阅后采用；未知只查原任务 ID，不自动重发或覆盖活跃稿。

## 输入输出示意
示例性质：原创静态示意／有记录的实测，二选一并说明。
输入：［完整输入］
输出：［与上方产物结构一致的示例］

## 来源与变更
［作者、原始来源、改写说明、版本与本次变化；未知就写未知］`;
