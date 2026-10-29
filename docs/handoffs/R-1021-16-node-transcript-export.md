# R-1021-16 当前话题已保存消息导出

2026-10-25，承接R-1024-03「全部完成、优化、全权处理」和后续「继续」，在已合301c08f4的独立任务树补总交接第3组的消息导出。原共享dirty与R12既有合并不动；本专项没有启动API/worker、模型、采用或未知任务重派。

## 用途与现行范围

用户在当前剧本/节点话题的已保存记录旁，明确选择「导出消息 JSON」或「导出消息 Markdown」。客户端重新读取原话题的服务端分页，完整核对这次固定顺序范围后，才交给浏览器下载。既有选择、输入、光标和滚动不被导出动作改写；来源已移除的只读话题仍可导出本人可读记录。

这批是当前节点/剧本话题的**消息导出**，没有把它当成全部个人智能体会话、工程ZIP、媒体原件、可见工具完整档案或跨机恢复。未发送草稿、未保存本机旧记录、系统提示词、隐藏工具正文和供应商配置不写入文件。消息原文可能含用户自己输入的敏感内容，文件仍属私有下载，不创建分享链接或外部请求。

原Word导入、图片整批准入和它们的源文件各归独立代理；本专项只窄改历史client、hook、记录控件和workbench原历史接线，没有改图片生产/报价/Run创建区域。

## 系统关联与合同

1. **权威对象：** 复用原`NodeConversation`、原turn与原Run只读投影。来源仍是原私有服务端存档；没有新会话表、平行正文或导入采用能力。
2. **输入与输出：** 已核CacheScope、原conversation/project/branch/target、当前session generation与明确格式。UTF-8 JSON含manifest及逐turn原消息，Markdown同样含manifest并将原文放入足够长的代码围栏，原消息里的HTML、图片链接或反引号不会变成导出器主动加载/执行内容。
3. **状态与边界：** 初始GET重新开始原cursor链，后续只用其原olderCursor；不重试、重启快照或在失效游标后拼新页。固定`throughSeq`取首轮实际返回的最大已保存turn顺序，按十进制字符串处理，不经JS浮点。现服务端返回的conversation.headOrder是实时头，可能晚于游标快照，另存`observedHeadOrder`，不拿它冒充已导出的消息边界。
4. **授权与费用：** 每页使用既有本人GET并核完整工程/分支/节点/话题，逐页及交给浏览器前再核authority/data/actor/workspace/accessEpoch、session generation、原视图和控件仍在DOM。没有POST、费用预留、Run、采用或自动恢复请求。真实既有GET可能写认证续期与历史快照/游标记账；“只读”指不改消息、Run、账本和作品，不宣称所有SQL表零写。
5. **失败与恢复：** 403/401按原历史规则清不可读正文，503、超时、原页失效、重复/倒退游标、重叠/越界/错scope、超过5000turn/8MiB/200页/30秒时限均不给不完整文件，保留当前话题和草稿。关闭控件、换话题、账号/服务/权限变化或迟回不下载，也不继续读取旧scope后页。明确再次点击才新读一次。
6. **覆盖与验收：** manifest记录范围、原数据服务/身份、turn和message数量、旧版`legacy_partial`、尚未进入存档的原Run编号及明确未包含内容。消息范围固定，Run状态与回复按各页读取时观测，不伪称同一个数据库事务的内容快照；缺失不补造，导出不证明任务成功/免费/已采用。

## 当前源码与实际证据

`node-conversation-export.ts`负责有界完整cursor读取、白名单投影、两种序列化及浏览器下载；原history client负责原scope/session/视图围栏。`useNodeConversationHistory`只增加导出所需的当前CacheScope getter，不改变原读写与历史选择；workbench只窄接该参数和两个导出控件属性。控件旧回调在DOM卸载后失效。

根已实际运行3文件62单元、完整类型检查及标准构建。普通App静态HTTP共6例actual PASS/11.2秒/exit0，涵盖1280/390/320读取135条原turn的两页完整JSON、Markdown、第二页503、关闭等待页后不下载。文件实际由headless Edge下载并读取，保原Unicode/换行、turn顺序和原任务元信息，未发送稿未混入；当前输入、选择范围和滚动保持。失败/关闭场景无下载，业务写/未处理/页面错误均0。关闭例后来加强为等待真实原response.finished和两RAF、再核无后页/下载，单例actual PASS/3.2秒；不把6+1重复场景报7项。

