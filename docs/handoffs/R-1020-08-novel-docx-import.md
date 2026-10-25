# R-1020-08 第三批：DOCX 主正文纯段落导入

本记录仅覆盖总交接第 12 项的确定性 Word 文本导入增量。2026-10-25 America/Los_Angeles，Codex / models_resume，在独立树 `C:/Users/qianye/.codex/worktrees/unfinished-novel-docx/orafo`，分支 `codex/unfinished-novel-docx-20261025`，基线 `d278aa146f37a85e738005facb4fea29d309a84c`。root 负责集成、中央六账、OpenWolf 与最终合同/TS/CLI 生成，本树未改这些文件。主远程 GitHub，Gitee 仅保留；本提交交给 root 普通合入，未部署共享 API/worker。

## 现行授权与系统位置

用户要求继续完成总交接全部余项，并授权普通开发选择。root 本轮明确批准“第三批 DOCX 纯段落导入”：不新增依赖，不接 PDF/EPUB/OCR/DOC/DOCM 或复杂版式，不启动持久 API/worker，不调用供应商、不新增费用或采用。httptest 与隔离静态普通 App 验证允许；原 8916 自动审批拒绝没有被绕过。

这批入口位于普通工程“故事 → 小说改编 → 原著与章节”。用途是把简单 DOCX 小说转成可核对、随后由用户明确保存的原著文本。输入是当前浏览器明确选择的一个文件、工程/方案/原文稿身份；输出是提取文本和封闭来源元数据。复用原 `parseNovelSource`、章界/Unicode scalar/Pins、原小说 note immutable blob parts + active manifest + CAS；下游原著分析/资料/分集继续读取同一份 `NovelSource`。不建立 Asset、第二正文、原件引用或新存储协议，不修改配额。

原 blob parts 只有 JSON 文本分片、摘要和 manifest，没有 Word 原件/MIME/对象存储下载协议。把二进制塞进 base64 note 会另造协议且不等同已登记原件占用，因此本批明确不做。界面在选文件前说明 DOCX 会发送到**当前 ORAFO 服务**解析（远程部署也可能是远程服务），并显示：**“仅保存提取文本和文件指纹；Word原文件不会入库，请自行保留。”** 原 Word 不可在 ORAFO 下载恢复；用户应自行保留。

## 实现与权威边界

