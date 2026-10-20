# 素材组织与关系标签生产复验

2026-09-21 13:58 根代理宣布 8089 发布完成后，以下四组生产复验全部通过。只操作新建验收项目与账户；没有真实模型调用。四个测试项目已归档，独立 editor 已禁用，浏览器已关闭。

| 证据 | 结论 |
| --- | --- |
| [素材组织完整主链](../evidence/asset-organization-production-2026-09-21T05-59-24-262Z/README.md) | 6 份真实素材的整理、集合、字段撤销、跨方案事件、390px、原回执只读恢复通过，五组原件/作品记录前后相同 |
| [真实 HTTP 冲突](../evidence/asset-organization-production-conflicts-2026-09-21T05-59-24-262Z/README.md) | 预览失效与同字段撤销冲突均实际返回 409，拒绝无部分写入 |
| [黄色状态与中文未知回执](../evidence/asset-organization-production-feedback-2026-09-21T05-59-24-262Z/README.md) | 最终浅黄底深色字实际对比度 7.4997:1；真实提交丢回包后显示中文事实提示、保留原身份、仅 GET 核验 |
| [关系标签 portal](../evidence/canvas-relations-production-portal-2026-09-21T05-59-24-262Z/README.md) | 5 档缩放 14 屏幕像素、卡片上方可读与点击穿透、只读关系定位和手机抽屉通过；图谱 SHA 不变 |

下方保留可重放的执行命令。正确性与视觉通过不代表 C08 性能门槛通过；此次没有运行性能基准。

## 1. HTTP 冲突状态

```powershell
node scripts/check-asset-organization-conflicts.mjs --origin http://127.0.0.1:8089 --login .local/deployment-login.json --out evidence/asset-organization-production-conflicts-<本次标识>
```

使用真实 PNG 和 PostgreSQL 写入，分别制造预览失效、同字段后续写入阻止撤销，精确断言 HTTP 409 与业务 code，并检查拒绝前后 metadata/history 完全一致。完成后归档测试项目。

## 2. 素材组织主链

```powershell
node scripts/e2e-asset-organization.mjs --origin http://127.0.0.1:8089 --login .local/deployment-login.json --out evidence/asset-organization-production-<本次标识>
```

完整运行已在 native 验证的 6 份真实素材主链：原件/作品五组记录保持、编号标签用途与素材集合、两个撤销场景、并发整批拒绝、390px 触控/焦点/横向溢出、跨方案 SSE、真实丢回包后的 viewer GET-only 回执恢复。原测试项目归档、独立 editor 禁用。

补充黄色状态及中文网络提示可执行独立短脚本：

```powershell
node scripts/e2e-asset-organization-feedback.mjs --origin http://127.0.0.1:8089 --login .local/deployment-login.json --out evidence/asset-organization-production-feedback-<本次标识>
```

## 3. 关系标签 portal

```powershell
node scripts/e2e-canvas-relations.mjs --origin http://127.0.0.1:8089 --login .local/deployment-login.json --out evidence/canvas-relations-production-portal-<本次标识>
```

保留原脚本算法与夹具：28%/84%/85%/86%/100% 选中邻接标签保持 14 屏幕像素；普通线保留真实方向；真实标签/卡片重叠处文字位于卡片之上、点击穿透；只读关系列表与本机未提交正文不受定位影响；缺失/未放置端点明确；390 Drawer 44px、Escape 焦点回归、最后一条记录可见；全图谱快照 SHA 前后相同、无写命令/模型调用。完成后归档测试项目。

## 证据归属

- 各轮必须使用新证据目录，保留脚本副本、结果 JSON 与原始浏览器截图。
- 原件图谱相等、回执 GET-only、实际 HTTP 409 与视觉亲审分别记录，不能互相替代。
- 脚本当前记录的本地源码 hash 只是工作区冻结核对；生产发布身份还必须由根代理提供部署 manifest / served bundle hash，不把本地 hash 冒充生产 bundle 身份。
- 三个浏览器脚本另通过 `served-bundle-evidence.mjs` 对本次真实加载的 `/assets/*.js` 响应计算 SHA256，存入 `servedBundles`，无需额外网络请求；部署后应据此对应根代理冻结发布的 manifest。
- 不在此正确性复验中运行性能基准；性能测量需另行安静窗口。
