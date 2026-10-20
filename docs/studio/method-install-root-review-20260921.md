# 037方法安装：根审与候选隔离

本文件记录2026-09-21的独立源码审查。下面的候选隔离过程按当时状态保留；最新状态为17:07已发布037及固定方法前端，详见 `../evidence/production-release-method-installs-20260921/README.md`。

## 17:07发布后补验

17:36:28增量已发布，包含未dispatch清理和Root文字失败回执修复，入口 `index-CsOtHJtR.js`。独立完整回归390PASS/6SKIP，最后解析增量30PASS/0SKIP；生产健康、保护项目、挂载/私有配置及旧页不停机升级核验通过。下面“尚未包含17:07镜像”仍是对旧镜像的准确说明，新镜像见 `../evidence/production-release-collections-receipts-20260921/README.md`。

生产管理流程通过，Root已亲看截图。一次真实MiniMax-M3方法试用只有1次Attempt，返回OUTPUT_EMPTY、0候选、未自动重试。原响应元数据已被旧解析器丢弃，确切停止原因和用量未知，不能推断256tokens是实际失败原因。

原先“await失效一律保留身份”的要求过严。若当前仍活跃的控制流能证明尚未进入POST，可以在原key的WebLock下仅清理自己的同actor/workspace/project/ID记录，并保留表单输入；进入POST之后、响应不确定或重载后无法证明阶段时，仍仅GET原身份，不自动重发。4文件修复在 `evidence/skill-install-unsent-fix/result.json` 与 `evidence/skill-install-auth-boundary/result.json` 通过真实锁、session延迟、归档、另一tab身份替换及真实已接纳丢响应测试。Root已审源码与两张归档后表单实图。此增量尚未包含在17:07生产镜像。

## 已提出并跟进的边界

| 项目 | 审查发现 | 必须达到的结果 | 当前证据范围 |
| --- | --- | --- | --- |
| 同身份并发添加 | 两个command都在source锁前读到install不存在；第二个INSERT无写入后仍可能UPDATE首个结果。 | 只有一笔新添加获接纳；不同command即使共用InstallID也不能覆盖胜者。 | 子代理已改用INSERT RowsAffected并报告真实PG同/不同版本竞争通过；待冻结候选独立重验。 |
| 配置路由指纹 | 删除全部query会漏掉api-version或deployment变化。 | 明确非凭据路由入指纹，认证轮换不改变选择；未知参数阻塞核对。 | 已读改后代码与gateway测试，路径/模型/协议/query/deployment及认证轮换测试已报告通过。 |
| 旧制作隐式继续 | 仅“不新增outbox”不能阻止原Queued/Running工作流在补绑后派发。 | 仅稳定WaitingInput/Paused且无待应用控制/输入时绑定；原budget/state/control/createdAt/outbox保持，继续是另一项明确操作。 | 子代理已收紧状态，正在补明确继续及真实HTTP入口验证。 |
| await后的失效作用域 | UI在等待WebLock、session后沿用旧readOnly/作用域/输入；切项目或归档仍可能追加POST。 | 每次await后、POST前检查mounted/generation/live scope/输入/权限；失效保留原提交身份，仅GET核验。 | 已要求真实锁等待→归档/切作用域/卸载→释放的测试；尚未验收。 |
| 本机提交记录 | journal读取只验证字段存在而未比对期望project。 | actor/workspace/project/path/body身份完整匹配；晚到旧回执不清新pending。 | 已要求修正及针对性测试；尚未验收。 |

上述测试使用本机模拟供应商，不能据此宣称外部模型接口或创意质量已经验证。

## 独立冻结与实际结果

1. 初次冻结 `.local/backend-build-2026-09-21T08-23-27-725Z` 为v24的319文件加明确22文件叠加，共333文件。Root核对冻结SHA并独立跑完整后端回归，`evidence/backend-snapshot-2026-09-21T08-27-46-061Z/result.json`：364项（含子测试）PASS、0FAIL、6SKIP。跳过的是外部对象存储/大上传/JPEG方向等6项，不能称全部外部路径验证。
2. 补旧制作列表分页后，Root核对4文件delta SHA，使用333 base独立生成OpenAPI并冻结为 `.local/backend-build-2026-09-21T08-43-41-958Z`，335文件。仅此源码编译API/worker `method-install-final-v26`。`evidence/backend-snapshot-2026-09-21T08-44-01-969Z/result.json`：最后legacy分页/OpenAPI定向20PASS、0FAIL、0SKIP；未重复无关全套。
3. 真实Chrome、Go API、PG、Temporal在独立schema/namespace通过；证据 `evidence/skill-install-live/e7a1ed29a559/result.json`。3次明确loopback请求分别验证旧V1、旧Run显式绑定后单独resume的V1、新V1.1。归档/卸载/切scope期间WebLock等待后无追加POST；另一真实tab写新intent时，旧GET结果不清新storage/UI、不触发旧onAccepted。fixture已归档，owned进程关闭。
4. Root已亲看该轮desktop enabled/upgrade/dependency与mobile enable/legacy/unknown六张实图。手机长弹窗确认区和44px目标补验进行中，前端未冻结；037未迁移到共享native或8089。

## 冻结候选不混入并行功能

素材集合管理正在修改data/httpapi，037正在修改harness/gateway。直接复制整个工作目录会混入尚未验收的集合代码。现有 `scripts/snapshot-backend-build.mjs` 增加显式叠加模式：

```powershell
node scripts/snapshot-backend-build.mjs --base=.local/backend-build-2026-09-21T06-44-04-731Z --include=.local/method-install-reviewed-files.json --check-only
node scripts/snapshot-backend-build.mjs --base=.local/backend-build-2026-09-21T06-44-04-731Z --include=.local/method-install-reviewed-files.json
```

include必须是准确的backend相对文件名JSON数组，不支持通配或删除。清单由功能代理完成代码后提供并经Root核对；这里的示例清单尚未创建。冻结前验证base全部SHA、显式来源路径与读取过程中未变化的文件。新manifest记录base SHA、include SHA及所有叠加路径。`--check-only`不会写候选或改变current指针。

脚本3项行为测试已通过：显式路径校验且current指针不变；拒绝凭据路径/穿越/重复/通配/Windows替代流；拒绝被改动的冻结base。测试夹具保留在拥有的`.local/backend-build-script-validation-*`，没有读取供应商凭据。新增`--no-current`让并行功能只产独立候选，`--regenerate-contracts`在候选自身源码生成OpenAPI后才记录最终manifest，避免共享生成物混入并行功能。正式迁移和部署仍待前端冻结及验收。
