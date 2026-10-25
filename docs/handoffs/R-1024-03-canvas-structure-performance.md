# R-1024-03：200 节点 / 500 连线结构压力探索

2026-10-25，接总交接第 24 项。独立树 `C:/Users/qianye/.codex/worktrees/unfinished-canvas-stress/orafo`、分支 `codex/canvas-structure-stress-20261025`，基线 `6b0fbe47b320d60029e1fa27df7d7da4da7251b7`。不修改根集成树、原共享/R12 合并现场或运行数据。

**口径更正：下述第一轮固定坐标的交互数字已降级为探索，不能作为普通选择改善结论。** 第二轮诊断发现选中卡展开快捷控件后，固定坐标可能点到卡内「超长」按钮；计数与实际实体身份仍成立，但选中变化不足以证明纯选择。旧回执保留。随后以真实标题路径、固定同两实体 ID 严格重测；第一批源可验点 `9a87a527c28f1aee93c31c0b584d78a964641c40`，采样更正 `cc67e057d27d8dbdab067110df5cd3b9b8a7caa0`。本轮另完成助手重复滚动窄修，现行结果见末节：桌面与 390 宽改善，320 尾延迟仍不稳定，不宣称三宽全面达标。

## 场景与可复跑入口

`e2e/canvas-structure-stress.fixture.ts` 复用普通合法的 `text + orafo:story`、纯正文和空 scripts 列表映射 1 个实际 script，另有 40 个 character、159 个 shot；142 镜各 3 角色、17 镜各 2 角色，460 条明确 `character_in_shot`，加普通画布原有的 40 条 script→character，共 500 条实际 SVG path。逐项核 200 实体 ID 集合等于 200 DOM 节点 ID，无 fallback；500 端点对的唯一 d 路径多重集合与实际 SVG 一致。无媒体、Take、采用或替代图，结构引用不当实际模型消费。普通 App 使用现有 GET-only helper、真实 Workbench 和生产构建；每次输入前后断言 200 个 `.graph-node[data-node]` 和 500 个 `svg.graph-edges > path`，不删除节点、关系、状态或通过虚拟图压指标。

```powershell
npm.cmd run typecheck
npm.cmd exec -w orafo-web -- vite build --outDir ../.local/canvas-stress-dist
$env:ORAFO_CANVAS_STRESS_DIST="$PWD/.local/canvas-stress-dist"
$env:ORAFO_CANVAS_STRESS_SOURCE=(git rev-parse HEAD)
$env:ORAFO_CANVAS_STRESS_EVIDENCE="$PWD/.local/canvas-stress-run"
npm.cmd exec -- playwright test --config e2e/canvas-structure-stress.config.ts
```

配置只在自有 loopback 5295 启动静态 preview，无 API/worker 或可用后端 target。每次使用新隔离 browser context；不操作用户 Chrome。运行前先核自有端口，不能停别人的进程。原 helper 新增可选 Snapshot 注入，默认行为、`startPath`、`savedDraft` 与严格未处理请求断言保留。

## 采样口径与边界

Edge headless `156.0.4314.42`，Node `v22.22.2`，Windows `10.0.26300`，i9-14900K / 32 logical CPU / 34,054,959,104 bytes RAM；1280/390/320×840。未隔离其他工作负载、未锁 CPU/GPU 或做物理手机验收。三宽实际有画布，均 200 个有布局节点、500 path；与视口相交节点分别 88/55/55，未声称 200 张可读卡同时容纳在屏幕内。

每宽先 8 对预热，再 48 次可信 wheel 平移和 48 次可信 pointer 选择，全部保留原样本，nearest-rank p95，不剔除慢样本。严格版固定同两个实体 ID 交替选择；每次移动鼠标后重核标题实际命中与非控件，保存真正 pointerdown 的 isTrusted、composedPath 前八层、heading/interactive 和实际单选 ID。任何错命中/遮挡都使整轮失败并落 `failed-round`，不隐藏控件或另挑快样本。浏览器 capture 记录输入起点，MutationObserver 观察真实 transform/选中 class 提交；另记 DOM 更新之后第二次 RAF 的机会，以及输入跨越的首次 RAF 间隔。输入→DOM、第二 RAF 上界和 RAF 间隔是不同指标，不能混成 FPS 或 GPU present 时间。查询计数与截图在各次响应采样之外执行。

