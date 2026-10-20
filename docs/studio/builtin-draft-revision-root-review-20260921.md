# 研究起稿 1.0.1 · 根审与验收边界

2026-09-21。旧方法真实 Run `49bab75f-2718-401c-87d6-3a940119cdc9` 的传输与登记成功，但返回三条句子及额外建议，不符合一条、40字以内的目标。原件和失败判定保留在 `evidence/skill-install-real-provider-4096/authorized-run-1/`。原方法没有要求三条；不能把这次输出误说成旧提示的明确指令。

## 新版本的范围

`orafo.research-draft@1.0.1` 要求按本次目标限定数量、篇幅、语言、格式，未要求时不附标题、解释、建议或核验清单；空白通用简报字段不自动成为必需事实，真实缺失则明确说明，不编造。保留候选未采用的语义。

- 保留1.0.0原文、位置、来源hash `59410934b89ea03a73ca7df892543c84e4c5242e05a2c865e7cff2b68f8af58d`。
- 不改全局Compile、安装选择或已接纳Run。用户须明确选择1.0.1，新版本才进入后续请求。
- Tools、Capabilities、Checks与旧版相同。Checks仍只有非空输出与候选登记，不伪称自动语义质量验证；verification仍为adapter_implemented_live_unverified。

## 冻结与测试

由生产344文件冻结源码叠加 `internal/harness/compiler.go` 和 `internal/harness/builtin_draft_revision_test.go`，得到 `.local/backend-build-2026-09-21T09-59-10-600Z` 共345文件，没有迁移或OpenAPI结构变化。

Root独立运行真实PG定向回归：`evidence/backend-snapshot-2026-09-21T09-59-22-898Z/result.json`，43项PASS、0FAIL、0SKIP。包含两版本同时可见但安装不自动升级、显式换版、旧Run在换版后仍发送旧提示、两次独立loopback HTTP收到各自实际提示与目标，以及既有安装/提示编写/OpenAPI回归。此测试不使用供应商凭据，不代表真实创作质量。

第二位代理只读复审确认差异仅新增1.0.1条目，旧hash及权限/检查保持。真实供应商1.0.1验收将使用独立项目、journal和结果文件，任何后续结果不得覆盖旧版失败记录。

## 18:11真实供应商结果

18:04生产发布后，Root审查独立脚本、预算与实际入口响应SHA后授权一次新Run。首个journal停在方法选择UI预检，0方法提交/0Run/0Attempt；保留其失败图与记录，不能计为供应商失败。修正脚本显式选择1.0.0再选择1.0.1后，在新exclusive journal使用同一次尚未消耗的单Run授权。

`evidence/skill-install-real-provider-101/authorized-run-2/result.json` 为PASS。Run `dd639419-d215-4e10-bef2-32fb62c59fa9` 实际1Attempt，同原目标、MiniMax-M3与配置指纹，固定1.0.1，finishReason stop，请求号及reported用量完整保留（输入754、输出1434 tokens；货币费用未知）。6steps是任务上限，并非一次HTTP硬限制；此次实际观察为一次请求。

真实正文为“ORAFO帮助创作者组织想法、检查候选并保留版本。”，25字符、单行、65字节。原件SHA `d06c86bebda128a43e6053936ca4d0224dbb3dc4cbee3e1f5ccdd4ab8e1ef607`，逐字节等于settled最终正文，只有1候选且未采用，无截取、改写或重试。专属项目已归档。

Root亲读原文并亲看桌面/390正文、真实请求回执与390确认按钮图，通过本次格式和保存验收。手机长文件名挤窄“查看全文”按钮的问题另列窄修；该样本不证明全部创意质量或完整手机可用性，不改变自动检查能力声明。

## 相关候选采用修复

`TakeCompare.tsx` 窄修以实时项目active状态与角色决定采用按钮，并用最新scope、候选、实体revision提交；跨项目/实体或卸载后的晚回执不写入新视图。Root读审完整差异，亲看归档桌面禁用按钮与390归档/viewer截图，批准单文件SHA `1b946a878a5637eb55b66b17b145637e3fc721f695448caefc2b033ee58253b0`。

`evidence/take-compare-archive-native/result.json` 四组通过，包含真实正常采用1POST、实际归档SSE后只读、归档服务端409、真实viewer只读，以及隔离组件晚完成作用域检查；0模型请求。组件无异步预检，通用command队列内部等待期间的状态变化仍由服务器最终守卫拒绝，不声称本组件能取消已进入共享队列的提交。生产复验另记。
