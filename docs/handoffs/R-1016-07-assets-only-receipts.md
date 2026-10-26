# R-1016-07：provided-index素材字节核验回执

2026-10-25。root在第三批主线 `dc578852ffec256617bc1a3e73fc28cbfe376ffe` 交付后授权实施本窄闭环。本树 `C:/Users/qianye/.codex/worktrees/asset-verification-receipts/orafo`，分支 `codex/asset-verification-receipts-20261025`，直接从该SHA建立，没有合并旧701分叉树。137仅本任务；136留给节点归档。中央六账、.wolf、生成OpenAPI/TS/CLI与最终整合由root负责。

## 用途与边界

运维者显式给出清单及现有本地对象目录，沿原ID完成字节核验，参数台开发者只读安全摘要。复用应用DB的 `cache_authority` 当前authority/dataEpoch、真实workspace和assets登记、133原观察GET及当前开发者权限，不创建项目正文、Run、attempt、hold或模型调用。

唯一权威是持久原receipt。它只证明**所提供清单的本地素材字节在此次核验中匹配**，不证明清单包含全部资产、另存了一份备份、数据库/Temporal完整备份、持续完好或可以恢复。目录可变，旧成功回执是历史，不自动重读原件。`backupStatus`继续为 `uncollected`，普通页面没有备份、核验或恢复写入口。

## 内部CLI协议

`backup-assets`原无receipt模式保持；只有显式 `--receipt-action` 才进入本协议，且仅允许 `--mode=verify`、无bucket参数。download、materialize-existing、upload-new-bucket均拒绝进入receipt路径，不加载S3或模型凭据，不自动下载、上传或恢复。必须显式配置 `DATABASE_URL`，不默认连接本机数据库，也不自动迁移。

调用前持久保存原receipt UUID及原authority/dataEpoch/workspace。source proof来自已核对的原数据服务bootstrap或运维原记录，不能拿新环境身份认领旧unknown。示意：

```powershell
# DATABASE_URL通过已有受保护配置提供，不打印其值。现行138须先由获准部署流程安装。
backup-assets --mode=verify --receipt-action=record --receipt-id=<原UUID> --authority-id=<原authority> --data-epoch=<原代际> --workspace-id=<单一工作室> --index=<原清单JSON> --root=<原对象目录>
backup-assets --mode=verify --receipt-action=query --receipt-id=<同UUID> --authority-id=<同authority> --data-epoch=<同代际> --workspace-id=<同工作室>
backup-assets --mode=verify --receipt-action=resume --receipt-id=<同UUID> --authority-id=<同authority> --data-epoch=<同代际> --workspace-id=<同工作室> --index=<原字节清单> --root=<原目录>
```

- `record`首核才创建意图。同ID精确重放先回原终态；若是pending只回原pending，不自动继续读文件。只有明确 `resume` 可继续同一pending；resume缺原记录拒绝，不新建替代。
- query只读原receipt，不接受index/root，不访问本地文件。丢ACK、连接故障和404保原ID/proof，只查询；不会自动record/resume、换ID或重新提交。
- 原请求绑定authority/dataEpoch、单WS、原index字节摘要和原目录的不可逆摘要。同ID换清单字节、目录或source proof冲突，不能覆盖原pending/失败/成功。终态不再次核验；新的人工核验须是明确独立操作，旧回执继续保留。
- 成功/原成功查询输出安全JSON并exit0；已知failed或pending输出原JSON、exit1；拒绝/依赖或提交结果未核实输出不含路径和凭据的提示、exit2。mode违规exit1。退出码不授权自动重试。
- JSON严格单值、UTF-8、精确字段和大小写，拒重复键、null、嵌套伪造状态、未知字段、不完整/重复asset ID、混WS、非整数或冲突对象元数据。最多4MiB、10000记录、单次唯一对象总计1TiB；有效Unicode与字面反斜杠保持，孤立代理拒绝。
- 每条记录的asset ID/WS/key/hash/size必须匹配当前DB登记；多个不同登记可共享同WS、同hash/size的CAS对象，只读一次对象，记录数与唯一对象数分开。路径布局沿现verify的 `root/workspace/hash-prefix/hash`，不自动寻找另一个目录或回退到写入模式。
- 文件阶段只读。绝对根路径的各级目录从已打开父句柄逐级锚定，Lstat与已打开目录核同一身份，防根路径替换；根内对象路径由已核UUID/hash构成，各分量Lstat拒绝已观测symlink/junction并由OpenRoot约束读取不逃逸。对象段不是逐个长期持有目录句柄，这不是保证整棵目录不变或所有对象处于同一原子时点的快照。只核此次实际读取的字节大小与SHA-256，不以mtime认定有效备份，不删除原件或共享CAS。

## 持久化、并发和页面

现行 `138_asset_verification_receipts.sql` 新增 `console_asset_verification_receipts`，explicit system平面；原 `133_console_observations.sql` 不改。合入已发布136协作迁移后，归档候选136顺延137，本候选137顺延138；原完整文件名加准确LF校验的别名保留原ledger，不能按数字认领。下文独立137验收保留当时版本事实。新表不进入项目快照、ZIP或branch copy。字段只有原ID/source proof/不可逆摘要、受限计数、pending/verified/failed、服务器记录/终态时刻及固定失败码，没有路径、名称、原清单或内容。

原ID的session advisory锁串行化record/resume。取得连接后所有DB操作均复用该acquired conn，只有前后短事务，不在文件阶段持SQL事务。前后均fresh核authority/dataEpoch、workspace及资产登记；最终核对的原资产行share锁保持到提交。MaxConns=1不自借Pool。连接/解锁结果未知时丢弃物理连接，不能让未释放session锁回到池里。没有按年龄认领或自动重验的租约。

