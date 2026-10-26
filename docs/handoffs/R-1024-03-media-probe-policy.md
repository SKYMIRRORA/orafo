# R-1024-03 上传与社区媒体的固定文件探测策略

2026-10-26，America/Los_Angeles。承接用户要求认真检查文档并完成未完/缺陷，以及 [10-20 安全审计](../testing/2026-10-20-security-and-gaps-audit.md)和 buglog `ffprobe-upload-no-whitelist-20261020`。Root 分工为最窄三命令修复；本代理仅修改两份生产源、两个专项文件和本交接，不提交或推送、不改集中账、配置、主库或服务。

## 系统位置与实际改变

上传仍走原 `assets.Service.registerBounded → probe`、原素材/Take/命令/来源和配额；社区仍走原 `communityUpload` 的固定临时 MP4 → stream-copy 去元数据 → 探测 → 原媒体保存。这里没有新建媒体、任务、采用或收费体系，不做隐式转码或失败后换参数重跑。

- 在 `backend/internal/assets/service.go` 提供同一固定文件输入构造，上传 ffprobe、社区 ffmpeg 和社区输出 ffprobe 均消费它。先规范成绝对路径并要求已经存在的普通文件；直接 URL、管道、目录、不存在路径和末端符号链接不当本地文件。
- 三处的协议范围固定为 `file`。实际输入都由服务端写入固定临时文件，不需要允许 `pipe`、HTTP、HTTPS、TCP、TLS、concat、crypto、data 等协议。FFprobe 的 stdout 是操作系统管道，不需要放开 FFmpeg 的 `pipe` 输入协议。
- 普通探测封闭 demuxer 范围为 `mov,matroska,webm,wav,mp3,aac,flac,ogg,aiff,au,w64,ape,wv,png_pipe,jpeg_pipe,webp_pipe,gif,apng`。不包含 HLS/DASH/concat 或可展开文件名序列的 `image2`。社区输入/输出只允许并强制 `mov`，保持原来只收 MP4 展示文件的范围。
- 两类命令都显式禁用 MOV `enable_drefs/use_absolute_path`，单次分配上限为 128 MiB、输入线程为1。FFprobe stdout 上限1MiB、stderr上限32KiB，超限失败且不解析部分结果；诊断不返回浏览器。**这不是总RSS限制、操作系统沙箱或任意恶意媒体格式的安全证明。**
- 上传原20秒deadline、社区原60秒deadline保持。社区仍 `-c copy`、保原流选择及去metadata/chapters；错误文案去掉无条件“稍后重试”，说明须核完整本地 MP4、运行依赖和外部资源限制。原HTTP错误分类没有借此重设计。
- 复用本仓参考视频和UGC音频的封闭格式、文件协议、MOV外部轨道禁用方案；没有从 assets 导入 media 造成循环依赖。共享边界放在原 assets 层，社区只调用受限的同一构造/探测。

## 格式支持不能混报

本次证明的是受限 FFprobe 仍能读取十二种真实合成固定文件：PNG、JPEG、WebP、AVIF、MP4、WebM、WAV、MP3、M4A、ADTS AAC、FLAC、OGG。普通上传原图片分支仍用 Go 的 PNG/JPEG/GIF decoder；没有借本轮新增 WebP decoder、修正 AVIF 的旧 MIME 分类或扩展社区格式。因此不能把低层 probe 的十二格式通过写成普通上传/社区已新增全部格式支持。

没有静默修复、截断或转码不在允许范围的材料；播放清单和远端资源不是完整本地素材。文件含普通URL说明文字不等于实际外部引用，本策略不做字符串关键词过滤，也不声称遍历了每种容器的所有结构。MOV外部轨道保持禁用；完整容器语义和未知扩展的闭合资格不是本轮验收范围。

## 一手依据与本机运行环境

联网核对了与本机版本一致的 FFmpeg 官方 n9.0.2 固定资料：

