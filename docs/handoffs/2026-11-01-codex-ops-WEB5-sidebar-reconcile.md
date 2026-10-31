# WEB5 · Sidebar reconcile

2026-11-01，Asia/Singapore。R-1101-05，承接 R-1101-01 / R-1101-03，五档「有边界」。

## 范围与来源

- 工作树：`C:\Users\qianye\Documents\ChatGPT\orafo-wt-web5-20261101`；分支 `web/sidebar-reconcile-20261101`；基线 `f936b4e76df489d71793dbaf9113657b0e2023d6`。开始时 tracked 干净，仅两份用户提供的 WEB1/WEB3 handoff 未跟踪。
- 权威顺序：本次用户的 Kane 二级定稿 → feat-c 固定 `fb121a5f3e288898b3465dc053c63ea0bc6b49d2` → [WEB1](2026-11-01-codex-ops-WEB1-sidebar-4nav-land.md) / [WEB3](2026-11-01-codex-ops-WEB3-shell-secondary.md)。feat-c 用 `git show` 读取，没有整树覆盖较新的基线。
- WEB1/WEB3 都基于相同 f936；本轮只读其各自独立树的相关本地差异，窄合至 WEB5。来源文件 SHA256 清单在本树 `.local/web5-validation/source-receipt.json`；该清单被忽略，不随 Git 交付，实际可重跑组件测试随本 diff 交付。
- 保持本地可审查 diff；未 commit、未 push、未合 master、未访问或更新共享主站/数据库，未触碰 N1 honesty cwd。没有新增后端、模型调用、业务写、费用批准、权限或 Bot 间关系。payment / G-04 / Decision fake-enable / GPU·Comfy / harness / face / WO-10 均未实施。

## 冲突取舍与实际落点

| 冲突或重复 | 最终处理 |
| --- | --- |
| feat-c / WEB1 各有四项清单 | 保留 feat-c 的 `creative-shell-resident-nav.ts` 作为唯一常驻与搬迁 registry；`studio-navigation.ts` 只派生渲染字段与父项高亮。侧栏主导航恰好首页、项目、发现、Bot/助手，展开/折叠同源。 |
| feat-c 将发现落在示例；两交接落知识库 | Kane 定稿下采用知识库落点 `#knowledge`，保 `#discover` 别名；原 `#explore` / `#examples` 仍是创意示例。 |
| 两套发现二级；WEB3 的资源为平级 | 只接一个 `StudioSecondaryNav`。发现有知识库、创意示例、社区、素材、创作管理员；创作资源仅在知识库二级，`tools/skills/skill` 都选中该分支。没有接第二个 `DiscoverySecondary` 或 feat-c 的卡片区。 |
| feat-c 的管理员 / Bot 空态已过时 | 当前基线已有 `CreativeAdmin`、Bot 列表/详情/管理路由，保这些原实现；管理员 registry 改为真实 `#creative-admin`，不引入 `CreativeShellBotEmpty`。可导航不代表执行条件放开。 |
| 新建 / 空白画布原为常驻 | 收入首页新建菜单，沿原 `startNew` / `commitNew`；既有首页创作表单和入口保持。 |
| 项目导演台与独立 `#director` 范围容易混淆 | 项目二级保 WEB3 的 `#projects` / `#director`，后者 title 明示工作室范围独立导演台；关闭回项目。项目内仍通过原 CanvasAddMenu 的 `director` 动作打开原 overlay，文案改「3D导演台」，不声称独立页具有项目存档合同。 |
| WEB1 未覆盖公开社区；WEB3 使用另一套二级 | 原 `CommunityApp` 复用同一 `StudioSecondaryNav`，社区栏目选中；`main.tsx` 的 AuthGate 前公开分流及社区原权限完全沿用，没有把社区搬进私有工作室。 |
| 旧素材筛选 / Bot 子路由残留 | `#assets/:id` 后直接、历史或首页打开示例均重置 `mine`；真实 sidebar Bot 回调派原路由事件，回到列表，避免旧 local-assistant/admin 子路由残留。 |
| 开发者和工具按钮重复占常驻 | 工作室菜单收消息、帮助、设置与开发者动作；开发者项严格 `developer === true`，owner 不授资格，原深链 gate 保持。手机选择业务入口及菜单动作关闭抽屉，品牌首页也关闭。 |

导航输入仍是原 hash / View / verified developer grant；下游仍为原页面、原工作台动作及正常用户操作。二级链接保真实 href；普通点击走原私壳回调，Ctrl/Meta/Shift/Alt 和中键保留浏览器行为。没有额外执行对象、任务或账本。

## 验证

