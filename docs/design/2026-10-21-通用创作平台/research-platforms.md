# 通用创作平台研究与架构推论

2026-10-21，R-1021-13。以下为本轮实读官方页面的摘要，未登录、上传素材或调用生成。产品/帮助/API描述不等于本项目实际效果，也不根据搜索摘要给能力打勾。设计推论为代理建议。

## 1. 平台比较应看什么

比较轴包括：需求到计划、资产/主参考、精确二维编辑、空间与表演、时间段编辑、声音剪辑、批次变体、权限/费用和可编辑交付。平台各有侧重，不做一个“功能最多”的总排名。UI可用、API可接、当前账户可用和实际内容可靠是四件事。

| 平台 | 本轮证据及可确认结构 | 借鉴与边界 |
| --- | --- | --- |
| LibTV | [独立研究](research-libtv.md)：公开官网/动态、3D-BOX及用户截图 | 先审计划，资产和画布关联，空间/动作先预演；不能只照抄3D入口 |
| LTX Studio | [叙事研究](research-story.md)：原稿、Elements、分镜、逐镜和时间线 | 叙事蓝图与制作分开；导出XML声明不能证明完整回套 |
| Vidu | 同上：主体库与多参考API | 本地资产版本与供应商可变主体ID必须分开 |
| Runway | 官方References与Workflows/Utility文档 | 引用角色、带类型节点、锁输出、局部执行、工具工序与生成并存 |
| Luma | 官方Modify指南与Master Reference说明 | 用表演/原片约束生成；迭代反复锚原资产；具体模式语义会有差别 |
| Lovart | 官方Canvas与Export文档 | 选中对象再编辑，按对象类型导出；有画布不等于全部内容可任意矢量编辑 |
| FLORA | 官方Canvas文档和Layer Editor/Batch更新 | 生成、合成和批量同图编排，适合探索与可复用配方 |
| Figma Weave | weavy.ai当前跳转官方Weave首页 | 多模型与合成工作流封装成工具；API、账户及限制需另核 |
| Photoroom / Flair / Adobe / Creatify | [电商研究](research-commerce.md)逐入口证据 | 商品事实、图层品牌、批次和广告变体；不能强套影视结构 |
| Melies | 总目录及三详情抽查 | 电影语言有目的/适用/错误标准，不能未经核验整库当权威 |

## 2. Runway：流程节点有类型，但用户仍需可理解的目标

