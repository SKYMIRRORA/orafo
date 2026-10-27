# 知识库灵感入口：模型输入许可与原选择回归

本轮从主线 `6dbd3854bbefe8582a51f0c4e06ce70cafc62744` 的独立代码/文档对齐树开始。以下是 **6dbd 源码候选的 19 UI 检查点**，不是共享主页面部署、真实供应商调用或视觉认可回执；R05/R06 原六页部署历史保持。验收期间远程主线前进到 `01c8bdeec812d811b72356a7dd2ffc2126e99485`，主代理将正常合入后另跑 canonical 生产构建，不把本检查点冒充新主线最终整包。

后到主线合成说明：本任务树继续承接 `ed8982e5` 至 `e1145cec05bb8d7a12567eb938a1732eeb78065f` 的业务增量，知识组件 canonical blob 仍为 `2259374fb8f3444040dda56770159062d629c66b`，没有重开本修复。账号管理、认证、消息本机草稿与媒体暂停另有新源；帮助已按它们补充 [覆盖增量](../help/coverage.md)，不把这里 19 UI 或旧 App 包当成新组合全部已验。新主线完整类型/生产构建与全 Web 结果由主代理另记，R08 原真实业务回执仍见 [用户管理交接](../handoffs/R-1026-08-user-management.md)。

此次合后文档专项为 14 篇帮助检查、4 导出 Node 测试与 8 文件 127 相关单元全部通过；其范围是帮助、账号/认证原请求、消息本机草稿及媒体上传，不把该计数并入原 122 或 19 UI。这里只更新帮助与本回执，未重新执行 R08 历史真实 PG/App 验收。

## 实际缺陷与契约依据

- `web/components/knowledge-library.tsx` 的原 `create` 虽重新 GET 所选知识，却只排除过期/归档；它把知识机制、用法、避坑和来源 URL 直接写入 `buildDramaCreativeBrief`。
- `web/app/page.tsx` 的 `beginCreation` 把该 brief 交给默认 `automatic` 的 `commitNew`，进而到 `fillFilmPlan`；`web/lib/orafo/film-run.ts` 调用 `createTextRun`，后者向 `/runtime/runs` POST 文字任务。因此这条链路具备真实模型派发能力，选入不是仅保存参考。
- 同一原知识卡的「模型输入许可」明确声明本条整理内容能否送入模型；`docs/design/2026-10-23-创作团队系统/15-开发者团队中心实施.md` 分开人工核验、model_input 许可和作者选取。选中灵感不等于维护者授予许可。
- 后端 `knowledge_model_input.go` 要求 grant 的 `validUntil` 非空、未来且不超过原知识期限；`knowledge_reference.go` 也明确拒绝 `ValidUntil == nil`。接口可空用于 unknown/revoked 等记录，不表示永久授权。grant/withdraw 同时推进 Meme 和 Permission revision。
- 原创建还会直接认领 GET 返回的新版本，并可能在等待读取期间作者改了故事、移除灵感或原组件被销毁后，继续调用旧 `onCreate`。

## 窄修与保持范围

生产改动仅 `web/lib/orafo/knowledge.ts` 与 `web/components/knowledge-library.tsx`：

1. 本入口发送知识整理正文前，要求当前已核验、知识未过期、许可为 allowed 且许可期限有效。缺少、unknown、revoked、无期限、非法或已到期许可均拒发送。原候选/unknown 仍可阅读、保留选择及在本地预览，常青机制和纯原创故事保持原行为。
2. 选入时分别记住原条目与许可修订。点击后 fresh GET 核对原 ID、两种修订和截止时间；改版不得自动用新正文替换作者所选版本，需明确移除再选。过期或撤回拒绝时保留故事与选项。
3. 故事、观众、时长、风格、比例或选择变化都推进输入版本；等待读取时变更输入、移除选择或卸载后，旧请求不调用 `onCreate`。批次响应必须先通过 mounted、namespace、输入版本检查才合入目录；原作用域的迟到正文不并入新作用域。
4. 新错误提示沿原样式。普通帮助补上原卡维护者 owner/editor 的真实 grant/withdraw 和原操作 GET 恢复步骤；不新增自动授权或重试操作。
5. namespace 每次变化都单调推进版本，A→B→A 不能恢复旧请求。许可维护在发出 grant/withdraw/原操作查询之前就使旧创建失效；未核清卡片保留阻断，只有明确回读才清。本次新创建还核原 namespace 的许可 journal；未知撤回即使刷新、重选、再次点击创建，仍拒发送并保同一原 commandId，不自动查询或重 POST。
6. 独立复审发现预先打开的内容编辑表单也能在创建等待时 PATCH 本卡。现原表单在保存开始前同样通知父版本与本卡阻断，onImported 明确回读时才清并合并新卡；成功变为 candidate/许可失效和 503 未知都不能让旧 allowed GET 继续创建。未知编辑关闭表单也不解除当前实例阻断。

