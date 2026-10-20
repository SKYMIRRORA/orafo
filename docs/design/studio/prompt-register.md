# 界面生成提示词索引

本轮图像全部通过内置 `image_gen` 生成或修订，没有使用 CLI/API 凭据路径。原始输出保留在 Codex 生成目录，项目引用版本均复制到 `design/generated/`。以下保留完整提示词与被否决的旧版本；最终采用版本以[评审画廊](review-gallery.html)和[登记](implementation-gates.json)为准。

## 初始方向与汇总

- [首轮参考与提示词](prompts-20260915.md)
- [初始批次提示词](generation-prompts.json)

## 逐页、控件与修订版本

- [00-controls-foundation-v2.json](prompts/00-controls-foundation-v2.json)
- [00-controls-foundation-v3.json](prompts/00-controls-foundation-v3.json)
- [01-canvas-v3.json](prompts/01-canvas-v3.json)
- [02-workspace-home-v1.json](prompts/02-workspace-home-v1.json)
- [02-workspace-home-v2.json](prompts/02-workspace-home-v2.json)
- [02-workspace-home-v3.json](prompts/02-workspace-home-v3.json)
- [03-projects-v1.json](prompts/03-projects-v1.json)
- [04-assets-v1.json](prompts/04-assets-v1.json)
- [05-auth-v1.json](prompts/05-auth-v1.json)
- [06-create-import-states-v1.json](prompts/06-create-import-states-v1.json)
- [06-create-import-states-v2.json](prompts/06-create-import-states-v2.json)
- [07-design-editor-v1.json](prompts/07-design-editor-v1.json)
- [07-design-editor-v2.json](prompts/07-design-editor-v2.json)
- [07-design-editor-v3.json](prompts/07-design-editor-v3.json)
- [08-auth-responsive-states-v1.json](prompts/08-auth-responsive-states-v1.json)
- [09-workspace-responsive-v1.json](prompts/09-workspace-responsive-v1.json)
- [09-workspace-responsive-v2.json](prompts/09-workspace-responsive-v2.json)
- [10-login-artwork-v1.json](prompts/10-login-artwork-v1.json)
- [11-sample-forest-shot.json](prompts/11-sample-forest-shot.json)
- [12-sample-coast-shot.json](prompts/12-sample-coast-shot.json)
- [13-sample-product-shot.json](prompts/13-sample-product-shot.json)
- [14-take-compare-v1.json](prompts/14-take-compare-v1.json)
- [14-take-compare-v2.json](prompts/14-take-compare-v2.json)
- [15-take-compare-states-v1.json](prompts/15-take-compare-states-v1.json)
- [15-take-compare-states-v2.json](prompts/15-take-compare-states-v2.json)
- [16-canvas-media-states-v1.json](prompts/16-canvas-media-states-v1.json)
- [16-canvas-media-states-v2.json](prompts/16-canvas-media-states-v2.json)
- [16-canvas-media-states-v3.json](prompts/16-canvas-media-states-v3.json)
- [clip-replacement-desktop-v1.txt](prompts/clip-replacement-desktop-v1.txt)
- [clip-replacement-mobile-v1.txt](prompts/clip-replacement-mobile-v1.txt)
- [clip-replacement-mobile-v2.txt](prompts/clip-replacement-mobile-v2.txt)
- [clip-replacement-states-v1.txt](prompts/clip-replacement-states-v1.txt)
- [domain-01-branch-compare-v1.json](prompts/domain-01-branch-compare-v1.json)
- [domain-01-branch-compare-v2.json](prompts/domain-01-branch-compare-v2.json)
- [domain-01-branch-compare-v3.json](prompts/domain-01-branch-compare-v3.json)
- [domain-02-fixed-review-v1.json](prompts/domain-02-fixed-review-v1.json)
- [domain-02-fixed-review-v2.json](prompts/domain-02-fixed-review-v2.json)
- [domain-03-delivery-v1.json](prompts/domain-03-delivery-v1.json)
- [domain-03-delivery-v2.json](prompts/domain-03-delivery-v2.json)
- [domain-04-members-invites-v1.json](prompts/domain-04-members-invites-v1.json)
- [domain-04-members-invites-v2.json](prompts/domain-04-members-invites-v2.json)
- [domain-05-model-diagnostics-v1.json](prompts/domain-05-model-diagnostics-v1.json)
- [domain-06-offline-conflict-v1.json](prompts/domain-06-offline-conflict-v1.json)
- [domain-07-assets-mobile-v1.json](prompts/domain-07-assets-mobile-v1.json)
- [domain-08-project-history-v1.json](prompts/domain-08-project-history-v1.json)
- [domain-08-project-history-v2.json](prompts/domain-08-project-history-v2.json)
- [domain-09-project-details-v1.json](prompts/domain-09-project-details-v1.json)
- [domain-10-readonly-object-v1.json](prompts/domain-10-readonly-object-v1.json)
- [editor-brief-v1.txt](prompts/editor-brief-v1.txt)
- [editor-brief-v2.txt](prompts/editor-brief-v2.txt)
- [editor-canvas-v4.txt](prompts/editor-canvas-v4.txt)
- [editor-design-v4.txt](prompts/editor-design-v4.txt)
- [editor-design-v5.txt](prompts/editor-design-v5.txt)
- [editor-design-v6.txt](prompts/editor-design-v6.txt)
- [editor-image-mask-v1.txt](prompts/editor-image-mask-v1.txt)
- [editor-image-mask-v2.txt](prompts/editor-image-mask-v2.txt)
- [editor-media-controls-v1.txt](prompts/editor-media-controls-v1.txt)
- [editor-media-controls-v2.txt](prompts/editor-media-controls-v2.txt)
- [editor-script-v1.txt](prompts/editor-script-v1.txt)
- [editor-script-v2.txt](prompts/editor-script-v2.txt)
- [editor-storyboard-v1.txt](prompts/editor-storyboard-v1.txt)
- [editor-storyboard-v2.txt](prompts/editor-storyboard-v2.txt)
- [editor-timeline-v1.txt](prompts/editor-timeline-v1.txt)
- [editor-timeline-v2.txt](prompts/editor-timeline-v2.txt)
- [editor-timeline-v3.txt](prompts/editor-timeline-v3.txt)
- [project-conflict-desktop-v1.txt](prompts/project-conflict-desktop-v1.txt)
- [project-conflict-mobile-v1.txt](prompts/project-conflict-mobile-v1.txt)
- [project-conflict-mobile-v2.txt](prompts/project-conflict-mobile-v2.txt)
- [runtime-assistant-v1.txt](prompts/runtime-assistant-v1.txt)
- [runtime-assistant-v2.txt](prompts/runtime-assistant-v2.txt)
- [runtime-center-v1.txt](prompts/runtime-center-v1.txt)
- [runtime-center-v2.txt](prompts/runtime-center-v2.txt)
- [runtime-memory-v1.txt](prompts/runtime-memory-v1.txt)
- [runtime-method-v1.txt](prompts/runtime-method-v1.txt)
- [runtime-prompt-v1.txt](prompts/runtime-prompt-v1.txt)
- [runtime-prompt-v2.txt](prompts/runtime-prompt-v2.txt)
- [runtime-states-v1.txt](prompts/runtime-states-v1.txt)
- [runtime-states-v2.txt](prompts/runtime-states-v2.txt)

