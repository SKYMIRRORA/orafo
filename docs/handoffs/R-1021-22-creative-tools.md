# R-1021-22 十项创作工具

## 2026-10-25 总交接源码汇合候选（本节优先）

用户已对总交接明确全权继续，本轮由总集成人分工，从 GitHub 主线 `086e2413` 在独立 `codex/unfinished-late-source-20261024` 接回 R18/R22 源码。原共享树 `384f300d` 及 R12 合并只读；本轮未更新共享服务、未执行商业模型、未采用候选。

1. 接回八项工程准备、两项本地视频处理、长期人物与 UGC 口型的原件/原身份/回执恢复完整源码和运维材料。人物版本由服务端冻结，worker 重核实际参考字节；图像参考在准入与消费均核回收状态，UGC 登记在原 asset.import 事务中锁双源、会员和生产暂停状态。
2. 保留主线工具/连接市场的目录、搜索、标签、帮助和本机实用工具；十二项创作入口使用本批专用表单，模型服务仍用原手动工程准备。视频连接改读独立真实能力回执，未读到回执保持未知，普通视频生成能力不能推导专用引擎已就绪。表单往返与带 `?project=` 的入口同步 hash/popstate，旧未知任务只查原 ID。
3. 保留主线所有后续 Runtime、创作团队、导演采用、道具、来源授权和帮助编排。仅补必要的命令/API 注册、人物冻结/投影/provenance、来源回收栅栏与 `project.create` 同事务恢复意图；不覆盖主线整文件。专用表单的 CSS 根类另命名，避免旧全局 `.creative-tools-page` 覆盖主线目录样式。
4. `110_user_profiles.sql`、`111_asset_trash.sql`、`112_asset_reuse.sql` 沿主线空缺原号补回。旧未交付人物 `123_character_identities.sql` 因草稿成果占用 123 顺延为 **124_character_identities.sql**；下文原 123 隔离证据仍原样保留，不能当主库已经应用 124。
5. [逐路径汇合清单](R-1021-22-source-integration-manifest.json) 包含来源/集成后的 LF 规范化 SHA。前端 14 文件 213 项、完整类型检查和 2654 模块构建通过；构建仍有既有大包与小说动态导入告警，不据此宣称性能已达标。所有真实 HTTP/PG 测试使用总任务专用容器内独立数据库，不碰原开发库。

本轮发现并修复了主线缺少 `recordCreativeToolCreationIntent` 调用的汇合遗漏：恢复意图现在与原 `project.create` 一起提交，中断后只读原回执能找回，显式同 ID 续作。第一次该用例失败及修复后单独 9 个 data 顶层用例全通过的记录均保留；最终固定源码联合回归另在本机 `backend-final.jsonl`，不把跨次用例拼成一次通过。

最终 Go 1.26.4 同一串行命令覆盖 domain/data/httpapi/harness/media，**48 个顶层、66 个含子用例通过，0 失败，6 个条件跳过**。跳过分别为真实双源媒体发布（宿主缺 FFmpeg）、MuseTalk HTTP 神经链、RIFE/ESRGAN HTTP 实链、Linux 音频解复用、真实视频引擎与 Linux 权重启动检查。已有神经证据保留在历史段，本轮不据跳过重报通过。功能回归后仅统一 gofmt 和官方许可证尾空白，未改变执行逻辑或许可证条款；最终 131 路径清单零漂移，暂存 home-data 与 diff whitespace 检查通过。原共享源码、数据库与媒体未移动。

上述联合命令在全部用例退出后，Windows 清理临时 `httpapi.test.exe` 时收到文件仍被占用，**命令最终 exit 1**；第一次纯编译也曾在清理 `data.test.exe` 时同样受阻。不能把用例 0 失败写成该命令 exit 0。已保留该失败，另用 `go test -work` 保留独立工作目录继续复核，不关闭宿主安全软件或删除其他进程文件；其结果独立写入 `backend-preserved-work.jsonl`。

