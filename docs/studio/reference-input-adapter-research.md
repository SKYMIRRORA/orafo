# 人物参考与首帧视频：协议研究与实现契约

核验日期：2026-09-16。已接入 ReferenceBinding → 授权原件 → 冻结 Run → Gateway → 候选 Take，并实现桌面/390 手机入口。实际 PostgreSQL、Temporal worker 进程终止恢复、HTTP 协议 mock 和浏览器验收见 `evidence/reference-production/README.md`。本报告不把本地协议测试视作真实模型品质验收；供应商小样由根代理另行登记。其余未实现的非文本参考仍明确拒绝。

## 官方协议结论

| 能力 | 真实字段 | 本轮准备器边界 |
| --- | --- | --- |
| image-01 人物参考 | `/v1/image_generation` 的 `subject_reference[].type="character"`、`image_file=data URI` | 一张已确认人物整体正向引用；PNG/JPEG，小于 10 MB。不是商品、风格、负向或蒙版控制 |
| MiniMax-H3 / H3-Max 首帧 | `/v2/video_generation` 的 `content[]` 增加 `type=image_url`、`role=first_frame`、`image_url.url=data URI` | 一张已确认整体首帧；PNG/JPEG、≤30 MB、各边 256–5760、宽高比 0.4–2.5。画幅 adaptive |