## 素材整理与目录导入 PF18.1（2026-09-21）

12张原图及项目副本均以SHA核对，11份保存提示词列于下；desktop-v1原始提示词未保存，不以重写文字冒充。最终采用desktop-v3/mobile-v2/controls-v2/import-v2/states-v2/mobile-flow-v1，来源与逐轮缺陷见[生成记录](asset-organization-generation-record.json)和[图稿评审](asset-organization-review.md)。真实native图与生产导入4文件定点分别登记，不把100文件长链改称生产。

- [brief-change-desktop-v1.txt](prompts/brief-change-desktop-v1.txt)
- [brief-reference-states-v1.txt](prompts/brief-reference-states-v1.txt)
- [brief-structured-desktop-v1.txt](prompts/brief-structured-desktop-v1.txt)
- [collaboration-desktop-v1.txt](prompts/collaboration-desktop-v1.txt)
- [collaboration-mobile-v1.txt](prompts/collaboration-mobile-v1.txt)
- [collaboration-mobile-v2.txt](prompts/collaboration-mobile-v2.txt)
- [collaboration-states-v1.txt](prompts/collaboration-states-v1.txt)
- [collaboration-states-v2.txt](prompts/collaboration-states-v2.txt)
- [media-production-desktop-v1.txt](prompts/media-production-desktop-v1.txt)
- [media-production-mobile-v1.txt](prompts/media-production-mobile-v1.txt)
- [media-production-mobile-v2.txt](prompts/media-production-mobile-v2.txt)
- [media-production-states-v1.txt](prompts/media-production-states-v1.txt)
- [media-production-states-v2.txt](prompts/media-production-states-v2.txt)
- [production-create-mobile-v1.txt](prompts/production-create-mobile-v1.txt)
- [production-handoff-mobile-v1.txt](prompts/production-handoff-mobile-v1.txt)
- [production-handoff-mobile-v2.txt](prompts/production-handoff-mobile-v2.txt)
- [production-plan-desktop-v1.txt](prompts/production-plan-desktop-v1.txt)
- [production-plan-desktop-v2.txt](prompts/production-plan-desktop-v2.txt)
- [reference-understanding-desktop-v1.txt](prompts/reference-understanding-desktop-v1.txt)
- [reference-understanding-desktop-v2.txt](prompts/reference-understanding-desktop-v2.txt)
- [transcript-desktop-v1.txt](prompts/transcript-desktop-v1.txt)
- [transcript-desktop-v2.txt](prompts/transcript-desktop-v2.txt)
- [transcript-mobile-v1.txt](prompts/transcript-mobile-v1.txt)
- [transcript-states-v1.txt](prompts/transcript-states-v1.txt)
- [transcript-states-v2.txt](prompts/transcript-states-v2.txt)
- [upload-tasks-desktop-v1.txt](prompts/upload-tasks-desktop-v1.txt)
- [upload-tasks-desktop-v2.txt](prompts/upload-tasks-desktop-v2.txt)
- [upload-tasks-mobile-v1.txt](prompts/upload-tasks-mobile-v1.txt)
- [upload-tasks-mobile-v2.txt](prompts/upload-tasks-mobile-v2.txt)
- [upload-tasks-states-v1.txt](prompts/upload-tasks-states-v1.txt)

