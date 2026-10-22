# 创作过程与剪辑研究依据

2026-10-21，R-1021-14 / R-1021-15。用于本次设计取舍，不导入知识库，不将外部主张写成本项目实现。下表标题均为来源名称，非代理对质量的认可。

## 1. 实际查阅范围

本轮结合用户原视频页面、LibTV官方资料、既有公开案例调查、Runway官方视频逐字稿和Adobe官方剪辑教学逐字稿。取得文字不等于完整播放观看，视频列表数量不作为研究充分的证明。

| 编号 | 原始来源、作者与日期 | 本轮实际取得的范围 | 可用结论和限制 |
| --- | --- | --- | --- |
| V1 | [用户给定视频 BV1m3JX65E8J](https://www.bilibili.com/video/BV1m3JX65E8J/)，由乃AI漫剧教程，页面日期2026-10-16，9:46 | 公开元数据、原页和播放器画面；字幕列表为空，界面有“登录…试看30秒”，本轮截图播放头00:39为宣传开头 | 实际标题为《事情开始不对劲了！腾讯Workbuddy满血开源！一键量产80集红果漫剧，直接炸穿漫剧圈！！(附全流程制作)》。不是LibTV教程；“开源”“80集量产”未核实，不作设计依据；未完整观看 |
| V2 | [LibTV官方功能介绍 BV1jEQzBNE3K](https://www.bilibili.com/video/BV1jEQzBNE3K/)，哩布哩布AI，2026-03-24，88秒 | 原页说明及公开元数据 | 官方介绍画布、节点和创作资产/工作流沉淀；未取得完整字幕或实操保存恢复 |
| V3 | [Using Workflows](https://academy.runwayml.com/tutorial/using-workflows)，Runway Team，课程页未给精确日期；[Runway官方发布的视频逐字稿](https://www.linkedin.com/posts/runwayml_workflows-are-now-rolling-out-across-all-activity-7387565125781594112-MUfN) | 课程入口及官方所载视频逐字稿 | 示例从复制并命名模板，到文字增强、图像、视频及单节点/整体执行；未在账号中运行 |
| V4 | [Add clips to your sequence](https://www.adobe.com/learn/premiere-pro/web/add-clips-to-sequence)，Hallease Narvaez / Adobe Learn，2026-01-12 | 官方带时间码逐字稿 | 00:09叙事粗剪、00:26核顺序、00:57源素材入出点、01:35覆盖与插入。说明组接要有具体操作语义，非自动拼片即可；未声称完整播放 |
| V5 | [Refine your video edit](https://www.adobe.com/uk/learn/premiere-pro/web/remove-trim-extend-clips)，Hallease Narvaez / Adobe Learn，2024-08-30 | 官方带时间码逐字稿 | 00:07删除与空隙、00:53波纹删除、01:15裁切、01:45波纹裁切、02:11源边界；延长片段使用已有素材，不等于生成新内容 |
| V6 | [Quick Export](https://www.adobe.com/learn/premiere-pro/web/quick-export-share-video)，Hallease Narvaez / Adobe Learn，2026-01-26 | 官方带时间码逐字稿 | 00:16序列转可播文件、00:48 MP4、01:13文件名/位置/预设。工程保存和作品文件应有不同完成标准 |
| V7 | [Introduction to Editing Part 1](https://www.youtube.com/watch?v=fYlwId_z_yU) / [Part 2](https://www.youtube.com/watch?v=M6-Ol-ytMCw)，Blackmagic Design，2022-01-06 | 原始说明和[官方训练目录](https://www.blackmagicdesign.com/products/davinciresolve/training)交叉核对 | 组织素材、粗剪、精修、镜头替换、混音与转场属于连续工序；未获取全文字幕/完整观看，不补细节 |
| V8 | [Delivering Content](https://www.youtube.com/watch?v=hoAIWys0mCI)，Blackmagic Design，2022-01-06 | 原始说明与同一官方训练目录 | 导出预设/队列应作为独立交付阶段；本轮未在软件操作 |

不以标题带“官方”的自媒体账号证明来源官方；V2按账号与LibTV资料关系核对，其他自媒体长课仅作检索线索，没有推导其工具可靠性、耗时、收益或版权条件。

## 2. LibTV怎样记录与展示过程

| 编号 | 来源与范围 | 观察/已读内容 | 本项目设计推导 |
| --- | --- | --- | --- |
| L1 | [LibTV首页](https://www.liblib.tv/)，本轮网页正文 | 图像、视频、音频、剧本、智能剪辑及作品类别入口存在 | 同一工程统一创作资产和结果；入口不证明生成/交付效果 |
| L2 | [官方版本记录](https://www.liblib.tv/feature-updates)，本轮网页工具只读到页头 | 动态功能正文本轮没有成功复核；旧研究曾读v1.5正文 | 不将旧功能观察标成本轮重测，不用静态空页推断功能被移除 |
| L3 | [官方制作参考](https://github.com/liblib-ai/marketplace/blob/main/plugins/libtv/skills/music-driven-product-ad/references/libtv-production.md)，本轮读原文 | 精确任务身份、原任务查询、按版本合成、实际音轨核对等制作约束 | 任务、编辑和结果须分别留证；单个广告工作流不当全平台保证；本轮未执行该外部技能 |
| L4 | [制作准备分享](https://www.liblib.tv/canvas/chat-share?shareId=4Dv184Y9mJ)及[完整制作分享](https://www.liblib.tv/canvas/chat-share?shareId=72pl0yM4Ti)，历史研究 | 本仓库10-15调查记录了同一作品两阶段，包含回放/查看结果、节点状态、失败重做、镜头→剪辑→成片。10-20曾复核；本轮读调查文档 | 可借鉴过程解释和产物关联。两个分享不是两部作品；私有剧本正文、时间线编辑细节不可推断 |
| L5 | [发布分享复制项目教学](https://www.bilibili.com/video/BV1yBEV6bENo/)，独立创作者，2026-06-09 | 本轮搜索原页描述、章节名和共享画布地址 | 作为“流程也可分享”的线索；不能仅据标题确定分享实时性、权限、撤回与复制语义 |
| L6 | [该教学的分享画布](https://www.liblib.tv/canvas/share?spaceId=12062&projectId=3b2ae1244a934d63a71d641e2a51a8b8) | 本轮浏览器实际打开，显示“登录失效，请重新登录”；完整制作分享停在“加载分享”后控制连接中断，恢复仍失败 | 未登录、复制或操作；不能宣称本轮完成了LibTV分享/编辑实测 |
| L7 | [用户之前提供的LibTV 1.5文章](https://mp.weixin.qq.com/s/U-NQwbjRSC34VYSLHzAnZQ)，本轮读仓库存档 | 作者从剧本/拆镜/参考/3D预演到生成，文末明确再进外部剪辑软件拼接 | 生成端与后期工程之间仍有交接责任；作者做法不当本项目或LibTV自动闭环已验 |

历史依据为 [10-15创作流程调查](../2026-10-15-libtv-creation-workflow-study.md)、[10-20深查](../2026-10-20-libtv-novel-detail-study.md)、[文章存档](../refs/2026-10-21-libtv-1.5-short-film/index.md)。这些文件中的旧截图、媒体时长和节点数量保留原观察日期，不当本轮新证据。

据此能回答“记录得好在哪里”：作者先固定材料与制作计划，再让可见工具动作落到具体节点和产物，关键结果能跳到画布/素材，最后合成产物独立存在。不能确定它私有后端的事件表结构、全量保存策略、分享权限或所有失败恢复方式；本项目的数据合同是独立设计。

## 3. 过程保存与分享的一手补证

- [Runway节点执行历史](https://help.runwayml.com/hc/en-us/articles/45769159004691-Building-your-first-Workflows)：本轮读步骤正文。旧输出可浏览、比较、设为当前输出或单独使用，适合借鉴节点版本选择；没有必要为查看旧结果再跑完整工作流。
- [Runway工作流说明](https://help.runwayml.com/hc/en-us/articles/45763528999699-Introduction-to-Workflows)：本轮读正文。节点锁定和只读链接/复制说明提供参考，但来源明确限制分享资产范围，不能照搬为本项目“过程与结果均可分享”的满足证据。
- [Adobe工程复制](https://helpx.adobe.com/premiere/desktop/organize-media/create-projects/copy-project.html)：本轮研究读取官方说明。选择序列和所用媒体集合才形成可交接工程，支持本设计对工程包清单与回开的要求；本项目尚无外部格式往返验收。

## 4. 独立判断与待补证

本次采用的是可解释的对象链、节点历史、明确编辑语义和文件交付阶段。未采用“一键多少集”承诺、所有镜头固定时长、所有场景都首尾帧串联、所有项目强制3D、分享整个私人聊天或用截图代替结构化历史。

尚待补证：用户视频的实际制作操作与结尾交付；LibTV当前登录态保存/分享设置、不同接收者能见范围、复制与撤回、真实时间线编辑；Runway等登录态表现及本项目实际业务链。本轮没有绕过登录、访问限制或付费要求，没有向外部平台上传本项目数据。

后续学习应选一个有对白互动短剧、一个无对白氛围短片、一个商品广告，逐个记需求→选材→修改→声音字幕→输出与返工的证据。只有补到原页/逐字稿/画面才更新观察；没有证据的环节继续留空。这是进一步研究建议，不是已经做过三部片或安排后台任务。