首单元虽通过，随后完整类型发现测试错误地按3参数构造`OrafoApiError`，与真实2参合同不同；已改真实结构后62例及整仓类型重新actual exit0，没有改产品错误分类。初轮6例报告JSON被后续同配置单例覆盖，原6例完整文本log、真实终态exit0及3宽截图仍保留；单例JSON另存`closed-final-results.json`。不伪造遗失的原JSON/hash，最终整合包会用独立新报告目录再验。

原件在根`.local/node-export-first-unit.log`、`node-export-second-unit.log`、`node-export-second-type.log`（原类型失败）、`node-export-third-type.log`、`node-export-build.log`、`node-export-ui-first.log/.exit`、`node-export-ui-close-final.log`和`.local/node-export-ui/`；均留本机不入Git。UI测试为普通App+受控HTTP，不当共享主站、真实backend HTTP或用户视觉认可。

仍待第三批合包回归/实际Git交付。全部会话导出、附件/工具完整档案、固定完成轮分支、会话归档与删除水位/派生撤回、阅读位置和实体跨设备恢复另续，不在本消息首批中假报完成。

## 10-25 独立审查后三处窄收口

America/Los_Angeles，models_resume 先只读审根 `695adcf5`，root 接受三处修复后在独立树 `C:/Users/qianye/.codex/worktrees/unfinished-node-export-closure/orafo`、分支 `codex/node-export-closure-20261025`，从 `8e3d79b2` 实施。该基线含 DOCX 新增 Http AbortSignal；未修改 DOCX、Go、迁移、合同、中央六账或 `.wolf`，workbench 只动历史控件/宿主 active 接线，未碰并行图片批次生产/报价区域。由 root 统一普通合入/推送。

**真实旧包红例保留：** 用未改导出业务源码的 8e 包、普通 App 自有静态 5311，workflow 助手通过原“历史对话”选原话题，暂停首个 `limit=100` GET，点击“收起对话浮窗”（以及收起后重开），释放真实响应、等待 `response.finished()` 与两 RAF。两例都实际继续请求 `cursor=export-older`，收到 2 页而非预期 1，报告还保留真实浏览器下载附件。`isConnected` 无法识别保留 DOM 的 hidden 宿主，源审查已变为真实反例。证据 `.local/node-export-closure/app-base-proof-red.log` 与 `app-base-proof-red/`，actual exit 1。更早夹具关闭剧本后回到原 shot、或历史按钮名含日期导致未选中原话题的诊断失败也保留，不能当产品红例；随后改为真实历史入口选择，未改产品来迎合夹具。

修复保持三条边界：

1. **宿主关闭代际与取消。** `ConversationRecordControls` 收到所属 canvas/script 的 `exportActive/exportHostKey`，活动状态转换即封存新代际，layout cleanup 中止原 AbortController，卸载也中止。收起后重开不能重新激活旧 controller/代际；原 full cache scope、session generation、话题/view 与 DOM 围栏继续逐页及下载前复核。workbench 的 workflow hidden、其他非对话视图、挂起和剧本窗口分别传自身活动状态，不用临时 `getClientRects` 冒充生命周期。client dispose/session 变化也中止自己的当前导出。
2. **连续完整范围。** 依据现 115 schema `head_order=0`、原接纳同事务每次 `+1`，以十进制字符串/BigInt 校验页内相邻、跨页相邻，结束最早 turn 必须为 1。缺 1、页内 `[1,3]` 或跨页 `[4,5]→[1,2]` 都不生成文件，三例已先红。首 actual turn 最大值仍决定 throughSeq，实时头 200 不当游标冻结范围；空话题 through0 仍允许。超过 5000 的首实际顺序直接超界拒绝。原单条 9e15 假数据不再声称已经完整读完 9e15 轮，已改为拒绝；另以真实连续序号验证超安全整数的**实时头字符串**和 legacy_partial/pending 原ID均保留。8MiB/200页/原消息字段白名单不放宽。
3. **真实截止与原等待释放。** 30 秒计时器中止导出专属 signal，并向 Http GET 传递。等待页 Promise 与取消竞争，即使 mock 忽略 signal 也按预算拒绝并释放 client exporting，不等 HTTP 自己结束；晚成功/晚失败都有消费处理，不再继续后页或触发下载，不产生 unhandled rejection。成功/失败/取消均清 timer、外部 abort listener；旧回调不能清新导出的 owner。仅测试可向下调预算，传更大值仍最多 30 秒。计时回调受正常 JS 事件循环调度；不会把页面/进程停摆当实时调度保证。只有用户再次点击才开始新导出，没有自动重试新快照、Run 或 POST；底层既有同 GET 网络恢复规则不因此扩大。

