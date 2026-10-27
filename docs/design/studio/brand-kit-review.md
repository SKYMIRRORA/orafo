# 品牌母版包设计评审

2026-09-16。PF06.1 及 PF06.5 必要版本选择子集已实施并完成下述原生实测。需求仍是 partial；完整 Canon、自动规则诊断和品牌发布平台等未覆盖功能不据此签收。

## 规格与现状

领域及文件计划见[brand-kit-contract.md](../../studio/brand-kit-contract.md)。已精读主规格M1–M6/4.6–4.10/27.6/PF11.2和三份深设计的品牌权威、Canon引用、确定性合成与局部影响条款。研究时没有 BrandKit/Canon 实体；当前 BrandKitRevision 已作为本切片权威源，普通图层或 Memory 不自动升级为品牌真源。

## 官方参考

- [Frontify Logo Library](https://help.frontify.com/en/articles/2730760-getting-started-with-the-logo-library)：原件格式、变体关联、背景预览、元信息与下载入口分开；以明确动作管理素材。亲看该官方文章两张截图：[库布局](references/frontify-logo-grid.png)、[原件与变体卡片操作](references/frontify-logo-properties.png)。借鉴信息结构，不复刻商标或把其授权功能算作ORAFO实现。浏览器连接受请求头策略读取错误阻挡，改为读取公开官方文章及其原文链接截图，没有登录他人服务。
- [Brandpad 官方自身规范](https://brandpad.io/brandpad/)：明确标识正反色、按标识比例的留白、数字与印刷最小尺寸、字体和口吻分章。其26px/9mm是其自有品牌规则，不复制为ORAFO默认。ORAFO v1采用明确的完整原件画框比例，复杂字母特征测量另行设计。

## 内置 imagegen 与逐图自评

全部通过内置imagegen生成，保留原图并复制到generated，提示词在prompts。未调用用户供应商模型，示例Logo不是权威品牌原件，也不拿各稿不同图形证明资产一致性。

| 图稿 | 亲看结论 | 实施条件与差异 |
|---|---|---|
| [desktop-v1](generated/brand-kit-desktop-v1.png) | 退回修改 | SHA误写SHA-1、遗漏添加原件、草稿与发布版制作动作混放。保留历史，不作为定稿。 |
| [desktop-v2](generated/brand-kit-desktop-v2.png) | 有限布局通过，root已于2026-09-16独立亲看，有条件批准 | 新版草稿/当前项目固定v1分开、SHA256与添加原件清楚，草稿不可制作。顶栏重复“基于v1”可只留一处。上方发布在本机未保存时必须先明确保存/绑定草稿hash或禁用，不能默默发布旧服务器内容；UI实施将用发布前核对。源文件/尺寸/字节/hash都取服务器。规则编辑字段沿controls-v2，不照抄静态文字当输入。 |
| [controls-v1](generated/brand-kit-controls-v1.png) | 退回修改 | 假自动保存、未安装字体显示样张、非法HEX仍可保存、凭空字数限额。 |
| [controls-v2](generated/brand-kit-controls-v2.png) | 有限布局通过，root已于2026-09-16独立亲看，有条件批准 | 明确本机未提交，未安装字体无字形预览，非法色值禁存并保留输入；相对完整画框高度与印刷仅记录清楚。图中原件预览外框不拿作像素测量真值，真实框由原件坐标计算。口吻例句的勾/叉只是推荐/避免类型，不代表审核完成。 |
| [mobile-v1](generated/brand-kit-mobile-v1.png) | 退回修改 | 双列过密、已发布版本与草稿保存混放、生成器擅加EPS格式支持。 |
| [mobile-v2](generated/brand-kit-mobile-v2.png) | 有限布局通过，root已于2026-09-16独立亲看，有条件批准 | 单列读取固定v1、查看v2影响、原件/规则/加入设计/编辑草稿分开，无伪保存已发布版本。图像分辨率不是390实际浏览器证据；落实需44px、字号/换行/焦点/底栏实际测试。下载应次于加入图层的主动作，实施用次级按钮。非当前项目角色不显示可写入口。 |
| [states-v1](generated/brand-kit-states-v1.png) | 修订 | 项目逐个升级语义正确，但橙色主动作、字体安装暗示和示例日期需去掉。 |
| [states-v2](generated/brand-kit-states-v2.png) | 有限布局通过，文字两处需修正，root已于2026-09-16独立亲看，有条件批准 | teal主动作、无假安装/日期；升级只改项目基线、两个旧层仍v1。生成器把“缺可合成变体”错放到右下加载卡：实施01标题用“缺可合成变体”，右下恢复“正在读取版本”。GET查询可中止/重开，不显示“关闭不取消读取”的后台任务承诺，改为“重新打开可再查询”。unknown只有GET核验，404不证明未送达；只读不POST。 |
| [placement-v1](generated/brand-kit-placement-v1.png) | 有限布局通过，控件条件修正，root已于2026-09-16独立亲看，有条件批准 | 目标设计/冻结来源/位置尺寸/留白/最小尺寸、固定版本变更阻止、发布核对有具体入口。图中比例/位置仅概念，不用示例图片像素冒充真实1:1合成。1200×480缩到240×96，25%高度留白=24输出px，应实算。保持比例/颜色/100%透明度是固定约束，实施以只读说明展示，不能用可取消checkbox绕过。无未保存草稿时才发布，说明限额从实际能力取。 |

## 真实数据和版本边界

- 工作区目录与 source/target 项目访问采用当前实际 workspace 成员角色；未声称逐客户或私有项目 ACL。BrandKit版本来源与目标项目映射必须可追溯，文件复用现Asset/S3，不在包表藏第二份文件。
- 已发布不可改，草稿与发布分开；发布不是客户批准或合法授权。项目Pin固定revisionId+hash，新版不改旧项目、图层、Take、Clip和交付包。升级需要受影响目标当前revision和digest重核。
- 精确图层用受检PNG原件、原alpha和固定SHA；SVG原件可保存下载但无PNG变体不能合成。缺失字体只有引用，不自动回退。品牌背景生成与原件叠加分别记录。
- 留白为原件完整画框高度比例，不擅自裁透明边或猜标识字母高度；数字最小尺寸按输出像素，印刷字段仅记录。检查画布与明确图层矩形，不能证明照片内部无遮挡。
- 有链接的只读、离线、unknown、CAS、原件已存但草稿未提交与源归档阻止新采用现已实测；其它组合仍待验。

## 当前独立审批（2026-09-16）

root已逐图独立亲看五张最终稿（desktop-v2、controls-v2、mobile-v2、states-v2、placement-v1），批准按本表条件实施。批准范围为这些布局和控件；真实PG/浏览器/PNG证据另行补验，不提前声明实现全部通过。后续若增加非这些图覆盖的交互，如复杂替换、跨包复制或字体安装，应先补图审，不假装沿用批准。

## 实施与实际页面复审（2026-09-16）

[证据说明](../evidence/brand-kits/README.md)区分17组真实浏览器、真实PG/HTTP、像素fixture和生成图，不混同证据类型。

| 实际截图 | 亲看与批准范围 |
|---|---|
| desktop-pinned-logo / desktop-placement / desktop-upgrade-impact / mobile-rules-and-primary-action | 开发代理亲看；root 2026-09-16 独立亲看并有限通过。固定版本/尺寸/SHA来自同一355B PNG；约束不可取消，手机主动作44px，下载次级；升级保留旧层和另项目v1。 |
| supplemental/mobile-placement-error / desktop-cas-both-versions | 开发代理亲看；root 2026-09-16 独立通过。错误留在放置弹窗中，CAS当前/服务器分开而不自动合并。 |
| supplemental/mobile-font-reference / mobile-invalid-color / mobile-readonly / upload/mobile-upload-recovered-draft | 开发代理亲看，字段完整可读、真实禁用与明确原件/草稿双状态。未安装字体无伪样张。 |
| local-drafts/desktop-foreign-receipt-preserves-draft / desktop-same-kit-receipt-preserves-cas-base / mobile-brand-draft-library | 三张均由开发代理亲看，通过；复用先获root批准的local-drafts-concurrency-v1。新提交本机metadata未发server，另一页GET保留当前完整正文和CAS基线。root 于2026-09-16本轮独立复核后两张并通过；未将此批准扩为所有双标签状态。 |

2026-09-16 20:46 +08:00 记录本轮 root 独审回报：`local-drafts/desktop-same-kit-receipt-preserves-cas-base` 与 `local-drafts/mobile-brand-draft-library` 的当前实拍有限通过。审批针对 P1 修复后的真实页面；不是旧共享草稿实现的追认，也不是尚未执行的 Docker 正式验收。

实际复审修正了浅灰只读文字、弹窗长SHA溢出、390色彩移除按钮裁切、字体引用半宽字段、CAS原始JSON不易读、SVG缺变体假预览框。随后 root 代码审发现共享草稿/回执清稿 P1，已用独立表单 journal、navigator.locks 和精确回执绑定修复；原13组重跑通过，新增双标签4组通过，损坏记录原bytes保留。

原始设计的状态文字已按条件修正。GET读取关闭后可重新读，不暗示持久后台任务。自动后台上传未承诺；关闭仅暂停本窗口传输，已提交服务端校验继续。精确合成不包括SVG直接渲染、字体安装、照片内部遮挡、自动对比度或印刷色彩。全104工作面/所有状态仍未完成。
