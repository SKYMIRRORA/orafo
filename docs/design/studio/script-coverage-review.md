# 结构化剧本与镜头覆盖评审

2026-09-16，当前阶段为有限功能实现与浏览器验收。详细证据边界见 ../evidence/script-coverage/README.md。

## 参考与合同

官方 Celtx 写作元素/人物对白/场次标题、StudioBinder 原文标镜/保存与同步/场号变更、Boords 新建分镜、Fountain 语法。具体链接、采用范围和领域边界见 [领域方案](../../studio/proposals/script-coverage-domain.md)。不把自动提取变成原文事实；保留旧稿；不隐式采用素材或改剪辑。

## 已生成与自评

| 页面 | 当前图 | 提示词 | 自评 |
|---|---|---|---|
| 分块编辑 | [桌面 v3](generated/script-structured-desktop-v3.png) | [prompt](prompts/script-structured-desktop-v3.txt) | 通过有限布局评审。纯文本首版删除 B/I；未保存稿不能建立持久覆盖依据，保存按钮保留。场次、块、人物引用不靠显示序号。 |
| 覆盖矩阵与补镜 | [桌面 v2](generated/script-coverage-desktop-v2.png) | [prompt](prompts/script-coverage-desktop-v2.txt) | 通过有限布局评审。三项状态独立，补镜只是可编辑提案；明确新增镜头及关联，不改已有镜头/Take/Clip。 |
| 390 手机 | [手机 v2](generated/script-coverage-mobile-v2.png) | [prompt](prompts/script-coverage-mobile-v2.txt) | 已亲看。分块与覆盖分别单列，无宽矩阵挤压；计划用中性色，确认才有强调色。未保存覆盖按钮禁用。 |
| 异常控件 | [状态 v2](generated/script-coverage-states-v2.png) | [prompt](prompts/script-coverage-states-v2.txt) | 已亲看。原文不分类、CAS冲突、断链、Take变化、未知回执、离线/只读分开。实施时离线文案统一“草稿仅存本机；联网后先核对原基线”，不得自动同步提交。 |

## 淘汰与修正

- 分块 v1/覆盖 v1 把原文扩写成离开、特写要求；改为真实原句与明确人工提案。
- 分块 v2 保留 B/I 且未保存可建覆盖；v3 删除并禁用，避免虚假格式和漂移锚点。
- 手机 v1 的计划状态像确认绿标；v2 修正为中性色。
- 异常 v1 把未知回执写成已提交，且虚构 Take 文件名/日期；v2 仅展示当前已知事实。

## 独立评审

根代理于 2026-09-16 亲看分块桌面 v2 与覆盖桌面 v2，有限批准布局。条件：原文引用固定 sourceRevision/blockUUID；人工确认固定具体 Take；Take 或相关原文变化转待复核；补镜必须明确编辑/确认；保存剧本不改变 Clip/采用；纯文本不能保留 B/I。

根代理于 2026-09-16 当前亲看桌面 v3、手机 v2、异常 v2，有限范围批准。手机覆盖卡优先主动作，390 全文自然换行，底栏不遮最后内容；离线不自动重基或提交。图中计数仅为设计示例，实现必须绑定真实服务器状态。实际代码、持久化、端到端截图及未覆盖范围将在验收后另记。


## 当前实现复核

2026-09-16 亲看 evidence/script-coverage 中桌面 1440/1920、覆盖/提案、390 剧本/覆盖/页脚/离线/待复核、未知回执/CAS、读取失败/采用变化/断链及只读历史截图。手机初轮页脚挤压未通过，已修复并重跑几何断言。8 组实际浏览器流程及 4 组 PG/纯域测试通过，0 page errors；typecheck 和普通 Go suite 通过。

正式代码使用纯文本结构块，无 B/I 假功能。未保存稿不能建立覆盖依据。素材加载失败时人工确认按钮禁用。只读可读固定历史/回执但不能发写命令。当前仅完成手动结构/覆盖/单镜提案子集，PF07.1、PF07.3 保持 partial；直接文件导入、修订逐块匹配、批量自动拆镜、显式拆分合并、usage 范围和跨项目历史审计 UI 尚未完成。

## 最终生产补验

根代理于2026-09-16亲看原生 `desktop-script-1440`、`desktop-coverage-confirmed`、`mobile-footer`，批准上述有限实现。随后 Docker 8089 完成独立隔离项目的最后锚点检查，见 [生产证据](../evidence/script-production/README.md)。实际键盘 Unicode 选段固定 sourceScriptId/sourceBranchId/整块与选段 SHA，显示场号不移锚；改稿后旧引用待复核；新分支的新脚本仍从原命名空间读取引用时完整原文。真实 reviewer 的390历史和回执读取通过，写入403。全部夹具归档、临时reviewer禁用，0页面错误。没有模型调用或用户/示例数据修改。

本代理已亲看生产 `desktop-stable-script.png`、`desktop-fixed-source-history.png`、`mobile-readonly-fork-history.png`，正常已保存、当前原文/旧原文和只读手机布局通过有限自评。首轮桌面截图仍在保存进行中，测试补充等待已保存后重跑；该进行中图作为时机问题记录保留。根代理随后于2026-09-16亲看三图，独立有限批准：旧`🙂交钥匙`引用与当前新原文区分清楚，390只读可读历史、写入禁用，桌面/手机没有遮挡。
