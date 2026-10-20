# 新实现决策与研究记录

日期 2026-09-15。实现位于 `rebuild/`，旧 `web/`、`server/`、SQLite 数据库和未提交修改保持原状。开工 Git 清单见 `../evidence/preexisting-git-status.txt`。现有素材位置为 `web/public/images/` 和 `server/data/`；新生成媒体位于独立的 `backend/data/`。

## 布局研究

方案 A 为制作桌面。左侧对象大纲，中部三视图，右侧检查器与助手共享一个可切换停靠区。编辑、候选比较、交付都保留项目与对象身份。优点是单对象修改路径短，多对象关系可见；代价是手机需要单面板模式。

方案 B 为阶段向导。简报、制作、检查、交付横向排列，每阶段一个页面。初次进入容易理解，但音乐输入后返回画面编辑、选片后修字幕、复杂返工都需要更多跳转，容易丢失使用位置。

选定 A。主页用四种可执行任务入口启动项目，工作台采用石墨中性色、琥珀强调色、固定对象大纲、顶部视图切换和可收起侧栏。右侧一次展示检查器或助手，时间线以主视图展开。候选与采用版本分开展示。任务状态不使用虚构进度。布局研究是设计推演，尚不构成真实用户可用性证据。

## 架构与版本

Mantine + Tailwind CSS 4 使用 `@layer theme, base, mantine, components, utilities`；主题仅由 Mantine 的 `data-mantine-color-scheme` 控制。React Flow 只投影对象和画布布局。服务端为版本权威，命令逐资源更新并接受预期版本；个人视图和播放位置与作品分离。

前端版本通过 npm 官方 registry 的稳定标签与 peer dependencies 核验。Mantine 9.6.1 要求 React 19.2+；本次锁定 React 19.3.0、React Flow 12.11.6、Vite 8.3.0、Tailwind 4.3.3。真实兼容性以构建与浏览器证据为准。

官方依据：[Mantine CSS layers](https://mantine.dev/styles/mantine-styles/)、[React Flow 自定义节点](https://reactflow.dev/learn/customization/custom-nodes)、[Vite 环境要求](https://vite.dev/guide/)、[PostgreSQL 版本政策](https://www.postgresql.org/support/versioning/)。PostgreSQL 18 当前官方小版本为 18.6。

## 自托管边界

旧 Sites 清单属于被保留的演示系统。新规格明确要求 Go、PostgreSQL、Temporal、FFmpeg 自托管部署；Cloudflare Worker 的 128 MB 隔离运行环境不能运行这套完整服务。新应用不复用旧 Sites runtime，也不把仅静态前端的部署称为完整服务。部署产物为 Compose 和本机启动器。

## 凭据与验收

环境中未发现 `OPENAI_API_KEY`，旧 `server/` 未发现含该凭据的环境文件。遵照开发命令第 0.3、12.6、25 章继续本地实现和可区分的 mock 故障测试。真实模型生成、模型保护能力和付费集成在有证据前始终为未验证；不读取个人 Codex 凭据。

四条操作链的设计检查为首次视觉制作、动画预演、音乐优先素材编排、定向返工。共有风险是把占位当生成、把项目默认 take 当全部 Clip、切选区改变已发任务、撤销覆盖后续修改。对应由显式占位、使用实例 ID、冻结 scope、条件逆命令约束。