## 新增提示词（自动补全，仅登记文件，不表示采用）

- [reference-generation-desktop-v1.txt](prompts/reference-generation-desktop-v1.txt)
- [reference-generation-mobile-v1.txt](prompts/reference-generation-mobile-v1.txt)

## 新增提示词（自动补全，仅登记文件，不表示采用）

- [reference-generation-desktop-v2.txt](prompts/reference-generation-desktop-v2.txt)
- [reference-generation-mobile-v2.txt](prompts/reference-generation-mobile-v2.txt)

## 新增提示词（自动补全，仅登记文件，不表示采用）

- [delivery-checklist-desktop-v1.txt](prompts/delivery-checklist-desktop-v1.txt)
- [delivery-checklist-mobile-v1.txt](prompts/delivery-checklist-mobile-v1.txt)
- [delivery-checklist-mobile-v2.txt](prompts/delivery-checklist-mobile-v2.txt)
- [delivery-checklist-states-v1.txt](prompts/delivery-checklist-states-v1.txt)
- [delivery-fixed-review-desktop-v1.txt](prompts/delivery-fixed-review-desktop-v1.txt)
- [script-coverage-desktop-v1.txt](prompts/script-coverage-desktop-v1.txt)
- [script-coverage-desktop-v2.txt](prompts/script-coverage-desktop-v2.txt)
- [script-coverage-mobile-v1.txt](prompts/script-coverage-mobile-v1.txt)
- [script-coverage-mobile-v2.txt](prompts/script-coverage-mobile-v2.txt)
- [script-coverage-states-v1.txt](prompts/script-coverage-states-v1.txt)
- [script-coverage-states-v2.txt](prompts/script-coverage-states-v2.txt)
- [script-structured-desktop-v1.txt](prompts/script-structured-desktop-v1.txt)
- [script-structured-desktop-v2.txt](prompts/script-structured-desktop-v2.txt)
- [script-structured-desktop-v3.txt](prompts/script-structured-desktop-v3.txt)

## 新增提示词（自动补全，仅登记文件，不表示采用）

- [paper-edit-desktop-v1.txt](prompts/paper-edit-desktop-v1.txt)
- [paper-edit-mobile-v1.txt](prompts/paper-edit-mobile-v1.txt)
- [paper-edit-states-v1.txt](prompts/paper-edit-states-v1.txt)
- [paper-edit-states-v2.txt](prompts/paper-edit-states-v2.txt)
- [voice-studio-desktop-v1.txt](prompts/voice-studio-desktop-v1.txt)
- [voice-studio-desktop-v2.txt](prompts/voice-studio-desktop-v2.txt)
- [voice-studio-mobile-v1.txt](prompts/voice-studio-mobile-v1.txt)
- [voice-studio-states-v1.txt](prompts/voice-studio-states-v1.txt)

