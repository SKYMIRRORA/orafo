# 检查器文本框尺寸测量优化

2026-09-21，原生尺寸实验结束，未进入8089。沿用已审核的检查器布局、同一个正文输入框及5至12行增长行为，不增加页面或控件。正式源代码已撤回原生尺寸试验，继续使用原Mantine autosize；另行保留实测发现的保存与归档只读修复。

## 实际依据

[生产只读profile](../evidence/performance/profile-current-2026-09-21T04-30-36-497Z/README.md)的32次选择中，Mantine Textarea Autosize采样self约305ms，getSizingData/getComputedStyle约197ms。实际安装的Mantine9.6.1 Autosize每次layout effect同步读取样式并通过隐藏textarea读取高度。此诊断支持小范围实验，尚不证明优化后正式基准必然达标。

[Mantine官方Textarea](https://mantine.dev/core/textarea/)规定autosize的minRows/maxRows行为；[MDN field-sizing](https://developer.mozilla.org/en-US/docs/Web/CSS/Reference/Properties/field-sizing)说明原生内容尺寸在约束宽度后增长高度、达到高度上限后可滚动，rows在此模式不控制高度。浏览器支持必须运行时检测，旧浏览器沿用原Mantine autosize。

## 本次边界

- 只优化Workbench单对象Inspector正文；不改大纲测量、节点高度、关系数据或画布剔除条件。
- 支持field-sizing与lh单位时让浏览器处理高度，明确约束到5至12个行高，包含原有内边距和边框。
- 必须验证中文长文、多行/空行、空值、窄宽和字号变化、输入/删除缩回、超长文本滚动到底、只读可选择复制。
- 不支持时保留原有autosize。测试通过注入CSS.supports的false分支进入真实回退组件，不能把静态截图当回退验证。
- 性能以同一个已归档1000对象夹具、同版本浏览器、同一compiled候选中的native与强制fallback交替测量；0写操作，记录实际bundle与正文尺寸。只记录所测选择指标，不代替C08全项性能验收。

## 当前结果

同一compiled候选、同一个归档1000对象夹具、同一对象选择序列，ABBA共192次有效选择（各条件96）。[实际结果](../evidence/performance/inspector-sizing-2026-09-21T06-16-27-238Z/result.json)：measured中位42.7ms/p9557.5ms，native中位38.8ms/p9555.1ms；但两轮native p95分别57.3/52.4ms，measured分别56.0/62.1ms，范围重叠，不能据此证明稳定的用户可感知收益。未用Profiler，0写请求/页面错误，归档快照SHA不变。该只读局部指标不替代正式可编辑C08基准。

基于收益不确定，撤回新增field-sizing分支。候选镜像和源快照仍保留于[构建记录](../evidence/production-release-inspector-sizing-20260921/frontend-final-build.json)，不把它混入已发布版本。

实验的真实编辑回归发现原有Inspector连续保存会保留旧fieldRevisions，下一次同字段修改触发自冲突。修复按成功回执推进确切覆盖的字段基线，等待前一次保存结束后再读取下一次期望版本；不覆盖回包期间的新输入，不推进更旧的脏字段基线。远端同字段修改仍返回409并保留本机草稿。另修复owner在归档项目仍看到可编辑检查器/添加/导入/拖动状态的问题；服务器本来已有归档写保护。

[双实现行为证据](../evidence/inspector-sizing-2026-09-21T06-10-41-331Z/result.json)覆盖中文、空行、超长全文滚动、5至12行、缩回、390/24px字、实际延迟回包后继续写、真远端409与归档全文选择。原生与fallback的正常最小高度约106/108px、最大236/241px，有少量按行高舍入差。最终源代码仅保留原fallback及正确性修复，已于14:31:55仅更新前端，见[发布记录](../evidence/production-release-inspector-editing-20260921-v2/README.md)与[真实生产回归](../evidence/inspector-editing-production-2026-09-21T06-31-57-782Z/README.md)。方法和记忆的独立接口归档守卫不属于该检查器修复。
