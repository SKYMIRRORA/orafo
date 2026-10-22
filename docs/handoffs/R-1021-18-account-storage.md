# R-1021-18 个人中心与工作室存储实施交接

2026-10-21，America/Los_Angeles。接[三页研究](../design/2026-10-21-assets-account-storage-study.md)，与[资产页原交接](R-1021-18-assets-page.md)互补。

## 用户授权与现场

用户先要求参考LibTV重写资产、个人中心和存储空间，随后要求保留合并先研究；最新两次明确「开始开发」。据此继续本地实现，既有合并保持，不把开始开发解释成接管合并、共享服务部署、新收费或数据删除授权。

起点HEAD3084228c，MERGE_HEAD仍等于该HEAD，无unmerged条目。此前fetch成功而ff被合并挡住；本轮不重复结束合并。多人共享脏树，以实际文件和最新源码核对，不能用全树状态当本任务成果。

## 文件范围和分工

- 账号子任务：personal-center与新增account-center组件/样式；真实会话、账本、成员/密钥权限和保存后退出复用原合同。
- 存储前端子任务：storage-space组件/样式、容量格式与分页合同及专项。
- 存储后端子任务：新增只读data/httpapi storage_space，授权、同一快照统计、过滤与稳定分页、OpenAPI与专项。
- 主代理：主路由、BillingCenter显式打开请求、资产空间入口、侧栏视图类型、集成验证与需求/交接同步。侧栏既有工作室设置入口保持；资产视觉第二轮不被旧方案的内部侧栏覆盖。

禁止本轮自动删除、清空、跨工程复制、模型执行、候选采用或释放未知费用。分页明细统计为登记原件，不当物理磁盘占用或可安全清理量。

## 开发与验证

开发中，最终结果在本节续记。个人中心/空间页、后端新路由均须独立确认；原资产43专项、旧5173截图与研究文档检查不是本轮新功能验收。

## 待办和交付

核查真实接口/权限/游标及新旧服务边界；类型、构建、容量和分页专项；桌面/390/320与短屏真实控件；保留未验项目。完成后按明确路径审阅，既有合并由原负责人处理后才提交推送，不收走其他任务源码。当前未暂存、未提交、未推送。


## 本轮实施结果与验收

- 已接独立#account与#storage，头像快捷层缩为真实身份、会员/积分/空间与常用入口；原设置、成员密钥和购买确认复用。账户资源读取失败可重试，未知不补零，退出仍先flushAll保存。资产页只增空间直达，不覆盖另一任务的简洁第二稿。
- 新GET /storage/files按工作室成员权限、同一只读快照返回真实登记原件占用/上传预留/生效上限/筛选汇总，含归档，按大小/名称/时间稳定游标分页；不返回路径/SHA，不做删除、回收站或可清理推断。接口/OpenAPI源码已注册，checked-in OpenAPI只增本路由/schema。
- 本人上传列表限定所选活动工程分支，最多200条，明确非全工作室预留。恢复沿原会话与原文件SHA；确认取消必须明确操作，Escape/外点不关闭。POST失败只GET原会话确认终态，不自动重发或新建。已过期会话禁续传。

| 检查 | 结果与边界 |
| --- | --- |
| 完整前端TypeScript | node node_modules/typescript/bin/tsc --noEmit -p web/tsconfig.json 通过 |
| 前端4文件专项 | storage-space、asset-catalog、media-library、account-access共26项通过 |
| Go专项 | TestStorageCursorScopeAndInput / TestStorageFileQueryContract / TestStorageFilesHTTPAuthPagingAndSnapshotTotals共3项，零跳过，官方Go1.26.4+隔离PG18.6/真实HTTP；含三排序翻页、大小相同不重复、工作室/禁用成员隔离、归档、literal %_及预留计量 |
| 最终生产资源构建 | Vite2503模块通过，1m12s；已有chunk大于500kB提示保留，未以此扩大本轮性能结论 |
| 实际整壳UI | 独立5337/8907，1280x800与1920x855桌面、390x844、320x640真实viewport核对，无整页横滚；手机号不存在无伪造，长账户名/UUID已核，手机姓名挤压已修；账号页真正末尾可达 |
| 实际文件与路由 | 55份真实合成原件：50→55分页无重名重复，归档文件搜索、资产→空间、头像→个人中心→订单面板已核，未建订单/付费/模型 |
| 上传取消 | 独立测试2MiB原上传，确认框Escape仍保留；本人明确取消后回读原会话cancelled，预留从2168571回落到71419bytes；刷新及320界面仍保留原已取消行 |
| 上传续传 | 原71419bytes PNG、原上传278faad9-4e77-4387-b81b-e487a89921cb已准备，选择器等待超时并重置浏览器连接；Chrome扩展文件URL访问待用户启用，本轮UI重选续传未完成。未自动换ID或把失败冒充成功；500MB仍未验 |
| 文档投影 | features:build/check均实际执行exit1，被既有R-1021-17未同步README登记阻挡；本轮3细项/1依赖已补，生成投影未手改 |
| CLI目录 | 生成/check均exit1，被既有8条drama-agent路由缺OpenAPI描述阻挡；新storage路由已覆盖，CLI catalog未改写 |
| 数据留家/Git | home-data检查通过只针对空暂存；MERGE_HEAD仍3084228c，无暂存/提交/推送，不接管合并 |

证据与脚本只在.local/storage-space-validation，含最终桌面jpg、account-390、account-320-end、storage-320-uploads、后端/CLI收据、构建日志；凭据只在login.private.json，不入库。独立账号与55份合成材料不当用户真实作品或共享主库数据。新后端未部署共享8790，主站前端可读旧billing但完整文件明细需新后端。

## 接续

预览http://127.0.0.1:5337/__review-login，使用本轮独立测试工作室；保留本轮5337静态服务和8907独立API/PG供评阅，5338临时Vite已停止。用户视觉尚未认可；Chrome文件URL访问启用后，用原PNG继续原会话，核唯一新原件与配额，再做500MB。低权限UI、丢响应动态UI、大规模性能、资料编辑与删除/回收站/跨工程复用仍单独留界。原合并负责人处理现场后再按本轮路径审阅提交；不能将整棵脏树作为本任务提交。


### 最后独立审阅修正

只读审阅发现账号页在订单或成员窗口操作后可保留旧资源。已补显式「刷新账户信息」、focus与原BillingCenter读取完成事件更新，关闭成员/密钥窗口后重读；不存在新增购买或定时轮询。完整tsc再次通过，最终2503模块构建1m22s通过；最终320实点刷新后资源与按钮恢复正常、无横滚。最新截图account-final-320.jpg与storage-final-desktop.jpg；本轮源文件摘要和边界在.local/storage-space-validation/final-summary.json，仅用于本机接续，不当全树冻结。临时后端验收main已移入忽略的.local/storage-space-validation/acceptance-main.go，独立API仍ready200；5338停止，5337/8907留作评阅。
