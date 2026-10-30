# 后端模块缺陷梳理审计

| 项 | 值 |
|---|---|
| 审计日期 | 2026-10-29（Asia/Singapore） |
| 仓库 | `C:\Users\qianye\Documents\ChatGPT\orafo` |
| 后端根目录 | `backend/`（Go module `orafo`） |
| Git HEAD | `54de8583fe097c44a0af8ef28346e89764f46fa4` |
| 范围 | `backend/internal/*` 全部包、`cmd/*`、`migrations/`、`queries/`、`sqlc.yaml`、`renderer/`、`skills/`；对照设计/交接与 CI |
| 方法 | 源码/测试/文档/CI/平台桩/半集成；**不改业务代码、不 commit** |
| 严重度 | **P0** 阻断；**P1** 高；**P2** 中；**P3** 低 |
| 说明 | 全库几乎无 TODO/FIXME；旧审计对 Qwen/`text.generate`、Hailuo 等已部分过时，以本 HEAD 为准 |

---

## 1. 总览

后端为大型 Go monorepo：`internal` 下 **30** 个包，外加 `cmd`、约 129 个 migrations、几乎闲置的 sqlc、`renderer`（JS）、`skills`。体量最大：harness（~452/~343）、httpapi（257/261）、data（335/160）、domain（194/87）、media（99/53）。

核心命令投影、资产配额、权限与 OpenAPI 较扎实。主要系统风险：**计费双轨 failover 禁入生产、Decision 默认门、支付 checkout 环境门、sqlc 漂移、CI 选择性跑测、媒体/沙箱 Linux-only、创作团队目录≠生产线、剧作 first-batch 半实现、版本号蔓延**。交接文档仍写「PDF/Word/EPUB 未接」，但 DOCX/EPUB HTTP preview 已落地。

### 1.1 按严重度汇总（摘录）

| 严重度 | 约 | 代表项 |
|---|---|---|
| P0 | 3 | DualTrack HTTP failover 生产禁入；支付 checkout 强依赖密钥；sqlc 与真实 schema/查询脱节 |
| P1 | 8+ | Decision 默认不可用；CI/`test:backend` 漏大包；drama first-batch 大量未实现；创作团队无端到端媒体闭环；media/story 版本丛林；非 Linux 能力桩；Lib/General 图模 endpoints=nil；多 provider fixture-only |
| P2 | 多 | harness 巨石+legacy；uploads/captionfonts 测薄；workflows live 常 skip；S3 半集成；知识记忆默认关 |
| P3 | 多 | 交接文档过时；OpenAPI 无测占比高；init panic；版本不一致 |

### 1.2 模块覆盖清单

`artboard`、`assets`、`assetsearch`、`assetverify`、`buildinfo`、`captionfonts`、`comicrender`、`community`、`contactdelivery`、`council`、`creativeteam`、`data`、`domain`、`drama`、`dramacontext`、`gateway`、`harness`、`httpapi`、`knowledge`、`media`、`netpolicy`、`novelimport`、`objectstore`、`pricelist`、`productdev`、`sandbox`、`transcription`、`uploads`、`webread`、`workflows`；以及 `cmd/*`、`migrations/`、`queries/`+`sqlc.yaml`、`renderer/`、`skills/`。

---

## 2. 横切缺陷

### D-X1｜CI 与 npm `test:backend` 远小于代码面 — P1

- **现象**：`code-quality.yml` 选择性批测；`package.json` `test:backend` 仅 `./internal/domain/...`。`go-test.mjs` 只注入 PG 后透传参数。workflows/media/sandbox/uploads/captionfonts/artboard/objectstore/productdev/novelimport/transcription/dramacontext/assetsearch/assetverify/pricelist/comicrender 等未见强制全量纳入 CI。
- **证据**：`package.json`；`.github/workflows/code-quality.yml`；`scripts/go-test.mjs`。
- **影响**：回归漏测。
- **建议**：必测包清单 + nightly 全量；live 测用 build tag。

### D-X2｜sqlc 形同虚设 — P0

- **现象**：`sqlc.yaml` schema 仅 `migrations/001_core.sql`；`queries/` 仅 `project.sql`；业务几乎全手写 SQL（data 包约 185+ 文件含 SQL）。
- **证据**：`backend/sqlc.yaml`；`backend/queries/project.sql`；`internal/data`。
- **影响**：schema 漂移无门禁；误导「sqlc 是真理源」。
- **建议**：扩大覆盖或明确废弃并删误导配置。

### D-X3｜Linux-only 能力，Windows 假象 — P1