当前仍需总任务合入/生成契约及实际发布版本上的桌面、390、320、真实表单、运行停止与刷新验收。动态 UGC、商业对嘴、跨镜人物、标准 Dockerfile 完整复现、30 秒/4K/GPU 等下文边界不随源码汇合自动通过。本轮没有借用旧模型额度，没有把历史静态小样或神经推理记录冒充本轮运行。

---

## 2026-10-24继续：UGC口型与长期人物（独立技术链收口，有边界）

用户原话「继续补齐UGC口型和人物长期一致性，页面也实际检查一遍」，随后在浏览器URL安全策略拒绝后明确回复「先继续开发，页面稍后检查」。同目标进度前进，沿R-1021-22，设计入口[人物与口型](../design/2026-10-22-ugc-character-identity.md)。本轮没有再使用浏览器，也未读取页面或绕过策略；实际页面/390/320和视觉评阅留待后续。此前十项/补帧/超分证据保留，不替代本轮。

### 现在怎么用

新入口 `#tools/characters` 保存人工核对的基准原Take、四组不变量和不可变版本，再为目标工程人物明确固定版本；跨工程复用真实原件并计完整字节配额。专用单张参考生成继续报价→明确确认→原Runtime，worker重查实际基准字节，旧工程/旧Run不追最新。

`#tools/ugc-lipsync` 选择同工程、同分支的真实单人正脸视频和独立口播，先检查双来源、探针事实与实际引擎，再明确开始；处理中可读/停止，unknown只查原ID。UGC/虚拟网红原工程prepared回执可带原project转入。当前最长10秒、921600像素、1–30整数fps、2–300帧、两段时长差≤100ms；输出为新未采用候选。

### 分层验证与实际结果

- 人物6顶层专项、口型OpenAPI合同1顶层4子例通过；原十项/参考图/显式图片回归另13顶层30子例通过，均0skip/fail。真实PGHTTP双工程验证全字节配额复用、不可变v1/v2、旧Run回放、首次绑定旁路和撤回零attempt。原Seedream适配器确实收到canonical原字节base64、不变量和identity role；供应商端是受控本地HTTP对端，没有新商业模型调用，不作为画面相似度证据。证据 `.local/creative-tools-20261024/identity/validation.md`、`fourth.log`、`regression.log`。
- 最终口型专项14顶层/23嵌套、0skip/fail，包括真实官方MuseTalk CPU神经PGHTTP、同IDexecute回放、精确模拟导入已完成但回执丢失后的同候选GET恢复、运行中取消/声音撤回/会员撤权，以及真实Register→旧MIME audio/mpeg的M4A/AAC检查取消。最终事务锁双来源/会员且重查项目暂停，普通导入回归通过。14顶层中包含上述同一OpenAPI合同，计数有交集，不叠加为总数。证据 `.local/ugc-lipsync-20261022/final-live-go.log`；20份源码冻结 `source-freeze-corrected-20261024.json`，含精确日志SHA。
- 非root、无网络、12GiB/2CPU/128pids真实Whisper/VAE/UNet自检输出256×256；静态NASA肖像loop和官方口播片段的0.4秒/512×512/25fps两组同seed口播/静音各10帧均成功。口部MAE2.94–3.66/255，脸外0.0014–0.0036；Root目视原图、输出和对照，嘴部实际重绘且受声音影响，但下半脸明显平滑、开合有限。证据 `human-analysis/audio-conditioning-analysis.json`、`mouth-comparison.png`。这不能当动态UGC、商业口型或长期人物一致性质量通过；适配器采用本项目OpenCV定位/羽化，没有上游DWPose/BiSeNet预处理。
- Root的产品typed helper在专用8912实际走通人物save/read/list、UGC/网红两工程prepare→真实复用bind→GET→原ID重放不增资产，0图生成/0商业调用。32像素基准只验合同，证据 `.local/creative-tools-20261024/client-roundtrip.json`，原请求先写入`client-journal.json`。
- Root另核独立8912 UID65532真实神经能力与typed prepare→cancel→原GET；再经5361同源API代理明确执行一次原0.4秒技术工程。operation `eacabce9-3bef-48c0-87ae-4a2dd30c85a3`，新asset `1be3fc6f-0e8f-55fb-aebf-c0e236d6d52f`、take `a590c3d5-2c65-55c1-8dbe-23be8e1027b6`，59208B、SHA `e07f063ec4dfeb97f18c5d00a6f66770dc8b8e938ec6496474f24c2b6f23539c`。文件实际HTTP回读并核字节/SHA，原两份资产/Take逐字段不变，只新增1个未采用候选，原operation GET同ID/digest；执行POST仅1次。证据 `lipsync-client-result.json`、`lipsync-execute-result.json`、`lipsync-execute-journal.json`；本机`ugc-nonroot-api-output.mp4`。这是API/媒体验收，没有读取浏览器页面。
- 最终4文件116前端专项、整仓tsc和完整2533模块Vite通过；16实际本机React交互验证原报价/变价再确认/原Run/固定旧版，以及旧工程、图片、视频入口await WebLock后卸载不再POST。19源码+2实际引用bundle SHA回核0漂移，证据 `frontend-validation.json`、`frontend-final-run.json`，组件证据`.local/creative-tools-ui-validation/`。完整prefix+场景按原32000 UTF8字节限制报价前拒绝，中文32000/32001和超限原pending已核，不截断。

