# R-1026-06：交付代理写请求前重核 API 身份

本记录承接 [R-1026-05 / R-1026-06 页面与交付交接](../handoffs/R-1026-05-ui-and-main-delivery.md)，只证明本任务隔离 HTTP 环境的修复和脚本回归。没有启动或改动共享静态服务、Vite、API、worker 或数据库，不把本轮提交当作部署。

## 源码与实际缺陷

- 独立树：`C:/Users/qianye/.codex/worktrees/frontend-delivery-fresh-mutation-20261026/orafo`。
- 分支：`codex/frontend-delivery-fresh-mutation-20261026`，起点 `9f327e8f36cdadac6ac5f1009222c661e698512b`。
- 修复提交：`ac976ec3b42755951f84a133238466152ca8bc5b`。仅改 `scripts/lib/frontend-delivery.mjs` 与 `scripts/frontend-delivery.test.mjs`，没有改 App、UUID、时间线、合同、依赖或原 live-source 源更新协议。
- 审计时 `createDeliveryServer` 默认 `identityCacheMs=1000`，API 请求也共用该缓存；原身份变化用例显式设置 `identityCacheMs: 0`，没有覆盖实际 CLI 默认构造。若刚核过身份后原端口换成另一 API 身份，下一秒内 POST 会跳过身份读取并真实转发。
- 新默认配置真实 HTTP 用例先复现红：应为 503，实际返回 **201**；exit=1、1 FAIL，耗时 195.907 ms，未删原红日志。

## 最窄修复与恢复语义

GET/HEAD 保留原有有界缓存和共享在途读取，静态内容哈希/旧 assets/发布指针、路径/来源限制保持。其他方法在进入代理或开发登录中间件前，各自发起新的 `/health/version` 读取；不会借用缓存，也不会借用该请求到达之前已经在跑的读取检查。身份变化或读取不可用即返回原错误，原业务请求 **0 转发**。

没有增加任何重试、自动重放、改 ID、取消或后端写入。代理仍逐字保留业务 body、`X-Request-ID`、Cookie 和 CSRF，沿原方法/路径发送一次。若上游收到写入后丢响应，代理返回 `502 API_PROXY_UNAVAILABLE`；这个响应不能推断原业务未写入，调用方仍须沿原命令/Run 身份查询，不可据此自动创建替代请求。

健康身份读取与后续 API 写入属于两个 HTTP 请求，本修复消除缓存及旧在途检查造成的窗口，不声明两者构成跨进程原子事务。实际后端仍须核原命令 ID、权限、范围、版本和 CAS；`/health/version` 现有版本/迁移字段也不是数据库内容或跨库迁移凭证。

## 新增真实 HTTP 验证

三个新增用例均使用 Node 原生 HTTP 上游和前端代理、任务临时发布目录及回环动态端口，没有 mock HTTP 转发或接共享账号/库：

1. **默认缓存下变身份/读取失败**：只在测试里固定 `Date.now`，使请求确定处于生产默认 1 秒窗口；HTTP、超时、上游仍真实。先核普通 GET 命中有界缓存；改变迁移身份后 POST 为 503、0 转发；恢复原身份但健康读取 503 时继续 0 转发；人工再次提交才精确转发原 body 一次。
2. **旧在途检查不能授权新写入**：让一个已过缓存期的 GET 身份检查真实挂起并固定其旧响应；改变上游身份后再到达的 POST 独立重核并立即拒绝，0 mutation。随后释放原只读检查；未把一份旧响应冒充新请求的检查。
3. **丢失写入响应仍沿原 ID 恢复**：上游记录原 POST 后主动断开响应；前端 502，`X-Request-ID` 与命令 body 保持，只出现一次 POST。随后显式 GET 同一 command ID 返回原记录，写入数量仍为 1。该用例是实际 HTTP 代理协议验证，不冒充真实 ORAFO PostgreSQL 业务落库验收。

## 结果、命令与计数

运行环境 Node `22.22.2`。全部脚本仅依赖 Node 内置模块，不安装或连接其他工作树依赖。未运行尚未冻结的完整 Web/UI 大套；待主代理最终组合冻结后另验。

| 检查 | 结果 | 本机 ignored 证据（相对 `.local/frontend-delivery-fresh-mutation/`） |
| --- | --- | --- |
| 修前默认构造真实 HTTP | 0 PASS / 1 FAIL，exit 1；201 与预期 503 不同 | `identity-default-red.tap` |
| 修后三个新增 HTTP 专项 | 3 PASS / 0 FAIL / 0 SKIP，280.651 ms，exit 0 | `identity-default-green.tap` |
| 两份交付/源更新脚本全组 | **28 PASS / 0 FAIL / 0 SKIP**，1195.181 ms，exit 0 | `delivery-live-final.tap` |
| `git diff --check`、按路径暂存与 `data:home:check` | PASS；无运行数据/媒体/临时发布目录入暂存 | 提交回执 |

全组 28 = 交付脚本 20（原 17 + 新 3）+ live-source 原 8；原合计 25 保持。新专项属于这 28 的子集，不相加成 31。原 Cookie/多 Set-Cookie、CSRF、原始 body、同源、私有路径、发布 CAS/唯一锁、旧资源保全、CLI 启动失败端口释放及 live-source 并发回滚/备份检查都在全组内通过。

```text
node --test --test-name-pattern="default identity cache" --test-reporter=tap scripts/frontend-delivery.test.mjs
node --test --test-name-pattern="default identity cache|older in-flight|lost proxied" --test-reporter=tap scripts/frontend-delivery.test.mjs
node --test --test-reporter=tap scripts/frontend-delivery.test.mjs scripts/frontend-live-source.test.mjs
```

原始 TAP 用 Node `spawnSync` 捕获 stdout/stderr 后按 UTF-8 写文件，不通过 PowerShell UTF-16 重定向重新解释。测试均按任务身份关闭自有 HTTP listener/连接，删除自己创建的 `orafo-frontend-delivery-*` 临时目录；最终测试子进程退出 0。没有固定端口或长驻任务服务留存，没有碰另机 unknown、余额、Run/attempt 或采用状态；商业调用为 0。

## 本机证据 SHA256

证据不随 Git 传输；跨电脑可同步本文及源/测试提交，不能把已推文档称为另一端已有原始日志。

| 文件 | SHA256 |
| --- | --- |
| `identity-default-red.tap` | `4eb4427ed9ca9ec4839bd23d23c1b35b59ec5d8afeb5983a8b40a804d207690f` |
| `identity-default-green.tap` | `65347e91fdba96a4b4eed6b811c8ea59190840b4d3c363445b73f5151971fbe9` |
| `delivery-live-final.tap` | `f4658114def7ffdab44a5aaff8ca2e25c101be0d4a5c258c0b803e54eb73af40` |
