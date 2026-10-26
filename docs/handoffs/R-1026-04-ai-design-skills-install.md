# R-1026-04 双机设计技能安装

## 2026-10-26 GitHub 需求同步与编号校正

本轮跨分支需求接收、编号映射与未完项见[统一交接](R-1021-09-requirements-from-other-computer.md)。

本页现行编号为 **R-1026-04**。它从已推送的 `origin/codex/ai-design-skills-20261026` 冻结提交 `06a356ac73bcc9563f9d558842bf9adf1e133476` 导入，原文件为 `docs/handoffs/R-1026-01-ai-design-skills-install.md`，原分支编号为 R-1026-01。[冻结原件](https://github.com/SKYMIRRORA/orafo/blob/06a356ac73bcc9563f9d558842bf9adf1e133476/docs/handoffs/R-1026-01-ai-design-skills-install.md)保留原始身份与行文。

| 身份 | 现行处理 |
| --- | --- |
| 来源分支 `06a356ac73bcc9563f9d558842bf9adf1e133476` / 旧 R-1026-01 / 原安装交接路径 | 映射到本页 R-1026-04；保留同一安装需求、原话与历史回执 |
| 主线 R-1026-01 | 继续指向 [CodeGraph 安装与索引](R-1026-01-codegraph-install.md)，不被本安装记录替换 |
| R-1026-02 | 保留[智能体运行闭环优化设计与实施](R-1026-02-agent-harness-design.md)，不与设计技能安装混用 |
| R-1026-03 | 保留[智能体架构咨询](R-1026-03-agent-architecture.md)，不与设计技能安装混用 |

这是不同分支独立分配同号后的**编号碰撞校正**，不是用户改口，不撤销或重做原安装。以下同期正文内保留的 R-1026-01（包括当时落账与推送说明）均是来源分支的旧技能安装编号，按上表映射为 R-1026-04；它们不表示 CodeGraph，也不表示原分支已经合入主线。

本次接收起点为主线 `df4bf8d73c73debdff127f5f4d43e8fe8f307882`，接收工作位于 `codex/requirements-reconcile-20261026`；本轮后到的 fresh 主线为 `51f20b1e4f0722b7e1b07b9761504d5049ee3e21`，其已保留 CodeGraph 01、运行闭环 02、架构咨询 03，本页 04 不替换它们。本轮仅同步 GitHub 已推记录，未 SSH 到另一台电脑、未重新安装技能、未复核远端会话或重跑下列检查。两机文件字节、版本、安装退出码及本机后来发现两技能均是原分支回执；远端下一会话发现和具体设计效果仍未亲验。安装在各机用户目录的技能文件与配置不随 Git 自动同步，记录入库不代表产品页面、创作技能或服务已经更新。

原交接末段还有“用新技能优化页面、多开发聊天代码未进本机 localhost:5173”的后续内容。该段是原代理对后续用户要求的**转述**，没有保存完整原话；本冻结分支未见其独立编号、具体页面目标或验收范围。原文称“单独登记”保留为历史陈述，不能据此认定当前已完整落账或已交付。本轮将该线索交回集中需求同步继续追溯，既不丢弃，也不推定具体视觉方案已选或已实施。

以下为同期安装记录（标题按现行编号校正，原始安装证据与后续转述保留）。


## 任务与分工

| 字段 | 本轮记录 |
| --- | --- |
| 需求与原话 | 2026-10-26 用户给出 `https://github.com/elayadesign/ai-design-skills.git`，要求“装上这个skill 给qianye@10.88.0.6的也装下”；本页为当前对话摘要，非完整聊天导出 |
| 完成标准 | 两机安装仓库内两项实际技能，保留其他用户技能，核对同一版本及文件完整性 |
| 系统位置与实际接入 | 开发工具个人技能安装，直接服务 qianye 的 Codex 设计任务；不涉及 ORAFO 产品模块设计、页面、接口、对象或闸门变更，六项功能设计检查不适用 |
| 机器与工具 | 本机 Windows / Codex；远端 Windows / `qianye@10.88.0.6`，通过现有 SSH 连接 |
| 更新时间 | 2026-10-26，Asia/Singapore |
| 分工 | 根代理安装和集成；远端代理检查、安装与核验；记录代理仅补本独立工作树文档 |
| 文档分支与起点 | `codex/ai-design-skills-20261026`，基线 `6e1770fd92aef01f0f03a0fac5b4656b3037471f`；原共享 master 的未提交改动保留 |
| 主仓与推送 | `origin=https://github.com/SKYMIRRORA/orafo.git`；根代理审查后先推任务分支，再基于 fresh origin/master 正常集成；Gitee 未操作 |
| 范围 | 两机用户技能目录，以及本任务 README、规则清单、台账、模块补注、OpenWolf 交接与生成进度投影 |

## 安装结果与实际使用

来源固定为 [elayadesign/ai-design-skills](https://github.com/elayadesign/ai-design-skills/tree/a2735a3eaf092eaaffb6dc17df25de33ef3bd048)，提交 `a2735a3eaf092eaaffb6dc17df25de33ef3bd048`。该提交含两项技能，两机均安装到各自的 `C:\Users\qianye\.codex\skills\`。

| 技能 | 文件大小 | 原始 SHA256 | Git blob |
| --- | --- | --- | --- |
| `landing-page-design/SKILL.md` | 18801 字节 | `203569792660AB6D71DCB2E4FA673C0C7A0DF7C99801D04AB419A4CB08ACEB2C` | `39caa206ac2b179b110562db65e3e3c79a759fb5` |
| `design-to-motion/SKILL.md` | 39109 字节 | `12240F8065147F3623424CF38BC198A94857441446736BB449429451D87A3D55` | `b7326add823b585689f065a83e7b6b3aadc252fa` |

下一轮对话可以点名 `landing-page-design` 做落地页设计，或点名 `design-to-motion` 做设计动效。文件安装已完成，进度有边界；本机已在本轮后续技能目录中发现两项；远端下一轮实际发现和两端具体设计任务效果尚未亲验，不能据此宣称设计质量已验收。

本机使用系统 `skill-installer` 的 `install-skill-from-github.py --repo elayadesign/ai-design-skills --ref a2735a3eaf092eaaffb6dc17df25de33ef3bd048 --path skills/landing-page-design skills/design-to-motion --dest C:\Users\qianye\.codex\skills` 下载原始文件。远端未发现可用 Python，无须新增运行时；先通过 SCP 传输本机官方安装器取得的原始 LF 文件至唯一临时目录，校验源文件并确认没有同名目录后复制安装，最终再校验两项。远端默认 SSH shell 为 cmd，检查和安装使用 PowerShell 编码命令。

Git 克隆在 Windows 上可能转换 CRLF，克隆工作区文件的 SHA256 与下载原件不同；本机下载原件的 `git hash-object --no-filters` 与固定上游 blob 精确一致，两机原始 SHA256 也一致。

## 验证与边界

| 实际操作 | 结果 | 未覆盖 |
| --- | --- | --- |
| 固定提交检查仓库技能目录 | 仅两项目标技能，与安装范围一致 | 未安装其引用的其他独立仓库技能 |
| 本机官方安装器、UTF-8、name/description、SHA256、Git blob 核验 | 两项通过 | 尚未执行具体设计任务 |
| 远端 SSH/SCP、UTF-8、name/description 与 SHA256 核验 | 命令 exit 0，两项与本机原始字节一致 | 下轮技能发现尚未亲验 |
| `npm run features:build` / `features:check` / `data:home:check` | 均通过；117模块/108现行需求、792细项，原历史缺口保留 | 不替代业务测试 |

技能本体留在各机用户目录，不提交到 ORAFO 仓库。未修改远端项目、服务、凭据、其他技能；未启动模型任务，原费用、采用、unknown 和部署范围保持。安装不等于产品创作技能已上线。

## 提交与接续

需求台账、模块补注、README、AGENTS、CLAUDE、全局交接和偏好按 R-1026-01 同步；没有新增产品模块、操作细项或业务依赖。根代理已复核文件范围和上述检查，任务记录沿 `codex/ai-design-skills-20261026` 提交推送，实际提交可从该分支历史核对；主线由根在后续页面整合时统一正常合入。

用户已在本轮后续要求用新技能优化页面，并指出多开发聊天代码未进本机 localhost:5173；该新增页面与交付流程任务单独登记，不改变本安装范围。两个技能可点名使用。若后续技能未被发现，先核对对应机器实际用户目录和 Codex 加载结果，不盲目覆盖原项目规则或整份用户配置。
