# 2026-10-26 全分支审查与处理结论

R-1026-07。首次盘点冻结GitHub主线51f20b1e，134个Git引用（含符号别名）与59个工作树；此表保首次SHA，后续新到c0fc72d4及本轮集成分支另在固定交接记交付，不把动态引用当恒定事实。68祖先、33补丁等价、31存在不同补丁、2符号别名；不同补丁逐组复核源码，不能只凭patch ID判缺功能。

真实遗漏经窄修或正常merge接入；原共享81份tracked WIP、R12原328份与MERGE384f保持。所有历史分支/Gitee引用保留，未删分支或强推。原数据库/媒体/付费Run不因源码合并改变。

## 逐引用结论

| 完整Git引用 | 冻结SHA | 处理结论 |
| --- | --- | --- |
| refs/heads/codex/archive-publication-recovery-20261025 | a0e3535fea65 | 已由主线f5ebc31b接入发布journal与原导入恢复；保后续安全修改，旧树保留。 |
| refs/heads/codex/asset-verification-receipts-20261025 | cc4823034917 | 非merge补丁已与主线等价，保历史引用，不重复覆盖。 |
| refs/heads/codex/browser-operation-slots-20261025 | 4dcc71724b7d | 非merge补丁已与主线等价，保历史引用，不重复覆盖。 |
| refs/heads/codex/canvas-icon-design | aab981540f6d | 0531e9b8已整合原图标与当前帮助/资源语义；保新消费者，不回退旧画布。 |
| refs/heads/codex/canvas-structure-stress-20261025 | 23c56735c5b1 | 34a60b27/4ea13855已接索引与滚动优化；后续共享组件语义更全，保历史性能原件。 |
| refs/heads/codex/community-chain-20261025 | 69b00f2a3753 | 非merge补丁已与主线等价，保历史引用，不重复覆盖。 |
| refs/heads/codex/community-verified-realm-20261025 | 02baa5524951 | 非merge补丁已与主线等价，保历史引用，不重复覆盖。 |
| refs/heads/codex/console-observations-20261025 | 6a8eb70551b0 | 非merge补丁已与主线等价，保历史引用，不重复覆盖。 |
| refs/heads/codex/console-observations-ui-20261025 | 85f50bac14a7 | 非merge补丁已与主线等价，保历史引用，不重复覆盖。 |
| refs/heads/codex/conversation-history-wave1 | 64500fbeddbe | 0701582c已接个人/节点代码与规范迁移；漏失缓存架构9文件/8操作已由c0658986窄恢复，保后续草稿/搜索。 |
| refs/heads/codex/council-draft-concurrency-20261025 | 524ea894e1cf | 非merge补丁已与主线等价，保历史引用，不重复覆盖。 |
| refs/heads/codex/creation-process-implementation | 3749c873d684 | 已是冻结主线精确祖先，不重复合并。 |
| refs/heads/codex/doc-review-completion-20261026 | df4bf8d73c73 | 已是冻结主线精确祖先，不重复合并。 |
| refs/heads/codex/emotion-comparison-20261025 | 4a883ff5ce12 | 非merge补丁已与主线等价，保历史引用，不重复覆盖。 |
| refs/heads/codex/emotion-creation-wave1 | f0ef10d1b41a | 已是冻结主线精确祖先，不重复合并。 |
| refs/heads/codex/emotion-main-compat | 9920ad07df2f | 已是冻结主线精确祖先，不重复合并。 |
| refs/heads/codex/emotion-message-integration | e247986bd5d3 | 已是冻结主线精确祖先，不重复合并。 |
| refs/heads/codex/engineering-audit-20261026 | 51f20b1e4f07 | 已是冻结主线精确祖先，不重复合并。 |
| refs/heads/codex/execution-form-drafts-20261025 | 20977afb792a | 非merge补丁已与主线等价，保历史引用，不重复覆盖。 |
| refs/heads/codex/ffmpeg902-file-filters-20261025 | f6f2ef6c3706 | 非merge补丁已与主线等价，保历史引用，不重复覆盖。 |
| refs/heads/codex/general-creation-integration | 89f49163950c | 已是冻结主线精确祖先，不重复合并。 |
| refs/heads/codex/image-batch-ui-20261025 | 0c419f6e8834 | 15a896b5已接原批次UI，1ec9264a补未决单请求拦截；不回退Workbench。 |
| refs/heads/codex/integrate-doc-review-20261026 | df4bf8d73c73 | 已是冻结主线精确祖先，不重复合并。 |
| refs/heads/codex/integrate-sync-completion-20261026 | 81ee1f2038ad | 已是冻结主线精确祖先，不重复合并。 |
| refs/heads/codex/integrate-unfinished-completion-20261025 | 6e1770fd92ae | 已是冻结主线精确祖先，不重复合并。 |
| refs/heads/codex/integrate-unfinished-handoff-20261024 | 086e24131a12 | 已是冻结主线精确祖先，不重复合并。 |
| refs/heads/codex/legacy-selection-target-20261025 | 79fb4ad52930 | 非merge补丁已与主线等价，保历史引用，不重复覆盖。 |
| refs/heads/codex/model-admission-route-fix-20261025 | 6a49f86c1a7e | 非merge补丁已与主线等价，保历史引用，不重复覆盖。 |
| refs/heads/codex/model-management-persistence-20261025 | 3ca455a19ad5 | 非merge补丁已与主线等价，保历史引用，不重复覆盖。 |
| refs/heads/codex/node-conversation-archive-20261025 | 3dbd85d93aa4 | 非merge补丁已与主线等价，保历史引用，不重复覆盖。 |
| refs/heads/codex/node-export-closure-20261025 | 0b8b398895d3 | 非merge补丁已与主线等价，保历史引用，不重复覆盖。 |
| refs/heads/codex/node-relations-20261025 | 0ee588ed6c12 | e531a05b及后续两跳已接原关系查看；共享Workbench保最新交互。 |
| refs/heads/codex/node-relations-depth2-20261025 | 2428e5578589 | 非merge补丁已与主线等价，保历史引用，不重复覆盖。 |
| refs/heads/codex/novel-epub-import-20261025 | e2ffb25bad08 | 45d0f7ef原23份源码/测试全同，6e1770fd已交付；不重复合。 |
| refs/heads/codex/novel-pdf-probe-20261025 | 8c355eae0ed9 | 非merge补丁已与主线等价，保历史引用，不重复覆盖。 |
| refs/heads/codex/parent-source-deletion-20261025 | 9252b55fb66d | 非merge补丁已与主线等价，保历史引用，不重复覆盖。 |
| refs/heads/codex/personal-command-cross-tab-20261025 | 62b79b155898 | e0302553原7份源码同，后续f1ce9a8c升级为IDB已提交槽；不回退localStorage。 |
| refs/heads/codex/personal-memory-closure-20261025 | b2a54b5ef17a | 非merge补丁已与主线等价，保历史引用，不重复覆盖。 |
| refs/heads/codex/personal-memory-editor-owner-20261025 | f9226561050b | 非merge补丁已与主线等价，保历史引用，不重复覆盖。 |
| refs/heads/codex/product-team-execution | e73bafe23260 | 1d012888已接固定controller及更新白名单；原unknown/费用/部署记录保历史，不重跑旧试验。 |
| refs/heads/codex/product-team-runtime | 229a4aa30068 | 已是冻结主线精确祖先，不重复合并。 |
| refs/heads/codex/r12-main-integration | e9dcc2e26825 | 已是冻结主线精确祖先，不重复合并。 |
| refs/heads/codex/r12-source-reconciliation-20261025 | 7bb355bcdf37 | 非merge补丁已与主线等价，保历史引用，不重复覆盖。 |
| refs/heads/codex/requirements-reconcile-20261026 | df4bf8d73c73 | 已是冻结主线精确祖先，不重复合并。 |
| refs/heads/codex/skill-manual-acceptance-20261025 | 46373e7af782 | 非merge补丁已与主线等价，保历史引用，不重复覆盖。 |
| refs/heads/codex/skill-manual-cross-tab-20261025 | 3ba6fb32a02a | 非merge补丁已与主线等价，保历史引用，不重复覆盖。 |
| refs/heads/codex/skill-manual-namespace-20261025 | f7cc54d04d73 | 非merge补丁已与主线等价，保历史引用，不重复覆盖。 |
| refs/heads/codex/sync-completion-20261026 | 2aa2ecbd62b1 | 已是冻结主线精确祖先，不重复合并。 |
| refs/heads/codex/timeline-audio-preview-20261026 | 363b907881c1 | 非merge补丁已与主线等价，保历史引用，不重复覆盖。 |
| refs/heads/codex/unfinished-backend-verify-20261025 | a85cbda88c9d | 已是冻结主线精确祖先，不重复合并。 |
| refs/heads/codex/unfinished-collab-send-fence-20261025 | d89432598cec | 非merge补丁已与主线等价，保历史引用，不重复覆盖。 |
| refs/heads/codex/unfinished-completion-20261024 | 5f1796c2cc33 | 8714cbd3属于旧第五批交付回执；业务已在当前主线与更新交接，不倒写旧远端状态。 |
| refs/heads/codex/unfinished-council-history-20261025 | c5c8ddd07622 | 非merge补丁已与主线等价，保历史引用，不重复覆盖。 |
| refs/heads/codex/unfinished-history-search-20261025 | 9a7c41b2da5a | 32d68a74已接可见历史搜索和作用域游标，保后续修复。 |
| refs/heads/codex/unfinished-icons-integration | cb34df51e04b | 非merge补丁已与主线等价，保历史引用，不重复覆盖。 |
| refs/heads/codex/unfinished-image-batch-20261025 | 701aef85ac06 | 非merge补丁已与主线等价，保历史引用，不重复覆盖。 |
| refs/heads/codex/unfinished-late-source-20261024 | 1a9355054ae0 | b449de4d/71acf7d3已整合资产人物与规范迁移；保不可变128别名，不搬旧SQL编号。 |
| refs/heads/codex/unfinished-main-reconcile-20261025 | 71acf7d3a836 | 已是冻结主线精确祖先，不重复合并。 |
| refs/heads/codex/unfinished-novel-docx-20261025 | acf0127e4f67 | 非merge补丁已与主线等价，保历史引用，不重复覆盖。 |
| refs/heads/codex/unfinished-project-key-20261025 | 565c51d320ee | 非merge补丁已与主线等价，保历史引用，不重复覆盖。 |
| refs/heads/codex/unfinished-scope-review-20261025 | 865bcc4b949b | 已是冻结主线精确祖先，不重复合并。 |
| refs/heads/codex/unfinished-server-drafts-20261024 | c5bfe6795e03 | 8a6fd79d/71acf7d3已整合服务器私有草稿与新历史；旧完整文件不覆盖主线。 |
| refs/heads/codex/unfinished-tasks-handoff-20261024 | 4994da69d138 | 已是冻结主线精确祖先，不重复合并。 |
| refs/heads/codex/unfinished-two-design-docs-20261025 | 02baa5524951 | 非merge补丁已与主线等价，保历史引用，不重复覆盖。 |
| refs/heads/codex/unfinished-two-design-docs-e030-20261025 | 762be5b5be4c | 非merge补丁已与主线等价，保历史引用，不重复覆盖。 |
| refs/heads/master | 384f300dd7c3 | 原384f300d共享WIP保留；1d012888/71acf7d3及后续已整合有效源码。不得接管原目录或R12既有合并。 |
| refs/remotes/gitee/HEAD | f0ef10d1b41a | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/gitee/codex/canvas-icon-design | aab981540f6d | 0531e9b8已整合原图标与当前帮助/资源语义；保新消费者，不回退旧画布。 |
| refs/remotes/gitee/codex/conversation-history-wave1 | c5272e631930 | 0701582c已接个人/节点代码与规范迁移；漏失缓存架构9文件/8操作已由c0658986窄恢复，保后续草稿/搜索。 |
| refs/remotes/gitee/codex/creation-process-implementation | 3749c873d684 | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/gitee/codex/emotion-creation-wave1 | 195807cbae6b | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/gitee/codex/emotion-main-compat | 9920ad07df2f | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/gitee/codex/emotion-message-integration | e247986bd5d3 | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/gitee/codex/product-team-execution | c4d0e0e91294 | 1d012888已接固定controller及更新白名单；原unknown/费用/部署记录保历史，不重跑旧试验。 |
| refs/remotes/gitee/codex/product-team-runtime | 229a4aa30068 | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/gitee/master | f0ef10d1b41a | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/HEAD | 51f20b1e4f07 | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/agent-architecture-20261026 | 8625625e3b7d | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/agent-harness-design-20261026 | fe2528d1ae7c | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/agent-management-live-20261024 | 394aa3919df0 | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/agent-media-production-20261025 | 57f66ae3cd2a | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/ai-design-skills-20261026 | 06a356ac73bc | 原06a356ac安装记录已正常合7d4b0dc8并校正R05；后续c0fc72d4页面/发布检查另以R06审查合入，旧overlay原字节保留。 |
| refs/remotes/origin/codex/all-agents-runtime-20261024 | 7aacf3d11d31 | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/canvas-http-uuid | 2f121f20e73e | 真实遗漏a17487ac三源码已由c0658986窄接，6回归通过；旧SSH/目标机历史不冒作本轮部署。 |
| refs/remotes/origin/codex/catalog-tags-20261024 | a6e348829172 | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/cli-mcp-redesign-20261026 | 3ce5ce6289e2 | 已正常merge为b8f7cdd5，保原请求/核价边界并重生目录；246CLI和独立安装通过。 |
| refs/remotes/origin/codex/compact-creation-resources-20261025 | 4d317be45116 | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/conversation-assets-g5-recovery-20261026 | 9a7c39e0da37 | 正常审查merge35ff9a6c再合2c3d9965；原结果trace/精确使用位置有真实PG/HTTP/页面证据。 |
| refs/remotes/origin/codex/conversation-assets-integration | 81ca3a0a003d | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/conversation-history-wave1 | 64500fbeddbe | 0701582c已接个人/节点代码与规范迁移；漏失缓存架构9文件/8操作已由c0658986窄恢复，保后续草稿/搜索。 |
| refs/remotes/origin/codex/creation-skill-integration-20261023 | baa932fcc1c3 | 业务已合；原baa932fc的10-26人工核账回执已窄补R10交接。unknown/held94不推定已释放，不发新消息。 |
| refs/remotes/origin/codex/creative-team-design | d4a9175e5ed3 | 正常审查merge6591aee3再合5875749a；知识/记忆接入保R02新finding/返工/previous读取，194真实PG例通过。 |
| refs/remotes/origin/codex/developer-agent-tags-20261024 | 73044e6e867a | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/developer-center-20261023 | df414becf6c5 | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/doc-review-completion-20261026 | df4bf8d73c73 | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/docs-sync-20261026 | f63ff0f136a0 | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/general-creation-integration | 89f49163950c | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/help-apifox-20261023 | d29cd1ff1b6d | 98ec220b/fa620714/71acf7d3已有业务与主线回执；旧d29仅重复文档读回，不恢复旧启动说明。 |
| refs/remotes/origin/codex/integrate-agent-harness-20261026 | 51f20b1e4f07 | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/integrate-doc-review-20261026 | df4bf8d73c73 | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/integrate-product-visual-20261025 | 873e90c08bae | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/integrate-sync-completion-20261026 | 81ee1f2038ad | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/integrate-timeline-editing-20261025 | 81ca3a0a003d | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/integrate-unfinished-completion-20261025 | 6e1770fd92ae | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/markdown-host-acceptance-20261023 | a98bde02748c | 确有锚点68px与Skill767px两hunk遗漏，由本轮页面集成窄修；旧49b30ee8/a98bde02验证保时点，不冒本轮部署。 |
| refs/remotes/origin/codex/publish-creation-resources-20261025 | 8a4f99e740e5 | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/resource-card-compact-20261025 | fc168374d093 | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/resource-tags-live-20261024 | 84997c69e4b0 | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/subscription-codex-color-20261025 | a98eb6b25a5a | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/subscription-codex-color-main-20261025 | 100f603df8a5 | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/subscription-codex-style | 20f3b26277e4 | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/subscription-codex-style-main | 5cc28173bc66 | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/subscription-color-main | 4bf9a399e1e8 | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/subscription-color-refinement | 1d54025af9fd | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/subscription-frames-main | 80469f677a48 | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/subscription-hok-reference | 7bf33e31f225 | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/subscription-identity-20261025 | 7d99a8ad39db | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/subscription-identity-main-20261025 | c62444a50406 | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/subscription-integration | b823c9b9d71c | 548e99fd/cecf6b7d/20f3b262/a98eb6b2已接后续选定版本；旧研究和被否定视觉保历史，不回滚现行设计。 |
| refs/remotes/origin/codex/subscription-main-live | 3259bc1b0b99 | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/subscription-main-live-main | 0ab4f3208cb8 | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/subscription-material-20261025 | f583299e591a | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/subscription-material-main-20261025 | ae4f8d22cbd6 | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/subscription-polish | 548e99fd47b8 | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/subscription-reference-research | a625aae6d5bc | 548e99fd/cecf6b7d/20f3b262/a98eb6b2已接后续选定版本；旧研究和被否定视觉保历史，不回滚现行设计。 |
| refs/remotes/origin/codex/subscription-reference-research-main | d0f9da2a9989 | 548e99fd/cecf6b7d/20f3b262/a98eb6b2已接后续选定版本；旧研究和被否定视觉保历史，不回滚现行设计。 |
| refs/remotes/origin/codex/subscription-refinement | 52ade31bcd09 | 548e99fd/cecf6b7d/20f3b262/a98eb6b2已接后续选定版本；旧研究和被否定视觉保历史，不回滚现行设计。 |
| refs/remotes/origin/codex/subscription-studies | cecf6b7dff0e | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/sync-completion-20261026 | 2aa2ecbd62b1 | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/team-collaboration-design-20261025 | 211864ada1bc | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/unfinished-completion-20261024 | 8714cbd38191 | 8714cbd3属于旧第五批交付回执；业务已在当前主线与更新交接，不倒写旧远端状态。 |
| refs/remotes/origin/codex/unfinished-tasks-handoff-20261024 | 4994da69d138 | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/codex/unified-creation-resources-20261025 | d467dbf0abb2 | 已是冻结主线精确祖先，不重复合并。 |
| refs/remotes/origin/master | 51f20b1e4f07 | 已是冻结主线精确祖先，不重复合并。 |

