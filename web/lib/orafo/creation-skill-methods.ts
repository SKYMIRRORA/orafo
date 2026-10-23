/** Pure catalogue data, shared by the reader and the bounded execution compiler. */
export const creationSkillIds = ["script-rewrite", "cast-sheet", "shot-prompt"] as const;
export type CreationSkillId = typeof creationSkillIds[number];
const names: Record<CreationSkillId, string> = { "script-rewrite": "对白打磨", "cast-sheet": "角色与视觉设定", "shot-prompt": "导演分镜" };
export function isCreationSkillId(id: string): id is CreationSkillId { return (creationSkillIds as readonly string[]).includes(id); }
export function creationSkillName(id: CreationSkillId): string { return names[id]; }

/** ORAFO-authored adaptations; upstream attribution is in THIRD_PARTY_CREATION_SKILLS.md. */
export const creationSkillMethods: Record<CreationSkillId, string> = {
  "script-rewrite": "只打磨当前剧本里已有的对白。先看说话人此刻想得到什么、在躲什么，再删去重复解释，借句长、用词和没说完的话区分人物。潜台词应由现有关系产生，不新编秘密、事实或结局。逐条交原句与替换句，原句必须能在当前正文唯一定位；仅处理说话人冒号后的台词或原引号内对白，原句和改句均为非空单行，带说话人前缀时姓名原样保持。动作、旁白、场次和未点名台词保持。用户审阅后采用，不返回重写全文。",
  "cast-sheet": "从当前剧本提取实际出场的人物与地点，把原文事实、已有设定和待选设计分开。每人写身份、轮廓、识别点、服装层次和跨镜不变项；每场写出入口、陈设相对位置、主光方向、道具归属与状态。画风服从工程设定，不强制真人、灰底或固定站姿。沿用已有对象身份，不改已命名对象；缺失对象可提出新卡片。交可继续编辑的设定文字，不声称参考图已读、人物一致或图片已生成。",
  "shot-prompt": "把当前剧本转换为有明确职责的导演分镜。每镜只完成一个主要动作或信息变化，交景别、机位、视线和运动、起止状态与下一镜如何接；光源、左右关系、持物与人物知识不能跳变。逐镜写秒数与运镜，画面描述可供后续提示词使用。人物与场景只引用本工程现有卡片ID；空镜可无人但必须有场景。已有镜头保留身份、名称、关联、台词与采用媒体，新增镜头另列。缺设定先列问题，不臆造引用，不生成视频或首帧。",
};
