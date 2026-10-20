# 领域页面图片自评

2026-09-15。使用内置 image_gen，每次一页；全部 prompt 保存在 `prompts/domain-*.json`，原图与修订图保存在 `generated/domain-*`。参照主画布 v2 和工作台 v2 的浅色、深青色、细分隔线与作品优先布局。本文件为图片自评，不替代实际浏览器验收。

| 页面 | 选定图 | 批判与修订 | 结论 |
|---|---|---|---|
| 三方分支比较 | [v3](generated/domain-01-branch-compare-v3.png) | v1 时间线仅目标改变却列入来源差异，不符合实际算法；v2 更正三方时长、冲突总数与分支head示例；v3 将“基础”说明改为分叉时的固定内容。选择行与提交计数清晰。图片中的采用项是业务汇总，实际请求必须包含相关 Take 的 selected/status 两侧变化。 | 可按图实现；空结果、错误、只读状态由统一控件补齐。 |
| 固定版审核 | [v2](generated/domain-02-fixed-review-v2.png) | v1 误加附件按钮；v2 移除，并显示真实轮次名。固定版本提示与实时作品提示分开，作品无编辑手柄。评论卡的省略菜单如无可用动作则实现时不显示。 | 可按图实现；未指派/已提交/成员撤权必须禁用决定。 |
| 导出交付 | [v2](generated/domain-03-delivery-v2.png) | v1 给不可选择的版本来源加了下拉，且擅自承诺预览水印；v2 改静态版本说明与标识预览。新任务和已完成文件分栏，不虚构渲染百分比。播放控件只在实际已有视频文件时出现；概念拼接条不能充当可播放成片。 | 可按图实现；实际预演参数为 `mode:animatic`；最终成片使用 `mode:final`。 |
| 成员邀请 | [v2](generated/domain-04-members-invites-v2.png) | v1 出现摄影头像而无头像API，v2 改姓名圆形头像。成员正常/禁用与邀请待接受/已接受/过期分离，创建不发送外部消息。链接仅存在本次响应的内存。 | 可按图实现；按钮权限、并发revision、过期状态与复制失败必须真实反馈。 |
| 模型诊断 | [v1](generated/domain-05-model-diagnostics-v1.png) | 已配置明确不等于连通；Temporal检查与文件访问校验不混用；没有浏览器密钥表单。右下“诊断示例”仅是状态图，正式UI换成本次真实错误或隐藏。 | 已交运行模块代理接线；固定示例不能进入产品。 |
| 离线与冲突 | [v1](generated/domain-06-offline-conflict-v1.png) | 四块是独立状态示例，不能同时显示在同一实际页面。提交项缩略名称与输入框在生成图中略不一致，实现须绑定同一真实Command。已同步仅为单独控件示例。 | 已交编辑器代理；真实断网、刷新、冲突和撤权验收后确认。 |

设计图涉及的所有文字和数字都是概念测试场景；实现必须从当前成员、分支、作品、审核与导出回执取得。UI接线约束见 [interaction-contracts.md](interaction-contracts.md)。

## 实现与验收状态

四个面板已按通过自评的图片实现：`BranchesPanel.tsx`、`Review.tsx`、`Delivery.tsx`、`MembersSettings.tsx`。专属 `domain-redesign.css` 使用全局 surface/canvas/line/text/muted/accent 变量，所有选择器限定在 domain 区域。保留实际版本检查、角色、审核指派、导出状态与一次性邀请回执。

2026-09-15 静态 TypeScript 检查通过；真实 Chrome 1440×1000、390×844 四面板流程已通过。逐张检查 11 张截图，完成真实分支合并、固定审核、可播放 MP4 与项目包下载。最终视频回读 readyState=4。证据与精确范围见 [真实浏览器验收](../evidence/ui-redesign-domain/README.md)。

## 素材库响应式补图

已查看 `04-assets-v1.png`、`00-controls-foundation-v3.png` 与 `06-create-import-states-v2.png`。内置 image_gen 单独生成 [手机素材详情](generated/domain-07-assets-mobile-v1.png)，prompt 保存为 `prompts/domain-07-assets-mobile-v1.json`。

自评：文件名称、方案范围、真实预览、元数据、所属对象和下载动作层级明确；没有假分享、省略菜单或播放器。手机采取全屏详情，底部动作与正文有安全留白；实现保留滚动和焦点返回。图片中的两个使用位置、尺寸与日期仅为概念数据，实现查询当前方案并逐 Clip.timebase 换算。无 Take 的 Asset 显示“原始素材”，不得假称候选；mask 辅助原件不进入浏览列表。

素材库已按桌面图与手机补图实现。复审将桌面详情移至筛选区右侧，提高文件信息与底部操作的可见性。1550×1000 与 390×844 真实 Chrome 验收通过，生产构建运行时未发生页面异常；真实上传、采用状态、方案上下文、蒙版隐藏、原文件校验下载、对象跳转、键盘页签和手机焦点返回均通过。7 张截图与准确测试范围见 [素材库验收](../evidence/ui-redesign-assets/README.md)。测试项目已软归档。