## 源码核对依据一

# Seven historical branch groups: source-level disposition

Read-only comparison against the engineering integration HEAD descended from frozen GitHub main `51f20b1e`. Exact original/main file comparisons are in `historical-first-comparisons.json`. Counts refer only to paths changed by the original commit, not unrelated whole-tree differences. No original worktree, branch, index, deployment or migration SQL was changed.

| Historical branch | Main implementation and concrete evidence | Disposition |
| --- | --- | --- |
| `codex/canvas-icon-design` (`26d686d6`, receipt `aab98154`) | Main integrated the original icon system as `0531e9b8`. Original `canvas-icons.tsx` and `canvas-icon-data.ts`, authored icons, review surface and most consumers were retained; 14/18 original code paths are byte-identical at that integration. The other four paths deliberately preserve current help/archive entry points and Skill resource tags; `canvas-node` corrects generic ScanLine to dedicated ExtractFrame/Repaint. `scripts/canvas-icons.mjs` adds Windows CRLF-compatible same-source checking while preserving historical SVG metadata. Later main changes in CanvasChrome/CanvasNode add current functionality. | No old branch merge: source is already integrated with additional current semantics. Preserve its original delivery receipt as history; do not replace modern canvas consumers with old snapshots. |
| `codex/canvas-structure-stress-20261025` (`9a87a527`, `23c56735`) | Main counterparts `34a60b27` and `4ea13855`. Original render-index/performance implementation is identical across 16/17 changed source/test paths at the first integration; only shared help-test fixtures differ. Assistant-layout integration retains 7/8 original paths identically; shared Workbench includes newer capabilities. Current Workbench imports `canvasRenderIndex`, memoizes the graph index and uses maps for card/take/shot/linked lookups. Current WorkspaceAssistant retains content-bound scrolling rather than unrelated render work. Subsequent changes touch only newer Workbench and regression fixtures among these paths. | No replay. Both optimizations and their regression suites are in main; historical stress timing is not recast as current product or FPS acceptance. |
| `codex/conversation-history-wave1` (`a0d626b9`, `c5272e63`, `7c84648e`, receipts) | Main explicitly integrated personal/node history sources under `0701582c`, later added private server drafts, scoped search and export. Personal backend source retains the original history implementation at that integration; original `095_personal_history.sql` is now canonical `114_personal_history.sql` with identical SQL bytes. Original `096_node_conversations.sql` is canonical `115_node_conversations.sql`, also byte-identical. Main `R-1023-04-conversation-assets-integration.md` explicitly records original commits and per-file integration. **Gap found:** the nine files under `docs/design/2026-10-22-cache-architecture/` from `7c84648e`/`20150c01` are absent from current main, while their old design was only referenced. This is not proof of missing running history code. | Do not merge the whole old branch. Preserve current code, canonical migrations and later recovery guards. Root must restore the missing nine design/contract documents narrowly with their historical baseline and current implementation boundary stated. The separately missing `implementation-core.md` was not present in this nine-file design and must not be fabricated. |
| `codex/image-batch-ui-20261025` (`1bf2e325`, later guards) | Main counterpart `15a896b5` retains 12/13 changed implementation/test paths identically; Workbench differs because verified conversation scope and export fixes were already present. Later main includes `1ec9264a` unresolved-single-request guard. Current Workbench mounts `ImageBatchRecovery`; runtime batch receipts check frozen complete request, quote and request digest, with stable child Run identities. | No replay. The actual durable same-card batch UI plus later blocking guard exist in main. Reintroducing old Workbench would lose newer scope/export protections. |
| `codex/node-relations-20261025` (`0ee588ed`) | Main counterpart `e531a05b` keeps 6/8 changed source/test paths identical; shared Workbench and help fixtures carry newer durable drafts/current integrations. Later depth-2 implementation is separately integrated. Current `NodeRelations` consumes the original `projectNodeRelations` and explicit bounded `projectNodeRelationNeighborhood`, retaining project/branch/target scope and read-only evidence rows. | No old merge. The one-hop implementation is preserved and extended by the later two-hop feature, so the branch's non-equivalent patch is an integration-context difference. |
| `codex/novel-epub-import-20261025` (`e2ffb25b`) | Main counterpart `45d0f7ef` has **23/23 original code/test paths byte-identical** at integration; `6e1770fd` delivers it. Current backend extractor and frontend import/origin validation remain present. Frontend checks EPUB origin format, exact scope, original name/byte count/binary SHA and parsed-text SHA. Later main changes among these paths concern test fixtures and novel-store/workflow fixes, not loss of the extractor. | No replay. EPUB content is integrated; original/main SHA difference comes from integration/metadata context. Keep the later store/workflow fixes and narrow import contract. |
| `codex/personal-command-cross-tab-20261025` (`62b79b15`) | Main counterpart `e0302553` has **7/7 original source/test paths identical** at integration. Main later `f1ce9a8c` replaces a localStorage pointer with committed IndexedDB operation slots and shared browser locks, retaining exact scope/session generation, CAS clearing, original metadata-only recovery and legacy-unknown protection. The hook adds asynchronous read epochs and scope guards. | Do not restore the old synchronous/localStorage implementation. Its coordination intent is integrated and strengthened by the committed-slot design. Preserve the old branch as historical evidence. |

