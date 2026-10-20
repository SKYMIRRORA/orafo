# Comic composite renderer 与可编辑导出第一片

父源为 Story import 1399，manifest `28c3f6535c0e5657c46083abb3f52d515aa64bd45f53f79a93d0614fe0b0048a`。在 sibling WORK 独立实现；不改原 renderer v1、G04 profile、现运行服务或 Root 前端。

## 合成接口

原 Entity properties 是唯一权威。只读源解析从当前项目/分支的 Book、Page、Panel、角色/Shot 与原 Take/Asset 构造一次不可变 `ComicRenderSourceV1`，固定 scope、对象修订、完整文档、素材 SHA/尺寸及源摘要；不接受 URL，不创建另一份画板 head。

`ComicRenderer.Render(ctx, request)` 输入 renderer profile pin、原 source pin、选定 Page、有限两级 Panel 定义、服务器实际读取的图源 bytes、字体 pins 和输出模式。输出实际 PNG bytes/SHA/尺寸、完整输入摘要与网络阻断计数。支持三模式：

- composite：真实画面、气泡和文字按原 elements 顺序合成。
- artwork：保留原图、矩形、页框，排除文字/气泡。
- lettering：透明底，只绘制原文字/气泡；Page 使用同一 Panel 几何映射，不拿底图充透明层。

绘制层序服从 elements；readingOrder 是独立阅读映射，不重排绘制栈。每次 placement 独立 transform，不缓存成单一使用位置。同一 Panel 重复使用共享原内容但有独立裁切。

contain 完整 Panel 等比居中；crop 先取 sourceCrop，再以 `max(frameW/cropW, frameH/cropH)` 等比 cover、居中并裁去框外部分，绝不拉伸。气泡的有界 ellipse/rounded-rect/polygon 与 line/quadratic/cubic 尾线直接绘制；尾线控制点属于 balloon 的本地坐标，经同一图层变换。anchorId 是来源/校准依据，不静默覆盖作者保存的尾线点，待校准状态作为真实检查信息保留。

## 固定依赖与限制

新 `orafo-comic-canvas-v1` 使用独立模块/profile SHA；复用原固定 Node、Chromium 153.0.8010.12、两份 Noto 字体与 OFL 许可、网络隔离 context 和已封字形测量算法。旧 runtime profile 及全部原 renderer 文件保持原 bytes。新 profile 同时绑定底座 profile digest 与所有新模块 bytes。

新 Go 子进程只传 PATH/HOME/TMP/LANG 白名单，不继承模型密钥；90 秒以内壁钟硬限、取消杀进程组、PNG/JSON 输出字节上限。输入不超过原 8192 边长/33,554,432 像素，每图最多32M像素、原件总100MiB；限制两级文档总层数和中间画布总像素，超限明确拒绝。字体实际加载、字形覆盖和文本框溢出失败均阻断核验，绝不换字体、缩字或改正文。

模块拒绝任意 path/HTML/外部 URL/脚本、未知图层/递归 Panel、额外未消费资源、原件 hash/方向/尺寸不符。固定数据 URI 只由服务器从已核对 bytes 构造。实际浏览器网络探针必须零请求；无法取得固定 Linux profile 不标 runtime ready。

## 导出与原稿回开

在原权限与 snapshot 能力内解析所选 Book 的完整页/Panel 依赖闭包；图源、人物锚、必要 Shot、原 Take/Asset 与文本原件保留。源工程仍走原 ProjectExport/ImportProject，不新建私有导入器。输出包包含选定页 composite.png/artwork.png/lettering.png、reading-map.json、真实 source.orafo.zip 与文件 manifest。包不是人审通过或方法完成声明。

源包保留该 Book 的完整 pageOrder；选定页只决定本次三份 PNG。无关项目实体/素材/记忆不混入。若某种外部引用暂不能完整闭包，明确拒绝而不丢弃。前后权限和源摘要复核；输出预览与下载读取相同 PNG bytes。此片先提供有真实 PG 可调用的底层函数与包/导入验证，不注册 builtin，不新增迁移或独立调度器。

## 预计文件边界与测试

新增 `internal/comicrender/*`、`renderer/comic/*`、`internal/domain/comic_render.go`、`internal/data/comic_render_source.go`、必要独立导出 helper/tests；共享点若需要只新增原 export 函数调用，不覆盖旧归档或 G04 行为。

真实测试一页六格、同页同 Panel 两次不同 crop/contain、三个合成模式 RGBA 像素、文字与气泡确实独立、尾线与图源变换、严格 overflow/字形/URL/篡改/取消/预算负例。实际原 ImportProject 重开→改一句和一处 placement→刷新→重新渲染/导出，核其他格文字/原图 SHA/身份映射不变。Linux 合成器和 PG 依 Root 串行窗口执行，失败日志保留；此片不宣称格转动画/供应商质量或完整方法完成。
