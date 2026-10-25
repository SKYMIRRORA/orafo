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
