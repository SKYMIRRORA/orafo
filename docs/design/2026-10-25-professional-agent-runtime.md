# R-1024-01 全岗位专业任务运行

2026-10-27源码校准：本页原2026-10-25发布及99迁移记录均是当时回执。按主线 `ed8982e5bd943d1b8a16c029aa3ca4204223dc50`，36项专业文字任务已接R07的工作室知识/项目制作记忆明选固定预览，默认关闭；同岗运行页已接限定writer→reviewer交审；后到R02已接普通新写作双岗v1、原问题局改/完整复验及方案→原生修稿/独审/CAS桥，其他岗位的普通完整链不继承开放。旧专业/其余专业与独立媒体仍各自核当前developer，新普通双岗v1仍核相容启用定义、原候选、当前项目权限、来源和费用，媒体知识输入不从文字能力继承。现行范围和分版证据见[R07交接](../handoffs/R-1023-07-creative-team-center.md)及[R02原生正文桥现行实现](../handoffs/R-1026-02-agent-harness-design.md)。本轮只校准文档，未重跑历史验收或共享部署。

2026-10-25，沿资源标签与开发者真实管理同目标推进，关联R-1023-07。用户要求其他岗位真正配置、启停和运行，并更新主页面。本机已发布并通过实际页面验收，当前运行和Git回执见固定R01交接。

开发者从主页面开发者中心的智能体目录，选同一岗位进入配置管理或运行此岗位。管理复用不可变修订、CAS、校验、零模型试装配及明确启用；运行只消费已启用配置，保存草案不启动。新增岗位不使用旧编剧fallback，也不受无关short_drama配方控制。

输入来自实际工程/分支/对象和固定修订，任务要求单列；读取完整正文、结构化剧本或对象登记资料，不用任务要求假造来源，不截断后声称完整。36项任务各有严格的岗位结果字段，并沿本代实际读取回执提交产物；最终结果必须与已提交payload逐项一致。文字方案、分析、审校与翻译是实际执行的专业任务，不构成图片/声音/视频生成、实见观察或自动采用。

准备固定配置引用/限额、源摘要、原模型配置与策略摘要，确认后沿原Production/Run/attempt/Meter执行。确认展示调用/token/期限上限，实际文字费用依原计量结算；token上限不等于货币硬预算。服务端当前developer授权与项目制作权限独立校验，worker在Meter等待后新发送前再核developer与原配置。停用阻止新准备/新发送，原未知/结算回收沿原身份，不创建替代Run。准备或准入丢回执仅GET原ID；可靠操作journal不保存源正文，未发送要求按账号/工作室/工程/分支/对象/岗位单独保存。

实际下游为原Production artifact/完整RoleResult与同task/generation/run的跟踪，不新增采用、正文写回、媒体文件或第二状态机。该次专业运行接入本身无需新增迁移；2026-10-25该次本机兼容发布保持原99迁移，121/122当时未部署。后到R14部署已有122条迁移账本/head138的独立回执，不沿此旧数字推断现行库状态。验收使用隔离真实PG/HTTP和loopback模型，无商业模型调用，质量与真实供应商效果须另验。

| 岗位 | 任务 | 实际产物类型 |
| --- | --- | --- |
| 制作范围与依赖规划 | `professional.producer` | `professional_production_scope` |
| 题材方向与受众假设分析 | `professional.topic_planner` | `professional_topic_brief` |
| 原著证据与改编空间分析 | `professional.source_analyst` | `professional_source_analysis` |
| 叙事结构与人物弧线规划 | `professional.head_writer` | `professional_story_structure` |
| 分集场次与对白写作方案 | `professional.episode_writer` | `professional_episode_writing_plan` |
| 剧本文字审阅与复验建议 | `professional.script_reviewer` | `professional_script_review` |
| 导演意图与调度文字方案 | `professional.director` | `professional_directorial_plan` |
| 分镜画格与转场文字方案 | `professional.storyboard_artist` | `professional_storyboard_plan` |
| 人物表演节拍指导 | `professional.performance_director` | `professional_performance_plan` |
| 视觉风格与人物设计说明 | `professional.art` | `professional_art_direction` |
| 场景空间与机位需求说明 | `professional.scene_designer` | `professional_scene_design` |
| 道具功能与状态设计说明 | `professional.prop_designer` | `professional_prop_design` |
| 图像提示词与约束编译 | `professional.image_prompt_compiler` | `professional_image_prompt` |
| 视频提示词与时序编译 | `professional.video_prompt_compiler` | `professional_video_prompt` |
| 文字连续性核对与影响分析 | `professional.continuity` | `professional_continuity_review` |
| 镜头请求与回执恢复检查方案 | `professional.shot_execution` | `professional_shot_request_review` |
| 声音分轨与混音意图方案 | `professional.sound` | `professional_sound_plan` |
| 配音发音与表演指导 | `professional.voice_director` | `professional_voice_direction` |
| 音乐配器与版权需求方案 | `professional.music_supervisor` | `professional_music_plan` |
| 剪辑结构与符合需求方案 | `professional.edit_delivery` | `professional_edit_plan` |
| 独立质量检查计划与证据缺口 | `professional.final_qc` | `professional_quality_review` |
| 发行元数据与渠道检查方案 | `professional.release` | `professional_release_package` |
| 事实证据与权益缺口审阅 | `professional.research_rights` | `professional_research_rights_review` |
| 小说叙述与文句编辑建议 | `professional.prose_editor` | `professional_prose_edit` |
| 漫画分格与气泡文字方案 | `professional.comic_layout` | `professional_comic_layout` |
| 商品事实与广告创意方案 | `professional.commerce_director` | `professional_commerce_brief` |
| 知识表达与适用范围编审 | `professional.knowledge_editor` | `professional_knowledge_review` |
| 资产绑定与覆盖缺口整理 | `professional.asset_coordinator` | `professional_asset_coordination` |
| 空间走位与预演文字规划 | `professional.spatial_previs` | `professional_spatial_previs` |
| 品牌图层与文字排版说明 | `professional.graphic_designer` | `professional_graphic_layout` |
| 动画关键姿态与节奏方案 | `professional.animation_designer` | `professional_animation_plan` |
| 合成层级与保护区域方案 | `professional.compositor` | `professional_composite_plan` |
| 色彩意图与匹配检查方案 | `professional.colorist` | `professional_color_plan` |
| 多语文字翻译与术语审校 | `professional.localization_editor` | `professional_localization` |
| 字幕文本与口述描述草案 | `professional.accessibility_editor` | `professional_accessibility` |
| 受众假设与验证设计 | `professional.audience_researcher` | `professional_audience_research` |

