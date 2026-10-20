# 蒙版图像编辑实现与验收

当前实现单张 PNG/JPEG 源图的局部编辑。完整链路使用真实 PostgreSQL、Temporal、素材命令事务和私有 S3；本轮模型服务均为明确标记的本地 HTTP mock，没有调用真实模型，也没有验证模型审美或供应商实际支持的全部尺寸。

## 使用契约

`POST /api/v1/runtime/runs` 使用现有 Run 结构，增加以下字段。

```json
{
  "projectId": "项目 UUID",
  "targetObjectId": "源 Take 所属对象 UUID",
  "goal": "只修改涂抹区域的具体要求",
  "modality": "image",
  "mode": "delegate",
  "imageEdit": {
    "sourceAssetId": "源图素材 UUID",
    "maskAssetId": "蒙版素材 UUID",
    "sourceTakeId": "可选的源 Take UUID"
  },
  "budget": {"maxSteps": 1, "maxImages": 1, "maxOutputTokens": 64, "maxDurationSeconds": 900}
}
```

白色不透明笔迹表示可编辑区域，透明或黑色区域受保护。蒙版必须与源图同尺寸并包含有效笔迹。界面先通过素材上传的 `purpose=mask` 与 `sourceAssetId` 登记辅助蒙版；它不会创建作品对象或 Take。系统仅接受已授权的素材 ID，不接受裸 URL 或调用者自报哈希。单个输入不超过 48 MiB、16 百万像素。

接纳 Run 时固定源图、蒙版 SHA256、宽高及可选源 Take 修订。执行前重新验证当前成员、对象关联、文件哈希及修订。返回后再次鉴权；源 Take 在等待期间改版会记录 `sourceTakeRevisionChanged`，输出仍然仅作为候选。

## 网关配置与保护保证

模型与 key 沿用 `ORAFO_IMAGE_MODEL`、`ORAFO_IMAGE_API_KEY`。可独立配置 `ORAFO_IMAGE_EDIT_ENDPOINT`；只有 `ORAFO_IMAGE_ENDPOINT` 明确以 `/generations` 结尾时，才允许推导为同路径 `/edits`。HTTP 仅在显式 `ORAFO_ALLOW_HTTP_PROVIDER=true` 时允许，本地测试使用此选项。生产配置不包含模拟 key。

网关将源图归一化 PNG，并把界面蒙版转换为提供方需要的反向 alpha 蒙版，通过 multipart `image[]`、`mask` 发送。请求包括配置的 model、prompt、n=1、源尺寸及 PNG 输出格式。供应商不接受该尺寸时会明确失败，系统不自行裁剪或缩放。返回只接收可解码的 base64 图像，外部 URL 接管尚未实现。

OpenAI 文档说明蒙版是生成引导，结果不保证精确遵循区域。因此本地对结果进行确定性合成，并在 PNG 编码后重新解码验证，确保蒙版为零的每个像素 RGBA 值均与源图一致。返回尺寸不同会保留供应商原结果供处理，并拒绝合成。[图像生成指南](https://developers.openai.com/api/docs/guides/image-generation)、[图像编辑协议](https://developers.openai.com/api/reference/resources/images/methods/edit)

候选 Asset 和 Take 保存 `sourceAssetId`、`maskAssetId`、输入哈希、源 Take 修订、recipe 和 `strictPixelProtection` 报告。8 位与 16 位 PNG 的保护区经过单元测试；JPEG 按解码后的像素参与保护，输出 PNG。部分透明笔迹按覆盖率混合，全透明区域保持源像素。此保证针对文件像素，不能解释为模型理解了全部创作要求。

## 中断、撤权与费用未知

提供方结果先写入持久 spool，再完成鉴权和候选登记。恢复同一 operation 时重用已有结果。访问被撤销时暂停回收，保留结果；重新授权并显式恢复才继续登记。作品采用始终需要用户选择。

连接中断且无法确认提供方结果时，Attempt 进入 `unknown_outcome`，Run 等待外部对账，数量预留继续保留。普通 resume 会被拒绝，API 与 worker 都不会重新发送相同请求。当前没有提供方账单查询或未知结果人工对账界面，不应把新建 Run 当作免费重试。

## 验证方法

```powershell
# 在 rebuild/backend 执行
$env:ORAFO_TEST_DATABASE_URL='postgres://orafo:orafo_local_dev@127.0.0.1:55438/orafo?sslmode=disable'
go test ./internal/gateway ./internal/harness ./internal/workflows ./cmd/api ./cmd/worker -count=1
go build -o ../.local/image-edit-e2e-bin/api.exe ./cmd/api
go build -o ../.local/image-edit-e2e-bin/worker.exe ./cmd/worker

# 在仓库根目录执行；需要本地 PostgreSQL、Temporal、私有 S3 与 FFmpeg
node rebuild/scripts/e2e-image-edit.mjs

# 另外验证新建真实分支后的候选回收和运行隔离
$env:ORAFO_TEST_CREATIVE_BRANCH='true'
node rebuild/scripts/e2e-image-edit.mjs
```

脚本创建随机隔离 schema、Temporal namespace、S3 桶和资产目录，启动独立 API/worker 进程与 loopback HTTP mock。不会重启原生或完整 compose 的现有工作服务。结束后停止测试进程，保留隔离数据及 result.json 供复核。模拟图片是小尺寸确定性测试夹具，不作为产品样片。

验收覆盖 multipart 图片与反向蒙版、候选及 provenance、原选择保持、每个保护像素、删除测试缓存后的真实 S3 回读、生成中实际停用成员、OS 强制退出 worker 后 spool 恢复，以及未知结果禁止重复提交。单元测试另覆盖透明 16 位像素、尺寸不符拒绝、空蒙版、跨项目/对象输入、迟到暂停和源 Take 修订变化。

2026-09-15 的[完整验收记录](../evidence/image-edit-20260915/result.json)为 passed。正常、撤权回收、未知结果三个 Run 共发送 3 次 mock 请求，进程恢复未增加请求。8×6 非矩形蒙版中的 41 个保护像素逐 RGBA 相等，7 个编辑像素按测试图替换。

随后开启分支用例的[第二次完整验收](../evidence/image-edit-20260915/branch-result.json)同样通过，共 5 次 mock 请求。实际创建新分支后没有复制运行；错误物理目标在提交时拒绝。新支图像结果迟到回收、新支无目标文稿产生的新对象均留在原支，主支作品事实不变。重启后的未知任务实际接收并应用了补充材料信号，仍保持等待外部对账且没有新增提供方请求。
