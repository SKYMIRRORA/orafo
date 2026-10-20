# ORAFO 依赖矩阵

日期：2026-09-15  
状态：待实现开工时锁定具体版本

栈选择见 [stack-decision.md](./stack-decision.md)。下表在第一次 `make dev` 之前补齐版本、许可证和核验链接，禁止以 latest 进入生产镜像。

| 依赖 | 计划角色 | 锁定版本 | 许可证 | 核验 |
|---|---|---|---|---|
| React | 应用 UI | 开工时写稳定版 | MIT | |
| Vite | 前端构建 | | MIT | |
| Mantine (`@mantine/core` 等) | 工作台组件 | | MIT | 与 Tailwind 4 CSS layer |
| Tailwind CSS | 布局与辅助样式 | 4.x 稳定版 | MIT | |
| `@xyflow/react` | 画布视图 | | MIT | 中文输入、节点内视频 |
| TanStack Router / Query / Virtual | 路由与列表 | | MIT | |
| Go | 主后端与 worker | 当前稳定版 | BSD | |
| chi | HTTP 路由 | | MIT | |
| pgx | PostgreSQL 驱动 | | MIT | |
| sqlc | SQL 代码生成 | | MIT | |
| PostgreSQL | 主库 | 18 | PostgreSQL | pgvector 扩展 |
| Temporal Go SDK | 耐久执行 | | MIT | 持久化路径恢复测试 |
| FFmpeg / ffprobe | 媒体处理 | 构建记录编解码器 | LGPL/GPL 视构建 | |
| OpenTelemetry Go | 追踪与指标 | | Apache-2.0 | |
