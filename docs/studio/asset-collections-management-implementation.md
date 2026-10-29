# v2 素材集合管理实现与验收

2026-09-21。当前为 **已发布且生产主链/状态验收通过；非默认方案刷新热修也已8089定点验收**。PF18.1 仍 partial；本页不缩小完整需求，也不把 v1 作品集合当作 v2 素材集合。

## 已实现

素材库无需勾选即可打开素材集合；素材整理工作面也有同一管理入口，返回保留原整理草稿并恢复焦点。集合维持当前方案范围，原件与素材资料仍是项目共享范围。列表只接受合法 v2/asset 定义，展示稳定集合与原件身份。

空创建、名称/说明、完整顺序、成员增删、归档/恢复分别核对与独立提交。成员增删沿用精确批次；管理撤销只在当前修订等于原提交后修订时成立。即使值改回原样，ABA 仍拒绝；逆操作产生新修订且不倒退成员写入代次。通用撤销先扫描整笔旧 changes，有任意 v2 集合即整体拒绝，不能先写其他资源再失败。

未知提交只 GET。真实命令已派发后的断线、404 保留原身份与对应草稿；可证明尚未调用命令接口的关闭/权限变化，则按同 key 锁和 command ID 清除未派发身份，保留草稿，避免永久卡在404。迟到旧回执不得清除新提交。归档项目和 viewer 的合法原回执仍可读，禁止新写。输入离线保存在本机，重新联网先读当前修订。

## 设计准入与冻结

官方参考、12轮生成、自审及 Root 根审见 [设计合同](../design/studio/asset-collections-management-contract.md)、[评审记录](../design/studio/asset-collections-management-review.md)和[生成源映射](../design/studio/asset-collections-generation-record.json)。Root 已批准最终5主图、6补图；实际 AppShell 沿用现有产品。

6产品文件、2测试及脚本精确 SHA 与副本见 [冻结清单](../evidence/asset-collections-frozen-20260921/manifest.json)。后端候选为 `.local/backend-build-2026-09-21T08-45-26-794Z`，341文件，未新增迁移。后续 Root 网关改动不混称本轮集合源。

## 已取得的证据

- [后端定点](../evidence/backend-snapshot-2026-09-21T08-46-21-111Z/README.md)：真实 PG/HTTP 19 PASS、0 FAIL、0 SKIP，含 v1 回归和 OpenAPI。
- [Root 全后端](../evidence/backend-snapshot-2026-09-21T08-52-25-465Z/result.json)：371 PASS（含子测试）、0 FAIL、6 SKIP。跳过外部对象存储/大上传/JPEG方向路径，不声明无跳过。
- [浏览器主链](../evidence/asset-collections-native-2026-09-21T09-24-38-415Z/README.md)：12检查、16截图，真实 CAS409、ABA拒绝、成员与排序专属撤销、真提交失回包后 viewer GET恢复、固定选择、44px与末项滚动。
- [状态补验](../evidence/asset-collections-states-2026-09-21T09-25-47-555Z/README.md)：9检查、8截图，归档 owner、读取失败、缺失引用、离线闭开、迟到 auth/lease-preflight关闭、归档后GET恢复。30实际模块响应记录对应6唯一SHA，原始响应文件均可重算。
- 前端全套17文件/109测试 PASS，`tsc --noEmit` exit0；新增17项针对原身份、传输空对象、迟到响应/存储失败等风险。输出转录来源在冻结清单，未伪造原始日志。
- [8089生产主链](../evidence/asset-collections-production-20260921-1740/README.md)与[生产状态](../evidence/asset-collections-states-production-20260921-1740/README.md)：17:36:28发布后的真实Chrome/API/PG，12+9检查、16+8图通过。实际5个JS资源SHA记录包括`index-CsOtHJtR.js`与`AssetsStudio-CUSU-GDm.js`，0供应商调用；只操作新建专属项目并归档，未触及3个保护作品。Entity已亲看4图，Root根审待补。
- [新100混合导入](../evidence/import-batches-2026-09-21T09-31-02-209Z/result.json)与[同一夹具贯通](../evidence/asset-collections-import-chain-2026-09-21T09-40-11-576Z/README.md)：100实际目录项为95可用/3失败/1取消/1跳过；95原件逐ID/名称/SHA/大小/MIME映射全等，21图片/3视频/4WAV/67文字。实际95份资料+成员批次、后续移出/顺序/条件撤销及精确批次冲突完成。原件和非空引用全等，资料仅按明确前缀规则改变。

浏览器使用专属项目，结束归档/停用临时 editor；0模型调用。Assets、AssetMetadata与非空 Entity/Take/BoardItem/Clip逐结构全等。主链6份PNG包括同名不同字节原件；不把它称作混合重媒体。缺失原件与读取503为显式响应注入；实际文件没有删除。失败轮及原因在两个README保留。

## AC-M06 / M14 追加与发现修复

AC-M14上述新导入→整理→管理→冲突的native链已补；不是旧100结果或6PNG主链的重命名。M06实际复制方案为新Collection/EntityID而同项目AssetID共享；真实ZIP导出/新项目导入中95AssetID和v2成员/顺序重映射，v1仍指Entity；导入后新UI改名/条件撤销通过，来源命令回执404。实际包SHA和原始ZIP保留。

M06独立亲看发现自动断言没有捕获的缺陷：非默认方案保存后，AssetsStudio在project revision改变时重取分支列表，临时undefined导致回默认branch并关闭集合。原保存没有丢失，但体验未通过；原`visual-review.json`与失败截图保留，不被后来的PASS覆盖。

Root授权仅修AssetsStudio：显式选择绑定workspace/project，列表placeholder只复用同scope，未知/失败列表不改变已选ID。[独立热修delta](../evidence/asset-collections-branch-refresh-hotfix-20260921/manifest.json)保留原6文件冻结；[6项真实定点](../evidence/asset-collections-branch-refresh-2026-09-21T09-52-39-388Z/README.md)证明非默认保存/延迟刷新/503草稿/实际跨项目/返回草稿，原件与非空引用保持。跨workspace仅源码guard审查，未称已运行切换。Root已亲看native4图与窄diff批准，18:04:26 draft-mobile发布已包含此delta。[8089热修定点](../evidence/asset-collections-branch-production-20260921-1808/README.md)6组、5图通过，新2个专属工程包fixture结束归档，来源整个snapshot不变。真实入口index-CTQGI4WP.js与AssetsStudio-8qS7uMzo.js的5响应SHA已留。Entity及Root亲看4生产图通过；1806首轮的“目标分支读取时必禁用”脚本假设未考虑自身合法缓存，失败记录保留，未修改产品适配测试。

## 剩余范围

其余矩阵的多标签页/完整撤权、数量极限等应分别引用本轮单元/PG或补验，不能把场景名称一概标全通过。PF18.1整体剩余导入/异常矩阵、v2动态/混合集合及PF18.2–18.5/PX18范围保留；本轮提供完整固定集合管理的具体证据，不提升整条需求为verified。