- **现象**：sandbox/media/artboard/comicrender 等 `*_other.go`（`!linux`）返回 unavailable。
- **证据**：`sandbox/runsc_other.go`、`importer_other.go`、`journal_other.go` 等。
- **影响**：Windows 本地无法验证渲染/沙箱。
- **建议**：能力矩阵标明 OS；CI Linux 跑这些包。

### D-X4｜交接文档撒谎/过时 — P2

- **现象**：`2026-10-24-unfinished-tasks.md` 仍写 PDF/Word/EPUB 未接；DOCX/EPUB 已接线。
- **证据**：该文档 L147 一带；`novelimport/epub.go`；`httpapi/novel_source_preview.go`、`novel_epub_preview_*`。
- **影响**：排期失真。
- **建议**：勘误「已关闭」项。

### D-X5｜版本号丛林 — P2

- **现象**：story-method ~v0.2.0–v0.2.5；media plan v3–v6。
- **证据**：`harness` method_*、`backend/skills/`；`internal/media` plan 相关。
- **影响**：兼容矩阵爆炸。
- **建议**：单一当前契约版本表 + 弃用窗口。

---


## 3. gateway（模型网关 / 计费通道 / Decision）

**职责简述**：对外模型调用、通道密钥、目录（catalog）、计费通道选择（DualTrack）、Decision 能力、部分 provider 适配。是商业化与供应商边界的核心。

### 缺陷清单

#### G-01｜DualTrack：admit 前选轨存在，但 HTTP failover 生产禁入 — P0

- **现象**：`billing_selection` 可在 admit 前选定一条完整通道；`runBillingFailover` / `resolve*` 等 failover 辅助函数存在，但生产边界 AST 测试禁止生产路径调用。运行时无跨轨 HTTP failover。
- **证据**：`internal/gateway/billing_selection.go`；`billing_channel.go`；`billing_production_boundary_test.go`（禁 `runBillingFailover` 等）。
- **影响**：单轨故障即业务失败；文档若宣称「双轨高可用」则撒谎。
- **建议**：产品明确「选轨非 failover」；若要 HA，单独设计受控 failover 并更新边界测试。

#### G-02｜Decision 默认不可用（需显式 enable + 通道 + 报价） — P1

- **现象**：Runtime Decision 路径存在，但默认关闭，需显式开启并完成通道/报价；否则能力不可用。
- **证据**：`internal/gateway/decision.go` 及相关 capability/quote 门控。
- **影响**：产品「智能决策」对外易表现为未接线。
- **建议**：能力矩阵与 API 错误码写清前置条件；启动检查列出缺失配置。

#### G-03｜Lib/General 图像目录占位（endpoints=nil） — P1

- **现象**：部分通用/库内图像模型条目 `endpoints: nil`，等待资料占位，不可真实调用。
- **证据**：`internal/gateway/model_catalog.go`（及关联 catalog 构造）。
- **影响**：目录「看起来有模型」但调用必失败。
- **建议**：占位条目不进入对外 Available 列表，或标 `available=false` 并测锁定。

#### G-04｜Wan / Seedance / Vidu 等真实输出多为 fixture-only — P1

- **现象**：`docs/studio/provider-integrations.md` 与实现表明多条视频/图链路仍以 fixture 或非生产真实输出为主；价目表部分条目空价拒绝。
- **证据**：`docs/studio/provider-integrations.md`；`internal/pricelist` 空价拒绝逻辑；gateway 对应 provider 适配。
- **影响**：演示可过、生产不可卖。
- **建议**：按 provider 列「真实调用验收」清单；空价模型不得出现在可购目录。

#### G-05｜通道密钥热加载依赖环境，配置漂移难观测 — P2

- **现象**：`ReloadChannelKeysFromEnv` 等从环境装载；错误配置表现依赖运行时。
- **证据**：`internal/gateway/channel_keys.go`。
- **影响**：运维误配难以及早发现。
- **建议**：启动时打印通道摘要（无密钥明文）+ 健康检查。

**小结**：网关边界测试较严格（好事），但「双轨」名实不符、Decision/占位目录/fixture provider 构成高风险半集成。

---

## 4. drama（剧作运行时 / 角色目录）

**职责简述**：经典剧作角色/任务/操作契约（JSON contracts）、first-batch 实现、专业文本目录（36 角色）、与 harness/httpapi 协作的剧作流水线。

### 缺陷清单

#### DR-01｜Contracts 任务/操作远大于 first-batch 实现 — P1