## 新增提示词（自动补全，仅登记文件，不表示采用）

- [voice-configuration-mobile-v1.txt](prompts/voice-configuration-mobile-v1.txt)

## 新增提示词（自动补全，仅登记文件，不表示采用）

- [delivery-extended-controls-v1.txt](prompts/delivery-extended-controls-v1.txt)
- [delivery-extended-desktop-v1.txt](prompts/delivery-extended-desktop-v1.txt)
- [delivery-extended-mobile-v1.txt](prompts/delivery-extended-mobile-v1.txt)
- [delivery-extended-mobile-v2.txt](prompts/delivery-extended-mobile-v2.txt)
- [delivery-extended-states-v1.txt](prompts/delivery-extended-states-v1.txt)
- [script-file-import-desktop-v1.txt](prompts/script-file-import-desktop-v1.txt)
- [script-file-import-desktop-v2.txt](prompts/script-file-import-desktop-v2.txt)
- [script-file-import-mobile-v1.txt](prompts/script-file-import-mobile-v1.txt)
- [script-file-import-states-v1.txt](prompts/script-file-import-states-v1.txt)
- [voice-configuration-mobile-v2.txt](prompts/voice-configuration-mobile-v2.txt)
- [voice-configuration-mobile-v3.txt](prompts/voice-configuration-mobile-v3.txt)

## 新增提示词（自动补全，仅登记文件，不表示采用）

- [caption-layout-desktop-v1.txt](prompts/caption-layout-desktop-v1.txt)
- [caption-layout-mobile-v1.txt](prompts/caption-layout-mobile-v1.txt)
- [caption-layout-states-v1.txt](prompts/caption-layout-states-v1.txt)

## 新增提示词（自动补全，仅登记文件，不表示采用）

- [delivery-recovery-states-v2.txt](prompts/delivery-recovery-states-v2.txt)
- [pronunciation-desktop-v1.txt](prompts/pronunciation-desktop-v1.txt)

## 新增提示词（自动补全，仅登记文件，不表示采用）

- [caption-layout-mobile-detail-v1.txt](prompts/caption-layout-mobile-detail-v1.txt)
- [project-lifecycle-actions-v1.txt](prompts/project-lifecycle-actions-v1.txt)
- [project-lifecycle-controls-v1.txt](prompts/project-lifecycle-controls-v1.txt)
- [project-lifecycle-controls-v2.txt](prompts/project-lifecycle-controls-v2.txt)
- [project-lifecycle-states-v1.txt](prompts/project-lifecycle-states-v1.txt)
- [project-overview-desktop-v1.txt](prompts/project-overview-desktop-v1.txt)
- [project-overview-mobile-v1.txt](prompts/project-overview-mobile-v1.txt)
- [project-provision-record-v1.txt](prompts/project-provision-record-v1.txt)
- [pronunciation-controls-v1.txt](prompts/pronunciation-controls-v1.txt)
- [pronunciation-mobile-v1.txt](prompts/pronunciation-mobile-v1.txt)
- [pronunciation-mobile-v2.txt](prompts/pronunciation-mobile-v2.txt)
- [pronunciation-mobile-v3.txt](prompts/pronunciation-mobile-v3.txt)
- [pronunciation-states-v1.txt](prompts/pronunciation-states-v1.txt)

## 新增提示词（自动补全，仅登记文件，不表示采用）

- [brand-kit-controls-v1.txt](prompts/brand-kit-controls-v1.txt)
- [brand-kit-controls-v2.txt](prompts/brand-kit-controls-v2.txt)
- [brand-kit-desktop-initial-brief.txt](prompts/brand-kit-desktop-initial-brief.txt)
- [brand-kit-desktop-v1.txt](prompts/brand-kit-desktop-v1.txt)
- [brand-kit-desktop-v2.txt](prompts/brand-kit-desktop-v2.txt)
- [brand-kit-mobile-v1.txt](prompts/brand-kit-mobile-v1.txt)
- [brand-kit-mobile-v2.txt](prompts/brand-kit-mobile-v2.txt)
- [brand-kit-placement-v1.txt](prompts/brand-kit-placement-v1.txt)
- [brand-kit-states-v1.txt](prompts/brand-kit-states-v1.txt)
- [brand-kit-states-v2.txt](prompts/brand-kit-states-v2.txt)
- [project-list-lifecycle-mobile-v1.txt](prompts/project-list-lifecycle-mobile-v1.txt)
- [project-list-lifecycle-mobile-v2.txt](prompts/project-list-lifecycle-mobile-v2.txt)
- [project-list-lifecycle-v1.txt](prompts/project-list-lifecycle-v1.txt)
- [project-list-lifecycle-v2.txt](prompts/project-list-lifecycle-v2.txt)
- [pronunciation-local-draft-v1.txt](prompts/pronunciation-local-draft-v1.txt)
- [pronunciation-recovery-withdraw-v1.txt](prompts/pronunciation-recovery-withdraw-v1.txt)