单位先留 `.local/node-export-closure/unit-red.log`，三缺口与挂起读取 **4 fail /20 pass，actual exit1**。修复中一次完整类型指出项目 target 不允许 `1n` 字面量，已改 `BigInt(1)`，未提升编译目标。原类型失败 `.local/node-export-closure/type-first.log` 保留，随后最终完整类型 actual0。

最终固定源回执如下，不能与第一轮62/6或重复同场景复跑相加：

| 验证 | 实际结果 |
| --- | --- |
| 前端单位 | **5 文件 87 叶例 PASS /0 skip/fail，actual0**。原三文件基准62在当前为75（export直属 it 20→33、history32/UI10保留），另 context6/search6；Vitest describe 分组不是 Go 子测试，不虚报87顶层再加子例。覆盖非合作挂读/下调预算、上调仍30s、人工重试释放原锁、旧成功不续页/下载、旧失败无 unhandled、close/dispose/同actor新session、成功/已取消入口 timer0与 listener 清理；原 scope/字段/草稿/UI规则通过。 |
| 完整类型/独立构建 | `type-sealed.log` actual0；Vite mode test、禁自动登录、API target127.0.0.1:1，**2736模块 actual0**。保留原大chunk/静动态import/构建插件耗时提示，不当性能或用户质量验收。 |
| 普通 App | **8 PASS /0 skip/flaky/unexpected，worker1/retry0，15.1秒 actual0**；三宽1280/390/320完整135 turn、JSON/Markdown真实下载并读回、原稿/光标/滚动不变、第二页503无文件、原编辑器卸载、workflow hidden收起与重开后旧导出均不复活。关闭用例仅对本夹具明确持有的 export GET 移除浏览器 signal，以便真实旧响应完成后再核；依旧等待 `response.finished()`+两RAF并断言无后页/下载，不能用请求已abort的空等待冒证。所有其他API仍显式夹具/未知拦截，业务写、unhandled、pageErrors均0。 |

最终证据在 `.local/node-export-closure/`，单位 JSON 从 Vitest web 根输出后仅移动到同一证据目录，没有提交产物。关键 SHA256：

| 文件 | SHA256 |
| --- | --- |
| `app-base-proof-red.log` | `54f4309b611f0aeb6b25e6cceacd7ce55488d0b212ff08de8feee06b3e4eafe7` |
| `unit-red.log` | `53e6629aad7a69eb137ca6a527da48629d21060032f9e747ade89885307dfb2d` |
| `unit-sealed.log` | `f3f107a94d90f8648e0741e4dd65b02af55d9a1fd700b9dae6b574159b1b0945` |
| `type-sealed.log` | `e2fc6b8d03e34c57f6e43281aee4a62f7ed7e5afc12e92a1e133b989f7336633` |
| `build-final.log` | `8584d4c20da34f568ee3e580ecead419f28261d7ce211fe3f0c39ff2b41a714d` |
| `app-sealed.log` | `23b412b069a9f1855619a00e130fad1c4286577a03d0419b6773bb249ca659a1` |

本批无需 PG/Go 或新服务；没有启动持久 API/worker、调用模型/收费/采用，不碰原 unknown/held。静态服务与临时 headless 浏览器均退出，5311 无监听。原 GET 的认证续期/游标 SQL 记账允许，不能称全SQL零写。共享部署、真实用户私有记录导出、用户视觉认可与其余会话/附件功能仍不在本批实测；root 最终合包回归另记。显式路径提交 SHA 由后续 Git 回执给出，不在提交内写自身 SHA。
