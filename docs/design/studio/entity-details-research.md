# PF06.2 实体细节研究

研究日期：2026-09-16。当前仅研究与设计，尚未实现新领域或界面。官方产品资料是交互参考，不代表 ORAFO 已接入其模型或保证其生成质量。

## 规格依据

- 主命令 PF06.2：人物身份与服装/表情/姿势、商品身份与材质/包装文字、场景空间与天气/时间分别建模。PF06.3–5 的系列正史、故事时点和跨项目升级属于后续完整范围，不由本次对象详情代替。
- 主命令 5.6/5.15、角色与参考包条款：身份一致、字段锁定、故事时间状态、引用固定版本是不同语义；未确认设定不可自动变成正史。存在、明确不存在、未知不能混用。
- 《画布与制作工具深设计》2.2–2.4、3.2–3.4、5.4–5.5：绑定使用稳定 ID 与确切版本；输入提交时冻结；多视角不证明一致三维结构；候选与采纳分开；缺材料与不支持控制不能静默降级。
- 《用户需求与产品版图深设计》4.2–4.3、J3、UTD03：制作资产是文件加用途；先整理状态、试用、确认版本，再按影响绑定。商品包装字与 Logo 应优先确定性原件/可编辑层。改角色名字不换人，改声音不重生全部画面。
- 《提示词智能体 Skill 记忆 Harness 深设计》2.3–2.4、运行示例 A、12.5：显式本次输入/对象覆盖/项目来源可解释，硬保护另行检查；普通继承优先级不能绕过锁定；同级冲突不按最近更新时间决胜；只有选中的使用位置进入更改。

## 官方产品参考与采纳方式

| 官方资料 | 可借鉴行为 | ORAFO 约束 |
| --- | --- | --- |
| [Runway Gen-4 Image References](https://help.runwayml.com/hc/en-us/articles/40042718905875-Creating-with-Gen-4-Image-References) | 具名参考可复用；中性表情/均匀光线便于身份基础；复杂变化可分元素迭代 | 身份原件和造型状态独立显示，不复制其参考数量或模型保证 |
| [Runway 参考媒体管理](https://help.runwayml.com/hc/en-us/articles/52963720640275-Using-reference-media-to-guide-your-generations) | 临时输入与保存后复用的参考区分；能力随所选模型而变 | 现场变化只保存在目标绑定或本次请求，必须显式保存为实体状态才能复用 |
| [Runway 长片制作](https://help.runwayml.com/hc/en-us/articles/26871350018835-How-to-create-longer-videos-and-films) | 人物与环境分别建立可用参考，再用于镜头 | 不要求用户凭空补齐背面；未见部分标未知或推断 |
| [Midjourney Edit Model](https://docs.midjourney.com/hc/en-us/articles/48495453462797-Edit-Model) | 当前 V8.1/8.2 将参考图、文字修改与局部编辑组合；可改变视角和风格 | 不照搬旧 Omni Reference 权重滑杆；普通文字“保持身份”不是像素锁；其他产品的多图能力不是本适配器能力 |
| [MiniMax image-to-image 官方协议](https://platform.minimax.io/docs/api-reference/image-generation-i2i) | 实际 `subject_reference` 使用 `type=character` 与 `image_file` | 当前 ORAFO 仅一张人物整体正向 PNG/JPEG。商品、空间、负向、姿态和像素保持不能冒充该字段 |

上述资料为公开文档研究，未登录这些产品做付费或人工操作测试。引用正文均为归纳，无大段转载。

## 当前代码事实

- `domain/validate.go`：character/location/product 目前只有通用 description/notes/style/prompt/tags/richText/editRecipe；没有结构化身份、具名状态、独立确认版。
- `domain/brief.go`、`data/brief_inputs.go`：ReferenceBinding 已有固定/当前版本策略、确认状态、正负语义、角色与范围；Brief 已有事实与硬约束，不能新做一套平行事实或媒体绑定。
- `harness/reference_inputs.go`：固定绑定、源实体、Take、Asset、SHA、尺寸和真实字节均冻结及重查；当前绑定版本变化必须重新核对。固定旧 Take 不跟随默认采用改变。
- `ReferenceProductionDialog.tsx`：人物参考与首帧视频分别承认真实适配边界；结果进入候选，未知原 Run 只 GET 核验。
- 当前 Brief 精确字段 guard 只覆盖 entity.title/content 与一层 properties；新实体细节字段必须加入相同服务端约束检查，不能仅做 UI 锁图标。

## 设计结论

人物、商品、场景继续是现有 CreativeEntity。增加附属版本化细节，保留身份和状态的独立修订。每个目标引用显示具体身份版、状态版、固定原件及来源。原始正文保留，不用模型自动拆分并确认事实。保存草稿、确认为可引用版本、升级目标绑定、制作候选、采用候选各自有明确结果。

材质和包装虽然单列，也可能是商品的硬事实，并不默认可任意变造。场景天气可以改变，门窗位置和空间关系不随天气自动改写。角色年龄/伤势/持有物的故事时点暂只保留显式说明，不声称已经有完整正史时态推理。
