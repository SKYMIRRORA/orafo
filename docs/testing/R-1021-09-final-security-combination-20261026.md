# R-1021-09 / R-1024-03：最新安全主线与双机成果最终组合验收

本轮冻结输入为 `cd83404525703785efbe1f3808b7d9e029405152`，包含 475 安全/交互与新依赖、a5/7cce CLI 完整工作流和 b561 物理根路径修复，以及本轮严格专业交接/记忆锁序、G5 音频定位、R38 宿主 CTA 和写请求前的新鲜 API 身份门。本文证明该冻结源码在独立环境的最终结果，不表示共享部署、另一实体电脑已拉取、真实商业模型质量或用户视觉认可。

相关原任务仍见 [双机需求汇总](../handoffs/R-1021-09-requirements-from-other-computer.md)、[G5 组合验收](R-1023-04-g5-harness-integration-20261026.md)、[专业岗位交接](../handoffs/R-1023-07-creative-team-center.md)和 [交付身份门验收](R-1026-06-frontend-delivery-fresh-mutation-20261026.md)。本次不修改集中账或生产源码；由主代理接入本文并统一记录 Git 交付。

## 冻结输入与依赖

- 独立树：`C:/Users/qianye/.codex/worktrees/final-web-security-combination-20261026/orafo`，分支 `codex/final-web-security-combination-20261026`。
- 验证前后 HEAD 均为 `cd83404525703785efbe1f3808b7d9e029405152`，Git tree 均为 `9579bead116aa94ee6d2b1487e2812f11a5aa394`。
- 对 `backend/`、`web/`、`e2e/`、`scripts/`、`packages/`、根 manifest/lock 的 4122 个 tracked 文件按路径排序，逐文件 SHA256 后序列化封印；前后原始字节摘要均为 `af7978126258d24c7154165541ee990dfa703d9407b3ebec512964975d57bc7f`，**0 源码漂移**。该 raw 摘要描述本次实际 checkout；跨机规范源码身份另按上述 Git tree 核对。
- 新依赖锁为 475 的原字节，SHA256=`5c3eed0b43b9c07786c011fd58409be81512c8d8ee328868523879440f85fa1a`，Git blob=`f2636d5ce81a2c1f855ecdc3bf248440454079cf`。新 Windows checkout 的 CRLF 仅在本树规范回冻结 blob 的 LF，并保留原 `.raw`；canonical index blob 不变，验证开始和结束均无产品内容差异。
- 复用 `C:/Users/qianye/.codex/worktrees/engineering-audit-20261026/orafo` 的已核依赖，未安装或修改原树依赖。此前只读审计核 342 个实装包无版本差异、无必需缺失；77 个不兼容 Windows/x64 的可选包及其子依赖正常省略，`npm ls --all --offline` exit 0、problems 为空，隐藏锁对应项版本/下载身份/完整性一致。
- 实际 Node `22.22.2`、Vite `8.3.5`、Web 本地 Zod `4.6.7`、React/DOM `19.2.6`、Vitest `5.0.4`、TypeScript `5.9.3`、Playwright `1.64.0`。没有拿旧 unfinished 锁下结果代替新依赖验证。

依赖复用采用本树自有的根/Web/CLI `node_modules` 容器、336 个目录 junction 和 43 份小型 metadata/`.bin` 副本；包本体只读指向已核目录，两个 workspace link 明确指向本树 `web` 与 `packages/cli`。实际 `npm test`、CLI、Web cwd 和应用源码均在本树，没有执行另一树的 workspace 产品源。Vite/Vitest 的 `.vite` 与 `.vite-temp` 已核为本树普通目录，缓存没有沿整目录 junction 写回依赖提供者。

## 最终实际结果

