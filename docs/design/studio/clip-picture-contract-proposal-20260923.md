# PF13.2 静态画面参数合同提案

状态：供 Root 审阅；尚未实施。2026-09-23。

本批只闭合片段的静态裁切、位置、等比缩放、不透明度。关键帧、旋转编辑、转场、图片运动不在本批，因此 PF13.2 仍是 partial。

## 已核实的现状

检查了正式 backend 418 的 14 个关键文件；工作区同名文件 SHA 均与 `.local/backend-build-2026-09-23T04-50-07-671Z` 一致。本次只读取文件，没有访问 DB/API、运行服务或修改产品。

- `internal/data/commands.go:904` 的 `clip.upsert` 用明确白名单读取字段，再 patch 更新既有行；未提供的字段不会自动覆盖。当前没有静态画面字段。
- `internal/data/timeline_edit.go` 拆分、修剪、滑动使用完整行拷贝，现有行落库只 patch 时间、轨道、速率；新片段的入参白名单需要扩展。
- `internal/data/clip_replacement.go:144` 只更新 Take、源入点、播放速率。因此新增静态参数可保留，但替换后的媒体适用性必须重新校验。
- `internal/data/archive.go:595` 导入明确挑选 clip 字段。仅加数据库列会在导入时丢失画面设置。
- `studio/src/Timeline.tsx:16` 的 `inputClip` 和 `packages/editor-core/src/domain.ts:110` 的 `TimelineClipInput` 也明确枚举字段。复制/插入路径必须携带 visual；普通更新缺席字段的保留策略不能代替新片段复制。
- 快照用 `to_jsonb` 和 `API()` 转换；分支复制和字段级合并保存整行，通用撤销按真实 changed fields 恢复。
- v2 的 `RenderVisual` 明确固定 `opacity=1 / transform=identity / fit=contain`。身份校验、关系校验、执行器均拒绝其他值。
- v2 每个片段先 contain，再 `pad` 成整幅画布，随后 overlay。这块 pad 默认不透明。直接把旧片段改成透明 letterbox，会露出旧作品原来不可见的下层。
- v2 探测器明确拒绝 Display Matrix 和非零 rotate 元数据。不能把它称为已经做过方向归一化。
- v2 独立使用 `orafo.media.export.plan.v2 / orafo-media-plan-v2`，工作流接纳与执行都校验固定 snapshot、plan 和 execution profile。

## 推荐持久化合同

新增 nullable `clips.visual` JSONB，旧行保持 SQL NULL，不批量回填。不修改 Asset、Take 或原件。

```ts
type ClipVisual = {
  version: 1;
  crop: { leftBP: number; topBP: number; rightBP: number; bottomBP: number };
  position: { xBP: number; yBP: number };
  scaleBP: number;
  opacityBP: number;
};
// Clip.visual?: ClipVisual | null
```

全部 BP 字段是整数，100 BP = 1%，10000 BP = 100%，无浮点持久化。对象必须字段齐全、无未知字段、无字符串数字、NaN、Infinity、额外 schema 或曲线。

| 项目 | 建议约束 | 确定含义 |
| --- | --- | --- |
| 四边裁切 | 每边 0..9900；左+右、上+下各 <10000 | 相对方向归一化后源像素宽高，不允许空裁切区 |
| x/y | -10000..10000 | 相对输出宽/高的中心偏移；0 居中，+x 向右，+y 向下 |
| scale | 2500..40000 | contain 后等比缩放 25%..400%，10000 表示 100% |
| opacity | 0..10000 | 0 全透明，10000 保留源 alpha；不影响声音 |

上述范围已按 Root 2026-09-23 的反馈收敛。UI 用百分数显示，最多两位小数。尺寸预算还需独立限制，不能只靠 scale 范围限制内存。

写入语义必须三态明确：

1. `visual` 缺席：新片段为 legacy 默认，既有片段保留当前 visual。
2. `visual: null`：明确恢复 legacy 默认，进入普通命令历史、可撤销。
3. 完整对象：替换这一片段的完整静态设置。禁止部分对象 merge；否则重试和重置很难复核。

