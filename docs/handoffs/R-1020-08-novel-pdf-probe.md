# R-1020-08：PDF 固定隔离解析技术验证（普通导入仍未接）

2026-10-25，America/Los_Angeles。承接总交接第12组与[EPUB交接](R-1020-08-novel-epub-import.md)。用户已全权授权32组开发；root本次明确先做可运行的最小技术验证，先证硬CPU/RSS/无网/取消，不能只写规划，也不能凭`pdftotext exit0`开放普通入口。本树 `C:/Users/qianye/.codex/worktrees/unfinished-novel-pdf-probe/orafo`、分支 `codex/novel-pdf-probe-20261025`，基正常集成检查点 `95b3a7a4`。未改正在验收的root源、原共享脏树/R12合并、后端/前端业务、生成物、中央六账或`.wolf`。

## 结论与实际落点

新增独立 `tools/novel-pdf-probe/` 固定CLI、依赖锁、Docker构建、合成fixture生成器、真实runsc挑战与断言器。它既不接受URL，也不提供代码/命令/路径HTTP接口；不创建常驻API/worker、Run、Asset、NovelSource或闭合PDF Origin，不触PG/模型/费用/采用。**本技术验证完成；PDF普通导入仍未接，不能据此升为产品入口已能走。**

实际证实：现有gVisor执行机制可提供需要的硬限制；现成产品`RunscDriver`只能受理media/Python，不能原样用于本任务。已有CPU60秒/wall120秒、1GiB、2核预算不能冒充PDF预览3秒预算；Python根也没有Node/PDF.js。`runsc_linux.go`的无网、只读挂载、空capability、cgroup和独立清理思路可复用，但未来产品必须另做固定PDF profile与专用依赖身份，保持旧media/Python协议与预算不变，不能借任意Python代码入口扩大权限。

本轮使用现存且精确ID校验的受信测试launcher镜像 `e78a5af372a8f0b2a202768f5dfb6d1d37b5ac87a1d4b00ca9e5ad5d5894b55f`，只新建本任务outer容器。outer privileged仅为受信CLI准备本私有cgroup/mount namespace，不是解析文件的隔离层；运行前host校验精确container ID/owner、private cgroup/PID、无端口、无bind、network none。**实际PDF在内层真实gVisor systrap解析**，无普通runc/宿主子进程回退、无Docker socket API、无全局runtime注册。所有outer容器结束后已删除，未重启任何旧launcher/共享服务。

## 锁定依赖与非产品语义

- 固定官方 `pdfjs-dist 6.4.299`、Apache-2.0；npm SRI为 `sha512-AVl138zALtfaAPvADulE0PZThbYzCBS79nL4pOSL/6Sm/4AH5A21BD9VHt97OlCuzJuCpmeZtAtkinisF4Vb1g==`。单独package/lock，不改根workspace依赖，不运行安装脚本，omit optional native canvas。
- 固定可信Node依赖镜像 `mcr.microsoft.com/playwright@sha256:06a9939e57531807f8d5fd76ce44b53165ffb7d7501d87ab10e285c20b1e971f`，真实guest报告Node `v24.21.0`。只拷Node、解析出的ELF依赖、固定helper、PDF.js legacy main/worker/许可字体与最小身份文件；无Shell、npm、home、平台env、凭据或代码仓挂载。
- 实测generic build在此Node的`hashOriginal.toHex`不可用；改用官方legacy构建，没有伪造DOMMatrix/toHex。legacy在任何PDF字节到达前的缺canvas/DOMMatrix/Path2D渲染告警单列为boot摘要，未声称渲染已支持。文件阶段全部console通道（含info）有界记录摘要，任一文档诊断整本拒；不输出诊断原文。唯一smoke诊断程序只在匹配精确自造fixture SHA时运行，不接用户书籍。
- 普通未嵌入标准字体引起真实替代字体Type/SubType诊断，被原样拒绝；最终合成正例嵌入依赖包许可的固定Type1C字体，`LICENSE_FOXIT`及字体指纹跟随本地fixture，rootfs同时保PDF.js及字体许可。这里只有ASCII合成证据，未证明中文长书/复杂字体/版式或PDF原空白逐字。提取结果只能称PDF.js重建文本。

## 为什么普通入口继续阻断

helper按已识别的encryption/metadata/JS/表单/附件/outline/openAction/layer/annotation检查、优化后算子白名单、文本渲染模式/字体检查和保守几何限制生成技术candidate；所有回执固定 `productionEligible:false`，不是可保存preview或用户授权。

保留确定反例：给普通文字样例加入 `/OrafoUnknown << /Uninspected (...) >>` Catalog键，公共API静默忽略，正文与简单样例完全相同，且无文档诊断。**这不是拒绝通过，而是产品资格失败的实证**。自动断言器将“反例被证实”当技术研究通过，明确不当PDF产品准入通过。

