export const helpCategories = [
  { id: 'start', title: '开始创作', description: '从第一个想法，到你的创作工程', icon: 'start' },
  { id: 'canvas', title: '画布与素材', description: '整理节点、参考素材和创作版本', icon: 'canvas' },
  { id: 'generation', title: '生成与任务', description: '了解报价、任务状态和结果采用', icon: 'generation' },
  { id: 'account', title: '账户与积分', description: '查找订阅、订单和平台消息', icon: 'account' },
] as const;
export type HelpCategory = typeof helpCategories[number]['id'];
export type HelpArticle = { id: string; category: HelpCategory; title: string; summary: string; keywords: string; sections: { title: string; paragraphs?: string[]; steps?: string[] }[]; action?: { label: string; href: string } };
export const helpArticles: HelpArticle[] = [
  { id: 'first-project', category: 'start', title: '创建你的第一个工程', summary: '从首页写下想法，或先打开一张空白画布。', keywords: '新手 入门 新建 项目 图片 视频 音频 剧本', sections: [
    { title: '先确定这次想做什么', paragraphs: ['在首页选择创作类型，写下主体、场景、风格和用途。需求越具体，后续越容易判断结果是否合适。也可以从侧栏进入画布，先整理自己的素材。'] },
    { title: '建立工程，再继续创作', steps: ['在首页选择创作类型，填写想法与必要材料。', '进入工程后，检查画布上的节点和内容。', '需要模型生成时，核对本次参数与积分，按页面提示确认。', '查看返回的候选，确认满意后再采用。'] },
  ], action: { label: '回到首页开始', href: '#home' } },
  { id: 'use-skill', category: 'start', title: '用创作技能整理需求', summary: '先读用途和示例，再填写这次的创作要求。', keywords: 'skill 技能 模板 定制 项目', sections: [
    { title: '找到适合的工作方式', paragraphs: ['在「创作技能」里按用途查看技能。详情页提供使用指南、示例和完整指令，先检查它需要哪些材料、会得到什么结果。'] },
    { title: '填写本次要求', steps: ['打开技能详情，阅读输入材料和完成标准。', '点击使用入口，填写最多 600 字的本次要求。', '创建工程后，检查材料，再按实际入口继续。创建工程本身不会自动完成后续生成。'] },
  ], action: { label: '浏览创作技能', href: '#skills' } },
  { id: 'find-project', category: 'start', title: '找回上次的创作', summary: '从工程列表或首页继续，不必重新开始。', keywords: '保存 历史 找回 项目 刷新 恢复', sections: [
    { title: '先找原来的工程', paragraphs: ['在「项目」中搜索标题，或从首页的继续工作入口打开。已归档的工程可以在项目页切换到「已归档」查看。'] },
    { title: '遇到读取问题', paragraphs: ['页面提示保存失败或暂时连不上服务时，先保留当前页面与内容，等待连接恢复。不要把重新建工程当成找回原记录。反馈时写明工程名称、发生时间及页面提示。'] },
  ], action: { label: '查找我的工程', href: '#projects' } },
  { id: 'canvas-basics', category: 'canvas', title: '在画布上放置与查看内容', summary: '用不同节点组织图片、视频、声音和文稿。', keywords: '节点 拖动 缩放 空格 选择 快捷键', sections: [
    { title: '从一个节点开始', paragraphs: ['在空白画布选择图片、视频、音频、剧本或智能剪辑入口，可以放置相应节点。点选节点，再使用它自己的编辑和预览控件。'] },
    { title: '移动与查看', paragraphs: ['按住空格拖动画布，使用画布缩放控件调整视野。快捷键入口列出当前支持的操作。编辑文字时，先完成输入再操作画布。'] },
  ] },
  { id: 'reference-material', category: 'canvas', title: '准备参考素材', summary: '先检查文件与用途，再放进对应工程。', keywords: '上传 图片 参考 素材 文件 资产', sections: [
    { title: '让素材有明确用途', paragraphs: ['在工程的素材入口上传文件，确认文件预览正常，再选择用于哪一个节点。参考素材帮助表达角色、构图或风格，能否作为模型输入以当前模型和任务的实际支持为准。'] },
    { title: '上传或预览失败', steps: ['检查文件是否能在本机正常打开。', '检查页面显示的类型和大小限制。', '保留原上传记录与错误提示；如果页面提供恢复入口，沿原记录恢复。', '仍然失败时，提交问题反馈，先描述现象，无需发送整个工程。'] },
  ] },
  { id: 'candidate', category: 'canvas', title: '候选结果与已采用内容有什么区别？', summary: '生成完成后，先审阅，再决定是否用到作品里。', keywords: '采用 候选 版本 覆盖 原稿', sections: [
    { title: '生成成功后还需要你选择', paragraphs: ['候选是供你查看和比较的结果。任务显示完成，不代表它已经替换画布或文稿中的内容。通过页面的采用操作，才将所选内容用到目标位置。'] },
    { title: '继续修改前先检查目标', paragraphs: ['确认正在编辑的是哪一个节点、哪一版正文。对当前内容提出修改时，先审阅返回的修改，再决定采用，避免把候选误当成已经生效的版本。'] },
  ] },
  { id: 'generation-cost', category: 'generation', title: '生成前在哪里看本次积分？', summary: '核对当前模型、参数和原报价后再确认。', keywords: '收费 费用 价格 扣费 报价 积分 确认', sections: [
    { title: '以本次确认信息为准', paragraphs: ['模型、尺寸、时长和数量会影响本次生成费用。开始前阅读页面显示的参数与积分；需要报价的任务在报价返回后再确认。缺少报价或参数变化时，先重新核对。'] },
    { title: '核对费用记录', paragraphs: ['右上角头像中的「订阅与订单」可以查看相应账户记录。对费用有疑问时，反馈中填写任务或订单编号、发生时间和看到的积分变化，不需要提供密码或支付凭据。'] },
  ] },
  { id: 'task-recovery', category: 'generation', title: '生成一直等待，或刷新后找不到结果', summary: '先查询原任务，避免重复生成和重复付费。', keywords: 'unknown 超时 失败 等待 生成等待 任务 历史 恢复 重试', sections: [
    { title: '先查看原任务', steps: ['回到发生问题的原工程和节点。', '打开生成历史或原任务入口，检查当前状态。', '如果结果仍在核对，继续查看同一个任务，保留它的编号。', '只有页面明确允许重新发起时，再核对本次费用后操作。'] },
    { title: '反馈时留下哪些信息', paragraphs: ['填写发生时间、工程名称、任务编号和完整页面提示。状态不确定时，不要反复点生成；刷新页面也不代表旧任务已经取消或退款。'] },
  ] },
  { id: 'generation-quality', category: 'generation', title: '结果不符合预期，怎样更有效地调整？', summary: '把想保留的部分和需要改变的部分写清楚。', keywords: '质量 人物 一致性 图片 视频 重做 修改 提示词', sections: [
    { title: '先描述可检查的差异', paragraphs: ['例如「保留人物和服装，把镜头改为平视中景」，比「更好看一点」更容易判断。对视频可以写清具体时段、动作与希望的变化。'] },
    { title: '重新生成前核对成本', paragraphs: ['结果不满意与任务执行失败是不同情况。新的生成可能产生新的费用，先确认修改目标、参数与本次积分，再继续。'] },
  ] },
  { id: 'export', category: 'generation', title: '预览完成后，怎样拿到作品文件？', summary: '下载实际生成的文件，再核对播放和字幕。', keywords: '导出 下载 成片 文件 字幕 渲染', sections: [
    { title: '先检查当前工程的可用入口', paragraphs: ['预览可以帮助检查画面与顺序。只有实际导出成功并返回文件后，才能下载成片；普通导出能力以当前工程显示的可用入口为准。'] },
    { title: '下载后再检查一次', paragraphs: ['打开实际下载的文件，核对时长、画面、音轨与字幕。遇到下载或播放问题时，反馈工程、文件名称、发生时间及错误提示。'] },
  ] },
  { id: 'membership', category: 'account', title: '查看套餐、订阅和订单', summary: '从头像进入订阅与订单，核对周期与实际权益。', keywords: '会员 套餐 订阅 月付 年付 订单 支付', sections: [
    { title: '在个人中心查看', paragraphs: ['点击右上角头像，打开「订阅与订单」。切换月付或年付查看当前套餐价格、积分和生效权益；选择套餐后，先读确认信息再创建订单。'] },
    { title: '订单状态有疑问', paragraphs: ['保留原订单编号，先查看同一个订单。付款记录和页面状态不一致时，用问题反馈说明发生时间和页面显示，不要重复购买来修复状态。'] },
  ] },
  { id: 'messages', category: 'account', title: '在哪里查看平台公告与模型变更？', summary: '信封入口集中显示当前工作室的平台消息。', keywords: '消息 通知 上新 下架 折扣 公告 活动', sections: [
    { title: '打开平台消息', paragraphs: ['侧栏的消息、顶栏信封和个人中心的「消息」都进入平台消息。打开一条消息阅读正文；点击「知道了」后标为已读。'] },
    { title: '消息与创作动态分开', paragraphs: ['个人中心的「通知」用于创作动态。平台消息用于模型上新、下架、折扣、活动和公告，消息本身不会替你更换模型或修改工程。'] },
  ], action: { label: '查看平台消息', href: '#messages' } },
];
export function searchHelp(query: string, category: HelpCategory | 'all' = 'all') {
  const terms = query.trim().toLocaleLowerCase().split(/\s+/).filter(Boolean);
  return helpArticles.filter(article => (category === 'all' || article.category === category) && terms.every(term => `${article.title} ${article.summary} ${article.keywords} ${article.sections.map(section => `${section.title} ${section.paragraphs?.join(' ')} ${section.steps?.join(' ')}`).join(' ')}`.toLocaleLowerCase().includes(term)));
}