初始意图和最终状态分别真实持久提交，文件I/O在二者之间。非法输入或初始source proof不匹配在意图前拒绝。初始ACK丢失不进入文件核验；最终ACK丢失不对调用者报成功，原query可读已提交结果。已有意图后取消、源代际改变或依赖失败保pending；确定的对象/大小/hash/登记失败记原failed，后续不覆盖。

133原 `GET /developer/console/observations` 保开发者cookie-only、当前成员、不可附加scope参数和3秒总预算，新增当前realm/WS最近最多10份 `assetVerifications`。源不可读仍503，不回空成功。其他作者私有Run范围不变；新增部分仅WS级运维元数据，不暴露任何项目正文、路径、名称、key、素材hash或凭据。

客户端只发GET，前后fresh bootstrap并核完整authority/dataEpoch/WS/actor/access及session generation，晚到账号或来源帧丢弃。新摘要严格校验范围/状态/受限计数/固定失败码；旧API缺该字段仍兼容。页面区分历史字节已核、原失败、pending结果未知，显示原receipt及服务器时刻，不能把刷新或停留当重新核验。

## 实际验证

专用新容器 `orafo-asset-receipts-test-pg`、127.0.0.1:55442，复用root的postgres:18.6-alpine镜像，512 locks/60 conns，固定test-only凭据。启动前确认端口空闲；只测试自建schema。没有访问55440/55439/55432、没有停止旧55441，没有启动API/worker或收费调用。

```powershell
# ORAFO_TEST_DATABASE_URL仅指向本任务获准的专用PG。
go -C backend test -p 1 -parallel 1 ./internal/assetverify ./internal/data ./internal/httpapi ./cmd/backup-assets -run '^TestAssetVerification|^TestConsoleObservations|^TestDocumentCatalogCoversMigrations$' -count=1
npm run test -w orafo-web
npm run build -w orafo-web -- --outDir ../.local/asset-verification-ui/dist
npx playwright test -c e2e/console-asset-verifications.config.ts
```

| 回执 | 实际结果 |
| --- | --- |
| `sealed-go.jsonl` | Windows四包14顶层+30已过子例，0fail；另1文件symlink子例因OS无创建权限明确skip。分包：verifier4/23+1skip，data6/7，httpapi3/0，CLI1/0。 |
| `sealed-linux.jsonl` | 同一最终verifier源码4顶层+24子例全PASS、0skip；真实文件/目录symlink、根目录替换后仍读原已锚定对象、10000记录边界、aggregate bytes/Unicode/重复键等均覆盖。Linux仅纯校验器，不称Linux PG或服务部署。 |
| 真实PG/handler | 原意图/终态丢ACK只查同ID，pending record不重验、明确resume，坏同ID不覆盖，原失败保留；并发claim拒绝、文件阶段0 idle-in-tx，前后hash/代际改变，断真实连接后Max1池可重用且原锁不泄漏；原成功重放在文件删除后仍回原记录。真实ArchiveSnapshot及branch.create排除新账本，0Run/0hold。 |
| 原CLI子进程 | 实际main参数路径record/query/resume，查询不读文件、恢复原终态不重验；query带root和download带receipt拒绝，stdout/stderr没有原目录、index文件名、素材名或凭据。 |
| 新/旧133 HTTP | Max1实际GET、safe summaries、backupStatus仍uncollected、不可指定其他scope、无POST写入口、撤权拒绝、表不可读503；原队列/费用/worker专项继续通过。 |
| 全Web | `web-full.log`：4111PASS、3原skip，studio自检PASS。专项4文件23例也通过；`web-build-second.log`类型与标准Vite构建通过。首轮BigInt字面量不符合既有target的类型失败保留，改十进制长度/字典序比较后通过，没有改target。 |
| 普通App | `app-final.log`及`.local/asset-verification-ui/results.json`：7场PASS、0skip/retry/flaky，真实普通App全壳静态GET fixture，非mock-parent组件。三宽1280/390/320、核验/失败/pending、安全字段、错误epoch变unknown、A晚到receipt不入B及原5场console回归，0业务POST、0未拦请求。新卡桌面/320截图已目视，文字自然换行；视觉未当用户认可。 |
| 仅编译 | `sealed-commands.jsonl`：api、backup-assets、contracts全部exit0，不运行服务或生成器；contracts无test文件不混入功能skip计数。 |

本地失败原件 `pure-first.jsonl` 保Windows文件/目录symlink创建权限错误；后续目录改用真实junction，文件链接由Linux同源实测补足，不把skip冒充Windows已验证。前述日志、截图和二进制不入Git，源码与可复跑测试入仓。

最终原容器只读审计 `test_schemas=0`、`other_connections=0`。核完整ID `960d0821616929aaf634e768f6486e2c01a3a3093fe2acbeb7fb698a5911a82c` 和task label后只停止此自有容器，状态exited；原/共享PG保持。5317只是静态App测试服务器，runner已结束它。

## 交付

本树只做源码和隔离免费验收，没有生成合同、发布UI、共享部署或备份恢复。root需合入137后统一生成合同及中央记录，再按最终组合验收；不能拿本轮静态GET fixture当共享真实账户HTTP链。原pending若没有原清单/目录/proof，继续保原记录待人工核对，不用新环境或新文件冒充同次核验。提交SHA与暂存diff/data-home检查以实际交付消息为准。