旧 `clip.upsert` 仅改速度/音量/时间时必须保留 visual；不能在构造完整 patch 时写入默认对象或 null。保存画面使用 `clip.visual.set` 命令，payload 严格为 `{usageId, visual}`，visual 必须明确出现，且只能为完整对象或 null。只改 visual，并要求 entity/usage scope、usage revision、编辑租约、源/目标轨道未锁定和 editor 权限。`clip.upsert` 同时允许完整 visual/null，服务端共享严格校验器，方便导入与插入。UI 实际保存使用专门命令，避免旧全量表单覆盖其他字段。

只有媒体片段且当前画面轨道上的图片/视频支持写入非空 visual；音轨和 placeholder 拒绝新增设置。含 visual 的片段移动到纯声音轨道应明确报错，要求先重置，不能静默忽略。替换 Take、归档导入、分支合并、撤销后的完整行也调用同一结构与适用性校验。

`API()` 对 SQL NULL 的 visual 省略输出，避免仅新增 nullable 列就改变旧快照的 API 表示；真实历史 JSON 不回写。数据库 `to_jsonb(row)` 的物理行摘要仍会因新列出现而变化，发布验证需明确允许“新增 null 列”而非声称所有物理行 SHA 不变。

## 几何与图层合同

新明确 visual 层执行顺序：

1. 验证 immutable source 的 SHA/大小/实际探测信息。
2. 以固定、明确记录的方向操作得到规范源像素空间。禁止依赖 FFmpeg 隐式 autorotate。
3. 对规范源宽 W、高 H，裁切边界 `x0=floor(W*leftBP/10000)`、`x1=ceil(W*(10000-rightBP)/10000)`；y 同理。使用半开区域 `[x0,x1)×[y0,y1)`，必须至少 1×1。
4. 裁切后先等比 contain 到输出宽高，随后应用 scale。compiler 使用整数/有理数算出最终 raster 尺寸；定稿后固定一种舍入规则（建议正数 nearest、half-up，至少 1 像素）。不交给浏览器自行求近似。
5. 片段中心为输出中心加 `(xBP*outW/10000, yBP*outH/10000)`；compiler 冻结实际整数 overlay x/y，建议 `floor(value+0.5)`。允许部分或完全出框，输出画框裁断溢出内容。
6. 保留原图 alpha，乘 opacity；图层空白透明。按现有固定 track order、usage order 叠加到项目背景。声音总线保持 v2 策略。
7. 字幕最后进入同一成片合成器。代理 MP4 和最终 MP4 调用同一版本渲染路径。

固定计划同时保存用户归一化参数与解析后的 cropPixels / scaledPixels / overlayPixels，并严格重新计算核对；篡改 resolved 几何后重新计算 planDigest 也不能通过。浮点只出现在固定 FFmpeg 滤镜参数字符串边界，不能参与身份判断。

透明层建议采用明确的 RGBA/straight-alpha 图像路径，exact crop，不加不透明 pad。具体滤镜精度、插值、像素格式转换是 v3 execution profile 的一部分，必须用安装版本真实执行验证。不能用 CSS 预览冒充同源渲染证明。

兼容层：visual 缺席/null 的片段继续使用 `legacy-opaque-contain-v2`。只有全部为 legacy 的新请求才继续产生 v2；包含任意显式 visual 的作品产生 v3，v3 中未编辑片段明确标成 legacy 层。旧固定 v2 计划永远由原算法执行，不升级身份或重写输出。新明确 visual 即使全是中性数值，其透明 letterbox 与旧 pad 也可能不同，因此“重置”应保存 null。未改动 legacy 草稿不能仅因点击保存就转为中性对象。

## 方向范围需要 Root 定稿

推荐本批以可验证的方向为边界：正交 0/90/180/270 度与 EXIF 1..8 可做明确归一化；任意角度、剪切、透视、冲突/缺失矩阵、未支持的非方形采样像素拒绝。这属于源方向校正，不增加用户旋转控件。

