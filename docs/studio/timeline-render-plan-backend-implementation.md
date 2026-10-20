# RenderPlan v2 后端实现与验收边界

2026-09-22。当前为待 Root 审核的冻结源码，没有部署或启动 worker；没有模型、转录或现有项目写入。

## 权威路径

1. 授权 GET 读取指定方案快照；实际 Resolve 校验 AssetID / SHA / size，受限 ffprobe 产生固定流索引、时基和长度。编译明确 usage、visual、全部声音贡献、固定字体与算法版本，再从当前数据库复核项目/方案/时间线修订。不同采用 Take 不会替换 Clip 固定 Take。
2. Play 明确 POST 按 actor/workspace/project/branch/requestId 创建临时 interest；同 ID 异计划冲突，原请求 GET 只读。代理按同一计划调用共享声音 graph 与 AAC 编码，不创建素材、Take、业务 Run 或项目修订。
3. 新正式导出（包括无 expectedDigest 的旧客户端新请求）全部保存 v2 plan 至既有 options JSONB。接纳事务锁项目/当前成员/方案并重读完整快照摘要，拒绝竞态旧计划。原 ID 查询不重新绑定快照。
4. 每次重叠活动拥有独立随机 attempt 目录，产物不会互相覆盖。running 的 report 临时保存执行身份，真实 Asset 导入与最终 succeeded/report 在同一事务中由该身份守卫；稳定命令重放也检查当前身份。旧尝试、终态、错误 scope/SHA/size 整笔回滚，不使用进程 mutex 或长时间渲染事务。
5. 新任务路由到 orafo-media-plan-v2 / orafo.media.export.plan.v2。原任务继续 legacy；legacy activity 明确拒绝 v2，避免未知 JSON 字段被忽略。v2 activity 消费已冻结计划，不再从当前采用版本猜来源。验证过的输出 spool 绑定 plan/profile/SHA/size，稳定 media-export operation 重试不多建素材或自动采用。

## 声音、时间和显示能力

- video/image 轨才产生 Visual；audio/dialogue/music/sfx 轨中的视频只贡献真实音轨，未使用的视频长度不限制音频范围。此 v2 行为修正旧导出的音频轨误显画面，已存 legacy job 保持原逻辑。
- 25 fps，节目结束按 ceil 补至 40 ms 整帧；所有声音以 48 kHz 样本域混合，包含被画面遮盖的源。静音贡献仍列出；锁轨不等于静音。增益支持 0–4，不截成 1。
- 明确 mono/stereo 矩阵、trim、atempo 分段、sum/normalize=false、limiter latency=true、AAC-LC192k/48k/stereo。精确 1/1 stage 执行 anull，修复真实 atempo=1 的 WSOLA 脉冲移位。
- 原无 style 字幕转为固定 DefaultCaptionStyle，并记录真实字体 SHA。超出 ceil 后节目长度的字幕明确拒绝，返回 captionId/startTick/endTick/outputDurationTick/timebase；不裁原字幕，也不暗延长作品。旧任务不受影响。
- 当前明确拒绝曲线、转场、淡入淡出、非零流起点、方向矩阵、APNG/GIF/SVG、多于双声道等未支持源；每源超过 64 条媒体流或画面维度超过 16384 时明确失败。字幕排版仍可独立读取和修正。
- 视觉能力保持 supported-subset / fullPreviewExportParity=false。本次声音数据不能证明浏览器画面、设备输出延迟或未测素材格式的一致性。

## 缓存与准入

- 计划 GET 20 秒、150 个源、4 GiB 原件、2 个并发 probe、每 probe 5 秒；计划内存最多128份/128MiB，单计划2MiB。所有错误不返回部分计划。
- 代理最长1小时/150片段，计算90秒，未完成ticket120秒，完成/终态15分钟；单输出128MiB；全局2/workspace1计算，活跃interest128/32/16，总留存身份另限1024。
- 同计划多个调用者共享计算。DELETE 只取消自己的 interest，最后一个取消才停止未完成计算；确定 cancelled 的原 ID 不会复活。
- 静态自有缓存根、随机文件名，拒绝链接越界。2GiB磁盘限制包括遗留字节、在途128MiB输出和8MiB工作文件预留，回收无interest缓存及到期自有工作目录。生产原件目录不参与删除。
- 每次 status/file 均复核当前权限与计划修订；Range/条件请求也先检查。文件完整 SHA 与 size 核验后打开句柄，再做最后当前身份、状态与到期检查，之后才交给 ServeContent。到期发生在真实 DB 等待期间也不能发布 ready。
- ticket仅进程内。重启后 GET404，无自动重新准备；用户再次明确 Play 才能创建新身份。

## 证据

最终定点组合：evidence/render-plan-final-2026-09-22T08-20-29-033Z，47条PASS（含子例）、0FAIL、0SKIP；28文件前后SHA相等。包含真实隔离 PostgreSQL、公开 HTTP/lease、实际 FFmpeg、Temporal TestActivityEnvironment 中的真实数据/渲染 activity。未启动通用worker或真实Temporal服务任务。

覆盖：原请求重放、两个actor共享与独立取消、viewer撤权后Range拒绝、重启404、修订改变后的Range/ETag409、DB锁等待跨expiry、计划语义篡改、第二方案固定计划输出与spool恢复、PNG及固定字体字幕、未支持曲线/字幕越界拒绝、OpenAPI确定生成。

新增音频轨视频实测：evidence/plan-audio-track-real-20260922-v1。合成视频 1 秒、声音 2 秒，四种音频轨均零 Visual、一项声音贡献；0.25/1.25 秒实际黑底像素无视频泄漏，两个区间 440Hz 幅度 0.12430/0.12451。代理与成片 PCM/AAC 包相同，原件 SHA 保持。

声学独立证据：evidence/plan-audio-parity-real-20260922。13例代理/成片PCM和AAC包字节相等；幅度最大误差0.05555dB；原位脉冲受测误差0样本。真实AAC延迟1024样本，padding分别记录。变速脉冲绝对相位、设备延迟不由这些结果外推。

v3 的 Root 405 文件候选全套为610 PASS/0 FAIL/6外部路径SKIP，源码前后全等、API仅编译；peer review发现并发spool边界后本v4追加修复，不能把v3全套当作v4全套。v4 的 Root 408 文件候选已完成完整后端 614 PASS/0 FAIL/6 既有外部路径 SKIP，source-manifest SHA e28b2bf10c6e9bf5e153d51c5f3d4feab6456306009168479ae812e56294df89；408 文件测试前后和 API 编译后全等。证据见 evidence/render-plan-candidate-v4-20260922。当前正式 API 的真实浏览器播放/取消/升级验收、生产保留校验仍由后续集成执行，不以 Go 套件代替。

## 冻结与失败保留

有效冻结：evidence/render-plan-backend-v4-20260922/frozen-files.json，共21产品/生成契约+7测试文件。base为已发布388候选 .local/backend-build-2026-09-22T05-25-33-692Z。只允许这些显式文件覆盖，不复制活跃整树、不更新 current 指针。

历史失败均保留：初次测试缺DB配置为SKIP；HTTP夹具缺lease、分支复制缺CAS/精确scope均由正常领域保护拒绝；旧音频v1发现atempo恒等缺陷后实际修复；冻结v1新增字幕断言错误使用any型Details导致测试编译失败，v2只修该测试断言，不改产品。一次测试驱动从错误cwd启动找不到配置，未执行测试或业务。
