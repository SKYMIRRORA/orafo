# WEB1 · Sidebar 4nav 落地交接

日期：2026-11-01（Asia/Singapore）。需求：R-1101-01，五档「有边界」。

## 范围与来源

- 权威为本次用户内嵌的 Kane 二级归属定稿，覆盖草图开放问题。用户指定配置为 `gpt-6.1-sol + ultra`。
- 仅修改 `C:\Users\qianye\Documents\ChatGPT\orafo-wt-web1-20261101`，分支 `web/sidebar-4nav-20261101`，起点 `f936b4e76df489d71793dbaf9113657b0e2023d6`；起始 tracked 工作区干净。
- 交付为本树可 diff 改动，不做 push、合主线或共享发布；不修改 N1 main/A33 工作目录。不新增权限、业务合同或 Bot 间关系。
- 禁区 payment / G-04 / Decision fake-enable / GPU·Comfy / deepseek-harness / face 未实施改动。

## 实际修改

| 文件/组件 | 变更 |
| --- | --- |
| `web/lib/orafo/studio-navigation.ts` | 单一四常驻清单「首页、项目、发现、Bot/助手」；真实二级路由映射所属一级高亮。 |
| `web/components/studio-sidebar.tsx` | 主导航仅渲染四项，含文字/折叠图标态；新建等独立业务行移出。消息、帮助、设置与开发者项收进工作室菜单；开发者项严格 `developer === true`，owner 不授资格。手机选择主项或菜单动作关闭抽屉。 |
| `web/components/studio-secondary-nav.tsx`、同名 CSS | 首页新建菜单；发现下知识库、创意示例、社区、素材、创作管理员；知识库下知识文档/创作资源。管理员无模式显隐条件，两模式沿同一入口。具名导航、当前态、键盘焦点及窄屏换行。 |
| `web/app/page.tsx` | 二级导航接原动作和原权限。发现默认进入原 `#knowledge`；增加 `#discover` 别名。Bot 主项派发原路由事件，避免沿用旧 Bot 子路由；旧 `#assets/:id` 高亮素材。原独立导演页关闭回项目，管理员关闭回知识库。 |
| `web/components/canvas/canvas-chrome.tsx` | 项目工作台现有添加菜单 `director` 动作文案改「3D导演台」；仍走原 Workbench `onPick → openDirector → DirectorConsole overlay`，未新增执行合同。 |
| `web/lib/orafo/studio-navigation.test.ts` | 新增四项、归属、开发者矩阵和真实组件静态渲染检查。 |
| `web/lib/orafo/developer-navigation.test.ts`、`surface-a11y-smoke.test.ts` | 适配现行 IA，保留开发者原权限矩阵及无障碍检查。 |
| `e2e/sidebar-4nav.*` | 可重跑的隔离组件浏览器冒烟，导入真实导航/项目添加菜单，动作回调为合成夹具；固定 source SHA、防漂移、拒绝非同源 GET 与所有 HTTP 写请求。 |
| `e2e/sidebar-4nav-app.config.ts`、`sidebar-4nav-app.spec.ts` | 完整 App 在51992的只读夹具冒烟，重用原 prepare/proof，不允许业务写入或未匹配请求。结果为1 failed，保留缺 Bot GET 合同的证据停点。 |
| `e2e/help-context-navigation.spec.ts` | 原帮助旅程选择器适配菜单与发现二级；该完整套件本轮未运行。 |
| `docs/design/2026-11-需求台账.md`、模块进度、README、CLAUDE、AGENTS、`.wolf/STATUS.md`、`.wolf/cerebrum.md` | 按月登记 R-1101-01，记录源码/实际发布边界；未整体提升业务五档。 |

## 接线路径与冒烟清单

| 核对项 | 落地点 | 证据范围 |
| --- | --- | --- |
| 常驻恰好四项且顺序固定 | 首页 → 项目 → 发现 → Bot/助手 | 定向测试通过；浏览器结果见下节 |
| 新建/空白画布 | 首页 → 新建 → 新建创作/空白画布 → 原 startNew/commitNew | 组件动作验，不实际创建用户项目 |
| 素材 | 发现 → 素材 → 原 `#assets`；整理/回收仍原 `#asset-management` | 原素材权限及读写合同未改 |
| 创作资源 | 发现 → 知识库 → 创作资源 → 原 `#skills`；`#tools`、`#skill/:id` 保留 | 不在一级或发现平级额外造资源项 |
| 知识库/示例/社区 | 原 `#knowledge` / `#explore` / `#community` | 社区仍为独立公开页，详见 PARK/未改 |
| 3D导演台 | 项目 → 打开项目 → 画布工作台添加菜单 → 3D导演台 | 原 `director` action，未把 workspace 存档宣称为项目独立存档 |
| 创作管理员 Agent+Bot 可见 | 两模式均从常驻发现 → 创作管理员 → 原 `#creative-admin` | 导航可见不放宽管理员执行条件 |
| 开发者项 | 工作室菜单 → 功能与进度/开发者中心 | 仅原服务端 developer 真值；不增加常驻行；直达原 gate 保持 |
| 工具/二级页所属高亮 | 素材/资源/管理员归发现，编辑器/导演页归项目，Bot 子页归 Bot/助手 | 映射与组件检查 |

## 验证与证据

