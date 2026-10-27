# 后到本地工具入口与输入焦点回归

2026-10-27 UTC，沿R-1021-09/R-1024-03、R-1023-07/R-1025-03同目标接续。基线是已交付的`0f091a2369c9d54371e71ccfec5f12ae39eeeb51`；GitHub后到恢复源为`e18925dc5788f2d56f5f4f78f28ca58f4d65724f`。在独立QA树验证，不操作原脏树、R12合并、共享服务或真实模型。

## 接收范围与拒绝倒退

e189双亲`052056da6aad5e08358abea0c044b8a65561d929`和`2871c63c6c448ec5b6d6bdefa177a453cfa8df79`都已在0f历史中，独有merge仍包含真实新功能，不能标成等价metadata。相对第二父的29路径逐项分类：

- 7Web：五份新local-production client/组件/样式/测试，原project-collaboration宿主和Vite测试include。复用现有公开Production API，不依赖来源机私有兼容API或新迁移。
- 后端五路径：两份与当前主线同blob；两份PG测试新增candidateReview赋值已由主线覆盖；另份旧handoff测试会删除现有diagnostic_ref_collision/digest_mismatch与Digest保护，保当前更严格版本。
- 17文档/投影：保作者新增R07/R25本地两recipe进度、依赖隔离教训与两个bug ID；现行中央文档按当前源码修正，投影重生。作者4477/68、actual682/Zod3与canonical/Zod4、v3白名单和共享窗口仍是来源记录，不冒本轮验收或部署。

普通入口是“项目协作→智能体协助→整理文稿与检查素材”，两种来源明确确认后才创建本地text.prepare/asset.inspect计划。逐候选读取实际全字节并校SHA/MIME后另点签收；签收仅消费原Production input，不保存canonical正文、不登记Asset/Take、不派供应商。结构化稿件/domainProfile继续原专用路径，R02方案→原生修稿/独审/CAS保持。

## 本地工具新组合验证

定向client/组件及邻近专项106通过；完整Web4628通过/3原条件跳过，Studio通过；完整类型和Vite8.3.5生产构建2835模块通过。原chunk/novel混合导入警告保留。

隔离HTTP夹具中的真实普通App宿主7项通过，13.8秒，零跳过/重试：1280/390/320三宽分别走两源确认、两候选逐读逐签；viewer只读恢复原计划；创建和签收丢ACK只GET原ID；换actor与同账号session换代后的晚GET不进入新宿主。三宽截图逐张目视核对，长文/UUID无横溢、末尾可达。断言保零canonical/Take采用与零真实provider，不是共享PG/worker或实际收费质量验收。

最后在先注册全部HTTP再进入editor的正确夹具启动顺序下，完整8项全部通过/15.830秒，零失败/跳过/重试：原7项加帮助返回后同一原结果可读。全组最后两条setup race来自新增PNG在注册路由前被原画布抢先读取，严格unknown断言正确拦住；只修自有夹具顺序。实际7Web逐文件Git blob与e189完全一致，无额外产品补丁。生产包index SHA256 `5398922650ea73842d4ed97c9a6f97d4998b538472e728f2e38023a22e73b8a4`，清单SHA256 `bf6bbddbfb34fac517ee731cd8b2b0ea5339b0400d82a0612007c2fdf0a12490`；该包早于下面焦点补丁，焦点使用独立重建组件包验证，最终组合以新交付CI为准。

首轮自有夹具未插入PNG便修改不存在的Asset，测试停在setup；随后定位器遗漏原details展开，另两类合法只读列表GET未登记。各轮失败保留，分别修夹具数据/点击顺序和精确空数组响应，没有放宽产品权限、未知请求或采用断言。后续帮助往返诊断中的旧按钮名和“核清后pending按钮仍须存在”也是错误测试前提，不当产品缺陷。

## 真实技能浮层焦点竞争