- `backend/internal/novelimport/docx.go` 仅用 stdlib ZIP/XML。逐项实际解压并核 CRC/声明大小，拒路径逃逸、重复/大小写别名、加密、不支持压缩、符号链接、宏/嵌入对象；不解码图片、不落磁盘、不跟随 URL/关系、不渲染 Office。校验 OPC 主文档 content type/关系和 XML 命名空间，禁止 DTD/自定义实体/其他处理指令。
- 仅接受主正文 `word/document.xml` 的纯段落。保留 `w:t` 字符、空白、制表符、显式换行、空段落，段落之间加入两个 LF。字体/样式/链接目标不导入。表格、修订/移动、文本框、绘图、脚注/尾注/批注、字段、自动编号、内容控件、未知可见结构、页眉页脚引用明确拒绝，不交部分文本。
- 输入 8 MiB，提取文本 8 MiB / 1,000,000 Unicode scalar；ZIP 最多 256 项、每项解压 16 MiB、总解压 32 MiB，OPC 两索引各 1 MiB；XML 深度 64/token 600,000，段落 100,000。达到任何限制均失败，不截断。多个维度独立限额，不承诺能同时用满各上限。
- 新 `POST /api/v1/projects/{projectID}/novel-source-preview?branchId=...&scriptId=...` 为 stateless 单 `multipart/form-data` 的 `file`。cookie/CSRF only；认证继续使用原 session 续期。解析前后读取当前会员/工程可编辑状态、当前方案与真实 script/text entity，并在返回前重核原 session。限 8 MiB 文件 + 64 KiB framing，3 秒请求取消预算，原生 HTTP read deadline 终止慢上传；同进程最多两解析，同 actor/workspace 两秒一次，节流表最多 1024 项，重启重置。返回 private,no-store。表/权限不可读不返回空成功。
- `NovelSource.importOrigin` 为严格白名单：`schemaVersion=1`、`format=docx_main_text`、`originalName`、`originalByteLength`、`binarySHA256`、`textSHA256`、`extractorVersion=docx-main-text-v1`、`part=word/document.xml`、`paragraphs[{ordinal,start,end}]`、`originalStored=false`。段落位置是**提取原文**的 Unicode scalar 范围，含空段落，连接间隙恰为两个 LF。没有 XML、base64、URL、Asset/存储 key 或任意 metadata。二进制指纹表示用户原文件；`rawHash` 仍是提取 UTF-8 文本指纹，与原 normalizedHash/BOM/CRLF 语义保持独立。
- 文件 adapter 比对本次实际字节 SHA/大小/原名、原 scope、提取文本 SHA 与完整段落范围；内部 `.txt` 名进入旧 parser，界面显示 Word 原名。保存和持久读回都校验 origin，元数据位于同一 immutable manifest；原 CAS、Pins、章界编辑保留。原 TXT/Markdown/Fountain 继续本机处理。
- 取消、关闭、工程/账号代际/full cache scope 变化后的旧回执不能换预览、清原输入或保存。未知服务身份不发 Word；HTTP 支持 AbortSignal。失败保留已有预览与未保存粘贴材料。预览不自动保存、不运行原著分析/Runtime/模型/报价/采用。保存后的 readback 与本机未保存预览刷新恢复分别验证。

## 合同源（集成人重生）

修改 `backend/internal/httpapi/openapi.go` 的登记，新增 `novel_source_preview_openapi.go`：

| schema | 白名单用途 |
| --- | --- |
| `NovelDocxParagraphOriginV1` | ordinal/start/end 的有界整数 |
| `NovelDocxImportOriginV1` | 上述 10 字段封闭 DOCX origin；originalStored 恒 false |
| `NovelSourcePreviewScopeV1` | projectId/branchId/scriptId |
| `NovelSourcePreviewV1` | schemaVersion/scope/text/origin |

新 preview 是 system/runtime 临时计算，无项目/业务落库；明确保存的 origin 是原 `NovelSource` project-data manifest 的一部分，随原项目协议保存/复制/归档。没有迁移，未用预留 135。最终 `backend/openapi.json`、生成 TS、CLI 与中央数据平面登记由 root 统一重生。

## 实际验证（最终源）

所有证据只在本树 `.local/novel-docx/`，不提交运行数据或原件。