## 严格标题选择的第一窄修对照

相同冻结 6b0/9a87 生产包、同一合法 fixture 与完整布局，严格版 before/after 各 3/3、0 重试，56 次（含预热）实际选择路径均为 STRONG→`.node-name`→原卡，未命中按钮/输入/快捷控件，实际单选 ID 等于期望 ID。跨版本完整选择序列逐项相等：1280 为镜头 ID 尾号 038/039，390 为 050/051，320 为 051/052；没有为达标重排卡片、减少关系或改业务状态。当前相同口径输入→DOM p95（毫秒）：

| 宽度 | wheel before | wheel after | 普通选择 before | 普通选择 after |
| --- | ---: | ---: | ---: | ---: |
| 1280 | 49.3 | 39.5 | 126.8 | 124.0 |
| 390 | 42.7 | 34.0 | 91.5 | 77.7 |
| 320 | 51.2 | 36.8 | 102.2 | 78.5 |

桌面平移约改善 20%，普通选择只约 2%，**桌面选择仍超过历史 100ms 目标，不能写成全面流畅或已达标**。输入→第二 RAF 上界 before/after：1280 wheel 67.3→57.9、选择 239.9→223.4；390 为 53.2→41.3 / 179.5→159.9；320 为 65.3→43.0 / 220.3→162.2。这是未隔离其他工作负载的单次结构探索，不据此承诺实体媒体/受控资源成绩。

本机正式证据 `.local/canvas-stress-strict-before/`、`.local/canvas-stress-strict-after/` 保存原样本、截图和零写入账；`.local/canvas-stress-strict-comparison.json` 保存两个冻结构建完整 SHA 清单、原 JSON SHA 和逐项选择序列校验。200 实体 ID/200 DOM、500 实际唯一路径及首尾端点、三宽布局、未发输入和原 Snapshot 全部保持，0 写请求/未处理 API/pageerror/外站导航。receipt 分别标明生产源码声明与采样脚本当前 HEAD，避免把冻结 6b0 包记成当前采样工作树源码。

原始失败采样保留：首轮 wheel 取 stage 几何中心，实际落在浮动对话层，因没有画布响应而严格超时；随后改用 `elementFromPoint` 核实归属真实节点的点。早期 `story` 类型产生 fallback，200 DOM 数虽成立却不等于 200 实体，旧探索与 legacy script 中间版全部保留且不作最终对照。随后明确使用上述普通 text/tag 路径，新增完整 ID 集合、无虚拟 script 及全部 SVG d 对照；该轮合法快照固定点探索 before 位于 `.local/canvas-stress-legal-before/`（冻结原 6b0 生产包）、after 位于 `.local/canvas-stress-legal-after/`，均 3/3。它们的选择语义现已按开头降级，只有结构身份/零写入证据保留；现行严格版为上一节的 `strict-before/strict-after`。各轮原始文件与构建 SHA 清单均保留，不用新结果覆盖旧文件。

## 第一轮已验证窄修

另用相同原 App 的带 sourcemap 生产构建做独立 CPU 诊断；该早期结构探索仍含 fallback，仅用于定位调用热点，不是最终合法 fixture 的性能样本，也不拿 profiler 开销当正常 p95。定位到 CanvasComposer inline ref 每 render 反复 `height=0→scrollHeight` 强制布局（profile self 约 3662ms）、通知关闭时仍重复查询 `Notification.permission`（约 1962ms）、每卡 `canvasNodeIds` 重做 normalize（约 1177ms）及端点/卡片重复扫描。`ORAFO_CANVAS_STRESS_PROFILE=1` 可另存 CPU profile，配 `--sourcemap` 构建与 `e2e/canvas-cpu-summary.mjs` 归因；诊断与正常采样必须分目录。

1. 稳定 textarea callback ref；首挂、实际值/模式/标题变化和真实宽度变化仍 autosize，保原选区与滚动。ResizeObserver 只因宽度变化重测，卸载断开。
2. 通知 watcher 关闭时不查询 permission；用 `null` 表示无需观察，绝不当 denied 或授权。开启/设置/后续权限变化仍真实重读，通知交付守卫保持。
3. 只 memo 随实际 draft/positions 更新的只读图与卡索引，保边顺序、重复、可见端点、原角色顺序和不可删除的 script；不 memo 业务回调闭包或实时 Production/费用/运行状态。

