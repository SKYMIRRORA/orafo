# Speech/video Run 接口及恢复

## 请求

POST `/api/v1/runtime/runs` 使用 `id` 作为稳定 UUID，`projectId`、可选 `branchId`/`targetObjectId`、`goal`、`mode:"delegate"`、`modality:"speech"|"video"`。语音使用 `speech:{text,voice,language}`；视频使用 `video:{durationSeconds,resolution,ratio}`。使用 `/runtime/capabilities` 的真实 parameters schema 显示当前模型限制。

预算 `maxSteps` 必须为1；语音 `maxAudio>=1`、视频 `maxVideos>=1`，每次只生成一份；两个数量各0–32。保留必需的 `maxOutputTokens`（1–16384），音视频不调用文本模型并且不消耗此令牌上限。`maxDurationSeconds` 限制新派发，过期后仍可取回已经受理的旧票据。精确价格未知，不展示虚构金额。

不可混入另一个模态字段、imageEdit、size、Skill 或自定义 Prompt sections/variables。不允许外部注入 ProviderJob。TTS按冻结原文执行，不使用通用 steer/material 修改原文；要改内容创建新制作。视频也是固定参数和原请求，原票据只取回原结果。

## 持久协议

派发前保存原 Request 与 attempt、预算。Gateway 获得供应商 receipt 后，CheckpointProvider 将原 task ID、配置绑定指纹和可能的临时URL存入受保护 attempt，再允许轮询/下载。HTTP、Run结果、检查点、公开事件剔除临时下载URL和配置指纹。

`accepted_pending` 持久为 attempt accepted_pending / budget pending_retrieval，Run 为 waiting_input，reason 为 PROVIDER_RETRIEVAL_PENDING。点击“继续取回原结果”提交：

```json
{"messageId":"稳定UUID","kind":"resume","expectedPlanRevision":1}
```

只读恢复使用保存的原 request + 同一 ProviderJob；不重新POST、不换attempt、不再预留数量。配置/账号改变时拒绝跨配置取回，恢复原配置后可继续核验。确认失败才记 failed。没有receipt的未知结果是 waiting_external，不能借恢复入口盲重发。

完整下载先落耐久 spool，再调用幂等素材登记。登记前重新检查当前角色/分支/项目权限；撤权输出保留隔离，不发布。恢复权限后可从spool登记。已发布候选不自动Take.select、不改Clip。暂停/取消只停止本地推进，不声称取消供应商或退款。

## 前端

Runtime导出SingleRun，按确切ID查询；原生audio/video播放器只播放实际资产，单一声音焦点、不自动播放、不画伪波形。详情显示音视频数量、原票据取回状态和真实回执。MediaProductionDialog入口由根代理实现。

## 验证

见 `../evidence/media-runtime/README.md` 和 result.json。真实供应商调用另行记录，不将协议mock当模型能力证明。