| 验证 | 实际结果与范围 |
| --- | --- |
| Go `-work -json -p 1 -parallel 1`，novelimport/httpapi 精确 `Test(PlainDocx|Docx|NovelDocx|CompleteOpenAPIRegisteredRouteParity)` | **13 顶层 + 74 子例 PASS，0 fail/skip，actual exit 0**。6 parser 顶层覆盖纯段落/空白/emoji/scalar/指纹、恶包/CRC/结构/限额/取消、OPC namespace/external/macro 与 symlink。包含纯 handler、native TCP httptest 慢 body 60ms 继承取消、真实 PG/HTTP 与当前权限反例；registered/documented 均 **795**。 |
| 真 PG / HTTP | 专用新容器 `orafo-unfinished-docx-validation-pg`，`127.0.0.1:55441/orafo_docx_final`，复用已本机镜像 `sha256:77f585114c32fbca283dc835b0596f4e52b51b4c6662d7810b2f4084f60a1873`，512 locks/60 connections；无原卷。核 cookie/CSRF、真实工程/script/text、错误方案/缺失来源、他工作室、当前 viewer、上传期间撤权和原 cookie 前置失效；两次成功预览前后 **15 业务表摘要相同**。原 auth_sessions TouchSession 允许续期，不能称全 DB 0 写。测试 schema 清到 0，其他连接 0。未触 55432/55439/55440。 |
| 前端相关单位 | **5 文件 / 80 tests PASS，actual exit 0**：novel-file-import、novel-source、novel-workflow、novel-page-draft、http。含原 TXT/BOM/CRLF/Pins、DOCX byte/text/hash/闭合来源、不支持/超限 0 POST、AbortSignal、A→B→A/同 actor 新 CSRF/realm 晚回、保存/CAS/改章界/持久 origin 损坏拒绝。 |
| 类型与构建 | 最终 `npm run typecheck` exit 0；Vite mode test / API target `127.0.0.1:1` / 禁自动登录，**2735 模块**构建 exit 0。保留原动态/静态 import 与大 chunk 警告，不当性能或产品质量通过。 |
| 真实普通 App 静态 HTTP | 自有静态端口 **5310**，headless Edge 临时 context，worker1/retry0，**8 tests PASS / 0 skip/flaky/unexpected，actual exit 0**。1280/390/320 选 Word→预览→明确保存两个原 note→刷新相同正文/Word 原名/双指纹；坏文件保预览与粘贴材料；取消、关闭/重开、A→B 已实际读到 B session 后晚回不串；未保存 Word 预览刷新不重传/保存；长原名 320 无横溢。只对预期 preview/原小说 note 命令放行，其他写入拦截，unhandled/pageErrors 为 0；不是实时 API 部署或用户视觉评阅。 |

先前失败保留：初轮 App 用错既有“保存原著与章节”的按钮名、账号切换后错误寻找编辑器外个人中心按钮，以及关闭后夹具重复点被原 script dialog 遮挡的画布卡，均为测试 oracle 修正；长文件名 320 **真实红例**先失败，再窄 CSS 换行修复。传输边界另留 `transport-red.json`：阻塞读取取消曾落 400、multipart/mixed 曾被底层 reader 接受，已修为取消 503 / 仅 form-data；实际 slow-body TCP 单项与最终合选通过。一次新增测试把改章界参数误写 object 被 tsc 检出，改为原数组合同并断言确实增章界版本后单位/tsc 通过。失败不从日志移除、不冒充一遍全绿。

最终日志 SHA256：

| 文件 | SHA256 |
| --- | --- |
| `go-sealed.json` | `aa1085426516518502ed23ecc74975f25cc4a8c994eb70f9962a3724ebc62532` |
| `unit-final.log` | `18d45751c726f0a6dce2d5ac9185e673edabce4edfa3438188defcc362e4eba7` |
| `typecheck-final.log` | `e2fc6b8d03e34c57f6e43281aee4a62f7ed7e5afc12e92a1e133b989f7336633` |
| `build-final.log` | `a38bc889da7578f5cbc1e9a5ad33639c35f35c934cd23c61d043f3cb872aca67` |
| `app-final-green.log` | `5254982cd4d547cfd50fbe79320d9bcb01640bada4c08bd0090da48c4f6d3162` |

## 交付与仍需用户材料的关口

本树显式暂存相关 parser/data/http/OpenAPI source、file adapter/origin/workspace/draft/测试和本交接；没有依赖、迁移、生成合同、central docs 或用户数据。Git diff --check / data:home:check 检查后提交，交付 SHA 由提交回执提供，不在本提交内写自身 SHA。root 统一合并/推送，不能把本树回执当主台已更新。

静态浏览器/服务已退出，5310 无监听。专用 55441 测试 schema 与连接已归零后仅停止本任务容器，保留容器/数据、不删卷。无模型 Run/收费/采用；原 unknown/held/quote 不变。仍未覆盖用户真实长书/Word 导出器多样性、章节材料品质、真实改编内容质量与视觉接受；复杂 Word 必须先人工转换，PDF/EPUB/OCR 明确未接。确定性合成夹具不当真实小说质量验收。
