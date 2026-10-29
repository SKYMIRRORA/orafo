# R-1018-01 模型资料与新发送准入

## 任务与分工

| 字段 | 现行记录 |
| --- | --- |
| 来源 | R-1024-03 未完成任务总交接中的 R-1018-01；用户原话“请把所有任务完成 优化到最好 你全权处理”“继续”。本页为本轮开发摘要，不冒充完整聊天。原方案见 [模型管理设计](../design/2026-10-20-model-management.md)。 |
| 目标 | 开发者可真实补资料、改名称/说明/标签和启停；刷新可回读，保存丢响应保原 commandId，过期版本拒绝覆盖；停用阻止实现范围内的新供应商发送。 |
| 分支与基线 | `codex/model-management-persistence-20261025`，`a85cbda8`，隔离目录 `model-management-persistence/orafo`。 |
| 分工 | 模型子任务只提交相关源码、专项与本页；根代理统一集成最新主线、六账、OpenWolf 和生成合同。原主工作树及他人合并不接管。 |
| 更新时间 | 2026-10-25，America/Los_Angeles。 |
| 远端 | origin 为 GitHub；保留历史 gitee。本任务分支无上游，未单独推送；由根代理集成后统一推送并回读。 |
| 当前档位 | 本轮源码和专用 PG/HTTP、页面夹具已验证；共享服务未部署、真实商业连通和用户视觉评阅未验，不能据此上调普通生成功能档位。 |

## 系统关联与实际接线

| 检查 | 本轮落点 |
| --- | --- |
| 用处 | 开发者维护当前适配器的模型资料和停用状态，避免内存模拟保存、覆盖别人修改、停用后由菜单别名复活、丢回执后换 ID 重写。 |
| 位置与能力 | 复用开发者中心，新增“模型管理”与 `#developer/models`；仅显式开发者浏览器会话可维护，工作室 owner/套餐/bearer 不等于开发者权限。资料对同一部署全局生效。 |
| 上游 | 现有 Gateway 适配器/模型身份与内置资料为路由权威；自定义项只登记当下缺失的精确 endpoint+upstream，已有身份后续可编辑。官方多 capability 聚合继续沿原 ID。 |
| 下游 | 模型目录和诊断读取实时持久资料；harness、语音输入、ASR 的新发送检查相同精确身份，原尝试及原回执查询优先。资料不修改通道、密钥、价目、冻结 Run 或报价。 |
| 接入 | migration `127_model_metadata.sql` 建资料与原命令回执表；`GET/POST /api/v1/developer/models` 和 `GET /api/v1/developer/models/commands/{commandID}` 接真实 Store。行 CAS、命令请求摘要、原作者回执与当前开发者权限分别校验。Cookie 写入沿原 CSRF。 |
| 验收 | PG/HTTP 从缺资料入口登记，回读再停用并保留说明/标签；原命令在后续修改后仍返回原版本，并发只提交一笔。页面夹具编辑、刷新和丢回执恢复；实际 Runtime 在 Meter 等待中停用后零供应商 POST，原 unknown 保原 ID。 |

## 完成内容与边界

- 资料写入与回执同事务；状态单改保全部既有文本/身份；同 commandId 换内容或换作者拒绝，陈旧 revision 返回冲突。浏览器发送前持久保存 commandId，存储失败不 POST；网络/5xx/408/429、恢复或重放失败均保留原 ID，明确提供查询与原 ID 重放。
- 管理入口 fresh 核开发者权限；菜单隐藏不是鉴权。异步回包核会话代际和请求顺序；原错误消息遮住 URL/凭据。模型目录缓存 5 秒、保存主动失效及 focus 刷新；服务端明确 `ready:false` 或移除的模型不由 capability/fallback 补回。
- 启用仅解除资料层的新发送限制，配置、价目和商业连通仍须分别就绪。语音输入与转写可独立登记管理，不加入普通图像/视频/音频生成菜单。页面已明确说明该边界。
- 缺资料去重键是 endpoint+upstream 的 `CustomModelID`；同名不同入口各登记，各自启停。当前 dictation 与 ASR 本身有不同固定上游白名单，未为测试放宽其适配器。
- 扫描生产源码的 Gateway 调用后，新供应商发送入口为 `harness/activities.go: Gateway.Generate`、`httpapi/dictation.go: Gateway.Dictate`、`transcription/workflow.go: Gateway.Transcribe`。三者均在 Meter 前和等待后核持久状态；ASR 再于 claim 后最终发送前核一次。缺失资料表/读取失败不放行新发送。原 `ResumeProvider` 和原 ASR receipt/unknown 恢复保留，不受新发送停用闸误挡。
- 专用 speech/图像/视频的发送沿 Gateway 原路由求身份；无身份的 ASR 适配器拒绝新的收费工作。RIFE/MuseTalk 等独立本地引擎沿原配置与 ready，不宣称本资料表是全平台本地引擎总开关。无 Store 的旧 dictation 测试分支仍为原非收费夹具，生产带 Store 分支执行持久检查。
- 既有价目明确不含 dictation `qwen3-asr-flash` 和 ASR `asr-1.0`，本轮未补价或放宽。真实 ASR 验证覆盖 Meter 前拒绝和原 unknown；ASR Meter 后检查已接代码，但没有宣称不存在价目的收费链实跑成功。实际 Meter 等待后停用反例使用已定价的 harness 文本调用。

## 验证与证据

