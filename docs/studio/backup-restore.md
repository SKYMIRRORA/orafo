# ORAFO 备份与隔离恢复

这条路径协调保存业务库、Temporal 两个数据库、登记素材、本地恢复缓冲文件，以及独立加密的凭据恢复材料。运行脚本前先看它打印的计划。加 `--execute` 才执行；恢复只接受全新 `orafo-restore-*` 容器、卷和桶名称。

## 1. 维护窗口与保证

`scripts/backup.mjs` 按顺序停止已配置的 API、worker、Temporal 容器。worker 获得 45 秒退出时间，当前实现会等待活动的停止边界；可能已被供应商接单的请求仍按未知结果保留。原生开发模式的 API、worker 由其启动者停止，脚本不扫描或强杀 Windows 进程。

脚本检查 `orafo`、`temporal`、`temporal_visibility` 三个库没有其他客户端连接后才生成快照。所有业务写入、任务派发、清理扫描此时都已停止。每次数据库备份以及完成素材复制后再次检查连接。若还有写入者，备份失败，不产生完整 `manifest.json`。退出时尝试按逆序重启它实际停止过的容器，临时文件清理失败也不跳过重启。

跨库一致性来自这个维护窗口。PostgreSQL 单个 `pg_dump` 的一致快照不能替代跨系统停写。[PostgreSQL 18 pg_dump 文档](https://www.postgresql.org/docs/18/app-pgdump.html)

备份内容包含：

- 三个数据库的 PostgreSQL 18 custom dump、表记录数和内容摘要、序列位置。
- 所有登记素材的 workspace、key、SHA-256、大小、格式和名称。
- `/data/assets` 整个目录，包括 `runtime-spool` 中已落盘而未结算的提供商结果。
- S3 模式下逐个从真实对象存储下载的已登记不可变对象。即使缓存存在，也会实际读取远端并核对字节。
- `operation-reconciliation.json`：非终态 Run、未知/未结算 operationId、providerRequestId、每个 Run 的事件游标、领域事件游标和未派发意图数。它不包含 Prompt 明文。
- 每个备份文件的大小和 SHA-256，以及备份时间与 PostgreSQL/Temporal 版本。

S3 快照针对业务数据库已登记的资产。未完成 multipart 上传、未提交的孤立对象和供应商外部任务不冒充已完成素材。项目数据、会话、成员关系、权限、撤销记录、Prompt/Skill 版本和记忆均随业务库恢复。数据库角色本身由新环境重建，不导出集群管理员密码。

## 2. 完整 Compose 备份

在 `rebuild` 目录执行：

```powershell
node scripts/backup.mjs --config deploy/backup.example.json --output .local/backups/2026-09-15-studio
node scripts/backup.mjs --config deploy/backup.example.json --output .local/backups/2026-09-15-studio --execute
```

Compose 的 API 镜像须包含 `/app/backup-assets`。脚本在原 API 停止后启动临时复制容器，只传递 `ORAFO_S3_*` 配置及只读 S3 secret 挂载。它不传递模型 API key，不打印环境变量值。S3 服务继续提供只读素材请求，API 与 worker 已停止，后台垃圾清理由同一停止边界冻结。

目录参数不能指向已有备份，也不能位于源素材目录之内。备份失败的目录留下供排错；换一个新名字重试，不覆盖旧目录。

## 3. 当前原生开发组合

`deploy/backup.local.example.json` 记录本次开发组合的非秘密配置：

- PostgreSQL `orafo-rebuild-postgres`，三个库均在该实例内。
- Temporal `orafo-rebuild-temporal`，持久数据库与业务库一起备份。
- 素材 `backend/data/assets`。
- S3 `http://127.0.0.1:8339`，凭据文件 `.local/seaweedfs/s3.json`。

先停止原生 API 与 worker，再执行：

```powershell
node scripts/backup.mjs --config deploy/backup.local.example.json --output .local/backups/2026-09-15-native --execute
```

示例配置显式设置 `migrateLocalToS3: true`。这是从原本地存储迁移到 S3 的一次维护动作：冻结后按数据库登记值校验本地文件，再幂等上传缺失对象并读回核验；已有不同字节的同名 key 会被拒绝，原本地素材保留。迁移完成后再从 S3 生成快照。常规全 S3 部署不需要开启这个选项。

## 4. 凭据恢复材料独立加密

普通数据备份不装入明文 `.env`、模型 key、S3 身份文件或 IAM signingKey。使用单独的 AES-256-GCM bundle：

```powershell
node scripts/backup-secrets.mjs --mode encrypt --config deploy/backup.secrets.example.json --output .local/credential-backups/studio-20260915.json --key-file .local/recovery-keys/studio-20260915.key --execute
```

原生开发组合改用 `deploy/backup.secrets.local.example.json`。如果启用了 `backend/.env` 中的模型凭据，在自有配置副本的 `files` 列表中显式添加它。脚本只读取本工作区列出的有限文件，不访问 Codex 私有认证配置。

恢复密钥为独立的 32 字节随机文件，脚本不打印它。将这个密钥放入外部 secret manager 或独立加密离线介质，不能只留在开发机，也不要把它与 bundle 打包到同一个普通项目归档。`.local/recovery-keys` 是本机暂存位置；外部保管由部署负责人完成。Windows 应用数据目录与恢复目录使用账户专属 NTFS 权限；Node 的 Unix `0600` 模式不能替代 Windows ACL。

先在新目录解密并核对文件，再配置新环境：

```powershell
node scripts/backup-secrets.mjs --mode decrypt --input .local/credential-backups/studio-20260915.json --output .local/recovered-secrets/studio-20260915 --key-file .local/recovery-keys/studio-20260915.key --execute
```

认证标签不匹配时不写任何明文。现有配置文件不会被替换。全 Compose 需恢复或重新签发 `s3.json`、`iam.json` 并按 `deploy/compose.yaml` 的 Docker secrets 路径放置；使用新身份时同时更新应用 S3 配置。保持对对象的授权，不能将桶改成公共访问来绕过缺凭据。

## 5. 从空环境隔离恢复

```powershell
node scripts/restore.mjs --backup .local/backups/2026-09-15-native --name orafo-restore-20260915-check
node scripts/restore.mjs --backup .local/backups/2026-09-15-native --name orafo-restore-20260915-check --execute --verify-temporal --verify-media
```

`--verify-media` 需要 PATH 中有 FFmpeg。它完整解码已恢复缓存中的每个登记图片、音频和视频，验证实际可读；缓存缺失时明确失败，可以先从已验证 S3 快照恢复该文件。使用 S3 恢复时，在当前进程配置应用 S3 环境变量，或通过 `--env-file backend/.env` 读取工作区文件，再加 `--s3`。它会新建同名 `orafo-restore-*` 桶，上传全部登记对象，逐一下载核对哈希。已存在的桶一律拒绝。

恢复过程：

1. 在创建资源之前验证完整文件清单、大小和 SHA-256。
2. 创建新内部 Docker 网络、新 PostgreSQL 容器、新数据库卷和素材卷，不开放宿主端口。
3. 使用 `pg_restore --exit-on-error --single-transaction --no-owner --no-acl` 恢复三个库，逐表核对记录数与内容摘要，核对序列位置。不存在 `--clean`、drop 原库或覆盖原卷路径。[PostgreSQL pg_restore 文档](https://www.postgresql.org/docs/18/app-pgrestore.html)
4. 恢复素材到新卷，从卷复制读回并逐文件校验 SHA-256。可进一步进行 FFmpeg 解码和新 S3 桶读回。
5. 可启动隔离 Temporal 1.31.0，检查 `SERVING` 和恢复出的 default namespace。此阶段仍不启动 API 或 worker。
6. 将可审阅结果写入 `.local/restore-drills/<name>/result.json`。新 PostgreSQL 连接配置只写到同目录的私有 `postgres.env`，不输出密码。

内部网络禁止恢复服务访问外网；原应用继续使用原数据库与素材。新容器/卷保留用于检查，脚本不自动删除它们。验证后的原始行摘要来自 MD5 的 64 位内容求和，用于独立恢复比较；每个备份文件和素材的完整性使用 SHA-256。它们是完整性校验，不是对来源不明备份的数字签名；只恢复自己生成并保管的数据库归档。

## 6. 恢复后的上线顺序

先查 `operation-reconciliation.json` 与恢复出的 Run/Attempt 记录。对 `dispatching`/`unknown` 使用 providerRequestId 和外部实际凭据查询结果，或保留等待对账；不得按“恢复成功”批量重发模型请求。现有网关暂未实现通用远端对账查询，不能将这一限制当作已自动完成。

然后核对：项目与时间线引用、当前成员访问权限、素材字节可读、Prompt/Skill 固定版本、Temporal namespace、outbox 和本地 spool。迁移使用同版本已验证备份及前向 migration；不可逆升级先另存一套完整快照。不要把另一个日期的 Temporal dump 或素材清单拼入本次恢复。

完成核对后才为新 API/worker 配置新 PostgreSQL、Temporal、素材卷和 S3 身份，启动 worker 与用户写入。脚本不会代替负责人选择源环境切换或将两套环境同时接入同一模型派发队列。备份未实现连续 WAL 归档、自动定时保留、异地复制或高可用；RPO 是最后一个完整维护窗口快照时间。

## 7. 本次演练证据

凭据 bundle 已进行实际加密、解密及字节相等验证，值未输出。真实等待任务 `orafo-run-345e4753-9b6d-4cb2-939c-642b6a69f537` 已建立，因缺 `restore_material` 停在 `waiting_input`，providerAttempts 为 0。

2026-09-15 的原生开发组合已实际完成维护窗口备份与全新环境恢复。[可审阅结果](../evidence/backup-restore-20260915/native-result.json)

| 核验 | 实际结果 |
| --- | --- |
| 快照时间 | 2026-09-15 07:11:07 UTC，三个库的客户端连接已清空 |
| 业务库 | 42 表、532 行、3 个序列，记录数/内容摘要/序列状态全部匹配 |
| Temporal 持久库 | 40 表、454 行、1 个序列，全部匹配 |
| Temporal visibility | 3 表、26 行，全部匹配 |
| 项目与时间线 | 8 项目、17 登录会话、10 Clip，跨项目/素材引用异常 0 |
| 实际素材 | 18 个登记素材，6 个唯一 S3 对象；卷读回 SHA-256、新桶下载 SHA-256、18 文件完整 FFmpeg 解码均通过 |
| 等待任务 | `waiting_input`、会话 ID 与零 provider attempt 保持；隔离 Temporal 可以 describe 原 workflow ID |
| 空环境恢复 | 新内部网络、新 PostgreSQL 数据卷、新素材卷、新 S3 桶；Temporal 为 SERVING；没有启动 provider worker |
| 本样本耗时 | 第二次完整恢复约 41.2 秒；约 6.86 MiB 快照，不代表大型工作室的固定 RTO |

第一次隔离恢复如实失败在新桶上传，原因是 SeaweedFS 原 `-volume.max=8` 上限，新桶默认分配的卷使可写卷不足。已将部署上限改为 128，保留原数据卷重建存储服务，未启用磁盘空间预分配；新名字重新执行完整恢复后全部通过。首次失败的结果与卷仍保留，未改写为成功。

自动化负例还验证了备份路径越界拒绝、损坏归档 SHA-256 在创建 Docker 资源前拒绝、已有恢复目标拒绝、凭据 bundle 篡改时不写明文。凭据加密恢复做过字节相等检查；外部恢复密钥保管、正式流量切换、远端供应商对账并未由这次脚本自动完成。

完整 Compose 组合随后也完成了独立演练。[Compose 恢复结果](../evidence/backup-restore-20260915/compose-result.json) 快照时间为 2026-09-15 07:22:33 UTC，43 张业务表/167 行、40 张 Temporal 表/193 行、3 张 visibility 表/20 行全部匹配；4 项目、4 Clip 引用异常为 0。六个登记媒体文件完整解码通过，三个唯一对象从 Compose 私有 S3 备份后恢复到另一独立 S3 服务的新桶并读回校验。该样本约 610 KiB，恢复耗时约 39.7 秒。Compose 的 `.env`、S3 身份与 IAM 配置共三份文件也通过独立加密恢复及字节相等核验。

两次成功演练覆盖“原生开发组合”和“完整 Compose”两条源路径。等待中的创作 workflow 由原生组合样本证明；Compose 样本包含已经完成的真实 Linux FFmpeg/Temporal 渲染和可播放交付素材。它们的快照、失败记录、成功记录各自保留，没有拼接不同时间点的数据。
