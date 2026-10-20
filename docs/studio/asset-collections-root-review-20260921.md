# 素材集合管理：根审记录

2026-09-21。此处记录候选证据，不表示集合管理UI已发布。v2集合仍属于方案，素材资料仍项目共用；旧v1集合及其他作品身份保持。

## 后端审查

Root读审独立undo/history实现、domain类型、HTTP入口，以及命令分发/通用undo和既有集合API相对已冻结037的差异。

- 条件撤销仅接受本人、同工作区/项目/方案、未撤销的单集合save/archive。创建后不用硬删除逆操作，改走归档。
- 预览在重复读事务读取；执行在现有项目写入及成员锁内锁原commands行，重新计算完整digest。当前revision须等于原after，即使值被改回也拒绝旧撤销。
- 原成员增删记录不能当管理撤销；排序及逆操作继续更新成员代次，不能掩盖此前精确成员撤销的ABA冲突。
- 通用undo在任何资源写入之前检查整笔旧changes，含任一v2素材集合即拒绝。没有通过新command类型名遗漏旧历史。
- 查看历史/预览/原提交回执继续遵循读权限；归档可合法查看，但写入仍由现有归档与角色守卫拒绝。

## 冻结验证

候选 `.local/backend-build-2026-09-21T08-45-26-794Z` 从335文件方法安装最终base叠加10个明确集合源码，再在候选目录自身生成OpenAPI，共341文件；没有覆盖共享current指针，没有新迁移。

功能代理定向真实PG/HTTP19项通过：`evidence/backend-snapshot-2026-09-21T08-46-21-111Z/result.json`。首轮错误码断言与OpenAPI来源混用失败仍保留，未算通过。

Root独立完整回归 `evidence/backend-snapshot-2026-09-21T08-52-25-465Z/result.json` 为 **371项（含子测试）PASS、0FAIL、6SKIP**。覆盖旧v1/其他命令及harness现有回归；6个跳过为外部Seaweed/大上传/JPEG方向路径，不能算已验证。测试环境只有隔离PG/Temporal和本机mock，没有供应商凭据。

## 当前边界

12轮界面设计中通过的8类图稿已由Root亲看，拒绝版本保留。最终真实浏览器主链 `evidence/asset-collections-native-2026-09-21T09-24-38-415Z` 和状态补验 `evidence/asset-collections-states-2026-09-21T09-25-47-555Z` 已通过：新建空集合、资料/完整顺序、精确成员增删、ABA与真实409冲突、条件撤销、归档恢复、失去回包后viewer/归档owner的GET恢复、离线草稿、真实auth/锁等待失效后不发送、缺失引用保留、入口返回焦点。0模型请求，夹具原件/素材资料/非空既有使用前后全等。

Root亲看桌面资料对照与加入预览、手机隐藏已选及完整顺序、只读回执恢复，以及最终6张补图（所选末尾、排序末尾、离线输入、缺失引用、归档末成员、冻结原提交），布局/可读性/底部操作区通过。6产品文件+2测试已由功能代理冻结，见 `evidence/asset-collections-frozen-20260921/manifest.json`，等待正式发布后的实际bundle验收。

AC-M06包导入/克隆后的v2集合实际编辑、AC-M14同轮100混合导入至排序冲突链仍缺该轮新UI证据，由独立脚本继续补验。上述结果不把PF18.1或完整产品标记全部完成。

17:36新版生产后，主链12组/16图及状态9组/8图全部通过（`evidence/asset-collections-production-20260921-1740`、`evidence/asset-collections-states-production-20260921-1740`）。Root再亲看4张生产图通过，实际JS/CSS字节已记录，0模型/0页面错误，原件及既有使用保持，专有fixture归档。后续M06/M14深验发现非默认方案保存后因branches query重新读取导致界面回退默认方案，Root已安排AssetsStudio窄修并独立复验；原先服务端身份/写入通过不能替代这一视觉失败。

18:04:26该窄修已正式发布。Root审查4处窄diff并亲看native4图及生产1808四图；选择以workspace/project/branch作用域保存，同scope可保留合法列表占位数据，临时读取失败不再静默回默认方案。生产 `evidence/asset-collections-branch-production-20260921-1808/browser/result.json` 6项通过，实际入口index-CTQGI4WP和AssetsStudio-8qS7uMzo字节可追溯。跨项目请求均用该项目自己的方案，返回原方案的未发草稿恢复；不据此声称真实跨workspace设备矩阵已全通过。新100混合导入95原件及实际ZIP重映射证据见 `evidence/asset-collections-frozen-20260921/M06-M14-final-facts.md`；早期视觉失败保留。
