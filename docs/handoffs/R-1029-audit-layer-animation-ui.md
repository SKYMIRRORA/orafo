# F-018 分层动画普通页面与恢复验收

2026-10-29，Asia/Singapore。本文件记录本轮 `decisions` 实施者亲自完成的前端切片。后端、固定 Canvas/FFmpeg 原件和真实 HTTP/PG 验收由 `ui_completion` 实施者完成，分别看 [分层动画后端固定回执](R-1029-audit-layer-animation.md)。不把隔离页面、源码或生成的合成 MP4 记成主站已部署。

## 实际链路

`#tools/layer-animation` 从当前创作资源工具目录打开。使用真实当前账号和实际工程分页，再从服务端读取可用画板、完整文档、原 revision 与服务端 digest。前端不使用 `JSON.stringify` 自算来源摘要。

普通编辑可以选择1到5整秒、12或24 fps，为最多16层设置两端位置、旋转和透明度关键帧。品牌引用层不能加入运动。预览直接使用导出相同的整数 frame index、`frame*1000/fps` 和线性插值，不把 requestAnimationFrame 墙钟或 CSS easing 当采样时点。最后一帧不包含 duration 端点。浏览器 Canvas 仅作构图预览；最终字形及图像以实际固定引擎的视频为准。

点“冻结这份设计和关键帧”只准备，取得原 operation 与 digest；随后另点“确认导出视频候选”才执行。所有写入之前先保留持久 marker并回读，在同账号/工程 Web Lock 内核对。POST失响或页面重载后只 GET 原 operation，不重POST；原设计换版、请求不匹配或账号变化不替换来源。可以明确取消同一原任务。运行终态后才允许把原编号保存到历史，再准备下一段。

草稿随编辑立即保存，不依赖离页 debounce。草稿固定原设计 revision/digest；来源换版后保留旧关键帧，隐藏新旧混合预览并禁准备，须明确另存旧稿再按当前版本重设。准备阶段的明确4xx拒绝与连接未知分开，拒绝回执保留后可明确重设，unknown不提供该操作。

结果显示原 operation、原设计版本、原 Take 和原视频播放器。视频候选仍挂原设计且未自动 selected，不改正文、不自动采用、不发模型请求。只读角色不可制作或取消。无引擎、无来源或旧服务路由未部署时给明确停点。

## 亲自运行的检查

- `decision-runtime` 7项、`layer-animation` 7项、`model-management` 10项，共24项客户端单测通过。动画覆盖精确帧数学、品牌层不可动、来源摘要必需、marker写前回读、prepare/execute各最多一次、unknown只读、单独cancel、账号/原回执不匹配、存储失败及准备明确拒绝。
- 完整 Web 类型检查及最终生产构建2883模块通过，exit 0。最终动画 UI 冻结在 `.local/audit-layers-build-v4`，原构建体积提示保留。
- 普通完整 App 的新动画页面已实际跑通1440、390、320宽，所有主动作至少44px、无横向溢出。`End` 键选第36/36帧，直接读取 Canvas 像素验证矩形按第35帧的2916.67ms线性位置绘制，零prepare/execute时即可验证本地预览。
- 明确准备后仍0execute；确认执行只一次POST，故意丢503响应，再GET取回同一原任务/视频/Take。完整reload保留原operation与原Take，读取不新POST。
- UI夹具的MP4由FFmpeg合成，实际ffprobe为1080×1080、12fps、36帧、3秒；DTO的bytes与SHA取该真实文件。播放器实际读取元数据并播放推进时间，不仅断言video标签存在。它是UI协议合成材料，不能代替后端固定Canvas的真实导出证明。
- 缺引擎禁准备和执行，零写；草稿重载时v3→v4不静默重绑，旧终点x=500与来源pin保持，明确另存后历史仍在，零生成写。

本轮首红是普通 App 的统一目录并未识别新专用工具：只在 `creative-tools.tsx` 挂组件仍回到目录。已保留 `.local/audit-layers-ui` 首红，由 `ui_completion` 补 `local-tool-catalog` 和 `LocalTools.isDedicated` 的精确新入口后重新构建。后续v3普通App 2/2通过，v4加强换版/播放后3/3通过；准确最终截图等待的测试补强结果在下方补记。