- **现象**：`contracts/tasks.json` ≈37、`operations.json` ≈54、`roles.json` ≈14；经典可用任务白名单实质约 6 个（episode.draft/revise、script.audit/recheck、shot.plan/revise）。其余走 `first_batch_not_implemented` 一类拒绝。
- **证据**：`internal/drama/contracts/*.json`；`internal/drama/catalog.go` 及 first-batch 门控。
- **影响**：目录「看起来完整」，多数任务不可跑。
- **建议**：对外 API 只暴露 Available=true；契约与实现差异进 CI 断言。

#### DR-02｜专业文本 36 角色 Available，但是文本-only；媒体独立合同 — P2

- **现象**：`professional_catalog` 36 文本角色 Available=true；媒体操作走独立 input/approval 合同，不与文本 36 混为一谈。
- **证据**：`internal/drama/professional_catalog.go`；httpapi `drama_knowledge_openapi.go` 描述。
- **影响**：产品易误解「专业剧作=全媒体」。
- **建议**：产品文案与 OpenAPI description 保持「文本专业任务 / 媒体独立」二分。

#### DR-03｜知识策略门控重、易与「已注册」混淆 — P2

- **现象**：36 专业文本任务额外要求开发者授权、未过期 curated cards、model_input 权限等；无全局知识开关/批量导入网页。
- **证据**：`drama_knowledge_openapi.go` description；drama knowledge 相关 handler。
- **影响**：「角色在目录」≠「知识可用」。
- **建议**：错误码细分 missing_auth / expired_card / no_permission。

**小结**：契约完备度领先于实现；first-batch 边界清晰但是半成品目录风险高。

---

## 5. creativeteam（创作团队）

**职责简述**：36 人设 persona、8 类 recipe 模板、会话/预览/媒体声明、insights/knowledge 策略；偏「编排与人设」而非完整媒体生产线。

### 缺陷清单

#### CT-01｜目录齐全 ≠ 端到端媒体生产线 — P1

- **现象**：catalog 宣称含媒体 work types / recipe，但核心仍是文本编排与预览；真实媒体生成仍落在 media/gateway/harness。文档与 unfinished 任务亦强调创作团队未闭环商业媒体。
- **证据**：`internal/creativeteam/catalog.go`、`media.go`、`preview.go`；`docs/handoffs/2026-10-24-unfinished-tasks.md` 相关节。
- **影响**：对外「创作团队可出片」期望落空。
- **建议**：能力矩阵拆「人设/菜谱/会话」与「可计费媒体产出」。

#### CT-02｜knowledge / memory 默认关闭 — P2

- **现象**：知识与记忆策略默认不启用；需显式策略。
- **证据**：`knowledge_policy_test.go`；conversation/knowledge 相关逻辑。
- **影响**：「团队有记忆」产品叙事与默认行为不符。
- **建议**：默认行为写入 OpenAPI 与 UI 文案。

#### CT-03｜preview / insights / validate 测试覆盖不均 — P2

- **现象**：有 `catalog_test`、`conversation_test`、`media_test`、`knowledge_policy_test`；`preview.go`、`insights.go`、`validate.go` 缺同名测或覆盖薄。
- **证据**：`internal/creativeteam/` 文件列表。
- **影响**：预览/洞察回归靠手工。
- **建议**：为 preview/insights 补契约测。

**小结**：人设与菜谱层完成度高；不要把它当成媒体工厂。

---

## 6. httpapi（HTTP API / OpenAPI）

**职责简述**：几乎全部对外 REST/OpenAPI、鉴权、项目/资产/命令/计费/剧作/创作团队等入口；体量仅次于 harness。

### 缺陷清单

#### H-01｜支付 checkout 强依赖环境变量与 webhook 密钥 — P0

- **现象**：billing checkout 需 `ORAFO_BILLING_CHECKOUT_URL` 等与 webhook secret；未配置则支付链路不可用或拒绝。
- **证据**：`internal/httpapi/billing.go` 及 billing 相关测试/门控。
- **影响**：未配齐环境即「无支付」。
- **建议**：启动 fail-fast 或 readiness 暴露 billing_ready=false；文档列最小密钥集。

#### H-02｜源文件约 257，约 112 无同名 `*_test.go`（多为 OpenAPI 描述文件） — P2

- **现象**：大量 `*_openapi.go` 无对测；业务 handler 测相对多但仍有缺口。
- **证据**：httpapi 目录统计（src≈257，无同名测≈112）。
- **影响**：OpenAPI 与实现漂移靠人工。
- **建议**：对关键 paths 做 schema round-trip / golden 测。

#### H-03｜OpenAPI/嵌入资源 init 失败即 panic — P2