Workflows文档区分输入、模型、LLM和媒体工具节点，兼容类型才可连，支持分支、单节点执行和锁定输出；媒体工具也可能收费。它证明生成与抽帧/拼接等工序应放在同一流程里，而不是生成完再靠用户四处搬运。[Introduction to Workflows](https://help.runwayml.com/hc/en-us/articles/45763528999699-Introduction-to-Workflows)

Utility文档列抽帧、媒体处理和深度等工具，具体输入/输出/计价各有合同，不能用“辅助工具免费”一概而论。[Using Utility Nodes](https://help.runwayml.com/hc/en-us/articles/47184761711379-Using-Utility-Nodes-in-Workflows)

Gen-4图像References说明可保存命名参考、使用多个引用并逐项迭代；会话临时素材与已保存引用不同。该页的数量与模式限制只属于这个具体入口，不推广到所有视频模型。[Gen-4 Image References](https://help.runwayml.com/hc/en-us/articles/40042718905875-Creating-with-Gen-4-Image-References)

**推论：** ORAFO的执行边应带真实类型和输入作用，输出可锁但输入更新须提醒；普通用户看到交付模板和参数，专业用户展开图。锁输出、缓存与采用应分开建模。

## 3. Luma：表演和主参考是两类控制

Ray3 Modify文档将原片、角色参考和关键帧组合，保留/改变的程度可调；该指南特别说明某模式的End Frame可能是源片5秒处，不一定是最后一帧。这是能力合同必须细到入口语义的具体反例，不应固化成当前所有模型规则。[Ray3 Modify User Guide](https://lumalabs.ai/learning-hub/ray3-modify-user-guide)

Master Reference说明建议迭代时回锚原人物、商品、Logo、色板及固定文案，而非只参考上一轮结果；它是官方工作建议，不能据此声称身份永不漂移。[Master Reference Assets](https://lumalabs.ai/learning-hub/master-reference-assets-maintain-consistency-at-scale-in-luma)

**推论：** 身份、动作、机位和风格用不同绑定表达，执行快照记录实际采样点。预演提供空间动作，真人/角色主参考提供外观；修改强度不能作为唯一保真开关。

## 4. Lovart：对象编辑与导出类型比一张大画布重要

Canvas文档描述选择、移动、多选、分组/锁定和按对象执行编辑；生成文件列表与画布对象管理同时存在。[Customize Your Canvas](https://www.lovart.ai/docs/edit-your-design/customize-your-canvas)

Export文档按图片、视频、布局、矢量化对象、多对象等列格式，PSD针对多对象导出。格式依选择而异，不能推断任一生成位图都可无损变为可编辑矢量。[Export Formats](https://www.lovart.ai/docs/export-your-assets/export-formats)

**推论：** 区分生成文件、布局对象和原生工程；采用前能定位具体对象/区域。精确文字和商品保真依真实图层，不靠大模型口头承诺。

## 5. FLORA与Weave：工作流应能被封装

FLORA官方Canvas文档展示文字/图片/视频节点连接及模型相关首末帧引用；参考作用取决于具体模型。[Canvas](https://docs.flora.ai/editor/canvas) 2026-03-13官方更新提供Layer Editor合成、Batch Node及批量下载，合成导出单张图不等于其原生图层可跨软件回开。[Layer Editor与Batch更新](https://flora.ai/updates/layer-editor-batch-node-and-little-big-updates)

weavy.ai本轮跳转到Figma Weave，首页介绍模型与专业编辑节点、matte/多层合成以及流程封装成简化工具。该页属于产品声明，未实测工作流或确认API。[Figma Weave](https://weave.figma.com/)

**推论：** 工程配方与用户表单应来自同一合同；模型节点之外要有合成/媒体工序。复用应保输入要求、费用与版本，不能将某次成功结果直接变成无门禁自动化。

## 6. Melies：技巧是意图与验收的词汇

官网目录标424项、13类，含类型与Viral Looks，不能直接称424种已核传统技法。[目录](https://melies.co/cinematic-techniques) 推拉变焦详情解释主体尺度与背景透视变化，可用于建立可观察检查点。[Dolly Zoom](https://melies.co/cinematic-techniques/camera-movement/dolly-zoom)

本轮抽查有动机照明和J/L-cut页时看到别名/部分例子串入声音概念，已记在[R-1021-02补充](../2026-10-21-全能创作电影语言补充.md)。因此仅取研究线索，电影案例还需核版本与时间码，不复制整库提示词或媒体。

## 7. 与竞品拉开差别的产品假设

以下是研究推论，尚未通过用户与商业效果验证：

1. 用户买的是可继续改的作品，不是生成文件堆；权威对象、版本、采用和回开应贯穿全程。
2. 最昂贵的错误往往是事实、空间或动作规划错误；先用布局/预演/资料核验发现，比提高最终模型档次更可能降低返工。
3. 一个“电影感”按钮无法同时服务精确商品展示；必须让不变量与自由度成为第一等对象，编译出不同技术路线。
4. 批次真正的难点是合法组合、共享工序、局部失效和逐项责任，不只是一次点选多张。
5. 让用户看见“未检查/不支持/无法确认”比制造绿色完成标记更有长期价值；质量与费用同时可追溯才适合持续生产。

这些判断在[总体架构](01-总体架构.md)、[五类工作流](03-五类工作流.md)和[验收计划](06-交互与实施.md)中转成可检查设计，不以竞品功能数量当充分性证据。
