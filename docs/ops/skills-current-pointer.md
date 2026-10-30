# Skills 当前指针（D-X5 / skills）

| 资源 | 当前指针 | 兼容窗口 | 说明 |
|---|---|---|---|
| **story-short** | **v0.2.5**（`skills.CurrentStoryShort` / `CurrentStoryShortVersion`） | v0.2.0–v0.2.4 只读兼容；`story-short` v0.1.0 遗留锚点 | 新安装默认当前版；勿新增中间版本 |
| **media render plan** | **v6**（见 `media-story-contract-versions.md`） | v5 兼容读；v4 及更早废弃 | 新计划只写 v6 |

旧版校验函数（`ValidateStoryShortV020`…`V024`、`ValidateStoryShort`）保持可读，不删除；产品默认路径必须走 `Current*`。

审计：D-X5 / skills（2026-10-30 follow-up）。
