# 10-29 假完成审计的逐项实施与停点

2026-10-29，Asia/Singapore，承接 R-1029-01。用户要求把[原审计](2026-10-29-fake-complete-audit.md)所列功能开发完整。本文件保存当前实施结论，原审计仍是 `6ecbbf1a` 时点的只读发现，不回写原结论、编号或计数。

原审计共23项，保留 F-001 至 F-024 且没有 F-008 的编号。下面不强凑“假完成全部清零”：实际缺口、已有能力被误归为缺口、外部条件和原产品边界分别据实说明。这里的“已接”指本轮源码或隔离验证范围，不代替需求台账的五档进度，不表示主站已运行相同版本。

本轮总范围、用户关于“暂无支付渠道”及“同一批次先确认总额上限后运行”的补充，见[根任务固定交接](../handoffs/R-1029-01-fake-complete-development.md)。Git提交、主线交付、实际部署与另一实体机器接收，均由根最终补入真实回执，本文不预填 SHA 或“全部上线”。

| 编号 | 现行结论 | 本轮实现或复核依据 | 仍停着的边界 |
| --- | --- | --- | --- |
| F-001 | **部分完成**：派发前选轨已接，HTTP之后自动跨轨 failover 未开放。 | 完整主轨保持优先；缺少完整主轨时，在报价、模型准入、原 Run/Attempt/Meter之前固定一个完整同模型副轨。原副账号回执可按精确配置指纹只读恢复。[双轨回执](../handoffs/R-1029-audit-dual-billing-implementation.md)有真实loopback与重启GET测试。 | 没有把 `runBillingFailover` 的自动第二次POST接进生产。已经发送、断线、401/429/5xx或坏输出均不自动换账号重发。完整自动failover仍需每次独立持久派发身份、报价/Meter及崩溃恢复合同，不能标为全部完成。 |
| F-002 | 五款千问文字模型已接实际文字端点。 | `qwen3.8-max`、`qwen3.8-flash`、`qwen3.7-max`、`qwen3.7-plus`、`qwen3.6-flash` 可匹配 `text.generate`；复用OpenAI兼容文字链，按实际千问wire处理token参数与思考控制，保MiniMax旧行为。已接公开定版价目、目录和钥匙槽。[供应商集成](../studio/provider-integrations.md)、[根交接](../handoffs/R-1029-01-fake-complete-development.md)。 | 配置了哪一款通道才让对应模型就绪，不表示五款同时在线。当前主站配置、地区/账户匹配、真实千问商业输出及实体另一机仍另验。 |
| F-003 | 新增真实海螺v1适配，图标已不再是唯一实现。 | `minimax-hailuo` 独立于原H3 v2，接原task查询与原file取回/下载；支持 `MiniMax-Hailuo-2.3`、`MiniMax-Hailuo-02`、`MiniMax-Hailuo-2.3-Fast`，接目录、报价及Web实际控制。根已报告gateway/pricelist检查通过；见[协议、价目和来源](../studio/provider-integrations.md)。 | 原图标存在本身并非派发承诺。新源码不把H3改名为海螺；Fast首帧与实际时长/分辨率限制保持。本轮真实海螺供应商请求为0，未验商业出片或自动切换共享视频配置。 |
| F-004 | 独立决策Runtime与普通页面已接完整链。 | 模型详情提供实际工程、结构化材料/问题、明确报价与确认，进入独立单步原Run/Attempt、真实Store Meter、冻结配置/价格、答案与原ID恢复。默认off、缺明确价格拒发，旧canvas/drama/collaboration/Council辅助函数不暗加请求。SDK、真实PG六场、OpenAPI、普通App与重载验证见[决策回执](../handoffs/R-1029-audit-decisions-implementation.md)。 | 没有填写或启用真实决策价目；正式通道/价格、主站部署与商业答案品质仍需对应条件。协议能力或页面存在不自动授权新收费，也不开放旧自动编排里的额外决策。 |
| F-005 | 副钥参与派发前真实选轨和原账号回执恢复。 | 钥匙保存与Reload不再只登记副钥。保原主槽端点/模型模板，拒绝不同模型、不完整配置及不兼容key/host；主钥恢复后不会误用副轨端点。目录掩码不泄露secret。[双轨回执](../handoffs/R-1029-audit-dual-billing-implementation.md)。 | 这是前置选择能力；没有据此承诺HTTP失败后自动用第二把钥匙重POST，后者仍是F-001停点。 |
| F-006 | 多轨目录与实际前置选轨对齐。 | `billingModes`只列当前同模型合法轨，`activeBilling`对应本次实际选择；实际副轨、热更与错账号拒绝均有测试。[双轨回执](../handoffs/R-1029-audit-dual-billing-implementation.md)、[UI回执](../handoffs/R-1029-audit-ui-implementation.md)。 | 计费前缀/选中轨不是供应商账单、已结算金额或自动重发授权，仍不能把“双计费”读成完整HTTP failover。 |
| F-007 | 通道钥匙页已有独立、无费用的传输检查。 | 开发者会话专用 `GET /developer/models/channels/{channelID}/transport-check` 对当前端点检查TCP/TLS与证书；不发HTTP、不带钥匙、不回传地址/原始网络错误。真实弹窗与权限边界已验。[UI回执](../handoffs/R-1029-audit-ui-implementation.md)。 | **只证明传输可达**，不能冒鉴权、余额、报价、模型支持或出片成功，不把检查按钮叫成商业连通验收。 |
| F-009 | 适配器与商业出片证据已明确分列。 | 模型详情透传实际capability `verification`，显示“适配器已实现、真实供应商执行和作品质量另验”。Wan/Seedance/Vidu协议与只读查询范围沿[供应商集成](../studio/provider-integrations.md)与[UI回执](../handoffs/R-1029-audit-ui-implementation.md)。 | 本轮未取得这些供应商的新商业出片。缺价的Vidu/Wan Prime等仍拒发，不能靠Ready或夹具通过签商业可用。 |
| F-010 | 已完善付款配置边界，真实收款仍有明确外部阻碍。 | 用户明确当前没有支付渠道。保现有订单、HMAC签名回调核销与无配置时“保存待支付订单、不发积分”；前后端checkout URL拒绝用户信息/fragment，仅HTTPS及足够长度签名密钥才报paymentReady。[UI回执](../handoffs/R-1029-audit-ui-implementation.md)。 | 暂无实际商户/渠道，无法完成真实付款和核销验收。本轮不伪造已支付订单、到账或渠道，不把配置校验当真实支付链完成。 |
| F-011 | 已完成先确认总额的有限顺序图片批次。 | 用户选择同一批次先确认总额后运行。新普通同卡2–4张使用 `sequential-v1`，策略进入原请求摘要；沿原batch/Run/Attempt、逐项Meter和原上限执行。前序未知、失败、暂停、取消或撤权时停止未派发后序，恢复只查原身份。[顺序批次回执](../handoffs/R-1029-audit-sequential-batch-implementation.md)。 | 不等于全局跨卡/跨模态无限自动生成；没有隐含追加批次、自动采用或unknown重派。旧批次保持原语义，主站与商业品质另验。 |
| F-012 | 资料占位与真实可派发模型已分清。 | Lib/General图片行保留资料用途，显式标资料占位；没有端点就不进入实际可派发选择，不凭名字变成Ready。[根交接](../handoffs/R-1029-01-fake-complete-development.md)及当前模型目录。 | 未为没有协议/供应商来源的占位名称虚造适配器或价格。它们仍不代表可发送模型。 |
| F-013 | 按原回执采集真实媒体秒数，并区分项目范围。 | 归原Run/operation写实际媒体回执秒数；`projectMeasurements`按本项目采集范围展示，避免别的项目有回执便误标本项目为reported。[根交接](../handoffs/R-1029-01-fake-complete-development.md)、当前usage实现与回归。 | 供应商没有真实时长回执时仍为 `not_collected`，不拿请求秒数、计划时长或0补实测。测量口径与积分账本仍是不同对象。 |
| F-014 | `asr-1.0` 已接实际裁切上界报价与原账本链。 | 本轮按公开2.50元/小时固化版本化ASR价目，使用实际固定裁切音频的时长向上取整秒报价；真实隔离PG/裁切/重复读取只一次识别已验。[供应商集成与价目来源](../studio/provider-integrations.md)、[根交接](../handoffs/R-1029-01-fake-complete-development.md)。 | 此价目不自动覆盖其它ASR或缺价的千问浏览器听写，不据此更改旧Run原冻结或声称新的真实商业识别验收。 |
| F-015 | 校正审计理解：已有按岗位/任务/操作显示的执行矩阵。 | `creative-team-center` 依服务器 `available/availabilityReason` 呈现，runner对不可用policy拒派。本轮复核此既有实现，没有把它当新开发成果。[UI审计校正](../handoffs/R-1029-audit-ui-implementation.md)。 | 36岗目录齐全不等于36岗主站商业全验；完整专业跨岗、制作记忆与导演采用等沿原任务实际回执分别验，未自动升级。 |
| F-016 | 真正补齐账号范围的模型偏好CAS与第二客户端读取。 | 恒空函数原是React SSR hydration快照，已按实际作用更名；跨设备偏好另接 `/account/preferences` 与 `144_account_composer_models.sql`。模型菜单主动初始化账号范围，明确保存/读取、revision CAS、失响只核原保存；旧客户端省略新字段保原值，空对象才明确清除。[UI回执](../handoffs/R-1029-audit-ui-implementation.md)。 | 已验第二客户端及真实PG，不冒另一实体机器已ACK。新SQL/API/Web须兼容发布；旧无归属global localStorage字节保留而不自动导入账号。 |
| F-017 | 下载资源存档，不是一个缺失功能按钮。 | 四套图标作为资源库保留。没有用户选定其中一套替换当前系统，本轮不为消除“未使用”字样强行换皮。[UI审计校正](../handoffs/R-1029-audit-ui-implementation.md)。 | 没有宣称已换新图标，也不删除资源。未来明确的图标方案选择是独立视觉采用决定。 |
| F-018 | 已新增真实画板分层关键帧动画竖切，后到组合反例已修验。 | 专用工具读取服务端完整Design原版本/digest，逐层线性位置/旋转/透明度预览；冻结后明确execute，经实际固定Canvas/FFmpeg/FFprobe、quota→project→CAS发布未selected候选。真实HTTP/PG/MP4、取消与busy原ID重确认见[后端回执](../handoffs/R-1029-audit-layer-animation.md)。合后v2同一冻结包普通App8/8通过：三宽/真实播放器、失响/reload/换版保稿、held执行中取消和晚到状态、viewer/404、原图403即时清除/明确重读、busy只准再次明确确认；原取消/403/busy首红保留，见[UI回执](../handoffs/R-1029-audit-layer-animation-ui.md)。 | 仅画板逐层动画，不冒角色骨骼或自动口型；UGC商业口型品质仍未验。新145迁移和实际固定运行包须兼容发布。来源阶段实际Canvas导出、浏览器合成媒体与用户作品品质分别记录，不把隔离绿色升级为主站商业全验。 |
| F-019 | 千问文字已复用通用文字通道，钥匙槽按实际供应商识别前缀与计费。 | 五款模型的目录、通道配置、钥匙保存/Reload及公开定版报价与F-002同一真实文字链对齐，按当前配置匹配对应模型；[供应商集成](../studio/provider-integrations.md)、[UI回执](../handoffs/R-1029-audit-ui-implementation.md)记录端点及实际控制。 | 有钥匙槽不代表鉴权或商业输出已验，缺配置模型仍不可派发。地区/账户与正式通道须匹配，真实供应商请求和主站部署另验。 |
| F-020 | 保持原产品边界。 | 模型管理不展示或编辑单价金额；价目、报价与原确认仍沿现有独立入口。 | 不因本轮加适配器而把模型台变成价格管理台，缺价仍拒发。 |
| F-021 | 保持模型台职责，补齐通道传输检查。 | 模型台资料编辑与通道钥匙检查分开；新增检查的真实含义见F-007。 | 不将“网络可达”升级为鉴权/收费/作品验收。 |
| F-022 | 保持会员有效期内不立刻换档的决定。 | 到期后档位预约沿原业务，未改现有会员、原订单或权益。 | 没有把支付接入变成即刻换档授权；真实支付条件仍见F-010。 |
| F-023 | 保持不安装第三方插件的决定。 | 仍为内置连接/目录与个人启用偏好，不安装外部第三方插件。 | 目录条目、安装资源或偏好记录不代表任意第三方执行权限。 |
| F-024 | 保留unknown、原ID恢复和CAS闸门。 | 丢POST结果后只GET原身份；明确版本冲突、撤权、暂停或回执缺失不自动再派发。不把“暂未确认”改成失败或未起跑。 | 这些是正确的保护状态，不作为“未完成功能”拆掉；供应商原始可信回执与人工决定仍有各自责任。 |