## 新增提示词（自动补全，仅登记文件，不表示采用）

- [local-drafts-concurrency-v1.txt](prompts/local-drafts-concurrency-v1.txt)

## 新增提示词（自动补全，仅登记文件，不表示采用）

- [entity-details-actions-v1.txt](prompts/entity-details-actions-v1.txt)
- [entity-details-desktop-v1.txt](prompts/entity-details-desktop-v1.txt)
- [entity-details-desktop-v2.txt](prompts/entity-details-desktop-v2.txt)
- [entity-details-desktop-v3.txt](prompts/entity-details-desktop-v3.txt)
- [entity-details-types-controls-v1.txt](prompts/entity-details-types-controls-v1.txt)
- [entity-details-types-controls-v2.txt](prompts/entity-details-types-controls-v2.txt)

## 作品集合与独立本机草稿最终采用范围（2026-09-16）

- [collections-desktop-v2.prompt.txt](generated/collections-desktop-v2.prompt.txt)：内置imagegen原提示词，对应图稿已自评及root独立有限批准；实际数量、来源与权限不得照抄样例。
- [collections-controls-v1.prompt.txt](generated/collections-controls-v1.prompt.txt)：内置imagegen原提示词，对应图稿已自评及root独立有限批准；实际数量、来源与权限不得照抄样例。
- [collections-mobile-v2.prompt.txt](generated/collections-mobile-v2.prompt.txt)：内置imagegen原提示词，对应图稿已自评及root独立有限批准；实际数量、来源与权限不得照抄样例。
- [collections-states-v1.prompt.txt](generated/collections-states-v1.prompt.txt)：内置imagegen原提示词，对应图稿已自评及root独立有限批准；实际数量、来源与权限不得照抄样例。
- [collections-desktop-v1.prompt.txt](generated/collections-desktop-v1.prompt.txt)：保留被拒旧稿，不作为实施依据。
- [local-drafts-concurrency-v1.txt](prompts/local-drafts-concurrency-v1.txt)：已批准共用控件，应用于词典、集合、声音及品牌各自scope；复用不代表另一次生图。最终限制见 [本机草稿评审](local-drafts-review.md) 与 [声音增量](voice-local-drafts-review.md)。

## 新增提示词（自动补全，仅登记文件，不表示采用）

- [entity-details-mobile-v1.txt](prompts/entity-details-mobile-v1.txt)
- [entity-details-state-editor-v1.txt](prompts/entity-details-state-editor-v1.txt)
- [entity-details-state-editor-v2.txt](prompts/entity-details-state-editor-v2.txt)
- [entity-details-states-v1.txt](prompts/entity-details-states-v1.txt)

## 新增提示词（自动补全，仅登记文件，不表示采用）

- [prompt-author-desktop-v1.txt](prompts/prompt-author-desktop-v1.txt)
- [prompt-author-desktop-v2.txt](prompts/prompt-author-desktop-v2.txt)
- [prompt-author-mobile-v1.txt](prompts/prompt-author-mobile-v1.txt)
- [voice-imported-originals-v1.txt](prompts/voice-imported-originals-v1.txt)

## 新增提示词（自动补全，仅登记文件，不表示采用）

- [prompt-author-mobile-v2.txt](prompts/prompt-author-mobile-v2.txt)

## 新增提示词（自动补全，仅登记文件，不表示采用）

- [canvas-relations-desktop-v1.txt](prompts/canvas-relations-desktop-v1.txt)
- [canvas-relations-desktop-v2.txt](prompts/canvas-relations-desktop-v2.txt)
- [canvas-relations-desktop-v3.txt](prompts/canvas-relations-desktop-v3.txt)
- [canvas-relations-desktop-v4.txt](prompts/canvas-relations-desktop-v4.txt)
- [canvas-relations-mobile-v1.txt](prompts/canvas-relations-mobile-v1.txt)
- [prompt-author-controls-v1.txt](prompts/prompt-author-controls-v1.txt)
- [prompt-author-controls-v2.txt](prompts/prompt-author-controls-v2.txt)
- [prompt-author-mobile-v3.txt](prompts/prompt-author-mobile-v3.txt)
- [prompt-author-run-controls-v1.txt](prompts/prompt-author-run-controls-v1.txt)
- [prompt-author-states-v1.txt](prompts/prompt-author-states-v1.txt)

