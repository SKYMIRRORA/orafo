# R-1021-16 缓存核心接线与主线整合

2026-10-22 America/Los_Angeles，沿原需求实施。用户本轮要求按设计真正接入，并先完成个人/Node存档主线整合、账号隔离、草稿保存、原任务恢复和完整验证。授权开发/整合/验证不扩大真实付费、自动采用或共享部署；本轮事实与原架构设计/原批测试分开。

## 工作树与分工

任务树`C:/Users/qianye/.codex/worktrees/conversation-history-wave1/orafo`，分支`codex/conversation-history-wave1`，基线7c84648e。已fetch主线2041f1a5并在本树普通merge --no-commit；不动共享主checkout或其他工作树。最终需要包含主线最新提交并验证后按原规范提交/推送，冲突/拒绝不强推。

根处理集中merge、OpenAPI/生成合同、文档、独立PG/HTTP/浏览器与提交。core_backend独占后端bootstrap/draft/历史兼容与专项，core_cache_contract独占新cache客户端/草稿/journal核心与专项，core_frontend独占session/Store/页面/两助手/原恢复客户端接入与专项。各自不提交、不启动共享服务；普通merge的原主线改动保留。

## 范围与环境

[实施说明](../design/2026-10-22-cache-architecture/implementation-core.md)。草稿首批是个人与节点/剧本的未发送输入，每thread一份；不冒称原权威文稿、情绪/消息等所有表单已跨端。全局通知、全文搜索、离线私有正文及删除/GC仍按后续分批。

本批专有network orafo-cache-core、PG orafo-cache-core-pg（tmpfs、56516）、Go/API容器 orafo-cache-core-go（8916）、拟Web5396；不加载主env或真实模型钥匙。容器/网络实际ID由.local验收记录核清，清理只针对本批创建对象。旧5173/8790与其他任务端口不动。

## 进展与回执

当前接线中。首次merge因无进程作者失败，在已统一身份授权下仅给merge进程传skymirrora/hrqqianye@163.com后执行；无配置变更。业务自动合并无文本冲突，集中记录按来源保留，JSON buglog/catalog按稳定ID三方合并，生成项重建。原PersonalHistory/Node真实PG50.181秒通过；最终源、草稿/账号/原任务恢复及实际页面待验证，不能把原轮289等通过当本轮结果。

后续补每项实际命令/失败/修正/结果、实际HTTP与页面范围、未验项、数据边界、资源清理和Git远端回读。若主线在开发期间推进，先核差异并整合、复验相关变动，不能把任务分支替代主线完成。