第一轮固定点混合交互探索的输入→DOM p95（毫秒；已降级，不能称纯选择延迟或正式改善结论）：

| 宽度 | wheel before | wheel after | 选择 before | 选择 after |
| --- | ---: | ---: | ---: | ---: |
| 1280 | 52.8 | 40.5 | 189.1 | 175.3 |
| 390 | 53.9 | 43.3 | 111.2 | 93.9 |
| 320 | 47.1 | 40.2 | 94.0 | 87.2 |

以上旧值只记录固定点混合交互，不再宣传 23%/7% 为普通选择改善。旧输入→第二 RAF 上界 before/after：1280 wheel 89.1→62.2、选择 302.1→285.2；390 为 66.0→50.6 / 232.4→212.0；320 为 56.2→46.7 / 181.7→196.4。320 选择的第二 RAF 上界未改善，原结果保留。其余原样本/平台/索引 hash 均在私有 JSON，不拼不同口径。

相关纯专项 64 项通过后补完整实体身份专项，最终完整 Vitest 239 文件 / 3799 项通过，原 2 文件 / 3 项跳过保持；整仓类型和生产构建通过。真实 textarea 组件反例单次通过：20 次无关重绘 0 次高度写入，首挂/值/宽度/agent-prompt 变化仍测量，17..29 选区与 scrollTop100 保持。组件尺寸夹具不是普通 App 性能样本。普通 App 原关系四组通过，另索引交互专项以合法 fixture 的真实查找、原生键盘菜单与 Shift 选择单次通过：script 不可删、两项可删多选、原 3 角色缩略引用、200/500 与未发输入保持，0 API 写入。没有 force-click、移动节点或删除遮挡来通过；早期直接点击视口外/遮挡卡的失败仅属测试寻址，原回执保留。

## 第二轮严格 CPU 诊断与剩余边界

第一批提交后，先保存了 `.local/canvas-stress-phase2-profile/` 的固定点诊断；发现控件错命中后，同样只留探索用途。纠正测量后的 `.local/canvas-stress-strict-profile/` 独立 1280 诊断 1/1 通过，使用完全相同的严格标题序列和 9a87 带 sourcemap 生产包。对应 `cpu-summary.json` 记录助手 `workspace-assistant.tsx:224` 滚动 effect self 约 2679ms、`NodePrompt:243` 定位 inclusive 1562ms、`useDraftPosition` capture 约 1130ms、点阵 tick inclusive 2383ms；原 Workbench/CanvasNode 分别约 794ms/数百毫秒，原 graph/inline textarea/停用通知权限热点明显减少。

这些是整轮诊断采样（也含检查自身，例如 elementFromPoint 约 1000ms，以及提交后活动），**不能据此推断普通输入→DOM p95 的时间占比或把 profiler 数字当正常延迟**。助手 effect 依赖每次重建的 messages/documents，定位为下一窄点；原 124.0ms 第一批桌面结果保留，不能把第二批结果回填成第一批成绩。

## 第二窄修：助手滚动同步与现行回执

先以真实 WorkspaceAssistant 和原 useDraftPosition 建红例：消息与 scope 不变，20 次无关重绘产生 40 次 log.scrollHeight 读取、20 次 log.scrollTop 写入；该组件场景位置落库本来为 0，不把同步 getter 成本伪称为存储写入。红例保存在 `.local/assistant-scroll-before.log`。

产品源只改 Workbench 和 WorkspaceAssistant：

- 旧记录列表依实际 draft、完整消息投影依不可变 serverDetail/旧记录稳定；不按 length/最后 ID 猜相等，服务器原 turn/文字/status 仍完整投影。
- 文档滚动依实际 ID/标题及显式原剧本正文版本，另保 project/branch/target/script/thread 范围。文档按钮每次仍用当前 onOpen，不缓存业务闭包、Production/费用/Run 权限或派发状态。
- 未改定位、点阵、全局编辑位置捕获或消息/候选/采用规则。

