# 逐句声音的本机草稿补充评审

## 设计来源

复用根代理已独立亲看批准的 [共用草稿控件](local-drafts-review.md)；原图 `generated/local-drafts-concurrency-v1.png` 与提示词 `prompts/local-drafts-concurrency-v1.txt`。官方Figma独立副本和Adobe自动保存历史参考沿用原评审。本次只把已批准控件放入声音工作面，没有新增执行或后台制作动作。

## 实施

- 每个声音对象、账号、工作区、项目与方案独立范围，每表单新draftId。旧记录保留，重开或恢复产生副本。
- 同表单保存原文、固定声线、停顿及未保存配置。列表所有来源修订、时间与数量均为真实记录。
- 文稿命令和声音/本地拼接Run均绑定本机修订。回执只读核验；别稿成功不清当前句文或关闭当前声线配置。
- 未知结果禁止恢复，仍能GET。旧intent没有归属则明确保留，不猜测清稿。
- 听过/采用、锁定、输出候选、固定声线与拼接规则没有改变。

## 自评与实际证据

作者已亲看 `evidence/voice-local-drafts/` 桌面回执、390完整双句与unknown禁止恢复实拍，来源与字段清楚，全文换行，无横向裁切，未使用假数据截图作为产品。实际两标签与本地Temporal6组、原声音4组回归通过；详见 [README](../evidence/voice-local-drafts/README.md)。

根代理已独立亲看并通过 `mobile-full-script-local-library.png` 与 `mobile-unknown-run-blocks-restore.png`；设计复用授权已在实施前给出。桌面实拍由作者亲看，未扩大为root逐图复评。正式部署尚待本轮统一发布，原生验收不代表已部署。
