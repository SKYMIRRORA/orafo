# 素材存储与项目包导入

## SeaweedFS S3

默认部署配置使用 [SeaweedFS 4.47](https://github.com/seaweedfs/seaweedfs/releases/tag/4.47)，镜像固定为 `chrislusf/seaweedfs:4.47@sha256:ce9e796f1fe6f06968f4c04bdaf8f678dad9c8acdfef3d244133d71bfa6bf882`。客户端使用 AWS Signature V4 与 path-style S3。配置文件为 `deploy/storage.yaml`。

先运行 `deploy/storage-init.ps1`。脚本在被 Git 忽略的 `.local/seaweedfs` 创建随机服务凭据 `s3.json` 和 IAM/STS 签名配置 `iam.json`，重复运行保留已有凭据。配置文件包含秘密，只供本地服务使用。创建 `orafo-rebuild-runtime` Docker 网络后，可运行 `docker compose -f deploy/storage.yaml up -d`。S3 只绑定 `127.0.0.1:8339`，容器为 `orafo-rebuild-seaweedfs`，持久卷为 `orafo-rebuild-seaweedfs-data`。

API 与 worker 的配置相同：

| 环境变量 | 值 |
| --- | --- |
| `ORAFO_S3_ENDPOINT` | `http://127.0.0.1:8339`，生产可设可信 HTTPS 地址 |
| `ORAFO_S3_CREDENTIALS_FILE` | `rebuild/.local/seaweedfs/s3.json` 的绝对路径 |
| `ORAFO_S3_BUCKET` | `orafo-assets` |
| `ORAFO_S3_REGION` | `us-east-1` |
| `ORAFO_DATA_DIR` | 已有素材与工作流 spool 的同一绝对目录 |

也可用 `ORAFO_S3_ACCESS_KEY`、`ORAFO_S3_SECRET_KEY` 提供凭据；文件配置优先。未设置 endpoint 时使用本地文件模式。对象存储地址只能由可信服务配置提供，上传接口不接受远程 URL。

单机卷数量上限配置为 128，未启用磁盘预分配。SeaweedFS 默认按桶建立 collection 并申请多个可写卷，最初的 8 卷配置在新增恢复桶时会耗尽；实际演练已发现并纠正此配置。磁盘容量和卷槽位都需要监测，此部署尚未提供多节点高可用。

原件以内容 SHA256 定位，S3 key 包含工作区命名空间。上传先校验实际文件，再执行带 `If-None-Match` 的不可变 PUT；大文件由 SDK 分片上传。相同内容重试复用原件，登记行仍通过命令幂等管理。调用 `Resolve` 先鉴权，再校验本地 SHA256 和大小；旧本地素材会按需复制到 S3，已有原件不会被迁移过程删除。缓存缺失则校验下载，损坏缓存会隔离后恢复。

浏览器素材 URL 始终为后端 `/api/v1/assets/{id}/file`，使用实际会话或 Token，支持 Range 和 ETag；不暴露匿名桶地址。S3 内部签名下载/上传、签名到期、匿名拒绝和精确 CORS 已在隔离测试桶验证，但当前浏览器上传仍采用后端 multipart/form-data 接口，不提供浏览器直传分片会话 API。

原图编辑蒙版使用同一上传路由，表单提供 `purpose=mask`、`sourceAssetId`、`file`，不能带 `entityId`。服务核验同项目原图和完全相同的像素尺寸，只接受真实 PNG。响应 `take`、`entityId` 为 null；素材元数据记录 `{purpose:'mask',sourceAssetId}`，不创建 Take 或画布对象。辅助素材登记也使用幂等命令和事件事务。生成结果可通过内部 `RegisterOperationWithProvenance` 将源图、蒙版 SHA256、配方与像素保护验证结果同时保存到 Asset 和 Take。

实际 SeaweedFS 测试覆盖不可变重试、HEAD 元数据、Range、SHA256、签名 PUT/GET 与到期、匿名拒绝、CORS、分片覆盖同一 part、完成重试校验、终止上传、缓存损坏恢复、跨工作区拒绝，以及容器重启后的持久卷读回。测试变量 `ORAFO_TEST_S3=1`；容器重启验证另需 `ORAFO_TEST_S3_RESTART=1`，会短暂停止指定测试服务，普通测试不会自动重启它。

## 可编辑项目包

`GET /projects/{id}/export?format=zip` 在一致性事务中冻结编辑结构与历史证据，检查全部原件可读后生成 ZIP。内容包括 `project.orafo.json`、`manifest.json`、`audit.json`、原件、SRT/VTT 和文字镜像。

`POST /projects/import` 接收 multipart `file` 与可选 `name`。建议提供 `Idempotency-Key`；相同文件与名称重试返回相同新项目。响应为 `{project,idMap,warnings,replayed}`，首次 201、重试 200。

导入恢复实体、Brief、画布位置、关系、时间线与轨道、原件、候选/选中 Take、片段、字幕、约束。所有编辑对象 ID 使用新项目身份重映射，图片配方、蒙版及图层素材引用同步映射；普通文字保持原样。原件重新检查 SHA256、实际 MIME、解码尺寸与探测时长。编辑事实、命令、版本、事件和来源资料在一个 PostgreSQL 事务中落库。事务失败不会留下半个项目；此前已核验的内容寻址原件可能作为未引用文件保留，当前没有自动孤儿清理任务。

导入开启新版本线，从版本 1 开始。旧作者身份、审核、检查点和命令记录保留为只读来源证据，入口 `GET /projects/{id}/import-source`。它们不成为当前工作区的权限或新项目批准。已有项目、用户、会话、Token 都不会被覆盖。

压缩包不按条目名解压到文件系统。导入拒绝绝对路径、`..`、反斜线、链接、重复/大小写冲突、未登记素材、CRC 错误和声明不符。当前上限为压缩或解压总量 1 GB、单素材 100 MB、单 JSON 32 MB、条目 15000、编辑对象 20000。来源历史超过单类 20000 条时明确拒绝打包。数据库/对象存储整体恢复属于独立的备份流程。
