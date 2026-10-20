# G04 受控画板渲染下一片

## 已实际核查的依赖

只读清单见 `local-dependencies-v1.json`。现有 BE769 产品镜像 `sha256:54482c9212bea8ff5d7aab627702fd8e15fb7095825d2aa92bce3825305b9d6a` 为 Debian 13.6，FFmpeg `7:7.1.5-0+deb13u1`、glibc `2.41-12+deb13u3`，没有 Node/Chromium。没有发现可直接复用的 Linux 画板浏览器镜像；旧 canvas-shared-svg-poc 是 nginx 前端，不能当作服务端 renderer。

可复用已安装的 Node 24.16.0 Linux 镜像 `sha256:2c87ef9bd3c6a3bd4b472b4bec2ce9d16354b0c574f736c476489d09f560a203` 的固定可执行文件，以及本机已安装的 playwright-core 1.63.0。其实际 browsers.json 声明 Linux/Windows 配套 Chromium/Headless Shell **153.0.8010.12 / revision 1243**。本机只有之前视觉测试所用 Windows revision1234 等版本，不能据此宣称 Linux runtime 可用。

后续独立构建需取得该固定 Linux Headless Shell 与 Chromium 所需 Debian13 依赖，记录下载文件 SHA、浏览器实际 `--version`、所有包版本、最终 image digest；未取得之前 dependency pin 保持缺失，renderer capability 不就绪，不回退系统 Chrome。沿现有 Debian13 产品基础做窄增量，避免为了浏览器替换已验收的 FFmpeg/系统基础。Playwright 官方要求浏览器与工具版本对应；容器示例说明可自行组合 Node、浏览器和系统依赖。[官方 Docker 说明](https://playwright.dev/docs/docker)，[浏览器安装说明](https://playwright.dev/docs/browsers)。

字体直接复用已有许可随包分发的真实字体：

| 字体ID | 实际 SHA256 |
|---|---|
| noto-sans-sc-v1 | b07cb6254950e5aebb5d2c313126f6387fcd5c3a919c460b05e26b62d777c87a |
| noto-serif-sc-v1 | 0a26fa535ed693f3719390ab1e36db87146b2bbc74bfdc8e989aca3949a295d5 |

实际 `captionfonts.Resolve` 校验原文件，缺文件/缺字拒绝；不使用系统字体兜底，不把品牌声明的 family 名称当文件身份。FontFace 从已核 SHA 的 ArrayBuffer 加载，待字体完成后测量和绘制。

## 最小接法

1. **先闭合纯渲染器**：新增固定 artboard 输入、资源/字体 manifest、runtime profile、实际 PNG report。服务器已解析的 Source/Plan 与作者明确保存的 image/text/rect layers 是输入；不接受 HTML、脚本、CSS、任意 URL、外部字体、SVG 活动内容或可执行模板。
2. **共享现有算法**：从 FE24 的 `editors.tsx::renderArtboard` 抽取 image/text/rect 绘制核心，与现有 `artboardTextLayout.ts` 合并成单一纯模块。保留原字体测量/换行/字距/行高/裁剪和绘制顺序；不另写 Go 排版。冻结提取源及模块 hash。前端编辑器消费同一模块的精确文件桥；G04 成品预览直接显示服务器生成 PNG 原字节，并不重新绘制来冒充成品。
3. **受控子进程**：现有 Go worker 的本地 Activity 调用固定 Node 脚本/固定 Chromium。每次用新 context/page，仅加载随产品分发的可信代码；资源先经当前 actor 的 AssetService 鉴权和 hash 校验，再把 PNG/JPEG 字节和字体字节注入内存 Blob。页面没有业务 cookies、token、任意文件访问或真实应用导航。
4. **网络边界**：请求/导航/WebSocket 全部拒绝，禁 Service Worker，固定 CSP，页面无外部 HTML/URL。启动禁 background networking/同步/更新，所有资源只允许内部生成 blob。恶意 URL/重定向/localhost/metadata IP 必须在入参校验阶段拒绝，真实测试网络探针须收到零请求。应用请求拦截不冒称操作系统网络隔离；若后续要求进程级 network namespace，需另验可用的 sandbox，而不能在现有 worker 上假装已有该能力。
5. **固定图像输出**：新输入仅允许有限画幅/层数/文字长度/资源总大小，固定 software-rendering/sRGB/deviceScaleFactor1/locale/时区。图片需按声明 EXIF 方向处理，完整原图层不可暗中裁剪/改变 opacity/旋转/滤镜；contain 与1:1语义沿 SourcePlan，真实alpha只按明确选择使用。`canvas.toBlob(image/png)` 产出原PNG，服务端再核 MIME/完整解码/规格/SHA，report绑定 renderer/module/browser/font/source/layer pins。
6. **复用原 Production 本地执行路径**：现有 `ProductionExecuteLocal` 由 Production Temporal workflow 调用普通 Activity，已有 `text.prepare/asset.inspect`。这里“本地”指无 provider 的确定性执行，不声称现有代码用了 SDK `ExecuteLocalActivity`。G04 后续仅增加 opt-in 本地 recipe/callback，继续原 plan/task/generation/Run 与 source、authority、cancel/deadline fences，沿原 Artifact Sink 登记候选；不新增 scheduler、任务系统或公开未闭合 builtin。准入尚未完成前渲染器仅供受控内部调用与测试，不能先在普通 Production 下放开未验证的任意图层输入。
7. **恢复与提交**：按冻结 render/input digest 生成内容身份，真实输出先写确定目录原子 spool；本地 crash/retry可复核已有 bytes，不发模型请求。登记仍在原 Run/Artifact receipt 范围，校验当前来源、权限和 generation 后提交。失效或取消后不登记到新任务；旧候选不被覆盖。不会借渲染器修改原图、采用 Take、完成 QC 或发布 ZIP。

## 下一片具体交付顺序

- 独立 WORK 从 BE769 + 已封 SourcePlan7 精确派生，保留现有封件。
- 先固定可复验 Linux renderer bundle/runtime/fonts，完成纯画板 PNG 输出、输入验证与原字节读取。同一输入连续/重启输出 SHA 一致；不同字体/source/layer 改动必须改 digest。
- 独立保存实际 PNG、report、源图片/模板/字体许可 manifest；原件像素1:1子矩形逐像素核对，缩放/透明组合只报告确定性摆放和原件hash，不报无损。
- 在现有 Temporal Production 测试夹具中验证本地 recipe 的成功/丢答/worker重启/取消/过期/原件权限撤回，不真实 provider。只有 renderer 自身闭合后才接原 Activity，未闭合不公开入口。

## 必要负例与验证

任意 URL/HTML/SVG/未知字段、字体 hash/缺字、原图 hash/尺寸/方向冲突、越界或过大画幅、文本实际溢出、原件图层 crop/opacity/旋转改写、缺font/runtime、前后权限撤回、U1/U2来源隔离、cancel/deadline/generation变化均明确失败。网络探针验证不外连；PNG三尺寸实际长宽验证；同一输出文件在预览与下载读取的 SHA 完全相同。mock图不进入这些证据。

还未执行浏览器下载、renderer构建、产品源码修改或服务变更。本文件先交 Root 审接法，随后按上述独立边界推进。
