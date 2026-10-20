# 个人智能体真实执行链复验

`e2e/personal-agent.spec.ts` 是显式启用的五项验收。没有 `ORAFO_PERSONAL_AGENT_E2E_API_URL` 时全部跳过，普通 `npm run e2e` 继续使用原测试档 API 8791。启用后实际请求独立 Go API 8792、PostgreSQL、Temporal worker 和 HTTP 供应商夹具 8808；浏览器不伪造运行结果。

以下命令在仓库根目录的 PowerShell 执行。需要 Node、Go、Docker Desktop 和 Playwright Edge。所有供应商凭据都是固定测试字符串 `personal-agent-test-only`；不需要商业模型密钥。文字模型配置为已有公开单价的 `MiniMax-M3`，图片为 `image-01`，实际端点仍只指向本机夹具。不能用未定价的 `mock-text`，也不能为测试绕过真实价格、余额或速率门禁。已有服务的端口或容器不能覆盖、杀掉或拿来清库。

## 1. 准备专用数据库和命名空间

先保持项目正常测试基础设施运行（已有时复用；缺少时另开终端执行 `npm run dev:test`）。它提供前端 5174 和本机 Temporal 7240，个人验收不使用其 API 8791 或供应商 8799。确认 8792、8808 空闲；5174 必须是本工程前端。若 55440 或下列容器已存在，先核实它确属这次个人验收，再复用，不能重新创建覆盖。

仅首次创建独立 PostgreSQL。以下检查遇到已有资源会停止：

```powershell
if (Get-NetTCPConnection -State Listen -LocalPort 55440 -ErrorAction SilentlyContinue) { throw '55440 已占用，请核对原验收容器。' }
if (docker ps -a --filter 'name=^orafo-personal-memory-test-20261018$' --format '{{.Names}}') { throw '专用容器已存在，请核对后复用。' }
docker run -d --name orafo-personal-memory-test-20261018 --tmpfs /var/lib/postgresql -p 127.0.0.1:55440:5432 -e POSTGRES_USER=orafo -e POSTGRES_DB=orafo_personal_rebuild -e POSTGRES_HOST_AUTH_METHOD=trust postgres:18.6-alpine@sha256:d3e1620b530c944afa6e887d22eb899824da68e19c52024bf98f5220c88a65b2
docker exec orafo-personal-memory-test-20261018 pg_isready -U orafo -d orafo_personal_rebuild
```

`pg_isready` 成功后继续。独立 namespace 只在不存在时创建：

```powershell
docker exec orafo-v1-temporal-1 temporal operator namespace describe orafo-personal-rebuild-20261018 --address 127.0.0.1:7233
if ($LASTEXITCODE -ne 0) { docker exec orafo-v1-temporal-1 temporal operator namespace create orafo-personal-rebuild-20261018 --address 127.0.0.1:7233 }
```

## 2. 启动夹具和独立 API / worker

如果这套专属 API、worker、夹具和前端已经启动，先核对 8792 的 `/health/ready`、对应 worker 的就绪日志、专用数据库和 namespace，再直接进入第 3 步，不重复运行启动脚本。记录实际启动回执的路径；清理时使用那份回执，不能按目录名猜 PID。

另开一个终端运行供应商夹具，保持运行：

```powershell
if (Get-NetTCPConnection -State Listen -LocalPort 8808 -ErrorAction SilentlyContinue) { throw '8808 已占用，先核对原夹具。' }
node scripts/mock-personal-agent.mjs
```

在根目录启动专用 API / worker：

```powershell
powershell.exe -NoProfile -ExecutionPolicy Bypass -File scripts/start-personal-agent-e2e.ps1
```

脚本复用已验证启动配置，检查端口、实际夹具、专用数据库和 namespace；缺依赖或 8792 已占用时明确报错。它不读取本机模型配置，不启动、停止或覆盖其它服务，只编译到 `backend/.bin/personal-agent-e2e` 并启动自己的 API / worker。启动后最多等待 60 秒，要求 `/health/ready` 返回 200、worker 日志出现 `ORAFO durable creative worker ready`，且两个原进程仍存活，满足后才报告就绪。失败会报告精确 PID、stdout/stderr 日志和回执路径，不自动杀进程。日志和 PID 在该目录的 `processes.json`；API 首次启动自动执行迁移。

## 3. 显式运行

```powershell
$env:ORAFO_PERSONAL_AGENT_E2E_API_URL = 'http://127.0.0.1:8792'
$env:ORAFO_PERSONAL_AGENT_E2E_MOCK_URL = 'http://127.0.0.1:8808'
node node_modules/@playwright/test/cli.js test -c e2e/playwright.config.ts personal-agent.spec.ts --grep '工作室两轮|真实记忆' --reporter=line
```

测试自行注册或登录专用数据库里的 `测试工作室` / `orafo-test-pass`，创建自己的项目，不改共享样例。五项覆盖首页两轮工具续跑和刷新、记忆更正及退出策略、图片确认和原子任务暂停继续、自然记忆审阅、原运行暂停继续与停止。图片候选必须真实解码、文件返回 200 且未采用。手机按 390/320 宽检查边界和 44px 触控。

