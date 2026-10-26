# R-1020-38 Markdown 宿主遗漏修复与普通 App 验收

2026-10-26。本独立分支 `codex/markdown-host-integration-20261026` 从 `51f20b1e4f0722b7e1b07b9761504d5049ee3e21` 接续，工作树为 `C:/Users/qianye/.codex/worktrees/markdown-host-integration-20261026/orafo`，没有 `.codegraph/`，按条件跳过且未建索引。来源为 `a98bde02748c7b7c8085c2b0faa792d4b27c29e6`，共同祖先 `1fb3fc83f761ac67a8768916b3cb3b509298c611`。

**源码判断来自逐文件/hunk 核对，不来自旧“未部署”文字。** 来源全部业务增量仅为 `platform-messages.css` 与 `skill-detail.css`；主线 51 的两文件 blob 与共同祖先相同，确实未含来源两修复。工作期间后到 `6137d4ac` 的这两文件仍无差异，但它另加消息宿主/全局 UI。本回执只证明下述 **51 冻结包**；与后到 UI 合并后的最终包须由根任务复验，不能套用本轮结论。

本分支恢复来源的两处 CSS：消息正文所有原 id 目标增加 68px 滚动避让；Skill 仅四组头部规则从 700px 扩到 767px，正文、样稿、返回按钮等原 700px 规则保持。实际普通宿主接线已有：Skill 使用同源 inert MarkdownViewer，消息使用安全 MarkdownContent；两页传 inline trigger，Provider 抑制浮动 trigger，无需重复实现。

目视验收又发现现存 320px 主 CTA 被新增帮助文字与工具组挤窄，整页没有横溢仍会截字。本分支只在上述 767px 头部规则补 `flex-wrap:wrap`，并复用既有 `148px` 主按钮最小宽，让空间不足时自然换行。未改文字、字体、中文 16/400/28、色彩、图标、主体结构或业务逻辑；不把修复或代理目视当用户视觉认可。

| 冻结输入与检查 | 真实结果 |
| --- | --- |
| 原 51 包，修正测试 oracle 后的普通 App | 6 PASS / 2 FAIL：1280 消息目标 top32 被工具栏 bottom52 覆盖 20px；720 Skill copy.x144、actions.x40，错开 104px |
| 仅来源两 CSS 的包 | 原 8 项均通过；保留为中间证据，不冒充后来 CTA 文字范围已验 |
| 中间包的 CTA 新断言 | 320 真红：按钮 left16，文字 left2.953125，越出 13.046875px；验证实际文字 Range，而非只看 scrollWidth |
| 最后两属性窄修包 | 1280 / 720 / 390 / 320 的 Skill、消息共 8 App PASS；0 skip / retry / flaky / unexpected；13.140395s |
| 默认专项入口 | 修正默认 dist 指向最终 CTA 包后，清除两个 ORAFO_MD_HOST 覆盖变量完整重跑8项，全部 PASS；默认日志使用新的 `app` 目录，不覆盖中间证据 |
| CTA 与锚点几何 | 320 主按钮为 x16–304、宽288，文字 x122.953125–197.046875 完整在内；1280 章节 top68、工具栏 bottom52，保留16px；脚注/返回原 hash 与焦点保持 |
| 普通显示与保护 | 全文原文与 canonical 输入逐字相同，阅读为 16/400/28；各页单 inline 入口且可开合，浮动入口0；使用弹窗显示 `/600`，未创建；消息保持未读，未点知道了 |
| 实际请求账 | 8 项总 API 写入0、未处理请求0、pageerror0；只读隔离 fixture，无真实数据库、持久消息发布、模型、收费或采用 |
| 相关单元与类型 | 5 文件158项全 PASS；完整 Web 类型检查 exit0。最后只增 CSS 属性，受检 TypeScript 输入未改变 |
| 构建与源码保护 | 原包、来源两 CSS 包与最终 CTA 包各独立 build exit0；972 份 Web 输入中只2 CSS改动，其余无差异；最后972源/2测试与201包文件核对无漂移 |

首次回归还有 3 个旧 `maxlength=600` 假设导致的测试错误。现行输入框故意保留超限原文、显示 `/600` 并在提交时拒绝，不能加截断属性来迎合旧断言。只修测试为现行显示合同并重跑旧包，原首轮 5 红、修正后 2 真红及 CTA 独立真红全部保留。

原始构建、972 源摘要、JSON 结果、请求账、几何、截图和 trace 留本机 ignored `.local/markdown-host-integration/`：`baseline-red` 为首轮，`baseline-red-corrected` 为旧包2真红，`final` 为仅来源两 CSS 的中间8绿，`source-only-cta-red` 为按钮文字真红，`cta-final` 为最后8绿，`app` 为纠正测试配置默认包路径后的完整8绿。普通 Skill / 消息截图已目视复核，真实用户与视觉认可不由截图代填。

未运行或未完成：后到 `6137d4ac` 及其他增量的最终组合 UI、真实账号持久消息详情、精确系统剪贴板、本机共享主服务部署、另一电脑实际取得、用户视觉评阅。本轮不操作原 live、根活动树、已封 CLI 分支或既有合并，不改变 600 字/manual、Runtime、费用、unknown 原 ID、生成或采用闸门。交付 SHA 沿 Git 历史核对，集中进度及最终组合回执由根任务记录。
