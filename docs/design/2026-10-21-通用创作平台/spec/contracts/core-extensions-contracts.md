# 核心七项扩展命令合同

2026-10-21，通用创作平台现行需求 **R-1021-13**，**只定规则**。本合同把 [01 核心与执行开发规格](../01-核心与执行开发规格.md) 的七个待登记 operation 变为严格的请求 schema 与可复验样例，独立于 core13、commerce、story。登记设计合同不表示实现了路由、数据库迁移或执行工具，也不扩旧 profile、费用、采用、首帧、unknown 或真实交付门禁。

## 1. 文件与身份

| 文件 | 责任 |
| --- | --- |
| `core-extensions.schema.json` | 自包含 Draft 2020-12 请求合同，7 个 operation 分支，不引用其他 schema 或网络 `$ref` |
| `core-extensions-cases.json` | 从原文 7 段请求提取的正例及额外正反例，统一 `expected.stage=schema` |
| 本页 | 对齐记录、字段边界、语义待办及验证证据 |

Schema 的 `/r11/` ID 沿初稿系列保持稳定；现行需求编号写 R-1021-13。元 schema 与 `$id` 的 URL 是标识符，验证无需请求其地址。

公共信封固定 `schemaVersion=orafo.creative.command/1`、operation、commandId、scope、expectedRevisions、payload，全部必填且没有额外字段。scope 固定 workspaceId/projectId/branchId。actor 由认证会话注入，不允许客户端写 actorId 或把审批/执行状态放进 payload。

ID 延用 core13 文本 ID 语法：1–128 个字符，首字符字母/数字，后续可字母/数字/点/下划线/冒号/连字符，因此保留原例 `brief-demo` 等阅读 ID。真实适配器仍按被调用对象的 UUID/文本 ID 类型处理；本合同不强制改全库主键。它与 commerce 独立示例采用的 UUID 子集互不强行改写。

Ref 固定 id/revision/kind，并按槽位限制 kind。revision 和 CAS 值都是 **1–9007199254740991** 整数，不接受0、浮点、latest或不安全整数。新建对象尚不存在时不放进 CAS，使用 commandId 幂等及服务端唯一性/不存在检查。Schema 检查向量条目类型，实际父对象、模板和所有已读取资料的完整 CAS 闭包由服务端计算复核。

## 2. operation 与字段合同

| 模块 | operation | 请求合同 | 仍须语义核对 |
| --- | --- | --- | --- |
| M01 | `brief.revise-spec` | briefId、非空 typed patch、confirmAssumptionIds | 字段来源、假设原摘要、真实确认者、交付键唯一与本次操作必填项 |
| M02 | `source.import` | importId；uploadSessionId 或 media；parserProfile、mode；可选列映射/表头行 | 上传状态、字节/hash/格式、解析器可用性、列归属、覆盖范围；不得自动模型回退 |
| M07 | `plan.compile` | creative-plan planRef、非空且不重复 unitIds、recipe-lock recipeLockRef；mode仅 prepare-only | 图闭包/环、完整读取、角色工具/profile权限、固定输入、共享适用性 |
| M08 | `view.layout.patch` | viewId、moves；可选 viewKind、zoom | 原board item与objectId归属、原CAS及编辑权限；不改创作顺序 |
| M14 | `capability.compile` | 业务 operation、targetRef、capabilityRef、configurationId、references、requested、allowLosses | 真实能力/profile、组合限制、原始送模内容与摘要、损失确认；不派模型 |
| M23 | `preset.save` | recipeRef、methodSelection、严格 parameters、visibility仅 private | 安装/依赖锁、recipe profile、用户可读资料；不创建 invocation 或公开发布 |
| M24 | `lifecycle.archive` | entity/asset/candidate targetRef、mode仅 archive、expectedUsageDigest、reason | 引用与保留政策、原权限、活跃任务及真实usageDigest；不硬删字节 |

上述仅七个新增扩展；原文中的 brief.patch、layout.patch、execution.confirm、candidate.adopt、rework.prepare、delivery.prepare 继续由原 core13 文件负责，不在这里重复定义。返回对象和状态快照没有混入命令用例。