`e2e/assistant-scroll.*` 专用真实组件 3/3：20 次无关重绘 0 高度读/0 滚动写/0 位置落库，文档按钮仍调用当前第 20 版闭包；新消息、同 ID 文字与状态、文档正文/标题、四类 scope 及 busy 变化仍同步；真正可见的旧页按钮 prepend 保原文锚点，17..29 选区/scrollTop60/未发送文字与卸载重开保持。组件入口为 `npm.cmd exec -- playwright test --config e2e/assistant-scroll.config.ts`，只启自有 5295，能力 GET 为静态只读夹具，不启动 API 或 worker。

普通生产 App 另做 12 次真实 wheel：0 助手高度读/滚动写/编辑位置落库，200/500 与原未发输入保持；原关系四组及 script 保护/多选/缩略引用一起 6/6。5 文件 79 专项、完整 239 文件/3799 项（原 2 文件/3 项跳过）、最终整仓类型和生产构建通过。首次类型检查漏给原 UI 测试的 targetId，已补真实节点 ID；这是测试调用契约更新，没有降低类型约束。

再冻结新包与原 6b0 包，以完全相同的严格脚本重做三宽 48+48，before/after 各 3/3、零重试，所有标题路径/实体 ID/500 路径/原输入/零写错误均保持。输入→DOM p95（毫秒）：

| 宽度 | wheel 6b0 | wheel 新包 | 普通选择 6b0 | 普通选择新包 |
| --- | ---: | ---: | ---: | ---: |
| 1280 | 47.4 | 39.0 | 120.9 | 80.2 |
| 390 | 48.0 | 34.2 | 118.5 | 77.9 |
| 320 | 44.0 | 93.8 | 91.2 | 202.4 |

对应第二 RAF 上界：1280 wheel 70.3→56.7 / 选择 222.1→174.7；390 为 65.6→42.1 / 223.2→157.6；320 为 55.3→114.7 / 177.1→420.2。桌面与 390 有实际改善，但桌面后续帧机会仍有余量，**320 本轮明显回退，不能称三宽都低于 100ms**。

320 新包中位选择 75.2ms，出现连续四次约 153/238/225/202ms 和后续 175ms 的突发慢尾；同段 wheel 也慢。未改源/布局/采样或剔样本，再按新包→6b0 的反向顺序单独复验，各 1/1：新包 wheel 37.3 / 选择 96.1，6b0 为 46.1 / 94.3；新包第二 RAF 为 43.0 / 180.0，6b0 为 54.9 / 193.0。该复验未稳定证明 320 的选择 p95 优于旧版，初轮 202.4ms 和复验 96.1ms 同时保留；未复现不等于排除回归，也没有证据把初轮慢尾确切归因于外部负载。

为避免混用首包和新包的基线，以下每格均为该轮实际 `wheel / 普通选择` 输入→DOM p95（毫秒）：

| 宽度 | 首包轮 6b0 | 首包轮 9a87 | 本轮 6b0 | 本轮新包 |
| --- | ---: | ---: | ---: | ---: |
| 1280 | 49.3 / 126.8 | 39.5 / 124.0 | 47.4 / 120.9 | 39.0 / 80.2 |
| 390 | 42.7 / 91.5 | 34.0 / 77.7 | 48.0 / 118.5 | 34.2 / 77.9 |
| 320 | 51.2 / 102.2 | 36.8 / 78.5 | 44.0 / 91.2 | 93.8 / 202.4 |

两轮使用**字节完全相同的冻结 6b0 包、相同 cc67 严格脚本、相同每宽两节点序列和布局**；但采样时段不同、未隔离竞争负载，基线数值本身也波动。因此不把首包与新包直接拼成同一时段 A/B，不给第二批单独声称稳定的百分比。桌面新包 80.2ms 有可复验的对应本轮 6b0 对照；390 新包与首包数值接近；320 不稳定尾延迟仍未优化到可稳定声称胜出。反向复验也不是用来替换上表慢尾。

正式本机原件 `.local/canvas-stress-scroll-final-before/`、`scroll-final-after/`；`.local/canvas-stress-scroll-final-comparison.json` 记录原 JSON/完整生产构建 SHA、采样脚本 SHA、实际选择序列与冻结 web LF 摘要。反向复验在 `.local/canvas-stress-scroll-320-reverse-before/`、`reverse-after/`；CPU 旁观 `.local/canvas-stress-scroll-320-cpu.jsonl` 仅记录只读进程时间差，不能追认上一轮慢尾原因。保全部旧结果，不用复验覆盖或混合样本。