- 定向 Vitest：`developer-navigation.test.ts`、`surface-a11y-smoke.test.ts`、`studio-navigation.test.ts`，3 文件 / 22 项通过，0 skip，exit 0。
- 整包 Vite bundle：依赖修复后 exit 0，7.61 秒。此命令仅打包，不能代表标准 `tsc && vite build` 通过。
- 导航独立 TypeScript 检查（sidebar、secondary、映射与新增测试）：exit 0。整仓 `tsc --noEmit -p web/tsconfig.json`：exit 2，70 处诊断。HEAD compiler-host 只读覆盖对照同为70处，逐文件/错误码的计数一致，无新增导航诊断。涉及助手历史的 conversationId、示例 isExample/sample 等；未越界修复，标准构建仍 PARK。
- 首次本树 `npm run install:ci` exit 0 但有 ENOSPC 告警，lucide-react 1.31.0 留下空文件，导致第一次 Vite/夹具构建失败。随后取相同版本 tarball 修复本树 node_modules，重建通过；不改锁文件。安装引起的 CLI 文件换行已按原检出规则恢复，无 CLI 交付差异。
- 本地持久证据在 `.local/web1-validation/` 与 `.local/web1-sidebar-4nav/`；目录被忽略，不当作随 Git 交付的资料。复验脚本在本树 e2e 文件。
- 实际组件浏览器完整冒烟：8/8，通过，exit 0，46.2 秒；抽屉稳定布局与截图复核：2/2，通过，exit 0，16.1 秒。覆盖 Agent/Bot、owner 非开发者与开发者、展开/折叠、320/390、菜单键盘与焦点、手机菜单关闭。没有 pageerror、API 调用、HTTP 写请求或外部网络尝试。51991 自有服务已退出，11 项构建输入 SHA 无漂移。
- 截图已人工查看：`agent-discover-1440.png`、`mobile-discover-320.png`、稳定后的 `mobile-drawer-320.png`；Agent/Bot 另有 1440/320/390 及折叠截图。仅接受稳定截图，最初抽屉过渡帧已保留为 before-stabilization 历史。夹具正文明确标记合成回调，不冒完整产品画面。
- 文档 `features:build`、`features:check` 已 exit 0；仅证明原投影来源一致，不能证明已纳入 11 月新需求。文档链接 checker 读取 Git index，新增文件未入索引时曾报 7 条缺文件；纳入本地交付索引后 `docs:check` exit 0，7009条目标/0断链。未提交、未 push。
- 完整 App 只读冒烟：**1 failed / exit 1**。四常驻、两模式、首页菜单、发现素材/管理员/资源和旧 Bot 子路由回列表的 UI 断言都已走过；最终 proof 因原夹具没有 `GET /api/v1/bots` 合同而拒绝。该请求已中止，只核列表壳出现，失败时截图仍为「正在读取助手」，没有证明列表读取结果；没有扩夹具或重跑刷绿。账本 `writes=[]`、`pageErrors=[]`、外部导航/弹窗0，未匹配请求仅 `/api/v1/bots`。前端 metadata 只到自有预览的死代理127.0.0.1:1，没有共享 API；51992已关闭。原件在 `.local/web1-sidebar-4nav/app-evidence/`；打包 index SHA256 为 `b6976feec38c7c5237a9b72700dbf20a7b7798d46a5dc47ea78957bc550c279e`。

隔离组件复验（仅本树依赖与自有静态端口，不启动共享服务）：

```powershell
node e2e/sidebar-4nav.build.mjs
node node_modules/@playwright/test/cli.js test -c e2e/sidebar-4nav.config.ts
```

## PARK / BLOCKED / 未改

- **PARK：整仓类型检查/标准构建**。本树已有类型不一致，当前不能签标准构建绿色；本轮保持导航范围，未改 N1/A33 或其它业务模块。
- **PARK：11 月需求生成投影**。`scripts/feature-progress.mjs` 的来源列表仍固定读取 10 月。11 月正文已登记；原投影检查通过也不代表已纳入 R-1101-01。未为导航任务扩改需求生成器。
- **PARK：完整 App 全绿证据**。现有只读夹具缺 `GET /api/v1/bots`，最终证据闸门真失败。导航 UI 断言已走过不等于 Bot 列表读取合同或完整业务链通过；未拿组件8绿替代该红。
- **未改：社区公开壳**。`web/app/main.tsx` 在 AuthGate 之前选 `#community`；发现入口真实接到该原路由。社区页继续独立呈现，未嵌进私有 Studio 或新增登录资格；社区页内统一四项壳不在本批完成范围。
- **未改：3D外部请求合同**。Workbench 外部导航请求没有 director 类型；不新增一个假请求或把 `#director` 独立工作室页冒作项目 overlay。使用已有项目添加菜单；历史 `#director` 深链接仍可用，存档仍是原账号/工作室范围。
- **未改：业务执行/付费/采用**。仅重排已有入口。管理员的原限制、Bot 的真实能力与未开放状态、费用、unknown、原稿、存储权限均沿原合同；没有新增付费调用或业务数据写入。
- **未验：完整 App 登录业务链、共享主站视觉、用户视觉认可、另一机接收**。隔离组件回调及 bundle 证明不代签这些验收；本轮不部署、不访问主站、不 push。

WEB1: sidebar-4nav land — 四常驻与二级接线已落本树；验收按本交接分层，零 push。
