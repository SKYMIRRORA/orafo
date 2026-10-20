# 导入声音原件补充评审

## 发现与参考

2026-09-16 正式8089导入真实发音样例时，文件SHA与逐句文稿均完整，但未采用音频在逐句面板不可试听。原因是ZIP把旧制作来源包在`project_archive.original`，本项目句段候选只列本项目`kind=speech_segment`。既有采用音频仍由明确Take ID可见，不能因此把归档来源当新项目回执。

参考 [Adobe Audition Files panel](https://helpx.adobe.com/audition/using/importing-files-panel.html) 的原件独立访问，以及 [Descript Add files](https://help.descript.com/hc/en-us/articles/10165766313357-Add-files-to-your-project) 的项目文件集合。设计推论是将本对象导入音频独立列出，播放器不负责重新关联或采用；这属于ORAFO自己的权限和数据决策。

## 生图与根代理独审

- 内置imagegen，提示词 `prompts/voice-imported-originals-v1.txt`，原图 `generated/voice-imported-originals-v1.png`。
- root亲看生成图后批准原件区、原生播放器、折叠来源、手机单列与错误状态。错误仅真实播放失败时出现。
- 不实施生图额外画出的侧栏、帮助中心、品牌口号、手机底部导航；本次嵌入既有逐句配音页。已批准的句段编辑器保持原位。
- 图中“请确认文本内容无误后制作配音”含义不够准确；实际沿用已实现的完整送读确认流程，不把确认文字等同声音采用。
- 原件列表按当前授权API返回的本对象音频，不按归档文字/旧UUID推断为当前句段。不提供采用按钮。正在句段旧采用区显示的同一Take不重复列出。
- 归档来源展开显示可用原文/送读和来源Take，明确属于来源记录；无来源则显示缺失。长中文、UUID均完整换行；summary与播放可达，手机至少44px。
- 当前浏览器实拍、受控404播放失败、无内容写入及原件SHA验收已完成，见下节；正式8089此次前端小补也已按下述有限范围补验。

## 独立复审与真实证据（2026-09-16）

开发子代理独立亲看生成图后有限通过。root 已先自评图稿并实施；本轮子代理再读实际代码及四张实拍，不把重复查看记为额外生图。

- `importedOriginals` 仅按授权API中的当前对象音频筛选归档来源，不解析旧UUID建立当前句段关系。去重以当前渲染 `lines` 与 `live.document.segments` 的交集为准；本机移除句段后，不会因旧服务器句段仍存在而额外隐藏该原件。后者为独立代码审发现后修正的边界，本轮三组浏览器未单独模拟此删除组合，不扩大测试声明。
- 播放失败用独立 `playbackError` 状态和有焦点的 Alert；不打开制作回执核验、不提交制作或采用。播放器恢复实际 `playing` 后清除此错误。
- [实际三组结果](../evidence/voice-imported-originals/result.json)来自真实项目ZIP导入、真实供方既有音频下载／播放／SHA核对、键盘展开、390控件及受控404。正常音频来自此前真实供方调用，本轮不重新调用模型；404是明确网络夹具。

| 实拍 | 当前独立复审 |
|---|---|
| desktop-imported-source-expanded | 有限通过。归档原件与上方当前送读待复核分开，原件区没有采用按钮。桌面完整来源可以滚动读取；手机展开补图展示全部来源字段。 |
| mobile-imported-source-expanded | 通过。完整当前／来源Take ID、归档原文／送读及未核实提示可读，没有横向截断。原播放器和展开区域没有挤成不可达控件。 |
| mobile-imported-original-player | 通过。折叠后只保留播放与归档来源展开，0/1当前采用和禁用拼接明确。 |
| mobile-playback-error-preserves-original | 通过。真实受控404显示独立播放错误，保留原件与采用状态，没有诱导查询制作回执；焦点轮廓可见。 |

API只在已有 speechDocument 的当前对象返回声音候选，现有500条上限保持；本切片不新增无逐句文稿的通用媒体库、跨项目候选、嵌套多轮归档来源展开、自动重新关联或声学质量验收。PF14.1、PF14.2仍partial。外部浏览器与未列出的状态不从这四张图推定通过。

## 正式前端小补（2026-09-16 21:31 +08:00记录）

root仅重建前端，后端维持032；[正式真实读音导入结果](../evidence/real-pronunciation-production/result.json)三组PASS，新样例 `3bc53ceb-ba27-5474-99af-69a8aa20bd96` 的65,324B音频SHA保留、浏览器播放推进、归档送读仍需重核，无模型调用、无隐式采用。原来源和两个既有生产示例快照不变。不是再生成新音频。

root与开发子代理分别亲看正式 `desktop-imported-audio-needs-reading-review`、`mobile-dictionary-review-required` 两张：只读原件区有实际播放器，历史送读与当前待核对状态分开，390完整原文／实际送读／历史来源可读，确认未默认勾选。有限通过，不替代声学质量批准。

[SW补发升级结果](../evidence/production-release-2026-09-16-workspace/voice-originals-fix/shell-upgrade-results.json)PASS：20个缓存文件、返回旧缓存profile升级与离线深链、无自动整页刷新，项目及草稿探针未变；此profile命令journal为空，不声称非空队列或持续打开旧编译页面跨部署已验。
