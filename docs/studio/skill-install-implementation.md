# 项目方法安装与固定依赖

2026-09-21，AI08 / PF19.3 当前子集。设计合同见 [skill-install-contract](../design/studio/skill-install-contract.md)，验收与根审见 [实机 README](../evidence/skill-install-live/README.md)。生产是否发布以对应生产证据为准。

## 对象与命令

037 新建项目安装、不可变依赖锁、命令回执和 Run 一次绑定。已有发布版不会自动取得 enabled 安装。添加保存 disabled；启用检查实际能力、配置标识、现有工具范围；选择固定版是独立 CAS 命令。移除保留 tombstone 与历史，再添加复用原 ID 且默认 disabled。

来源读取、安装列表、同方法固定版本和旧制作均有50条稳定游标分页。普通历史方法列表100条不再限制新的管理器。未读完列表不表示安装不存在；所选安装独立取得权威记录后才开放管理操作。读取失败有独立重读，历史计数未知时不显示0。

新 Run 固定 install ID / revision、SkillRef 与完整 dependency lock，和 Run / outbox 在同事务准入。最终 PrepareAttempt 重新检查项目状态、成员权限、启用状态、原版本撤销与实际配置；切到另一版本不会改写旧 Run。`skill.load` 仅受控读取，不扩展 AllowedTools。旧快捷 invoke 也需要稳定调用方 ID 和相同安装选择。

配置标识包含实际模型、协议、endpoint 路径与已分类非凭据 query。凭据值不保存或参与指纹；密钥轮换不使锁失效，实际路由或模型变化需要重新核对。未分类 query 保守阻塞启用。

## 迁移前原制作

只允许 migration 边界之前、未绑定、原发起者、WaitingInput / Paused 且没有未处理输入或 outbox 的 Run 核对。不能根据 Attempt 行存在判断派发；检查状态、请求回执、产物与用量。已发 / unknown 保留原接管路径，不借绑定再次派发。

绑定固定原 SkillRef 对应版本，保留原预算、账目、state / control / step、创建时间与截止，不创建第二个 Run 或新的推进 outbox。独立 resume 才继续。原预算各维度分别展示；maxSteps 是制作步骤上限，不冒充供应商请求次数或货币预算。

## 浏览器身份边界

安装与方法 Run 各自使用 actor / workspace / project 的原身份记录。真正的 Web Lock 串行化保存；保存后、fresh-session 返回后和 POST 前检查 mounted、scope、输入签名、权限、在线与只读状态。变化发生在同一活跃调用且严格证明尚未进入POST时，在原key锁下只释放该调用的未发送身份并保留输入；进入POST或页面恢复不知阶段则保留原身份，只GET核验。404不是未执行证明。

GET 晚到只清匹配旧身份，然后重读当前 key；另一标签页新意图保持显示，不收起当前草稿或回调旧 onAccepted。异常与原身份跨页面保留。实际浏览器锁等待、归档、卸载、scope 切换和第二标签页都已有限验证。

## 范围与保留工作

当前只支持已有固定三步的单文字 / 单图片方法与受控读取工具。外部包下载执行、跨工作区安装、任意分支并行方法图、EditRecipe / Workflow 完整依赖和自动 schema 迁移仍未实现。安装不等于质量审核，图像路径未在本轮调用真实供应商。完整313需求与440章节仍有后续实现。
