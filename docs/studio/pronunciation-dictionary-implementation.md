# 项目发音词典实现

PF14.2当前实现为用户明确核对的**普通送读文字替换**。不修改剧本/句段原文、不暗换声线或模型、不声称Qwen支持音素、SSML或说明指令。研究/官方协议见 [能力核验](pronunciation-dictionary-research.md)，实际证据见 [验收README](../evidence/pronunciation/README.md)。

## 身份与版本

`pronunciation_dictionaries`每项目/方案独立一份，029迁移。文档保留全部不可变`versions`，`current`引用明确生效的termId/version。词条停用只移除current引用；历史Run仍保留原版本来源。命令历史记录操作者、时间、修改前后。

新命令全部走现有项目事务、角色校验、CAS与幂等命令身份：

| 命令 | payload | expectedRevisions |
| --- | --- | --- |
| `pronunciation.entry.save` | `dictionaryId, entry:{termId,match,note,language,adapter,replacement}` | 新词典id→0或已读取的词典修订；version由服务器生成 |
| `pronunciation.entry.withdraw` | `dictionaryId,termId` | 已核对词典修订 |
| `pronunciation.confirm` | `dictionaryId,selections:[{documentId,segmentId,previewDigest}]` | 词典与全部所选声音文档的已核对修订 |

确认是一个原子命令，任一句变更则全部拒绝。只处理显式选择的句段，默认空选。词条修改重算受影响标记，未命中句段的内容、声音digest和采用Asset保持。项目包/方案复制保留来源但不继承人工确认：新范围必须再核对。

## 读取与回执

- `GET /api/v1/runtime/pronunciation?projectId=…&branchId=…`返回真实dictionary、各声音文档修订、完整原文/送读、固定声线、命中区间、诊断、旧确认及实际音频存在标记。项目共享锁保证词典和句段来自同一个稳定提交边界。
- `GET /api/v1/runtime/pronunciation/commands/{commandId}?projectId=…&branchId=…`只查询本workspace/project/branch三个词典命令的回执，返回`commandId,type,actorId,result`。不会调用Execute。viewer可读，禁用成员拒绝。
- 浏览器pending保存原完整命令。仅GET核验；404/401/403/错误身份/网络错误保留原ID/body。未知不新POST。200身份核对通过后，仅清除已完成动作对应的本机状态，不清掉其他暂存草稿。

## 文字适配与运行

匹配按原文大小写敏感字面值进行。所有范围采用Unicode码点半开区间；emoji计一个码点。只扫描原始输入，不递归处理替换结果。交叠（包括同规则自交叠）、空替换、不支持原生控制、超过当前600码点送读上限时阻止，不截断、不猜优先级。

确认快照固定原文/hash、真实sentText/hash、命中词条完整版本、范围、声线配置、adapter版本和previewDigest。派发时重新编译并比对**完整快照**，不只信任前端flag或复制的digest。未命中规则不进入此句digest；仅说明改动需要重新核对，但实际送读相同不会改变音频digest。

现有`CreateRunRequest.speechSegment`增加`readingId`。`goal`仍是原句；服务器从固定确认读取`Run.speech.text`并交给现有Qwen adapter，不接受调用者另塞自由text覆盖。Run同时保存`speechSegment.text`原文与`sentText/reading`来源。新attempt在项目/成员锁下再次检查；旧ProviderJob票据恢复先行，只GET旧结果。规则变化后的迟到结果标`stale`，保留候选，不能自动采用。

采用与拼接仍使用现有按句工作流。需要当前确认与当前音频digest；确认文字不等于已制作、更不等于音频质量通过。旧句音频仍可作为历史试听。句后停顿仍属于本地拼接快照，不写回原音频。

## UI与控制边界

VoiceStudio的项目发音词典入口打开独立工作面；desktop三栏/390纵向完整句。词条新增/修改不发模型；说明与实际替换分开；无真实命中例句时不灌入示例。未支持原生参数禁用，历史导入意图继续可见并阻止受影响制作。

词条或句段变化保留选中项，但必须重新核对，GET刷新不自动确认。表单的真实旧基线/服务器当前/本机草稿分开；旧本机记录无基线则明确“未保留”。更换保存基线只更新本机，后续保存仍CAS；再次变化禁提交。停用固定已核对版本，不能按服务器最新值静默执行。

忙时防双击、字段只读、Escape/外层关闭受保护。网络错误/权限改变保留输入。暂存返回不删除草稿，回执确认不清除无关草稿。新的图和页面均经过独立设计门禁；实际布局修正和可见性证据单独登记。

## 本轮附带的暂停保护

通用Run新建/新attempt、制作计划父子Run新建、未开始的本地子任务派发已接项目暂停检查。实际测试验证暂停前已进入执行的结果继续保留；暂停不伪装成供应商取消。旧provider ticket读取、既有计划身份回执读取不被新任务门禁误拦。

当前单元/协议/数据库/浏览器证据不包含真人听感判断。真实供应商短句由根代理另行统筹；后续原生音素适配、多语言/Unicode规范化与品牌专属词库权限属于独立扩展，不在此普通文字适配中暗示已支持。
