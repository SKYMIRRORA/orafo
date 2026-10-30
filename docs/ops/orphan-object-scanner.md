# 孤儿对象扫描（DA-02）

- 检测逻辑：`backend/internal/objectstore/orphans`（纯函数，可单测）
- 运维入口：`backend/cmd/scan-orphan-objects`（默认 dry-run，打印候选；不删除）
- 与 `backup-assets` 同属 ops：只读比对 index 与对象键，不改存储

审计：DA-02（2026-10-30 follow-up）。