The source-retention decisions above are established by Git history, exact file comparison and current wiring. They do not assert that every historical runtime scenario, visual result or physical second-machine handoff was rerun in this audit. The cache architecture document omission is a concrete remaining integration action and was reported to root instead of being dismissed as historical duplication.


## 源码核对依据二

# Historical refs: second-group source review

Frozen main: `51f20b1e4f0722b7e1b07b9761504d5049ee3e21`. Local refs and Gitee refs were read only. Git object IDs below identify actual main history, not a deployment claim.

| Historical snapshot | Main evidence and actual remaining difference | Integration decision |
| --- | --- | --- |
| local master `384f300d`, late source `1333313d` | The old master is a 389-path sandbox/workspace snapshot. Main has normal reconciliation `1d012888` (durable workspace/web/collaboration) and `71acf7d3` (production/private drafts); late asset/character workflows are integrated as `b449de4d`, with subsequent `71acf7d3` migration consolidation. The character SQL formerly numbered124 is the same original SQL under immutable migration128; migration aliases and the new product123/knowledge124/timeline125 namespace remain authoritative. Source delta reverse checks preserve120 of128 late-source non-document path deltas; remaining paths are subsequently changed integrations, renamed migration and current page/shared interfaces, rather than a separate missing feature. | Preserve the original dirty main and R12 MERGE_HEAD. Do not merge the entire old master or restore old migration numbers. User scope authorizes current isolated integration, not deleting the original WIP. |
| product-team execution `799da62d/e73bafe2` | Main has the fixed development controller and original-config/hash/entrypoint/plan guards in scripts/dev-runtime-controller.mjs, with `1d012888` reconciliation. Newer controllerEnvironment allowlisting and no-web bypass protection supersede the old three-file pinned-controller patch. Old trial/cost/unknown records remain separate from current execution acceptance. | Keep historical branch; do not restore older launch/config semantics or replay old production trial. |
| Markdown `3264d336/49b30ee8/a98bde02` | Two real missing source deltas in frozen main: message-body [id] scroll-margin-block-start68px, and Skill compact header breakpoint767 rather than700 (720px can overlap). Main CSS history still uses c2033ebb/d02a585e for these paths. The old task's latest authenticated main-page QA delivery receipts are also not present in the main handoff. | Root/UI agent informed to integrate the two narrow CSS deltas with current-source validation and preserve historical QA provenance. Do not whole-file restore old CSS or claim old QA as today's deployment. |
| HTTP UUID `a17487ac/2f121f20` | `git cat-file` proves frozen main lacks web/lib/browser-crypto.ts entirely; main.tsx lacks its initialization import. Old source supplies secure getRandomValues UUIDv4 for non-localhost HTTP LAN origins where randomUUID is unavailable. Current code still calls crypto.randomUUID directly. | Genuine omission; root/UI agent informed to integrate the three source/test paths, with secure-context/native behavior preserved. Old SSH/temporary proxy/target-machine approval records do not authorize a new deployment or external operation. |
| subscriptions `52ade31b/b823c9b9/a625aae6` | Main's later source `548e99fd`, `cecf6b7d`, `20f3b262` and current `a98eb6b2` implement subsequent chosen designs. The main R-1021-17-membership-cards handoff explicitly preserves the Raycast/Screen Studio/Rive/Resend agent suggestions and later user selection of Codex, plus the10-25 clarification choosing the earlier simple color version; the old suggestions are not missing current preferences. | Historical superseded visual iterations and research; do not restore their old billing TSX/CSS or infer user approval of old versions. |
| creation-skill `baa932fc` and preceding four docs commits | Main retains unknown C / held94 and10-25 evidence that a different local database did not match the original Run. The branch contains additional10-24 original-instance read-only reconciliation and10-26 official customer-service finding that individual request detail is unavailable, with explicit no-new-evidence=>unknown/held94. Those later historical records are absent from main's current R10 handoff. | Genuine documentation omission: preserve both the main10-25 source-mismatch observation and the branch's dated original-instance/official-conversation records. Root informed. No new customer-service message, automation update, generation, cancellation, retry, release or settlement is part of this code audit. |
| help-apifox `d29cd1ff` | Business work is already on main: `98ec220b` normal durable-draft/knowledge merge, `fa620714` durable-draft delivery receipt, and later `71acf7d3` private drafts. The divergent d29 commit is three documentation paths and shortens/reformats the final readback section to name fa620714. Main currently preserves a fuller first-main delivery narrative with the same98ec merge, although the exact later readback paragraph is absent. | No missing implementation. Optional dated final-readback paragraph can be appended without replacing the fuller main account; do not replay the old full document or old startup boundary. |

