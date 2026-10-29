# 素材检索第一段：实现与验收边界

## 当前实现

素材库新增“检索内容”，进入独立检索页。页面复用真实 AppShell，项目和方案身份明确；普通结果按不可变原件 ID 分组，字段、段落、转录句段各是一条依据。点击“查看这一处”才发第二个 GET 重新核对当前来源。成功前不显示“已核对”，不载入播放器。

本段只支持字面关键词，覆盖原件资料、UTF-8 文字原件、所选方案已保存转录。没有新增迁移、持久全文索引、向量索引、OCR、画面识别或自然语言查询。源原件读取复用既有存储解析/校验；查询不创建分析或模型任务。

匹配坐标使用 Unicode 码点，先减去窗口的绝对 `startCp`。合法重叠和相邻命中取显示区间并集，服务端命中数不被改写。相同名称的不同 AssetID 始终分开。文字内容经 React 转义，HTML 不执行。

转录原件默认暂停于源时间；显式播放后在源区间末端暂停，退出/切范围移除媒体源。时间或解码验证失败会禁用原生播放控件，不能借原生按钮绕过。媒体请求失败后最多自动 GET 核验一次同一依据：403/404 清除受限正文，200 保留文字和失败提示，不重挂播放器形成循环。`text_changed` 显示时间待复核。

原件资料/文字属于项目，转录属于当前方案。切换范围立即隔离旧结果；迟到响应不能恢复旧来源。证据响应除项目/方案和 AssetID/SHA 外还必须匹配精确 evidenceKey。503 保留旧查询标签，分页503重试同 cursor/页码；409重新搜索。离线不能读取或播放。受限项目与方案404会清正文并关闭筛选。

## 已取得证据

- [设计合同](../design/studio/asset-search-contract.md)、[七轮生图记录](../design/studio/asset-search-generation-record.json)、[自审及根审](../design/studio/asset-search-review.md)。桌面、390、初始/零结果/覆盖不足/503/409/离线/撤权均先经生图与 Root 亲看。
- 7 个模型测试覆盖绝对窗口 Unicode/emoji/CRLF/组合字符、合法重叠区间、不合法范围、同名原件、字面参数和源时间。单次 typecheck 通过。
- [隔离组件 Chrome 验收](../evidence/asset-search-ui-2026-09-21T11-32-03-046Z/result.json)：11 组状态/生命周期检查。HTTP DTO 明确由脚本拦截，不冒充真实权限事务；真实本地合成 MP4 解码。
- [100 原件来源夹具](../evidence/asset-search-fixture-2026-09-21T11-20-51-442Z/fixture-allow.json)：普通工程 ZIP 导入，24 图、8 声音、4 视频、64 文字，100 个 SHA 全部不同；2 份明确合成保存转录，无 ASR 请求。种子和导入项目均已归档；2 个方案独立保存转录。
- [真实整应用主链](../evidence/asset-search-native-2026-09-21T11-29-20-345Z/result.json)：6 组、13 张截图。100 份资料、64 份文字中62可检索（1超大、1UTF16）、4个转录句段，4页66个来源容器无重漏。原文窗口 `startCp=904`，真实重叠高亮、同名文件、方案隔离通过；错方案键返回400 `invalid_argument`。
- 真实媒体从1.2秒暂停、显式播放53帧、2.400858秒停止，关闭时节点脱离且src移除。320/390真实全局导航和长中文原名无横向裁切，底部控件可滚动到达。清除关键词按钮44×44，键盘和实际中心点击通过。
- 本轮浏览器只有 GET，0 模型/ASR 调用。两方案完整 snapshot 前后全等，真实加载的 Vite 模块 SHA 在结果中。原生后端是 Root 的360文件 v2 候选；v3小差异复验另存证据，不覆盖本轮。

## 未宣称完成

真实角色撤权的浏览器链、媒体丢失的浏览器分支用隔离 DTO 验证；服务端权限与坏源由 Root 独立真实PG/HTTP测试负责。不得把二者合写成已经执行的真实用户撤权 UI 测试。

PF18.2/PX18保持 partial。完整规格的自然语言、OCR 区域、画面时间证据、持久全文/向量索引、字幕/时间线定位、检索性能和规模资格、跨项目素材替换影响仍是交付缺口。合成视频中的颜色块及人工保存转录不证明“红色包装出现镜头”的真实视觉检索。

## 复跑

`node scripts/build-asset-search-fixture.mjs` 只创建专属native夹具并归档；`node scripts/e2e-asset-search.mjs <fixture-allow.json>` 对该归档项目只读。`node scripts/check-asset-search-ui.mjs` 使用隔离组件/拦截DTO，不能代替真实后端验收。脚本不打印登录内容；没有凭据或供应商环境写入。

## 最终冻结补充

Root的360文件v3原生候选已在[最终8组/14图](../evidence/asset-search-native-v3-final-20260921-1940/README.md)通过。补前后空白规范化不误标旧结果、保留输入；真实返回原件信息保持第二方案及确切AssetID。最终视频70帧、2.400043秒止，两个方案snapshot全等。4产品+1测试SHA/源副本/typecheck与7unit通过记录见[冻结清单](../evidence/asset-search-frozen-20260921/manifest.json)。Root亲看最终6张指定图通过。

## 生产验收与空态改进

2026-09-21 19:48（UTC+8）Root 发布后，[生产同ZIP夹具](../evidence/asset-search-production-fixture-20260921/README.md)普通导入并归档，100 原件逐个真实下载 SHA 全等。随后[生产整应用8组/14图](../evidence/asset-search-production-20260921/README.md)PASS：真实视频41帧/2.403129秒止，320/390、Unicode、方案隔离和确切第二方案返回均通过，两方案snapshot保持，0浏览器写/0模型。

Root图审提出完整空态多余空卡片的呈现改进；原生产结果保留。单文件条件呈现窄修及[独立native定点6组/5图](../evidence/asset-search-empty-native-final-20260921/README.md)通过，Root审图后于20:01（UTC+8）独立前端hotfix；[生产定点6组/5图](../evidence/asset-search-empty-production-20260921/README.md)通过且Root逐张亲看批准。不将上述现有关键词范围提高为完整PF18.2/PX18交付。
