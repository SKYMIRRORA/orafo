# 本地 UGC 口型同步

R-1021-22。此适配器使用官方 MuseTalk 1.5 UNet、SD VAE 和 Whisper tiny，在 Linux CPU 上逐帧进行音频条件推理。OpenCV 正面人脸定位和下半脸羽化由本项目实现；没有使用上游 DWPose/BiSeNet 预处理，因此不能把上游 CUDA 速度或质量指标套用到此适配器。

## 安装与配置

从本目录构建推理环境：

```sh
docker build -t orafo-ugc-lipsync:local deploy/ugc-lipsync
```

权重目录须为普通本地目录，文件如下。下载时固定下列官方仓库 revision，并保留许可证；大文件或中断下载留在本机数据目录，不提交 Git。

| 本地文件 | 官方仓库与 revision | 远程文件 |
| --- | --- | --- |
| `musetalk.json`、`unet.pth` | `TMElyralab/MuseTalk` / `2bcb936e2fddb4d86db4c62fd45b387d0c061571` | `musetalkV15/musetalk.json`、`musetalkV15/unet.pth` |
| `vae/config.json`、`vae/diffusion_pytorch_model.bin` | `stabilityai/sd-vae-ft-mse` / `31f26fdeee1355a5c34592e401dd41e45d25a493` | 同名根文件 |
| `whisper/config.json`、`whisper/pytorch_model.bin`、`whisper/preprocessor_config.json` | `openai/whisper-tiny` / `169d4a4341b33bc18d8881c4b69c2e104e1cc0af` | 同名根文件 |

三个权重大文件 SHA-256：

```text
unet.pth: 7ebf6c98c181e20838e4c0054e96e944ac60d5d692cc01db42839fe11b787007
vae/diffusion_pytorch_model.bin: 1b4889b6b1d4ce7ae320a02dedaeff1780ad77d415ea0d744b476155c6377ddc
whisper/pytorch_model.bin: 9607f98a2b22d9e229ae43c52ecea79dcede9e0c5cfae67e8da6eda86d8aac1d
```

在运行 API 的同一 Linux 环境中安装本 Dockerfile 的 Python、依赖、FFmpeg 和脚本，并配置绝对路径。API 不调用 Docker 或宿主命令来寻找另一台执行环境。

```sh
export FFMPEG_PATH=/usr/bin/ffmpeg
export FFPROBE_PATH=/usr/bin/ffprobe
export ORAFO_UGC_LIPSYNC_PRLIMIT=/usr/bin/prlimit
export ORAFO_UGC_LIPSYNC_PYTHON=/usr/local/bin/python
export ORAFO_UGC_LIPSYNC_SCRIPT=/opt/orafo/musetalk_cpu.py
export ORAFO_UGC_LIPSYNC_MODELS=/models
```

Dockerfile 同时生成 `musetalk_cpu.py.runtime.json`。手动安装到既有 Linux API 环境时，须一并放置 `runtime_manifest.py`，再由同一个 Python 执行 `runtime_manifest.py --write /opt/orafo/musetalk_cpu.py.runtime.json`。它固定该环境的 Python 版本和包安装记录；每次启动模型都会核对，依赖更新后须重建环境和新批准，不能静默续旧任务。

独立自检：

```sh
docker run --rm --network none --memory 12g --cpus 2 --pids-limit 128 \
  -v /absolute/model-directory:/models:ro \
  orafo-ugc-lipsync:local --models /models --check
```

能力端点只有在七份模型文件符合冻结官方 SHA、完整引擎/依赖安装记录摘要固定且 Whisper、VAE、UNet 的真实 256×256 推理自检通过时才返回可用。自检缓存按完整摘要有效五分钟，失败五秒；冷自检有 90 秒上限，并与正式执行共享单个推理名额。修改脚本或任一权重会改变批准摘要，旧准备任务不能静默改用新引擎。

## 当前范围

