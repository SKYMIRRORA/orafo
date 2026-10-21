# 结构合同与规范反例

2026-10-21，R-1021-13。仅用于审阅设计，不是运行接口、SDK或上线验证。

所有合同采用JSON Schema Draft 2020-12。命令按operation判别，字段与嵌套对象闭合；自由JSON不能夹带actor、批准、执行成功、收费和检查通过。数量限制是本合同建议值，不等于现有profile或实际资源能力。

| 合同组 | 范围 | 语法与案例 | 领域检查说明 |
| --- | --- | --- | --- |
| 公共核心 | 13类保存、计划、准备/确认、观察、采用、返工和交付 | [schema](creative-command.schema.json)、[cases](cases.json) | 下述局部规范模型 |
| 核心扩展 | 7类Brief修订、导入、编译、显示布局、能力编译、私人预设和归档 | [schema](core-extensions.schema.json)、[cases](core-extensions-cases.json) | [合同说明](core-extensions-contracts.md) |
| 商业与图层 | 25类主资产、SKU/事实、Offer、品牌、蒙版/图层、模板与变体 | [schema](commerce-operations.schema.json)、[cases](commerce-cases.json) | [合同说明](commerce-contracts.md) |
| 叙事与时序 | 8类文稿补丁、视觉检查、动态画格、镜头、预演、视频、声音及涟漪预览 | [schema](story-operations.schema.json)、[cases](story-cases.json) | [合同说明](story-contracts.md) |
| 逻辑响应 | 保存、待确认、已提交、原结果、拒绝与未知的判别 | [schema](command-result.schema.json)、[cases](command-result-cases.json) | [合同说明](command-result-contracts.md) |

[registry.json](registry.json)是唯一设计目录，53个命令不重复登记；每组runtimeAvailable固定false。结构已登记、adapter已实现、准入验收通过、当前可用须分开保存。本目录不创建真实HTTP、Agent工具、模型能力、profile或任何运行权限。后续字段/操作应升版本或新增明确定义的分支，不以开additionalProperties代替合同。

cases.json先以strict-json反例检查重复键、非有限数和尾随数据，再以schema样例验证形状；semantic-spec样例提供合成的服务端事实，用局部规范模型表达跨字段和状态准入。serverFacts不是客户端请求字段，实际服务不得信任客户端传这些布尔值。此模型不覆盖全部领域规则或错误优先级，更不提供鉴权/计费实现。

validate.py依赖[requirements-dev.txt](requirements-dev.txt)，开启FormatChecker，并禁止网络引用。可在自己的隔离环境安装后运行；当前机器依赖只放在被忽略的.local/r11-design-validator/vendor，不提交第三方包或改产品依赖。它依次检查目录/分支对应、结构合法性、正反案例、局部规范守卫及四篇正文中的实际请求示例。商业正文的请求片段使用显式合成信封校验，报告单列数量；这不是运行adapter。

```text
python validate.py
python validate.py --report /absolute/local/report.json
```

规范检查通过只说明这些合同样例自洽。实际接线必须在真实服务中验证权限、事务锁、CAS、原Run恢复、报价、账本与候选归属，并以真实媒体验证内容。

响应中的状态和费用只引用原系统事实；schema通过不证明回执可信、原ID相同、报价有效或实际已支付。unknown只查询原身份，同ID异参拒绝；响应语法不提供重发收费请求的许可。原/r11/合同ID保留稳定，需求现行号已归一R-1021-13，具体碰撞更正见总交接。
