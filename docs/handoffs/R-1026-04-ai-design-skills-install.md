# R-1026-04 双机设计技能安装

> 本轮GitHub接收同时保06a356ac原安装记录、旧R01→现04来源映射及当前机两SHA核对，见[完整跨机需求](R-1021-09-requirements-from-other-computer.md)。本页采用后到主线对R05界面/R06统一交付的现行编号，不回写历史sidecar；来源机部署不当此机重新部署。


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

下一轮对话可以点名 `landing-page-design` 做落地页设计，或点名 `design-to-motion` 做设计动效。文件安装已完成，进度有边界；本机已在本轮后续技能目录中发现两项，并使用 `landing-page-design` 完成 R-1026-05 页面整理，设计任务单列验收。远端下一轮实际发现与设计效果尚未亲验；页面用户视觉仍待评阅，不能据此宣称设计质量已获认可。

本机使用系统 `skill-installer` 的 `install-skill-from-github.py --repo elayadesign/ai-design-skills --ref a2735a3eaf092eaaffb6dc17df25de33ef3bd048 --path skills/landing-page-design skills/design-to-motion --dest C:\Users\qianye\.codex\skills` 下载原始文件。远端未发现可用 Python，无须新增运行时；先通过 SCP 传输本机官方安装器取得的原始 LF 文件至唯一临时目录，校验源文件并确认没有同名目录后复制安装，最终再校验两项。远端默认 SSH shell 为 cmd，检查和安装使用 PowerShell 编码命令。

Git 克隆在 Windows 上可能转换 CRLF，克隆工作区文件的 SHA256 与下载原件不同；本机下载原件的 `git hash-object --no-filters` 与固定上游 blob 精确一致，两机原始 SHA256 也一致。

## 验证与边界

| 实际操作 | 结果 | 未覆盖 |
| --- | --- | --- |
| 固定提交检查仓库技能目录 | 仅两项目标技能，与安装范围一致 | 未安装其引用的其他独立仓库技能 |
| 本机官方安装器、UTF-8、name/description、SHA256、Git blob 核验 | 两项通过；本机已用 landing-page-design 完成 R-1026-05 设计任务，单列验收 | 远端具体设计任务与效果未验 |
| 远端 SSH/SCP、UTF-8、name/description 与 SHA256 核验 | 命令 exit 0，两项与本机原始字节一致 | 下轮技能发现尚未亲验 |
| `npm run features:build` / `features:check` / `data:home:check` | 均通过；117模块/108现行需求、792细项，原历史缺口保留 | 不替代业务测试 |

技能本体留在各机用户目录，不提交到 ORAFO 仓库。未修改远端项目、服务、凭据、其他技能；未启动模型任务，原费用、采用、unknown 和部署范围保持。安装不等于产品创作技能已上线。

## 提交与接续

需求台账、模块补注、README、AGENTS、CLAUDE、全局交接和偏好按 R-1026-04 同步；没有新增产品模块、操作细项或业务依赖。根代理已复核文件范围和上述检查，任务记录沿 `codex/ai-design-skills-20261026` 提交推送，实际提交可从该分支历史核对；主线由根在后续页面整合时统一正常合入。

用户已在本轮后续要求用新技能优化页面，并指出多开发聊天代码未进本机 localhost:5173；该新增页面与交付流程任务单独登记，不改变本安装范围。两个技能可点名使用。若后续技能未被发现，先核对对应机器实际用户目录和 Codex 加载结果，不盲目覆盖原项目规则或整份用户配置。

编号校正（2026-10-26）：本任务分支06a356ac曾登记R-1026-01；fresh主线ffbabe9a已由另一聊天先用该号登记CodeGraph。现将本设计技能安装校正为R-1026-04，后续UI与交付流程分别为R-1026-05/R-1026-06。仅消除并行撞号，用户目标未变，不标改口，不改写已推送历史。

2026-10-26最终校正：fresh主线51f20b1e已占R02/R03，本安装最终沿R-1026-04；UI及主页面交付为R-1026-05/R-1026-06。仅消除并行撞号，不改写06a/c0历史。