| 检查 | 该冻结输入的结果 | 本机证据，均相对 `.local/final-web-security-combination/` |
| --- | --- | --- |
| **完整 `npm test` 一次** | exit 0，113.154 秒；原脚本完整执行根 Node → CLI → Web → Studio，没有拆掉失败阶段 | `all.log`、`all-receipt.json` |
| 根 Node 脚本 | 127 PASS / 0 FAIL / 0 SKIP，26.508 秒 | 同上第一份 TAP 汇总 |
| CLI | 347 顶层、含子例总 372；368 PASS / 0 FAIL / 4 原 SKIP，69.133 秒 | 同上第二份 TAP 汇总 |
| Web Vitest | 4477 PASS / 0 FAIL / 3 原 SKIP，共 4480；272 文件通过/2 文件跳过，共 274，16.27 秒 | 同上 Vitest 汇总 |
| Studio | PASS，属于该次 `npm test` 的最后一阶段 | 同上结尾 `PASS: project creation…skill catalog` |
| Web TypeScript | `tsc --noEmit` exit 0 | `type.log`、`type-receipt.json` |
| 完整生产包 | Vite 8.3.5，2824 模块，exit 0，构建 1.37 秒 | `build.log`、`build-receipt.json`、`dist/` |
| 发布/live-source 脚本 | 33 PASS / 0 FAIL / 0 SKIP，2.179 秒 | `delivery.log`、`delivery-receipt.json` |
| 同一完整 App 包：WebMCP | 6 PASS，0 skip/retry/flaky/unexpected，9.260 秒 | `webmcp/results.json`、`webmcp.log` |
| 同一完整 App 包：R38 宿主 | 8 PASS，0 skip/retry/flaky/unexpected，15.921 秒 | `markdown/results.json`、`markdown.log` |
| 同版 FilmTimeline 专属组件包 | 17 PASS，0 skip/retry/flaky/unexpected，19.038 秒 | `audio/results.json`、`audio.log` |

没有将不同层级、专项子集或历史轮次相加为“产品全部验收”。CLI 的 4 个原 skip 具体为两个 Windows 文件权限/悬挂链接边界，以及两个显式 live CLI/MCP 用例，**不是四个都因 opt-in**。Web 的 3 个原 skip 为 retained S6 视频证据、retained pre-provider 失败证据及未启用的本机小说合同；没有补造原留家证据或打开 live 开关消除跳过。

33 个脚本检查同时保留新 HTML start-tag 解析的四个恶意引用负例和一个本地无引号正例、默认身份缓存内写请求重核/不借旧在途检查/原 ID 丢响应恢复三项，以及原锁、CAS、原件备份、Cookie/CSRF/body、旧资源和并发回滚检查。新旧 hunk 没有相互覆盖。

## 页面包与范围

完整 App 包只构建一次，WebMCP 与 R38 均通过各自配置指向同一个绝对 `dist`；音频沿同一冻结的生产 `FilmTimeline` 源构建独立组件包，不冒充普通 App 页面。

| 产物 | 文件与总字节 | 排序文件清单摘要 SHA256 |
| --- | --- | --- |
| 完整 App `dist/` | 201 文件 / 24890022 字节 | `c63cf2c7acac6182aa4b012272d311cc6c030c086cf32c4d7f7e23e0f76697ef` |
| 音频组件 `audio-dist/` | 3 文件 / 387816 字节；1932 模块，构建 516 ms | `462cee099da5d8f1e215e26aaf4de54e90cdf5499b1873be7acef82bc5e92702` |

摘要算法为清单中每项 `{path,size,sha256}` 按路径排序后 `JSON.stringify` 的 SHA256；完整清单分别为 `dist-manifest.json`、`audio-dist-manifest.json`。合成低幅视频源 SHA256=`e42afb047ad571bcde621891c4bebe0f2358e85bc8559b9b866984f0bcb401a6`，只读使用原合成 fixture，没有新增商业生成。

- WebMCP 六项使用真实 App 注册 callback 和合成 `document.modelContext` 浏览器桥；覆盖四种 create-only 项目、非法参数零写及缺原生 UUID 的安全随机回退，不冒充浏览器原生 WebMCP 发现实现。创建作用只落测试 fixture，不启动文字规划或模型。
- R38 在 1280/720/390/320 核普通 Skill 正文/头部、完整消息锚点/脚注/末尾、唯一 inline 小拍入口与 CTA。只读样本不当真实发布、采用或用户视觉认可。
- 音频 17 项包括真实 1/2/4 放大、静音/淡入淡出/seek/双轨、当前使用位置定位后真正暂停且一次恢复、Activity 隐藏与卸载、旧 scope 异步返回、owner abort、视频/同源音源和不透明跨源的明确原生 0–1 边界。生产模式组件保留 StrictMode 外壳；没有另外开启开发版 replay opt-in，不能写成新增独立 StrictMode 开发双执行验收。

## 命令与关闭的开关

实际完整测试为本机 Node 安装附带的 npm CLI 执行 `npm test`，子 npm/Node 的 PATH 也固定到同一安装；没有使用作者 workspace bin。Vitest 仅以 `VITEST_MAX_WORKERS=4` 控制并行，不改 include 或断言。类型和生产构建分别从本树 `web` cwd 执行，构建采用原 Vite 配置和 `--configLoader runner`。