本轮不当 C08、实体媒体/长时资源、共享主台、GPU/物理手机、用户视觉或作品质量验收。未派模型、未采用/重新派发 unknown、未动原数据库或主台起停；运行证据、截图、CPU profile 与构建产物仅留本机，不提交。接续必须保留当前源、严格脚本与全部旧回执，再以同口径决定窄改，不能改采样阈值或减少实际渲染达标。

## 合后复核：显式旧话题的节点绑定

根 `4ea13855` 合后只读复核确认：historyMessages 的完整不可变输入和 search 的 `listOnlyRead` 可以共存，默认旧话题不会在列表读取时暂时切成 new 草稿；5 文件 96 窄单元通过。但发现更早已有的显式 legacySelection 仅保存条目字符串，没有检查当前节点。按根授权从 `3d4f9c7c6262f07c4a097550e4871bc20a3f9e31` 建独立 `unfinished-legacy-selection/orafo`，仅 Workbench、窄 UI 回归和本手册增补，不改中央账/生成合同，也不再采性能。

真实普通 App 红例：甲乙丙为合法快照中的正常分离卡片，历史菜单明确打开甲旧话题，再原生点击乙标题，乙真实选中后甲消息仍在（`Expected 0 / Received 1`，`.local/legacy-selection-red-r2.log`）。原首轮夹具卡片遮挡及后来输入焦点阻止 Ctrl+F 的测试寻址失败分别保留，不当产品红例；没有 force-click。

源修只给显式旧选择绑定 project/branch/target/entry，只有完整匹配当前节点才使用；不匹配时回当前节点原有默认旧话题或服务端详情逻辑。未清掉已删除目标的服务端 detail，保留 detached 只读回执。三组真实 App 绿例全部通过：原生甲→乙显示乙旧消息/话题；再甲→丙读取丙独立 new 未发送草稿且可编辑；同目标全文搜索 pending/空/迟回/清除保原 input DOM/7..19 选区与草稿；已删除节点的原服务端历史仍显示原正文、无编辑器或发送动作。0 API 写入/未处理/pageerror；96 窄单元、整仓类型和生产构建通过。

复跑先构建生产包，再设置 `ORAFO_CANVAS_STRESS_DIST`、证据目录 `ORAFO_CANVAS_STRESS_EVIDENCE` 与已分配的静态端口 `ORAFO_CANVAS_STRESS_PORT`，执行 `npm.cmd exec -- playwright test --config e2e/legacy-selection.config.ts`。本轮后续独占 5197，未碰根 5295/5296；首轮原自有 5295 随测试结束自动退出，根新 PID 未停止。全部证据/构建留 `.local/`，没有 API/worker、付费或主台启停。

### 2026-10-25 两组固定ABBA，冻结d278aa14

按采样前固定计划 A1/B1/B2/A2、A3/B3/B4/A4，每suite固定1280/390/320、height840、8轮warmup pairs及48轮计量pairs（48wheel+48selection）。A直接用旧6b0现存production201文件包，未从新源重建；B为d278aa14根标准production201文件包，根test包另201文件逐字节一致但未选作B。两包用同一根严格cc67脚本与当前只读HTTP夹具，Edge156.0.4314.42，自有5197单worker、不profile。脚本Gitblob及canonical LF与cc67相同，root工作副本CRLF的raw hash单列，不谎称raw相同。

UTC13:53:05.730至14:06:47.490，约13分42秒。其间其他本任务代理和root暂停重构建/测试/其他浏览器，只轻文档与只读审计；不声称控制所有操作系统负载，也不将旧慢尾归因外部负载。8runner实际exit0/signalnull，24viewport PASS、0skip/retry/flaky，未补样/替换坏轮次。每轮200实体/500完整真实SVG路径、原未发输入均保；总2688可信输入、2304计量（1152wheel+1152selection）、1344/1344选择经可信STRONG标题路径且命中原固定两ID。写/未处理/pageerror/外站/bad-hit/failed-round均0。

A: 6b0fbe47b320d60029e1fa27df7d7da4da7251b7

B: d278aa146f37a85e738005facb4fea29d309a84c

输入到DOM完成p95（ms），逐轮计算，不池化：