## 价目与协议来源

千问本轮固化价目采用[阿里云公开标准价目](https://help.aliyun.com/en/model-studio/model-pricing)，文字协议采用[OpenAI兼容Chat文档](https://help.aliyun.com/en/model-studio/compatibility-of-openai-with-dashscope)。文档按地区/部署范围区分价格与钥匙；本轮实现范围与实际配置匹配仍须核对。它们是本轮版本化报价来源，不是供应商真实扣款账单，也不把限时优惠、缓存折扣或未配置模型自动套入原Run。

海螺v1、ASR与原H3 v2的来源、模型/尺寸/时长限制、固化价目版本分别列在[供应商集成说明](../studio/provider-integrations.md)。新价目不回写旧M3或原任务已经冻结的金额，本轮供应商商业请求不因写此文件增加。

## 验证、交付与下一关

各切片的原红例、实际测试命令、结果和仍未验部分，统一见[根交接](../handoffs/R-1029-01-fake-complete-development.md)、[双轨](../handoffs/R-1029-audit-dual-billing-implementation.md)、[顺序批次](../handoffs/R-1029-audit-sequential-batch-implementation.md)、[通道/偏好/付款UI](../handoffs/R-1029-audit-ui-implementation.md)、[独立决策](../handoffs/R-1029-audit-decisions-implementation.md)、[分层动画后端](../handoffs/R-1029-audit-layer-animation.md)、[分层动画普通页面](../handoffs/R-1029-audit-layer-animation-ui.md)。来源测试不拼成一个不存在的主站商业全链。

合后v2包决策2/2与动画8/8通过，决策dense样式32px首红和动画旧取消/403/busy首红均保留，10份相关生产源SHA前后不变。后到主线的技能式模型/团队胶囊已正常合入，2885模块新包的模型4/4与决策2/2另行复验通过；动画组件及父源未变，沿原8项来源，不冒本次重跑。具体来源与时长见上述UI回执。它们是源码与隔离普通App证明，不代替实际主站和商业作品。

正式contracts/catalog与文档投影检查已通过；源码已随D `b5eaef1c67acf8acc40403412c58dc6acb2dd22d` 正常推送GitHub主线与任务分支，双ref精确回读一致，具体收据在根交接。完整C最终Web5158通过、3原条件跳过，类型与2885模块构建通过；CLI390通过、4原条件跳过，后端/PG/MP4仍保持各自原来源。实际兼容部署与另一实体接收尚未完成。当前明确未关闭的是F-001的HTTP后自动failover、F-010真实支付外部渠道及真实供应商/商业作品品质。任何一项只有来源阶段绿色时，不把它升级成全部完成。