- 输入来自当前工程同一分支的真实视频和独立音频，分别固定对象、Take、修订、资产 SHA 和大小；不接受外部 URL、脚本或自填本地路径。
- 两份原件各至多 100MiB，时长 0.1–10 秒且相差至多 100ms；画面至多 921600 像素、1–30 整数 fps、2–300 帧、方形像素和受支持的 8bit SDR。声音只含一条单/双声道音轨、8–192kHz。材料须为全程同一人正脸；实现逐帧检查单脸与原区域重叠，失去检测、多脸或离开原区域会失败，没有身份识别器来判断同一区域内换人的情况。
- 输出保留画面尺寸、帧率、帧数与时长；选择的声音明确编码为 AAC 后再封装，并核对最终音轨摘要。普通编码、封装、音轨替换不视为神经口型推理。逐帧推理报告和完整输出解码都必须通过。
- 单个 API 进程最多一个推理；每个进程由 `prlimit` 限制 CPU 600 秒、虚拟地址空间 16GiB、单文件 100MiB、进程数 128，整个操作墙钟十分钟、工作目录 2GiB。部署进程须以非 root 身份运行，并配置容器内存、CPU、pids 限额；root 身份会使 Linux 的 NPROC 限制不生效。上述输入上限不是处理时长或质量承诺；CPU 超时会返回失败并保留原片。
- 执行前、过程中每秒与结果登记前重查双来源、回收站和当前编辑权限；最终 `asset.import` 同一事务再次锁定来源、修订和会员身份。仅过程内部提供的来源证明可登记口型结果。
- 明确开始后原 operation 只领取一次。可查询、停止，未知或进程崩溃只查原身份；导入已完成而本地回执丢失时，按原确定性 Asset/Take、双来源、事实和真实文件 SHA 恢复，不重跑模型。结果是未采用候选。
- 该脚本只读本地冻结权重，显式离线加载，不下载模型、不执行上传脚本。需要操作系统网络隔离的独立推理验收使用上方 `--network none`；此适配器本身不是通用任意代码沙箱。

## 验证

安全专项与原普通素材导入回归：

```sh
go test -p 1 ./internal/media ./internal/httpapi \
  -run 'TestUgcLipsync|TestHTTPAuthenticationUploadAndEditableDelivery|TestVideoEnhancementHTTPAuthenticationAndCSRF' -count=1 -v
```

真实神经推理与 PG/HTTP 专项单独显式开启，测试素材必须是符合范围的人脸视频及同长真实 WAV；未开启时明确 skip，不计为推理通过。

```sh
ORAFO_UGC_LIPSYNC_LIVE=1 \
ORAFO_UGC_LIPSYNC_TEST_VIDEO=/validation/test-face.mp4 \
ORAFO_UGC_LIPSYNC_TEST_AUDIO=/validation/test-speech.wav \
ORAFO_TEST_DATABASE_URL=postgres://isolated-test-database \
go test -p 1 ./internal/httpapi -run TestUgcLipsyncHTTPRealNeuralEngine -count=1 -v
```

技术接线、神经实际输出、口型质量、长片与真实用户视觉验收分别记录。商业质量、整个 10 秒上限及所有帧率并未因小样通过自动验收；共享主台部署另行记录。

2026-10-24 本机实际验证：`orafo-ugc-validation:20261024` 使用既有 FFmpeg/Go 验证镜像、官方 Python 3.11 镜像及逐份核对官方 SHA 的 25 个 wheel，离线安装完成。七份官方模型 SHA 全部核对；`--network none`、UID 65532、12GiB/2 CPU/128 pids 下真实 Whisper、VAE、UNet 自检通过。NASA 公开宇航员静态照片转成的 0.4 秒、512×512、25fps 视频分别输入官方真实口播片段和等长静音，同一适配器、种子各完成 10 帧；嘴部逐帧平均绝对差为 2.94–3.66/255，脸外为 0.0014–0.0036/255。它证明声音条件实际影响神经输出；该小样的下半脸明显平滑，不能代表动态 UGC、商业口型或长期人物一致性质量已通过。

证据保存在本机忽略目录 `.local/ugc-lipsync-20261022/`：`neural-selftest.log`、`human-speech-neural.log`、`human-silence-neural.log`、`human-analysis/mouth-comparison.png`、`human-analysis/audio-conditioning-analysis.json`、`wheels-official-sha256.json` 和 `docker-validation-final.log`。实际成功构建使用该目录中的受控 `Dockerfile-validation` 和 `ugc_wheels` 构建上下文。本目录标准 Dockerfile 曾被 Debian 包下载 500/502 阻断，替代环境也遇到 PyTorch/PyPI 大包下载停滞；最终从同一官方文件地址续传、核 SHA 后离线安装，未换模型或包版本。标准 Dockerfile 已加 APT 重试但完整构建尚未复验成功，不能用上述替代镜像构建冒充标准构建或共享部署。