0f的独立分支Source quality [40457569431](https://github.com/SKYMIRRORA/orafo/actions/runs/40457569431)，Linux job122034366390在compact composer阶段4通过/1焦点失败。原master同SHA的[40457479735](https://github.com/SKYMIRRORA/orafo/actions/runs/40457479735)三个job全部成功，说明绿色运行不能排除时序缺陷。原CI没有active-element轨迹，不能把其唯一交错说成已追踪。

本机原keyboard诊断1次及额外30次均通过；这些未作为修复证据。新受控浏览器时钟先选技能，再明确聚焦“更多”，最后释放旧Popover关闭回调，原代码稳定失败：先验焦点已在更多，回调后变inactive，7.3秒。根因是Radix延迟关闭回焦可以覆盖后来的明确焦点。

窄修仅在技能Popover的onCloseAutoFocus检查：焦点已经落到旧层外仍连接的控件时取消旧层抢焦；body、旧层内部或脱离节点保原默认回焦。原键盘焦点与零请求断言逐字保留，无retry或sleep。受控反例修后1通过/1.9秒，最终6浏览器通过/4.5秒，含270/320/390宽、更多菜单Enter/Escape、正常技能Escape回原按钮和草稿保留；邻近单元4通过，整仓类型与2056模块专项构建通过。本机浏览器为Windows Edge，最终Linux结果按新交付CI另核。

源码Git blob：composer-picks `4be3640f2984901a95f561f4001fa8f8d94932d0`；浏览器回归`23b08992f346e8e08b848174a5d77be87309001f`。原红、诊断、绿结果与命令保在本机`.local/assistant-compose-audit/receipt.json`，本地工具各轮回执保在`.local/local-production-integration`，这些未随Git分发，不当另一电脑已取得物理证据。

## 文档与运行边界

统一开发入口/需求总汇直接改掉“普通写作桥待开发”，需求规范直接改掉“#features/CI未接”；初审用户管理/登录未推结论改为其后到真实主线交付。当前DESKTOP-N1GVQUH的GitHub读取、fetch与获准push/双ref回读已成功，旧认证失败保历史，另一端身份与源码ACK仍另记。

最终Git交付、分支祖先、文档/排程检查与准确CI结果见[本轮对齐记录](../handoffs/2026-10-26-code-document-alignment.md)。共享139/140迁移及运行安全升级、actual兼容维护、真实发送/模型作品品质、用户视觉和实体双机接收不由本页单元、夹具或GitHub绿色替代。

## 发布前后到1fa的CI与现行文档校准

最后另取主线1fa4976bbf91b4c0f1f451aa83698983abb30f76：其7Web与本轮逐blob相同，保本轮独有焦点补丁；没有新增Go运行或CLI业务delta，保新资产HTTP测试、message草稿跨平台浏览器选择与作者固定源验收。

新CI接contact-auth专项却未构建独立夹具，静态server仅ready200不能证明HTML存在，clean CI会404。最窄修在原Playwright命令前显式执行node e2e/contact-auth.build.mjs，保条件/环境/权限与原断言。实际验证开始时自有build目录不存在、5349无人监听，无删除旧产物；构建1914模块通过，独占server ready200、HTML200/387字节与新文件逐字一致后正常退出。原17浏览器全过/8.4秒，零失败/跳过/重试；Windows Edge结果不冒Linux已通过。回执本机.local/contact-auth-ci-audit/receipt.json。

R39新用户原话已随1fa保留：名称梦绘星图/somart已选，两组29–34图形仍待评阅；本轮直接修原品牌导读与D-BASE-143旧Elvo未选口径，不替换UI或媒体。Office旧UGC差异方向原记录有误，而两种record写法在本轮实际Zod4.6.7/相同numeric limits均通过，并都拒字符串值与remote-paid；已更正原报告/排程的兼容性误判，保main显式key写法仅为清晰一致性。实际探针node .local/sync-audit-zod-record-probe.cjs，未改产品schema。

新资产纯HTTP专项本轮实际Go1.26.10复跑：`go test ./internal/httpapi -p 1 -count=1 -timeout=2m -json -run '^TestPrivateAssetFileCommittedHeadersPreserveOriginalHTTPBehavior$'`，1顶层/7子例通过，零失败/跳过，package6.446秒；完整Result头中的no-store/nosniff与HEAD/Range/If-Range/304/416行为均核，子进程数据库URL清空、未连PG。准确命令/JSON保本机`.local/asset-header-ci-audit/receipt.json`及`go-test.jsonl`。
