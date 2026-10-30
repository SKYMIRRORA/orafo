/** Honest zh-Hans boundary notes for o6 Batch12/13 ledger modules (storyboard/home/controls/agent/platform). */

/** M-故事板：看法切换可用；专业 C/D 与制作继承仍只定规则。 */
export function storyboardProfessionalBoundaryNote(): string {
  return "故事板与工作流看法可切换。专业写作 C/D 与制作继承仍只定规则，本页不会启动专业切片或制作继承链。";
}

/** M-首页：并排参考尺寸与用户视觉评阅仍待。 */
export function homeVisualReviewBoundaryNote(): string {
  return "首页创作路径与创作条可用。并排参考尺寸与用户视觉评阅尚未完成，当前布局不代表最终视觉认可。";
}

/** M-控件：代表视口已核；完整媒体矩阵与用户视觉评阅待完成。 */
export function canvasControlsMediaMatrixBoundaryNote(): string {
  return "画布控件已覆盖代表三宽与焦点目标。完整媒体内容矩阵与用户视觉评阅尚未完成，未开放新的生成或成片能力。";
}

/** M-智能体：工具记录可见；末轮真实视觉回复未完成，不能报整链全过。 */
export function canvasAgentVisualReplyBoundaryNote(): string {
  return "本轮可看到工具准备、核价与读取记录。末轮真实视觉回复尚未完成，不能把整条智能体链报成已全过。";
}

/** M-平台：通用创作平台设计仍只定规则，首页入口不代表模块已落地。 */
export function generalCreationPlatformBoundaryNote(): string {
  return "通用创作平台设计仍只定规则。本页创作入口不会启动平台规格里的模块编排、费用质量闭环或五场景交付链。";
}

/** DD-宫格：现有九宫格入口是提示词技能，不是宫格切分。 */
export function gridSplitNotLandedNotice(): string {
  return "宫格切分尚未落地。当前「九宫格」会带入创作提示词，不会切开画布格子或输出可独立编辑的格单元。";
}

/** DD-拉片：逐帧拉片/拉片复刻入口不是拉片证据。 */
export function remakeEvidenceNotLandedNotice(): string {
  return "拉片证据尚未落地。当前入口会打开剪辑时间线或按提示词建工程，不会建立逐帧对照证据链。";
}
