# R-1024-03：200 节点 / 500 连线结构压力探索

2026-10-25，接总交接第 24 项。独立树 `C:/Users/qianye/.codex/worktrees/unfinished-canvas-stress/orafo`、分支 `codex/canvas-structure-stress-20261025`，基线 `6b0fbe47b320d60029e1fa27df7d7da4da7251b7`。不修改根集成树、原共享/R12 合并现场或运行数据。

**口径更正：下述第一轮固定坐标的交互数字已降级为探索，不能作为普通选择改善结论。** 第二轮诊断发现选中卡展开快捷控件后，固定坐标可能点到卡内「超长」按钮；计数与实际实体身份仍成立，但选中变化不足以证明纯选择。旧回执保留。现已用逐轮实际标题命中、trusted pointerdown composedPath、固定同两个实体 ID 和实际选中 ID 严格复测，修复前后三宽全部 6/6，结果见下节。源码窄修可验点为 `9a87a527c28f1aee93c31c0b584d78a964641c40`，后续只修采样与手册，没有追加产品优化。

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

## 严格标题选择的现行对照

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

这些是整轮诊断采样（也含检查自身，例如 elementFromPoint 约 1000ms，以及提交后活动），**不能据此推断普通输入→DOM p95 的时间占比或把 profiler 数字当正常延迟**。助手 effect 依赖每次重建的 messages/documents，可能使 pan 也重新读 scrollHeight、写 scrollTop 并触发位置捕获，已定位为后续窄查候选；还必须保留新消息、同 ID 流式更新、文档变化、节点切换和拉旧页锚点。当前仅修正测试和记录，没有追加业务缓存/改变定位或点阵行为；桌面严格选择 124.0ms 的余量仍保留，不冒称已解决。

本轮不当 C08、实体媒体/长时资源、共享主台、GPU/物理手机、用户视觉或作品质量验收。未派模型、未采用/重新派发 unknown、未动原数据库或主台起停；运行证据、截图、CPU profile 与构建产物仅留本机，不提交。接续必须保留当前源、严格脚本与全部旧回执，再以同口径决定窄改，不能改采样阈值或减少实际渲染达标。