```text
npm test
node <本树>/node_modules/typescript/bin/tsc --noEmit
node <本树>/node_modules/vite/bin/vite.js build --configLoader runner --outDir <本树>/.local/final-web-security-combination/dist
node --test --test-reporter=tap scripts/frontend-delivery.test.mjs scripts/frontend-live-source.test.mjs
node node_modules/@playwright/test/cli.js test -c e2e/webmcp-create.config.ts
node node_modules/@playwright/test/cli.js test -c e2e/markdown-host-integration.config.ts
node node_modules/vite/bin/vite.js build --configLoader runner --config e2e/timeline-audio.vite.config.ts
node node_modules/@playwright/test/cli.js test -c e2e/timeline-audio.config.ts
```

所有子进程显式 `ORAFO_DEV_AUTO_LOGIN=false`、`ORAFO_CLI_LIVE=0`、`NOVEL_LOCAL_CONTRACT=0`、`ORAFO_TRACE_HTTP_REAL=0`、`ORAFO_API_TARGET=http://127.0.0.1:1`；商业/live/provider-key 环境不传给子进程，未从原树复制 `.env` 或登录数据。WebMCP/R38 的 dist/evidence、音频 build/dist/evidence/video 均显式指向本树输出或原只读合成视频。逐任务命令、时间、退出码和开关写在 `*-receipt.json`，浏览器均 workers=1、retries=0。

## 原失败、警告与服务边界

本轮正式测试没有失败，也没有为通过修改源、测试或断言。准备时新 Windows checkout 的 lock CRLF 被一致性闸门拒绝后才按 canonical blob 规范；一次 npm 查找先遇用户目录 shim，改为核实际 `process.execPath` 所在安装的 npm CLI 后才启动正式套件，未替换锁或安装版本。准备信息不包装成产品回归失败或首轮业务失败。

保留原 Vite 大 chunk/动态导入提示、`envFile` 弃用和 `NO_COLOR` 提示。隔离完整 App 没有发布版本端点，版本提示只读 GET 被明确的 `127.0.0.1:1` 代理拒绝并保留 stderr；不是访问共享 API，也没有因此降断言、自动重试业务写入或把日志写成“所有 HTTP 零错误”。页面用例自己的 page-error/业务写入检查全部通过。

所有正式子进程退出 0；Playwright fixture 只使用本任务 5324/5325/5326，最后三端口实际均无监听。Node 脚本的自有临时 HTTP/目录由原测试 teardown 结束；没有新起数据库、共享静态服务、worker 或商业供应商。未执行 SSH、原 unknown 重派/取消/释费、真实采用、订单或生产迁移。原运行库、运行数据与受保护工作树保持原任务所有权。

`97377523` 的旧依赖检查点和原产物仍在另一独立树 `final-web-combination-20261026/orafo/.local/final-web-combination/`，当时 UI 未启动。它不计入本轮任何结果；当前全组实际在新冻结、新锁下重跑。之后若主线仅追加文档，应先比较上述受检业务/合同/测试路径无差异，再承接本证据，不因纯文档提交重复业务调用。

## 关键证据 SHA256

原始日志、媒体、浏览器 trace、包及依赖布局均留本机 ignored `.local`，不入 Git。另一端可取得本文和源/测试提交；原始证据是否另行取到须单独记回执。

| 相对证据目录的文件 | SHA256 |
| --- | --- |
| `all.log` | `06a6ec92bbc0ecf725990c1168622452119e1fc47efdb16bcc35094b2dec1cc0` |
| `build.log` | `0977ccd3a9bfc618962052e1dbb844c36e25bb5ed9c5721a7d0ae0b44bfee847` |
| `type-receipt.json` | `2ba1cbbf26820409fea7426b625bb761bd7ccd9ad699333209e3f16f421a7f2e` |
| `delivery.log` | `5614f74ac4e4211fbe64ae3258fbf427f4e0dff0ba64effd35a09e915580fac3` |
| `webmcp/results.json` | `4ba8b235d910baabeee9000715b258853bacd05e44dd0f3786458756fc7587cb` |
| `markdown/results.json` | `cd2fb0fe5cebd2602b809d1db5d5e26ae9262e445a61560b7218008cd0d33dbc` |
| `audio/results.json` | `07494803044dc4e34973928fa8a30dc27d786efada88a901326bbda22ed4fcd7` |
| `seal-before.json` / `seal-after.json`（相同） | `36f225b7c062b62a12b1854fcf7511ce812b179eaca2efa590cc9c58321d23dd` |
