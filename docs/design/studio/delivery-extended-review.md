# 横竖方成片、说明文件与固定源工程包

## 规格与参考

主文 PF22.1、PF22.2、PX22：横竖版缺件必须阻止交付，封面补件形成新 DeliveryRevision，原文件、原决定与接收记录不改。沿用 Brief 的真实清单、同一固定 ReviewRound 和现有 renderSnapshot。PF22.3–5 的渠道发布/接收回执不因本项自动变为完成。

- [Adobe Project Manager](https://helpx.adobe.com/premiere/desktop/organize-media/create-projects/copy-project.html)：参考从明确的作品范围收集工程与媒体依赖，以及保留可继续编辑的文件关系。
- [Frame.io 文件下载](https://help.frame.io/en/articles/9101084-how-can-i-download-files)：参考原文件与代理文件区分、单文件与固定文件集合下载。此实现是内部固定包，不声明外部发布或客户已接收。

## 可执行契约

1. 现有 MP4/PNG/JPG/SRT 绑定保持兼容。新 role 明确区分成片、封面、字幕、ORAFO可编辑工程、交付说明及其它；任意 ZIP 不自动成为可编辑工程。
2. Brief 宽高可选，不猜用户值；视频按真实尺寸、画幅、时长匹配。横/竖/方使用现有正式 FFmpeg 导出，不能用标题或扩展名冒充。
3. notes 正文随绑定 CAS 保存；TXT/Markdown 均 UTF-8，固定时产生实际 asset，Markdown只展示原文，不执行HTML。保存未触发审核。
4. source-project 只绑定同清单中的一个成功正式成片 renderId。冻结时从该 render 的不可变 Snapshot 收集可编辑内容与依赖，不能读取当前最新版替代。源包复用项目 ZIP writer 与 importer；旧交付辅助包不递归嵌套，真实被依赖的辅助文件不能静默删除。
5. 源 ZIP 在固定之前无实际文件 SHA/大小，预检只显示来源快照/依赖统计；固定生成真实包并核验 bytes 后才登记。缺件、校验失败、过期 CAS、权限撤销均不建立不完整的审核轮。
6. 每个固定文件与同一轮审核 scope 保留，新增文件建立新 DeliveryRevision，不继承旧批准。原包 SHA 应保持。导入源工程产生独立项目，历史审查不成为接收项目新批准。
7. 说明保存上限100000 UTF-8 字节；具体文件/工程大小按实现中的实际限额验证并提示。暂不支持的格式和多份数量继续缺项，不以通用 ZIP 绕过。

## 图稿自评与独立审批

| 图 | 结论 | 实施修正 |
|---|---|---|
| delivery-extended-desktop-v1.png | 已亲看；root独立结构有限批准 | 未保存修改用琥珀，不照绿点。横竖需明确不同render ID及实测尺寸。源范围文案为固定快照的可编辑作品与依赖；只在实际生成后展示 ZIP hash/size。 |
| delivery-extended-states-v1.png | 已亲看；root独立按修正批准 | A/B/C/D是独立状态。处理中不使用红色失败警示；说明是否必须来自Brief。原件校验失败与权限不足按实际错误区分，不能同时推断三个原因。未知只核验原命令。 |
| delivery-extended-controls-v1.png | 已亲看；root独立按修正批准 | Brief对话框只保存到草稿，真实Brief修订仍由外层保存。右侧两卡是不同角色控件示例；工程目录由服务器返回，不能硬编码固定四文件。 |
| delivery-extended-mobile-v1.png | 已亲看；root独立批准文档流底部操作 | 390实际实现需单列，源文件清单使用折叠区域；所有按钮至少44px且在文档流。图是长页面，不声称844高首屏全部可见。 |
| delivery-extended-mobile-v2.png | 已亲看展开来源清单；root独立批准 | 使用原件文件名/MIME与源时间信息，工程内容为实际统计。图上00:00–00:06的含义实现必须注明原件时长或使用的源范围；不将原件总长与Clip范围混同。原件核验是实际只读请求，不形成包；图底部截断表示继续滚动，不照抄固定高度。 |

当前已按批准图实施 DeliveryStudio 与 Brief 交付控件。真实 PG/HTTP 已通过横竖 FFmpeg、说明 UTF-8、固定源图、两次项目 ZIP 导入、旧包哈希与新审核回归；实际浏览器证据见下，图稿不替代这些证据。


## 实施后真实复评

根代理已独立亲看并批准 `desktop-ready-six-files`、`desktop-source-inventory`、`mobile-source-inventory`、`mobile-notes-and-save` 的真实实现。随后补充亲看实际 Brief 成对尺寸、单维错误、390数值输入、弹窗底部和交付 footer；全部由真实请求形成。开发侧回看发现并修复了长弹窗错误不在视口，以及44px通用按钮规则拉长 NumberInput 微调按钮；手机改为44px直接输入，错误聚焦滚入。

源清单展示真实完整原件时长、实际源使用范围与节目范围。清单长于图稿示例时采用文档流列表并可滚动，不缩字号挤成一屏。未生成 ZIP 不显示 hash/size；实际当前作品与固定成片修订分开。真实横竖输出可解码，竖版有黑边，仅证明技术画幅适配，不能冒充重新裁切构图审核。

`evidence/delivery-extended/result.json` 4组与 `controls.json` 2组通过，0页面异常；`backend-result.json` 为8项隔离实库/实际FFmpeg回归，`package-verification.json` 另核对实际下载的六件文件。`supplemental.json` 保留3组当时记录，其中旧幂等 POST 被误标为核验的问题由下述最终回归取代。主路径无模型调用；没有以设计状态板替代实际未知回执。所有新项目归档、临时成员停用。后续生产部署由根代理统一核验。


## 回执恢复独立审查与 v2 修正

`delivery-recovery-states-v2.png`（提示词同名 txt）已由 builtin imagegen 生成并亲看，根代理随后独立批准。A 为可编辑同一操作者在只读查询 404 后的明确重试；B 为仍可查看但不可写的成员；C 为身份/访问不可用；D 为原回执完成且与后续读取界面失败区分。图稿中的 ID 是示例；实际使用本机冻结命令身份、真实当前权限和回执。200 不是审核批准，也不代表全部交付完成。

本轮独立代码复查指出原“核验原提交”实际重放 POST 的 P1。旧补充证据中的 403 来自写权限保护，不能作为只读核验正确性的证明。已新增仅 SELECT 的 receipt GET，并在 UI 校验 commandId/type/actorId 一致后解除 pending；404/401/403 保留，不执行写命令。新“重试同一提交”必须独立点击、同原 actor、当前动作权限有效、当前 pending 的 GET404 刚核验过；离线禁用。新回归由 harness 独立网络审查，旧记录作为历史问题保留，不能混称最终策略。

执行顺序纠正：本次紧急修复中先落了恢复函数，再补新重试控件图，根代理指出不符合用户先图审顺序；实际新控件最后接线在根代理批准后完成。后续新控件继续严格先参考/图稿/自审/独审，再实现。

最终复验：`evidence/delivery-receipt-audit/independent-network-result.json` 独立5组通过，所有核验只有 GET、零领域 POST、数据库草稿修订不变。真实200/404与401/403网络 fixture 明确分开，实际 viewer/disabled 权限另有 PG/HTTP 测试。`evidence/delivery-extended/explicit-retry-result.json` 3项正向补验通过：未到达初次请求后真实查询404、离线两按钮禁用、显式重试双击一次完整原ID命令且仅一个持久修订。已亲看两张独立只读200/404图与三张手机正向重试图；这些是实际页面，不是设计状态板。确认回执不等于审核批准，缺失回执不等于原提交失败。
