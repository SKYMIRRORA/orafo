# R-1021-09 / R-1024-03：最后 CLI ACL 增量验收

本记录接续 [完整组合验收](R-1021-09-final-security-combination-20261026.md)（独立文档提交 `94e4f88639f8cb6c77e8f8d1630fc58bb8816c48`），明确分开两个真实验证阶段。没有重复前端/Go/页面调用，没有把旧产物改标签冒充新提交的重新构建。

## 输入差异与承接依据

- 完整阶段：`cd83404525703785efbe1f3808b7d9e029405152`，已经实际完成完整 npm test、类型/构建、33 交付脚本、同包 6 WebMCP/8 R38 及 17 音频组件检查，计数和原 skip 见前文档。
- 最后增量：`b71cc847cea724276261a0bdd384c62e324b8479`，Git tree=`17541ae99f0adc69642f5548c0df6aa2a53edfa0`。
- 实际在自有 `final-web-security-combination-20261026/orafo` 干净工作树切新分支 `codex/final-cli-acl-increment-20261026` 到固定 b71；原完整报告提交及 ignored 证据全部保留。
- 对 `backend/`、`web/`、`scripts/`、`e2e/`、`packages/`、根 manifest/lock 与 `.github/workflows/` 比较，业务差异**恰为两路径**：`packages/cli/src/intent-store.mjs`、`packages/cli/test/intent-store.test.mjs`，46 行新增、1 行删除。除此之外的改动是 film/集中记录与投影。
- 两阶段实际 checkout 的 4122 文件 raw 清单再次逐项比较，也只有上述两文件变化，不仅比较祖先关系或文件名。新阶段运行前后 HEAD/tree/全部 4122 文件均不变，raw 输入摘要=`157da6dce1e26857225a574a7400fcd8b3409951acd32d7054975c60103fdc3c`。

前端、Go、脚本、E2E、构建输入与依赖无新差异，因此保留 cd834 的相同源码验证，只补完整 CLI。前端实际受测包仍是 cd834 构建、摘要 `c63cf2c7acac6182aa4b012272d311cc6c030c086cf32c4d7f7e23e0f76697ef`；其嵌入提交元数据也属于 cd834，**不是 b71 重新打包或新页面实测**。后续纯文档承接须继续核业务源零差异。

## ACL 补丁与实际回归

新补丁在 Windows 新建临时 intent、原进程锁及过期锁回收 claim 文件仍为空时，固定当前用户 owner 与受保护 ACL；写入前后都核同一普通单链接文件的 dev/ino/size，随后才写原内容。原 intent/request/run 身份、进程锁/unknown 查询和不自动重派协议没有换成新账本。

新增原生 `GetAccessControl` 断言在本机 Windows 上实际执行，核发布记录和 Run 索引当前用户 owner、继承保护及允许主体；合法进程锁 fixture 也在写 token 前沿原已核记录复制合法 ACL。该补丁加强原有用例，未新增顶层测试编号，未为通过降低断言或修改源。

| 项目 | 最后 b71 的实际结果 |
| --- | --- |
| 命令 | `npm run test:cli`，完整 CLI 一次；由同一 Node 安装的 npm CLI、明确本树 cwd/源码执行 |
| 计数 | 347 顶层，含子例总 372；**368 PASS / 0 FAIL / 4 原 SKIP** |
| 时间与退出 | 97.672 秒，exit 0 |
| 原 skip 1–2 | dangling output symlink、公开权限/符号链接 session 文件的原 Windows 平台限制；不是新增 Windows ACL 断言跳过 |
| 原 skip 3–4 | live CLI、live MCP 两项；本轮明确未启用 |
| 环境 | Node 22.22.2，同一新锁 SHA256=`5c3eed0b43b9c07786c011fd58409be81512c8d8ee328868523879440f85fa1a`；沿完整阶段已核依赖布局，没有安装/换版 |

显式 `ORAFO_CLI_LIVE=0`、`NOVEL_LOCAL_CONTRACT=0`、`ORAFO_TRACE_HTTP_REAL=0`、`ORAFO_DEV_AUTO_LOGIN=false`、API target=`http://127.0.0.1:1`，商业/provider-key 外部值不沿用。完整 CLI 包含实际新增 ACL 断言，以及原多进程锁、读后恢复、丢响应/畸形写回执保 unknown 和不自动重放等用例；原 live/平台限制如实保留，没有使用共享账号、原运行库或商业供应商。

## 原始证据与边界

证据目录：本树 ignored `.local/final-cli-acl-increment-20261026/`。`cli-receipt.json` 固定本树 cwd、实际 npm CLI 参数、开始/结束、退出码及关闭开关；`source-delta.json` 记录两阶段范围和两文件 canonical blob；`seal-before.json` 与 `seal-after.json` 完全相同。所有 CLI 测试进程已退出，未启动共享 Vite/API/worker/数据库或操作原 unknown/费用/采用数据。本文是 CLI 隔离验收，不当真实生产写入或共享部署回执。

| 文件 | SHA256 |
| --- | --- |
| `cli.log` | `ff1c84b72268b2dfcf7d1963ab5cf24887dc5f2b24313f7e2b369fad7b61ba1d` |
| `cli-receipt.json` | `c37c6bf576bd8163e993b908cc8a6c8b0fa527b25652e17570dde1eb5c5fd1f4` |
| `source-delta.json` | `5e200e2b3589283f53d05ab3e76573b54fde7debc80c4bb06bea8198f68699df` |
| `seal-before.json` / `seal-after.json` | `dc1a9f4de60b5b6aae3c3b315b3e95ed4fe0d1b314102dd24625a84930a8dd67` |

两阶段 CLI 均为 368 PASS/4 原 skip，不能叠加成新的通过总数；b71 以本次 97.672 秒结果为当前 CLI 回执，其余沿零源差异承接前阶段。日志/媒体/依赖仍不随 Git 传输，跨机收到本文不等于已取得原始产物或已部署。