镜像身份纠正：较早的服务端BuildKit构建在客户端结束后继续运行，08:30:58以b1df覆盖了先前离线构建的e680同tag。08:27:54–08:30:18的神经/同seed口播静音均在覆盖前，使用e680；最终Go临时容器ID未保存且已删除，b1df归属依据08:37后启动和tag覆盖时间线推定，不能写成直接保存了该容器ID。Root当前API container.Image=b1df为直接观测，实际非root代理推理同SHA已验。两个不可变镜像的脚本SHA与Python3.11.17/37包完整RECORD sidecar逐字节相同（SHA 1cd663daf67e59dffd9b8d97693d33660ad12f1e595af8b6fc913457e22a10ff），七模型SHA无差异。原错误freeze及构建日志保留，另见纠正记录与corrected freeze；后续使用不可变b1df ID，未知旧BuildKit记录保原ID而不假称已停止。

### 当前独立环境与可回开入口

- API `orafo-creative-tools-api-20261021`（8912经既有forward）、原专用PG/network和数据保留；新镜像 `orafo-ugc-validation:20261024`，ID `sha256:b1dfaa01bc85dc151f0b95fa51c9508b90a26b7627adcedcd53ce1325a98c672`。实际API user65532:65532、memory12g/cpus2/pids128；本任务编译ELF `.local/creative-tools-20261024/review-api`。原配置含私密env的备份仅留本机，禁止提交或展示。
- MuseTalk Python `/usr/local/bin/python3.11`，`/opt/orafo/musetalk_cpu.py`、同目录runtime_manifest/sidecar，模型只读挂`/ugc-models`。旧RIFE/ESRGAN正确只读模型目录为`.local/video-enhancement-validation`→`/validation`，最终三个引擎能力均实际就绪。资产仅精确本任务目录由root0700改owner65532，先排symlink、备份29条权限与完整文件SHA，再确认原字节/模式全等，证据`api-data-permissions-result.json`；共享数据/服务未改。
挂载证据补充：同07702b容器的inspect/HostConfig仍显示旧storage-space Source与Windows样式缓存Source，原因未确认；内核/proc/self/mountinfo直接核实实际video-enhancement-validation→/validation为9p只读，两个缓存为对应named volume的ext4根。另以UID65532核实际8个引擎/权重文件SHA全部匹配预期host目录，三个真实能力通过。原矛盾字段和kernel证据保留于mount-display-contradiction-audit-20261024.json，不将原因推测写成官方已知行为。

