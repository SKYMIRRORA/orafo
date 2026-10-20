# ORAFO 技术栈决策

日期：2026-10-13（同日修订，取代上午“`server/` 为主后端”的版本）
状态：已生效
范围：仓库根目录的 `web/`、`backend/`、`deploy/`、`scripts/`、`packages/`

## 决定

界面只留 `web/`（React + TypeScript + Vite + Tailwind 4 + Radix，现有暗色设计）。唯一后端是 `backend/` 的 Go 服务，配合 PostgreSQL 与 Temporal。系统只在产品负责人这台电脑上运行，按单人使用设计。

| 层 | 选择 |
|---|---|
| 前端 | `web/`，纯 Vite 单页应用，不依赖 Next、Vinext 或 Sites 运行时 |
| 后端 | `backend/`（Go 1.26，chi，pgx），API 与 worker 在本机直接运行 |
| 数据与执行 | PostgreSQL 18、Temporal（Docker，`deploy/compose.dev.yaml`） |
| 素材文件 | 本机数据目录 `backend/.data/assets` |
| 模型 | 文本 MiniMax-M3、出图 MiniMax image-01、参考图与局部编辑 Seedream 5.0、视频 MiniMax-H3、配音 DashScope qwen3-tts、识别 MiniMax；密钥在 `backend/.env.local` |
| 画布与时间线计算 | `packages/editor-core`、`packages/timeline-core` |

## 理由

- Go 后端已经实现了版本化对象、命令、候选与采用、耐久任务和模型网关，复用它比在 Hono 上重写快得多。
- 产品负责人认可 `web/` 的界面，保留它的视觉和组件，不引入 Mantine。
- 只在本机运行，不需要 Sites 托管，前端去掉服务端运行时后结构最简单。

## 明确不做

- 不再运行 `server/`（Hono + SQLite）；它已移到 `archive/server-hono-20261013/` 只作对照。
- 不并行保留第二套界面或第二个业务后端。