执行合同来源为backend/internal/drama/professional_catalog.json及professional.schema.json；36份手写有效payload用于合同/原运行链测试。媒体相关原操作仍按真实适配器可用性拒绝，不因岗位可运行而开放。

## 同岗媒体制作（2026-10-25，R-1024-01进度前进）

用户继续要求直接制作图像、音频和视频。此节接续上面的文字能力，复用既有媒体供应商、Run、attempt、Meter和文件存储；实际本机发布与Git回执见固定R01交接。研发验收用隔离真实PG/HTTP、原计费事务和loopback供应商的PNG/WAV/MP4字节，不冒充商业模型效果或内容质量通过。

| 系统关联 | 实际接线与边界 |
| --- | --- |
| 用处 | 开发者在已选岗位和工程对象下直接准备制作、确认报价、查看真实文件，不再手工把文字方案搬去另一生成入口。 |
| 位置与能力 | 开发者中心智能体的同岗运行页新增媒体区；管理页沿原修订/CAS明确勾选媒体工具并配置独立限额。图像为美术、场景、道具、分镜和镜头执行五岗，配音为声音、配音、多语和无障碍四岗，视频为镜头执行，共9岗10种岗位/通道组合。 |
| 上游 | 同页已选工程/分支/真实对象修订、原完整源投影、已启用岗位定义；配音使用明确输入的准确朗读正文，岗位提示词不被当台词。模型与参数只来自当前服务端实际适配器，不接调用者URL或密钥。 |
| 下游 | 原Run/attempt经原Sink生成Asset/Take，页面按原Run、固定输入摘要和真实文件回执预览图片、播放音视频、下载原件，可打开原工程继续审阅候选。结果不自动采用或改正文。 |
| 接入 | `/runtime/developer-agent-media/v1`的policy、prepare、prepares原ID读取、admit和runs原ID读取，沿原准备表和Run出站链，无新表/迁移。明确确认固定配置、来源、精确报价后才准入；新派发在Meter后再次核developer、原定义、源、参考素材及供应商配置。 |
| 验收 | 同一真实对象准备→固定报价→明确准入→加载持久绑定→原Meter→loopback供应商原件→原Sink→Take/Asset→真实文件GET及完整解码；页面另核预览/播放、三宽、丢准入回执、停用、unknown和原供应商票据找回。主站只读与供应商商业质量分列记录。 |

新增目录操作为`drama.media.image.create`、`drama.media.speech.create`、`drama.media.video.create`，只作为`user_confirmed_media`授权元数据，不成为可由模型自行调用的文字工具。默认定义不勾媒体；旧启用配置和旧11项文字限额不自动扩大。独立媒体上限为单次1张图、600个Unicode配音字符、30秒请求视频和1800秒制作期限，并与岗位原deadline取较小值；未选通道限额为0。

当前实际接入image-01图像、DashScope Qwen TTS及MiniMax视频。只公布已实现且有可靠原票据恢复的通道；音乐、音效、动画绑定、专业合成、调色与其他视频适配器不借配音/视频生成冒充完成。已配置表示服务端配置完整，不代表本轮付费供应商连通或质量已验。

prepare固定完整源、定义引用、模型/账户配置指纹、原价目/积分及原参考文件摘要；admit不允许替换Run ID、输入、模型或预算。Meter后参考素材须同时核当前绑定/所选Take/Brief和实际发送字节。Run读回保留私有绑定；公共回执仅给必要9项身份摘要，通用列表/详情也核当前developer及原actor。已经提交而回执/存储状态无法确定时返回专用503并只读原ID，不误报确定失败而重新制作。

停用阻止新准备/新派发；已受理的供应商票据只允许查询找回原件，unknown无票据不补发。原媒体输入禁止通过通用steer/material更换冻结要求；找回后结算仍用原准备报价。浏览器journal按原账号/工作室/岗位/对象保留身份，无文件的accepted/unknown记录不按已完成条目裁剪；正文草稿与操作身份分开。文件存在不等于内容审阅或采用。
