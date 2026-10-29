# F-004 独立决策运行实施回执

2026-10-29，Asia/Singapore。来源为 `docs/audits/2026-10-29-fake-complete-audit.md`，本轮统一需求编号由根集成记录维护。源码基线为独立 `codex/fake-complete-20261029` 的 `origin/master`；不接管原目录 WIP、共享运行、迁移或真实供应商调用。

## 设计与接入

- 用处：作者在已有工程内提交一份明确材料与具名问题，取得 choice / noul / score 结构化答案，供自己判断和继续使用。
- 位置：模型管理的决策模型详情内有独立决策工作台。复用当前账号、实际工程分页、原 Runtime Run/Attempt/outbox/worker、ProviderMeter、账本及 spool 恢复；不向旧 canvas、drama、collaboration 或 Council 编排暗加请求，原禁派发辅助函数保持。
- 上游权威：实际 workspace/actor/project/branch、原 Run 与 session UUID、完整 state/questions、明确单步预算；部署方明确配置的通道及版本化价格。`POST /runtime/decision-quotes` 只报价，不创建 Run、不占额度。
- 下游：`POST /runtime/runs` 的 `modality=decision` 和 `decision` 字段正式接入现有 Runtime。原 Run 与 Attempt 保存结构化答案、供应商 request ID 与用量，不生成正文资产、不自动采用。工作台直接显示完整答案、原 Run ID 和 operation ID。
- 准入：只允许独立 delegate 单步；禁止混入其他媒体、工具、方法、上下文配方与编排。准备/提交后输入固定，不允许 steer/material 改原请求。原 ID 同请求可读回，改输入返回冲突。
- 验收：下方分别列本地协议、真实 PostgreSQL/Store Meter、普通完整 App UI；未把这些写成主站部署或商业模型验收。

## 显式配置与价格

保留原 `ORAFO_DECISION_ENABLED` 默认关闭，以及明确 endpoint/provider/model/key 的要求。新增只读配置如下。

| 配置 | 含义 |
| --- | --- |
| `ORAFO_DECISION_PRICE_VERSION` | 必须明确的价格版本，1到128字节；空值拒发 |
| `ORAFO_DECISION_INPUT_CREDITS_PER_MILLION` | 每百万输入 token 的积分，必须显式正整数，最高1000000000；空值、非法、0或负数均拒发 |

本轮未填任何真实价格，也未修改任何实际 `.env`。测试费率均明示 `fixture/test-only`，不能复制为正式价目。SDK 原有“限时免费”材料不作为永久零费用。

报价绑定 endpoint/model/provider/key摘要/HTTP策略/价格版本及费率的 configuration ID。完整 wire UTF-8 字节数乘2作为保守输入预留上限；它不是供应商实测 token 数。成功且供应商报告有效输入用量时，按原冻结费率降结算；未报告用量时结算原上限，绝不扩扣超过原冻结。Meter 等待后的控制、权限、模型停用和配置漂移均在最后发送门再次核对。

连接失响、5xx、429、截断、超限、无效结构化成功回复都保留原 unknown/held，恢复只读原 ID，不重复 POST。SDK 对答案类型、选项、概率、用量、返回模型与问题集合加严核验，禁止重定向。没有 Meter 的决策运行零外发。

## 浏览器恢复

工作台使用账号+工作室+模型命名空间保留草稿及原请求。确认准确上限后，以 Web Locks 串行核对同模型请求；写入并回读持久 marker 后最多一次 POST。并发标签、存储失败、账号变更或原请求不匹配均不发送。响应丢失、页面重载后只 GET 原 Run 与原 Attempt，UI 提供“读取原任务”。结果未知时不能清除原请求来派发下一次；确认终态后可明确保存历史编号并准备下一次。

旧 API 没有新路由时显示“当前服务尚未提供决策入口”，不伪装成功，也不切换其他模型。

## 实际验证

- `go -C backend test ./internal/gateway -run 'TestSystemOne|TestDecision' -count=1`，exit 0，SDK与新 Runtime 报价/混入控制/默认关闭/缺价/模型与钥匙漂移/无效答案等边界通过。
- `TestDecisionRuntimePGOriginalRunMeterAndRecovery` 在本轮独占 PostgreSQL 18.6-alpine、随机回环端口55240上实际运行，6个场景全部通过，无 skip。测试使用每场独立 schema，原 Run/Attempt、Store Meter 与真实 billing_holds/slices 均落库验证。成功按回执输入2 tokens降结算；unknown及畸形答案保held；缺Meter/暂停/配置漂移零网络；相同原ID读回和改输入409均实际验证。该测试不使用共享数据库或商业凭据。
- 首轮 PG 测试中的两个红例是测试把 held 行的 nullable `settled_credits` 扫入 int64；保留首轮事实，修为 `COALESCE` 后六场重新完整通过，54.26秒。
- 最后补 send 前 fresh 模型停用核对及固定通道快照后，六场同包 PostgreSQL 再次完整通过，85.78秒、exit 0；编译等待期间的 layer publication helper 未落地首红不冒实际测试运行。
- 新决策 OpenAPI、普通默认契约及全路由对齐检查通过，20.202秒、exit 0。`state` 保持 JSON 值，未误写为 `RawMessage` 字节数组；原普通与受保护准入保持独立。
- `npx vitest run lib/orafo/decision-runtime.test.ts`，7项通过。核对报价不创建Run、写前marker、丢响应/重载只读、跨账号/跨原件拒绝、存储失败/并发锁零请求、单次POST与结构化输入。
- 完整 Web 类型检查与生产构建通过，2880 modules；冻结输出 `.local/audit-decision-build`。构建体积提示保留，不当本轮新错误。
- `npx playwright test -c e2e/decision-workbench.config.ts`，完整 App Chrome/Edge 2项通过，实际1440/390/320宽截图、按钮最小44px及无横向溢出通过。显式报价0Run→准确确认1POST→丢接单响应→原GET恢复→完整reload原ID+原Attempt+答案一致；旧路由404给明确停点且0Run。首轮使用 `getByLabel` 不能定位包含选项的包装 label，改按真实 combobox 的可访问名称定位后全过；首红目录保留。
- 三宽及结果截图已人工实看：输入框、JSON换行、报价动作和长原编号均可读，无本轮组件横向溢出。视觉不冒用户认可。