最终测试补强未改产品源：使用同一冻结 `.local/audit-layers-build-v4`，普通App Chrome再次3/3通过，14.8秒、exit 0，证据 `.local/audit-layers-ui-final-v5/results.json`。播放器在完整reload后又实际播放并等 `requestVideoFrameCallback` 与两次浏览器paint，再截图；最终320px候选图已亲自实看，无临时loading遮挡。1440/390/320原图和最终原候选截图均保留。v3/v4早一轮结果也保持各自来源，不把临时metadata加载截图当作已呈现的视频帧。

本机真实截图已实看，输入、双列数值控件、整数帧预览、长原编号和候选播放器在三宽均可读。没有把浏览器字体预览当固定Canvas逐像素相同，也没有把视觉检查当用户认可。

## 后端证据来源与当前边界

`ui_completion` 报告并在其固定回执保存：最终后端6/6实际Canvas/FFmpeg/MP4验证107.947s、10个生产源前后SHA相同，证据 `.local/layer-animation-final-proof/receipt.json`；另有实际cookie/CSRF→服务端digest→prepare→execute→原candidate→GET/repeat同Take的HTTP/PG链25.44s。它们来自该实施者及其helper，本文没有冒称自己亲自跑过。首末PNG与MP4也由该实施者实看。

集中需求/进度、完整同包检查、contracts/catalog投影和Git交付由根集成人串行收口。共享部署仍由原唯一CLI维护方接fresh兼容窗口，主站未据本轮页面夹具升级。此功能仅画板逐层线性关键帧，不把它扩写成角色骨骼、UGC商业口型品质或通用角色动画。

## 后到组合反例与补验

独审新增运行中取消、会话generation和受保护原图失败边界。沿冻结旧v4补普通App反例，未修改旧产物：执行POST响应被测试服务器hold住时，同页“取消原动画任务”被disabled，首红保存在 `.local/audit-layers-cancel-first-red`。另将原红矩形画板切换到受保护原图画板并hold原图响应，Canvas旧像素仍为 `[255,0,0,255]`，没有即时清除，首红保存在 `.local/audit-layers-new-boundaries-old-v4`。同一轮viewer只读与旧API404两项通过，整体2通过/1失败、22.1秒、exit 1，不将该轮记作绿色。

新增测试只扩合法viewer夹具和精确动画路由，不放宽未知请求或写操作闸门。修复由 `ui_completion` 独占生产动画源实施，包含独立cancel action、短marker锁、generation/晚到响应保护、即时清旧图与显式“重新读取原图”。该代理另报告generation ABA锁等待、严格原件/帧数回执及busy状态单测通过；来源保留在其后端固定回执。

本机slot忙的明确拒绝也补了旧v4普通App首红：专用 `animation_busy` 409返回后，原确认按钮消失，不能再次明确执行。证据 `.local/audit-layers-busy-first-red` 保留exit 1。修复只允许此专用“未开始”回执在原锁内还原prepared，保原operation/digest；未知错误不能取得此重确认许可，同时不覆盖已经claimed的取消。根补HTTP专用409映射，`ui_completion` 报告真实PG slot忙→prepared且0产物→同operation明确execute→真实MP4/GET同output通过，31.68秒、包35.183秒；本人未冒称亲自执行该PG场景。

合入最新主线dense模型表后，首个合包动画8/8通过，32.9秒、exit 0。决策组件CSS随后有独立44px首红窄修，为保最终同包，再按冻结 `.local/audit-merged-ui-final-v2` 运行完整动画8/8，20.2秒、exit 0；证据 `.local/audit-layers-merged-final-v2`。该包Vite2884模块和本人独立完整类型检查均exit 0，10个相关生产源SHA见 `.local/audit-merged-ui-final-v2-source.json`，最终浏览器前后0变化。根另维护完整build与全Web/CLI结果，本文不预填其最终数量。

八项覆盖原三宽/逐帧像素/真实MP4播放与reload、缺引擎零写、原稿换版保留，以及新增的五条组合：held execute未返回时同页取消确实先POST原ID；晚到running不覆盖cancelled且不再派发；viewer只读可预览不能freeze/export；旧API404明确版本边界且零写；原图held/403时即时清旧像素，显式重新读取后才显示新蓝色原图；专用busy拒绝后不自动补发，仅再次点击确认才对同ID第二次execute。取消与晚到响应为同一项测试中的连续断言，因此总数仍为8项。

最终取消状态、原图重读后的蓝色图、320px原候选播放器及决策结果截图已亲自实看。UI的合成MP4仍仅证明浏览器协议/播放，固定Canvas真实导出与quota/CAS/取消0候选的后端证据沿实施者回执分列；共享主站、用户作品品质及用户视觉认可仍另验。
