# 本机草稿与跨表单回执

## 官方参考

- [Figma 复制文件](https://help.figma.com/hc/en-us/articles/360038511533-Duplicate-or-copy-files)：复制产生独立文件；本项目采用“恢复为独立副本”，保留原记录，避免直接夺取另一个表单的草稿所有权。
- [Adobe Premiere 自动保存历史](https://helpx.adobe.com/premiere/desktop/collaborate-with-others/collaborate-using-team-projects/view-auto-saves.html)：可查看自动保存版本；本项目提供有时间与来源的草稿列表，服务器提交和本机暂存分别表述。

## 设计与自评

- 内置 imagegen 原图：`generated/local-drafts-concurrency-v1.png`。
- 完整提示词：`prompts/local-drafts-concurrency-v1.txt`。
- 已亲看原图。桌面卡片列表、390 垂直布局、恢复副本确认及未知结果保护适合作为实现依据。
- 限定使用：同一工作面只列本域、当前账号/工作区/项目/方案草稿。图中两类卡片示意共用控件，不实现跨页面跳转。
- 日期、名称、修订、数量全部来自实际记录。不宣称其他标签在线。
- 图中“已确认另一份草稿”错误保留了核验按钮与恢复禁用控件；不实施这两个控件。真实已确认只提示对应草稿已标记，当前输入保持，解除未知状态。
- 旧格式无法读取时保留完整原始内容，可复制；不可当作空表单覆盖原存储。
- 根代理已亲看并按以上限定批准。类型必须真实，图中“上一版用词”错标作品集合不采纳；损坏记录只可复制备份，不执行。

## 存储边界

每个表单各自持有随机 draftId，记录独立存储。关闭后可从本机列表恢复。每次重新打开或恢复都复制到新身份，不重新拥有旧记录，因此多个标签不会写同一记录。当前标签的 session 指针只用于定位要复制的来源。

回执保留原 commandId；本机 metadata 固定 draftId 与修订，绝不进入服务器请求哈希。核验只 GET。收到另一表单的回执只标记原记录，不改变当前字段。旧提交缺少本机身份时不猜测归属，不自动清当前表单。

原来的单一草稿键只导入一次；原字节保留。损坏内容也不删除。存储配额失败保留内存输入和旧记录，阻止没有可靠本机身份的新提交。列表不自动清理旧草稿。

## 实际浏览器自评

已亲看 `evidence/local-drafts/desktop-collections-foreign-receipt-preserves-input.png`、`desktop-pronunciation-foreign-receipt-preserves-input.png`、`desktop-unknown-404-protects-library.png`、`mobile-pronunciation-independent-draft-library.png` 与 `desktop-corrupt-legacy-preserved.png`。

桌面列表来源与确认身份明确；unknown下恢复呈灰色禁用，GET仍可用。390单列没有横向裁切；查看内容直接聚焦并滚到完整字段。曾发现截图先于Modal绘制，已让截图等待真实动画完成；曾发现损坏记录直接显示JSON异常，已改中文保留说明。复跑记录和剩余部署边界见 `../evidence/local-drafts/README.md`。

根代理已独立亲看并通过实际 `desktop-unknown-404-protects-library.png` 与 `mobile-pronunciation-independent-draft-library.png`。最终8组浏览器记录通过（其中第8组明确为503受控网络fixture）；两个主域数据与404/200回执来自实际API。所有本轮测试项目已软归档。
