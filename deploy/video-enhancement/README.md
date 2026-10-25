# 本地 AI 视频处理

R-1021-22。实现为已认证 API 中的本地媒体任务，使用原工程、分支、视频 Asset/Take 和素材导入命令；不是付费 Runtime Run。成功结果是新候选，原片、已采用版本与时间线不自动改变。共享服务是否已配置/部署，以对应交接和实际能力查询为准。

## 引擎配置

需要 Linux、FFmpeg/ffprobe、prlimit 以及可用的 Vulkan 设备或软件实现。程序和权重由服务运维放在应用代码仓库之外；请求不能指定程序、模型目录、本地文件或命令行。

```sh
export FFMPEG_PATH=/usr/bin/ffmpeg
export FFPROBE_PATH=/usr/bin/ffprobe
export ORAFO_VIDEO_ENHANCEMENT_PRLIMIT=/usr/bin/prlimit
export ORAFO_VIDEO_RIFE_BIN=/opt/orafo-video/rife/rife-ncnn-vulkan
export ORAFO_VIDEO_RIFE_MODELS=/opt/orafo-video/rife/rife-v4.6
export ORAFO_VIDEO_ESRGAN_BIN=/opt/orafo-video/esrgan/realesrgan-ncnn-vulkan
export ORAFO_VIDEO_ESRGAN_MODELS=/opt/orafo-video/esrgan/models
export ORAFO_VIDEO_ESRGAN_MODEL=realesr-animevideov3
```

RIFE 目录必须保留 `rife-v4` 或 `rife-v4.6` 原名，并包含 `flownet.param` 与 `flownet.bin`：上游命令会根据目录名选择 v4 网络。视频超分当前使用支持独立 2/4 倍权重的 `realesr-animevideov3`，需要 `realesr-animevideov3-x2.param/.bin` 和 `realesr-animevideov3-x4.param/.bin`。该模型对动画视频优化；接线不代表所有实拍素材的主观质量已验收。

官方程序、协议与权重来源：[RIFE ncnn](https://github.com/nihui/rife-ncnn-vulkan)、[Real-ESRGAN ncnn](https://github.com/xinntao/Real-ESRGAN-ncnn-vulkan)、[Real-ESRGAN 官方 20220424 发布包](https://github.com/xinntao/Real-ESRGAN/releases/tag/v0.2.5.0)。依其许可证分发，二进制、权重和本机测试产物不进源码提交。

能力查询先核对程序/准确权重文件和摘要，再执行有界 `-h` 启动检查与 32px 实际推理自检。自检结果按完整程序/模型摘要缓存：成功五分钟、失败五秒。缺少模型、动态库、驱动、可用 Vulkan 设备，或推理未成功，都返回 `available:false` 和中文原因。冷启动自检单引擎最多 45 秒；能力请求最多 100 秒。Windows 当前明确不可用，不能以普通 FFmpeg 缩放或重复帧替代 AI。

## 接口与原任务恢复

全部路由在原 `/api/v1` 登录、CSRF 和来源校验之内；写请求额外重读会话和当前成员权限。Access key 的原作用域规则不扩权。

| 操作 | 路径 | 正文 |
| --- | --- | --- |
| 能力 | `GET /creative-video/capabilities` | 无 |
| 准备 | `POST /projects/{projectID}/video-enhancements/prepare` | `operationId, branchId, sourceAssetId, kind`，补帧另给 `targetFps:30/60`；超分另给 `scale:2/4` |
| 明确执行 | `POST /projects/{projectID}/video-enhancements/{operationID}/execute` | `branchId, expectedDigest` |
| 回读 | `GET /projects/{projectID}/video-enhancements/{operationID}?branchId=...` | 无 |
| 停止 | `POST /projects/{projectID}/video-enhancements/{operationID}/cancel` | `branchId` |

`kind` 只有 `video-smoothing` 与 `video-upscaler`。准备时冻结原作者/工作室/工程/分支、来源实体与 Take 修订、Asset SHA/大小、实际媒体探针和引擎摘要；确认只接受同一 digest。任务状态为 `prepared/running/succeeded/failed/cancelled/unknown`。原件须在当前分支关联唯一 Take。

执行认领文件和回执写入当前素材根目录下 `operations/video-enhancement/{workspace}/{actor}/{operation}`。参数改变不能复用旧 ID。已经认领的任务不重新处理；丢响应或执行心跳中断保留原 ID，只查原任务。数据库已导入候选、但本地成功回执尚未写下时，GET 按原命令派生的 Asset/Take ID、完整 provenance、批准规格及实际原件 SHA 找回同一结果，不派 AI、不再次导入或采用。

## 当前处理范围

输入为 MP4/WebM/QuickTime，100 MiB、30 秒以内、恒定帧率、起点为零、方形像素、无旋转的逐行 8 位 SDR；一条画面和至多一条 AAC/MP3 音轨。输入画面不超过 1080p 像素数，目标不超过 4K 像素数、1800 帧和累计 20 亿输出像素。目标帧率必须高于原片。超过任一项就拒绝，不静默截断或降规格。

本地进程使用 Linux 进程组取消、prlimit（600 CPU 秒、8 GiB 地址空间、单文件 100 MiB、128 个进程）、总墙钟十分钟；任务工作空间监控上限 2 GiB，单进程同时处理一个任务。处理期间持续核当前权限、项目暂停/归档状态与固定来源。停止和结果登记使用同一发布互斥门。

AI 帧必须连续、完整且实际尺寸符合批准目标。封装明确保留方形像素；输出再探测尺寸/帧率/帧数/时长、完整解码画面，并按复制的编码音频字节 SHA 核对原音轨。输出通过原素材服务导入，继续核原权限、配额和素材身份；不新增用户采用或时间线修改动作。

## 独立验证

常规专项：`go test ./internal/media ./internal/httpapi -run '^TestVideoEnhancement' -count=1`；HTTP/数据库用例需 `ORAFO_TEST_DATABASE_URL`，按原测试 helper 建立并清理独立 schema。只有显式设置 `ORAFO_VIDEO_ENHANCEMENT_LIVE=1` 且提供上述真实引擎/权重时，才运行真实推理和真实 HTTP/PG/素材登记用例；未设置时明确 skip，不计作真实 AI 已通过。

真实短片验收检查 400ms 测试源的 RIFE 60fps、Real-ESRGAN 2/4 倍、音轨不变、未采用候选、同 ID 重放和“已导入但回执丢失”的恢复；不代替 30 秒/4K 资源上限、真实 GPU、各类长片质量和用户视觉认可。
