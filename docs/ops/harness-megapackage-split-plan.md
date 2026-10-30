# Harness 巨石拆分计划（HA-01）

本 PR **不**做高风险物理拆包（避免半破坏 import）。建议切片：

| 阶段 | 边界 | 风险 |
|---|---|---|
| 0（已做） | legacy 冻结文档 + 文件清单守卫 | 低 |
| 1 | `harness/legacy` 子目录 + 同包 re-export（同 module path） | 中 |
| 2 | method 族（story/comic/interview…）按文件前缀分子目录 | 中高 |
| 3 | runtime / production / drama 独立包 | 高 |

依赖方向测试可在阶段 1 加入 `forbidden-import` 风格断言。当前以文档 + HA-02 冻结为第一刀。

审计：HA-01（2026-10-30 follow-up）。