PDF.js `getOperatorList`为优化后的算子列表；`stopAtErrors`不保证原始未知命令或未知结构均失败。逐页`getAnnotations({intent:'any'})`可抓本样例隐藏注释，但公共API仍不能证明未识别的注释/对象/字体结构均被保留；`getTextContent`的空白/布局规则也不等于原PDF逐字语义。[固定版本evaluator源码](https://github.com/mozilla/pdf.js/blob/v6.4.299/src/core/evaluator.js)的未知Cmd告警后continue、[API源码](https://github.com/mozilla/pdf.js/blob/v6.4.299/src/display/api.js)及[正式发布](https://github.com/mozilla/pdf.js/releases/tag/v6.4.299)支持这些边界。不能用二进制关键字扫描代替raw解析，也不能把“没有diagnostic”当闭合格式证明。

产品下一跳必须先完成有界的raw xref/object/content闭合subset及字体/资源语义（含未知键/操作符、重复/增量xref、对象流/压缩、隐藏/加密等整本拒绝），再落实独立固定生产profile/取消/清理身份与部署前实测。随后才能复用原preview cookie/CSRF双闸、fresh scope、8MiB/1M scalar/3秒、closed页码/Unicode出处、NovelSource blob/CAS/source guard和明确选择/取消/切源/保存UI。此轮没有改这些入口。有效加密/DRM、Type3/复杂字体、真实扫描件与长中文书还没有产品资格实测；PDF/OCR不因此销项。

## 最终实际验证

最终冻结在 `.local/novel-pdf/probe-12-sealed/`，host/Docker CLI与outer process均actual exit0，真实runsc `release-20261012.0` / OCI spec1.2.1；二进制SHA256 `56996c546dbafd5716e1d09e307a131d97eb3b6483c22a1178631751f3e0392f`。官方隔离/cgroup依据见[gVisor介绍](https://gvisor.dev/docs/architecture_guide/intro/)与[固定release cgroup源码](https://github.com/google/gvisor/blob/release-20261012.0/runsc/cgroup/cgroup.go)。源码配置不代替下列实际挑战：

| 项目 | 实际结果 |
| --- | --- |
| PDF样例14份 | 简单文字candidate1；未知Catalog资格反例candidate1；其余12整本拒，无部分preview |
| 拒绝样例 | form、空白/scan-like、隐藏/未知注释、隐藏文字、image、JS、layer、rotation、双栏几何、未知operator、vector path。双栏仅证明本合成坐标例被拒，不能证明任意语义表格/多栏均可识别 |
| 原始未知operator | 捕获真实文档诊断后整本拒；未丢弃异常样本 |
| 运行隔离 | UID65532、空caps、root/input只读、无Shell/home/socket/Windows挂载或平台env；公网TCP及metadata地址均被阻断 |
| 实际硬限 | `memory.max=402653184`、`memory.swap.max=0`、`cpu.max=100000 100000`、`pids.max=64`；8MiB tmp/work、CPU rlimit1秒 |
| CPU忙循环 | 1103.732ms被硬kill，未触wall watchdog |
| 内存分配 | 278.109ms被kill，实际`oom_kill=1`，不是只看退出137猜OOM |
| 显式取消 | 98.978ms，原exact runtime清理/缺席证明，不换身份、不触wall兜底 |
| 独立wall | 2519.305ms触独立watchdog，额外cleanup10.5ms；本场景总<3秒，不冒任意部署均满足HTTP预算 |
| supervisor死亡 | 原监督进程exit137，独立watchdog158.681ms清理，fresh本地runtime缺席证明 |
| 全部终态 | 20个顺序case（14PDF+6资源/engine），另父死挑战1；全部exact runtime缺席，剩余runtime null为空store，未把查询失败当空 |

未启动API/worker、未用55440/其他PG、未启动前端、未调用模型/收费/采用；不涉及实体跨机/内容或用户品质验收。纯CLI工具未改Go/产品Web，故没有伪造全Go/全Web/普通App通过。

9个工具执行源raw与canonical-LF摘要在 `provenance.json` 分列，源清单SHA256 `8f9a2ef3c0e99491196455565234faa4991c522722ba20734b335bf0705e4db5`。rootfs清单SHA256 `550e9dce69c1fc1bc46d8f24dda722deef853db67236a5ae20e5da31430688a1`，执行前后0漂移；最终raw报告SHA256 `50b0fe5c7e4fa57704d2d16a055a557b5973aa9beffb0f9d9d1f3924be8b31c8`。简单合成PDF的实际binarySHA256 `05c0a1174366b281cab634282148da076d8fa2305ceec458c2d841a326606a11`，非用户原件。

## 原失败保留与复跑

`.local/novel-pdf/`保留所有阶段原件，不提交PDF二进制/字体二进制/截图/日志/镜像/数据。早期真实失败包括：runsc空store输出JSON null的harness TypeError；BufferedReader阻塞导致取消未及时观察（原wall结果未冒充取消通过，改有界`os.read`后真实取消通过）；cgroup消亡时ENODEV采样竞态；generic toHex不兼容；固定6.4 API已改iterable而非旧getGroups；console.info未纳入捕获导致旧JSON受污染；未嵌入标准字体实际诊断。每项按实际证据修正，旧结果不覆盖成新green。npm最初错误prefix把根包记为本机依赖，已在干净自有scratch重生成锁，最终无file/extraneous项目依赖，根package/lock未改。

复跑命令与安全前置见[工具README](../../tools/novel-pdf-probe/README.md)。新证据目录必须尚不存在且在本树`.local`；脚本会核exact owner/namespace/无bind/无端口后才启动新outer容器，结束删除该精确容器，保留私有证据。不要重启旧launcher、API、worker或沿本工具假称共享部署。root负责后续取舍、中央状态与统一主线提交；本checkpoint按显式工具/交接路径正常提交，不推master。