**范围限制：**这是知识库旧灵感入口的客户端使用前检查。普通创作 prompt 没有 R07 的服务端持久 source binding，不能保证 GET 与跨进程派发之间原子撤回；文字进入工程后，也不能据此声称原卡撤回会自动清除工程副本、取消或清理已派任务。R07 原固定引用、实际读取和清理链不变。本轮不改后端，不新增模型/费用权限，不调用商业供应商，不重放未知任务，不采用候选。

原知识内容编辑仍沿源 ID + expectedRevision CAS，没有新建持久 command journal；其未知编辑阻断限当前组件实例，不能据此承诺刷新后仍有同一编辑命令绑定。模型许可命令则复用已有原 ID journal，刷新后未决状态继续阻止本入口发送。这两种恢复不能混写。

## 验证及失败保留

| 检查 | 实际结果 |
| --- | --- |
| 原码反例 | 用 Git 固定 `6dbd3854` 的原 KnowledgeLibrary 组件构建原码反例包，不回退工作区。撤许可、来源改版、等待时改故事，后补 scope ABA、撤许可回执未知，以及编辑 ACK/未知晚响应，合计 7 例均真实失败：预期 `onCreate` 数量 0，实际 1。原组件 blob `304372d2abc48673b732a1aae87843b7973f0a85`。 |
| 首轮新组件定位错误 | 13 例中 5 PASS / 8 FAIL。四例文本「信息差」重复命中，另四例 `getByLabel` 在 textarea 值回写后不能 exact 定位；快照确认正文与输入仍在。改为详情内文本和精确 textbox role，保原值/0 调用断言。原控制台完整日志保留。 |
| 新组件中间轮 | 14 PASS，8.5 秒，增加独立许可修订变化负例；原条目修订异常未变也不能认领新许可。 |
| 15/17 例阶段 | 原 15 例 8.9 秒通过；加入 scope ABA 与原许可未知后 17 例 11.0 秒通过。进一步扩展未知许可刷新/reselect 的断言时，曾因状态容器含「重新读取」按钮而不能 exact getByText 定位，16/17；实际已显示拒发提示，改为该状态区域完整文本与可见检查，保留 0 创建/同 ID 断言。该定位失败另留日志。 |
| 当前检查点真实组件 | **19 PASS，0 FAIL / SKIP / RETRY，13.0 秒**。同包覆盖 missing/candidate/revoked/expired 可读保选但不发送、有效原版正例、latest GET 撤回/改版/许可修订/等待期间到期、等待时改故事/移除/换账号、纯故事/常青正例、同实例换 namespace 与 A→B→A 不认领/不合旧正文，以及许可未知保原 ID/刷新再创建仍拒和内容编辑 ACK/未知两个晚响应反例。全部零 pageerror。 |
| 知识/创作邻近单元 | 5 文件 **57 PASS**：knowledge、knowledge-render、drama-creative、knowledge-import-intent、drama-project-knowledge。 |
| 帮助导航单元 | 3 文件 **65 PASS**：help-actions、help-context、help-navigation。 |
| 检查点合并专项 | 上述 8 文件 **122 PASS**，0 FAIL / SKIP，619ms；未通过扩大断言或删旧用例取得通过。 |
| 帮助导出检查 | `node scripts/export-help-apifox.mjs --check`：14 篇正文、目录、关联及地址配置通过；`node --test scripts/export-help-apifox.test.mjs`：4 PASS。未上传或发布 Apifox。 |
| 类型与生产构建分层 | 当前 `5e4a3759…` 检查点单独完整 `tsc --project web/tsconfig.json --noEmit --tsBuildInfoFile .local/knowledge-permission/types-checkpoint.tsbuildinfo` **通过，exit 0**。此前 `83538794…` 阶段实际 workspace build 含完整 tsc 与 Vite **2825 模块**通过；该 App 包未含后补编辑保存开始通知，不借给当前检查点或新主线。保留原大 chunk、novel 混合导入警告。主代理待正常合新主线后补 canonical build。 |