## 3. Brief：草稿可未知，尺寸不能偷换成执行能力

patch 只接受 originalIntent/sourceMessageRef/decisions/assumptions/workflowKinds/modality/deliverables/acceptanceRefs/mandatoryFileKeys。原话1–20000字符，决定/假设每项固定 id/text/sourceRef，不能附带 confirmed 或审批布尔。五个 workflowKinds 为 comic/drama/film/commerce-image/commerce-ad，modality 独立为 image/video/mixed。

deliverable 是完整记录，固定 key/kind/quantity/width/height/durationTick/timebase/language/format/editableLevel/scopeRefs。kind 只有 image/video/audio/package；quantity 1–10000或null，宽高为正安全整数或null，durationTick为正安全整数或null，timebase 1–192000或null，editableLevel为viewable/native/exchange。null 保留未确定，不转0、不猜数量。这里只允许保存草稿；宽高/时基组合、视频时长和本次交付需要哪些项，由后续准备准入检查。

**width/height 不设16384或其他单边像素上限。** 20000×1 的草稿正例应通过结构，9007199254740992、0或小数宽高须拒绝。执行必须按实际 MaxFramePixels、画幅、编码器、profile、供应商资源组合复核，并用溢出安全乘法；通过安全整数形状不表示可分配该尺寸内存。

format 采用有限长度格式键，language采用语言标签形式；真实格式版本、语言支持、exchange损失和必交文件均由注册表及交付器解释。Schema 不因用户写了一个格式键而创建对应导出器。

## 4. 导入：上传会话和现有资产二选一

source.import 的 oneOf 明确两种来源：

1. uploadSessionId 分支必须带 name（1–255字符）、declaredBytes（正安全整数）、declaredSha256（64位小写十六进制）；不能同时带 media。
2. media 分支必须带 assetId/sha256，不能同时带 uploadSessionId。已有媒体资产不要求客户端重新声明原文件元数据，实际名称/大小/格式从资产登记取；如提交申报值须与登记比对。

没有来源或同时提供两种来源都拒绝。声明值并非已核事实：上传服务须核实际字节/hash，parser不得相信扩展名或任意URL。parserProfile.kind固定parser-profile，mode仅metadata/text/chapter/product-table/layout/timeline/scene。

columnMap 是最多100项的闭合动态字符串字典：字段键有语法限制，列名1–255字符；不接受对象、脚本或路径表达式。headerRow为正安全整数，省略时由已声明导入器规则取1；不把Schema注解当执行默认。真实字段注册、列存在/重复映射、表头歧义、SKU/单位确认及源行身份仍由导入器核。

原文还有接受mapping、selections、coverage等流程，它们没有在本文件发明新operation；完整请求/响应合同仍待登记。解析成功不能直接当事实冻结、正文采用或已读完全文。

## 5. 视图与能力编译：字段精确，事实另核

view.layout.patch 使用原请求 moves 结构，每项固定 boardItemId/objectId/x/y/width/height，可选z。x/y在±1000000内，宽高正number，允许有限小数显示位置；每批1–200项，zoom为0.1–4。viewKind是canvas/list/storyboard/layers/timeline/scene。客户端不能通过moves写sequenceIndex、card.success、采用或计划顺序。objectId必须经原board item解析并在锁内核归属，显示布局不代替语义Ref。

capability.compile 的**外层 operation 固定为 capability.compile**；payload.operation 是待编译的业务操作名，例如 video.image-to-video，保留这一字段名以匹配原例。它采用限定命名语法，是否注册/可用须实际能力目录判断，不因名字形状通过就授权。

references 每项固定 role/media，首批角色限定identity/product/scene/style/motion/firstFrame，必须由对应适配器显式支持。video.image-to-video 额外要求至少一个firstFrame输入；其数量、尺寸、格式、required来源及是否可附其他角色，继续按具体能力检查。

requested 只接 durationTick/timebase/aspectRatio/width/height/audioPolicy；时长与时基必须成对，宽高必须成对，整数均在安全范围内；宽高同样不设16384边长限制。audioPolicy 首批合同定义 mute/preserve/generate，实际是否支持音频须独立能力、报价和profile核验。额外provider参数、apiKey、任意prompt对象、seed或自带成功结果一律拒绝，不直接透传。

