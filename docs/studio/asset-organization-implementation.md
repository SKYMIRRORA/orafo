# 素材整理与目录导入：当前实现边界

2026-09-21。PF18.1 保持 **partial**。本轮完成下面列明的 native 子集、真实 PostgreSQL 检查及8089导入4文件生产定点；资料/集合的生产结果另行登记。完整 PF18/PX18、未列出的状态和设备继续属于未完成范围。

## 设计来源

[合同与官方参考](../design/studio/asset-organization-contract.md)、[图稿评审](../design/studio/asset-organization-review.md)和[生成记录](../design/studio/asset-organization-generation-record.json)分别保留来源、语义裁决、12 张原件与 SHA。六张最终图先自审和根审再实施；mobile-flow-v1 由根审，其余五张另有 Canvas 独审。11 份原始提示词存在，desktop-v1 原始提示词未保留，不补写成原文。

## 当前可执行行为

- `AssetMetadata` 是项目共用的显示名、标签和用途；不可变 Asset 原件身份、SHA、字节、原文件名独立保留。另一个方案修改资料，当前素材库通过项目事件读取新资料。
- 固定选择顺序及名称编号、前后缀、标签添加/移除/替换、用途设为/清空、当前方案素材集合，先服务端预览全部字段与成员差量，再用确切 Asset scope、修订和摘要原子提交。
- v2 素材集合只接收同项目手动固定 Asset 成员；v1 作品集合继续使用作品身份。素材集合不调用“放回画布”。方案克隆保留共享原件身份，项目包克隆重映射原件、资料和集合成员；旧包建立默认资料。
- 批次历史与原 commandId 回执可读取。未知结果保留原意图，只 GET 核验，不换身份重发。降为 viewer 后仍可核验本人原批次，禁止新写。
- 撤销只回退原批次写入的字段及成员差量，保留后来修改的其他字段和另加成员。相同字段改后又改回、相同成员移出再加入均能阻止整批撤销；不覆盖整个旧对象。
- [目录导入](import-batches-implementation.md)先持久全部清单再逐项 hash/传输；相对路径严检、SHA+大小查重、同名异字节独立提示、skip 与 keep 独立决定、中断重选同原件及原上传身份恢复。现导入会创建 Asset/Entity/Take/BoardItem，UI 明示且不自动采用。

## 实际证据

| 范围 | 环境与结果 |
| --- | --- |
| 资料/集合后端 | [12 项定向检查](../evidence/asset-organization-backend-2026-09-21T04-44-45-050Z/README.md)，真实隔离 PG/HTTP，含原件保持、scope/权限、整批冲突、字段/成员 ABA、v1/v2、项目包与方案克隆。 |
| 资料/集合实机 | [native v22 主链](../evidence/asset-organization-2026-09-21T05-27-43-957Z/README.md)，真实 Chrome 1550×1050 / 390×844，6 原件；6 Asset/6 Take/11 Entity/11 BoardItem/4 Clip 前后完全一致。18 个启用按钮/select 及应用按钮有 44px/中心命中检查。 |
| 反馈定点 | [中文未知回执](../evidence/asset-organization-feedback-2026-09-21T05-51-08-013Z/result.json)与[失效预览对比度修复](../evidence/asset-organization-feedback-2026-09-21T05-54-58-817Z/result.json)均为真实提交/并发；后者浅黄深字对比 7.4997。根代理亲看桌面/390 通过。旧白字黄底图保留为修正过程，不作合格图。 |
| 导入后端 | [8 项真实 PG 检查](../evidence/import-batches-backend-2026-09-21T05-34-14-472Z/result.json)，含最终事务查重守卫、无效决定无副作用、失败/过期来源、过期 checking 已提交恢复，以及 basename 与旧上传一致验证。 |
| 目录导入实机 | [100 文件主链](../evidence/import-batches-2026-09-21T05-26-04-763Z/README.md)，5 组 PASS；95 完成/3 失败/1 取消/1 跳过，一个本机 hash 暂态错误显式继续恢复。原件 SHA/未采用候选/唯一登记核验，不声称首次全部成功。 |
| 手机决定/回执 | [4 文件独立补验](../evidence/import-batch-layout-2026-09-21T05-31-39-202Z/README.md)，2 组 PASS；两个完整决定及底部确认均 44px 以上、可见和中心命中。真实 skip 丢回执后 GET 恢复，只有一次 decision POST 和 3 份 Asset。 |
| 8089导入生产定点 | [4组独立PASS](../evidence/import-batch-layout-production-2026-09-21T06-06-31-740Z/README.md)：4项真实清单先保存、3原件SHA/未采用、重复及390完整决定、skip丢回执/重载恢复、极端basename单项失败/原manifest幂等。未重跑native100文件长链。 |

所有 UI 夹具为专属验收项目，结束归档；临时成员停用。无付费模型调用。资料主链 v22 的过期预览 HTTP 实际为 400 + `asset_metadata_preview_changed`；新的409映射由资料整理生产单元复验，不能改写既有证据。主链之后的basename校验修复已有真实PG及新版8089直接API边界证据。

## 未完成范围

8089已发布035/036，导入4文件定点已过；资料整理已另完成[生产6份完整主链与409/反馈](asset-portal-production-verification.md)。真实生产预览失效和同字段撤销冲突均409，拒绝无部分写入；原件/作品五组记录保持、viewer原回执GET-only、390焦点/44px均通过。没有把native100文件或隔离PG结果改称生产结果。PF18.1完整异常/权限/设备/辅助技术矩阵仍未穷尽；浏览器文件夹和拖放组合、1000项上限实际UI、各浏览器句柄/磁盘失败等继续待验。390画布重载时默认展开检查器会遮住更多菜单，本轮先用真实收起按钮关闭再进入；这个额外步骤如实保留。

更广 PF18/PX18 中的 OCR/段落/画面命中证据搜索、代理/波形索引、重链接与两个项目替换影响、完整素材收件箱尚未因此完成。v2 素材集合暂限固定手动成员；没有暗称支持动态素材规则。批次资料撤销不是撤销已导入原件；不会删除原件或取消既有制作。

生产定点脚本与执行条件见[导入实现说明](import-batches-implementation.md#生产定点准备)。本次登记不提高 verified 数量。