- **现象**：部分包在 init 加载嵌入 OpenAPI/字体等，坏嵌入直接 panic 进程。
- **证据**：httpapi openapi 组装；`captionfonts` init 模式同类。
- **影响**：坏构建直接起不来（有时是好事），但本地难诊断。
- **建议**：保留 fail-fast，错误信息带资源名。

#### H-04｜小说预览已接 DOCX/EPUB，PDF 仍明确拒绝 — P2

- **现象**：`ValidName` 拒 `.pdf`；PDF 仍未实现。交接文档未及时改「Word/EPUB 已接」。
- **证据**：`novelimport/docx_test.go`（`ValidName("x.pdf")` false）；`httpapi/novel_source_preview.go`。
- **影响**：产品 FAQ 混乱。
- **建议**：文档改「已支持 DOCX/EPUB；PDF 未支持」。

**小结**：API 面积极大、契约意识强；商业支付与测试门禁是短板。

---


## 7. harness（创作运行时巨石）

**职责简述**：方法安装、节点会话、story-method、取消/生产占位、与 drama/media/gateway 协作的核心运行时。非测源文件约 452，是最大包。

### 缺陷清单

#### HA-01｜巨石包可维护性风险 — P2

- **现象**：单包数百文件，方法/legacy/runtime 交织；认知与评审成本极高。
- **证据**：`internal/harness` 文件规模；`method_install_legacy.go`、`node_conversation_legacy.go`。
- **影响**：改一处易副作用；新人难落地。
- **建议**：按 method 族/runtime/legacy 物理拆包或目录边界 + 依赖图测。

#### HA-02｜legacy 与现行路径并存 — P2

- **现象**：`method_install_legacy`、`node_conversation_legacy` 等仍在树内；迁移完成度不透明。
- **证据**：上述文件名与引用。
- **影响**：双路径行为不一致风险。
- **建议**：legacy 调用图 + 删除截止日期；禁止新引用。

#### HA-03｜`production_cancel_placeholder` 能力受限 — P2

- **现象**：生产取消存在 placeholder 语义，非完整取消编排。
- **证据**：`internal/harness/production_cancel_placeholder.go`。
- **影响**：生产中断/退款/资源回收可能不完整。
- **建议**：明确取消状态机与对象存储/计费回滚契约。

#### HA-04｜story-method 版本蔓延 — P2

- **现象**：builtins/skills 多版本并存（见横切 D-X5）。
- **证据**：harness method 版本常量；`backend/skills/`。
- **影响**：同名能力不同版本行为分叉。
- **建议**：收敛到单一当前版本 + 迁移测。

**小结**：功能密度最高，也是技术债密度最高；拆分与 legacy 清理应排期。

---

## 8. data（持久化 / SQL）

**职责简述**：PostgreSQL 访问、命令投影、资产/配额、会话、创作过程等；手写 SQL 为主。

### 缺陷清单

#### DA-01｜与 sqlc 配置严重脱节 — P0

- **现象**：见 D-X2；data 是实际真理源，sqlc 不是。
- **证据**：`sqlc.yaml` vs `internal/data/*.go` SQL 密度。
- **影响**：迁移 #100+ 与 sqlc schema(仅 001) 长期分叉。
- **建议**：同 D-X2。

#### DA-02｜对象存储物化/发布路径复杂，孤儿对象风险需持续盯防 — P2

- **现象**：archive/asset 发布有严格「不重复发布」测试，但远程 Materialize/临时文件路径长；失败中途依赖回收逻辑。
- **证据**：`data/archive_publication_test.go`、`asset_upload_publication_test.go`；`assets/service.go` Materialize。
- **影响**：异常中断可能留临时对象（测试在防，生产运维仍要监控）。
- **建议**：定期孤儿对象扫描任务；指标。

#### DA-03｜测试相对源文件偏少（~160 测 vs ~335 源） — P2

- **现象**：覆盖不均；关键路径测扎实，边缘表/查询可能薄。
- **证据**：文件计数。
- **影响**：重构迁移时易回归。
- **建议**：按表/命令族补 PG 集成测（已有 store.Setup 模式可复用）。

**小结**：数据层认真，但工具链（sqlc）与规模是债。

---

## 9. domain（领域类型 / 纯逻辑）

**职责简述**：共享类型、ID、Row、校验等；被全后端依赖。`test:backend` 唯一默认覆盖包。

### 缺陷清单

#### DO-01｜CI「只测 domain」制造安全感 — P1

- **现象**：npm `test:backend` 仅 domain，易让人以为后端测过了。
- **证据**：`package.json`。
- **影响**：门禁虚假。
- **建议**：改名 `test:domain` 或扩大范围。

