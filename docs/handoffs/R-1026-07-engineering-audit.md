# R-1026-07 工程审查、分支治理与修复

用户原话（本轮2026-10-26）：「审核合并各个分支 完善系统设计 好好管理整个工程代码 找出不合理地方好好优化 排查漏洞 交互设计逻辑 好好修复一遍」。本任务包括审查、必要合并、实际修复、验证与正常GitHub交付；不扩大原费用、采用、unknown重派或共享部署。

## 基线与分工

- fresh GitHub `origin/master=51f20b1e`，独立树 `C:/Users/qianye/.codex/worktrees/engineering-audit-20261026/orafo`，分支 `codex/engineering-audit-20261026`。
- 原共享目录 `master=384f300d`，81份tracked修改，保留原源码、index和数据；R12原合并与其他工作树归原任务。这里不复制旧目录完整文件覆盖最新主线。
- 主代理负责集中登记、系统设计、依赖/集成与最终交付；三个子代理分别负责分支/治理、后端安全、前端交互；源码路径按职责隔离，中央文档由主代理串行更新。
- 新树实际没有 `.codegraph/`，不自动建立索引；原目录的图不当新主线源码。读取按OpenWolf定向，已核最新交接和既有修复。

## 进行中的审计

1. 每个local/remote分支的祖先关系、独有提交、等价实现和工作树WIP；真正缺失的已完成成果再审查合入，已整合成果保历史引用。
2. 后端权限、输入/下载边界与智能体原ID恢复；前端异步、作用域切换、草稿及重复动作；工程同步与自动检查。
3. 实际修复和有意义的回归；编译、文档投影、数据留家和明确路径提交；交付后远端SHA回读。

覆盖范围、发现、修复、验证、剩余关口与提交回执随本轮节点补入。局部静态审查和回归不能证明全系统无漏洞；共享运行、第二实体电脑及商业/视觉品质单独验收。

## 第一批已完成修复

| 缺陷 | 修复和证据 | 边界 |
| --- | --- | --- |
| 同名tag/branch改变同步状态判断 | 完整refs比较、for-each-ref取精确上游，真实Git17项回归通过；保修前反例 | 检查不自动合并、清理或改配置 |
| 出站地址策略漂移 | 共用netpolicy，媒体/网页/知识/Council一致排除保留/转换/映射网段；五包140顶层251子例通过 | 13原条件skip列明；原TUN opt-in范围不扩大，未宣称漏洞已被利用 |
| 锁文件依赖公告 | Vite8.3.5、Zod4.6.7，修六处schema兼容；更新PostCSS/nanoid/source-map-js/fast-uri并约束旧可选peer | npm audit从6项命中到0；公告扫描不证明应用全系统无漏洞 |
| 只有文档CI | 新增Linux/Windows源码检查与后端构建/网络回归workflow | 本地4373Web/3原skip、Studio、typecheck、Vite构建通过；远端CI执行另核 |

依赖修复依据：[Vite官方Windows路径公告](https://github.com/vitejs/vite/security/advisories/GHSA-fx2h-pf6j-xcff)、[PostCSS官方公告](https://github.com/postcss/postcss/security/advisories/GHSA-fxqj-rqcc-2cmp)、[Zod实际修复](https://github.com/colinhacks/zod/commit/a0ebf97)。使用Zod4正式入口，不能退回未修的v3兼容实现。公告以本轮实时audit为准。

当前分别集成CLI/MCP、G5原结果溯源、专业知识/记忆三条仍缺主线成果；旧professional分支的审核/返工实现不能覆盖最新R02，须保previous_artifact、独审finding及完整返工闭环。交互竞态已复现、修复中。系统设计见[工程质量规则](../design/2026-10-26-engineering-quality.md)。

## 历史分支补查

逐hunk复查发现，不能只依赖patch等价判断：旧UUID分支的安全随机数兼容入口确实未进入主线，现按原a17487ac三文件窄接，6项原回归通过；HTTP内网缺randomUUID时复用getRandomValues，保UUIDv4版本/variant和无安全随机源拒绝，未使用Math.random。

旧7c84648e的全工程缓存架构9文件及固定交接也确实缺失，现恢复并加10-26现况说明，8条原设计操作按既有R16登记；20适配器/6政策/9无环阶段/30明确NOT-RUN结构校验通过，不升级成30场景运行通过。当前服务器草稿、搜索、持久表单与trace的后续能力不受旧基线降级。原94费用的较新人工核账回执将按来源补齐，不因此触发新客服消息或账本写入。

本机验证环境错误单列保留：PowerShell原生管道编码曾破坏本机脚本文字，改用UTF-8文件执行；初次features登记ID不合既有格式已改D-ENG-001；依赖重装遇被测试加载的native模块锁，停止本轮测试后完成；原全npm test因新增文档后投影未重生而拒绝，先重生再复验，不当产品反例。

## 交互修复收口

网页与工作区任务面板的显式/背景读取均固定原Run和请求代次，旧成功、旧失败及卸载后的响应不再污染新任务。原Python任务撤回只拒绝该原Run；暂未成功的状态不再永久加入拒绝集。保原命令journal、权限、费用和采用语义，无自动重派。

最终同一真实React组件静态构建的12条Playwright回归通过（10.6秒），包含三宽保稿、身份隔离、旧网页成功/失败、旧工作区撤回/running和卸载后旧显式失败；API均本轮隔离fixture，零真实业务写入。另133定向单元和整仓类型通过。最初fixture envelope、共享React缓存和冷Vite发现超时均保留为环境失败；最终测试服务器限定入口、独立构建产物后才报告ready，没有抬超时或放开重复提交来掩盖问题。

G5原结果溯源已正常合入2c3d9965（其审查merge35ff9a6c）：23真实PG/HTTP、65Web、2条真实App+隔离PG/API与整仓构建通过；合后已按实际Go注册重生805操作/737路径/2150schema，未注册与supplement均0。最终专业/页面合后回归另记。
