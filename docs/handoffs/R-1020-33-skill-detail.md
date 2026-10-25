# R-1020-33 Skill 详情 manual 路径补验

2026-10-25（Asia/Singapore）。沿总交接第17项补旧 Skill 详情缺验；原第七版视觉仍待用户评阅。本批独立树 `codex/skill-manual-acceptance-20261025`，基线 `d3702072`；原共享目录、六账、生成合同、服务和用户数据均未操作。

## 现行行为与修复

- 普通旧 Skill 的“创建项目并使用”沿原 `store.create` 保存工程及准备草稿，随后在 `manual` 分支返回；不进入 poster/film 自动规划。对白、角色、导演三项已有工程技能和商品方法保持原入口。
- 旧创建只有临时随机 Idempotency-Key。新增按当前工作室/本人隔离的一份待核对记录，先成功保存原 operationId、Skill、完整原输入/请求及样式/比例/复刻范围，再发送原创建；POST 绑定当前 actor/workspace。保存失败不发送。成功后核原 project-creation receipt 才清记录；丢响应/刷新后按钮明确改为“查询原创建并打开”，只 GET 原 ID，404/超时/错回执保留原记录，改 Skill/原文/范围拒绝，不换 ID、不重新 POST。成功查询后明确打开当前原工程，不继续旧准备或规划，也不覆盖后来编辑。
- 600 限制按 Unicode code point 计数。浏览器整段输入或原生粘贴超限时保留完整原输入并拒绝创建；不通过 maxlength 截成半个字符。原指令与需求合计4000字符保护保持。未保存首页要求和本机图片保留，普通 Skill 不隐式携带首页图片上传。
- 页面、原 store、账户/工作室与会话代际在等待后复核。真实反例曾证明：仅在整体 store.create 返回后检查页面，会在离开 Skill 后继续写准备草稿。现在原 POST 等待后、快照后和每条准备命令前均核当前页面；离开后不继续写入或补 archive。原创建 ID 保留，可回原 Skill 明确查询。账号切换晚回执不进入 B、不清 A 原待核对记录或 B 草稿。

## 实际验证

| 范围 | 本轮结果 |
| --- | --- |
| 真实 PG + 原 HTTP handler | `TestSkillManualHTTPCreateStopsAndRecoversOriginalOperation` 两场景及原 project-creation HTTP 回归：3顶层/13子例，共16 PASS，0 FAIL/SKIP，15.929秒。新专用 schema 中真实 POST 创建、丢成功响应、原 key GET/刷新/重放、改原请求409；仅1个工程/1条 project.create，Run/attempt/billing_holds/provider_usage/Take/Asset/采用均0，完整600 Unicode要求持久读回。未启动独立API/worker或供应商 |
| 真实普通 App 静态 HTTP | 最终8 PASS，0 skip/retry/flaky，15.236273秒，runner exit0。故事短片在1280/390/320从真实页面建工程、600/601字保护、首页未发送文字/本机图片保持、打开与刷新原工程；每宽仅1次 project-create与24条明确准备草稿写。unknown刷新只GET、404不重建、200打开原工程且0准备命令；A→B晚回执、同账号离开页面后的晚回执、对白已有工程只打开均通过。已知允许HTTP逐条响应，未知API/命令仍 abort；无runtime/quote/采用/上传写入 |
| 原生复制与粘贴 | 独立 headless Edge 临时context，点击复制已成功写入本次已知指令后才读剪贴板；完整指令与原文两模式均核全文。Windows原生剪贴板将LF转CRLF，严格匹配这一平台换行形式，其余字符逐字相同；原文DOM严格等于原LF字符串，不冒称剪贴板UTF-8字节与LF源相同。再原生Ctrl+V粘入本轮已复制的已知长指令，超600保全文并拒绝，0写入；未读取用户原有剪贴板或操作用户Chrome |
| 相关源码回归 | 6文件114 PASS，包含新journal/key/Unicode、原store和Markdown；整仓Web类型检查、test模式Vite2722模块构建通过。三宽实际截图均已目视，页面无横溢；截图和专项不当用户视觉认可 |

PG回执 `.local/skill-manual/http-pg-ready.jsonl` SHA256 `c3cfcea08e2ad543b31f0ec6af040226f3a6002d8e4da20026403b4f194aae3e`；UI `.local/skill-manual/results.json` SHA256 `526426658ab7a5ba9ffc33ce6b6edadd3d394c3bca1a41336fa0742899695adf`。其他原件见同目录的 unit-regression/type-final/build-final/ui-proof-final 日志及三宽截图、逐项HTTP ledger。证据均只在本机，不随Git。

实质修复前回执保留：`unicode-before.log` 的601 Unicode未拒、`key-before.log` 的原key被随机替换、`page-scope-before.log` 的离开后继续准备写入。夹具首轮误类名、漏relation.create/board.move以及假定切账号会自动回首页，均保原失败报告/trace后只修精确夹具；复制首轮发现Windows CRLF差异，保原差异，不以trim或空白折叠掩盖。PG首轮在容器未ready时57P03，保 `http-pg.jsonl`，确认ready后才算实际通过。

## 接续与边界

自有55442精确容器 `a02019694a57` 的测试 schema 最终0且已停止；独立5296 preview已退出，无监听。无迁移、报价批准、真实收费、模型/媒体质量、自动采用或共享部署。三项已接Runtime的真实质量沿R-1023-10原回执，本批仅验证已有工程入口不自动派发，不替它们复验商业模型。

复验：从本提交 `npm run typecheck`；`npm exec -w orafo-web -- vitest run lib/orafo/skill-content.test.ts lib/orafo/projects-manual-key.test.ts lib/orafo/skill-manual-project.test.ts lib/orafo/store.test.ts lib/orafo/markdown.test.ts lib/orafo/markdown-integration.test.ts`；以独立测试PG的 `ORAFO_TEST_DATABASE_URL` 运行 `go test -work -p 1 -parallel 1 ./internal/httpapi -run '^(TestSkillManualHTTP|TestProjectCreationHTTP)' -count=1 -json`。页面先以test模式、禁自动登录、API target `http://127.0.0.1:1` 构建到 `.local/skill-manual/dist`，再运行 `npm exec -- playwright test -c e2e/skill-manual.config.ts`；5296须先空闲。根负责整合六账、统一合同、提交推送与后续共享部署证据。