#### DO-02｜相对健康，仍需防「胖 domain」 — P3

- **现象**：194 源 / 87 测，比例尚可；需避免把 IO 渗入 domain。
- **证据**：包规模。
- **影响**：长期边界腐蚀。
- **建议**：依赖方向 lint（domain 不 import data/httpapi）。

**小结**：相对最干净；问题主要在「被当成整个后端的测试代表」。

---

## 10. media（媒体计划 / 渲染编排）

**职责简述**：媒体 plan、spool、与 Temporal/workflow 协作的成片相关逻辑；UGC/增强等。

### 缺陷清单

#### ME-01｜plan 契约多版本（v3–v6）并存 — P1

- **现象**：plan_service / spool / workflow_plan 多版本常量与路径。
- **证据**：`internal/media` 相关文件与版本标识。
- **影响**：旧 plan 残留、新 plan 半迁移。
- **建议**：版本矩阵文档 + 拒绝过旧 plan 的硬门。

#### ME-02｜部分增强/口型等 Linux-only 或质量未达商业 — P1

- **现象**：平台桩 + unfinished 文档对 UGC/分层动画/口型等仍标商业质量缺口。
- **证据**：`*_other.go`；`docs/handoffs/2026-10-24-unfinished-tasks.md` UGC/分层动画节。
- **影响**：功能演示≠可售卖。
- **建议**：能力旗标与计费 SKU 对齐「仅 Linux 生产池」。

#### ME-03｜与 workflows 耦合，live 测常 skip — P2

- **现象**：真实 Temporal/PG live 测缺环境即跳过。
- **证据**：`internal/workflows/*_live_test.go`；media 调用链。
- **影响**：CI 绿不代表媒体编排绿。
- **建议**：专用 media-live job（可选密钥）。

**小结**：版本与平台是主风险；商业质量需与文档诚实对齐。

---

## 11. workflows（Temporal 工作流）

**职责简述**：少量源文件封装 Temporal 工作流；大量 live 测试。

### 缺陷清单

#### WF-01｜源少测「多」但多为环境门控 skip — P1

- **现象**：无 PG/Temporal env 时 live 测跳过；CI 未强制 workflows。
- **证据**：`internal/workflows/*_live_test.go`；CI 无 workflows 强制项。
- **影响**：工作流回归靠人工。
- **建议**：unit 测假 Temporal client；nightly live。

#### WF-02｜与 media/harness 边界薄 — P2

- **现象**：业务逻辑可能散落 workflow 与 media。
- **证据**：包体量 vs 调用面。
- **影响**：失败重试语义不清。
- **建议**：明确「workflow 只编排、media 做领域」。

**小结**：半集成典型：代码在，门禁不在。

---

## 12. sandbox（gVisor/runsc 执行）

**职责简述**：Linux 上 runsc 驱动执行不可信负载；非 Linux 全失败。

### 缺陷清单

#### SB-01｜非 Linux 全面 `sandbox_unavailable` — P1

- **证据**：`runsc_other.go`、`importer_other.go`、`journal_other.go`。
- **影响**：见 D-X3。
- **建议**：同横切。

#### SB-02｜运维复杂度（profile/watchdog/journal）— P2

- **现象**：Linux 实现含 profile digest、watchdog、journal 锁；配置错误即不可用。
- **证据**：`sandbox` Linux 源文件族。
- **影响**：部署门槛高。
- **建议**：部署手册 + 自检命令。

**小结**：安全边界正确（不可用优于假执行）；产品需明示。

---


## 13. assets / assetsearch / assetverify

**职责简述**：资产服务与物化（assets）、搜索（assetsearch）、校验（assetverify）。

### 缺陷清单

#### AS-01｜S3 Materialize 依赖可选 ObjectStore — P2

- **现象**：`assets.Service` 持有 `*objectstore.S3`；远程物化失败路径依赖配置。
- **证据**：`internal/assets/service.go`（ObjectStore、Materialize、remote()）。
- **影响**：未配 S3 时部分资产路径降级或失败，行为需对外说清。
- **建议**：readiness 暴露 object_store_ready；本地/dev 明确用哪种子存储。

#### AS-02｜search/verify 包相对小，需防与 httpapi 重复逻辑 — P3

- **证据**：`assetsearch`、`assetverify` 包存在；httpapi 有大量 asset_*_openapi。
- **影响**：规则双写。
- **建议**：搜索/校验规则单点在包内，httpapi 只适配。

**小结**：发布不变量测试较认真；存储配置是运维风险。

---

## 14. uploads