19 例使用真实 KnowledgeLibrary 组件和浏览器、隔离 HTTP 夹具，观察的是交给创建流程的 `onCreate` 边界。16 例零 API 写；另外三例各仅一次预期许可 POST 或内容 PATCH，由 fixture 处理。许可未知例保持同 commandId，0 自动原回执 GET、0 重 POST；所有用例均 0 真实后端/供应商写。没有冒称真实 PG 或模型业务已验。Windows 使用 Edge，Linux 默认使用已安装的 bundled Chromium；本轮未在 Linux 执行，CI 结果另记。

可重复命令（仓库根）：

```text
node e2e/knowledge-creative.build.mjs
node node_modules/@playwright/test/cli.js test -c e2e/knowledge-creative.config.ts
npm run build -w orafo-web -- --outDir C:/Users/qianye/.codex/worktrees/code-document-alignment-20261026/orafo/.local/knowledge-permission/app-dist
```

单元/类型及阶段生产构建命令显式关闭 live/contract opt-in；阶段 build 还设置 `ORAFO_TRACE_HTTP_REAL=0`。UI 配置不加载环境文件、关闭 auto-login，API fallback 为 `http://127.0.0.1:1`。UI 独占 `127.0.0.1:5367`、`reuseExistingServer=false`，没有接管共享进程。

## 输入与产物封印

现行 package-lock canonical Git blob 是 `f2636d5ce81a2c1f855ecdc3bf248440454079cf`，与只读依赖来源 `engineering-audit-20261026/orafo` 精确一致；本树工作字节仅 CRLF（SHA256 `ec4b0b107b97e7da92628bc3f64c209b30f2a6b0ba6a18e54cb5489f0779ae41`），依赖源锁为 LF（`5c3eed0b43b9c07786c011fd58409be81512c8d8ee328868523879440f85fa1a`），未改锁或源目录。

本树 root/web 的 node_modules 是本树自有目录，逐包 junction 只读复用上述同名依赖包，workspace 链指回本树，`.bin` 是本树复制件。Node 22.22.2、Vite 8.3.5、Vitest 5.0.4、TypeScript 5.9.3、React 19.2.6、web Zod 4.6.7。缓存、类型增量、dist、浏览器证据全部在本树 `.local/knowledge-permission/`，或本树构建器自有临时目录，没有修改共享依赖目标。

| 最终生产源码 | 工作字节 SHA256 | canonical Git blob |
| --- | --- | --- |
| web/components/knowledge-library.tsx | `5e4a375961d738fcb66090bd46fd7026a8977fe3df58cf66ce6654a9cc354ec9` | `2259374fb8f3444040dda56770159062d629c66b` |
| web/lib/orafo/knowledge.ts | `3923d113e16729a8baeaaae37146e07f873aff356d5ac82399d2d111e4656bdf` | `03d3987708890821c825dd3760ee58762d23dbf2` |
| web/lib/orafo/knowledge.test.ts | `21172aa637d617e19d9f34198f37eed8c25fc6c497e8e16359b938aaa8a786f9` | `65e17f218016f57dac1194cb48257d6a80ce9330` |

此前 `83538794…` 阶段普通 App `app-dist/index.html` SHA256：`c626e1c3d676179ff27a0559083ba2abb6dc9af8f80089d7b563607be4694259`；排序文件/摘要清单 JSON SHA256：`b60451a2e799c54c859af76bfe098845a3880675e95d55e63a33292bcf4c6c7e`。当前 19 UI 组件包 `dist/index.html`：`92ba9d1ab8330bca86cd6b5c53d250f512cb1d63b7f28d58ef278048751159f9`；清单摘要 `b2f7bad79ae09bdef2de651134d98ba0c6f196d9b3e9407b3e4607a6d80f03dd`。前一阶段 App、当前组件 fixture 与之后新主线整包验收分别记录。

本机证据固定在 `.local/knowledge-permission/`：`checkpoint-seal.json` 为当前输入及分层产物文件表；`red-checkpoint.log` 和 `red-checkpoint/results.json` 为七真实业务反例；原三例还保 `red-precise.log`。`browser.log` 为首轮定位失败日志，`first-green-14.json` 为中间轮，`browser-final-r3.log` 保扩展刷新用例的定位失败；当前 `browser-final-19.log` 与 `browser-final-19/results.json` 是 19 例，`unit-checkpoint.log`、`type-checkpoint.log`、`help-export.log`、`app-build-final-r3.log` 保对应阶段结果。运行证据与产物不提交；本文保留可跨电脑读取的源码、边界、命令和摘要回执。
