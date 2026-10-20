# G04 v2 补充约束（Root 已批准首批 Source + Plan）

本附录补充而不覆盖已封 `contract-draft-v1.md`。仅实现纯领域与真实只读解析/计划；不公开 builtin，不注册生成路由。源父为 BE769，精确pin见实施preparation。060预留；只读首批无需持久化表，不为预留而建立空表。

## 固定 Brand revision

第3节“旧pin继续固定使用”优先于第7节泛称的pin变化失效：当前 project pin 指向新版，不得单凭 pin row revision 或 currentRevisionId 变化使已有 plan 失效。冻结的旧 revision 必须仍在原固定引用历史里，选定 revisionHash、body、asset mapping、真实依赖与权限保持有效。新增未消费版本不改变本次语义 sourceDigest。

初次客户端请求携带pinRevision用于说明看到的原记录，不作为长期全行CAS；若当前行已更新，只要仍包含完全相同的选定revision，服务器可解析原指定版本。冻结摘要不含可变currentRevisionId/整个versions数组，只包含选定版本及被消费来源。移除/篡改旧版、真实原件损坏、撤回/权限丧失则阻断；作者明确选新版要重新预览/建立新的plan。

## 透明边界与画板输出

真实alpha解码 + 作者明确边界确认只表明该素材允许按透明层合成，不证明机器抠图质量。该确认不能由API的alpha检测结果自动勾选。

最终预览展示同一PNG实际字节，不能用截图或另一次浏览器重绘替代已封PNG。含缩放/透明混合的原图只能证明原字节保留及声明的确定性摆放，不能宣称输出全部像素与源RGBA相等。

## 受控Canvas渲染依赖（先列清单，尚未安装或实现）

| 依赖 | 冻结要求 | 当前边界 |
|---|---|---|
| 画板算法 | 从现有 renderArtboard + artboardTextLayout抽成共享模块，固定源码hash | 本批只解析Source/Plan，不抽改通用编辑器 |
| 浏览器runtime | Linux可运行的固定Chromium完整版本/二进制SHA/image digest，与rendererVersion一同入pin | 本地视觉测试用151.0.7922.34不能直接冒充未来生产镜像；实际构建时选固定可复验版本 |
| 字体 | 字体ID/文件SHA/字形覆盖，明确许可与包分发规则 | 可评估已随部署的ORAFOCaptionSans/Serif v1，不自动把字幕版面规则当画板排版；Brand缺对应字体阻断 |
| 资源 | 原件由服务端鉴权读取、SHA核验后注入受控context；禁止任意URL/外网与重定向加载 | 上传客户端hash不是可靠渲染证明 |
| 执行 | 原Temporal本地Activity，限定CPU/内存/画幅/超时，禁新scheduler | 无provider操作；取消/丢答按原render identity恢复 |
| 结果 | 实际PNG字节/SHA/规格/renderer与font pins，预览下载同一对象 | 仅Source/Plan阶段不宣称这些成品已经产生 |

第一阶段测试要涵盖旧Brand新pin仍有效、撤回与权限失效、真实图片SHA/尺寸/方向/alpha、不透明矩形、1:1装不下阻断、no provider 和no mutation。后续渲染运行时实现另交精确依赖/测试证据。
