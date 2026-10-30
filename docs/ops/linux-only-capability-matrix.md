# 能力矩阵：Linux-only 包（D-X3）

Windows / 非 Linux 构建使用 `*_other.go`（`//go:build !linux`）桩，返回 unavailable。
**不要**在 Windows 本地把这些包的跳过测当成生产已验证。

| 包 | Linux | 非 Linux | CI |
|---|---|---|---|
| `internal/sandbox` | 真实 runsc/导入 | unavailable 桩 | Linux `code-quality` backend |
| `internal/media` | 渲染/计划执行 | unavailable 桩 | 同上 |
| `internal/artboard` | 画板渲染 | unavailable 桩 | 同上 |
| `internal/comicrender` | 漫画渲染 | unavailable 桩 | 同上 |
| `internal/workflows` | Temporal/工作流相关 | 部分可编译；live 常 skip | Linux；live 保持 tag/skip |
| `internal/uploads` / `captionfonts` / … | 视实现 | 多数可测 | Linux 批测 |

本地 Windows：`npm run test:backend` 覆盖 domain/gateway/drama 等跨平台包；Linux-only 依赖 CI。