人物 API 的 character 用途、文件要求见 [MiniMax image-to-image](https://platform.minimax.io/docs/api-reference/image-generation-i2i)。官方未给人物参考数组最大数量；本阶段一张是我们的实现限制。官方还列出 image-01-live，本准备器暂未实现。人物外观是生成引导，不能承诺身份完全相同或像素保持。

视频首帧、参考角色互斥、尺寸和参数见 [MiniMax 视频 v2 创建接口](https://platform.minimax.io/docs/api-reference/video-generation-v2-create)。首帧/尾帧不能与 reference_image/video/audio 混用；本阶段只实现首帧。图生视频采用 adaptive，其他合法 ratio 会被供应商忽略，UI 必须显示“跟随首帧”。H3 为 4–15 整数秒、768P/2K；H3-Max 为 5–15 秒、480P/768P。本阶段不加官方 schema 未列出的 generate_audio。不能把“作为首帧输入”描述成逐像素锁定输出首帧。

公开 HTML 隐藏的 child 字段通过同一官方页面 `.md` 的 OpenAPI 完整文本核对。未从第三方教程推断协议。

## 现有 SY 实现核对

只读取了已获授权的 `SY/backend/internal/model/minimax_image.go` 和 `minimax_video.go`，没有读取、打印或复制 `.env` 密钥。

- image adapter 已将 SubjectRef 转成 character / image_file，可复用概念，仍需 ORAFO 自身授权素材链。
- video adapter 有 first_frame 对应；省略有图请求的固定 ratio 符合 adaptive 语义。
- SY 的 generate_audio、first frame 与 reference_audio 混用不能直接移植，当前官方 schema 不支持这一组合。
- ORAFO 的已有 H3 票据落库、只 GET 恢复、未知结果不重发路径继续复用，不创建另一套付费重试逻辑。

## 已接线的对外 schema

GET `/api/v1/runtime/reference-inputs?projectId=...&branchId=...&targetObjectId=...&modality=image|video` 返回本次实际 `briefDigest`、模型 capability、来源图/修订、原件证据与 `unsupported`。预检通过授权读取核对原字节、解码和 JPEG EXIF，不调用供应商；恰好一张受支持引用且需求无阻断才 `ready=true`。读取期间来源变化返回冲突，不混用前后快照。

现有 POST `/api/v1/runtime/runs` 增加：

```json
{
  "referenceInputs": [
    { "bindingId": "confirmed-reference-uuid", "expectedRevision": 3 }
  ],
  "expectedBriefDigest": "64-hex-digest-returned-by-the-reviewed-GET",
  "expectedReferenceModel": "image-01"
}
```

外部只选已有 ReferenceBinding ID 和用户核对版本。角色、Take、SHA、源图 URL、路径、base64、crop 等不能由调用者覆盖。`projectId`、`branchId`、`targetObjectId` 沿用现有冻结 Scope；`mode=delegate`，预算 `maxSteps=1`，对应媒体数量为 1。目标限定同分支；引用可作用于该目标或项目，不可读取其他目标的私有引用。客户端必须提交刚核对的 Brief digest 与模型，准入事务与冻结 snapshot 对照，不能用服务器最新值替代草稿版本。

首帧 `video.ratio=adaptive`，并提交当前模型真实 `durationSeconds`、`resolution`；含引用却携带固定画幅会拒绝。无引用的文生视频保留原来的具体画幅规则。capability 独立为 `image.reference` / `video.first_frame`；只有已配置且实现适配的模型可用。模型质量未验收状态另行声明，不放通整个 non-text reference 类别。

### 内部证据结构

`FrozenReferenceInput` 保留 bindingId/revision、role、versionPolicy、sourceEntityId/revision、takeId/revision、assetId、SHA256、mimeType、size、width、height、providerPath。当前没有裁剪或重编码，源原件 SHA 就是传入字节 SHA。

- image source map：`subject_reference[0].image_file`。
- video source map：`content[1].image_url.url`，接线必须保证 content[0] 是唯一合并文本项。若将来多文本项，构建器应返回实际索引，不能继续硬编码。
- 参考快照保存在 Run / attempt 私有输入中；API 展示只给去敏后的来源证据。base64 fragment 字段 `json:"-"`，不写事件、日志、URL 查询参数或 browser localStorage。
- PNG/JPEG 原字节完整解码、尺寸、大小和 SHA 核验后传输。JPEG 只读解析实际 APP1/TIFF，允许无 Orientation 或正常值 1；旋转/翻转、错误字段类型/数量、损坏偏移或循环 IFD 会在 GET 预检拒绝。不会静默变换原图。此修复来自真实已审 JPEG 原件有 EXIF、没有方向字段却被原先保守规则误拒绝的发现；该原件的原字节 smoke test 已通过。
- 通用解码资源上限 33,177,600 像素属于我们的实现边界；image-01 官方未在该页给这一尺寸上限，UI 应说明“当前支持上限”，不能冒充官方限制。

## 已新增接口与真实范围

文件：`backend/internal/harness/reference_inputs.go`、`reference_runtime.go`、`reference_orientation.go`、`internal/gateway/reference_inputs.go`。

1. `Repository.PinReferenceInputs`：读取现有权威 Brief resolver，确认单个 whole/include/confirmed binding，核对 revision、同 workspace/project/branch 的真实 Asset→Take→Entity 关系；image 人物入口要求源对象类型 character，作为明确创作语义，不代表自动人脸识别。
2. `Activities.PreparePinnedReferenceInputs`：重用当前 worker 权限 guard，重新读取绑定，对比冻结来源，授权 AssetLoader 读取，再转换 fragment。
3. `BuildReferenceFragments`：纯离线字节校验与供应商字段组装；只返回一个角色正确的 fragment。没有网络副作用。

Pin 是准备器；Run Create 和 PrepareAttempt 已通过 `lockReferenceAdmission` 获取与领域命令相同的项目聚合锁，再核对实际成员权限、Brief digest 与引用快照后登记派发 intent。真实 PG 并发测试验证源编辑持锁时派发等待，提交新版本后旧派发被拒绝。已拿到票据的旧请求继续只读收集，不会以新输入重新收费生成。

## 接线顺序与权限/候选策略

1. 准入：当前用户须 owner/editor，实时成员未 disabled，项目/分支可写，绑定状态和所有必需 Brief 输入可用；冻结角色、来源、输入与模型配置指纹。一张参考上限、支持范围均先拒绝，不收取费用。所有未被消费的必需引用仍报具体 bindingId 的 unsupported。
2. 派发：在现有 BeforeDispatch 的事务/锁边界核对 Brief digest、绑定 revision 与 current 版本策略的 Take/Entity 修订，随后登记 dispatch intent。锁需要和作品命令的项目写锁相同；不能在事务外先“检查最新”再不带比较地写入。权限撤回、引用解除/改用途、current 采用版本漂移时保留草稿，要求重新核对。
3. fixed 引用保持当初明确绑定的 Take/原件，不随新的采用版本替换；current 引用在每次新制作时明确冻结当时采用版。制作已经派发后，两者都不可改写外部请求的既定输入。
4. 供应商请求：Gateway 新增仅服务端可填的二进制参考字段，接收准备器 fragment；不得让 HTTP body 透传供应商 JSON。视频复用 Checkpoint ProviderJob；已出票据只读 Resume，不重新 POST。未出票据的未知结果继续显式 unknown，不建议“换一次尝试”。
5. 收集：保存到原 branch/target 的新候选 Take，provenance 包含 source map、模型、attempt、参考用途与版本。再次鉴权后才发布候选。禁止 Take.select、修改 Clip 或把人工已采用版本覆盖。若方向过期标记 stale；人工自行决定是否保留。被冻结原件仍可追溯。
6. 结果核对：人物相似度、首帧贴合度和运动结果必须人工验收。来源 hash 校验成功不等于生成质量通过；不用绿色盾牌宣称身份或品牌保护。

## 测试证据与明确边界

2026-09-16：纯字节契约 8 组、真实 PG/HTTP 7 组、Gateway HTTP mock 2 组、真实 Temporal/PG/OS worker 终止恢复 1 组通过。可选实际 JPEG 原件 smoke test 单独通过。前端回执测试 8 条（含既有媒体回归），真实浏览器 source CAS/SSE/390/unknown GET-only 通过；详细命令和截图见验收 README。

测试覆盖 fixed 原件不漂移、current 改版阻止旧请求、模型变更/URL 注入拒绝、viewer/reviewer 禁提交、生成中撤权不发布、unknown 重复执行不重复 POST、进程恢复只 GET 取回同一票据、旧方向候选标记 stale 且不采用。供应商由本地 HTTP 服务替代，不能据此宣称人物相似度或 H3 运动品质通过。人物仅一张 character、视频仅一张 firstFrame；商品、风格、局部、负向、尾帧、混合音频及多图仍未实现。

## UI 官方参考与选择

- [Adobe Firefly 首尾帧制作流程](https://helpx.adobe.com/firefly/web/work-with-audio-and-video/work-with-video/generate-videos-using-images.html)：借用把图片作为明确帧角色、预览紧邻参数的组织方式；不照搬其模型裁剪或画幅行为。
- [Adobe Photoshop 引用用途](https://helpx.adobe.com/photoshop/desktop/create-open-import-images/create-images/use-reference-images-for-consistent-results.html)：借用“先说明引用用途”的交互，不照搬其他模型的对象/局部编辑能力。
- [Adobe Firefly 构图参考](https://helpx.adobe.com/firefly/web/work-with-images/generate-images/match-image-composition-to-reference-image.html)：用途与强度由能力决定。MiniMax 当前人物协议未提供强度，因此 ORAFO 不画强度滑块。

沿用 ORAFO 已审的 `02-workspace-home-v2` 与 `01-canvas-v2` 白灰/深青视觉。桌面/手机图经自评修订 v2、父级亲审后实现 `ReferenceProductionDialog.tsx`，WorkBench 更多菜单已集成。实际界面只读取真实数据；验收人物缩略图是明确标识的确定性图形，测试项目结束后归档。
