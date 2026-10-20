# 独立图像编辑实现说明

本文件补充 contract-v1，不修改旧合同、历史任务或已部署配置。

## 实际实现

- 新通道只接受固定 `seedream-5-pro` 协议与 `doubao-seedream-5-0-pro-260628` 模型。`ORAFO_IMAGE_EDIT_ENDPOINT` 是完整编辑 generations 地址，`ORAFO_IMAGE_EDIT_API_KEY` 是独立密钥。不会从普通 MiniMax 图像通道补齐字段。
- 三个新增配置项均为空时，旧编辑通道和原 MiniMax 生成、人物引用的 wire 与方法依赖保持原样。任一新项出现时必须完整配置，不能静默回退。
- 服务器在原受理记录中固定 `providerPlan`。客户端请求仍不接受该字段。精确 Go canonical 顺序与输入摘要参与同一原回执核验；旧记录不伪补新字段。
- 首次派发只使用原作者 goal 和服务器从真实蒙版像素计算的包围矩形提示，不把内部工作流规则或序列化来源记录写进画面提示词。矩形只是模型提示，实际保护仍使用原非矩形蒙版。
- 输出仅接受一张 base64 PNG，不跟随重定向，不下载 URL，不发送原生 mask、批量、stream 或 sequential 伪参数，不自动重试。
- 原始可解码图片先写入原 operation spool；本地按原蒙版合成并逐个核对保护区域 RGBA16。最终候选保存 raw SHA、final SHA、实际提交 PNG SHA、原 Asset/Take/mask 来源及真实报告的图像 token 用量。原 spool 不覆盖。
- 回执未知始终沿原 Attempt 查询和恢复。已经收到原图片时，登记失败只重做本地登记，不再请求模型，也不因当前配置变更改写原返回。

## contract-v1 的精确澄清

“保留原结果并 hold”适用于已成功解析、完整解码并写入 spool 的 PNG，包括返回尺寸不符、后续来源复核失败或 Sink 登记失败。无法解析的 JSON、无效 base64、不可解码 PNG、多图或 URL-only 响应会留下原 Attempt 的明确失败结果，不能作为可用图片登记，也不能声称原图片已保存。网络/服务端不确定性继续为 unknown，绝不自动 POST。

现有素材权限与保留/清理机制继续适用。本片没有新增公开 raw 图片下载接口，界面展示原始与合成摘要，不把原 spool 路径暴露给用户。

## 界面和验证

沿原局部编辑工作台添加事实说明和摘要详情，没有新制作/采用路径。使用服务端 capability 声明的像素上下限，在原图不满足时显示原因并禁用初次准备；服务端仍独立验证实际图片字节、尺寸、比例和固定计划。不会缩放原件绕过限制。采用仍要求真实对比加载和人工确认。

Linux 固定 COPY 镜像中的本地 HTTP mock、真实 PostgreSQL、PNG 逐像素测试共 35 项通过，无失败或跳过。前端真实 wire 与现有恢复/采用组件共 52 项通过，TypeScript 检查通过。原失败证据保留。本片没有全后端回归重跑，没有真实供应商请求或部署；供应商现场可用性及图片质量仍待 Root 的有限真实验收。

## 合并边界

后端父源为 `backend-build-story-preview-speech-v1`（1344 文件，manifest `9721c1f0893fe0688599a601863d9f693ae67ac74703aef245d342c25033365d`）。Root 后续 `backend-build-story-quality-budget-v1` 的四个文件必须保留，本片未修改其中任何文件。无迁移。

前端父源为 FE49；Root FE50 的 Narration 修复必须保留。本片只交局部图像编辑相关文件和对应的专用生成类型。没有修改全局 API、导航或其他方法工作台。
