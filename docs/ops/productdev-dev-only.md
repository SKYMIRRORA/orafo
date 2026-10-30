# productdev 仅开发用途（productdev P2）

`backend/internal/productdev` 在隔离 Git worktree 内执行有界产品编辑实验。

- **不得**进入生产 API 默认路径或生产镜像必跑作业
- CI：已在 Linux 扩展批测中可选跑 `./internal/productdev`；失败不得被解释为生产回归
- 包注释与本文件共同标明 dev-only

审计：productdev（2026-10-30 follow-up）。
