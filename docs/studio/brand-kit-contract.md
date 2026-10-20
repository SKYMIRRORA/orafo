# PF06.1 品牌母版包契约与已验范围

2026-09-16。五张最终内置 imagegen 图已获 root 独立有限审批；031 已应用，原生主链/控件/上传/跨标签共 17 组及真实 PG/HTTP 通过。仅关闭下文有证据的实现切片，PF06.1/06.5 保持 partial；Canon/系列/剧情时间等仍是完整产品待完成范围。

## 依据与当前能力

已读主文4.6–4.10、27.6、PF11.2；产品版图J3的权威产品层/行级检查；画布第10.3和路径A的确定性合成/局部影响；Harness第5.1–5.5的事实权威与范围冲突。品牌事实写BrandKitRevision，Memory只索引，生成候选不自动成为已发布事实。

研究起点时仓库没有 BrandKit/Canon 领域。当前已落地 BrandKit/不可变 Revision/项目 Pin 子集，以下既有条件作为原设计依据保留。Asset有workspace_id与project_id，文件内容走既有assets/objectstore/hash；Command强制project/branch并提供身份、CAS、幂等、事件和当前权限复核。DesignEditor已有entity.properties中的image/text/rect图层及同renderArtboard预览/PNG输出，但没有品牌引用，也允许图层变形/任意URL。已有UploadService支持PNG/JPEG/GIF/文本/音视频，不能冒称SVG/用户字体已受检可用。

## 范围与身份

| 对象 | 权威与版本责任 |
|---|---|
| BrandKit | workspace目录项，稳定UUID、名称、ownerProjectId/ownerBranchId、revision、publishedRevisionId、archivedAt。源项目只是现命令/素材的所有权容器，不另造存储或执行队列；明确显示来源项目。跨工作区不可引用。 |
| BrandKitDraft | 草稿直接存 brand_kits.document，使用该行 revision CAS，不另建草稿表。草稿不进入制作/新项目引用；仅 source project/branch 写。分支/ZIP 复制为新身份未发布草稿，来源历史另存审计。 |
| BrandKitRevision | 不可变UUID与递增版本号、body canonical SHA、source资源SHA、createdBy/At、publicationNote。发布是作者确认该包版本可被引用，不等于客户审核/法律授权/交付批准。旧版本可读。 |
| ProjectBrandKitPin | 当前project/branch固定kitId+revisionId+hash、pinRevision CAS、采用者/时间与source→target Asset映射。唯一(project,branch,kit)。新发布不自动改变任何pin。 |
| BrandUsage | 查询已存在设计image层的品牌来源字段产生使用投影；不另建与设计层互相冲突的作品真源。变体UUID不随名称变化。 |

目录按当前workspace和源项目实际权限过滤；当前项目成员机制尚是workspace角色，不把未实现的逐客户ACL声称已实现。目标项目采用前重新检查源包和原件访问、目标写权限及当前revision；不得仅因拿到UUID就绕过源访问。归档源项目/品牌包不破坏已固定历史及已交付成片，新采用/新发布按明确状态阻止。

## 版本1 body

- `logos[]`：稳定variantId、label、purpose(primary/mono/light/dark/custom)、original AssetRef、可选composition AssetRef；每个AssetRef包含sourceProjectId/assetId/SHA/mime/bytes/width/height。原件与变体均明确上传，不以改颜色、删除底或AI重绘自动生成品牌权威。变体关联parentVariantId可空；更换原件产生新草稿/版本，旧引用不变。
- 原件初期PNG可直接合成。SVG可规划为受限原件附件：保留完整bytes/hash、鉴权attachment下载，不inline执行，不fetch外链，不假装已受检渲染；必须另附可解码PNG才允许合成。实施前扩展现Asset服务的受限brand-original入口，仍复用同存储，不以普通文本冒充SVG成功。JPEG可保存但不能假装透明；动画GIF不作为本期精确标识合成输入。
- 每个变体的`clearSpace`用明确坐标单位：v1为**完整原件画框高度的比例**，整数万分比，四边分别0..20000；绝不猜字母x高度或裁掉原件透明内边。用户可另写规则说明，复杂logo特征参考测量待后续。`minimumWidthPx`为数字输出实际像素，不等于浏览器CSS像素；印刷`minimumWidthMm`仅记录说明，本期没有DPI/CMYK印刷认证。
- `colors[]`：稳定id、名称/用途、sRGB HEX(含alpha不支持时明确拒绝)、可选原始CMYK/Pantone备注。不用HEX自动转换后宣称印刷准确。
- `fonts[]`：稳定id、用途、family、weight/style、来源URL/资料AssetRef/声明备注、可选deploymentFontId+SHA。仅当前部署精确可用的固定字体能用于本期受控样张，其他字体明确“仅引用，未安装”，不回退并假称品牌一致。收录字体名称不证明商用授权，用户声明和许可证原件分别标记；不下载/安装任意外部URL字体。
- `voice`：口吻说明、推荐例句、不推荐例句。`prohibited[]`：稳定id、literal/policy、正文与理由；literal按明确大小写/Unicode规则检查，语义禁用只提示人工核对，不伪装模型已审核。
- `rightsNotes`：可选声明、来源/许可资料、填写者/时间；缺失显示“未提供说明”，有文字显示“用户声明，未验证”。没有“自动授权通过”或因发布变绿。

## 写入与恢复

