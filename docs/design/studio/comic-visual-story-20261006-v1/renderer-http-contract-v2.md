# Comic 合成与原稿下载接口

补充已批准 renderer-contract-v1。原 1399 封件保持不变；新 WORK 中最小共享注册胶合将单独列 patch。Root 已批准此只读、可达的派生下载方案。

## 当前接口

- `POST /api/v1/projects/{projectID}/comic/render-source`：strict `{schemaVersion:1,branchId,pageId}`。原会话及 CSRF 校验后，从实际原分支读取 Book/Page/Panel/Take/Asset，返回 `ComicRenderSourceReplyV1`。包含 source digest、所选 Book 的可编辑源快照 SHA、固定本地预算和当前 renderer 可用性。
- `POST /api/v1/projects/{projectID}/comic/render-package`：strict `{schemaVersion:1,renderId,branchId,pageId,sourceDigest,snapshotSHA256,profileDigest}`。客户端不能传文档、素材 bytes、URL、字体、浏览器路径或能力。服务端重新读取原件，三个 pin 完全相符才执行；合成、原包归档之后再次读取权限和固定来源。

`renderId` 只是本次下载的关联标签，**不是 durable 成功凭证**。本接口不登记 Take/Asset/Run/Command，不发布作品，不制造“已人审”。失答后允许作者明确按原参数重新下载；当前 source/snapshot/profile 任一变化必须先重新核对。没有根据 404 推断命令未提交的流程，也没有自动 provider 重试。

响应为实际 ZIP，含 `composite.png`、`artwork.png`、`lettering.png`、`reading-map.json`、`source.orafo.zip`、`manifest.json`。manifest 记录前五个文件 SHA/bytes，避免递归自哈希。包内 PNG 正是本次渲染输出，可用于真实预览；源 ZIP 走原导入器恢复可编辑文档。绘制栈服从原 elements，拆出的 artwork/lettering 是各类图层投影；原文档若交错叠层，不能假定简单将 lettering 放到 artwork 顶部就等于原 composite。

## 运行配置与错误

仅部署可设置 `ORAFO_COMIC_RENDERER_DIR` 和 `ORAFO_COMIC_RENDERER_PROFILE_DIGEST`，Node 固定 `/usr/local/bin/node`。Comic 使用独立子目录与 profile；不改变 G04 配置、原 profile 或字体字节。空配置不影响旧能力，source 接口诚实返回不可用，package 返回 503。新 profile 必须绑定旧固定 runtime + 新模块 SHA。

总壁钟 90 秒；三层累计中间画布不超过 128,000,000 像素，原图 100 MiB、三份 PNG 合计 100 MiB、整个包 256 MiB。API 进程同时只允许一个本地合成，无排队调度器，忙返回 429；取消/超时中断子进程且不登记业务结果。Source profile 可用仅说明实际依赖可核验，不保证当前图文能排版或人审通过。

本片固定 Noto Sans/Serif，支持对应中文字体名及 sans-serif/serif 别名。旧文档若使用 monospace，明确不支持，不换字体后声称相同。溢出、缺字形、源损坏、未知层和任意路径/HTML/外链均拒绝。

## 测试边界

新增真实 HTTP 的 ready/unavailable、CSRF/严格字段、忙碌、权限撤销、stale pin；实际下载丢答后原参数重新下载字节完全一致，原 Commands/Assets/Takes/Production 数量不变。真实 PNG 像素、透明层、取消、完整源 ZIP 导入→修改文字/裁切→刷新→重新导出另有独立测试。最终测试结果尚待固定 Linux 运行，不凭已编译源码宣称通过。
