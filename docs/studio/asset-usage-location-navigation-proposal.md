# 素材使用位置导航：只读实施提案

2026-09-21，Entity只读源码审查。承接 `asset-usage-impact-contract.md` 与 domain DTO。此文件是计划，尚未改变产品；新UI仍等Canvas图稿及Root批准。库存/依赖/位置仍按接口类别区分，导航没有采用、替换或生产任务授权。

## 现有缺口与复用点

| 入口/组件 | 实际代码与约束 | 导航所需最小变化 |
| --- | --- | --- |
| `WorkspaceLanding.tsx:90` OpenTarget | 只有 entityId、branchId、review/candidates/overview/canvas | 向后兼容增加显式 usageLocation 判别联合；不要扩展成任意字符串surface |
| `App.tsx:276` openProject | sessionStorage键只有projectId；路由传branch；无workspace/session绑定 | 新位置请求带workspace/user/project/branch、requestId；同项目再次定位也必须触发处理。旧入口保持 |
| `Workbench.tsx:392` effect | 读取时只解析entityId/panel，先移除target；找到entity必定强制canvas，取第一个BoardItem | 新位置分支先等待真实scope匹配，再复核资源；不能被末尾entity→canvas覆盖或按entity猜资源 |
| `Timeline.tsx:15` TimelineView | selected/tick/playing是局部state；Clip稳定data-usage-id，轨道data-track-id；source/program两个媒体入口 | 加已验证的定位prop；按ClipID选中、暂停、节目tick定位、scroll/focus精确clip；不调用update/edit/replacement |
| `editors.tsx:111` DesignEditor | 打开先恢复本机board草稿，默认最后图层；ReadonlyObject仅整体DesignPreview | 图层必须按保存entity.properties.elements与稳定LayerID复核。不能把草稿位置当已保存位置；需专门只读定位路径或经批准的保存预览/草稿冲突状态 |
| `BriefStudio.tsx:17` / `ReferenceBindings.tsx:8` | Brief默认overview；binding从BriefContext另GET。pick会setSpec，并触发草稿localStorage保存 | 新定位只切references并滚动/聚焦保存行，不调用pick、不覆盖spec草稿；独立高亮bindingId与只读来源详情 |
| `TranscriptStudio.tsx:10` | 默认第一doc，或恢复entity级本机草稿；listen会立即播放 | 加精确transcriptId/revision/Take/Asset/sourceRange定位；只GET复核、暂停并定位保存来源；不得调用listen或改成已采用Take，不覆盖本机校正文稿 |

## 建议身份合同

新 `workLocation.ts` 内定义可序列化判别联合，公共部分为 requestId、workspaceId、userId、projectId、branchId、kind、resourceId/revision、assetId/SHA/size；按类别携带 entityId/revision、takeId、boardItemId、timelineId/trackId、layerId、bindingId 或 transcriptId/sourceRange。输入来自后端条目，但到达组件后仍当不可信定位请求。

到达目标时，先确认当前用户/工作室与请求一致，当前snapshot project/branch完全一致。未取得目标分支时等待，不清除target、不fallback到默认方案。scope切换或新requestId取消旧目标；同项目重复点击产生新requestId，可重新定位。先暂停工作区与目标内媒体，再定位；禁止自动play。失效/403/404只显示已失效或不可访问，不按名称、相同SHA或entity的首个使用位置替代。

当前资源需要满足以下关系，不能只校验ID存在：

- Clip：clip.id/timelineId/trackId/entityId/takeId，track→timeline，Take→entity/Asset，Asset→project及SHA/size；按当前有效时间基准转换节目位置。时间/资源修订改变则要求重新读取影响结果，不静默使用旧startTick。只选中和定位当前Clip，不调用take.select、clip.upsert或timeline.edit。
- Board：精确BoardItemID→boardId→当前project.boardId及entityId；当前采用Take→目标Asset一致。隐藏状态只能提示/只读定位，不能发board visibility命令，也不能挑同entity另一摆放代替。
- Layer：当前保存的design/panel实体及revision、elements中的精确layerId/type=image/assetId；隐藏层仍保留身份，不自动取消隐藏。当前恢复草稿可能与保存层不同，须单独只读保存预览，不能覆盖草稿。
- Binding：GET当前BriefContext，绑定ID/revision、confirmed状态、fixed/current策略与对应真实来源身份匹配；定位保存条目不等于编辑pick。fixed保留保存源，current按当前服务端关系复核；不能把已变化绑定改成另一源。
- Transcript：GET当前方案转录列表的精确docID与revision，再验source Take/Asset/entity、SHA、1000ms时间、sourceRange。普通采用修订变化不应改来源；真正源或doc修订变化需重新查询。定位属于保存doc，不能默认第一份，也不能误用同entity本机另一doc草稿。

Asset/Take库存不是实际位置。不在本片声称库存条目已精确定位某个Clip；是否提供原件详情/候选查看由已批准impact UI决定。

## 最小文件集与实现顺序

第一独立贯通建议 Clip + Board，先解决当前entity强制canvas错误：新增 `studio/src/workLocation.ts`（类型/纯校验）及其有价值的身份测试；修改 `WorkspaceLanding.tsx` 的类型导出、`App.tsx` 的带身份传递、`Workbench.tsx` 的专门路由分发、`Timeline.tsx` 的定位prop。合计1新模块+4现有产品文件；后端/迁移不改。Workbench须Root明确释放后才编辑。

其余类别不降格为“打开对象即完成”：Binding再改 `BriefStudio.tsx`/`ReferenceBindings.tsx`；Transcript再改 `TranscriptStudio.tsx`；Layer需要 `editors.tsx`/`ReadOnlyObject.tsx` 的保存态定位边界，具体UI等图审。若这些状态未包含在当前impact设计中，先补目标页窄状态图，不伪称全位置支持。

不重写已有编辑器/时间线，不把导航模块耦合到command服务。已存在本机草稿、未知提交身份和timeline replacement会话均须保存，不因外部导航隐式提交或丢弃。

## 有意义的验收

1. 同entity同Take至少两Clip、不同轨道和时间，点击第二处只选第二Clip，视口命中真实DOM、节目暂停于准确时间；快连续跨项目/跨方案定位不串身份。
2. 同entity多个BoardItem精确第二ID；隐藏目标提示且snapshot无变；不存在/旧修订目标不fallback。
3. design/panel双层同Asset，精确第二LayerID；存在未提交本机草稿时保留其字节，导航展示保存位置及明确边界。
4. confirmed fixed/current两个binding与已有本机引用草稿；定位特定行，不调用pick或保存，原稿storage保持。
5. 同entity两doc/同源旧采用：精确doc和范围、暂停不play；本机校正草稿全等；错branch/资产SHA/范围/旧doc修订拒绝。
6. archived owner/viewer可定位、无写；撤权/404清除受限内容。所有浏览器非GET拦截，命令/Run/任务与原件及两方案snapshot前后全等。实际定位screenshots按已批设计核对1440/390/320；权限注入与真实服务端证据分别记录。

本提案不证明项目内现有所有编辑入口零副作用；实现时逐个检查目标组件挂载effect，特别是draft恢复/持久化和播放。不能只靠0服务端POST忽略本机草稿损失。
