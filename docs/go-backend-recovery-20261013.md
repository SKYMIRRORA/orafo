# Go 后端恢复记录

日期：2026-10-13

## 已恢复的位置

`backend/` 已从 `.local/backend-build-graphic-release-union-20261011-v3/` 原样恢复。
共 1,928 个源码文件，其中 1,612 个 Go 文件，另附原 `source-manifest.json`。
复制前后逐文件核对长度及 SHA256，全部一致。

包含 API、Worker、接口契约生成、资产备份命令、数据库迁移、渲染器、业务模块和测试源码。
恢复过程未启动 Go 服务，也未修改 `web/`、`server/`、SQLite 或媒体数据。
当前产品入口仍按 `docs/stack-decision.md` 运行；恢复源码不等于已把 Go 服务接回当前界面。

## 后续开发副本

以下源码仍完整保存在根目录 `.local/`。它们各自包含尚未统一集成的功能，不能依次覆盖 `backend/`。

| 目录 | 保留内容 |
|---|---|
| `backend-work-product-creative-matrix-20261011-v1` | 商品目录、创意矩阵，以及 10 月 12 日的完整命令准入修复 |
| `backend-work-storyboard-grid-method-20261011-v1` | 分镜网格与后续视觉编排 |
| `backend-work-music-mv-arrangement-20261011-v1` | 音乐结构与编排 |
| `backend-work-graphic-motion-anchors-20261011-v1` | 动态图文锚点与运动模型草稿 |

恢复基线及这四份副本另存于 `evidence/go-backend-recovery-20261013-v1/recovered-go-sources.zip`，按原目录分开保存。
压缩包清单与逐文件校验结果见同目录的 `archive-manifest.json` 和 `archive-result.json`。

## 验证与边界

- 恢复校验：`evidence/go-backend-recovery-20261013-v1/recovery.json`。
- 本次重新编译结果：同目录 `build-linux-result.json`，命令为 Go 1.26.4、Linux/amd64、CGO 关闭、离线执行 `go build ./...`。
- 本次编译已通过，退出码 0。编译后 1,928 个源码文件的哈希仍一致；最终核验见 `verification.json`。备份包包含 9,589 个文件，解压读取后逐项核验通过。
- 历史完整后端验证：`evidence/graphic-release-union-20261011-v1/backend-v5/result.json`。这是历史记录，不能替代本次数据库或实际运行验收。
- 本次工作恢复源码与保留未合并改动；没有迁移当前数据库、重新生成凭据或接管运行中的服务。

原快照完整保留。不得因删除旧目录或切换技术栈而清理这些未合并源码副本。
