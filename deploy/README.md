# 部署

当前工程有两套互不替代的运行方式。

## 本机工作室

`deploy/compose.dev.yaml` 只启动 PostgreSQL 18 和 Temporal。API、worker 和网页在宿主里跑：

```text
npm run setup:env
npm run dev
```

界面是 `http://localhost:5173`，接口是 `http://127.0.0.1:8790`。测试档用 `npm run dev:test`，数据库名换成 `orafo_test`，接口在 8791，网页在 5174。

生产环境若由反向代理终止 TLS，宿主上的 API 进程必须设置 `ORAFO_COOKIE_SECURE=true`（本机 compose 仅起 PostgreSQL/Temporal，不代填该变量；也不要根据客户端 `X-Forwarded-Proto` 推断）。

数据库只监听 `127.0.0.1:55432`，队列只监听 `127.0.0.1:7240`。PostgreSQL 18 的数据卷挂在 `/var/lib/postgresql`。素材文件在 `backend/.data/assets`，由 `ORAFO_DATA_DIR` 指向；没有配置 `ORAFO_S3_ENDPOINT` 时不使用对象存储。

`node scripts/check-deploy.mjs` 会在 `npm run dev` 之前检查这份编排、镜像摘要和迁移文件名。它不启动容器。

## 迁移

API 和 worker 启动时按文件名顺序执行 `backend/migrations`。版本是完整文件名，所以 `005` 和 `006` 可以各有两份。

已经执行过的文件会记下内容校验。第一次遇到旧记录时，只补记当前文件的校验，不重新执行。之后文件内容若和记录不一致，启动停住，后面的迁移也不再执行。要改结构就新增下一号文件。换行符差异不算内容变化。

## 沙箱

媒体检查是另一套 Linux 服务，不进上面的编排。生产启动、证书和升级顺序见 `deploy/sandbox/README.md`。`start_service.py` 只用于本机回环测试。

## 不在这套入口里

2026-09 的 `orafo-studio` 全容器验收记录在 `docs/studio/deployment-acceptance.md`。那次使用的 `deploy/compose.yaml` 和后端、网页镜像文件不在当前目录。不要按那份记录寻找现在的启动入口，也不要把它当成公网部署说明。
