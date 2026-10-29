# 部署

当前工程有两套互不替代的运行方式。

## 本机工作室

`deploy/compose.dev.yaml` 只启动 PostgreSQL 18 和 Temporal。API、worker 和网页在宿主里跑：

```text
cp backend/.env.example backend/.env.local
npm run setup:env
npm run dev
```

`backend/.env.example` 是可提交的启动示例。复制后本机可试 `DEMO-GIFT`（1000 点、30 天）和 `DEMO-WEEK`（500 点、7 天），支持邮箱是 `support@example.invalid`，商务邮箱是 `business@example.invalid`。这两个地址不会真正发信。支付地址和 webhook 密钥保持空白，不假装已接通支付。共享或生产部署前清空示例兑换码，或换成自己的目录。`npm run setup:env` 在没有 `backend/.env.local` 时按示例生成，并把数据库密码换成随机值；文件已存在时只补缺项，不覆盖已有值。可选供应商、存储、本机媒体和沙箱在 `backend/envs/*.env.example`，需要时复制成同目录的 `*.env`。供应商用量仍以对方回报为准，未回报保持未知。`backend/.env.local` 覆盖这些分文件里的同名变量。Go 程序不自己读文件。

界面是 `http://localhost:5173`，接口是 `http://127.0.0.1:8790`。测试档用 `npm run dev:test`，数据库名换成 `orafo_test`，接口在 8791，网页在 5174。

生产环境若由反向代理终止 TLS，宿主上的 API 进程必须设置 `ORAFO_COOKIE_SECURE=true`（本机 compose 仅起 PostgreSQL/Temporal，不代填该变量；也不要根据客户端 `X-Forwarded-Proto` 推断）。

数据库只监听 `127.0.0.1:55432`，队列只监听 `127.0.0.1:7240`。PostgreSQL 18 的数据卷挂在 `/var/lib/postgresql`。素材文件在 `backend/.data/assets`，由 `ORAFO_DATA_DIR` 指向；没有配置 `ORAFO_S3_ENDPOINT` 时不使用对象存储。

`node scripts/check-deploy.mjs` 会在 `npm run dev` 之前检查这份编排、镜像摘要和迁移文件名。它不启动容器。

## 邮箱与手机登录配置

可填写的配置片段在 [backend/auth-login.env.example](../backend/auth-login.env.example)，所有实际赋值为空，示例放在注释中。已有 `backend/.env.local` 时，先运行 `npm run setup:auth-env`，只补缺失的空配置项，再私下填写；已有密码、数据库、模型配置和主动留空项均保留。不要用示例替换整份本机配置；填写配置不会启用渠道，两个数据库开关默认关闭，由产品管理员在“开发者中心 → 参数台 → 管理员登录设置”分别保存。

普通 `npm run dev` 把 `.env.local` 解析后注入 API，文件值覆盖同名 shell 变量；直接运行 Go/API 二进制必须由进程管理器注入环境。固定运行控制器会转交已审监督器，须由原维护窗口更新实际运行配置，不能以修改 `.env.local` 代替部署。`dev:test` 会清除最终子进程环境中的验证码发送配置，避免继承真实外发渠道。详细加载、密钥轮换、加密端口和短信转发响应合同见[登录设计与配置](../docs/design/2026-10-26-email-phone-login.md#配置示例与加载路径)。

合成验收运行 `npm run test:auth-synthetic`，使用本轮独占 Docker 数据库和本地 TLS 邮件/HTTPS 短信接收器，不需要正式发送凭据；报告留在被忽略的 `.local/auth-synthetic/`。它不会更新主台服务，也不证明真实邮箱或短信到达，运行前置条件和浏览器模式见同一设计文档。

## 迁移

生产环境把 schema 变更当成独立步骤：先在发布机或迁移 Job 里运行 `go run ./cmd/migrate`（或编译后的 `migrate` 二进制，工作目录能读到 `backend/migrations`，或设置 `ORAFO_MIGRATIONS_DIR`），再启动 API / worker。API 与 worker **默认不再执行迁移**，启动时只读核对目录中每个完整迁移文件的账本与内容证明；最高号相同不能代替完整性。缺项、缺校验和、内容不符或未知账本项均拒绝启动，并要求先由操作者显式核对迁移。只接受代码中固定的已知别名与发布校验和证明，不按数字前缀猜别名，不在启动检查中补账或执行 SQL。

本机 `npm run dev` 会在拉起 API / worker 之前先跑一次 `migrate`。若单独启动二进制、又想保留旧的“启动时自动迁移”，可显式设置 `ORAFO_AUTO_MIGRATE=true`（仅建议本机/开发；生产应保持未设置或 `false`）。

版本仍是完整文件名，所以历史上的 `005` / `006` 等同号文件可以各有两份。已经执行过的文件会记下内容校验；第一次遇到旧记录时只补记当前校验。之后文件内容若和记录不一致，迁移停住。要改结构就新增下一号文件。换行符差异不算内容变化。

Temporal 仍由 `deploy/compose.dev.yaml` 里的 `temporalio/auto-setup` 自行初始化其元数据库；本约定只覆盖 ORAFO 的 `schema_migrations`，不改 Temporal 启动方式。

## 沙箱

媒体检查是另一套 Linux 服务，不进上面的编排。生产启动、证书和升级顺序见 `deploy/sandbox/README.md`。`start_service.py` 只用于本机回环测试。

## 不在这套入口里

2026-09 的 `orafo-studio` 全容器验收记录在 `docs/studio/deployment-acceptance.md`。那次使用的 `deploy/compose.yaml` 和后端、网页镜像文件不在当前目录。不要按那份记录寻找现在的启动入口，也不要把它当成公网部署说明。
