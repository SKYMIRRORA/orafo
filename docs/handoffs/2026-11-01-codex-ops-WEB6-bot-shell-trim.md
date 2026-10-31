# WEB6: Bot 模式壳页面整理

日期：2026-11-01，Asia/Singapore。需求 R-1101-06。本轮用户授权仅独立工作树、零 push；交付本地 diff，未提交、未部署。

## 范围与来源

- 工作树：`C:\Users\qianye\Documents\ChatGPT\orafo-wt-web6-20261101`。
- 分支：`web/bot-shell-trim-20261101`；基线 `f936b4e76df489d71793dbaf9113657b0e2023d6`。初始工作区干净，无 `.codegraph`，未创建索引。
- 用户现行原话：Bot/助手是四个永久入口之一；「能不要就不要、能收纳就收纳；勿动『留』与恢复/证据类 PARK」。不动 WO-10，不发明 Bot 间交互，不碰 N1 honesty cwd。
- 已查本树文件名及文档中的 `tip-violation-inventory` / WEB2，未找到指定分类清单或 WEB2 交接。既有 `notes/r1031-mod4-bot-tip-stash.md` 和 Track5 tip-stow 交接只作历史上下文，未据其扩大范围。
- 本轮后段出现未跟踪的 `docs/design/bot-agent-shell-tip-rules.md`；不属于 WEB6 撰写，保持未跟踪，不纳入本次提交。**ALIGNED** with tip `c52b36d90` / `docs/design/bot-agent-shell-tip-rules.md` design-std **CLEAR**（仅对齐设计标准，不冒充 WEB6 作者）。

## 逐面取舍

| 页面 / 对象 | 结论 | 实施 |
| --- | --- | --- |
| 实际 #bot 列表、Admin 列表/创建 | 保留 | 已无冗余常驻说明横幅；不为凑改动改导航、字段或业务文案 |
| 实际 #bot/:id 底部 open-fields 说明 | 收纳 | 原文完整放入默认关闭的原生 `details`，summary 为「编辑范围」；保原 `role=note` 与 data 属性 |
| 详情创建时间 | 留 | 证据，不折叠、不删除 |
| loading/empty/401/403/404/读取失败/保存失败/空名称 | 留 | 仍按原分支和语义直接展示，不收进说明 |
| 模式偏好保存失败 | 留 | 不改共享模式切换组件 |
| 旧 bot-mode 三壳 | 留 | 历史盘点已标保留的身份副标题/未开放/空错不改；已有本页范围折叠不重复整理 |
| 监督决策、原操作查询/丢 ACK 恢复、BotDesk、Bot 间线程 | PARK / 排除 | 未修改，不把恢复与证据当提示删除 |

唯一产品代码 diff 为 `web/components/bot-shell.tsx` 的详情说明容器。README、台账、AGENTS、CLAUDE 与 OpenWolf 状态/经验记录同步维护，模块业务五档和对象闸门不升档。系统位置沿原 BotShell；输入/输出/API、权限、上下游集成与失败恢复均不变，无新功能链。

## 验证与边界

| 检查 | 实际结果 |
| --- | --- |
| 定向 Vitest：bot-detail、bot-list-honesty、bot-admin-list、bot-admin-create、studio-shell-mode | 5 文件、37 项通过，0 skip |
| `npm run typecheck -w orafo-web` | 失败；未宣称完整类型门通过 |
| TypeScript 原生 API 同配置对照：当前文件 vs 从 HEAD 读取的原文件（虚拟 readFile，无磁盘回退） | 基线 71 / 当前 71 条诊断，路径、位置、错误码和消息排序后逐条相同，无新增诊断；包括首页路由和个人智能体等既有问题，不跨任务修复 |
| 隔离 Edge headless，生产 BotShell + 原 globals/page-completion CSS，synthetic botsApi 夹具 | 1280/390/320 宽度默认关闭；Enter 展开、点击收起；展开前后无横溢，创建时间保留；模拟 PATCH 失败仍在关闭说明之外可见 |
| 同夹具 detail/list/admin 各 200/401/403/404/500 | 15 个分支检查通过，empty 与权限/读取失败保持区别；pageErrors=[]，被网络守卫拦截的请求 0 |
| 初轮预览 | `.local` 路径被 Vite 403 拒绝，首轮超时保留为失败；改用普通临时夹具路径后成功，未放宽服务访问规则 |
| `npm run sync:fetch` | 仅 fetch origin，exit 1：任务分支无上游、相对远端 master 独有 286 / 落后 0；未 merge、未 push |
| `npm run plan:check` | exit 1：现有计划 156 阻断 / 90 提醒；不冒本轮计划或交付全部绿 |
| `git diff --check` | 通过 |

本轮在本树执行 `npm ci --ignore-scripts --no-audit --no-fund` 安装依赖。npm 对本树 CLI bin 的换行规范化经内容等价检查恢复；没有产品 CLI 变更。自有预览仅 `127.0.0.1:5316`，自动登录关闭，代理目标设为不可用端口，botsApi 在夹具内替代，无共享主站/API/账号/SQL/模型调用。浏览器与自有 Vite 验后关闭；临时预览文件删除。未读取或操作 N1 工作目录。

本地证据保留在忽略目录 `.local/web6/`：夹具/检查脚本、`typecheck-comparison.json` 和六张三尺寸展开/关闭截图。截图只覆盖隔离壳组件，未包含完整主站导航，不作为主站视觉认可。未更改支付、G-04、决策能力、GPU/Comfy、执行框架、face、WO-10 或 Bot 间功能。

## 接手

审阅唯一生产 diff 和本地证据后，由集成人按其权限接收；用户视觉、共享主站版本和实际服务验收仍待。保持零 push，不借本轮扩展权限或移除既有红项。不自动重派任何 unknown。