实现不能只读取 `rotation` 数字后忽略 Display Matrix 其余项。需要保存 probe v2 的原始方向事实、明确的规范化操作、规范宽高，并有真实非对称四角夹具验证。若本批工期不够，安全缩小为“只接受已确认为 identity 的源方向，其他明确不支持”；不能仍声称已支持方向校正。

## v3 版本与路由隔离

建议新建 `RenderPlanV3` / `RenderVisualV3` / v3 compiler / v3 renderer，复用不变的 source/time/audio/caption 纯函数。避免把 v2 常量原地改成 3，避免 v2 struct 新增必写字段引起历史摘要变化。

- plan schema 3，compiler `orafo-render-plan-v3`，renderer `orafo-ffmpeg-plan-v3`，profile ID `ffmpeg-timeline-v3`，新的 probe schema 与其 digest。
- 独立 workflow `orafo.media.export.plan.v3`、queue `orafo-media-plan-v3`、activity 名称和 spool 身份；旧 v0/v2 route 保留且不改工作流历史。
- `StoredRenderOptionsV3` 独立；旧 `StoredRenderOptions` 解码/摘要不变。v3 请求必须带 `schemaVersion=3` 和 expectedPlanDigest。
- 同一 export ID 跨 v2/v3 请求必须 idempotency conflict，不能重新编译旧请求。先查旧请求身份，再做当前作品编译。
- 旧 v2 编译若遇到非空 visual 必须明确报 unsupported，不能忽略新画面字段返回成功。
- 建议新 v3 plan URL 与 program preview 路由/使用日记命名空间独立；可用 `/render-plan/v3` 与 `/render-preview/program-v3/...`。通用 GET status 可读取既有版本，但不在恢复时 POST 新任务。Root 可保留对外同一路径，只要请求、ticket、cacheKey、frontend strict parser 全部显式区分版本。
- 新 v3 preview 继续共享现有进程总并发 2、每工作区 1、128 MiB 输出检查和取消槽位生命周期。不能新建 manager 绕开总预算。
- 有新旧 render-plan union 时，preview journal 的旧 v2 unknown/checking/awaiting 必须仍可按原路由 GET 复核，不能自动迁移、删除或重放。

## 编辑器保存行为

由 Root 图像设计并评审后实现。8 个百分数输入只改本地草稿；显式保存一次命令。“重置数值”只改本地草稿，不能自动保存。需要明确区分 neutral visual 与 legacy null：推荐补充“恢复原始画面”动作，将草稿设为 null 并解释恢复原来的画幅补边；neutral visual 始终说明“画幅外透明，下层可见”。Root 尚待决定采用独立第 9 个操作还是统一将重置标为恢复原始画面。关闭/切换片段/切分/换版本前有未保存提示，不能悄悄把旧草稿提交到新 usage。

保存时固定 usageId、usageRevision、takeId、trackId、scope；未知回执按原 commandId GET 恢复，不生成新 commandId。确认保存后重新读服务端修订，停止并使旧 programme ticket 失效；下次显式播放才生成新节目代理。草稿区即使做示意预览，也需显示“未保存”，不能标成最终节目效果。

### 原命令回执

现有服务没有适用于此命令的通用 GET 回执。建议新建受限读接口：

`GET /projects/{projectID}/clips/{usageID}/visual/commands/{commandID}?branchId={branchID}`

查询必须匹配 workspace、project、branch、commandId、`type='clip.visual.set'`、payload.usageId、`actor_id=current actor`。读取前后复核项目/成员访问权；不能因当前 clip 已删除就隐藏已经提交的原回执。访问其他 actor/usage/branch 的身份返回不存在，不泄漏存在性。

成功返回：

```ts
{
  schemaVersion: 1,
  commandId: string,
  type: 'clip.visual.set',
  workspaceId: string,
  projectId: string,
  branchId: string,
  actorId: string,
  usageId: string,
  visual: ClipVisual | null,
  result: CommandResult // 现有 domain.Result，不另造扁平成功回执
}
```

