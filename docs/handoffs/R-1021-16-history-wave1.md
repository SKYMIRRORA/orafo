# R-1021-16 个人助手完整历史分页第一批

> 2026-10-26 GitHub需求接收：原文来自固定提交 `64500fbeddbe91e080000abba2c17b0df3a850a5`，保同期用户原话/设计/失败/验证；当前状态须同时读[跨机总汇](R-1021-09-requirements-from-other-computer.md)和R16现行台账。架构设计不当已实现，原个人/节点存档已有后续G1/G2接线，不重做SQL或沿旧号迁移；本轮没有执行旧部署或业务测试。


## 任务与授权

用户在本聊天收到R16设计集中入库回执后于2026-10-21明确说「继续」。本轮沿R16推进首批实际开发，不新造编号；当前目标是接通已有个人助手会话与轮的完整分页读取，以及旧页/刷新/切换的无损合并。节点全量日志、统一跨入口全文搜索、草稿跨设备、分支、归档/删除和新上下文编排仍按原设计分批实施，不把本批个人读取当全模块完成。

## 分工、基线与范围

- 开发工作树：`C:/Users/qianye/.codex/worktrees/conversation-history-wave1/orafo`；基线`85e4d38f`，从已fetch的`origin/master`创建，分支`codex/conversation-history-wave1`。
- 当前聊天负责本分支的任务文件、必要R16集中文档增量、测试环境、审阅与提交；后续master整合继续留给已指定集成人，不操作原shared308/MERGE或general-creation-integration的工作区。
- 后端子代理独占personal_history新文件/测试、personal_types/http和新迁移095，原personal_repository保持。前端子代理独占personal-agent-runtime及测试、use-personal-agent-runtime和personal-agent-workspace。共同API由父代理协调，其他文件串行；另一个只读代理复核跨端反例。
- 新增操作都是只读历史分页，沿原作者/工作室权限；不扩大模型上下文、生成/采用、费用、unknown重派或共享服务部署权限。
- 原设计两文、原handoff及integration.json保留原历史与来源，不用本批结果倒改旧失败。

## 当前计划与实际进展

现状：个人会话与turn已完整持久化，固定100条是读取上限；节点多处slice是真截断，须独立日志，不能以去掉slice后无限塞作品正文冒充解决。

接口沿原GET增加limit/cursor与nextCursor/olderCursor，并补原turn/原parent或提案childRun的两种精确GET。服务端短期快照只保存有序身份/排序范围，不复制正文；游标绑定原作者、工作室、种类、会话和15分钟期限，翻页重新鉴权。turn按每会话私有counter分配不可变historyOrder，十进制字符串避免精度与全局计数泄露，页面按此旧到新。完整历史与原模型最近12成功轮/字节限制分开。

客户端补加载更多会话/更早记录；按身份合并，尾页刷新保留旧页，迟到账号/会话响应不污染当前内容。临时网络失败保留正文与草稿；明确401/403撤权清私有投影并使在途页失效，保必要待核身份与未发送草稿，成功重新初始化前拒写。首批标题筛选仍只查已加载标题，不称全文搜索。

性能修正：turn只存不可变head并索引keyset，重复读取不扫描/复制全部turn身份；列表的可变排序才冻结身份集合，用owner版本复用。下一次该作者读首页清过期派生载荷，过期书签额外保留一天；没有后台清理任务。

## 验证记录

以下在本分支实际执行。工具环境为本任务独立Go1.26.4容器、独立PostgreSQL18和随机schema；未使用主库/env、真实模型、付费供应商或共享进程。前端只共用已安装依赖，实际源码解析在本工作树。

| 检查 | 实际结果与范围 |
| --- | --- |
| `go test ./internal/harness -run '^TestPersonal' -count=1 -v` | 16顶层全部通过、零跳过，46.878s；含9项history专项及原Runtime/记忆/报价/采用边界回归。137会话/143轮完整分页、查询中改名/新轮、长原文、游标范围/期限、撤权、单连接、原parent/child精确恢复均核对 |
| 十万轮规模专项 | 在真实094前表批量装10万Run/turn和1000会话，再跑真实095；整个专项10.30s（含造数/迁移，不是分页延迟）。零turn快照item、重复poll复用、原head排除新轮、EXPLAIN索引实际读取至多3条均断言通过 |
| `go test ./internal/httpapi -run TestRuntimePersonal -count=1` | 2项通过；反射字段、8条操作、分页参数与只读十进制historyOrder合同一致 |
| 前端五文件专项 | `personal-agent-runtime`、工作区SSR、archive、memory-intent、sandbox-inspection共118项全部通过；覆盖旧页/刷新/切账号迟到、原unknown/审批恢复、20次后手动GET、精确指针不冒充页覆盖、时间/大整数顺序及身份冲突 |
| 专项TypeScript及Vite | 个人client/hook/工作区与测试的隔离类型配置通过；2481模块构建通过，原大包警告仍在。组件SSR检查不当真实浏览器交互 |
| 全web类型 | 基线`web/components/council.tsx:229`已有TS2345仍失败；相关文件在本分支未改，不报全站类型通过 |
| CLI目录重建 | 完整性检查因基线8条drama-agents路由未登记OpenAPI而拒绝；不降低检查、不伪造无关合同，CLI catalog未改。静态OpenAPI只同步4条history GET及原message POST响应，其余基线路径保留 |
| 浏览器 | CUA首次inventory返回transport closed，无可用浏览器；阅读位置/手机几何/整壳交互未验，不称实页已通过 |

初版规模fixture把10万旧轮逐条走新消息counter，145秒仍在批量装载；父代理仅取消独立测试库中精确匹配的合成INSERT（SQLSTATE57014），其他个人回归随后通过。改为真实legacy装载→095后完整重跑上表16组通过；保留此失败缘由，不把旧造数耗时当分页性能。前端反例曾先复现失败，再修复；多轮修正与外部限制均记入`.wolf/buglog.json`。

文档投影build/check通过：108模块、87现行需求、656操作、258关系；历史45未关联/27未核档及18未核细项保留。静态OpenAPI解析实际引用后确认只读order一致，基线其他路径零改变。33个本批文件逐路径暂存，`git diff --cached --check`与`data:home:check`均通过，运行数据/证据/媒体/测试产物未暂存。独立跨端只读复核结论“可冻结”，未重复冒报测试。

提交前`git var GIT_AUTHOR_IDENT`发现本机无身份，未擅改配置。用户随后明确选择“本次沿用skymirrora / hrqqianye@163.com”，仅本次提交用进程环境指定作者/提交者，不改全局或仓库Git配置。实际SHA/推送以Git历史及后续回执为准，不以文档中的计划代替成功。

## 交付与下一步

本批源码及专项验证已完成，进度“库里有”。交付到`codex/conversation-history-wave1`，master仍由指定集成人整合；准确SHA/推送结果以本批Git回执为准。已核对精确ID并停止/移除本任务两个测试容器及独立网络，合成PG数据随tmpfs释放；仅保留可复用Go依赖缓存，不触及共享服务。运行数据、媒体、测试产物、工具容器及密钥不入库，原冻结设计两文/原handoff/integration.json未改。

下一批先接节点稳定线程身份与服务端独立日志，解决原20话题/40消息/4000字真截断，再按原设计做统一全文搜索、跨设备草稿/锚点、固定前缀分支及归档/删除。主工作台迁移/部署和真实阅读位置仍未执行；历史GET不自动开始模型、确认报价、处理unknown费用或采用候选。