**职责简述**：上传管线/服务。

### 缺陷清单

#### UP-01｜测试极薄 — P2

- **现象**：可见测文件偏少（如偏 import paths）；`service.go` 体量大。
- **证据**：`internal/uploads/` 文件与测试分布。
- **影响**：上传边界（大小、类型、配额联动）回归弱。
- **建议**：补配额/MIME/断点类测，与 httpapi asset_upload 测对齐。

**小结**：功能关键但单包测不足，依赖 httpapi 测间接覆盖。

---

## 15. captionfonts

**职责简述**：字幕字体嵌入与枚举。

### 缺陷清单

#### CF-01｜无/几乎无测试；init 依赖嵌入 — P2

- **现象**：`fonts.go` 等；坏嵌入可致启动失败。
- **证据**：`internal/captionfonts/fonts.go`；缺充分 `*_test.go`。
- **影响**：字体集变更易静默坏或启动崩。
- **建议**：枚举快照测 + 嵌入完整性测。

**小结**：小包高杠杆，值得补最小门禁。

---

## 16. novelimport

**职责简述**：DOCX/EPUB 解析与 preview 结构；供 httpapi novel-source-preview 使用。

### 缺陷清单

#### NI-01｜PDF 未支持（有意拒绝）— P2

- **证据**：`ValidName` 拒 pdf；无 pdf 解析器。
- **影响**：用户期望「文档都能导」。
- **建议**：API 错误明确 `unsupported_format`；文档列支持格式。

#### NI-02｜交接文档未同步「DOCX/EPUB 已接」— P3

- **证据**：见 D-X4；`ParseEPUB`、httpapi epub/docx preview 测。
- **建议**：更新 unfinished-tasks。

**小结**：解析实现与 HTTP 测较完整；PDF 与文档同步是剩菜。

---

## 17. objectstore

**职责简述**：S3 兼容对象存储封装。

### 缺陷清单

#### OS-01｜可选依赖导致半集成 — P2

- **现象**：多处 `*objectstore.S3` 可空；行为随部署变。
- **证据**：assets/data 引用模式。
- **影响**：「本地绿、生产红」或反向。
- **建议**：统一 Store 接口 + 内存/本地实现用于测；生产强制配置。

**小结**：封装本身简单，问题在集成策略。

---

## 18. pricelist

**职责简述**：模型/能力报价；空价拒绝购买路径。

### 缺陷清单

#### PL-01｜部分 provider（如 Wan/Vidu 等）空价 → 拒绝 — P1

- **现象**：无价即不可售；与 catalog「有模型」并存。
- **证据**：pricelist 包空价逻辑；provider-integrations 文档。
- **影响**：目录与可购集合不一致。
- **建议**：catalog ∩ pricelist 一致性 CI 测。

**小结**：拒绝空价是正确安全默认；需与 gateway catalog 对齐。

---

## 19. artboard / comicrender

**职责简述**：画板与漫画渲染；平台相关实现。

### 缺陷清单

#### AR-01｜非目标平台桩 — P1

- **证据**：`*_other.go` 模式（与 media/sandbox 同类）。
- **影响**：见 D-X3。
- **建议**：能力矩阵；CI Linux。

#### CR-01｜httpapi comic_render_* 有入口，质量/平台受限 — P2

- **证据**：`httpapi/comic_render_http.go`、`comic_render_openapi.go`；comicrender 包。
- **影响**：API 在、能力看主机。
- **建议**：OpenAPI 标明平台要求。

**小结**：典型「API 暴露 + 平台能力」错配。

---

## 20. webread

**职责简述**：受控网页读取/策略；含 Chromium/Docker 渲染复杂度。

### 缺陷清单

#### WR-01｜真实浏览器测可能 skip；策略测相对好 — P2

- **现象**：policy 测扎实；真 Chromium 依赖环境。
- **证据**：`internal/webread/*` 测分布。
- **影响**：渲染回归不稳。
- **建议**：policy 必测；browser 测 build tag。

**小结**：安全策略意识强；重依赖测要隔离。

---

## 21. knowledge / council / community

**职责简述**：knowledge 公共/策展知识；council 观察/外部样本；community 社区排序等。

### 缺陷清单

#### KN-01｜外部拉取与策展门控复杂 — P2

- **现象**：公共 feed、curated cards、过期与权限交织（并与 drama knowledge 联动）。
- **证据**：knowledge 包；drama_knowledge_openapi 描述。
- **影响**：「有知识包」≠「某任务可用」。
- **建议**：统一知识资格状态机文档。

#### CO-01｜council 依赖外部样本/观察 — P3