前端比较所有身份、visual 精确数值、result.commandId 和 result.branchId。确认回执仅代表原提交已完成；当前 clip 可能又被编辑或删除，所以另读最新 snapshot，不能用历史回执覆盖现状。HTTP 404、403、网络失败继续保留原 journal；不自动 POST、换身份、清草稿或宣布未执行。此接口不复用现有 caption receipt，因为它没有当前 actor/usage 的完整验证。

## 所有权建议

| 所有者 | 独占文件范围 | 交付 |
| --- | --- | --- |
| picture_contract（我） | domain 新 visual/v3 合同；migration；data commands/timeline/archive/replace/undo 及其测试 | 数据闭环、白名单/权限/保留策略、v2 身份金样测试 |
| media 实施代理 | 新 media v3 compiler/probe/renderer/workflow；明确列出的 shared adapter | 真实像素/音频/方向/多层 alpha；v2 原路径回归 |
| Root 或前端代理 | editor-core DTO、Timeline 入口、新 PictureEditor、v3 parser/client/intent/hook | 经图像评审的 UI、草稿状态机、真实浏览器验收 |
| Root 集成 | HTTP/worker 注册、API schema、固定候选、部署与实际新夹具 | 版本接纳、真实 Temporal、代理与成片一致，原项目保护 |

`commands.go`、`timeline_edit.go`、`archive.go` 和 shared `domain/render_plan.go` 不允许多个代理同时改；新增类型应优先新文件。生成 OpenAPI/DTS 由 Root 最后统一生成。仅从正式 418/569 基线加明确 overlay，不把当前工作树整体拍入候选。

## 必须验收的闭环

- 缺席/default 片段旧 v2 JSON、digest、profile 和真实 output golden 不变；旧固定计划与新进程读取一致。
- 两个使用同一 Take 的 Clip 独立设置；旧 clip.upsert 修改音量/时长后 visual 不丢。
- 非法 crop/边界/null/缺席/未知字段、scope、租约、轨道锁、revision、只读角色拒绝且零业务写入。
- 保存→读取→重开→重置→撤销；拆分两段、修剪/滑动/移动、插入/覆盖、换 Take、分支复制/合并和导出源工程导入均保持参数；后续冲突撤销拒绝。
- 非对称四角原件核验方向与 crop；小尺寸/奇数尺寸/接近 100% 总裁切；位置正负、缩放上下限、完全出框；0/50/100% 与有源 alpha 的图片；三层透明叠加，legacy 黑边保留。
- 同计划真实代理/成片固定时间码 RGB 与 PCM 对比；视觉变化不改变音频或源 SHA。真实 v3 Temporal 工作流/队列以及固定新 profile 的 publication proof。
- 网络不明恢复、旧 preview 请求隔离、取消仍占槽到进程结束、尺寸/时间/磁盘预算、手机 320/390 与桌面 1280 的真实控件验收。

## 官方依据

FFmpeg 官方文档说明 crop 精度选项、overlay 的 alpha/像素格式以及输入 autorotate 行为。这里的版本隔离、几何舍入、预算与兼容策略是本项目的设计决策，仍需真实夹具验证。

- [FFmpeg crop](https://ffmpeg.org/ffmpeg-filters.html#crop)
- [FFmpeg overlay](https://ffmpeg.org/ffmpeg-filters.html#overlay)
- [FFmpeg video options](https://ffmpeg.org/ffmpeg.html#Video-Options)

## 待 Root 定稿

1. nullable visual + legacy opaque 兼容层已获 Root 同意；还需确定重置数值与恢复原始画面的可见区别。
2. 本批方向校正做到正交/EXIF，或明确仅支持 identity；不能模糊声称支持。
3. Root 已定位置中心偏移 0%，范围 ±100%；缩放 25%..400%；每边裁切 0..99%，每轴合计 <100%。
4. v3 独立类型/执行 profile/队列，前端新旧请求恢复并存；确认各代理文件所有权后才实施。