- [协议选项](https://github.com/FFmpeg/FFmpeg/blob/n9.0.2/doc/protocols.texi)：`protocol_whitelist`约束允许使用的协议；默认支持协议不能当作业务准入。
- [格式选项实现](https://github.com/FFmpeg/FFmpeg/blob/n9.0.2/libavformat/options_table.h)：`format_whitelist`控制允许的 demuxer，与协议名单是两个不同限制。
- [MOV demuxer文档](https://github.com/FFmpeg/FFmpeg/blob/n9.0.2/doc/demuxers.texi)及[MOV实现](https://github.com/FFmpeg/FFmpeg/blob/n9.0.2/libavformat/mov.c)：外部轨道和绝对路径默认关闭，并明确指出开启的安全风险；本轮显式冻结关闭值。

ffmpeg.org 文档直开曾超时，随后读取上述官方仓库固定版本原文；没有用第三方文章代替一手技术依据。另实际运行本机 `ffprobe -version` 与 `ffmpeg -h demuxer=mov`核可用选项，不只按在线文档猜测。

本机已有工具为 `C:/Users/qianye/.workbuddy/binaries/go/go/bin/go.exe`（Go1.26.4）、`C:/Users/qianye/.workbuddy/binaries/ffmpeg/ffmpeg-9.0.2-essentials_build/bin/ffmpeg.exe`及同目录ffprobe。未安装新依赖、未修改个人config或共享PATH；仅专项子进程环境使用这些明确工具。测试材料全是本轮临时合成，未读取用户原片或书稿。

## 实际验证

最终同源命令，在 `backend` 执行：

```powershell
# 仅当前测试进程设置已有工具路径；不加载数据库/模型配置。
go test -work -p 1 -parallel 1 ./internal/assets ./internal/httpapi -run '^(TestLocalMedia|TestCommunityMediaPolicy)' -count=1 -timeout 3m -json
```

最终6顶层、15子例，共21个去重PASS事件，0fail/skip，命令实际exit0；不是整仓Go、真实PG或真实主台验收。

| 范围 | 实际断言 |
| --- | --- |
| 本地文件准入与输出预算 | URL/管道/目录/空路径/缺失路径均不进入命令；probe输出恰到预算可写，超限不增缓冲 |
| 十二真实固定格式 | 每种原文件由真实FFprobe返回流与相应容器，原上传probe仍移除私有filename字段；不只检查参数数组 |
| 清单/外部资源 | 本机合成HLS、ffconcat、DASH指向独占loopback诱饵；受限probe全部拒绝且诱饵请求数为0；测试子进程禁用代理环境，不能以代理吞请求冒零请求 |
| 社区真实MP4 | 合成32×24视频+AAC，经实际stream-copy和受限输出probe，两条流及codec保持，源title不进入公共副本 |
| 社区拒绝 | HLS/ffconcat伪装`.mp4`及直接URL输入均拒绝；社区输入命令与输出probe均受限，独占loopback诱饵请求数为0 |

初轮相同6顶层/15子例已通过，随后只调整社区失败提示避免无条件诱导重试，再冻结最终源码并完整重跑上表；两次不相加为42项。没有观察到实际用户攻击或重复收费，旧“尚无端到端攻击证据”继续成立。

原日志/summary只留本树忽略的 `.local/media-probe-policy/`。最终 `summary.json`列原命令、21个包/测试身份及四份源raw SHA；`exit.txt=0`。PowerShell重定向原JSONL为UTF-16LE，解析时按BOM读取；原文件没有改编码覆盖，summary本身为UTF-8。最终JSONL raw SHA-256为 `ba443585f185aaf974374730237dcd149badefc9bba54a922a231186a3aa3d56`。

最终生产源raw SHA-256：

| 文件 | SHA-256 |
| --- | --- |
| `backend/internal/assets/service.go` | `05664f441beca81471faecce73fa086618b225c51e552b687e28b291dae52d4f` |
| `backend/internal/httpapi/community_http.go` | `5edb76e6abafaba65be84978b84162f9e420831e997a13a8c75d5134dcc70119` |

两生产源diff检查通过。最终Git、集中账、生成合同/目录与合包回归由Root串行完成；本分工没有commit/push、主库写、API/worker启停、真实供应商、物理清理或采用。共享部署、旧作品完整格式矩阵、WebP/AVIF产品支持和真正OS隔离仍分别留原关口。
