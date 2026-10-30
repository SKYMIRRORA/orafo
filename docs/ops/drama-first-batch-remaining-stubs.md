# Drama first-batch 剩余 stub（DR-01）

经典可执行白名单仍为 6：`episode.draft/revise`、`script.audit/recheck`、`shot.plan/revise`。  
专业文本 / specialty / agent-media 另有独立 Available 注册，**不**计入本表「经典 first-batch」。

以下 `contracts/tasks.json` 任务仍为 `first_batch_not_implemented`（禁止假 Available=true）。Owner 默认为 drama runtime；媒体向任务另受 CT-01 / user_confirmed_media 约束。

| taskType | owner | note |
|---|---|---|
| producer.plan | drama | 制片规划 |
| producer.detail.resolve | drama | |
| producer.rework.plan | drama | |
| producer.stop.review | drama | |
| topic.propose | drama | |
| topic.revise | drama | |
| source.extract | drama | |
| source.resolve_conflict | drama | |
| story.outline | drama | 与 harness story.outline 工具不同入口 |
| story.revise | drama | |
| scene.blocking | drama | director ops 已有 scene.design；任务体未接 |
| scene.coverage | drama | ops 已有 coverage.propose；任务体未接 |
| art.asset_design | drama | |
| art.asset_compare | drama | |
| art.repair_plan | drama | |
| continuity.plan_audit | drama | specialty 另有 canon.* |
| continuity.take_observation | drama | |
| continuity.join_audit | drama | |
| continuity.change_impact | drama | specialty 有 canon.change_impact |
| shot_execution.request_compile | drama | |
| shot_execution.candidate_return | drama | |
| shot_execution.original_reconcile | drama | |
| sound.dialogue_plan | drama | |
| sound.audio_review | drama | |
| sound.mix_plan | drama | |
| edit_delivery.previz | drama | specialty 有 delivery.* |
| edit_delivery.cut_patch | drama | |
| edit_delivery.conform_delivery | drama | |
| final_qc.evidence_review | drama | specialty 有 evaluation.* |
| final_qc.regression_review | drama | |
| release.channel_package | drama | |

CI：`TestFirstBatchRemainingStubsDocumented` 锁定 unavailable 集合 ⊇ 上表，且 ExternalCatalog 不含这些 taskType。

审计：DR-01（2026-10-30 follow-up）。