## 新增提示词（自动补全，仅登记文件，不表示采用）

- [canvas-relations-desktop-v5.txt](prompts/canvas-relations-desktop-v5.txt)

## Prompt实验 AI02 生成记录（2026-09-21）

官方参考、十二轮原图SHA、自审与根审见 [实验评审](prompt-experiment-review.md) 和 [生成记录](prompt-experiment-generation-record.json)。最终五张为setup-v2/results-v4/mobile-v1白色确认面板/controls-v3/states-v2；原图只定义布局，真实数据和权限来自后端。

- [prompt-experiment-setup-v1.txt](prompts/prompt-experiment-setup-v1.txt)
- [prompt-experiment-results-v1.txt](prompts/prompt-experiment-results-v1.txt)
- [prompt-experiment-mobile-v1.txt](prompts/prompt-experiment-mobile-v1.txt)
- [prompt-experiment-controls-v1.txt](prompts/prompt-experiment-controls-v1.txt)
- [prompt-experiment-states-v1.txt](prompts/prompt-experiment-states-v1.txt)
- [prompt-experiment-setup-v2.txt](prompts/prompt-experiment-setup-v2.txt)
- [prompt-experiment-results-v2.txt](prompts/prompt-experiment-results-v2.txt)
- [prompt-experiment-controls-v2.txt](prompts/prompt-experiment-controls-v2.txt)
- [prompt-experiment-states-v2.txt](prompts/prompt-experiment-states-v2.txt)
- [prompt-experiment-results-v3.txt](prompts/prompt-experiment-results-v3.txt)
- [prompt-experiment-results-v4.txt](prompts/prompt-experiment-results-v4.txt)
- [prompt-experiment-controls-v3.txt](prompts/prompt-experiment-controls-v3.txt)

## 新增提示词（自动补全，仅登记文件，不表示采用）

- [asset-organization-controls-v1.txt](prompts/asset-organization-controls-v1.txt)
- [asset-organization-controls-v2.txt](prompts/asset-organization-controls-v2.txt)
- [asset-organization-desktop-v2.txt](prompts/asset-organization-desktop-v2.txt)
- [asset-organization-desktop-v3.txt](prompts/asset-organization-desktop-v3.txt)
- [asset-organization-import-v1.txt](prompts/asset-organization-import-v1.txt)
- [asset-organization-import-v2.txt](prompts/asset-organization-import-v2.txt)
- [asset-organization-mobile-flow-v1.txt](prompts/asset-organization-mobile-flow-v1.txt)
- [asset-organization-mobile-v1.txt](prompts/asset-organization-mobile-v1.txt)
- [asset-organization-mobile-v2.txt](prompts/asset-organization-mobile-v2.txt)
- [asset-organization-states-v1.txt](prompts/asset-organization-states-v1.txt)
- [asset-organization-states-v2.txt](prompts/asset-organization-states-v2.txt)

## 新增提示词（自动补全，仅登记文件，不表示采用）

- [skill-install-dependency-v1.txt](prompts/skill-install-dependency-v1.txt)
- [skill-install-desktop-v1.txt](prompts/skill-install-desktop-v1.txt)
- [skill-install-desktop-v2.txt](prompts/skill-install-desktop-v2.txt)
- [skill-install-mobile-v1.txt](prompts/skill-install-mobile-v1.txt)
- [skill-install-states-v1.txt](prompts/skill-install-states-v1.txt)
- [skill-install-upgrade-v1.txt](prompts/skill-install-upgrade-v1.txt)

## 新增提示词（自动补全，仅登记文件，不表示采用）

- [skill-install-mobile-v2.txt](prompts/skill-install-mobile-v2.txt)
- [skill-install-states-v2.txt](prompts/skill-install-states-v2.txt)
- [skill-install-upgrade-v2.txt](prompts/skill-install-upgrade-v2.txt)

## 新增提示词（自动补全，仅登记文件，不表示采用）

- [skill-install-legacy-confirm-v1.txt](prompts/skill-install-legacy-confirm-v1.txt)