同日完整本地专项实际通过 14 个顶层测试及 23 个嵌套子例、无 skip（`final-live-go.log`）：真实 PG/HTTP prepare→神经执行→原 ID 回放→导入已完成但本地回执丢失后的 GET 恢复，始终两原件与一个未采用输出；实际模型进程启动后的取消、音频回收、会员撤权都停止处理且不新增候选；普通素材导入回归、双来源修订/回收门禁及发布事务暂停复查通过。真实素材注册把 M4A 与 ADTS AAC 均标为旧 `audio/mpeg`，两者仍能按真实封闭容器探测准备。首轮 16kHz AAC 的 112ms 编码延长被时长门禁正确拒绝，失败日志保留；有效 48kHz AAC 实探 0.426645 秒，与 0.4 秒画面匹配后通过，未放宽 100ms 限制。

最终 PG/HTTP 产物 `human-http-final-output.mp4` 是 512×512、25fps、10 帧、0.4 秒 H.264 与 48kHz 双声道 AAC，59208 字节，SHA-256 为 `e07f063ec4dfeb97f18c5d00a6f66770dc8b8e938ec6496474f24c2b6f23539c`；与首轮同种子 HTTP 产物逐字节相同。PG/HTTP 测试使用 root 测试容器与 cgroup 限额，非 root 的实际 API 部署验证单独记录；前述独立神经样例已以 UID 65532 完成。准确命令见本机 `validated-commands.ps1`。

镜像身份更正：上述 tag 曾被同任务两次构建先后写入，并非 OCI platform/config 的两种表示。完整离线 wheel 构建于 08:27:20 完成，OCI index 为 `sha256:e680ba71a08998ea572cc850c2bb28830883ad5215aa231e3e75a20bdab72cb6`；独立神经自检及 speech/silence 对照都用此镜像，speech 于 08:27:54–08:29:03、silence 于 08:29:07–08:30:18 完成（本机 -07:00）。先前的另一构建未被正确确认停止，它最终在线下载完其余依赖，于 08:30:56 写入同一 tag、08:30:58 完成，index 为 `sha256:b1dfaa01bc85dc151f0b95fa51c9508b90a26b7627adcedcd53ce1325a98c672`。

最终 14 顶层/23 嵌套专项在 08:37 后由 tag 新启动，其归属 `b1df…` 是根据覆盖时间线作出的推定；当时临时容器的 ID 与 `.Image` 未保存，现已删除，不能当作直接镜像证据。随后 Root 非 root、5361 同源代理的实际执行则有当前容器 `.Image=b1df…` 的直接证据。旧冻结记录将 `e680…` 沿用为最终运行镜像有误，保留该记录并由 `source-freeze-corrected-20261024.json` 更正，不补造已丢失的容器身份。

两镜像的 runtime sidecar 已按不可变 BuildKit 层与当前实际 API 文件逐字节比较，SHA-256 均为 `1cd663daf67e59dffd9b8d97693d33660ad12f1e595af8b6fc913457e22a10ff`：Python 3.11.17、37 个包的版本及完整安装记录摘要完全一致。两个适配脚本字节及七份冻结模型 SHA 也一致；原 speech/silence 在覆盖前、同镜像与同种子完成，因果对照仍成立。这不声称两镜像整体字节相同。详细时间、构建 index/platform/config 与比较证据见本机 `image-identity-correction-20261024.json`。原 `kwgf…` 构建历史仍标 running/0 步，未能确认停止，保留原记录；后续复现或启动使用已核实的不可变 `b1df…` image ID，避免继续依赖可变化的 tag。

## 来源与许可

[MuseTalk 官方实现及限制](https://github.com/TMElyralab/MuseTalk)、[官方 MuseTalk 1.5 权重](https://huggingface.co/TMElyralab/MuseTalk)、[SD VAE 模型卡](https://huggingface.co/stabilityai/sd-vae-ft-mse)、[Whisper tiny 模型卡](https://huggingface.co/openai/whisper-tiny)。MuseTalk 与该 VAE 标为 MIT；此处 Hugging Face Whisper tiny 包标为 Apache-2.0，不能仅套用原 Whisper 项目的 MIT 名称。依赖各保留其发行包许可证。`MuseTalk-LICENSE` 保留上游声明；本项目 CPU、资源限制、OpenCV 人脸区域和输出协议是独立适配修改。
