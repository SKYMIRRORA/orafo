# 文字剪辑 / 纸上剪辑设计评审

## 规格与官方参考

范围：主文 5.19、6.11–6.12、PF13.3/PX13；工具深设计 7.4、13.9–13.10、CV11/CV23；产品深设计“已有录音”起点、访谈任务；Harness 对人工校正、接管与源时间保留条款。先做从校正转录创建独立粗剪轨道范围，不冒充完整的既有使用区替换、多机或跨序列重剪。

- [Adobe：Paper Edit 创建序列](https://helpx.adobe.com/premiere/desktop/edit-projects/edit-video-using-text-based-editing/create-a-sequence-with-paper-edit.html)：借鉴选择保留内容、核对总时长、预览后显式创建的次序。
- [Adobe：文字剪辑概览](https://helpx.adobe.com/premiere/desktop/edit-projects/edit-video-using-text-based-editing/overview-of-text-based-editing.html)：源文字与时间线切口关联，可继续精修。
- [Descript：校正转录](https://help.descript.com/hc/en-us/articles/23054692507661-Unable-to-toggle-capitalization-or-punctuation-on-Windows)：区分文字纠错与实际媒体剪辑。

## 逐图生成与独立复审

全部使用 builtin imagegen；提示词保存在 `prompts/paper-edit-*.txt`。

| 图 | 自评与根代理复审 | 实施条件 |
|---|---|---|
| generated/paper-edit-desktop-v1.png | 已亲看；根代理独立结构批准 | 原文/校正文案明确切换；无已计算波形就用原生播放器。3+4+4=11 秒；32/35/39/43 按后端累加值显示。两个跳跃 4→8、12→15 都要核对。 |
| generated/paper-edit-states-v1.png | 否决保留 | 背景破损，部分提示无法辨认；不得作为实施依据。 |
| generated/paper-edit-states-v2.png | 已亲看；根代理独立批准 | 仅实际相交的转录时间段产生重叠提示，不推断未知说话人。日期/修订号用真数据。未知回执与权限拒绝不能显示已失败或已成功。 |
| generated/paper-edit-mobile-v1.png | 已亲看；根代理独立批准 | 每条用“源时间跳跃”，不重复总数；390px 操作至少44px并换行，底部不覆盖内容。 |

## 行为边界

- 保存提案不剪媒体；应用才创建新轨道、稳定 usage 和关联字幕，一条可撤销命令原子提交。
- 首版目标完整范围必须与已有 Clip/字幕错开。原轨、B-roll 不移动、不删除、不静音。试听只播放提案分段并暂停其他播放器；没有新渲染器。
- 原文件、原转录、校正文案、说话人标签、源区间和前后文保留。调整切口只改变提案范围，不写回转录。
- 人工未核对时间的句段阻止应用；切口、重排、裁到句中、相交源段需逐项确认。身份未确认明确标注。
- 预览固定 proposal/transcript/entity/take/project revisions 与摘要；任一变化不能直接使用旧预览。未知回执使用原命令核验，撤权不清除待核验命令。
- 原始录音与已校正文案可以只读查看。离线草稿只有实际本机保存成功才宣称已保存，页面仍提供复制。
- 分支/ZIP 保留提案及来源身份；导入的历史应用不是当前用户重新应用或批准。

## 当前验证状态

独立真实 PostgreSQL 测试已通过：原子应用/租约/幂等/原使用不变/撤销；版本与权限；范围/上下文/重排；分支、ZIP 与手工续改后拒绝撤销。真实浏览器主链5组、双客户端补充4组、最终390可达性/Escape均通过，见 evidence/paper-edit/{result,supplemental,final-visual}.json。根代理已亲看1440预览与mobile-applied主态并有限批准；根代理也已亲看最终390切口/启用应用与未知回执图，确认44px应用可达、滚动无覆盖。其指出的未知回执红标题歧义已修，另一次真实撤权回归通过，见 receipt-wording.json。生成图不能替代实际证据。

亲看实际1920编辑态、390切口确认/启用应用、权限拒绝仍未知，源/目标信息与状态一致。首次手机数字步进17px已改直接数值输入，最后所有可见业务动作至少44px。提交启动时清除前一操作绿色提示，避免待核验期间出现误导性成功信息。

最终回执提示为“暂时无法核验原提交”；403/401正文说明“当前权限无法读取原命令回执”，不会将此前提交判为失败。新提案在只读/归档时禁用，可编辑新建明确保存前只在本机、不修改原提案。修改后的390实际图已亲看，无成功/失败状态矛盾。