复用CommandService。规划`brandKit.create/save/publish/archive`运行于明确ownerProject/ownerBranch；`brandKit.pin`运行于目标project/branch。每个命令检查指定草稿/kit/pin revision，publish还绑定期望bodyhash与全部源AssetSHA。两个发布竞态只允许一个成功；不可变版本从不in-place UPDATE。

unknown本机保存原commandId+完整payload+actor/workspace/project/branch；GET命令回执只查询，不POST。GET404不证明未送达，只有显式重试完全相同身份和payload；新编辑必须等原操作确定。只读仅GET原件/版本/回执，没有重试POST。CAS时服务器和本机草稿并列，重新读取不自动重基或提交。离线草稿本机命名空间隔离，不自动发布。

上传成功但草稿保存失败显示“原件已保存，品牌草稿未更新”，不伪称整体回滚。服务器不能信任客户端mime/hash/当前权限；下载鉴权并核对实际关联。所有写入用当前membership二次校验。

## 固定与逐项目升级

发布v2后影响GET列出权限内pin仍指v1的项目/分支、差异条目、实际品牌图层使用数、未确认/失效引用；不可见项目不泄漏名称。输出基于kitRevision/pinRevision/设计entityRevision组成的影响digest。新发布本身不改项目。

每次只升级一个显式project/branch的pin，绑定targetRevision与expectedPinRevision和impactDigest；若项目或包变化要求重新查看。旧设计层保留明确v1与原件SHA并标明“项目基线已升级，现有图层仍为v1”，不自动换图、不改Take/Clip/固定审核/成片。用户未来显式替换该图层才能形成新设计修订。已交付项目可保留旧版，选择保留不是批准v2，也不改变已有交付包。全选全部升级不在本期。

采用跨项目源素材复用Asset/内容寻址object，不建立新存储。目标Asset登记新身份但同bytes/SHA，provenance保留源workspace/project/asset与kitRevision/variant；同pin命令幂等去重。采用后当前项目依赖本地固定Asset映射，不将源私有URL直接塞进目标Design层。服务端先验证可用对象，未接管成功不写pin；事务外文件缓存失败按现Asset幂等机制恢复。

## 精确图层合成

本期优先PNG原件/受检PNG变体；明确动作“作为图层加入设计”选当前设计和输出尺寸，在预览中显示该变体版本。写入现design CreativeEntity properties的image层，附`brandRef:{kitId,revisionId,revisionHash,variantId,sourceAssetId,targetAssetId,sha256}`，位置尺寸仍是设计画布输出像素。

品牌层使用实际Asset URL解析、原alpha、等比缩放，不重绘、不调色/透明度、不拉伸或自动裁边。整数1:1放置应逐像素一致；缩放通过同一确定性渲染器按声明插值，不能承诺缩放后bytes或原像素恒等。允许的位置/尺寸要按minimumWidth与四边留白检查；留白针对画布边界及本期可枚举的其它图层矩形，不声称能检查照片内部内容遮挡。旋转、复杂蒙版、滤镜、透视、印刷色彩本期阻止或待验，不能默默降级。

旧普通设计层不自动升为品牌层；只校验明确brandRef。Backend命令守卫拒绝改品牌源、拉伸/调色/透明度绕过；预览/PNG输出从同一冻结版设计和AssetSHA解析，保留原层可编辑。导出仍是design候选，不自动采纳或写Timeline。生成模型可用于背景候选，不能用生成Logo图替代权威图层。

## 兼容、归档与待验

新项目包/固定snapshot需携带pin版本内容、目标Asset以及原件SHA/来源审计；导入新workspace不得冒充可编辑原BrandKit或新批准。外部workspace引用变为只读来源审计，显式复制新包才产生新UUID/草稿且原声明不升级为法律授权。Branch clone复制pin选择及本地Asset映射，保留原不可变revision来源；merge pin作为整体CAS，不逐字段拼出不存在的版本。

实际迁移031包含 brand_kits、brand_kit_revisions、project_brand_kit_pins，并扩充既有上传类型 brand-svg；复用 assets/revisions/commands/outbox。草稿直接使用 brand_kits.document 与 revision，不另造存储。每个 Pin 最多保留 100 个不可变版本。

实际文件：domain/brand_kit.go、data/brand_kit.go、httpapi/brand_kit.go、studio/BrandKitStudio.tsx+CSS、独立brand-kit测试。共享commands/server/snapshot/archive/types与DesignEditor最小段接线，均已协调最小接线，Workbench 入口由 root 完成。每种新增控件先图审，本机草稿库复用已批准的共享图和组件。

实际验收见 [品牌证据](../evidence/brand-kits/README.md)。原生 1440/390 主链、两个项目各自 pin、两类 unknown、真实 reviewer、同品牌/不同品牌双标签草稿、上传重开、真实 PG/HTTP 分支与 ZIP/固定 source ZIP、坏文件拒绝和精确 PNG 通过。未宣称全部 1920/设备/辅助技术矩阵或8089正式发布已通过。

本机草稿使用每表单唯一 ID/owner/revision，session 指针重开只复制来源。回执绑定原 ID/修订与完整提交输入；另一个表单只 GET 回执不清当前草稿。原提交占位和同 ID 清理使用 navigator.locks，格式损坏保留原 bytes 并禁写。原件上传会话存入独立草稿，关闭暂停窗口传输，不将服务端校验误称回滚。

留白背景排除仅适用于 Logo 下方、无旋转且完整覆盖画板的 image/rect；其他可见图层矩形照常检查。说明明确不分析背景图片内部内容或自动对比度。目录受实际 workspace 角色保护，不声称逐客户权限。
