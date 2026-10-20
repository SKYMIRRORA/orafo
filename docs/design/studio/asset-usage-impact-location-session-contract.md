# 精确位置只读会话提示条

2026-09-21。承接主影响清单图审；新提示条须 Root 亲看 `generated/asset-usage-impact-location-session-v1.png` 才可写控件。由 Entity 代理实现现有 App / Workbench / Timeline / useProject 接线，Canvas 代理只提供本合同与图稿，不编辑这些文件。

## 状态和授权

- 正在核对：读取指定 project/branch 的保存 snapshot，严格验证 actor/workspace、项目方案修订、AssetID/SHA/size、实体/Take/使用实例修订、时间参数；不先显示“已定位”。
- 已核验：窄提示条 `只读查看此位置`，项目/方案、实体名 + `片段 <短ID>` 或 `画布位置 <短ID>`。`位置已核验。保存草稿仍保留，本次不会自动提交或播放。` 此事实须 useProject 只读模式实际成立才显示。
- 只读 session 禁止自动 journal replay、presence/lease POST、媒体自动播放和业务写。既有修改控件禁用。新 GET-only 查看不隐含恢复编辑。
- `返回影响清单` 一直可用，恢复锚原件、来源项目与查看方案、请求页 cursor/page/digest 及选中行/滚动位置；不存敏感原文缓存。返回后重读同页核验；409回首查，不拼新旧页。
- `进入编辑` 是显式新意图。只对当前有效 canEdit、非归档、无 pending/unknown/conflict 的项目开放；进入前重核。不能因点击编辑暗中重放旧未知提交；旧 journal 保留并让既有恢复流程处理。viewer/归档显示可读说明，编辑按钮禁用。
- stale / missing / scope / invalid source：明确 `原位置未通过核验，未定位到其他对象`。只提供返回与重新读取，不能 fallback 其他对象/默认方案/其他 Take。403/404 访问拒绝清除内容，不保留受保护身份。
- 不提供只隐藏只读提示条的 X。关闭查看等于返回影响清单，避免提示消失但会话仍只读或暗变编辑。

## 布局

桌面插入现有页面顶级工作视图导航下方，参与正常布局，不覆盖时间线、画布或 Inspector。右侧两个至少44px按钮；窄屏按钮纵向，长项目/方案/ID换行，保留完整 aria 标签。图稿只批准此提示条及其归档/未知/过期状态，图中既有 timeline 的重采样文字、镜头示例不作为定位证据，也不复制新增原布局。真实目标文本必须与被定位对象匹配。

生成图的顶栏导出、导入等既有写按钮仍保留了参考图的外观，这是图像重绘局限；实施需按只读 session 禁写，不可按图恢复可编辑。截图内的播放三角表示停止状态，不授权自动播放。实体代理需实际测0业务写/0presence&lease POST/0journal重放，并通过原草稿保留、归档viewer、跨工作区/方案、失效目标、返回清单回页等真浏览器验收。

## 建议纯数据接口

使用 `workLocationTargetFromImpact(item, actor, crypto.randomUUID())` 严格映射。首片仅 Clip/Board 允许精确导航。提示条接受纯状态、已核验的label、onReturn、canEnterEdit、onEnterEdit、onRetry；不自行发命令或 lease。

返回信息候选 `{anchorAssetId, originProjectId, originBranchId, cursor, page, digest, selectedKey, scrollTop}` 并绑定 actor/workspace，由 Entity 最终接口为准。关闭/请求切换使旧异步响应失效。