| Round | 1280 wheel / selection | 390 wheel / selection | 320 wheel / selection |
| --- | ---: | ---: | ---: |
| A1 | 47.3 / 117.0 | 45.8 / 91.7 | 44.2 / 90.0 |
| B1 | 37.5 / 79.2 | 33.7 / 76.8 | 34.3 / 76.5 |
| B2 | 38.5 / 79.2 | 33.6 / 77.8 | 34.6 / 79.0 |
| A2 | 46.3 / 115.5 | 43.4 / 89.3 | 42.8 / 89.6 |
| A3 | 45.7 / 113.9 | 45.3 / 91.2 | 44.8 / 91.8 |
| B3 | 36.2 / 80.1 | 36.2 / 77.8 | 35.3 / 78.2 |
| B4 | 36.3 / 80.2 | 33.1 / 76.2 | 34.5 / 76.8 |
| A4 | 45.4 / 114.9 | 45.4 / 92.7 | 45.2 / 95.0 |

输入到第二次RAF机会的p95上界（ms），与DOM分列，不当GPU实际呈现：

| Round | 1280 wheel / selection | 390 wheel / selection | 320 wheel / selection |
| --- | ---: | ---: | ---: |
| A1 | 66.0 / 212.5 | 65.4 / 179.3 | 55.6 / 176.4 |
| B1 | 54.0 / 167.8 | 41.0 / 159.2 | 40.0 / 158.8 |
| B2 | 55.8 / 171.0 | 40.5 / 161.6 | 40.8 / 157.9 |
| A2 | 63.5 / 214.0 | 53.6 / 176.8 | 53.8 / 177.6 |
| A3 | 63.1 / 212.3 | 65.6 / 179.1 | 53.9 / 176.9 |
| B3 | 54.2 / 169.4 | 43.8 / 156.3 | 42.2 / 154.3 |
| B4 | 55.0 / 171.3 | 40.2 / 157.9 | 40.0 / 154.8 |
| A4 | 63.9 / 217.4 | 65.6 / 182.3 | 65.2 / 195.8 |

All eight suite terminals exit0; 24 viewport cases pass, 0 skip/retry/flaky. 2688 trusted inputs, 2304 measured, 200 entities/500 SVG paths and original unsent input preserved. All write/error ledgers zero. 603 bundle files, 931 raw web source files, five harness files and three control manifests remain unchanged. All 40 original 320 files (12 receipts plus samples/images/failure/CPU/results), including 202.4ms selection p95, remain unchanged. Four B observations per width describe this coordinated window only; no C08/media/physical-mobile/user acceptance or retrospective tail-cause claim.

本窗口B四轮选择p95范围：1280为79.2–80.2ms，390为76.2–77.8ms，320为76.5–79.0ms；这些描述只限固定场景/窗口，不当资格标准、C08、1000对象/3000关系、真实手机、长媒体或用户质量认可。旧320初次202.4ms及反序96.1ms等原件40份逐项SHA0漂移，全部继续保留，不能用新快轮次销案旧观测。

包603文件、根931份raw Web源、5harness及3控制清单前后无增删/字节漂移。5197实际无监听，8runner均终态，无自有预览遗留；无tracked实现变更。全部新原件留本机`C:/Users/qianye/.codex/worktrees/unfinished-canvas-stress/orafo/.local/canvas-stress-quiet-d278aa14`，未入Git。根在记录前逐项重核如下清单SHA：

- `result-summary.json`：`e0b89f96a9f2ddaa741052f0d37df84aae260aa7fdbf6885f9fc8a50109b4a60`
- `report.md`：`b63618c84fd5257af3bbde021400b0a67c40cc908bb6210d1eb337bba8b3d801`
- `freeze-manifest.json`：`8000478138eeb81ac7dcec033a38fa8e3471c14968ba957aef1b941e53375960`
- `root-source-raw-manifest.json`：`0fe1ac225092277928c02abf31662039c4f76635698bb1d6a83e14c04685b793`
- `plan.json`：`87fc2397daccc0fb6b8a0ede9297832ecb37d59b95817bcaa2bd391e333af370`
- `legacy-320-all-files-verification.json`：`8dab521bd6f8a8478c86df64b1b7e8ff4317b9dd66ebeb735a679a4e594589ca`
- `all-artifacts-manifest.json`：`d32fb7c5384f06b7dba4ee261e8f32cf7f705f7ecfde6dd24429461ded2bcfc3`
