# 孤儿对象扫描（DA-02）

- 检测库：`backend/internal/objectstore/orphans`（纯函数，永不删除）
- 命令行：`backend/cmd/scan-orphan-objects`（**始终 dry-run**；`-dry-run=false` 会被拒绝）
- 与 `backup-assets` 等运维流程配合：先对齐全量 index 与对象列表，再人工处置

## 用法

```text
go run ./cmd/scan-orphan-objects -index-keys index.json -store-keys store.json
```

两个 JSON 文件均为字符串数组。输出包含 `dryRun`、`orphanCount`、`orphans`。

## 退出码

| 码 | 含义 |
|---|---|
| 0 | 成功且无孤儿 |
| 1 | 读文件 / JSON 解析失败 |
| 2 | 用法错误，或试图关闭 dry-run |
| 3 | dry-run 完成且发现孤儿（默认；可用 `-fail-on-orphan=false` 改为仍退出 0） |

来源：DA-02（2026-10-30 follow-up；2026-10-30 optimize 退出码）。