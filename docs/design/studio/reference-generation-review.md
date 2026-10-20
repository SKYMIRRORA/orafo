# 人物参考与首帧视频设计自评

2026-09-16。已先查官方 Firefly/Photoshop 操作组织及 MiniMax 当前协议，来源见 `docs/reference-input-adapter-research.md`。使用内置 imagegen；原始图与每轮 prompt 都保留，未使用供应商 API 生成这些 UI 图。

## 桌面人物参考

图：`generated/reference-generation-desktop-v2.png`。v1 的模型自动画了无依据 500 字上限与可下拉模型；亲看后定向修改，v2 去掉计数与模型箭头。

自评通过：原件预览、整体 identity 用途、源版本、只读模型与候选语义清楚，没有自动采用/像素保证。父级已亲看 v2，条件通过：原件/来源记录必须真实固定 Take；image 参数来自实际适配器并存 Run；即使同对象换 Take 仍核对 Binding revision；confirmed 不代表生成质量通过。图上人物为设计示例。

## 手机首帧变化

图：`generated/reference-generation-mobile-v2.png`。v1 自动画了 500 字上限且文字“不裁剪或拉伸”容易被理解为模型输出保证；v2 删除计数，改为“使用完整原图，画幅跟随首帧”。

自评结构通过：保留旧核对图/当前采用图并列，描述不丢，重新核对动作先于禁止提交；画幅只读，候选不替换片段。无强度、音轨、尾帧伪控制。父级已亲审 v2 通过，条件为仅 current 或 binding 修订变化要求重核对，fixed 旧 Take 不因其他采用版本变化而误报；未知回执不能趁重核对再 POST。实现只采用中央应用布局，没有把整张图当背景或固定页面。

## 实现状态表约束

- empty/loading/error：不显示模拟原件；缺少固定图与已确认 binding 不可提交。
- ready：来源真实且核对一致后允许提交一次，完整 prompt/参数与原件 hash 固定。
- stale：保留上一核对图和草稿；新来源只在明确核对后进入新的请求，不能改写运行中的输入。
- read-only/revoked：可以按权限查看已有记录；禁止新提交，保留草稿；不泄露已经不可访问的原件。
- busy/unknown：禁重复付费提交；未知只用 RunID 核验；有票据只恢复读取。图稿的关闭不能被实现为取消供应商任务。
- completed：真实媒体候选可预览，来源可追溯；品质待人工核对，采用走已有显式命令。

## 实现与实际截图复评

2026-09-16 已实现 `studio/src/ReferenceProductionDialog.tsx`、`reference-production.css`、`referenceSubmission.ts`，根代理接入 Workbench 更多菜单。亲看以下实际截图，结构通过；图片为验收用确定性轮廓图，非模型产物。

- `evidence/reference-production/desktop-character-ready.png`：双列原件/目标描述与参数，真实源信息及候选语义清楚；没有可变模型假控件或无依据 500 字限制。
- `desktop-fixed-original-evidence.png`：真实 Take、Asset、SHA 可核对。
- `mobile-current-source-change.png`：390 宽旧/新来源对照和草稿可见；明确确认只是重新核对，不自动提交。
- `mobile-first-frame-fixed.png`：实际 H3 的时长、768P 与跟随首帧参数；fixed 在新采用 B/C 后仍保留 A。
- `mobile-unknown-get-only.png`：保留同一请求，关闭与 GET 核验清楚，禁止重复生成。另加反馈可见断言，防止错误被粘性页脚挡住。
- `mobile-menu-entry.png`：真实移动更多菜单可打开；若检查器作为覆盖面板打开，先使用既有“收起右侧面板”再点更多。不会通过强制点击穿透，也不自动销毁助手草稿。

首轮亲看发现手机页脚原 `bottom:-18px` 裁切按钮底部。已经改为 0 并验证每个按钮的纵向边界全部在 844px 视口内；横向验证真实 Modal 左右为 0/390 且无内部溢出。不是只检查 scrollWidth 后就声称通过。

证据 `evidence/reference-production/ui-result.json` 与 README 将真实 API/PG/S3 数据操作、浏览器丢回执 fixture、HTTP mock 和真实 Temporal 进程恢复分别标明，不用图稿证明功能或模型品质。

## 归档补充（2026-09-21）

现有只读状态延伸到真实归档项目拥有者，禁用描述/目标/新制作；异步预检和身份冻结返回后再次确认可写状态。既有 GET-only 核验保持。人物参考与首帧两个真实组件用实际已归档 snapshot/session 验证控件和真实404回执保持，结果在 [归档专项说明](../evidence/archived-media-readonly-2026-09-21T06-45-21.398Z/README.md)。两张参考图为独立组件证据，子代理已亲看；根代理本轮只审了该目录媒体/首页指定四图，不扩大为这两图的根审或完整参考源制作验收。生产专项已准备，待新版本后运行。

### 15:05 生产发现与15:11布局窄修

[生产专项](../evidence/archived-media-production-2026-09-21T07-05-22-173Z/README.md) 已实际覆盖四个归档制作入口、真实GET404保留和首页恢复，功能5组通过、运行写请求0。首帧桌面图右列被620px弹窗截断，子代理及根代理亲看均判视觉不通过，不用功能断言代替视觉验收。

根授权沿用已审设计，将首帧 Modal 与人物参考统一为780px的xl，并使双列参数可缩至容器宽度；无新增控件。[native定点](../evidence/reference-dialog-layout-native-2026-09-21T07-11-38-353Z/README.md) 在1440和390实测原件、所有字段、404反馈与44px页脚均可访问，无横向截断。子代理及根代理均亲看四张首帧图通过；生产热修复验待补，原生产失败证据保留。

15:19:44仅studio热修上线，[15:20生产复验](../evidence/reference-dialog-layout-production-2026-09-21T07-20-16-105Z/README.md) 的人物参考/首帧1440与390共4组入口、6个状态通过。子代理亲看全部6图无裁切，逐字段及页脚命中PASS，实际GET404保留且写操作0。生产使用专属归档空fixture，不能扩大为生产原件/实际参数链路；真实参考原件由上一段native独立证明。根代理随后亲看并通过首帧1440/390四张生产新图。
