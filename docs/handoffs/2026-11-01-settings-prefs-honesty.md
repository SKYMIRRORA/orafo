# R-1101-07 设置页记忆偏好诚实

日期：2026-11-01，Asia/Shanghai。独立工作树，零 push。

## 任务与分工

| 字段 | 填写 |
| --- | --- |
| 需求编号、现行要求来源 | R-1101-07。Heidi 2026-11-01 约 20:04：settings/prefs 诚实与空失败，非 TOP6 |
| 任务目标与完成标准 | 个人智能体设置里的记忆偏好开关能区分读取中、已确认开/关、读取失败、未登录、无权、保存中、保存失败、版本冲突。定向 vitest 通过。本地 tip |
| 系统位置与实际接入 R-1023-04 | 不适用。本片只改设置页偏好视图，不接制作、采用或 Run |
| 未授权 / 未验收范围 | 零 push。主站未发布。浏览器实页未跑。外观、水印、插件账号偏好未改。soft-preview / retrieve 未改。TOP6、payment、G-04、Decision、GPU、Comfy、lipsync、deepseek-harness、face、canvas-deep 未做。WO-10、bot↔bot、goals#18 保持 PARK。Batch19/32/33/47 已合内容未重做 |
| 负责人、机器、开发工具 | E66-orafo My Machines worker，Cursor |
| 更新时间 | 2026-11-01 Asia/Shanghai |
| 统一开发计划条目 | 未改 plan.json。本片是预览分支上的独立薄片 |
| 轮流 / 已明确分工的并行模式 | 与「FE honesty next slices」并行。本树只动 settings/prefs |
| 当前分支、基线提交 | `cursor/settings-prefs-honesty-b89a`，基线 `00012397bdf21b870c58a8e61f146c234b8402bd` |
| 当前主仓与保留的历史远程 | origin=`https://github.com/SKYMIRRORA/orafo.git`。本片未 push |
| 分支上游与默认推送目标 | 本分支无上游。按本任务零 push，不推 master |
| 允许修改的文件 / 模块 | `web/lib/orafo/personal-memory-prefs.ts` 与其测试；台账、README、CLAUDE、AGENTS、本交接、`.wolf` 会话记录 |
| 并行任务、共用文件负责人、集成人 | soft-preview 由另一 agent。本片不改其主路径，不合并 PG tip |

## 关键对话上下文

- 来源是本轮任务说明，摘要如下，不是聊天全文导出。
- 原话要点：进度太慢，把 settings/prefs 诚实与空失败交给 Cursor；基线约 `00012397b`；独立 worktree；零 push；TOP6 HOLD；禁区与 PARK 保持；交付 CLEAR tip SHA、测试结果、handoff 路径，并说明改了哪些 settings/prefs 面。
- 决定：只做个人智能体设置上的记忆偏好这一块。预览 tip 的设置页已经调用视图函数，函数本身不在该 tip 上，401 文案被收成普通读取失败。

## 改了哪一面

| 面 | 位置 | 本片 |
| --- | --- | --- |
| 个人智能体设置 · 使用个人记忆 | `personal-agent-settings.tsx` 已有接线；视图在 `personal-memory-prefs.ts` | 补回开关视图。`data-surface` 使用 loading、ready、load-error、unauthorized、forbidden、saving、save-error、revision-conflict |
| 审阅入口的偏好分类 | `personalMemoryIntentPrefsEntry` | 库函数补齐，并加上 unauthorized。审阅页组件本片未改接线 |
| 个人智能体对话里的同一分类函数 | `personal-agent-workspace.tsx` 已调用 `personalMemoryPrefsSurface` | 文件未改。401 文案经过该函数时，surface 变为 unauthorized |
| 外观、水印、插件、预算、生成方式 | `account-controls.ts`、`personal-controls.tsx` | 未改。读取失败仍是一句「偏好暂时无法核对」；revision 为空时对话框仍显示默认勾选，输入禁用 |
| 工作室模式偏好 | `studio-shell-mode-switch.tsx` | 未改 |
| soft-preview / retrieve | — | 未改 |

## 诚实规则

- 正在读取：未勾选，禁用，文案「正在读取个人记忆偏好…」。
- 服务器回执 revision 0 且开关为真或假：ready。开写「已开启」，关写「已关闭」。这是已确认的值。
- 读取失败：未勾选，禁用，可重新读取。文案保留「不会假装本地开关已同步」。
- 401：unauthorized。文案「请先登录后再读取个人记忆偏好」或「请先登录后再保存个人记忆偏好」。读取时未勾选。保存时保留上一次已确认的勾选，并禁用到重新读取。
- 403 读取：forbidden，可重新读取。
- 403 保存：仍是 save-error，保留上一次勾选。
- 版本冲突：revision-conflict，禁用，可重新读取。
- 过期 token 的 GET/PUT 不落盘。PUT 进行中的旁路 GET 不覆盖；冲突后的刷新 GET 可以落下。

## 当前进展与证据

| 验证命令 / 实际操作 | 环境与范围 | 实际结果 | 未覆盖部分 |
| --- | --- | --- | --- |
| `web` 目录 `..\node_modules\.bin\vitest.cmd run lib/orafo/personal-memory-prefs.test.ts` | 独立树，本机 vitest 5.0.4 | 1 file，19 passed，约 1.26s | 浏览器实页、主站 |
| 同目录再跑 manager / intent / settings tip-stow | 相邻回归 | 4 files，76 passed，3 failed | 3 个失败在基线 `00012397b` 上已存在：设置 tip 收纳断言与 `page.tsx` 不一致；`personalMemoryMutationErrorMessage` 不是函数。本片未改这些文件 |

基线 tip：`00012397bdf21b870c58a8e61f146c234b8402bd`。

本片源码 tip：见文末「Tip SHA」。

## 停点

- 账号外观、水印、内置连接偏好的 401/403 与默认勾选仍是下一片。
- 审阅页尚未把 `personalMemoryIntentPrefsEntry` 画到界面上。
- 主站、共享部署、视觉签收不在本片。

## Tip SHA

Full: `b818dfdd16a68ddd62989167971fcb040fc227fb` / Short: `b818dfdd1` / Parent: `00012397bdf21b870c58a8e61f146c234b8402bd`.

The handoff pin is the next commit on this branch. That pin is the chain head and is not embedded in this file.

## Confirmation

- zero push
- no PR
- memory preference toggle on the personal-agent settings surface only
- preview checkout `preview/bot-integrate-20261031` left on its own dirty tree
- soft-preview and the PG tip were not touched