原图及协议 UI 证据在本机 ignored `.local/audit-decisions-ui-final`；首红保留 `.local/audit-decisions-ui`。这些不随 Git 携带，不冒另一台已收到原件。

最新结算说明文案随 `.local/audit-decision-build-final` 完整类型/2880模块构建重验，完整App Chrome再次2/2通过，22.5秒；其证据在 `.local/audit-decisions-ui-final-v2`。后到分层动画同包为2883模块，另按对应交接验收，不用前述2880构建冒全部后到源码已验。

## 最新主线合并后的补验

合入10-29后到的dense模型表后，决策入口沿真实模型row中的名称按钮打开，不依赖已删除的卡片详情aria名称。第一轮完整App复验1通过/1失败、36.6秒、exit 1：新的模型表基础样式把工作台报价按钮压成32px，原44px断言实际报红，保留 `.local/audit-decisions-merged-final`。只在工作台作用域提高按钮、下拉与材料框样式优先级，保44px点击高度和216px材料框，没有放宽测试。

另由 `ui_completion` 复核出同账号logout/login的generation ABA，补充“等原生锁期间换会话”和“POST失响后换会话不得用新会话发fallback GET”两个首红后绿单测；该代理报告决策库最终9/9通过。操作从调用时捕获generation，贯穿锁、每次HTTP与组件viewKey，未修改公共HTTP权限或旧辅助函数的收费边界。

最终冻结 `.local/audit-merged-ui-final-v2` 为2884模块，Vite构建exit 0；本人独立完整类型检查exit 0。初次完整build曾因合后另一份专业artifact测试夹具缺required DTO字段中止，原错误保留；根补全实际字段后另报告完整build通过，不将先前Vite单项冒充当时类型已绿。10个相关生产源SHA保存在 `.local/audit-merged-ui-final-v2-source.json`，最终浏览器前后0变化。

同一最终包完整App决策2/2通过，8.8秒、exit 0，证据 `.local/audit-decisions-merged-final-v2`。三宽保持无横向溢出及报价动作至少44px；准确上限确认后仅一次POST，失响、完整reload和手动读取均沿原Run/Attempt恢复，结构化答案及旧API404边界保持。1440输入与320原结果截图已亲自实看。动画在此同一包8/8通过，另见[对应回执](R-1029-audit-layer-animation-ui.md)；不混为真实供应商商业结果。

合后模型管理组件4/4也由本人运行通过，29.5秒、exit 0，证据 `.local/audit-models-merged-final-msedge`，两宽传输检查截图实看。原pending字节与编辑锁、原保存回执且不重POST、两宽只有原三个GET的断言未减。首轮测试宿主缺Playwright预下载Chromium可执行文件，4项均未启动浏览器，保留 `.local/audit-models-merged-final`；后续使用本机已有Edge通道完成，没有下载安装或真实供应商请求。

## 远端胶囊布局接续

原子推送被远端后到Web提交拒绝后，根正常合入模型/团队胶囊布局与shot source界面，UI实施者只读确认probe、verification与DecisionWorkbench三条接线保留。模型管理源SHA为 `84e263aaa41bcb848d0741ce012d8719088d53a18b95e235a82a643fb2eb6a7a`；本轮仅改两个e2e文件，按实际“模型名，查看模型详情”按钮和新的 `#developer/models/{modelId}` hash定位，reload还新增同URL与工作台自动恢复断言。未改产品布局或样式，原POST/GET/44px断言未减。

新源码Vite合包2885模块、exit 0，冻结 `.local/audit-final-capsule-build`；模型4/4通过11.6秒，决策2/2通过11.8秒，均exit 0，证据分别为 `.local/audit-models-capsule-final` 与 `.local/audit-decisions-capsule-final`。新包320px输入/原结果与390px通道检查截图已亲自实看，材料换行、原ID、明确读取与操作高度保持。相关源receipt在 `.local/audit-final-capsule-source.json`。类型与全Web最终检查由根同步执行；动画组件及相关父源未变化，沿前述v2的8/8来源，不冒称本次2885新包又重跑动画八项。Git最终推送与回读仍由根真实记录。

## 当前边界与交付

新 API/OpenAPI 投影、最终同包验证、集中需求/模块记录与 Git 交付由根集成人串行维护。尚无本轮共享部署、真实商用价格、真实供应商请求或商业答案品质验证；`DecisionEnabled` 默认off保持。该实现已从SDK推进为完整独立 Runtime 和普通页面，但实际主站是否具备此源、通道及价格须由原唯一维护方的 fresh 兼容窗口另核。