- **证据**：`council` 包与 httpapi council_*。
- **影响**：离线/断网行为需定义。
- **建议**：fixture 模式默认测。

#### CM-01｜community 算法与产品规则需防漂移 — P3

- **证据**：`community` + `community_http`。
- **建议**：排序不变量测。

**小结**：偏产品策略层；门控复杂是主债。

---

## 22. contactdelivery / productdev / transcription / dramacontext

### contactdelivery — P2

- **职责**：联系/投递中继，偏环境继电器。
- **缺陷**：强依赖外部/环境；误配即静默失败风险。
- **证据**：`internal/contactdelivery`；相关 httpapi contact_*。
- **建议**：投递结果可观测 + 重试语义文档化。

### productdev — P2

- **职责**：产品团队本地锁/引擎类能力。
- **缺陷**：偏内部工具，CI 覆盖不明。
- **证据**：`internal/productdev`；CI 未见强制。
- **建议**：纳入可选 job 或标明 dev-only。

### transcription — P2

- **职责**：转写工作流/服务。
- **缺陷**：与 media/workflows/pricelist(ASR) 耦合；环境与报价需齐。
- **证据**：`internal/transcription`；pricelist ASR 条目（asr-1.0 已有价，旧审计部分过时）。
- **建议**：端到端验收清单。

### dramacontext — P3

- **职责**：剧作上下文辅助。
- **缺陷**：体量小，需防与 drama/harness 重复上下文组装。
- **证据**：`internal/dramacontext`。
- **建议**：单一上下文构造入口。

---

## 23. netpolicy / buildinfo

### netpolicy — P3

- **职责**：网络策略（egress 等）。
- **缺陷**：若与 sandbox/webread 策略双源，易不一致。
- **建议**：单一政策源 + 测。

### buildinfo — P3

- **职责**：构建元信息。
- **缺陷**：低风险；确保版本泄露策略符合安全要求。
- **建议**：/version 是否鉴权由产品定并测。

---


## 24. cmd（可执行入口）

**职责简述**：多二进制：`api`、`worker`、`migrate`、`sandboxd`、`webreadd`、`creation-skill-worker`、`story-method-package`、`backup-assets`、`cli-routes`、`contracts`、`councilcheck`、`contact-auth-synthetic`、`member-agent-fixture` 等。

### 缺陷清单

#### CMD-01｜入口多，共享初始化/配置易漂移 — P2

- **现象**：各 cmd 各自解析 env；billing/sandbox/objectstore 就绪条件不统一。
- **证据**：`backend/cmd/*` 目录列表。
- **影响**：api 能起、worker/sandboxd 配不齐 → 半集成生产。
- **建议**：共享 `cmdutil` 配置校验；统一 readiness。

#### CMD-02｜fixture/synthetic 命令若进生产镜像有风险 — P3

- **现象**：`member-agent-fixture`、`contact-auth-synthetic` 等名带 fixture/synthetic。
- **证据**：cmd 目录名。
- **影响**：误打包进生产。
- **建议**：构建标签或独立 module；发布清单黑名单。

**小结**：入口分裂反映系统复杂度；配置一致性是运维债。

---

## 25. migrations / queries / sqlc.yaml

**职责简述**：DB 演进（约 **129** 个 SQL 迁移）；sqlc 查询几乎空。

### 缺陷清单

#### MIG-01｜迁移编号跳号至约 145 一带，与 sqlc schema 脱节 — P0

- **现象**：历史迁移完整在 `migrations/`；sqlc 只看 `001_core.sql`。
- **证据**：migrations 计数 129；`sqlc.yaml`。
- **影响**：见 D-X2。
- **建议**：sqlc schema glob 全量或放弃 sqlc。

#### MIG-02｜queries 仅 `project.sql` — P1

- **证据**：`backend/queries/project.sql`。
- **影响**：生成代码无代表性。
- **建议**：关键读写迁入 queries 或删除目录免误导。

**小结**：迁移本身丰富；工具链配置是「文档级撒谎」。

---

## 26. renderer / skills

### renderer — P2

- **职责**：后端侧 JS/渲染辅助（与媒体/字幕相关）。
- **缺陷**：与 Go 媒体管线边界、Node 工具链版本需对齐；易成「第二运行时」。
- **证据**：`backend/renderer/`。
- **建议**：明确调用方与 CI 是否跑 renderer 测。

### skills — P2