The original patch is not considered fully absent merely because `git cherry` shows a different patch ID; central-doc changes and subsequent edits change patch IDs. Conversely, old task acceptance does not prove omitted source was ever merged. The two UUID/CSS omissions above were checked against exact frozen-main blobs and were escalated for concrete repair.


以上两个核对表保审查时点用语；已发现的UUID/缓存文档遗漏在c0658986修复，Markdown两个hunk随本轮页面集成修复，R10回执已补。最终验证及GitHub回读见[R-1026-07固定交接](R-1026-07-engineering-audit.md)，不把历史QA拼成此次运行验收。

## 最后新到的创作团队恢复引用

最后fetch新增`origin/codex/creative-team-recovery-20261026=dcb50eb1`。其双亲d4a9175e和211864ad均已是708c78e1祖先；23个专业生产路径15个逐blob相同，余8为主线后续R02/Zod4/当前页变化。旧merge不是新功能，整合它会回退任务计划与新专业返工，故保留该历史ref，仅补原恢复回执及4条原bug记录。337/110等属于原恢复任务作者环境，工程审查不据此声称自己核过共享数据库或主站当前停止。

最后CLI远端7cce739e还含590731fd/356e0850真实新增代码，独立7daf7f8d已正常合入：私有持久意图、媒体/文件交付及有界SSE，368CLI通过/4原skip。并非只收最后文档；原47575交付及其Windows路径失败留历史，新native路径修复与新精确CI分列。
