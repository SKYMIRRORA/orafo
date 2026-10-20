# 协作现场与编辑占用评审

## 参考与取舍

- [Figma 多人协作设计](https://www.figma.com/blog/multiplayer-editing-in-figma/)：顶部成员入口、真实光标与选择、主动跟随及独立退出。
- [FigJam 工作界面](https://help.figma.com/hc/en-us/articles/15300412458647-Explore-FigJam-files)：协作动作保持在制作现场，按任务呈现。
- ORAFO 主规格 17.4 要求蒙版和复杂剪辑独占租约，因此本产品另外呈现持有人、申请、拒绝、让出、领取与所有者强制接管。

## 生成、自评与独立评审

使用内置 imagegen；完整提示词保存在 prompts/collaboration-*.txt。设计图不代表真实在线成员或后台验收结果。

1. [desktop-v1](generated/collaboration-desktop-v1.png) 通过布局自评及 api_domain 独立亲看。只采纳协作侧栏、占用提示、跟随条；背景 72 秒、波形和字幕均为概念，不直接写入项目。实施时同用户多窗口分开；占用有效与人员在线分别判断；非画布跟随只定位已提供的页面/对象，不能伪称同步播放头。
2. states-v1 出现异常透明背景，不通过。[states-v2](generated/collaboration-states-v2.png) 修复底色后通过自评。必须保留六种真实状态：持有人收到申请、请求等待、已让出待领取、所有者强制、断线待核验、编辑权变更。申请不代表领取，强制理由必填。
3. mobile-v1 的一人列表与顶部两人计数矛盾，撤权面板混在旧项目内容上，不通过。[mobile-v2](generated/collaboration-mobile-v2.png) 修正计数并分离撤权状态后通过自评。实际数据计数来自服务，断线显示上次收到，撤权清除协作内容。移动操作至少 44px。

## 实现约束

- presence、光标、相机不进入作品修订；成员姓名与角色来自已鉴权服务器。
- 服务器检查实际变更的占用，不依赖按钮。undo、merge 与 HTTP/MCP/Agent 入口同样受保护。
- 续期失败马上停止声称可编辑；草稿仍保留。租约恢复不能绕过基础版本 CAS。
- 请求有稳定 operationId；未确认回执只能核验同一请求，不能误称已接手或另建重复动作。
- 跟随主动开启，断线、对方离开、跨分支或本人操作退出；不抢正在编辑的输入。
- 实现与真实两浏览器验收分别追踪，不用图稿替代完成证据。

## 实现与验收

- [基础双成员验收](../evidence/collaboration/result.json)通过真实在线、占用、申请拒绝、让出领取、同窗口刷新、所有者有理由接管、断线重连和390px按钮边界检查。
- [高级双成员验收](../evidence/collaboration-advanced/result.json)通过主动相机跟随与退出、复制标签身份隔离、跨项目分支、真实提交后回执被丢的原操作重放、候选到达与蒙版CAS冲突、真实撤权与原账户草稿恢复。两轮均无页面JavaScript异常。
- [后端验收](../evidence/collaboration-backend/README.md)包含真实PostgreSQL并发竞争、过期与跨作用域拒绝、接管生命周期、undo/merge最终守卫及重启恢复。
- root与api_domain均亲看实际桌面/手机截图。已修复回执未确认仍显示可编辑、后次保存失败残留前次成功信息、初次离线未安装重连监听、草稿未分账户四个问题。旧未分账户草稿留在本机，不自动归属到另一个用户。
- 这一验收覆盖presence与时间线/蒙版编辑占用。文字CRDT共编、完整所有端设备事件矩阵仍须单独实现验收。
