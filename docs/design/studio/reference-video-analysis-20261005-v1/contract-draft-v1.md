# 参考视频本地证据基础 v1

## 首片边界

从固定 BE1103（source manifest `de621ad317c30732150ce4541376dfe2a07fae2c1707978584700352a9664a21`）独立派生。只新增 strict domain DTO、固定原件只读桥、本地媒体分析/重新取帧与测试。不注册方法、HTTP、迁移、Production 或调度器，不写 Shot/Asset，不调用 provider/ASR。下一片准入与持久回执必须重新验证权限，不能把本函数结果当执行授权。

依据主命令 §13.4/T04、画布深设计 §6.1，以及 readiness audit。算法边界只是待人工核对候选，既不证明相机参数，也不代表模型看过画面或人已确认。

## 固定源与范围

SourcePin 必须明确 actor/workspace/project/branch、entity ID/revision、Take ID/revision、Asset ID/SHA256/size/MIME。asset byte 限额不超过既有普通上传 100 MiB。调用 assets 桥时从真实当前 SnapshotBranch/Take/Asset 与 Resolve 取得字节，前后检查权限、同一绑定与版本；不存在任意路径/URL输入。纯媒体函数也复验完整输入 hash/size，但它自身不宣称提供数据库授权。

探测输出真实流索引、原生 width/height、timeBase 有理数、originPTS、逐帧原始 PTS、原始/推导 display duration，以及音轨数。Range 使用原视频流 **绝对 PTS tick** `[startPTS,endPTS)`；必须落在实际首帧至末帧结束之间，timeBase 必须与探测一致。JSON 整数限于安全整数。不会用平均帧率换算。CFR、VFR、非零/负起始 PTS通过实际帧 PTS交叉核验可支持；重复/倒序/无明确末帧时长拒绝。第一版任何非零旋转/Display Matrix、非方形像素、交错视频明确拒绝，不静默旋转。纯无音轨视频有效；存在音轨只记录数量，不分析声音。

## 可复验证据与候选

三个固定本地阶段均读取同一 immutable bytes，禁网络/任意输入协议：

1. ffprobe 完整逐帧 PTS/duration/流信息；必须只有一条视频，允许零至两条声音流，不接受字幕/附件/外部引用。
2. ffmpeg 全量 RGB24 `framehash SHA256`，copyts + demux timebase + passthrough。逐帧 PTS/字节数与 ffprobe对齐。
3. 相同固定解码参数输出 RGB24流，Go逐帧 SHA256 与第二步一致。候选分数为固定网格相邻 RGB绝对差均值（整数百万分率，明确算法版本与阈值）；不是语义置信度。输出每帧 PTS/hash/score、候选切点与其真实原生尺寸 PNG；PNG SHA/size 与 RGB hash都固定。

首范围帧与阈值超过的帧成为候选开始；最小间隔和最大候选数显式计划。超出预算直接 typed budget error，无静默丢帧/裁剪成功。完整原片均解码以发现损坏与验证跨阶段对应，选定范围不降低完整输入预算。

代表帧采用段起点处正在显示的帧（最大 PTS <= 起点），同时保存 requestedBoundaryPTS 与 actualFramePTS；不伪造“精确落在两帧之间”的图像。PNG只在成功结果中返回，所有失败返回无可用结果。

## 人工边界重新取帧

请求绑定原 analysis digest，严格递增 boundaries 必须包含原范围首尾，数量受预算；明确 `confirmed: true` 及作者理由，仅表示用户提交了这些边界，不能据此写人已查看/内容已确认。重新读取相同源、相同工具 profile、重跑真实解码并核对完整帧manifest，与原analysis一致后返回新 immutable selection（parent digest、原requested ticks、真实frame ticks/hash、PNG）。不覆盖旧候选；边界变更不自动产生 Shot。不接受调用者提交 PNG/hash替代真实取帧。

## 资源/进程边界

初版生产执行仅 Linux、必须 `prlimit`。ffmpeg/ffprobe可配置为服务端工具路径，记录 executable SHA256 + version output SHA256；profile变更拒绝复用旧analysis。进程继承最小 PATH/HOME/TMP/LANG，不继承 provider凭据。固定协议 file/pipe，格式 mov/matroska/webm，禁自动旋转/音频处理；decoder/filter/encoder threads=1。Linux进程组取消，prlimit限制 CPU/address-space/filesize；墙钟 deadline与累计实际子进程 CPU用量均计入总预算，CPU hard limit不超过剩余额度。父取消/超时 kill 全进程组并清临时目录。

硬上限：input100MiB、width/height各1920、每帧2073600像素、原片120s、7200帧、总解码像素30e9、候选/人工段32、PNG及JSON总64MiB、probe/framehash输出8MiB、CPU120s、wall180s、子进程address-space1GiB。调用者需显式提供更小或相等 budget；单分配另限128MiB。预算计算须含三次真实解码与人工重提取，不声称只扫描一次。像素预算按每次decoded frames*width*height累计，至少三遍。生产缺 prlimit 或不支持平台明确 unavailable，不在 Windows上假装CPU硬限制成立。

## 验证

生成真实无声CFR、VFR、非零PTS、旋转/异常输入；独立FFmpeg逐帧核对RGB SHA及PTS。人工切点位于帧上/两帧之间，验证requested与actual映射及PNG解码像素。验证来源篡改、analysis/profile篡改、重复/越界边界、未知/重复/null JSON、输出/帧数/像素/CPU/墙钟预算与进程取消、临时文件清理、协议拒绝。记录实际版本与执行平台；保留任何失败日志。只跑新增相关测试，不复跑旧完整suite。

## Root审阅补充

1080p/30fps/120s三遍为22,394,880,000像素，上限改30e9。CPU/墙钟仍严格，120秒是媒体范围上限，不是任何编码都保证完成。