allowLosses 是唯一且有限长度的注册损失代码列表，语法大写字母/数字/下划线。代码是否真实存在、用户是否看过本次具体损失、是否对应同一编译版本，以及事实/权限硬约束不能被豁免，仍由语义守卫核对。不能把一个通过字符串语法的代码当批准。

## 6. 预设与归档的封闭范围

preset.parameters **只允许 defaultAspectRatio 和 copyLanguage**，至少一项；不接自由 parameters 对象，不接quoteToken、私人候选、脚本、路径或其他控制。methodSelection必含installId/expectedRevision/dependencyLockId，visibility固定private。未来参数必须版本化登记；不能先开放任意键再寄望运行时忽略。

lifecycle.archive 首批仅entity/asset/candidate，mode固定archive，不接purge/delete。expectedUsageDigest是预览依据，服务端须在事务中重新核引用、权限和保留策略；客户端传referenceCount=0也无效。该命令不处理Run、不释放unknown hold、不删除原件。其他资源kind及恢复/reconcile的具体命令应各自登记，不能靠放宽Ref.kind混过。

## 7. 原文同步与显式补充

| 对齐处 | 本轮决定 |
| --- | --- |
| M01原表写 width/height 1–16384 | 改为正安全整数或null，按实际MaxFramePixels及能力组合准入；保留高于16384的结构正例 |
| M02段落同时要求申报元数据，原例用现有media未提供 | 明确上传会话分支申报必填；现有资产从登记读，不强改原例 |
| M08段落写placements.objectRef，JSON用moves.boardItemId/objectId | 字段段落统一为请求的moves；服务端解析固定对象，UI坐标不写创作语义 |
| 原文七扩展仅I/O未登记 | 本轮登记此独立schema；不加入core13，不宣称API实现 |
| requested音频策略、参考角色与损失代码无完整组合表 | 本合同给出有限字段/初始角色与策略；组合/注册/实际可用性仍待能力守卫合同，不能冒充已实测 |

除上述对齐外，所有新增字段上限都属于设计合同建议，并非现有runtime限制。首批未给出字段、类型或可解释语义的扩展会被拒绝，后续通过有版本合同增加。

## 8. 验证证据与未完成项

使用本机 `.local/r11-design-validator/vendor` 的 jsonschema 4.26.0，先 Draft202012Validator.check_schema，再用 Draft202012Validator+FormatChecker 对每条完整command比较expected.valid。没有安装业务依赖、启动服务或调用供应商。

结果：**88条，14正例、74反例，7/7 operation有原文正例，预期差异0**。额外正例包含高于16384的安全整数草稿尺寸、未知数量/几何、上传会话分支、metadata导入、有限小数视图布局及只存一个白名单预设参数。反例覆盖每个operation客户端actor、额外批准字段、0修订及非法scope，还核互斥来源、错Ref.kind、超安全整数、必需firstFrame、非对称尺寸/时基、任意provider字段、公开预设、脚本/私有结果、硬删及客户端引用计数。

复验沿同目录其他合同的 Draft202012Validator 逐case逻辑；每个case只有id/expected/command，响应/状态/跨租户事实不混入schema阶段。

尚待开发合同：

1. 七operation的成功/错误响应与公共回执、错误detail、changedRefs/impact/nextActions。
2. CAS闭包、scope/撤权/幂等事务、来源摘要与实际读取、假设原摘要确认、MaxFramePixels资源准入及角色工具权限的语义用例。
3. 导入接受mapping、coverage与局部恢复；能力组合/损失注册；预设扩展参数；更多生命周期资源和受限恢复命令。
4. 新operation适配原命令/安装/生产执行落点及兼容性；prepare/confirm/dispatch仍沿原门禁，不能将编译回执当收费批准。

本轮交付请求设计合同与用例；7个命令数量不表示7个可用按钮，也不构成真实资料、生成质量、权限隔离或实际交付验收。