- **职责**：创作技能包；含 `story-short` 及 **v0.2.0–v0.2.5** 多版本目录并存，另有 narration-caption、series-adaptation 等。
- **缺陷**：版本丛林（同 D-X5 / HA-04）；包格式测有 `package_test.go` 等但产品「当前默认技能」不清晰。
- **证据**：`backend/skills/story-short-v0.2.*` 目录列表。
- **建议**：`current` 指针或唯一默认；旧版只读兼容。

---

## 27. 高严重度缺陷摘要（≤10）

1. **P0 DualTrack 无生产 HTTP failover**（gateway：`billing_production_boundary_test.go` 禁 `runBillingFailover`）— 单轨故障即失败。
2. **P0 支付 checkout 环境门**（httpapi billing：`ORAFO_BILLING_CHECKOUT_URL` + webhook secret）— 未配置无闭环收款。
3. **P0 sqlc 与真实库脱节**（`sqlc.yaml` 仅 001_core；queries 仅 project.sql；data 手写 SQL 为主）。
4. **P1 Decision 默认不可用**（gateway decision：需显式 enable+通道+报价）。
5. **P1 CI/`test:backend` 假覆盖**（仅 domain；workflows/media/sandbox 等未强制）。
6. **P1 drama first-batch 远小于契约目录**（tasks≈37/ops≈54，经典可用约 6）。
7. **P1 创作团队目录≠可售媒体生产线**（creativeteam catalog vs media/gateway 真产出）。
8. **P1 非 Linux 媒体/沙箱/画板能力桩**（`*_other.go` → unavailable）。
9. **P1 目录占位与空价模型**（gateway endpoints=nil；pricelist 空价拒绝；Wan/Seedance/Vidu 等 fixture-only 风险）。
10. **P1 media plan / story-method 多版本并存**（plan v3–v6；skills v0.2.0–v0.2.5）。

---

## 28. 建议优先级（给排期）

| 优先级 | 动作 |
|---|---|
| 立刻 | 对外能力矩阵（Available / OS / 需密钥 / fixture-only）；修正 unfinished-tasks 中 DOCX/EPUB；`test:backend` 改名或扩包 |
| 短周期 | catalog∩pricelist∩endpoints CI；sqlc 扩或废；billing readiness；drama Available 断言 |
| 中周期 | harness 拆分/legacy 冻结；media plan 收敛；workflows nightly live；uploads/captionfonts 补测 |
| 持续 | 孤儿对象扫描；文档与 HEAD 同步门禁；禁止新增大版本并行 |

---

## 29. 附录：证据索引（路径速查）

| 主题 | 路径 |
|---|---|
| DualTrack 边界 | `backend/internal/gateway/billing_production_boundary_test.go`, `billing_selection.go`, `billing_channel.go` |
| Decision | `backend/internal/gateway/decision.go` |
| Catalog/占位 | `backend/internal/gateway/model_catalog.go` |
| Provider 文档 | `docs/studio/provider-integrations.md` |
| Drama 契约 | `backend/internal/drama/contracts/{tasks,operations,roles}.json`, `catalog.go`, `professional_catalog.go` |
| Creative team | `backend/internal/creativeteam/catalog.go`, `media.go`, `preview.go` |
| Billing HTTP | `backend/internal/httpapi/billing.go` |
| Novel DOCX/EPUB | `backend/internal/novelimport/*`, `httpapi/novel_source_preview.go`, `novel_epub_preview_*` |
| sqlc | `backend/sqlc.yaml`, `backend/queries/project.sql` |
| CI / npm | `.github/workflows/code-quality.yml`, `package.json`, `scripts/go-test.mjs` |
| Sandbox 桩 | `backend/internal/sandbox/*_other.go` |
| Skills 版本 | `backend/skills/story-short-v0.2.*` |
| 未完成交接 | `docs/handoffs/2026-10-24-unfinished-tasks.md` |
| 取消占位 | `backend/internal/harness/production_cancel_placeholder.go` |
| Legacy | `backend/internal/harness/method_install_legacy.go`, `node_conversation_legacy.go` |
| Assets/S3 | `backend/internal/assets/service.go` |
| Workflows live | `backend/internal/workflows/*_live_test.go` |

---

*本报告为只读审计产出，未修改业务代码，未创建 git commit。文档路径：`docs/audits/backend-module-defects-2026-10-29.md`。*

---

## 修复备注（2026-10-30）

已在分支 `fix/backend-module-defects-2026-10-30` 落地：D-X2 sqlc 隔离、H-01 支付 fail-fast、G-01 DualTrack 文档、G-02 Decision 诊断、D-X1 CI 扩包、G-03/G-04 catalog、D-X3/D-X5 矩阵、D-X4 交接勘误、DR-01 ExternalCatalog、CT-01 文案。
