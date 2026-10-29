# R-1029-01 通道网络检查、模型偏好与付款边界

本轮用户要求完成 `docs/audits/2026-10-29-fake-complete-audit.md` 所列功能。工作目录为独立 `fake-complete-20261029/orafo`，保留原工作树、主站和未提交审计稿；不操作共享服务、真实供应商或费用。

## 真实接入

- F-007 新增开发者会话专用 `GET /developer/models/channels/{channelID}/transport-check`。只对当前运行通道的配置端点建立 TCP/TLS、校验证书，不发送 HTTP 或钥匙。响应不含地址、密钥、原生网络错误。通道钥匙弹窗可直接检查并读取结果。网络可达不证明鉴权、报价、余额、模型支持或作品质量。
- F-016 原 `getServerComposerModels()` 实为 React `useSyncExternalStore` 的 SSR hydration 快照，恒空本身不是假服务端 API，已更名 `getComposerModelsServerSnapshot`。同时真实补齐跨设备偏好：沿 `/account/preferences`、原账号/工作室范围、原 revision CAS、草稿和 unknown 恢复客户端新增 `composerModels`。模型菜单选择只暂存，明确保存/读取账号偏好；丢回执只查询原保存，冲突时保留本机副本后明确选择服务器版本。旧无账号归属的 localStorage 字节保留，不自动导入账号。
- `144_account_composer_models.sql` 新增 `account_preferences.composer_models jsonb`，原CAS事务读取/更新同一行；需部署时由唯一维护人执行新迁移，不能只发布新Web。
- F-009/F-014 模型详情透传并展示实际 capability 的 `verification`。适配器能力不冒商业出片、价格或主站验收。
- F-010 现有界面已明确无支付配置时只能“保存待支付订单”，不发积分；服务端已有HMAC签名回调核销。用户明确当前无支付渠道，因此本轮不伪接支付。补齐前后端 checkout URL 拒绝 URL 用户信息和 fragment，只有 HTTPS 与足够长度签名密钥才标 paymentReady。
- F-011 本轮普通图片批次确认补充 2–4 张、已示总额上限、顺序、异常/取消/unknown停止、reload原批次说明。真实顺序调度由批次实现方接入，不能仅凭这段文字签收。

## 审计校正

- F-003 Hailuo 仅为通用图标匹配，不存在承诺可派发的海螺模型条目。现有 MiniMax 视频明确为 H3 四个ID；没有供应商原始依据，不能把图标当缺失独立Provider，也不声称 Hailuo 是 H3 别名。
- F-015 `creative-team-center` 已按服务器 persona/task/role/operation 的 `available` 和 `availabilityReason` 展示真实执行矩阵，runner也在 policy unavailable 时拒派。完整跨岗主站/商业品质仍按原任务单列。
- F-017 四套图标为存档资源；用户没有指定其中一套替换当前系统，本轮保留。
- F-018 旧 animation_designer 输出自然语言表演方案；V6 GraphicClip 是整幅图层栅格的淡入淡出，不能冒逐层动画。用户后续明确选择“画板分层关键帧动画，可预览并导出视频”，正在独立动画v1竖切实施；旧V6与角色动画合同保持。

## 已执行验证

- Web 定向 `account-controls/composer-picks/billing/model-management` 共4文件30测试通过，包含第二客户端读取原CAS保存模型偏好。
- 新模型菜单挂载前后类型检查均通过；加入独立决策工作台后的最终合包检查另记。
- 专用 owned PG 上 `TestAccountControlsPGPreferencesCASAndIsolation` 已真实通过，包括模型偏好持久读回、同体重放不写xmin、陈旧CAS拒绝及账号/工作室隔离。`TestNormalizeComposerModelPreferences`、迁移编号、TCP/TLS不发HTTP、未配置/未知通道/取消、HTTP开发者/令牌/查询边界、checkout及OpenAPI定向三包最终 exit0。
- Playwright 首轮缺 Chromium1248 可执行文件，未启动浏览器。使用已安装Chrome后旧2项通过；新增2项首红为 PowerShell 向 Python 管道的中文被替为问号，已逐行修复并扫描当前改动文件无三连问号。最终Chrome回归结果另记。
- 并行写价目时曾出现一次 `undefined: qwenTextQuote` 编译中间态；价目文件完成后上述Go回归已通过，未修改另一实现方的文件。

源码验证、Git交付、主站新迁移/页面发布、另一实体机器、真实供应商作品与用户视觉认可分别记录。

## 子切片最终回执

通道检查普通Chrome组件最终4/4通过，实际全局样式下1440/390两宽截图已逐张实看，路径 `.local/model-search-recovery-ui-visual/`，无本轮溢出或遮挡。模型偏好补充旧客户端兼容：省略新增 `composerModels` 保当前值，显式空对象才可按原CAS清除；`TestComposerPreferencesPGOlderClientPreservesNewModelChoices` 与原隔离/CAS、编号/normalize最终20.287s exit0。模型菜单使用原 `useAccountControls` 主动核当前账号范围并读取，不依赖先打开个人中心；保存/读取使用原窗口capture，未知不重派。SSR快照与账号范围分开，登录/暂停状态不读取旧无归属global模型选择。

包含统一工具目录后的Web定向5文件45测试通过，最新完整类型检查exit0。动画入口外层白名单首红已修，完整App三宽与失响/来源草稿回执由决策/UI代理写入其固定交接；本文件不把组件夹具、第二客户端合成与真实PG分层测试称为同一个主站会话。

## 新主线合并与收口复核

根集成合入10份后到主线提交时，模型管理保留最新dense表格、ToolbarSelect和移动筛选抽屉，恢复本切片TCP/TLS检查、验证范围以及决策工作台挂点，未回退到旧卡片布局。定向普通Chrome组件回归按实际表格/combobox更新寻址，原pending字节、禁编辑、CAS保存回执、精确POST次数与只GET检查断言保持；最终4/4、11.4s、exit0，1440/390两宽截图已逐张查看，证据 `.local/model-search-recovery-dense-final/`。第一次2项仅清除搜索按钮重复寻址失败保存在 `.local/model-search-recovery-dense-merged/`，另外2项网络检查当轮即通过。

独审还复现决策工作台在native WebLock等待期间注销后同账号重登，旧确认仍提交；失响后也会在替换会话发原任务GET。两个反例先红，修后runtime捕获generation贯穿原锁/POST/GET，视图与action锁按generation退役，9/9通过。动画与决策最终库合21/21通过。合后全类型首轮发现既有drama-rework-findings测试fixture不满足新完整DTO，由根集成补齐并重验；不把该首红冒成已经全类型通过。最终普通App、全类型/构建与整仓回执归根集成。

此处F-003图标调查结论保留来源时点；根后续独立新增Hailuo专用适配的实现与验证见根审计总汇，不能由图标或H3命名推导两者已经等价。