新账号默认为未订阅，真实限制为每个 UTC 十分钟固定窗口最多新受理 10 次生成，工具续跑的模型步骤也计数。上面两组会用满一窗。等实际时间进入下一个 UTC 十分钟窗口（例如 10:30 UTC）后，再运行余下三组；保留两批报告并按五个测试名称去重。也可为各组准备独立数据库、账号和 API/worker。不得修改时钟、计数表或原失败运行来凑通过。

```powershell
node node_modules/@playwright/test/cli.js test -c e2e/playwright.config.ts personal-agent.spec.ts --grep '真实图片|自然语言|真实多步' --reporter=line
```

需要单批跑五项时，可像下面 CLI 前提一样，**事先明确**用现有官方 `--configure-developer-membership` 为本轮个人验收专用库的测试账号建立 Yuhua 开发夹具。核对真实 `/billing` 容量足够后以 `ORAFO_PROFILE=test` 提供服务，命令去掉 `--grep`。保留未订阅档的合法拒绝证据与显式配置前后容量，不把这一测试前提写成免费账号也能连续完成整套，不能用于共享库或真实付款。

### 可选：CLI / MCP 两项 live 条件测试

`packages/cli/test/live.test.mjs` 与 `mcp-live.test.mjs` 需显式 `ORAFO_CLI_LIVE=1`，固定访问独立 API 8791 和 HTTP 夹具 8799；文字模型同样为 `MiniMax-M3`。不要直接复用别人的 8791、主数据库或商业供应商配置。先在自己的新数据库完成测试账号 setup，并为 CLI API/worker 指定自己的 Temporal namespace 和数据目录。

CLI 原例需签发 read/write 两把 token。未订阅档 tokens=0，必须先建立明确的测试会员前提。可在**仅指向本轮 CLI 专用库**的子终端中设置 `DATABASE_URL`、`ORAFO_PROFILE=dev`、`ORAFO_DEV_MEMBERSHIP_USER=测试工作室` 和对应迁移目录，执行自己编译的 `api.exe --configure-developer-membership`。这是现有显式开发夹具，不改价目，也没有真实付款。核对 `/api/v1/billing` 返回 `yuhua`、允许 write token 后，再以 `ORAFO_PROFILE=test` 启动独立服务。普通测试和业务启动不得偷偷配置此权益；个人五流程继续使用自己的原账号档位。

```powershell
$env:ORAFO_CLI_LIVE = '1'
node --test --test-concurrency=1 packages/cli/test/live.test.mjs packages/cli/test/mcp-live.test.mjs
Remove-Item Env:ORAFO_CLI_LIVE
```

需要冻结前端时，先 `npm run build`，将完整 `web/dist` 复制到专用目录，再设置 `ORAFO_E2E_DIST_DIR` 为该目录的绝对路径。2026-10-18 已验收记录为 `evidence/personal-agent-rework-20261018/playwright-final-v7/manifest.json`（五项全过）和 `playwright-final-v8-image/manifest.json`（最终图片增量）；这不代表当前并行模块全量测试通过。

新一轮验收可设置 `ORAFO_PERSONAL_AGENT_E2E_EVIDENCE_DIR` 为独立绝对目录，截图和请求核对记录写入该处；Playwright 的结果目录另用 `--output` 指定，保留历史失败和旧通过记录。

## 4. 停止本次独立进程

读取启动回执并核对可执行文件后，才停止对应 PID，避免 PID 被其它进程复用：

```powershell
$agentReceiptPath = 'backend/.bin/personal-agent-e2e/processes.json' # 复用环境时改为实际启动回执路径
$agentReceipt = Get-Content -LiteralPath $agentReceiptPath -Raw | ConvertFrom-Json
foreach ($agentKind in @('api', 'worker')) {
  $agentProcessId = $agentReceipt.$agentKind
  if (-not $agentProcessId) { continue }
  $agentProcess = Get-CimInstance Win32_Process -Filter "ProcessId=$agentProcessId"
  if (-not $agentProcess) { continue }
  $agentExpected = Join-Path $agentReceipt.binaryDir "$agentKind.exe"
  if ($agentProcess.ExecutablePath -ne $agentExpected) { throw 'PID 已变化，停止操作已中止。' }
  Stop-Process -Id $agentProcessId
}
Remove-Item Env:ORAFO_PERSONAL_AGENT_E2E_API_URL -ErrorAction SilentlyContinue
Remove-Item Env:ORAFO_PERSONAL_AGENT_E2E_MOCK_URL -ErrorAction SilentlyContinue
Remove-Item Env:ORAFO_PERSONAL_AGENT_E2E_BASE_URL -ErrorAction SilentlyContinue
Remove-Item Env:ORAFO_PERSONAL_AGENT_E2E_EVIDENCE_DIR -ErrorAction SilentlyContinue
Remove-Item Env:ORAFO_E2E_DIST_DIR -ErrorAction SilentlyContinue
```

供应商夹具在它自己的终端用 Ctrl+C 退出。专用数据库使用 tmpfs，容器停止后数据不保留；需要保留失败审计时继续保留容器。不要停止共享开发服务或删除共享 namespace。
