# Renderer 测试与 CI（renderer P2）

`backend/renderer/` 为 Node/Canvas 渲染侧（comic/graphic 等），**不是** Go `go test` 包。

- 默认 `code-quality.yml` **不**单独跑 renderer 全量（依赖 pinned browser / 平台）
- comic/artboard 相关 Go 包在 Linux 批测中覆盖；真实渲染常 `Skip` 直至固定 profile
- 本机可用 `backend/renderer/*.mjs` 与 pin 脚本做运维核验

审计：renderer（2026-10-30 follow-up）。