证据和截图仅在本机 `.local/model-management/`，不入 Git，不含真实付费调用。专用 PG 数据库为 `orafo_models`；每例随机 schema，不操作原业务库。

| 操作 | 结果与范围 |
| --- | --- |
| Go 五包 `go test -work -json -p 1 -parallel 1 -count 1 ./internal/data ./internal/httpapi ./internal/gateway ./internal/harness ./internal/transcription -run 'TestModelMetadata\|TestModelCatalog\|TestModelDesk\|TestPostgresUnknownAttempt\|TestProviderGateRefusal\|TestTranscriptionActualMediaReceiptRecovery\|TestDictation'` | 真实 PG 与本机假供应商，含 FFmpeg 真实媒体。当前合计 23 个顶层例通过、无 skip：data 2、HTTP 6、gateway 9、harness 4、transcription 2。`backend-complete.jsonl` 中四包通过，HTTP 新合同测试曾误读路径参数失败；仅修该测试后重跑整个 HTTP 专项，`httpapi-final.jsonl` 六例通过且 exit 0。此前 `backend-cross-r2.jsonl` 五包 21 例整体 exit 0，新增精确身份和合同例另行通过；不把含失败的整组退出码写为成功。 |
| PG 资料与 HTTP | 持久回读、statusOnly、原命令重放/GET、并发 CAS、旧版本冲突、未知字段拒绝、开发者撤销、零 Run/attempt 新建。 |
| Runtime 与相邻恢复 | Meter 期间停用后零 POST、原 reservation 释放、原 Run/冻结输入和预算保持；重复执行不新 reserve；原 unknown 与实际媒体回执恢复。 |
| Web 三文件专项 | `model-management`、`model-catalog`、`developer-navigation` 共 17 例通过。 |
| `npm run build` | 整仓 tsc 与 Vite 构建通过；保留原 chunk/dynamic import 警告。最终记录 `build-complete.log`。 |
| 实际开发者页面静态夹具，Edge Playwright | 两例通过：1280/390/320 编辑保存、长名换行、无横溢、44px 操作；保存后刷新同资料与停用状态；已保存但响应503后刷新，保原 commandId，GET原回执，POST仍只有一次。最终记录 `ui/results.json`、截图和 `ui-complete.log`。该夹具不等于真实浏览器连接已部署 API。 |

保留的失败记录：早期 HTTP 夹具从 `json:"-"` 的 Principal 取用户 ID 导致空身份，已改用公开 user.id；Gateway 测试比较含切片结构使用 `!=` 导致编译错误，改为 DeepEqual；Runtime 停用码最初被通用拒绝码包裹、过强整 Run 比较失败，分别保持 MODEL_DISABLED 和核实际冻结身份/输入/预算。ASR 早期尝试 Meter 后例被现有价目拒绝，未通过改价绕过，改验实际可达的前置拒绝。早期同名直接 ASR 配置不在原适配器白名单，改用真正可配置的两个入口测试精确去重。最后合同测试将 OpenAPI 路径级 parameters 数组当操作读取而 panic，改为只读 get/post 后整个 HTTP 专项通过。旧失败日志不替换为通过。

## 接手与交付

根代理接收本任务提交后，在最新主线统一生成 OpenAPI/CLI/types、同步全局六账和 OpenWolf，并检查相邻迁移顺序。部署必须包含 127，缺表会使新供应商发送安全拒绝；不能只替换后端二进制而跳迁移。

本轮未启动此前自动审批拒绝的 API8916 或等效服务；未重启共享 API/worker、未真实模型付费、未采用/发布/清理原数据。真实共享页面、最终部署和用户视觉评阅由总任务后续据实验收。交付 SHA 随子任务提交消息提供，不为把自身 SHA 写入本页改写历史。

## 2026-10-25 路由身份复审修复

根代理在集成模型 `53d462d6` 与 R12 `1d012888` 后授权独立复审；本窄修复基于 `e97c6c68`，分支 `codex/model-admission-route-fix-20261025`。只改模型身份解析、其专项与本页，不编辑集成树、六账或生成合同。

先补反例并真实得到失败：同名 `qwen-image-3.0` 同时配置普通 Image 和专用 Qwen，普通 `image.edit` 能力排在专用能力之前，原守卫按模型名取首项，停用 `image.qwen` 仍返回准入成功。另一例独立登记的 custom `image.edit` 停用被 fallback 编辑的 `image.generate` 身份绕过。失败证据分别为本机 `.local/model-route-review/before-dispatch.log`、`before-fallback-edit.log`，不入 Git。

修复后四条现有 named image 路由按实际 route.ID 绑定固定 capability；fallback 编辑先核精确 `image.edit`，同时保留原共享 Image 通道停用检查，因此原 `image-01` 停用仍阻断其 fallback 编辑；只停编辑不误停普通生成。Seedream 专用编辑和多参考分别核 `image.edit`、`image.multireference`，继续由同一官方模型聚合启停。未改任何真实路由、价目、凭据、原 Run 或 unknown 恢复顺序。

`go test -work -json -p 1 -count 1 ./internal/gateway -run 'TestModelMetadata|TestModelCatalog|TestModelDesk|Test.*ImageProvider|Test.*Seedream'` 最终 exit 0，21 顶层例、含子例 56 条 pass、无 skip/fail；证据 `after-final.jsonl`。包括四条 named route 各自停用与同名普通生成保持、custom fallback edit 停用、Seedream 两路径及原模型目录/诊断回归。测试仅本机假供应商/纯准入，不收费、不启动 API/worker。
