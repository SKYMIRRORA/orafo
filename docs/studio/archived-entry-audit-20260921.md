# 归档项目相邻入口只读审计

> 路径校准（R-1021-09）：下文标出的历史来源路径未随当前源码交付，保留其原出处；不把旧宿主组件、私有任务记录或外部参考仓库当作现行可用入口。当前入口见 [项目说明](../../README.md)。

2026-09-21。范围限定为素材、方法、媒体制作、项目恢复四组相邻入口。没有据此宣称全产品归档行为已完成。本次媒体与首页修正沿用已审控件及只读提示，不增加操作或新布局。最初为本机隔离验收；15:05完成下述生产行为专项，首帧视频桌面裁切另列未通过，不能据功能断言宣称全UI完成。

## 发现与处理

| 入口 | 审计时的实际缺口 | 处理与归属 |
| --- | --- | --- |
| 素材库、素材整理、上传任务 | `AssetsStudio` 已同时判断角色与父级项目归档状态；`AssetOrganization` 用实际 snapshot 的归档状态禁写，历史及原回执 GET 独立可读。未发现需本轮修补的直接写入缺口。父级 projects 与新 snapshot 短暂不同步仍可能短时显示导入按钮，服务器会拒绝归档写入。 | 本轮只读审查；未改素材组件。既有素材/导入验收证据不扩展为本轮全状态通过。 |
| 工具与方法、记忆 | 旧 UI 仅判断 `canEdit`；旧 `SaveSkill`、Skill status、Create/Update Memory 没有归档事务守卫。`Store.CheckProject` 只检查成员可访问性，本身允许归档读取，不能代替写权限守卫。因此该项可在归档项目实际写入，优先级 P1。 | 已交根代理及 Prompt 代理，后者独占 `MethodsStudio`、Prompt UI 与方法/记忆后端。收尾时其新归档 UI/事务 authority 已进入源码，但本文件不代替其专项真实后端结果。 |
| 配音/文字视频、人物参考/首帧视频 | 两个对话框原先只判断角色，使归档拥有者仍可编辑并点新制作。普通媒体回执核验在 editor 收到 GET404 时还会 POST 原正文；Reference 已是 GET-only。 | 本轮修复 `MediaProductionDialog`、`ReferenceProductionDialog`、`mediaSubmission`。归档禁新提交；核验始终只读；异步预检或身份冻结返回后再次检查当前写权限。 |
| 项目列表重命名与恢复 | `WorkspaceLanding` 归档卡片的“重命名”只按角色启用，发 `project.update` 后才被命令层拒绝。`ProjectOverview`、`Review` 的项目详情已区分普通编辑和恢复。 | 本轮仅修首页重命名：归档禁用入口，已经打开的改名表单在项目变为归档后只读并阻止提交。`project.archive` 恢复仍可用，原确认基线 revision 不自动替换。 |

审计时看到的后端事实：`backend/internal/data/store.go` 的 `CheckProject` 允许有权限成员读取归档项目；`backend/internal/data/commands.go` 对归档命令只放行 `project.archive`；普通 Run 的 `Repository.Create` 经 `checkProjectProduction` 调用 `CheckProjectProductionAllowedTx`。因此“可读取历史”与“可创建新任务”必须分别判断。

根代理已另行负责 Workbench Inspector / ProjectDesk 的归档状态。本轮没有编辑 Workbench、Runtime、Methods 或 Prompt 的产品源码。

## 为什么稳定 ID 的 404 重发也要删除

[既有媒体设计评审](../design/studio/media-production-review.md) 要求未知回执保留固定身份、关闭或刷新不产生新请求；[参考制作合同](../design/studio/reference-generation-review.md) 明确只读/撤权禁止新提交，未知只按 RunID 核验。

原 editor 分支虽然复用同一个 ID，GET404 仍可能代表最初请求从未到达服务器。紧接着 POST 会首次接纳一个付费制作意图，已经超出“核验”动作的只读含义；不能只凭 ID 相同就算成读取。现在 `reconcileMediaSubmission` 对所有角色均只 GET。404 保留原身份、正文与草稿，不创建新 ID，也不补发旧 POST。独立的首次制作按钮仍先冻结完整身份与正文再明确发送。

两个对话框在异步边界后重新检查权限。若冻结已成功、但此时收到归档/只读状态，保留该冻结意图并说明尚未发送。原 GET200 晚到时仍记录原 Run；不会因为当前无写权限丢失已接纳身份。不能访问的原记录返回 401/403 时不清除原回执。

## 定点验证

最终证据：[隔离验收说明](../evidence/archived-media-readonly-2026-09-21T06-45-21.398Z/README.md)、[原始结果](../evidence/archived-media-readonly-2026-09-21T06-45-21.398Z/result.json)。脚本：e2e-archived-media-readonly.mjs（历史来源路径：`../scripts/e2e-archived-media-readonly.mjs`）。

- 真实 Chrome + 独立 PostgreSQL schema、Go API v23 与 Temporal namespace；没有启动 worker，只配置 loopback speech endpoint，不读取真实供应商凭据。
- 两次明确首次制作得到真实 API/Temporal 202 后丢回包；真实归档拥有者以及实际降为 viewer 的原 editor 均通过 GET 恢复同一 Run。真实撤销成员产生 401，原冻结身份和正文保留；重新授权后故意延迟真实 GET200，再恢复原身份。
- 归档 owner 的媒体 GET404 和人物参考/首帧两个表单 GET404 均保留回执，核验期间 Run POST 为 0。参考表单及撤权反馈使用独立挂载的真实组件和真实归档 snapshot/session；不冒充全部 Workbench 路由入口验收。
- 项目列表真实禁用重命名，同时实际点击“恢复项目”成功提交 `project.archive=false`。
- 持有真实 Web Lock 阻塞首次身份冻结，期间实际归档项目，再把刚读取的实际 snapshot 传回同一组件。释放锁后冻结正文仍在，但未发新 Run POST。
- 仅前两次首次接单 POST；provider 请求 0、两个 Run 的 attempts 均为 0、页面错误 0。最后项目归档，两个隔离排队工作流已终止，浏览器及独立 API 已退出。
- `mediaSubmission` 与 `referenceSubmission` 定点测试 9 项通过。类型检查记录见证据 README；不会把先前全套测试或生产结果混入此专项。

此次没有制作真实声音/视频、没有供应商票据或付费模型质量验收，也没有验证所有归档入口和所有项目状态实时刷新竞态。

## 生产专项

e2e-archived-media-production.mjs（历史来源路径：`../scripts/e2e-archived-media-production.mjs`） 于2026-09-21 15:05在新部署8089执行，**5组功能断言PASS，首帧桌面布局自审失败**。[生产证据](../evidence/archived-media-production-2026-09-21T07-05-22-173Z/README.md) 明确边界。严格限定 `127.0.0.1:8089` 和私有 deployment 登录文件，新建专属空项目；归档后从完整 Workbench 的配音、文字视频、人物参考、首帧视频四个既有入口验证禁写/原回执实际 GET404。浏览器 runtime 写尝试0，实际项目Run列表为空。8个JS响应/6不同SHA保存原字节且复核，四入口访问前后snapshot SHA相同。首页恢复仅作用于该专属项目，结束已再次归档。

首帧弹窗 `size=lg` 与桌面两列表单不匹配，右侧被裁切，已报根代理；不得将其记为视觉通过。真实接单、撤权及晚到回执只在前述隔离环境验证，生产没有提交模型Run。
