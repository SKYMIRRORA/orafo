# WEB3 — 发现 / 项目壳二级收纳

## 范围与来源

- 用户本轮 Kane 定稿为权威，覆盖草图开放问题；需求 R-1101-03。工作树 `C:\Users\qianye\Documents\ChatGPT\orafo-wt-web3-20261101`，分支 `web/shell-secondary-20261101`，基线 `f936b4e76df489d71793dbaf9113657b0e2023d6`，初始干净。
- 独立树本地改动，零 push、无 PR、无共享发布；未操作 N1 main A33 honesty cwd，未访问共享 5173/API/数据库。未实施 payment、G-04、Decision 放开、GPU/Comfy、deepseek-harness、face 或 bot↔bot。
- 只做壳内层级和路由收纳，不承担 WEB1 的侧栏根组件与首页菜单修改，不添加第五个常驻项。

## 实现与系统接入

| 用处 / 位置 | 输入 / 复用 | 输出 / 接入 |
| --- | --- | --- |
| 发现二级，减少散落的常驻页 | 现有知识库、示例、素材、资源、创作管理员与社区 | `shell-secondary.tsx/css` 提供知识库 / 创意示例 / 社区栏目和素材 / 创作资源 / 创作管理员二级链接；真实 anchor 可后退、前进、直接打开 |
| 工作室壳 | `web/app/page.tsx` 原 View、会话和帮助帧 | 根据当前帧显示对应二级导航；管理员在两种模式都显示，不附加模式权限。关闭管理员返回知识库 |
| 社区壳 | 原 `CommunityApp`，独立公开路由和身份核验 | 发现导航接在 `.community-main`，不改 RootRoute/AuthGate/CommunityEntry/社区权限与变更队列 |
| 项目工作台 | 原 `#projects`、`#director`、画布内导演台 | 项目页和独立导演台显示项目二级；关闭独立导演台回项目。画布内原 overlay 与参考接线复用，无第二套导演台 |
| 兼容 | 所有原 hash 及资源详情路径 | `#discover` 是知识库落点别名，不创建新 View；`#explore` 切回示例时清掉旧素材筛选；旧 `#examples` 仍有效 |

权限、费用、采用、原 Run/unknown 沿原链，导航本身无写请求。没有新增后端、迁移或模型调用。开发者项原 developer 守门保持，本组件不输出开发者入口。

## WEB1 集成约定

- 四常驻为首页 / 项目 / 发现 / Bot或助手。发现可指向 `#discover` 或 `#knowledge`，均以知识库为落点。
- 发现的 active 归属应包含 `knowledge/explore/assets/asset-management/tools/skills/skill/creative-admin`；`explore + filter=mine` 是旧素材视图，仍归发现。
- 公开社区继续原 `#community` 及 `#post/:id`、`#creator/:id`、收藏/通知等原路由，不把它冒充 `#explore`，不塞回私有 AuthGate。
- 项目工作台承接 `#director`；不要将已定发现项放到项目常驻。
- 新建 / 空白画布归首页菜单，开发者项仅 developer 可见且不常驻，均由 WEB1 修改其负责文件。本树旧侧栏尚在，不能单独宣称四常驻整体验收完成。
- 代码接点只有 page.tsx 的 import、hash 分支、StudioTopbar 后二级导航、两个 close 返回；合 WEB1 时保留双方相邻改动即可。没有修改 studio-sidebar.tsx、studio-topbar.tsx、bot-shell.tsx 或 workbench.tsx。

## 本地验证

- `npm ci --ignore-scripts --no-audit --no-fund` 成功，仅本树依赖安装，未改锁文件。
- `npm exec -w orafo-web -- vitest run lib/orafo/shell-secondary.test.ts lib/orafo/community-routing.test.ts`：2 文件 / 11 项通过，覆盖归属、资源别名、原公开路由边界及项目回链。
- 隔离 Vite `127.0.0.1:5189`，mode=test、自动登录关闭、API target 指向未提供服务的 `127.0.0.1:1`。只加载真实二级导航组件夹具；1440 / 390 / 320 各核 6 个发现链接、选中态、项目↔导演台往返，0 横溢、0 pageerror。截图在 `.local/web3-shell-secondary/discover-{width}.png` 和 `project-{width}.png`，摘要 `ui-check.json`。已查看 320 宽实际截图。这是组件隔离验证，不是完整 App、主站、用户视觉或业务验收。
- 标准 `npm run typecheck`、`npm run build` 均在 TypeScript 阶段失败，涉及原 page 路由联合类型、personal-agent-workspace 缺 conversationId、静态示例 isExample/sample 等；不跨范围改写相邻任务。基线对照、独立打包及最终检查结果见下方追加记录。

## 交付与下一步

本批保持本地未提交变更，未 push；无远端回读或实体 ACK。由集成人审阅本工作树 diff，与 WEB1 的四常驻/首页菜单组合后，先解决其负责的基线类型红项，再做完整 App 与实际页面验收。不能将二级导航测试升级为完整商业链可用。

## 最终验证补记

- 使用 TypeScript Compiler API 按本树 tsconfig 完整编译，对照时将本批改动的两个既有 TSX 文件只读投影回 `git show HEAD:<path>`，其余输入保持一致；排除临时 UI 夹具。基线 70 条 / 当前 70 条，按文件、诊断码和完整消息排序后完全一致，新增诊断 0。原始 JSON 见 `.local/web3-shell-secondary/typescript-comparison.json`，没有将标准类型检查改称通过。
- `npm exec -w orafo-web -- vite build` exit 0，3036 模块、9.63 秒；保留现有大 chunk 和无效动态 import 警告。这是独立打包通过，标准 `npm run build` 仍因上述类型红项失败。
- 三尺寸组件截图与浏览器记录保留在本树 `.local/web3-shell-secondary`。临时 HTML/TSX 已移入该证据目录，5189 自有预览已关闭；没有清理他人服务或数据。
- `npm ci` 对工作区 CLI bin 的换行归一化已核为纯 EOL 差异并恢复，本批不交付 CLI 改动；锁文件无差异。
- 同次已更新十一月需求台账、README 当前边界、AGENTS/CLAUDE 及 OpenWolf 接续记录；未抬高原模块业务五档、未更改对象闸门。
