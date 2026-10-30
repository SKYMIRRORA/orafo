# Skills 当前指针（D-X5 / skills）

| 包 | 当前产品默认 | 兼容只读 | 说明 |
|---|---|---|---|
| **story-short** | **v0.2.5**（`skills.CurrentStoryShort` / `CurrentStoryShortVersion`） | v0.2.0–v0.2.4 只读校验；`story-short` v0.1.0 仍为非可执行锚点 | 默认安装/内置方法走 `Current*`，不要再硬编码具体小版本入口 |
| **media render plan** | **v6**（见 `media-story-contract-versions.md`） | v5 只读兼容；v4 已退出产品面 | 生产渲染计划用 v6 |

历史校验函数（`ValidateStoryShortV020`…`V024`、`ValidateStoryShort`）保持只读兼容，不作为新产品默认。新产品默认与 `cmd/story-method-package`（无 `-dir`）以及 harness `builtinStoryShortV025` 均调用 `Current*`。

来源：D-X5 / skills（2026-10-30 follow-up；2026-10-30 optimize 接线）。