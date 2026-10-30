# Fixture / synthetic 命令非生产清单（CMD-02）

下列 `backend/cmd/*` **不得**作为生产镜像入口或默认 systemd 单元：

| cmd | 用途 |
|---|---|
| `contact-auth-synthetic` | 联系方式认证合成夹具 |
| `member-agent-fixture` | 成员智能体 UI 目录夹具 |
| `story-method-package` | 方法包构建辅助 |

生产允许：`api`、`worker`、`migrate`、`sandboxd`、`webreadd`、`backup-assets`、`creation-skill-worker`、`councilcheck`、`scan-orphan-objects`（只读/ops）、`cli-routes`、`contracts`。

发布清单应 blacklist 上表合成命令；可用 build tag / 镜像层排除。

审计：CMD-02（2026-10-30 follow-up）。
