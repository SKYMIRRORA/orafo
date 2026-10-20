# Story 单镜画面材料 v3

## 问题与固定版本

实际旧画面请求将镜头 Content 中的“中文旁白与字幕”及 dialogue/raw 文本正向拼入模型 messages。只加“不要画文字”的说明无法撤回这些正向材料。旧 `orafo-story-image-v2`、旧 0.2.3 包和已受理 Run 全部保持原字节。

新增 `orafo.story-short@0.2.4` 固定包，选择 `stage-visual-v2` 合同，由 `orafo-story-image-v3` 编译。不会升级已安装版本或重发旧操作；用户需明确安装启用并创建新计划。预算、图像参考能力、原候选与质量拒绝机制不变。

## 模型实际消费

- 镜头只自动消费原冻结来源中已关联到本镜的 `scene`、`action`、`parenthetical` 文本，按原顺序、原字节保留。分类来自实际 ScriptBlock.kind，不做关键词删除或自动改写。
- `dialogue`、`character`、`transition`、`raw` 与目标自由 Content、notes 不进入图像 messages。它们仍在原固定 source/receipt 中可查，渲染记录给出精确 excluded 来源标識。ScriptBlock.kind 不证明作者填入的每个字都是视觉事实，预览必须显示实际正向材料供作者核对。
- Subject 当前只有自由 Title/Content/Properties，没有专用已确认视觉事实 DTO。不会把完整 subject.Content 冒称结构化视觉事实。原设定继续可见查阅，作者可以明确把本次所需视觉特征写入 goal。
- 不复用旧方向生成 goal。已接受参考图继续按现有模型能力和固定身份消费；例如 MiniMax 只支持单人物参考时，场景图仍不能伪称已消费。
- 方向图没有当前镜头正文，必须填写本次明确视觉说明。模型不自动得到全剧本、旧方向 goal 或自由主体描述。
- 本次 goal 是作者明确确认的图像输入，保留原字节、Unicode、换行及作者要求的画内文字，不静默删词、截断或将其重新分类。

## 原有界面最小调整

只针对这个新 imageContext 的图像制作，goal 默认留空，当前镜头实际关联的视觉段另作只读展示。作者须明确填写本次画面要求；避免把已自动消费的原动作再预填一遍挤占输出接口字数。绝不回退 target.Content、对白或旧方向 goal。默认值可编辑，原有“核对这一次制作”继续显示真实编译材料；没有文字时不能提交。新默认不覆盖任何已有本机草稿；若草稿由旧默认生成，不能声称它已自动净化，仍按作者当前明确输入处理。

当前目标与关联主体设定以只读来源区域供查看，说明这些自由文本不会自动发送。对旧版本和视频路径保持原行为。没有新供应商、新自动采用或新交互流程。

## 检验与边界

1. 所有旧 builtin/package 字节、旧渲染 golden 和已受理 Run 不变。
2. 新版本实际 preview → admission → worker/mock HTTP 的 messages 一致；旧字幕/dialogue/raw/target Content 哨兵不出现，typed 视觉段和显式 goal 原字节出现，来源仍可追溯。
3. 方向无全稿/自由主体描述注入，固定参考图 SHA 与原合同保持；普通历史不能追加回图像 prompt。
4. FE 实际组件空默认与视觉原文只读展示、原草稿保留、无视觉段空值、真实 prepare/preview 按钮传值，及旧版本兼容回归。
5. 不调用真实供应商，不承诺图像质量或语义遵循率。Root 后续新计划真实验收，原三镜部分结束仍保持原事实。

后端独立父源为已部署质量预算修复 1344（manifest 35d78045a7690d53c3b2d415afaee9dc3f1b556cb10329c8e5b8c1e2ee003a06）；前端从 FE50 精确派生。P03 Seedream 独立封件不会混入本片。无迁移。