- 静态5361由本轮2533构建`.local/creative-tools-20261024/dist`提供。独立测试账户入口 [回开工具页](http://creative-tools-20261021.localhost:5361/__review-login)，再进入长期人物/UGC口型；该入口只在本机服务运行时有效。登录session保存在私密本地文件，URL不带密钥。当前工程`1d1cde72-db7c-56a7-9a8d-f159f57e2c01`明确标「口型链路技术样本（非作品）」，0.4秒静态肖像/口播原件和新候选均未采用；其材料不可当动态实拍。
- 标准`deploy/ugc-lipsync/Dockerfile`完整构建因APT500/502与网络下载问题未复验成功；独立神经/对照采用全wheel离线构建e680，最终PGHTTP与Root API采用旧构建晚完成的b1df；25个离线wheel逐一核官方SHA、两个运行环境37包完整RECORD完全相同，三个完整权重核固定官方LFS SHA。确切已执行构建/无网络推理/Go命令见`.local/ugc-lipsync-20261022/validated-commands.ps1`及部署README。不能把备用镜像验收说成标准构建/共享部署已验。

### 修复、失败与保留边界

补齐scanRun人物字段投影；旧Run幂等回放在新冻结之前，缺人物绑定旁路以首次绑定时间判断；provenance只由服务端冻结绑定填入。新人物路由self-auth，口型在authenticated组；Runtime冻结在旧Run/pin后、Create前，worker在原Gateway.Validate前重核。新未交付人物迁移由冲突的113改为123，实际远端113–122已占用，只验隔离库，未应用主库。

原始失败日志保留：OpenAPI局部operation闭包编译、scanRun遗漏、临时夹具entity.kind/type和时区、完整UTF8上限、audio/mpeg误强制mp3、最终暂停栅栏、16k AAC priming使0.4秒变0.512秒被100ms门禁正确拒绝。仅将AAC兼容夹具改成48k并实探0.426645秒后全量重验，产品限制没放宽。Root最后回归还发现恢复时/validation误挂storage-space-validation；失败发生在新口型operation创建前，校正精确测试模型挂载后再跑三个能力与实际非root执行，没有重派未知任务。原日志/配置备份均留本机。

`go run ./cmd/contracts`与openapi-typescript7.10.1实际重导出；CLI catalog因宿主go.exe ENOENT仍失败。features build/check均实际运行，仍被已有R-1021-17缺README登记阻断；本任务18操作源锚与依赖单独校验，不当整仓投影通过。home-data只对空暂存通过，不能代替整个脏工作区审阅。

当前基线HEAD384f300d；10-24 fetch成功，origin/master89f49163，本地ahead1/behind169，无MERGE_HEAD。ff-only分叉，按协作约定保留现场；本代理未合并、暂存、提交或推送，不把外部已有提交算成本轮完成。主台5173/8790及其worker/数据库未更新。

下一步：按用户安排恢复正常页面授权后实查桌面/390/320完整页与原回执；商业画面/动态UGC质量需另备适当素材评阅，新增付费模型先报价。集成人处理分叉后再核实际迁移号/共享环境并集成；保留原Run、费用、采用、首帧、来源撤回及unknown原ID，不能用旧证据或静态小样升档。

2026-10-21开始，2026-10-22收口，America/Los_Angeles。有边界，真实AI独立整链已通过，浏览器与共享部署另留边界。

用户先问截图十项工具是否具备，随后明确「补全」。十项为 AI Animation、Script to Animation、Image to Anime、Chibi Maker、UGC Video、AI Ads、AI Film Maker、AI Influencer、AI Video Smoothing、Video Upscaler。

当前任务由主代理接界面和公共挂载；creative_catalog 负责强类型目录/输入/请求；workflow_backend 负责八项原工程工作流；video_enhancement 负责真实本地AI视频处理。不得把静态模板、计划占位或回环测试写成真实模型成片。新增费用、采用、首帧、unknown 原ID和共享部署权限不扩大。

开始基线 HEAD 3084228c，master 落后远程，git fetch origin 成功。既有 MERGE_HEAD 与 HEAD 相同，工作区大量其他任务改动；保留原合并和索引，不接管合并、不收走他人改动。不能快进时按协作规范停止同步操作，实施源码与提交分别记录。

## 实施与验证

入口 `#tools` / `#tools/{profile}`，侧栏新增「创作工具」。三组十项专用表单、必需材料、画幅/风格/时长与来源选择；未提交文字按工作室/作者/工具保留本浏览器草稿。Q版/动漫化准备后可直接读取真实单张报价并显式确认，其他制作继续打开原工程。

前八项通过原project.create、commands、Brief、ScriptDocument、实体与时间线准备。原剧本逐字单独存储；动漫化引用原授权PNG/JPEG<=10MB、原工程新增输出节点。requires_input与prepared分开显示，部分准备仅显式同ID接续。未知/刷新只GET原身份，Web Locks原子认领并按原ID释放；明确拒绝且原GET404才允许改材料重试。

视频为本地媒体operation，不冒充Runtime Run。两个处理路由位于原authenticate组，写入还核CSRF/fresh-session及当前编辑权限。准备冻结来源/真实探针/参数/引擎摘要；明确执行后原ID不重跑，GET/停止不会被长execute请求阻塞，执行标记按operationId分隔避免旧窗口卡住新任务。新文件只进入未采用候选，不换原片或时间线。

已完成的实际检查：

- 前端两个专项文件93项通过，包含DTO、报价变更、原ID恢复、已知未派发分类、WebLocks多窗口认领与私有回执；本轮最后整仓 `tsc --noEmit -p web/tsconfig.json` 通过。中途其它任务 `execution-workbench` 缺导入导致的失败仅为历史，不改其源码。
- 完整标准Vite资源构建2525模块通过，没有排除其它页面。证据 `.local/creative-tools-20261021/final-web-build.log`；大包提示沿现状，不冒充性能优化。
- 独立PG/HTTP八profile准备、原ScriptDocument含CRLF逐字、原GET不写入、同op重放、改参数/错源/CSRF/未登录/viewer拒绝已通过。Q版和动漫化另有原Runtime接本地provider输出真实PNG候选、原Run及两次ExecuteStep无重派的后端专项；零商业供应商调用，不作创作质量证明。
- 根代理用产品前端typed helper实际对8912执行8/8工程准备→原回读→snapshotToProject→同ID重放，确认脚本原文映射及实体数不增加。真实原图来自隔离账户实际上传的32x32 PNG。结果 `.local/creative-tools-20261021/client-roundtrip.json`，不是浏览器UI验收。
- 正常已登录会话读取视频能力200，两项在该无引擎review API返回available=false及所需程序未配置，未假称可运行。
- 浏览器最初Chrome断连，内置浏览器后续多次transport closed；重置后库存也报transport closed。没有可用的桌面/手机截图、实际点击、焦点或浏览器刷新恢复证据，不把静态构建/HTTP当UI已验。
- `features:build` 与 `features:check` 均被既有 `R-1021-17 未同步到 README.md` 挡，未替他任务修账或伪造投影。新模块自身12项操作/来源锚点/依赖和三份说明已登记。`data:home:check`仅空暂存通过，不能证明所有未暂存文件已审核。

独立代码审查已修原草稿混入operationId、明确拒绝后永久pending、多窗口不同Run重复认领、长处理锁住停止、旧窗口执行标记污染新任务及视频路由挂载位置。引擎就绪核准确权重及真实有界推理；导入后回执前崩溃按原确定性Asset/Take、独立videoEnhancementSource、provenance与真实文件SHA恢复，不再推理或导入。

## 最终后端与真实AI证据

八项后端最终串行命令：`go test -p 1 ./internal/domain ./internal/data ./internal/httpapi ./internal/harness -run 'TestCreativeTool|TestExplicitImageCapability|TestReferenceAssets' -count=1 -v`。15个顶层、含子项45个PASS，0FAIL/0SKIP；实际日志与汇总在 `.local/creative-tools-20261021/backend-tests.log`、`backend-test-summary.json`、`backend-validation.md`。

修复实际发现的叙事kind误入image：六story profile在原prepare事务中恢复narrative，根代理重新以真实typed helper强断言六项都映射agent，8/8通过，旧image映射结果不当最终证据。新工程租约按原presence/acquire/proof/release；直接通用commands缺proof拒绝并整事务回滚。原图在prepare、原Runtime准入与worker读取共同核回收站，已准入再撤回保持原Run且0attempt/0provider；原字节/SHA/作用域保护不改。部署这条参考图修复需已有 `111_asset_trash.sql`，本轮不改共享迁移。

视频真实推理及HTTP/PG：`.local/video-enhancement-validation/real-engine-validation-final.log` / `result.json`，13顶层真实测试通过、exit0。官方RIFE v4.6对400ms32×32源输出24帧/60fps；Real-ESRGAN animevideov3实际2倍64×64及4倍128×128、各4帧/10fps。三者完整解码、时长与原AAC音轨编码字节SHA一致，同ID仅导入一次。真实已认证HTTP及PG分别对补帧/超分登记未采用候选、GET/再次execute回同一身份；故意模拟数据库已导入但本地success/output丢失后，GET找回原Asset/Take且素材数不增。

实链后仅新增只读GET未知ID不创建空目录的最窄保护。最新源码另行重编安全回归12顶层PASS、两个live用例明确SKIP（这两个skip不计真实AI通过），exit0；不把前次实链SHA冒充最后源码完全相同。14源码/运维文件manifest为 `.local/video-enhancement-validation/source-sha-final.json`，最终漂移0。当前前端10文件manifest `.local/creative-tools-20261021/frontend-frozen.json` 亦漂移0。早期RIFE目录名、SAR、冷自检、领域pin与素材服务source覆写失败均保留原日志，最终结果不叠加旧次数。

OpenAPI两个集中注册与原creative.tool.prepare payload已接，7个路径合同专项通过；`backend/openapi.json` 与 `backend/generated/api.d.ts` 已实际导出。CLI catalog检查被主机缺 `go.exe` 挡，未假称通过，未修改其它缺口。运维配置、官方程序来源、Linux/Mesa和45秒冷就绪探针见 [本地视频增强](../../deploy/video-enhancement/README.md)。

当前本轮API `127.0.0.1:8912` / 原专用PG及静态前端 `127.0.0.1:5361`。只用于独立验收，不含商业模型凭据，不动共享5173/8790。`.local`会话与sources文件不得入Git；早期Vite冷优化无响应只停本轮已核PID5772，改轻量静态服务。浏览器无法核查，不能称用户已能看到或已认可。

独立演示环境最终已接真实Linux引擎：本任务验证镜像内部API配只读官方权重，本任务轻量反代容器将host8912接到内部API，绕开该验证镜像的发布配置冲突；没有重启Docker daemon或其它任务容器。普通登录会话GET两项均ready，实际证据 `.local/creative-tools-20261021/capabilities-ready.json` / `engine-review-validation.json`。会话和真实500ms64×64视频source由成功登录/上传后原子保存，未保留中途null回执。

根代理最后使用产品前端typed helper实核两项ready→各自prepare→显式cancel→GET原ID，2/2通过、0处理派发，结果 `.local/creative-tools-20261021/video-client-roundtrip.json`。该项不替代上面的真实神经推理或浏览器UI。预览登录重定向与正常session200已HTTP核对，使用独立域名 [工具独立验收页](http://creative-tools-20261021.localhost:5361/__review-login) 避免与其它localhost任务共享cookie；此页是测试账户与隔离资料，主台未更新。

Git状态刷新：实施期间其他集成人创建384f300d，原MERGE_HEAD已消失，较早源码被该提交收录，不是本任务完成提交。重新fetch成功，当前master与origin/master分叉，ff-only明确拒绝；远程进度仍可能随其它任务推送变化。本任务不merge/rebase/force、不改变身份配置，不代处理集成；后续修复未暂存/提交/推送。

## 上一轮待完成（现行结果以10-24段为准）

- 桌面/390/320真实整壳、表单/报价/取消/原ID刷新恢复与视觉评阅：浏览器恢复后再验。
- 六项叙事/营销的真实商业模型制作质量、UGC精确口型、虚拟人物长期一致性、普通成片与共享部署仍需各自证据；当前不能称十项全部成片完成。
- 视频30秒/4K资源上限、真实GPU、长片/实拍主观质量、真实推理期间成员撤回和浏览器运行中停止仍未实测；小样不扩大结论。
- 文档投影R17缺README登记与CLI主机缺Go的问题交由对应负责人，不为过检查补造证据。
- 由指定集成人处理当前Git分叉后，按本任务路径审阅提交，运行数据/引擎权重/测试产物不入库。