| 检查 | 实际结果与证据范围 |
| --- | --- |
| 四项 registry、二级、开发者矩阵、无障碍、社区路由与模式 | 最终连同实际闭包回放共 8 文件 / 58 项 Vitest 通过，0 skip，exit 0。首轮 1 条旧 source-string 冒烟断言仍期待 button 内联实现而失败，已适配统一 anchor 的实际语义后重验；原失败未当作产品通过。 |
| 整包独立 Vite bundle | `npm exec -w orafo-web -- vite build --outDir ../.local/web5-validation/app-dist` exit 0，最终 4.67 秒；保原大 chunk / ineffective dynamic import 警告。该命令跳过 tsc，标准构建仍按下一行保红。 |
| TypeScript 基线对照 | 首轮 typecheck exit 2，在二级组件尚在写入时另有临时缺模块/隐式 any；最终全部产品与回放测试完成后，Compiler API 只读 HEAD 覆盖对照仍为基线 70 / 当前 70、完整消息/文件/错误码排序完全相同，新增诊断 0。标准类型不报绿。原始对照在 `.local/web5-validation/typecheck-comparison.json`。 |
| 浏览器组件冒烟 | 真实组件 + 合成回调，Edge 8/8 通过、exit 0、22.9 秒。涵盖 Agent/Bot、四项顺序、知识库资源/素材/管理员、原画布添加菜单、owner/developer、折叠、320/390 抽屉及键盘焦点；每项拒绝所有非同源 GET 和所有 HTTP 写。没有 pageerror 或网络拒绝。 |
| 浏览器首次启动失败 | 原 51995 在 Windows 上 `listen EACCES`，测试未启动。未触碰占用方或改系统规则；用 Node 自有 loopback 的 OS 分配空闲端口 54084 后独立重跑，原失败留界。 |
| 截图复核 | 已查看 `agent-discover-1440.png`、`mobile-discover-320.png`、`mobile-drawer-320.png`：四项可见、资源位于知识库、320 自动换行、抽屉稳定。均为带明确隔离标记的组件页，不能冒完整 App 或用户视觉认可。 |
| 实际导航闭包回放 | 新增 `studio-navigation-routing.test.ts`，AST 提取真实 page 的 navigate、sidebar 回调、handleHash 及原 navigateHash，4/4 定向通过。旧素材经首页转示例在无路由事件时也清 all；三类 Bot 子路由回列表恰一次 push/事件。只读 f936 原函数负控实际保 mine，同一 all 断言失败；当前函数通过。首轮回放4失败来自夹具把 exported function 放进表达式，AST 转 FunctionExpression 修复，未冒产品负控。纯内存状态不代表登录 App 或真实 API。 |
| 文档与差异 | `features:build` / `features:check` exit 0，仅重生原来源摘要；`docs:check` exit 0，997 Markdown / 7009 目标 / 0 断链。`git diff --cached --check` exit 0。新增文件已暂存以便 index-aware 文档检查，保持未提交；外部新增说明未纳索引。 |

本树 `.local/web5-sidebar-reconcile/` 保存截图、JSON 报告与 13 项输入 SHA256 防漂移回执；`.local/web5-validation/` 保存来源、编译对照与 bundle 日志。它们均被忽略；可复验脚本为本次 `e2e/sidebar-4nav.*`。

```powershell
npm ci --ignore-scripts --no-audit --no-fund
npm exec -w orafo-web -- vitest run lib/orafo/creative-shell-resident-nav.test.ts lib/orafo/studio-navigation.test.ts lib/orafo/studio-secondary-nav.test.ts lib/orafo/studio-navigation-routing.test.ts lib/orafo/developer-navigation.test.ts lib/orafo/surface-a11y-smoke.test.ts lib/orafo/community-routing.test.ts lib/orafo/studio-shell-mode.test.ts
node e2e/sidebar-4nav.build.mjs
node node_modules/@playwright/test/cli.js test -c e2e/sidebar-4nav.config.ts
```

54084 仅为本树组件服务，Playwright 禁止复用现有服务；端口冲突不得接管他人进程。运行结束由自有 Playwright webServer 退出。

## 停点与接续

- 标准 tsc / `npm run build` 的既有 70 条类型问题仍 PARK，包括助手历史 conversationId、page 帮助路由联合类型、静态示例 isExample/sample 等；不跨本任务改写相邻业务。
- WEB1 完整 App 因缺 `GET /api/v1/bots` 合同的失败是该来源的真实停点。本轮没有扩其夹具、填假列表或重跑完整 App 刷绿；8 项组件通过不代替该来源失败。原帮助完整旅程只适配菜单与 link 选择器，本轮没有运行。
- 十一月原文已合登记 R-1101-01/R-1101-03/R-1101-05；原投影生成器固定十月，不以旧投影绿称十一月已收录。README、AGENTS、CLAUDE 与 OpenWolf 本轮记录同步，模块业务五档未提升。
- 源码/隔离证据不代共享部署、完整登录业务链、用户视觉或另一机 ACK。后续集成人先审本树 diff，再组合验证，保持四常驻与单一二级实现，保费用、采用及 unknown 原 ID。
- 执行中出现外部未跟踪 `docs/design/bot-agent-shell-tip-rules.md`，非本轮创建/修改，保留原样，不纳 WEB5 交付范围。

WEB5: sidebar-reconcile — 四常驻与单一二级已合审落本树，源码/隔离证据分层，零 push。
