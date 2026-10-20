"""Build the local visual-review register and gallery; never changes application data."""
from pathlib import Path
from datetime import datetime, timezone
import hashlib, json, re
from PIL import Image

BASE = Path(__file__).resolve().parent
EDITOR = '../evidence/editor-redesign-2026-09-15T09-37-30-622Z/'
CANVAS = '../evidence/canvas-review-2026-09-15T10-16-41-344Z/'
WORKSPACE = '../evidence/ui-redesign-workspace/'
DOMAIN = '../evidence/ui-redesign-domain/'
ASSETS = '../evidence/ui-redesign-assets/'
RUNTIME = '../evidence/runtime-ui-20260915/'
PRODUCTION = '../evidence/ui-redesign-deployment-examples/'
OLD_SHELL = '此图保留当时真实页面；截取早于全局外壳修正，橙色导航、旧字标或宽侧栏不作为当前外壳验收。当前外壳以 Home / Canvas 最新截图为准。'
rows = []

def add(surface, category, title, design, actual, review, ids, scope, differences, evidence=(), controls=(), old_shell=False, state='正常 / 已有内容', status='implemented_subset', extra=()):
    rows.append(dict(surface=surface,category=category,title=title,image='generated/'+design+'.png',actual=actual,reviewFile=review,
                     inventoryIds=ids.split(),controlIds=controls.split() if isinstance(controls,str) else controls,
                     scope=scope,differences=differences,evidence=list(evidence),oldShell=old_shell,
                     observedState=state,implementationStatus=status,additionalImages=list(extra)))

add('workspace-home','Home','工作台','02-workspace-home-v3',PRODUCTION+'production-examples-home.png','visual-review.md','P01 P10',
    '四种制作起点、实际项目封面、待选版本深链、模型配置入口和项目素材。',
    ['概念头像、数量和作品均由真实账户与样例项目数据替换。','主图保留前一轮Docker生产构建的三个可编辑示例；新阶段/负责人/截止摘要另见ProjectStages。待处理摘要明确来自最近项目，不当完整跨项目收件箱。','离线壳完整校验后切换且不自动刷新；升级测试中的队列为空，非空队列行为见独立冲突测试，不合并宣称所有升级状态已验。'],
    [WORKSPACE+'initial-check.json','../evidence/workspace-home-states/real-backend.json',PRODUCTION+'browser-results.json',PRODUCTION+'shell-upgrade-results.json',PRODUCTION+'shell-v1-to-v2-results.json',PRODUCTION+'open-page-upgrade-results.json'], 'K01 K03 K12 K19 K49',state='最新Docker生产构建，真实三示例项目与待选版本',extra=[PRODUCTION+'production-examples-mobile-home.png',WORKSPACE+'home-desktop.png'])
add('projects','Projects','项目集合','03-projects-v1',WORKSPACE+'projects-desktop.png','visual-review.md','P04',
    '网格/列表、状态与类型筛选、搜索、打开和软归档。',
    ['真实截图仅3个筛选后的示例项目，概念稿的6个封面不是产品固定内容。','此旧图不包含后来已实现的同源阶段摘要；阶段、负责人、截止筛选及暂停正交状态见ProjectStages新登记。'],
    [WORKSPACE+'initial-check.json','../evidence/project-create-archive/results.json'],'K10 K44',extra=[WORKSPACE+'projects-list.png'])
add('canvas','Canvas','创作画布','01-canvas-v4',PRODUCTION+'production-narrative-canvas.png','editor-visual-review.md','P12 P13 P14 P15 P19',
    '作品卡、真实选区、大纲、字段检查器、查看/采用区分、带文字底部工具条。',
    ['主图为最新生产六对象全览，含真实16秒静态图片预演候选；布局没有相互遮挡。媒体徽标与动作另依16-canvas-media-states-v3实现，预览不改变采用。','主镜头/参考/文稿仍来自模型几何；全览缩放后卡片变小，需放大或聚焦操作。旧原生1440/1920和390补图保留早先布局与操作证据，不冒充最新媒体状态。','实际大纲仍为平面对象列表；语义组、完整树和底部分镜条未实现。没有未实现的画框空按钮。'],
    [CANVAS+'results.json','../evidence/canvas-tools-2026-09-15T10-04-59-972Z/results.json',PRODUCTION+'browser-results.json','../evidence/ui-redesign-canvas-media/result.json','../evidence/asset-output-placement/README.md'],'K02 K18 K19 K21 K25',state='最新Docker实际六对象全览；新导出视频仍为未采用候选',extra=[CANVAS+'canvas-1920.png',CANVAS+'canvas-1440.png',CANVAS+'canvas-390.png'])
add('design-editor','Design','设计与图层','07-design-editor-v6',EDITOR+'design-1920.png','editor-visual-review.md','E15',
    '文字/图片/形状层、排序、对齐、字体参数、真实几何和PNG候选。',
    ['v6仅批准布局与层级，不作为几何精度依据；实际1600×900画板与选框来自模型。','图稿误删字距/行距，真实界面保留已可执行参数。','组件、多画板、动画尚未实现；保存PNG不自动采用。'],
    [EDITOR+'results.json','../evidence/e2e-2026-09-15T06-46-58-175Z/editor-advanced-results.json','../evidence/editor-pixel-regression.json'],'K09 K26 K27',extra=[EDITOR+'design-1440.png'])
add('storyboard','Storyboard','分镜工作面','editor-storyboard-v2',EDITOR+'storyboard-1440.png','editor-visual-review.md','E08 E09',
    '按shotNumber排序、画面候选与待补状态、计划/使用时长、进入实际时间线预演。',
    ['实际为两列媒体卡，未增加概念中的独立动态分镜条。','专业表格、覆盖检查、结构化拆镜与拖排正式顺序尚未完成。'],[EDITOR+'results.json'],'K19 K23 K25')
add('timeline','Timeline','专业时间线增量','editor-timeline-v3',EDITOR+'timeline-1920.png','editor-visual-review.md','E26 E27 E34',
    '双监看、独立使用ID、原子剪辑、拖移/修边、吸附、锁静音、字幕修正。',
    ['图稿波形只为概念，实际没有伪造波形；已有真实源视频可独立播放。','完整关键帧、调色、多机、混音、代理和编辑租约尚未实现。'],[EDITOR+'results.json','../evidence/timeline-2026-09-15T09-26-24-709Z/results.json'],'K22 K23 K29 K31',extra=[EDITOR+'timeline-real-source-1920.png',EDITOR+'timeline-details-390.png'])
add('image-mask','Mask','图像与蒙版','editor-image-mask-v2',EDITOR+'image-mask-1920.png','editor-visual-review.md','E11 E12 E13',
    '原件、裁切/旋转/翻转/调色、源身份蒙版、PNG候选与制作能力说明。',
    ['原件和结果候选分开；确定性像素测试证明蒙版外RGBA保护，不证明模型创意质量。','无模型连接仍可本地编辑；羽化、完整调整栈和租约未实现。'],[EDITOR+'results.json','../evidence/editor-pixel-regression.json','../evidence/e2e-2026-09-15T06-46-58-175Z/editor-advanced-results.json'],'K28 K32')
add('script-editor','Script','历史简版文本编辑','editor-script-v2',EDITOR+'script-1920.png','editor-visual-review.md','E06 E07',
    '历史简版Tiptap正文、中文输入、标题大纲、统计、草稿与聚焦返回。',
    ['此图记录结构化剧本开发之前的正文编辑器；当前稳定分块、角色对白与手工覆盖见ScriptCoverage四条，不以旧图代表现有完整领域。','历史概念稿的章节人物操作不据此计为实现；富文本能力不能自动套用于当前纯文本分块编辑。'],[EDITOR+'results.json'],'K05 K27',state='历史简版正文编辑；当前剧本另有独立工作面')
add('project-brief','Brief','结构化创作简报','brief-structured-desktop-v1','../evidence/structured-brief-reference/desktop-initial.png','brief-reference-review.md','E01',
    '原话与目标分开、来源与修订、事实与假设、否认解释、需求变更和输入条件。',
    ['当前主图为归档验收项目的只读重开截图，等待真实简报表单后截取；并非最早空表单。','六组真实UI行为记录证明目标保存、原话与基线保留、否认假设和逐项变更；没有复制概念稿的假事实或批准人。','完整交付标准、负责人及全部公共状态仍待逐项验收；补充冲突脚本未整体通过，不能合并为成功。'],
    ['../evidence/structured-brief-reference/result.json','../evidence/structured-brief-reference/desktop-readonly-recheck.json'],'K05 K06 K07 K14',state='当前已保存需求版本8与原始原话；来源项目已归档，重开未写数据')
add('assets','Assets','素材库','04-assets-v1',ASSETS+'assets-library-desktop.png','domain-visual-review.md','A01 A03',
    '项目/方案筛选、素材网格、真实元数据、原件下载和使用位置。',
    ['实际验收项目仅一张素材，不按概念图填充六张。','采用来自当前方案Take；时间线引用按Clip.timebase换算，无Take显示原始素材。','本早期截图没有批量整理，最新原生子集另见AssetOrganization；完整OCR搜索与代理修复仍未覆盖。'],[ASSETS+'results.json'],'K17 K25 K32 K44',extra=[ASSETS+'assets-usage-desktop.png'])
add('branches','Branches','三方分支比较','domain-01-branch-compare-v3',DOMAIN+'branches-three-way-desktop.png','domain-visual-review.md','P21',
    '共同基线、来源和目标逐字段比较，选择明确差异后原子合并。',
    ['实际为1240px可滚动弹窗；概念稿是独立工作面。','截图验证真实文字冲突，不冒充图中媒体采用与时间线三类冲突全部已做页面验收。'],[DOMAIN+'results.json',DOMAIN+'readback.json'],'K34 K44 K46',old_shell=True,extra=[DOMAIN+'branches-three-way-mobile.png'])
add('fixed-review','Review','固定版本审核','domain-02-fixed-review-v2',DOMAIN+'review-fixed-desktop.png','domain-visual-review.md','D02 D03',
    '固定轮次、冻结预览、真实评论、指派与唯一审核决定。',
    ['实际弹窗内部滚动；作品是实测导出PNG，非概念稿海报。','图中无契约的附件/省略动作未开放；外部匿名分享和完整区域批注不在本轮范围。'],[DOMAIN+'results.json',DOMAIN+'readback.json'],'K41 K46',old_shell=True,state='固定轮次已通过 / 当前作品有后续修改',extra=[DOMAIN+'review-fixed-mobile.png'])
add('delivery','Delivery','交付与导出','domain-03-delivery-v2',DOMAIN+'delivery-completed-desktop.png','domain-visual-review.md','D07 D08 D12',
    '真实固定版MP4任务、占位阻塞、已完成文件、项目ZIP和字幕下载。',
    ['截图是可解码的16秒占位预演，不把占位视频称为已完成实拍成片。','左侧片段清单不附假播放器，只有实际生成文件后显示原生视频控件。','完整Brief交付清单与渠道发布准备未完成。'],[DOMAIN+'results.json',DOMAIN+'readback.json'],'K42 K46',old_shell=True,state='占位预演文件已完成 / 新成片被缺媒体阻塞',extra=[DOMAIN+'delivery-result-mobile.png'])
add('members','Members','成员与邀请','domain-04-members-invites-v2',DOMAIN+'members-desktop.png','domain-visual-review.md','S03',
    '真实成员角色/状态、搜索、权限约束和一次性邀请创建入口。',
    ['实际在工作区设置弹窗中；头像为姓名缩写，无伪在线摄影头像。','本轮页面验证读/筛选/手机，邀请写权限沿用先前API证据，不能据截图宣称所有邀请状态实测。','编辑租约不属于已完成成员能力。'],[DOMAIN+'results.json','../evidence/members/results.json'],'K07 K44 K47',old_shell=True,extra=[DOMAIN+'members-mobile.png'])
add('runtime-center','Runtime','制作中心','runtime-center-v2',RUNTIME+'center.png','runtime-visual-review.md','P09 A15 A16',
    '按真实Run展示状态、查看记录、调整目标与取消的接收/生效回执。',
    ['实测记录是故意缺必填绑定的真实Temporal任务，provider attempts为0。','不制造概念的“模型候选已准备好”状态；多对象协调树和完整生产分工尚未实现。'],[RUNTIME+'run-result.json',RUNTIME+'result.json'],'K12 K37 K39',old_shell=True,state='真实缺料/取消记录',extra=[RUNTIME+'run-receipts.png'])
add('project-assistant','Assistant','项目制作助手','runtime-assistant-v2',RUNTIME+'assistant.png','runtime-visual-review.md','A12 A13',
    '冻结目标与分支、讨论/委托入口、作用范围、按项目保留未发送草稿。',
    ['截图为未配置模型的实际草稿状态，不是图稿中的暂停后候选对话。','截图画布外壳也早于底部工具条收敛；新的底部工具条见Canvas。','多对象计划、任意任务交接和真实模型效果未完成验证。'],[RUNTIME+'run-result.json'],'K16 K37 K39',old_shell=True,state='未配置模型 / 草稿保留')
add('prompt-author','Prompt','Prompt模板','runtime-prompt-v2',RUNTIME+'prompt.png','runtime-visual-review.md','A07',
    '模板段落、类型变量、实际绑定编译、来源说明与独立版本发布。',
    ['草稿v1和发布v2独立保存；预览明确未调用模型。','发布后的预览为空时不沿用旧绑定；完整实验台、盲评与批量比较不在范围。'],[RUNTIME+'result.json'],'K05 K40',old_shell=True,state='真实发布v2 / 编译面板')
add('skill-author','Skill','制作方法','runtime-method-v1',RUNTIME+'method.png','runtime-visual-review.md','A05 A09 A10',
    '现有固定方法结构、参数、正常/缺输入样例、修订保存和模型试用条件。',
    ['实际为参数和说明表单，完整方法内容需滚动；不是任意并行/条件步骤图编辑器。','结构检查通过只说明本地编译，未配置模型时试用禁用。'],[RUNTIME+'result.json'],'K38 K40',old_shell=True,state='本地结构检查通过 / 模型未配置')
add('project-memory','Memory','项目记忆','runtime-memory-v1',RUNTIME+'memory.png','runtime-visual-review.md','A17 A18',
    '项目范围、状态筛选、确认/争议/停用、修订与删除影响查询。',
    ['截图为已停用的真实条目；0次使用来自实际查询。','删除前显示影响并可取消；个人/公开记忆体系和完整多副本清除不在本轮验收。'],[RUNTIME+'result.json'],'K39 K48',old_shell=True,state='已停用 / 仍可查看',extra=[RUNTIME+'memory-1024.png'])
add('login','Login','登录','05-auth-v1',WORKSPACE+'login-desktop.png','visual-review.md','S01',
    '账户密码登录、密码可见控件、作品插图与登录表单分栏。',
    ['实际使用专门生成的登录插画，非用户作品数据；去掉概念缩略图带。','本轮正常登录已验证，不能据此把首次建立、失效邀请和全部错误状态算已验收。'],[WORKSPACE+'initial-check.json'],'K05 K49')
add('common-controls','Controls','基础控件状态板','00-controls-foundation-v3',None,'visual-review.md','',
    '按钮、输入、数字、选择、多选、tabs、菜单、复选和开关的视觉规范。',
    ['状态板是多个独立示例，不是应用中的控件展厅。','字数/时长上限按真实schema；51类控件及全部键盘/读屏状态尚未逐项验完。'],['../evidence/canvas-tools-2026-09-15T10-04-59-972Z/results.json'],'K03 K04 K05 K06 K07 K08 K10 K11 K12 K51',status='shared_controls_subset',state='设计状态合集')
add('create-import-feedback','States','新建、导入与反馈','06-create-import-states-v2',WORKSPACE+'create-desktop.png','visual-review.md','P03 D12',
    '新建/项目包导入、空态、无结果、加载、归档和搜索反馈的设计。',
    ['一次真实新建/软归档流程已验；完整配方解析与全部错误状态仍未逐项验收。','当前工作区显示为真实上下文；不保留图稿无契约的删除项目或额外长度限制。'],[WORKSPACE+'initial-check.json','../evidence/project-create-archive/results.json'],'K13 K14 K43 K45 K46 K49',state='新建弹窗')
add('auth-states','States','登录与首次建立状态','08-auth-responsive-states-v1',None,'visual-review.md','S01',
    '首次建立、登录失败、服务不可用、提交中与手机表单的图稿。',
    ['图稿已评审，未找到覆盖每个状态的本轮真实截图；不得以设计图代替实测。'],[], 'K05 K13 K14 K49 K50',status='state_design_only',state='设计状态合集')
add('workspace-responsive','Home','首页响应式','09-workspace-responsive-v2',PRODUCTION+'production-examples-mobile-home.png','visual-review.md','P01',
    '手机两枚44px新建/导入动作、两列起点、单列项目与底部五项导航。',
    ['v1遗漏的手机导入入口已在v2补齐并做真实入口回归。','主图为最终生产构建的真实示例首页；真实待办在内容滚动区，虚拟键盘、所有设备安全区和200%缩放尚未全面证明。'],[WORKSPACE+'initial-check.json','../evidence/ui-redesign-import/entry-progress-recheck.json',PRODUCTION+'browser-results.json'],'K01 K50',state='390×844最新Docker生产手机首页',extra=[WORKSPACE+'home-mobile.png'])
add('assets-mobile','Assets','素材详情手机页','domain-07-assets-mobile-v1',ASSETS+'assets-detail-mobile.png','domain-visual-review.md','A03',
    '全屏素材详情、真实使用页签、固定底部原件下载和对象定位。',
    ['真实分辨率、体积和日期取自上传原件；没有用概念图数值。','Escape关闭、焦点返回已测，其他全部辅助技术路径仍未穷尽。'],[ASSETS+'results.json'],'K22 K32 K46 K50',state='390×844实际手机详情')
add('model-diagnostics','Runtime','模型与运行诊断','domain-05-model-diagnostics-v1',RUNTIME+'diagnostics.png','domain-visual-review.md','S05',
    '真实能力配置、Temporal健康与服务器配置说明。',
    ['已配置不等于真实连通；存储在实际访问时校验。','没有全局错误数据时隐藏概念错误卡；本轮未配置任何外部模型。'],[RUNTIME+'result.json'],'K12 K49',old_shell=True,state='实际能力未配置 / Temporal可用')
add('runtime-states','States','运行状态与输入回执','runtime-states-v2',RUNTIME+'run-receipts.png','runtime-visual-review.md','A14 A15 A16',
    '收到/生效、缺输入、外部结果未知、目标冲突和撤权的独立状态设计。',
    ['真实页面只证明缺料、steer与cancel回执；供应商尝试为0。','未知结果与撤权的供应商安全仅有既有Temporal+HTTP mock证据，未造假UI状态，也未证明真实供应商效果。'],[RUNTIME+'run-result.json'],'K14 K37 K39',old_shell=True,status='state_implementation_subset',state='真实steer/cancel生效回执')
add('offline-conflict-states','States','离线、冲突与权限变化','domain-06-offline-conflict-v1',None,'domain-visual-review.md','P11 P15',
    '本机保存、提交中、三方字段冲突与只读保留草稿的独立状态设计。',
    ['已有真实断网刷新与稳定ID回放证据；旧证据外观早于此轮设计。','最新单项对象字段三方核对按ProjectConflict专用桌面/手机图实施，见Conflict分类；本状态合集没有被拼成同一真实页面。','租约未实现，绝不以保存状态冒充租约。'],['../evidence/deployment/offline-results.json'],'K15 K34',status='state_implementation_subset',state='设计状态合集')
add('media-controls','States','媒体与专业控件状态','editor-media-controls-v2',EDITOR+'timeline-real-source-1920.png','editor-visual-review.md','E22 E27 E32 E34',
    '源媒体/节目、字幕、轨道、源元数据、波形缺失和租约的分离状态规范。',
    ['实际截图展示真实源播放器与轨道；波形未生成就不绘制。','控件状态板中的编辑租约、完整波形/音频工作台尚未实现。'],[EDITOR+'results.json','../evidence/timeline-2026-09-15T09-26-24-709Z/results.json'],'K22 K23 K29 K30 K31 K32 K33',status='state_implementation_subset',state='真实源与节目查看器')

add('project-import','Projects','从项目包恢复','06-create-import-states-v2','../evidence/ui-redesign-import/desktop-success.png','visual-review.md','D12',
    '真实ZIP恢复为独立新项目、保留来源审核记录、成功打开与首页刷新。',
    ['实际导入保留对象/Take/素材/Clip数量与原件hash；审核来源不会变成新项目批准决定。','无效ZIP回滚、输入错误、提交中禁止关闭和390入口均已实测；等待状态检查延迟转发真实请求，未伪造服务端响应。','大文件分片与任意外部格式适配不在本轮范围。'],
    ['../evidence/ui-redesign-import/result.json','../evidence/ui-redesign-import/success-dismiss.json','../evidence/ui-redesign-import/entry-progress-recheck.json'],'K14 K43 K46 K50',state='实际ZIP导入成功',extra=['../evidence/ui-redesign-import/mobile-success.png','../evidence/ui-redesign-import/mobile-invalid.png'])

TAKE='../evidence/ui-redesign-take-compare/'
add('take-compare','TakeCompare','对象素材版本比较','14-take-compare-v2',TAKE+'compare-1920.png','take-compare-visual-review.md','P19',
    '左右独立查看图片/文字版本，真实状态筛选，设为对象默认素材，保留已有时间线使用。',
    ['缩略条蓝框表示右侧正在查看的版本，当前采用/历史采用/待选另有真实状态文本。','源描述、格式、日期与尺寸来自实际数据；不加入图中缺乏数据支持的作者或描述。','本轮未穷尽音频/视频版本对比；滑杆比较、同步缩放、固定参考、拒绝/保留等完整P19能力仍待实现。'],
    [TAKE+'results.json',TAKE+'read-only-final.json',TAKE+'feedback-recheck.json'],'K12 K19 K22 K25 K50',
    state='实际2张PNG、2个文本版本；采用/历史采用/候选与双使用引用并存',extra=[TAKE+'compare-desktop.png',TAKE+'text-pair-1920.png',TAKE+'compare-mobile-top.png',TAKE+'design-node-vertical.png'])
add('take-compare-states','TakeCompare','版本比较的窄屏与异常状态','15-take-compare-states-v2',TAKE+'compare-mobile-top.png','take-compare-visual-review.md','P19',
    '移动单列、全文、只读、提交防重、真实冲突、原文件读取重试和无版本返回。',
    ['主图是某个真实移动视口，完整内容通过滚动查看，不把设计状态合集拼成一个实际页面。','嵌套Escape问题已真实修复；普通文字允许原生选取复制，未添加设计图中的独立复制按钮。','本轮真实409通过延迟原始请求并先提交另一笔实体修改形成；原件读取失败用中止实际请求后恢复，不伪造服务器响应。','筛选空结果和全部媒体故障组合未穷尽；未经链接证据验证的公共状态仍待验。'],
    [TAKE+'results.json',TAKE+'read-only-final.json',TAKE+'feedback-recheck.json'],'K14 K15 K25 K46 K50',status='state_implementation_subset',
    state='390文字版本浏览；补图分别展示真实原件失败/无版本/只读/冲突/提交',extra=[TAKE+'text-pair-mobile.png',TAKE+'asset-read-failure-mobile.png',TAKE+'no-versions-mobile.png',TAKE+'reviewer-mobile.png',TAKE+'adoption-real-conflict.png',TAKE+'adoption-pending.png'])

HISTORY='../evidence/ui-redesign-history/'
add('project-history','History','操作历史与固定检查点','domain-08-project-history-v2',HISTORY+'history-command-desktop.png','domain-history-review.md','P20',
    '最近50条当前方案命令、真实作者与字段差异、条件撤销、保存与查看固定检查点。',
    ['真实历史不是Run任务树；导入素材记录不表示制作任务成功。','只能撤销当前用户本人尚未撤销的可逆命令；服务器仍核验字段冲突。','固定检查点可以查看，未实现恢复、完整分页或从检查点创建项目。','检查点提交后丢回执的测试实际已写服务端，页面保留草稿并锁重复提交，数据库只有一份。','补充真实1440/390回归修复嵌套Escape双关闭；关闭固定对象后保留历史、检查点选择和原按钮焦点，未提交命令。'],
    [HISTORY+'results.json',HISTORY+'preview-regression.json',HISTORY+'README.md'],'K14 K15 K34 K40 K44',state='真实命令字段前后比较；固定检查点、回执丢失和嵌套焦点另见补图',extra=[HISTORY+'history-checkpoints-desktop.png',HISTORY+'history-detail-mobile.png',HISTORY+'history-lost-response.png',HISTORY+'checkpoint-preview-1440.png',HISTORY+'checkpoint-return-390.png'])
add('project-details','ProjectDetails','项目资料与归档','domain-09-project-details-v1',HISTORY+'project-details-desktop.png','domain-history-review.md','P04 P12',
    '真实名称/说明、当前方案与修订、共享资料范围、脏表单保存及软归档。',
    ['采用实际四类项目与真实方案，不沿用概念名称、日期或版本号。','SSE更新时保留未保存输入，显式重新读取；不把未收到结果当成保存成功。','项目生命周期、移交、系列与生产管理没有因此完成。'],
    [HISTORY+'results.json'],'K05 K14 K15 K46',state='生产前端真实保存后资料',extra=[HISTORY+'project-details-mobile.png',HISTORY+'project-details-mobile-actions.png',HISTORY+'project-details-concurrent-draft.png'])
add('readonly-object','ReadOnly','只读查看对象','domain-10-readonly-object-v1',HISTORY+'readonly-object-desktop.png','domain-history-review.md','P15 D03',
    '降权后的对象只读大图、实际说明、当前Take和独立使用、鉴权原文件下载。',
    ['记录版本是Take revision，不是图中示例候选序号；采用标签来自原件。','所有使用按各自timebase显示，并区分当前采用与旧Take引用；已校验下载SHA256。','主图保留原轮真实viewer静图；最新补图用“对象采用素材”，明确当前设计图层可能与旧采用PNG不同。','前50,000个Unicode字符和超过256KiB不载入正文均有明确提示；空文字另有状态，采用文字正文不被对象说明替代。','四组文字/图层补验为实际组件隔离fixture，实际读取和下载data URL及既有图片，无domain写；不冒充新实库大文本上传验收。','音视频只读播放与完整轻量审阅仍待独立验收。姓名缩写只表示身份，没有伪造在线presence。'],
    [HISTORY+'results.json',HISTORY+'preview-regression.json',HISTORY+'readonly-semantics.json',HISTORY+'README.md'],'K12 K22 K25 K32 K50',state='实际成员降为viewer后静图与两处使用；最新实际固定预览和隔离文字/设计语义分列补图',extra=[HISTORY+'readonly-object-mobile.png',HISTORY+'readonly-object-mobile-usages.png',HISTORY+'readonly-frozen-checkpoint.png',HISTORY+'checkpoint-preview-1440.png',HISTORY+'fixture-readonly-text-truncated.png',HISTORY+'fixture-readonly-large-mobile.png',HISTORY+'fixture-readonly-design-versus-adopted.png'])

REPLACE='../evidence/ui-redesign-clip-replacement/'
add('clip-replacement','ClipReplacement','只替换当前片段','clip-replacement-desktop-v1',REPLACE+'desktop-ready.png','clip-replacement-review.md','E27',
    '实际双源、对应区间与依据、冻结使用ID和版本、原子替换当前Clip。',
    ['实际媒体为明确标注的本地合成视频，不使用设计图中的作品填充测试。','源映射来自人工明确依据；没有AI自动对齐、假波形或全部使用替换。','真实SSE来源变化必须显式核对后才建立新基线；替换后其他使用、音乐、时间界限、音量及默认采用不变。'],
    [REPLACE+'result.json',REPLACE+'README.md'],'K22 K25 K29 K32 K34',state='真实已解码8秒源与3秒候选，对应区间可提交',extra=[REPLACE+'desktop-source-changed.png',REPLACE+'desktop-applied.png',REPLACE+'timeline-after-reload.png'])
add('clip-replacement-mobile','ClipReplacement','手机来源变化与草稿','clip-replacement-mobile-v2',REPLACE+'mobile-source-changed.png','clip-replacement-review.md','E27',
    '390来源变化提示、保留原草稿、核对入口、44px底部关闭/提交状态。',
    ['手机内容滚动呈现，不缩小全部桌面参数来塞满屏幕。','图中500字符计数未沿用，实际依据按服务器4000 UTF-8字节限制；时间边界来自真实源。','未确认来源时只能保留草稿与核对，不能用最新revision偷偷重基。'],
    [REPLACE+'result.json'],'K15 K25 K34 K46 K50',state='真实SSE更新同一使用后，390界面保留旧计划并阻止提交')
add('clip-replacement-states','ClipReplacement','替换反馈与精度检查','clip-replacement-states-v1',REPLACE+'fixture-precision-error.png','clip-replacement-review.md','E27',
    '来源确认、提交、无法精确映射、未知回执、原件失败和成功后的分离反馈。',
    ['右侧主图是实际组件隔离fixture，使用真实视频和无写入callback；它不是后端已执行精度错误命令的证据。','3组真实项目主链与5组隔离组件状态在result.json分开记录；undefined回执、坏图、音频互斥、文字能力与精度用例不混称实库E2E。','有理时间映射无法精确到tick时阻止提交，不四舍五入为可应用。','没有真实服务端确认时保留草稿、锁新提交，不显示成功。'],
    [REPLACE+'result.json',REPLACE+'README.md'],'K14 K15 K25 K32 K34',status='state_implementation_subset',state='隔离组件fixture：真实源媒体+捕获callback，精度错误阻止提交；补图含独立fixture与真实成功',extra=[REPLACE+'fixture-unconfirmed.png',REPLACE+'fixture-media-error.png',REPLACE+'desktop-submitting.png',REPLACE+'desktop-applied.png'])
rows[-1]['actualKind']='isolated_component_fixture'

CONFLICT='../evidence/ui-redesign-conflict/'
add('project-conflict','Conflict','核对本机与服务器修改','project-conflict-desktop-v1',CONFLICT+'desktop-three-way-default-server.png','project-conflict-review.md','P11 P15',
    '一项entity.update的真实基础/本机/服务器字段对照，默认保留服务器，按已核对revision原子提交选择。',
    ['实际仅展示原操作中的名称、正文和创作参数；创作参数作为完整字段显示原数据，不按概念图虚构分辨率或色彩值。','基础来自编辑前已保存的匹配服务器版本；旧日志缺失基线明确显示未保留，不从当前投影倒推。','真实双客户端冲突被服务器拒绝后保留原草稿和选择，明确读取新版本并确认后才提交；只改变选中的原字段。','复杂命令不提供通用三方合并；编辑租约和完整跨端草稿体系仍未实现。','离线多字段输入由隔离输入器调用生产useProject.command形成，核对与提交在实际Workbench完成；真实网络延迟和丢回执不伪造服务器响应。'],
    [CONFLICT+'result.json',CONFLICT+'README.md','project-conflict-independent-review.md'],'K14 K15 K34 K46 K50',state='1440×1000真实三字段冲突，基础v1、服务器v2，全部默认保留服务器',extra=[CONFLICT+'desktop-busy.png',CONFLICT+'legacy-no-base.png',CONFLICT+'unknown-real-lost-response.png',CONFLICT+'unknown-permission-refusal-not-receipt.png',CONFLICT+'permission-revoked-draft-retained.png',CONFLICT+'remaining-queue-explicit-continue.png',CONFLICT+'complex-command-no-merge.png'])
add('project-conflict-mobile','Conflict','手机冲突与来源再变化','project-conflict-mobile-v2',CONFLICT+'mobile-stale-retains-selection.png','project-conflict-review.md','P11 P15',
    '390单列三方值、保留字段选择、来源变化暂停、明确重新核对与44px底部操作。',
    ['Web界面不实现概念图的OS时间、电池和信号；内容按字段纵向滚动，不缩成不可读的桌面表格。','截图来自真实CAS拒绝，仍显示上次核对的服务器内容；读取新版本后另需确认，不能自动重基覆盖。','未知回执只核验同一commandId，不能新建提交或把撤回本机记录当成撤销服务器写入。','实际成员降权后保留本机输入且阻止服务器覆盖，390错误提示取得焦点并处于视口内；Space/方向键、Escape返回和忙时关闭保护已测。','全部异常和辅助技术路径仍以明确测试证据为限。'],
    [CONFLICT+'result.json',CONFLICT+'README.md','project-conflict-independent-review.md'],'K14 K15 K34 K46 K50',status='state_implementation_subset',state='390×844真实冲突后保留本机名称选择，提交暂停',extra=[CONFLICT+'mobile-applied.png',CONFLICT+'mobile-permission-feedback-focused.png'])

MEDIA='../evidence/ui-redesign-canvas-media/'
add('canvas-media-states','Canvas','媒体卡片与候选预览','16-canvas-media-states-v3',MEDIA+'image-candidate-desktop.png','canvas-media-review.md','P15 P19',
    '图片/视频/音频候选、采用读取失败与重试、空视频和真实文字原件；预览与采用分开。',
    ['生成图是六个独立控件状态，右侧为真实项目的一张候选卡片；其它真实状态分别见补图，不拼造同一页面。','当前采用优先；没有采用时显示最新未采用候选。历史accepted/rejected不自动成为预览，四个函数fixture与真实项目主链分开记录。','媒体实际为上传图片、16秒静态图片预演和两秒确定性WAV，不将后者称为生成旁白或实拍视频。','读取失败保留采用状态，重试请求同一原件；视频与音频真实播放互斥，文字文件使用全文查看。','查看候选Enter仅打开TakeCompare；原生媒体Space不触发抓手。没有UI修改命令，Take采用状态和修订前后相同。','未采用设计候选不替代图层；已有采用原件的设计卡片沿用采用预览，图层编辑在设计编辑器完成。','390下实际收起Inspector并平移/缩放，约0.546缩放时动作名义44px且在屏内；更小远景、原生播放器和完整触摸手势仍有独立边界。'],
    [MEDIA+'result.json',MEDIA+'keyboard-mobile.json',MEDIA+'README.md'],'K19 K22 K25 K46 K50',status='state_implementation_subset',state='真实双图片中的最新候选，清楚标未采用；五类实际媒体与手机截图另附',extra=[MEDIA+'video-candidate-desktop.png',MEDIA+'audio-candidate-desktop.png',MEDIA+'empty-video-desktop.png',MEDIA+'adopted-image-real-read-failure.png',MEDIA+'adopted-image-retry-success.png',MEDIA+'text-original-full.png',MEDIA+'image-card-mobile.png',MEDIA+'video-card-mobile.png',MEDIA+'adopted-retry-card-mobile.png',MEDIA+'candidate-enter-only-compare.png'])

for row in rows:
    if row['surface']=='members':
        row['actual']='../evidence/ui-redesign-production/production-members.png'
        row['oldShell']=False
        row['additionalImages'].insert(0,DOMAIN+'members-desktop.png')
        row['evidence'].append('../evidence/ui-redesign-production/read-only-panels.json')
        row['differences'].append('主图是更新外壳后的Docker只读走查（1位真实成员）；补图保留旧外壳下多角色状态的真实证据。')
    extra={'branches':'production-branches-empty.png','fixed-review':'production-review-imported.png','delivery':'production-delivery-existing.png'}.get(row['surface'])
    if extra:
        row['additionalImages'].append('../evidence/ui-redesign-production/'+extra)
        row['evidence'].append('../evidence/ui-redesign-production/read-only-panels.json')
        row['differences'].append('另附当前生产外壳的只读空态截图；没有为新截图制造合并冲突、批准或导出结果，故不替代主图中的复杂状态证据。')

COLLAB='../evidence/collaboration/'
ADVANCED='../evidence/collaboration-advanced/'
add('collaboration-presence','Collaboration','协作现场与主动跟随','collaboration-desktop-v1',COLLAB+'two-members-online.png','collaboration-review.md','P11 P13 P15',
    '真实成员与窗口、画布光标/选区、主动相机跟随、明确退出、项目和分支身份隔离。',
    ['当前会话与服务端presence分开校验；同用户多窗口独立。','时间线跟随只定位页面或对象，不声称同步播放头。','文字CRDT共编仍待独立实现。'],
    [COLLAB+'result.json',ADVANCED+'result.json',ADVANCED+'README.md'],'K15 K33',state='真实两成员协作与相机跟随',extra=[ADVANCED+'explicit-follow-camera.png',ADVANCED+'independent-window-identities.png'])
add('collaboration-lease-states','Collaboration','编辑占用与待核验回执','collaboration-states-v2',ADVANCED+'lease-receipt-unconfirmed.png','collaboration-review.md','E12 E27 P15',
    '时间线/蒙版占用、申请/拒绝/让出/领取、所有者有理由接管；回执未确认保持同一操作。',
    ['租约不替代作品基础版本检查；真实蒙版CAS失败保留服务端内容和本机草稿。','断线状态与已撤权分别呈现；撤权后退出作品并可在同账户恢复访问后读取已落盘草稿。'],
    [COLLAB+'result.json',ADVANCED+'result.json','../evidence/collaboration-backend/result.json'],'K14 K15 K33 K34',state='真实acquire已经提交但丢回执，原请求重放；另附真实蒙版冲突',status='state_implementation_subset',extra=[ADVANCED+'mask-draft-candidate-and-cas.png',COLLAB+'owner-takeover-reason.png'])
add('collaboration-mobile','Collaboration','手机协作与编辑权','collaboration-mobile-v2',COLLAB+'mobile-collaboration.png','collaboration-review.md','P11 E12 E27',
    '390px单面板、实际成员计数、占用状态、跟随和结束占用；操作命中不小于44px。',
    ['图中的撤权为独立设计状态；实际撤权走已验证登录提示，主图只代表在线占用状态。','全部手机键盘和辅助技术矩阵仍待进一步检查。'],
    [COLLAB+'result.json',ADVANCED+'auth-notice-result.json'],'K15 K33 K50',state='390px真实占用与双成员列表')

PLAN='../evidence/production-plans/'
add('production-parent-tasks','Runtime','制作计划与独立交付','production-plan-desktop-v2',PLAN+'desktop-delivered-sibling-failed.png','production-plan-review.md','A13 A15 A19',
    '父计划、独立子目标、真实来源版本、产物检查与人工验收；兄弟失败不抹掉合格候选。',
    ['实际示例使用本地原文封装，不调用模型，不冒充专业创作质量检查。','任意Skill步骤图与全部跨模态角色仍待实现。'],
    [PLAN+'result.json'],'K15 K19 K36',state='真实一个合格候选及一个失败任务')
add('production-input-receipts','Runtime','接管交回与实际回执','production-handoff-mobile-v2',PLAN+'mobile-effective-receipts.png','production-plan-review.md','A14 A19',
    '390px查看验收、接管与人工交回的生效回执；原任务和独立新执行代次保留。',
    ['图片是输入回执，不代表该计划的全部任务完成。','未知回执保留原消息；缺候选不能交回，时间与ID来自服务。'],
    [PLAN+'result.json'],'K15 K34 K50',state='真实手机回执；部分列表内容需向下滚动',status='state_implementation_subset')

UPLOAD='../evidence/resumable-uploads/'
add('upload-tasks','Uploads','原件上传与断点恢复','upload-tasks-desktop-v2',UPLOAD+'interrupted-confirmed-chunk.png','upload-tasks-review.md','A02',
    '固定上传身份、8 MiB分片、确认字节、实际空间预留、暂停/关闭/恢复与服务端完成核验。',
    ['实际17 MiB WAV确认8 MiB后中断，预留为真实17 MiB；传输100%不表示校验或素材登记完成。','刷新必须重选并校验同一原件，不能凭文件名/大小续传；重复完成只返回一个未采用候选。','新入口支持图50 MiB、音500 MiB、视频2 GiB；旧100 MiB上传路径保留。文件夹扫描、代理、波形和OCR不在本次范围。'],
    [UPLOAD+'result.json',UPLOAD+'controls-result.json',UPLOAD+'backend-tests.jsonl',UPLOAD+'README.md'],'K13 K17 K43',state='真实分片连接中断；同会话核验仍可继续',extra=[UPLOAD+'empty-desktop.png',UPLOAD+'actual-pause-control.png',UPLOAD+'complete-candidate-desktop.png',UPLOAD+'candidate-playback-and-download.png'])
add('upload-task-states','Uploads','原件不符与完成回执核验','upload-tasks-states-v1',UPLOAD+'complete-receipt-unconfirmed.png','upload-tasks-review.md','A02',
    '刷新重选、原件不符、未知回执、真实媒体检查失败与服务器确认取消分开处理。',
    ['故障通过中断真实请求形成，没有替换成功响应；同大小错误原件不能发送新片。','媒体伪装检查失败不登记素材；取消只在服务器确认后显示终态。','PG状态写失败注入阻止假检查/假取消与暂存删除；这属于后端证据，不伪造成页面状态。全部权限与辅助技术组合仍待验。'],
    [UPLOAD+'result.json',UPLOAD+'backend-tests.jsonl'],'K14 K15 K43',status='state_implementation_subset',state='真实传输完成，但完成回执未确认；不显示素材可用',extra=[UPLOAD+'refresh-select-original.png',UPLOAD+'different-original-rejected.png',UPLOAD+'failed-media-no-asset.png',UPLOAD+'cancel-server-confirmed.png'])
add('upload-tasks-mobile','Uploads','手机上传任务与离线详情','upload-tasks-mobile-v2',UPLOAD+'mobile-upload-tasks.png','upload-tasks-review.md','A02',
    '390px单列任务、真实筛选计数、44px操作、独立底部详情与可见离线说明。',
    ['进行中包含暂停、等待原文件和待核验；全部页可显示完成/失败/取消，不沿用概念图示例任务。','关闭暂停本窗口传输，服务器已开始的检查继续；不承诺浏览器关闭后继续读本地文件。','已验视口没有横向溢出；虚拟键盘、系统安全区及全部移动设备未穷尽。'],
    [UPLOAD+'result.json',UPLOAD+'controls-result.json'],'K14 K43 K46 K50',status='state_implementation_subset',state='390×844真实三任务列表；离线和详情分别见补图',extra=[UPLOAD+'mobile-offline.png',UPLOAD+'mobile-details.png'])

BRIEF='../evidence/structured-brief-reference/'
add('reference-understanding','Reference','固定来源与参考用途','reference-understanding-desktop-v2',BRIEF+'desktop-image-reference.png','brief-reference-review.md','E03',
    '稳定绑定ID、源对象和固定版本、正负用途、真实原文/图片预览与显式更新来源。',
    ['主图是实际上传图片候选的固定构图引用，不改变对象采用；补图源对象更名/改文后仍显示冻结原文。','引用修改仅作用于后续输入，已提交制作输入保持固定。没有将概念权重当成供应商控制。','补验已通过真实源删除、SSE失效提示与显式解除；完整区域/时间理解地图、自动关系校正和全部访问失败组合仍待验。'],
    [BRIEF+'result.json',BRIEF+'supplemental.json'],'K17 K25 K32',state='真实固定图片候选引用；另外一个文字绑定保留旧源版本',extra=[BRIEF+'desktop-fixed-reference.png'])
add('brief-change','Brief','逐项决定需求变更','brief-change-desktop-v1',BRIEF+'desktop-partial-change.png','brief-reference-review.md','E01',
    '目标时长与画幅独立接受/拒绝，提交前明确将作的决定，历史修订保持不可变。',
    ['真实UI接受30秒改15秒、拒绝横屏改竖屏，最终15秒横屏。截图在页面滚动区，显示提交前两项决定与历史。','实现使用将接受/将拒绝，修正概念稿提交前就写已接受的歧义。','不自动修改作品、采用素材或剪辑；费用与排期仍待实际核对，未按时长伪造估算。'],
    [BRIEF+'result.json'],'K07 K14 K34 K36',state='两项独立决定待提交；真实结果由行为证据核验')
add('brief-reference-mobile','Brief','手机参考与离线草稿','brief-reference-states-v1',BRIEF+'mobile-reference.png','brief-reference-review.md','E01 E03',
    '390px单列参考编辑与真实图片、简报本机草稿、断网禁止服务器保存。',
    ['实际输入断网刷新后保留，保存禁用；页面滚动展示长表单，未照搬手机图中的虚构日期与计数。','真实双成员冲突保留本机草稿，查看最新不自动更换基线，390px显式确认可达。','补验已证明成员改为审核人后界面只读，直接提交同样被服务端拒绝；全部权限组合仍未穷尽。'],
    [BRIEF+'result.json',BRIEF+'supplemental.json'],'K05 K14 K15 K17 K50',status='state_implementation_subset',state='390×844真实固定图片引用；补图为断网刷新后仍在本机的简报草稿',extra=[BRIEF+'mobile-offline-draft.png'])

ASR='../evidence/real-transcription/'
TRANSCRIPT='../evidence/transcription-workface/'
add('transcript-source','Transcript','固定源转录与人工校正','transcript-desktop-v2',ASR+'desktop-real-transcript.png','transcript-review.md','E29 E34',
    '固定Take/hash与源时间范围、真实供应商转录候选、原始转录保留、独立改字与改时间。',
    ['主图为实际已有4.96秒TTS素材发送一次ASR后的非空供应商结果，时间在固定源范围内。','自动说话人标签未确认身份，供应商未给置信度则不编造；实际仅一段，不用概念稿四段填充。','校正/字幕主链另用明确标注的确定性PG转录fixture；这不证明真实ASR在所有语言、多人及长素材的质量。纸上剪辑/粗剪仍待实现。'],
    [ASR+'result.json',TRANSCRIPT+'result.json'],'K05 K22 K31 K32',state='真实供应商候选待审校；无同源时间线使用时字幕采用禁用',extra=[TRANSCRIPT+'desktop-original.png'])
add('transcript-caption-preview','Transcript','字幕映射与独立采用','transcript-states-v2',TRANSCRIPT+'desktop-caption-preview.png','transcript-review.md','E29 E34',
    '原始时间和字幕时间映射、回听后校正时间、固定项目/使用/转录修订、仅应用到选定使用位置。',
    ['实际浏览器和PG命令，转录初始内容由确定性fixture写入；没有对这张图宣称供应商识别质量。','真实租约与CAS下只改变usage1，usage2及对象采用保持；后续改字仅标相关字幕待复核，不覆盖字幕文案/时间。','补验含未知任务只读核验与真实双客户端冲突。长句页脚遮挡已修复，真实6秒成片使用普通点击完成字幕采用与导出；全部供应商异常组合仍待验。'],
    [TRANSCRIPT+'result.json',TRANSCRIPT+'supplemental.json','../evidence/real-opening/result.json'],'K14 K22 K31 K33 K34',status='state_implementation_subset',state='真实页面的确定性转录fixture，已校正时间并预览当前使用位置字幕')
rows[-1]['actualKind']='real_backend_seeded_fixture'
add('transcript-mobile','Transcript','手机转录与离线保护','transcript-mobile-v1',ASR+'mobile-real-transcript.png','transcript-review.md','E29 E34',
    '390px转录/来源/字幕单面板、原始文本对照、源时间SRT与离线禁止提交。',
    ['主图来自一次真实ASR；补图为确定性fixture的实际修订和离线保护，证据来源分开。','离线草稿按账户/项目/来源隔离持久化，重新打开保留原CAS基线与文字。改文字不剪媒体，保存修订不自动采用字幕。','当前390布局与冲突操作已验；所有手机键盘/读屏与全部供应商异常仍待独立验证。'],
    [ASR+'result.json',TRANSCRIPT+'result.json',TRANSCRIPT+'supplemental.json'],'K14 K22 K31 K50',status='state_implementation_subset',state='390×844真实ASR候选；补图为fixture修订与离线持久化输入',extra=[TRANSCRIPT+'mobile-transcript.png',TRANSCRIPT+'mobile-offline.png'])

# Keep the prompt register complete when new reviewed iterations arrive.
prompt_register=BASE/'prompt-register.md'
prompt_text=prompt_register.read_text(encoding='utf-8')
missing_prompts=[p for p in sorted((BASE/'prompts').iterdir()) if p.is_file() and f'(prompts/{p.name})' not in prompt_text]
if missing_prompts:
    prompt_text=prompt_text.rstrip()+'\n\n## 新增提示词（自动补全，仅登记文件，不表示采用）\n\n'+'\n'.join(f'- [{p.name}](prompts/{p.name})' for p in missing_prompts)+'\n'
    prompt_register.write_text(prompt_text,encoding='utf-8')

MEDIA='../evidence/real-media/'
add('media-generation','MediaProduction','按原文配音与文字视频','media-production-desktop-v1',MEDIA+'desktop-video-draft.png','media-production-review.md','E21 E23',
    '实际供应商参数、固定目标与正文、保存本机草稿、单个未采用声音或视频候选。',
    ['模型与参数来自当前能力描述，不照抄概念图的字数/时长。','真实语音4.96秒、视频4.458秒完成全片解码；价格未知明确未知。','长稿分段、句级声音工作台、音色库和参考生成不在本条范围。'],
    [MEDIA+'result.json',MEDIA+'playback-recheck.json'],'K05 K07 K14 K22',state='实际视频制作草稿；原记录分别完成真实音视频',extra=[MEDIA+'desktop-speech-draft.png',MEDIA+'speech-history-playback.png',MEDIA+'video-history-playback.png'])
add('media-receipt-recovery','MediaProduction','提交回执丢失后的原单核验','media-production-states-v2',MEDIA+'speech-response-lost.png','media-production-review.md','A14 A15',
    '提交前持久化完整请求，丢202回执后刷新保持固定输入，读回同一制作单。',
    ['真实服务已接收后中断响应；查询找回原任务，没有再次生成POST。','只读允许GET核验；404且无编辑权限保留待核验，不发POST。','协议恢复不代表生成质量，未取到票据的未知结果不自动重发。'],
    [MEDIA+'result.json',MEDIA+'playback-recheck.json','../studio/src/mediaSubmission.test.ts'],'K14 K15 K39',status='state_implementation_subset',state='真实提交结果未收到；后来原ID已完成',extra=[MEDIA+'speech-actual-playback.png'])
add('media-generation-mobile','MediaProduction','手机声音与视频制作','media-production-mobile-v2',MEDIA+'mobile-speech-layout.png','media-production-review.md','E21 E23',
    '390px单列参数、草稿保存与完整可达的44px操作，源正文保持原样。',
    ['首轮620px弹窗被否决；修复flex basis后左右边界实测0至390，旧失败截图保留。','视频没有虚构600字限制；音色是可编辑供应商ID，没有伪造音色列表。','虚拟键盘及所有设备安全区仍需补验。'],
    [MEDIA+'layout-recheck.json'],'K05 K07 K50',state='390×844实际语音草稿；视频补图',extra=[MEDIA+'mobile-video-layout.png'])

REFGEN='../evidence/reference-production/'
add('reference-character-production','ReferenceProduction','固定人物原图生成候选','reference-generation-desktop-v2',REFGEN+'desktop-character-ready.png','reference-generation-review.md','E13',
    '固定人物身份原件、确认用途、真实模型参数与一次提交；结果进入未采用候选。',
    ['页面实图原件为明确的确定性验收轮廓图，不作为人物模型质量证据。','当前只支持一个完整人物身份参考；区域、负向、强度和多图组合不冒充模型能力。','真实供应商首帧视频另有独立证据；人物参考协议和恢复链已测，人物视觉一致性仍待真实生成评审。'],
    [REFGEN+'ui-result.json',REFGEN+'backend-result.json',REFGEN+'README.md'],'K05 K07 K17 K25',state='真实固定图片与已确认绑定，尚未派发',extra=[REFGEN+'desktop-fixed-original-evidence.png'])
add('reference-first-frame-production','ReferenceProduction','首帧变化与原单核验','reference-generation-mobile-v2',REFGEN+'mobile-current-source-change.png','reference-generation-review.md','E24',
    '390px当前来源变化、旧核对图保留、显式重新核对、跟随首帧画幅及未知请求只读查询。',
    ['固定Take不因另一个采用版本误报变化；current引用改变则阻止旧输入提交。','真实一次H3首帧任务返回4.458秒1152×768视频，实际解码和浏览器播放通过，原图和输出SHA固定。','首轮JPEG元数据被过严拒绝发生在Run创建前；修复只检查实际EXIF方向后才提交一次。尾帧、动作/深度参考、多人物和音轨控制仍待实现。'],
    [REFGEN+'ui-result.json',REFGEN+'backend-result.json','../evidence/real-first-frame/result.json','../evidence/real-first-frame/result-initial-refusal.json'],'K14 K15 K17 K50',status='state_implementation_subset',state='390px真实来源变化；未知回执及真实作品另见补图',extra=[REFGEN+'mobile-unknown-get-only.png','../evidence/real-first-frame/actual-first-frame-playback.png'])

DELIVERY='../evidence/delivery-checklist/'
add('delivery-checklist','DeliveryRevision','Brief清单与固定交付文件','delivery-checklist-desktop-v1',DELIVERY+'desktop-three-bound-ready.png','delivery-checklist-review.md','D07 E01',
    '按稳定需求绑定真实正式MP4、封面和同源SRT，缺项预检、独立送审版本及清单基线。',
    ['实图为真实测试项目的三件文件，视频经实际Temporal渲染；文案和封面是验收数据，不声称作品质量。','已绑定不等于审核通过；字幕从所选正式成片的冻结快照生成。','本图证据只覆盖横屏MP4、PNG/JPG和SRT；横竖成片、工程与说明扩展另见DeliveryExtended，多数量和完整渠道规范仍待实现。'],
    [DELIVERY+'result.json',DELIVERY+'package-verification.json',DELIVERY+'README.md'],'K07 K14 K42 K46',state='三件真实文件已绑定、可送审；尚未成包')
add('delivery-fixed-review','DeliveryRevision','专属审核与不可变交付包','delivery-fixed-review-desktop-v1',DELIVERY+'desktop-fixed-files-detail.png','delivery-checklist-review.md','D02 D03 D08',
    '同一固定交付版本的全文件审核、实际指定成员决定、不可变manifest与可重复下载ZIP。',
    ['成员批准是测试账户实际操作，不冒充客户或用户批准。','下载包逐文件SHA与大小核验，MP4完整解码；新Brief不改旧包，两次ZIP字节相同。','仅内部鉴权下载，外部发布、公共分享、渠道上传和接收方确认尚未完成。'],
    [DELIVERY+'result.json',DELIVERY+'package-verification.json',DELIVERY+'final-visual.json'],'K25 K41 K42 K46',state='实际固定三件文件及同版SRT，批准后成包',extra=[DELIVERY+'desktop-1920-fixed-subtitles.png'])
add('delivery-receipt-states','DeliveryRevision','交付冲突与权限变化回执','delivery-checklist-states-v1',DELIVERY+'mobile-permission-refusal-retains-receipt.png','delivery-checklist-review.md','D07 D08',
    '保存基线冲突保留本机输入；已提交但回执丢失后撤权仍保存原身份，恢复权限核验同一命令。',
    ['此图记录历史POST重放核验的问题，不能证明当前只读查询行为；修复后的严格GET及独立重试见DeliveryExtended核验回执条目。','查看最新不自动重置基线，需明确重新核对；403不据此判定此前未提交。','全部辅助技术、设备安全区及权限组合仍待逐项验证。'],
    [DELIVERY+'supplemental.json',DELIVERY+'final-visual.json'],'K14 K15 K34 K50',status='state_implementation_subset',state='390px真实撤权后的原提交核验，不生成第二份交付')
add('delivery-mobile','DeliveryRevision','手机固定交付下载','delivery-checklist-mobile-v2',DELIVERY+'mobile-fixed-package-download.png','delivery-checklist-review.md','D07 D08',
    '390px单列要求和文件，正式固定包详情、审核与下载操作。',
    ['未绑定封面保持空态，实际文件来自真实Asset；尺寸要求与文件尺寸分开。','全屏宿主与44px操作已检查，图稿三列改为上下排列以保持可读。','旧包保持原Brief和原文件，不自动追随当前清单。'],
    [DELIVERY+'result.json',DELIVERY+'supplemental.json',DELIVERY+'final-visual.json'],'K25 K42 K50',state='390px已成包的真实内部下载入口')

SCRIPT='../evidence/script-coverage/'
add('script-structured','ScriptCoverage','稳定剧本分块与原稿保留','script-structured-desktop-v3',SCRIPT+'desktop-script-1440.png','script-coverage-review.md','E06 E07',
    '显式Fountain预览、原稿原样保留、稳定场次/动作/人物/对白/括注/转场块、绑定角色和显示场号。',
    ['当前为纯文本分块，不呈现未实现的B/I；原始富文本单独保留可下载。','显示场号不改变稳定块身份；保存正文不修改镜头采用、Take或Clip。','该批结构化稿之后已补直接TXT/Fountain文件入口，见ScriptFiles；外部修订匹配、分合块和完整格式互通仍待实现。'],
    [SCRIPT+'result.json',SCRIPT+'backend-tests.jsonl',SCRIPT+'README.md'],'K05 K07 K14',state='原生v7实库1440桌面；已保存结构和独立显示场号',extra=[SCRIPT+'desktop-script-1920.png',SCRIPT+'desktop-raw-original.png'])
add('script-coverage','ScriptCoverage','原文要求与具体素材覆盖','script-coverage-desktop-v2',SCRIPT+'desktop-coverage-confirmed.png','script-coverage-review.md','E07 E09',
    '原文固定引用、独立要求、镜头关联、具体Take人工确认，以及经编辑确认才应用的单镜提案。',
    ['实图人工确认来自明确测试夹具和实际图片，不声称艺术表达已通过用户审核。','已规划、有素材、人工确认是独立状态；原文、关联或采用版本改变会要求复核。','提案保持人工输入，未应用不产生镜头；尚无自动批量拆镜或Clip源区间覆盖。'],
    [SCRIPT+'result.json',SCRIPT+'supplemental.json',SCRIPT+'backend-tests.jsonl'],'K07 K14 K25',state='实际固定图片的人工确认记录；另有未应用提案补图',extra=[SCRIPT+'desktop-shot-proposal.png',SCRIPT+'adopted-take-changed-review-required.png',SCRIPT+'deleted-shot-retained-gap.png'])
add('script-coverage-mobile','ScriptCoverage','手机剧本与只读原文核对','script-coverage-mobile-v2',SCRIPT+'mobile-coverage.png','script-coverage-review.md','E06 E07',
    '390px单列分块和覆盖卡、自然换行、可达操作，以及真实reviewer读取引用时原文。',
    ['卡片优先主动作；底栏实际几何位于内容之后，不遮最后一张覆盖卡。','只读可复制和读取历史，写入控件禁用且服务器返回403。','全部输入法、虚拟键盘、设备安全区和辅助技术仍待验。'],
    [SCRIPT+'result.json',SCRIPT+'supplemental.json'],'K05 K46 K50',state='390×844实际覆盖卡；底栏与真实只读历史为补图',extra=[SCRIPT+'mobile-script.png',SCRIPT+'mobile-footer.png',SCRIPT+'mobile-readonly-historical-source.png'])
add('script-coverage-states','ScriptCoverage','剧本草稿与未知提交恢复','script-coverage-states-v2',SCRIPT+'desktop-cas-keeps-draft.png','script-coverage-review.md','E06 E07',
    '实际并发修订拒绝旧基线、本机草稿保留、断网重开、同命令回执核验与不可读素材阻止确认。',
    ['双客户端真实CAS冲突显示服务器和我的草稿；不自动重基或提交。','丢失真实已提交响应后只核验原命令；离线草稿不显示已保存。','完整跨项目来源审计历史UI和复杂选择性合并浏览器矩阵仍待完成。'],
    [SCRIPT+'result.json',SCRIPT+'supplemental.json',SCRIPT+'cleanup.json'],'K14 K15 K34',status='state_implementation_subset',state='实际双客户端冲突保留草稿；离线和素材不可读另有实图',extra=[SCRIPT+'mobile-offline-draft.png',SCRIPT+'mobile-source-needs-review.png',SCRIPT+'asset-unavailable-confirmation-blocked.png'])


SCRIPT_FILES='../evidence/script-files/'
add('script-file-import','ScriptFiles','文稿原件与保守分块导入','script-file-import-desktop-v2',SCRIPT_FILES+'desktop-import-preview.png','script-file-import-review.md','E06 E07',
    '直接选择UTF-8 TXT/Fountain，完整原件与语法规范化预览分开；明确空稿初始化或新建独立剧本。',
    ['图中智能识别用语未采用，实际仅保守识别明确语法，不翻译或扩写；大小和上限来自真实文件与服务端能力。','原件复用Upload/Asset保存；已有稳定块、采用版本及人工覆盖不被重新匹配或覆盖。','本批原生v10实测，尚非最终8089部署；外部修订匹配、分合块和完整Fountain/FDX互通仍待完成。'],
    [SCRIPT_FILES+'result.json',SCRIPT_FILES+'backend-tests.jsonl',SCRIPT_FILES+'README.md'],'K05 K07 K14 K27',state='1440真实117字节BOM/CRLF文件预览，尚未保存',extra=[SCRIPT_FILES+'desktop-import-preview-1920.png',SCRIPT_FILES+'desktop-import-new-object-success.png'])
add('script-file-mobile','ScriptFiles','手机文件预览与只读原件下载','script-file-import-mobile-v1',SCRIPT_FILES+'mobile-import-preview.png','script-file-import-review.md','E06 E07',
    '390px原文/分块切换、流式保存范围和明确确认；真实reviewer鉴权下载原文件与查看固定修订导出。',
    ['所有按钮至少44px，底部动作在内容之后；原件保留真实中文、emoji及换行字节。','只读选择/上传禁用且服务端403；原件和固定导出是GET读取，不将只读理解为禁止下载。','虚拟键盘、全部输入法、设备安全区及辅助技术矩阵仍待验。'],
    [SCRIPT_FILES+'result.json',SCRIPT_FILES+'README.md'],'K05 K07 K27 K46 K50',state='390真实保守分块预览；底栏和reviewer下载另有实图',extra=[SCRIPT_FILES+'mobile-import-footer.png',SCRIPT_FILES+'mobile-readonly-export.png'])
add('script-file-states','ScriptFiles','导入回执与Fountain保真检查','script-file-import-states-v1',SCRIPT_FILES+'desktop-fountain-export-check.png','script-file-import-review.md','E06 E07',
    '非法编码、固定提交未知/离线、上传成功后CAS拒绝；固定已保存修订导出、raw降级提示及无法保真阻止下载。',
    ['原件下载逐bytes核验；当前Fountain是明确选择的UTF-8/LF重建文件，内部ID、覆盖、角色绑定及富文本不随其导出。','实际已提交丢回执只GET恢复；真正未到达请求GET404后同commandId/payload重试；未知没有新建第二单入口。','原件保存和剧本创建是两个阶段，失败不假称回滚原件；不支持的注释等语法阻止Fountain，可另行导出纯文本。'],
    [SCRIPT_FILES+'result.json',SCRIPT_FILES+'backend-tests.jsonl',SCRIPT_FILES+'README.md'],'K07 K14 K15 K27 K34',status='state_implementation_subset',state='固定修订Fountain检查，raw文字保留并显式确认降级',extra=[SCRIPT_FILES+'mobile-invalid-encoding.png',SCRIPT_FILES+'mobile-import-unknown.png',SCRIPT_FILES+'mobile-import-offline-pending.png',SCRIPT_FILES+'desktop-original-saved-script-rejected.png',SCRIPT_FILES+'mobile-fountain-export-blocked.png'])

VOICE='../evidence/voice-studio/'
REAL_VOICE='../evidence/real-voice/'
add('voice-sentence-studio','VoiceStudio','稳定句段与按句试听采用','voice-studio-desktop-v2',REAL_VOICE+'desktop-two-real-adopted-sentences.png','voice-studio-review.md','E31',
    '声音角色固定配置、稳定句段ID、逐句制作与明确采用；只重做改过句，兄弟音频原件保持。',
    ['真实Qwen两句及一次单句重做成功，第一句Asset/SHA不变；截图只证明可见第一句和真实采用数量，第二句版本另有手机补图。','试听采用只改句段文档，不执行全局Take.select或改变时间线；旧声音仍为历史候选。','情绪、重音与生成语速当前未适配；发音词典只实现明确普通文字替换，另见Pronunciation。技术播放通过不等于真人听感/品牌发音评审。'],
    [VOICE+'ui-result.json',VOICE+'backend-result.json',VOICE+'README.md',REAL_VOICE+'result.json',REAL_VOICE+'README.md'],'K05 K07 K14 K25 K46',state='真实供应商两句独立采用；当前图显示第一句',extra=[REAL_VOICE+'mobile-old-sentence-cannot-adopt.png'])
add('voice-sentence-mobile','VoiceStudio','手机单句与固定原件拼接','voice-studio-mobile-v1',VOICE+'mobile-one-sentence-candidates.png','voice-studio-review.md','E31',
    '390px选择一个稳定句段、单句文字与配置；所有采用为当前版本时，按冻结顺序和停顿拼接声音候选。',
    ['主图使用明确的一秒确定性WAV验收fixture，不冒充模型声音；补图为真实Qwen结果的实际本地FFmpeg拼接。','真实拼接4.89秒等于2.24秒原句、250ms停顿及2.40秒新版；24kHz单声道WAV，不改原音频。','过期或缺采用禁止连听/拼接；字幕同步、ducking与响度目标尚未实现，全部移动辅助技术状态未验。'],
    [VOICE+'ui-result.json',REAL_VOICE+'result.json'],'K05 K25 K46 K50',state='390px当前单句；真实拼接播放器另见补图',extra=[REAL_VOICE+'mobile-real-assembled-audio.png'])
add('voice-sentence-states','VoiceStudio','旧方向保留与原回执只读核验','voice-studio-states-v1',VOICE+'mobile-archived-readonly-receipt.png','voice-studio-review.md','E31',
    '忙时保护输入、丢响应只查询原身份、404仍未知、归档只读仍可核验；旧采用不冒充新版制作完成。',
    ['状态图仅布局批准，实现已纠正“已提交=服务已接收”和制作中新版“已采用”等错误语义。','已提交声线配置丢回执经真实GET恢复；模型请求未知使用浏览器派发前abort fixture，不重复POST。','主图为实际归档只读；reviewer/撤权限制另有PG/HTTP证据，未冒称同张图为reviewer浏览器验收。'],
    [VOICE+'ui-result.json',VOICE+'backend-result.json',VOICE+'README.md'],'K14 K15 K34 K46 K50',status='state_implementation_subset',state='390px实际归档只读及原请求GET404',extra=[VOICE+'desktop-edited-sentence-retains-old-audio.png',VOICE+'mobile-unknown-receipt-get-only.png'])
add('voice-version-configuration','VoiceStudio','声音角色与固定配置新版本','voice-configuration-mobile-v3',VOICE+'mobile-voice-configuration.png','voice-studio-review.md','E31',
    '区分新建独立角色与已有角色新配置版本；从当前实际适配器目录选择声线、保存不发模型。',
    ['服务器生成真实版本号；v2保留v1且不隐式修改旧句配置。未知旧声线值保留并显示不支持，不自动换Cherry。','真实丢响应后输入保留、Escape阻止关闭、GET确认恰好一个新版本；表单纵向滚动，屏外按钮不算主图可见。','固定配置参数不保证供应商模型别名对应的权重永不改变；情绪和克隆声线没有假控件。'],
    [VOICE+'ui-result.json',VOICE+'backend-result.json'],'K05 K14 K15 K34 K50',state='390px新独立角色配置；目录与模型名称来自实际服务')

PAPER='../evidence/paper-edit/'
add('paper-edit','PaperEdit','按校正文字建立独立粗剪','paper-edit-desktop-v1',PAPER+'desktop-1920-editable-preview.png','paper-edit-review.md','E29 E27',
    '固定转录原件，选择、排序和精修源切口；预览后一次创建独立轨道、使用位置和字幕，可撤销。',
    ['实际音频和手工校正转录是明确验收夹具，不冒充ASR质量。','首次实现只创建与旧内容完全错开的新轨道，不移动B-roll或静音旧音轨。','跨源粗剪、原使用范围替换、语义删除及全专业纸上剪辑仍待完成。'],
    [PAPER+'result.json',PAPER+'backend-result.json',PAPER+'README.md'],'K14 K22 K29 K46',state='1920真实独立提案与精修切口',extra=[PAPER+'desktop-proposal-cut-preview.png'])
add('paper-edit-mobile','PaperEdit','手机试听切口与应用','paper-edit-mobile-v1',PAPER+'mobile-cut-confirmed-apply-reachable.png','paper-edit-review.md','E29',
    '逐条核对实际切口与源时间跳跃，听过并确认后应用；390px按钮可达。',
    ['逐项确认来自实际切口检查；未计算的波形不显示。','应用2.35秒来自1.25+1.10秒源片段，保留原字幕/Take/Clip。','只验当前390视口与触控尺寸，全部设备和输入法仍待验。'],
    [PAPER+'result.json',PAPER+'final-visual.json'],'K22 K29 K50',state='实际试听与确认后，44px应用按钮完全可见',extra=[PAPER+'mobile-applied.png'])
add('paper-edit-states','PaperEdit','粗剪基线与未知回执','paper-edit-states-v2',PAPER+'mobile-permission-refusal-still-unknown.png','paper-edit-review.md','E29',
    '源和提案CAS、重叠范围拒绝、离线草稿、真实丢回执后撤权保留原身份。',
    ['403不能据此宣称原操作未发生，恢复权限后查询同一原命令。','服务器新修订必须明确核对；只读不能创建新提案或应用。','设计图中的全部异常组合不因已有单组证据视为通过。'],
    [PAPER+'supplemental.json',PAPER+'receipt-wording.json',PAPER+'final-visual.json'],'K14 K15 K34',status='state_implementation_subset',state='实际撤权后原命令仍待核验')

EXTENDED='../evidence/delivery-extended/'
add('delivery-multiple-aspects','DeliveryExtended','横竖成片与六件交付文件','delivery-extended-desktop-v1',EXTENDED+'desktop-ready-six-files.png','delivery-extended-review.md','D07 D08',
    'Brief明确文件角色、实际尺寸、画幅与数量，匹配横竖成片、封面、字幕、说明及可编辑工程，固定同一审核轮。',
    ['横竖版均由实际Temporal/FFmpeg渲染；竖版黑边为技术画幅适配，不冒充构图审核通过。','新版说明形成新交付修订，不继承原批准；原ZIP哈希不变。','多件数量、更多编码格式、外部发布与接收回执仍待完成。'],
    [EXTENDED+'result.json',EXTENDED+'README.md'],'K07 K14 K42 K46',state='实际六件绑定齐备，尚未送审')
add('delivery-source-inventory','DeliveryExtended','固定快照的可编辑工程与依赖','delivery-extended-mobile-v2',EXTENDED+'mobile-source-inventory.png','delivery-extended-review.md','D07 D08',
    '从选中正式成片的固定快照收集编辑对象与原件，来源清单分开原件总长和具体使用范围。',
    ['原件实际6秒，使用源1–3秒；不裁去未使用原件部分。','生成前不展示ZIP假hash/大小；不嵌套旧交付辅助包，实际依赖则明确拒绝。','当前源原件合计与最终ZIP各受100MiB限制，不静默删减素材凑包。'],
    [EXTENDED+'result.json',EXTENDED+'README.md'],'K25 K42 K50',state='390固定来源清单、实际原件hash和源范围',extra=[EXTENDED+'desktop-source-inventory.png'])
add('delivery-notes-mobile','DeliveryExtended','手机说明编辑与交付动作','delivery-extended-mobile-v1',EXTENDED+'mobile-notes-and-save.png','delivery-extended-review.md','D07 D08',
    '明确UTF-8正文、语言人工标注和保存基线，说明固定后与其它文件一起审核。',
    ['说明只按原文显示，不执行Markdown中的HTML。','截图主图只展示说明输入；实际保存/固定按钮可达见补图。','当前仅受支持TXT/Markdown，格式角色不匹配继续作为缺项。'],
    [EXTENDED+'result.json',EXTENDED+'supplemental.json'],'K07 K14 K50',state='390说明输入及人工语言标注',extra=[EXTENDED+'mobile-footer-reachable.png'])
add('delivery-requirement-controls','DeliveryExtended','交付角色与成对宽高要求','delivery-extended-controls-v1',EXTENDED+'desktop-brief-role-dimensions.png','delivery-extended-review.md','E01 D07',
    '文件角色与格式明确匹配，可选宽高必须一起填写，外层Brief修订才保存要求。',
    ['弹窗加入简报草稿，不隐式发布简报版本。','宽或高只填一项保留输入并显示具体错误；手机44px直接数值输入。','所有审批成员来自真实项目，设计图中的固定文件与人数不作为事实。'],
    [EXTENDED+'controls.json',EXTENDED+'README.md'],'K05 K07 K14 K50',state='真实Brief字段和单维缺失错误',extra=[EXTENDED+'desktop-brief-one-dimension-rejected.png',EXTENDED+'mobile-brief-role-dimensions.png',EXTENDED+'mobile-brief-modal-footer.png'])

add('delivery-query-and-retry','DeliveryExtended','核验回执与显式重试分开','delivery-recovery-states-v2',EXTENDED+'mobile-receipt-not-found-explicit-retry.png','delivery-extended-review.md','D07 D08',
    '核验只GET；暂未找到保持原身份，可写且同原操作者才提供独立重试，仍使用完全相同命令。',
    ['旧核验按钮POST重放的问题已修，旧supplemental截图仅保留历史问题，不用作新策略证明。','实际未到达提交经GET404后双击重试只有一次服务端变更；离线两个动作均禁用。','独立五组浏览器只有GET；其中401/403是网络fixture，真实viewer权限由另行PG/HTTP测试覆盖。'],
    [EXTENDED+'explicit-retry-result.json','../evidence/delivery-receipt-audit/independent-network-result.json','../evidence/delivery-receipt-audit/actual-http-result.json','../evidence/delivery-receipt-audit/README.md'],'K14 K15 K34 K50',status='state_implementation_subset',state='真实GET404后的原身份显式重试',extra=[EXTENDED+'mobile-recovery-offline-disabled.png',EXTENDED+'mobile-explicit-retry-confirmed.png','../evidence/delivery-receipt-audit/readonly-404.png','../evidence/delivery-receipt-audit/readonly-200.png'])

CAPTION='../evidence/caption-layout/'
CAPTION_RELEASE='../evidence/production-release-2026-09-16-caption/caption-release-result.json'
add('caption-layout','CaptionLayout','字幕正文与固定字体排版','caption-layout-desktop-v1',CAPTION+'browser/desktop-final-controls.png','caption-layout-review.md','E34 E27',
    '单条正文/人工分行/时间、两套固定字体SHA、字号/颜色/描边、九宫格/X/Y/安全边距；透明预览和固定snapshot正式导出同规则。',
    ['主图为v14真实手工字幕夹具，中性底色没有假装素材；6%Serif与修改颜色来自真实控件。','图稿4.2%、示例计数和素材照片不作为固定产品数据；字号em与实际墨迹区别明确。','安全区是用户规则；实际画幅裁切独立阻止。自动断句、跨字幕字形相交、多语言/RTL和自动遮挡检测仍待完成。'],
    [CAPTION+'README.md',CAPTION+'browser/result.json',CAPTION+'browser/controls-result.json',CAPTION+'renderer/formal-comparison.json',CAPTION_RELEASE,'../backend/internal/httpapi/caption_layout_test.go'],'K05 K07 K27 K31 K32',state='原生v14真实控件修改；横竖FFmpeg及Linux生产Temporal成片另有实证',extra=[CAPTION+'browser/desktop-initial-1920.png',CAPTION+'browser/mobile-changed-style.png',CAPTION+'renderer/final-1280x720.png',CAPTION+'renderer/final-720x1280.png'])
add('caption-glyph-mobile','CaptionLayout','手机全画幅与实际字形局部','caption-layout-mobile-detail-v1',CAPTION+'browser/mobile-glyph-detail.png','caption-layout-review.md','E34',
    '390正文/样式/检查、44px九宫格/输入/颜色、完整画幅等比显示、同PNG按原始界面像素裁切和真实横滚。',
    ['root独立亲看设计及实际局部图后有限批准；局部只检查文字/描边，不能证明安全区或画面遮挡。','实际PNG不重新排字；1输出像素按1CSS像素显示，不声称物理设备像素恒等。','图稿假箭头不采用；超宽真实横滚，被裁部分明确标注只含画幅内可见部分。'],
    [CAPTION+'browser/controls-result.json',CAPTION+'README.md'],'K07 K14 K27 K31',state='原生v14真实Serif字形局部，390无水平页面溢出',extra=[CAPTION+'browser/mobile-glyph-scroll-clipped.png',CAPTION+'browser/mobile-footer.png',CAPTION+'browser/mobile-style-controls.png'])
add('caption-layout-states','CaptionLayout','字幕越界、草稿与原回执恢复','caption-layout-states-v1',CAPTION+'browser/mobile-unknown.png','caption-layout-review.md','E34',
    '真实已提交与未到达两类未知同单核验、CAS本机/服务器版本分开、离线重开、只读GET预览/回执、缺字及阅读提示。',
    ['主图保留v13的真实未知响应场景；v14负坐标边界和局部辅助由增量证据单独记录。','GET404不是未送达确认；可写时仅以原命令身份及payload显式重试。只读不发送POST。','字幕来源needsReview不会因排版保存变绿；手工改时间继续置待复核。未验证状态与全部语言规范仍pending。'],
    [CAPTION+'browser/result.json',CAPTION+'browser/controls-result.json','../backend/internal/httpapi/caption_layout_test.go',CAPTION+'renderer/outside-frame-measured.json'],'K14 K15 K27 K31 K34',state='真实丢回执/冲突/只读/离线，有限状态子集',status='state_implementation_subset',extra=[CAPTION+'browser/desktop-conflict-keeps-both.png',CAPTION+'browser/mobile-readonly.png',CAPTION+'browser/mobile-offline.png',CAPTION+'browser/desktop-missing-glyph.png',CAPTION+'browser/mobile-reading-warnings.png'])

PROJECT_STAGES='../evidence/project-list-lifecycle/'
add('project-list-stage-summary','ProjectStages','项目列表与首页同源阶段','project-list-lifecycle-v2',PROJECT_STAGES+'desktop-list.png','project-list-lifecycle-review.md','P01 P04',
    '按指定方案真实阶段、负责人、截止、暂停筛选；有界摘要读取；网格/列表与明确打开总览。',
    ['实际来自三个隔离空白验收项目，0对象与名字均为真实数据，不填概念海报。','阶段复用ProjectOverview，文件生成/审核成包不能推断实际提供；已提供仍待接收确认。','未读取或失败项目保持未知且不排除；单项错误截图使用明确网络夹具，重试读取真实后端。跨项目分工和接收确认未包含。'],
    [PROJECT_STAGES+'result.json',PROJECT_STAGES+'supplemental.json',PROJECT_STAGES+'README.md','../backend/internal/data/project_lifecycle_summaries_test.go','../backend/internal/httpapi/project_lifecycle_test.go'],'K07 K10 K14 K44',state='native v16真实项目阶段；测试项目随后归档',extra=[PROJECT_STAGES+'desktop-grid.png',PROJECT_STAGES+'home-tracked-stage.png',PROJECT_STAGES+'desktop-partial-summary-keeps-unknown.png'])
add('project-list-stage-mobile','ProjectStages','手机阶段筛选与离线缓存方案','project-list-lifecycle-mobile-v2',PROJECT_STAGES+'mobile-card-and-action.png','project-list-lifecycle-review.md','P01 P04',
    '390单列卡片、展开六项筛选、44px控件；明确上次读取；离线打开已缓存的确切方案画布。',
    ['生成图三栏是独立状态板，实际手机逐屏显示，不照图缩小文字。','在线摘要和缓存旧值分别标记；没有缓存时不提供虚假的离线作品。','补图缓存画布为空是真实专用项目；v17修复显式canvas目标与关闭全宽检查器。所有测试项目已归档，补测没有领域写命令。'],
    [PROJECT_STAGES+'result.json',PROJECT_STAGES+'supplemental.json',PROJECT_STAGES+'home-mobile-check.json',PROJECT_STAGES+'README.md'],'K07 K10 K14 K44 K50',state='390实际卡片与底部动作；离线/目标导航另有补图',extra=[PROJECT_STAGES+'mobile-normal.png',PROJECT_STAGES+'mobile-filter-bottom.png',PROJECT_STAGES+'mobile-offline-cached.png',PROJECT_STAGES+'mobile-opened-local-snapshot.png'])

PRONUNCIATION='../evidence/pronunciation/'
add('pronunciation-dictionary','Pronunciation','项目发音词典与完整送读核对','pronunciation-desktop-v1',PRONUNCIATION+'desktop-two-lines-default-unselected.png','pronunciation-review.md','E31',
    '项目/方案独立不可变词条版本，原文、读音说明与实际送读分开，真实受影响句默认空选。',
    ['只有明确普通文字替换适配，不宣称Qwen支持音素/SSML/说明指令。','三栏实际几何边界已补测；没有音频时不填假试听、时长或已采用。','另由root实际执行一次TTS：原文ORAFO保持，冻结送读欧拉佛，得到1.36秒未采用WAV；完整解码、SHA和播放通过，不代表人工声学审核。'],
    [PRONUNCIATION+'README.md',PRONUNCIATION+'ui-result.json',PRONUNCIATION+'backend-result.json','../evidence/real-pronunciation/result.json','../evidence/real-pronunciation/README.md'],'K05 K07 K14 K46',state='真实2句命中、未默认确认；真实TTS另有补图',extra=['../evidence/real-pronunciation/desktop-real-voice-candidate.png','../evidence/real-pronunciation/mobile-real-voice-candidate.png'])
add('pronunciation-entry-controls','Pronunciation','原文匹配与显式普通文字替换','pronunciation-controls-v1',PRONUNCIATION+'desktop-actual-term-form.png','pronunciation-review.md','E31',
    '当前词条编辑、可选人工说明、受支持适配和来自真实已保存句的本地文字预览。',
    ['仅中心表单获准；生成背景导航、日期和读音说明必填星号未采用。','上限来自实际后端，未照图加入500或200字符限制。','当前图仅可见字段与文字预览，底部可达动作另由实际脚本与手机图覆盖。'],
    [PRONUNCIATION+'recovery-result.json',PRONUNCIATION+'README.md'],'K05 K07 K14',state='实际未保存草稿与真实例句，未生成声音')
add('pronunciation-mobile','Pronunciation','手机完整原句与固定声线核对','pronunciation-mobile-v3',PRONUNCIATION+'mobile-full-source-and-reading.png','pronunciation-review.md','E31',
    '390纵向显示每句完整原文、实际送读、声线配置、词条版本及Unicode码点半开范围。',
    ['每句均完整卡片，不用设计示意下一句摘要代替人工确认。','当前确认仅针对文字输入，不能作为声音品质或品牌发音批准。','其他设备、输入法与辅助技术完整矩阵仍待验。'],
    [PRONUNCIATION+'ui-result.json'],'K05 K14 K50',state='真实已确认送读；新勾选仍为空')
add('pronunciation-states','Pronunciation','来源变化与原提交GET核验','pronunciation-states-v1',PRONUNCIATION+'mobile-readonly-404-preserves-draft.png','pronunciation-review.md','E31',
    '来源变化保留选择但禁提交；真实丢回执与未到达fixture分开，只读仍GET原命令且404不重发。',
    ['主图实际项目已归档；不是虚构reviewer登录。','原提交未到达为网络fixture，实际提交丢回执则先route.fetch写入服务器再abort响应。','交叠与不支持意图的执行阻止有领域测试；不以状态板宣称所有组合均有真实浏览器证据。'],
    [PRONUNCIATION+'ui-result.json',PRONUNCIATION+'backend-result.json'],'K14 K15 K34 K50',status='state_implementation_subset',state='归档只读+原提交GET404，输入身份保留',extra=[PRONUNCIATION+'desktop-concurrent-source-retains-selection.png',PRONUNCIATION+'mobile-committed-response-lost.png'])
add('pronunciation-recovery-withdraw','Pronunciation','三方草稿基线与固定版本停用','pronunciation-recovery-withdraw-v1',PRONUNCIATION+'desktop-three-way-local-draft-review.png','pronunciation-review.md','E31',
    '真实旧基线/GET当前/本机字段分开；明确核对只改变本机保存基线，单独CAS保存。停用保留历史并重核受影响句。',
    ['旧记录没有基线明确标未保留，不从当前服务器反推。','无法保证完整停用后文字时不模拟，停用后GET服务器完整预览再确认。','再次服务器变更清除核对；暂存草稿不因停用或句段确认被清掉。'],
    [PRONUNCIATION+'recovery-result.json',PRONUNCIATION+'README.md'],'K14 K15 K34 K50',state='真实双客户端v1/v2/本机三方字段，默认不确认',extra=[PRONUNCIATION+'desktop-withdraw-exact-current-version.png',PRONUNCIATION+'mobile-withdrawn-history-requires-confirmation.png'])

add('pronunciation-local-draft','Pronunciation','明确放弃尚未提交的本机草稿','pronunciation-local-draft-v1',PRONUNCIATION+'mobile-explicit-local-draft-discard.png','pronunciation-review.md','E31',
    '暂存返回保留字段；明确放弃需再次确认，只清本机编辑草稿。未知原提交不能放弃，核验仍只GET。',
    ['图稿只批准底部三动作、明确本机确认和unknown禁放弃区；擅加原文/上次确认/200计数未实施。','实际before-after服务器词典与全部句段一致，未清除其他所选句段或任何音频。','测试项目已归档，没有修改真实示例或发付费模型。'],
    [PRONUNCIATION+'recovery-result.json',PRONUNCIATION+'ui-result.json',PRONUNCIATION+'README.md'],'K14 K15 K34 K50',state='390放弃前二次确认；返回可继续编辑，明确放弃仅清本机')


BRAND='../evidence/brand-kits/'
add('brand-kit-master','BrandKits','品牌草稿与不可变发布','brand-kit-desktop-v2',BRAND+'desktop-saved-draft.png','brand-kit-review.md','E04',
    '工作区品牌目录、原件与变体、已存草稿revision/hash明确发布；项目固定版本与本机输入分开。',
    ['实际为240×96、355B的明确RGBA像素fixture，不是生成稿的示例Logo；元信息由同一实际原件读取。','发布不等于客户批准或权利授权；目录使用当前workspace成员角色，没有逐客户ACL。','本机未保存禁止发布旧服务器内容；完整Canon/Memory/Harness品牌规则编译和全部品牌资产格式仍未完成。'],
    [BRAND+'README.md',BRAND+'result.json','../backend/internal/httpapi/brand_kit_test.go'],'K05 K07 K12 K14 K17 K32 K43',state='native已保存草稿；未发布新内容，不制造假品牌原件',extra=[BRAND+'desktop-pinned-logo.png'])
add('brand-kit-rule-controls','BrandKits','色彩、字体引用与品牌规则','brand-kit-controls-v2',BRAND+'supplemental/mobile-font-reference.png','brand-kit-review.md','E04',
    '真实色彩/字体引用、按完整原件框高度的留白、数字最小尺寸、印刷仅记录、口吻与禁用项。',
    ['主图是390实际引用控件，不冒充桌面概念板所有控件同时出现。','未安装字体不显示冒充原字体的样张；部署字体引用不自动改变字幕或设计。','非法HEX保留输入并禁止保存；禁用项只是保存规则，不承诺已自动检测所有生成结果。'],
    [BRAND+'supplemental/result.json',BRAND+'README.md'],'K05 K06 K07 K09 K14 K27',state='390未安装字体仅引用，完整字段可读',extra=[BRAND+'mobile-invalid-color.png'])
add('brand-kit-mobile','BrandKits','手机固定原件与明确制作','brand-kit-mobile-v2',BRAND+'mobile-rules-and-primary-action.png','brand-kit-review.md','E04',
    '390单列固定版本、原件SHA/尺寸、只读规则、加入图层为主要动作、下载为次级。',
    ['实际品牌规则来自同一PNG fixture，25%为本次输入，不是平台通用要求。','比例/原色/100%不透明度不可取消；留白检查画布与图层矩形，明确不查照片内部或自动对比度。','仅部分移动控件、readonly与offline状态有证据；完整设备/键盘/辅助技术矩阵仍待验。'],
    [BRAND+'result.json',BRAND+'upload/result.json',BRAND+'README.md'],'K03 K06 K14 K32 K43 K50',state='390真实固定v1原件与规则，44px可达主动作',extra=[BRAND+'mobile-pinned-logo.png',BRAND+'mobile-readonly.png',BRAND+'upload/mobile-upload-recovered-draft.png'])
add('brand-kit-states','BrandKits','逐项目升级、异常与独立本机草稿','brand-kit-states-v2',BRAND+'desktop-upgrade-impact.png','brand-kit-review.md','E04',
    '升级只改变当前项目以后采用的版本；现有图层/另一项目保留原版，GET回执/CAS/损坏记录保留真实原身份。',
    ['已用两实际项目验证v2仅升级其中一个；旧层v1不伪装自动替换。','提交丢回执与未送达GET404分开；只读仅GET，显式重试原ID/payload/CAS。','本机草稿控件复用已批准local-drafts-concurrency-v1；两标签每表单ID，外来GET不清当前输入或保存基线。尚未验全部浏览器/配额组合。'],
    [BRAND+'result.json',BRAND+'supplemental/result.json',BRAND+'local-drafts/result.json',BRAND+'README.md','local-drafts-review.md'],'K14 K15 K34 K35 K46 K50',state='真实当前项目升级影响；另有已提交/404/CAS/双标签恢复补证',status='state_implementation_subset',extra=[BRAND+'supplemental/desktop-cas-both-versions.png',BRAND+'supplemental/desktop-unknown-get404.png',BRAND+'local-drafts/desktop-same-kit-receipt-preserves-cas-base.png',BRAND+'local-drafts/mobile-brand-draft-library.png'])
add('brand-kit-placement','BrandKits','精确原件的图层放置与真实留白错误','brand-kit-placement-v1',BRAND+'desktop-placement.png','brand-kit-review.md','E04 E15',
    '冻结品牌版本和PNG SHA，真实画板渲染器预览不创建Asset/Take，明确采用后保留brandRef并服务端校验。',
    ['实际1:1原件alpha全一致、非透明RGB最大差0；此fixture结果不等于任意缩放逐像素相同。','固定原比例/颜色/不透明度不做可取消开关；SVG无PNG合成变体明确禁用。','归档源不能新增采用，旧targetAssets仍可下载；复杂替换/旋转/滤镜/矢量与印刷链未开放。'],
    [BRAND+'result.json',BRAND+'supplemental/result.json','../backend/internal/domain/brand_kit_test.go','../backend/internal/httpapi/brand_kit_test.go',BRAND+'README.md'],'K06 K14 K17 K26 K32 K46',state='同renderArtboard真实预览，尚未明确采用',extra=[BRAND+'supplemental/mobile-placement-error.png',BRAND+'supplemental/mobile-placement-controls.png',BRAND+'supplemental/desktop-missing-png.png'])

COLLECTIONS='../evidence/collections/'
COLLECTIONS_EXTRA=COLLECTIONS+'supplemental/'
LOCAL_DRAFTS='../evidence/local-drafts/'
VOICE_DRAFTS='../evidence/voice-local-drafts/'
add('creative-collections','Collections','手动、条件与混合作品集合','collections-desktop-v2',COLLECTIONS+'desktop-mixed-real-members.png','collections-review.md','P16',
    '版本化定义、字面条件、手动并集与排除、固定对象顺序；当前结果与本次明确勾选范围分开。',
    ['主图是用户已勾选四对象后的实际状态；初始默认为空选，不能将图示勾选写成默认行为。','没有媒体原件的对象使用空素材图标，不将生成稿照片变成用户素材。','未实现自然语言查询、语义条件与全部复杂查询；保存集合不制作、不采用、不改变Clip或叙事顺序。'],
    [COLLECTIONS+'result.json',COLLECTIONS_EXTRA+'result.json',COLLECTIONS+'README.md','../backend/internal/data/collections_test.go'],'K05 K07 K10 K18 K46',state='native实际混合四对象，已保存定义与本次选择独立',extra=[COLLECTIONS+'desktop-new-match-unchecked.png'])
add('creative-collection-controls','Collections','条件、固定顺序与明确摆放','collections-controls-v1',COLLECTIONS+'desktop-placement-confirmation.png','collections-review.md','P16',
    '条件编辑、手动包含、排除恢复、上下移、模式切换、只补明确子集缺失的画布摆放。',
    ['实际摆放为右侧单横行，已有用户位置与隐藏状态保持；不使用名义卡高安排可能重叠的第二行。','空名但有成员或规则同样保留草稿，切换需要确认；无规则动态集合明确匹配当前方案全部对象。','只证明链接脚本中的控件与数据不变量，不将状态板全部组合视为完成。'],
    [COLLECTIONS+'result.json',COLLECTIONS_EXTRA+'result.json',COLLECTIONS_EXTRA+'README.md'],'K05 K07 K14 K18 K46',state='真实只增加一项摆放的明确确认',extra=[COLLECTIONS_EXTRA+'desktop-empty-name-member-switch-confirmation.png',COLLECTIONS_EXTRA+'desktop-saved-up-down-order.png',COLLECTIONS_EXTRA+'desktop-excluded-member-retained.png',COLLECTIONS_EXTRA+'desktop-dynamic-empty-rules-all-match.png'])
add('creative-collection-mobile','Collections','手机结果与只读本机选择','collections-mobile-v2',COLLECTIONS_EXTRA+'mobile-viewer-read-and-local-select.png','collections-review.md','P16',
    '390单面板结果、独立44px动作、真实viewer读取和本机选区；写集合与添加摆放保持禁用。',
    ['主图来自真实viewer登录，直接保存POST由后端403拒绝；本机选中两个真实BoardItem没有领域写入。','存在缺失引用仍保留原ID，完整警告另见桌面补图；不替换或静默移除。','只验当前390与实际触控尺寸，不据此承诺所有设备、输入法和辅助技术矩阵。'],
    [COLLECTIONS_EXTRA+'result.json',COLLECTIONS_EXTRA+'README.md',COLLECTIONS+'result.json'],'K07 K14 K18 K46 K50',state='390实际viewer、两项本地选择与缺失引用',extra=[COLLECTIONS+'mobile-results-full-action-rows.png',COLLECTIONS+'mobile-offline-local-definition.png'])
add('creative-collection-states','Collections','来源变化、原回执与缺失身份','collections-states-v1',COLLECTIONS_EXTRA+'desktop-get404-before-explicit-retry.png','collections-review.md','P16 P11',
    '未知核验只GET；真实404后单独同身份重试，离线与CAS保留草稿，缺失对象身份仍可检查。',
    ['真实已提交丢回执与送达前abort分开；明确重试保留原commandId、完整body和CAS，不建立新请求。','两个浏览器标签各自独立稿身份；外来回执只标记原稿，不能清当前输入或修改旧基线。','16组集合主/补充与共用草稿8组分别登记，503读取失败是明确网络fixture。正式8089部署复验待完成。'],
    [COLLECTIONS+'result.json',COLLECTIONS_EXTRA+'result.json',LOCAL_DRAFTS+'result.json',LOCAL_DRAFTS+'README.md'],'K14 K15 K34 K46',status='state_implementation_subset',state='真实原GET404与显式重试分开',extra=[COLLECTIONS+'desktop-cas-keeps-local-definition.png',COLLECTIONS_EXTRA+'desktop-missing-reference-keeps-identity.png',COLLECTIONS_EXTRA+'desktop-delayed-list-keeps-new-input.png'])
add('local-draft-library','LocalDrafts','独立本机草稿与原回执归属','local-drafts-concurrency-v1',LOCAL_DRAFTS+'desktop-unknown-404-protects-library.png','local-drafts-review.md','P11',
    '按当前身份与工作面列出实际来源/保存时间；重开或恢复建立新副本，原稿保持，回执绑定确切稿ID及修订。',
    ['仅复用生成图的共用控件；不照抄混淆作品集合/发音词典的示例标签，也不暗示其它标签在线。','损坏旧记录保留完整原字节，仅供复制备份；没有可执行的假空稿。','两标签/API/PG七组与503受控网络一组分开；配额、所有浏览器与跨设备同步未全面验收。'],
    [LOCAL_DRAFTS+'result.json',LOCAL_DRAFTS+'README.md','../studio/src/localDraftJournal.test.ts'],'K14 K15 K34 K46 K50',status='shared_controls_subset',state='真实404未确认，恢复禁用但只读核验仍可用',extra=[LOCAL_DRAFTS+'mobile-pronunciation-independent-draft-library.png',LOCAL_DRAFTS+'desktop-collections-foreign-receipt-preserves-input.png',LOCAL_DRAFTS+'desktop-pronunciation-foreign-receipt-preserves-input.png',LOCAL_DRAFTS+'desktop-corrupt-legacy-preserved.png'])
add('voice-local-drafts','VoiceStudio','声音全文草稿与制作回执隔离','local-drafts-concurrency-v1',VOICE_DRAFTS+'mobile-full-script-local-library.png','voice-local-drafts-review.md','E31 P11',
    '完整两句、固定声线、停顿与未保存配置独立暂存；文稿命令和Run绑定本机稿，另一回执不清当前输入。',
    ['复用已批准控件，不新增制作执行器；根代理独审两张390实际图通过。','六组真实两标签/API/PG包含确定性WAV的本地Temporal/FFmpeg拼接；唯一声音生成POST在API前拦截，不能冒充真实模型验收。','原声音四组回归通过，原真实样例和采用状态未改；完整浏览器/配额组合与正式8089部署仍待验。'],
    [VOICE_DRAFTS+'result.json',VOICE_DRAFTS+'README.md',VOICE+'ui-result.json','../studio/src/voiceSubmission.test.ts'],'K14 K15 K25 K34 K46 K50',status='state_implementation_subset',state='390完整双句和实际固定配置，恢复产生独立副本',extra=[VOICE_DRAFTS+'mobile-unknown-run-blocks-restore.png',VOICE_DRAFTS+'desktop-other-command-receipt-retains-two-lines.png',VOICE_DRAFTS+'desktop-other-run-receipt-retains-script.png'])

VOICE_IMPORTED='../evidence/voice-imported-originals/'
add('voice-imported-originals','VoiceStudio','导入声音原件与来源记录','voice-imported-originals-v1',VOICE_IMPORTED+'desktop-imported-source-expanded.png','voice-imported-originals-review.md','E31',
    '当前对象的归档声音原件可独立播放和展开来源；不依归档文字或旧身份自动关联当前句段，不增加采用动作。',
    ['生成图仅批准嵌入式原件区、来源折叠、390单列及真实播放错误，不新增图中侧栏/口号/底导航。','原生三组来自真实ZIP和既有供方音频，SHA/播放/键盘/390通过；404为明确网络夹具，内容与制作写入为零，presence心跳另计。','按当前渲染句段与服务器记录交集排除已显示旧采用；删除组合仅代码复核，不伪称单独浏览器验收。正式8089前端小补三组与SW缓存返回profile已验；不新增模型调用或隐式采用，非空journal升级未据此验收。'],
    [VOICE_IMPORTED+'result.json',VOICE_IMPORTED+'README.md','../scripts/e2e-voice-imported-originals.mjs','../evidence/real-pronunciation-production/result.json','../evidence/production-release-2026-09-16-workspace/voice-originals-fix/shell-upgrade-results.json'],'K05 K14 K15 K25 K50',status='state_implementation_subset',state='原生真实未采用导入声音、展开来源；另有正式8089/手机/受控404补证',extra=[VOICE_IMPORTED+'mobile-imported-source-expanded.png',VOICE_IMPORTED+'mobile-imported-original-player.png',VOICE_IMPORTED+'mobile-playback-error-preserves-original.png','../evidence/real-pronunciation-production/desktop-imported-audio-needs-reading-review.png','../evidence/real-pronunciation-production/mobile-dictionary-review-required.png'])

ENTITY_DETAILS='../evidence/entity-details-production/'
add('entity-details-desktop','EntityDetails','独立身份、状态与固定原件','entity-details-desktop-v3',ENTITY_DETAILS+'desktop-fixed-identity.png','entity-details-review.md','E04 E05',
    '身份与服装/表情/姿势分别保存；固定资料Take与当前采用分开，保存、确认及候选采用各自明确。',
    ['原件是实际上传的测试森林PNG，只验证Take/Asset身份与读取，不证明角色外貌。','普通正文保留为未整理资料；未确认和未知不被推断成事实。','完整系列正史、跨项目影响和所有状态组合待完成，新版8089已独立复验同组7+2与补拍，仍只计当前子集。'],
    [ENTITY_DETAILS+'result.json',ENTITY_DETAILS+'README.md','entity-details-contract.md'],'K05 K07 K14 K25 K32',state='生产8089真实身份确认v1，固定Take1而对象采用Take2',extra=[ENTITY_DETAILS+'desktop-empty.png'])
add('entity-details-types','EntityDetails','商品身份和场景空间的有限字段','entity-details-types-controls-v2',ENTITY_DETAILS+'desktop-product-identity.png','entity-details-review.md','E04',
    '商品SKU/形体事实与材质包装状态分离，场景空间与天气光照状态分离；字段来自对应实体的后端注册表。',
    ['实际主/补图为商品和场景身份保存确认，不伪称包装文字或天气表单全部浏览器组合已验。','角色表情/姿势、商品版本、环境状态的模型约束已有领域实现，完整操作矩阵继续待验。','没有商品空间多参考或严格包装生成能力的虚假控制器。'],
    [ENTITY_DETAILS+'result.json',ENTITY_DETAILS+'README.md','../backend/internal/domain/entity_details_test.go'],'K05 K06 K07 K14',state='生产8089商品SKU基础资料；场景入口朝南与未知背面另图',extra=[ENTITY_DETAILS+'desktop-location-identity.png'])
add('entity-details-actions','EntityDetails','精确引用升级与前后资料核对','entity-details-actions-v1',ENTITY_DETAILS+'desktop-exact-binding-preview.png','entity-details-review.md','E04 E05',
    '仅更新明确勾选Binding，预览前后真实字段和来源版本，依赖digest/CAS服务端复核。',
    ['字段标签使用已审中文定义，冻结值/来源/digest保持；未知字段保留路径fallback。','普通1920×1080按滚动读取；额外1920×1900真实高视口补图同屏证明乙勾选、甲未选、前后差异与应用按钮，不冒充普通桌面全部同屏。','补拍只读预览无应用；实际单条升级与另一条保持由主链独立证明。'],
    [ENTITY_DETAILS+'result.json',ENTITY_DETAILS+'draft-label.json',ENTITY_DETAILS+'README.md','../backend/internal/data/entity_details_test.go'],'K07 K14 K34 K46',state='生产8089服装v1深蓝棉布外套→v2灰色雨衣单目标预览',extra=[ENTITY_DETAILS+'desktop-binding-selection-and-diff.png'])
add('entity-details-mobile','EntityDetails','手机本机草稿与明确已保存版本','entity-details-mobile-v1',ENTITY_DETAILS+'mobile-save-visible.png','entity-details-review.md','E04 E05',
    '390单列保存/放弃、确认前置条件和确切已保存版本的撤回；本机草稿不继承绿色确认。',
    ['实际撤回按钮写明已保存v2且存在本机稿时disabled，原因同屏；保存按钮至少44px可达。','各维度独立范围不通过手机合并保存，原件固定来源可单独查看。','仅指定390与操作路径实测，全部设备/辅助技术待验。'],
    [ENTITY_DETAILS+'draft-label.json',ENTITY_DETAILS+'result.json',ENTITY_DETAILS+'README.md'],'K05 K14 K15 K50',state='生产8089的390未保存服装，旧版撤回禁用并解释',extra=[ENTITY_DETAILS+'mobile-fixed-original.png'])
add('entity-details-states','EntityDetails','来源失败、CAS和只读原回执','entity-details-states-v1',ENTITY_DETAILS+'mobile-readonly-receipt-confirmed.png','entity-details-review.md','E04 E05',
    '失回执只GET、404保留完整原身份，原件失败重试同一Asset；CAS与离线保留本机正文。',
    ['主图为真实已提交丢回应后viewer核验，只有一个固定版本和零写重试。','原件失败使用实际Asset请求abort；未送达404使用显式本机pending fixture并查询真实404，两者范围分别标注。','同实体多标签草稿完整并发矩阵未验，不声称自定义存储已接入共享独立草稿库。'],
    [ENTITY_DETAILS+'result.json',ENTITY_DETAILS+'supplemental.json',ENTITY_DETAILS+'README.md'],'K14 K15 K34 K46 K50',status='state_implementation_subset',state='生产8089的390 viewer仅GET核验真实已提交保存',extra=[ENTITY_DETAILS+'mobile-readonly-missing-receipt.png',ENTITY_DETAILS+'desktop-source-unavailable.png',ENTITY_DETAILS+'mobile-conflict-retains-draft.png'])
add('entity-details-state-editor','EntityDetails','独立状态与真实字段保护','entity-details-state-editor-v2',ENTITY_DETAILS+'desktop-protected-state.png','entity-details-review.md','E04 E05',
    '有限状态新建、锁来源与原因、资料修订CAS、单目标覆盖和恢复继承。',
    ['实际主图为受保护服装本机稿；新稿黄色标记，不能误称该编辑已确认。','锁和解除由真实命令/后端检查，新建状态、覆盖或移除pin绕锁拒绝由领域测试证明。','目标覆盖全部组合、更多维度及跨项目影响尚待扩展验收；字段保护不保证模型像素。'],
    [ENTITY_DETAILS+'result.json',ENTITY_DETAILS+'README.md','../backend/internal/data/entity_details_test.go'],'K05 K06 K07 K14 K34',state='生产8089服装字段受保护，本机稿待提交',extra=[ENTITY_DETAILS+'desktop-offline-draft.png'])

CANVAS_RELATIONS='../evidence/canvas-relations/'
add('canvas-relations-desktop','Canvas','关系名称与只读来源查看','canvas-relations-desktop-v5',CANVAS_RELATIONS+'desktop-selected-source-record.png','canvas-relations-contract.md','P12 P15 P19',
    '缩放简化不可读名称，保留全部已开启路径；选中邻接名称保持14屏幕像素，原始source与target方向不变。只读关系列表支持定位并保留Inspector本机正文。',
    ['生成图外壳导航/缩放注释个别字不采用；实际保持既有工作台和卡片布局。','真实未上画布来源禁用定位；缺失端点另用显式只读快照fixture，不伪称后端孤儿记录。','本轮原生5174功能验收与性能分开，8089部署和全关系性能复测待根代理执行，C08仍partial。'],
    [CANVAS_RELATIONS+'result.json',CANVAS_RELATIONS+'README.md',CANVAS_RELATIONS+'source-manifest.json','../evidence/canvas-camera/result.json'],'K07 K14 K25 K50',state='原生28%选中目标与真实关系只读记录',extra=[CANVAS_RELATIONS+'desktop-unplaced-source.png',CANVAS_RELATIONS+'desktop-local-navigation-draft.png',CANVAS_RELATIONS+'desktop-28-unselected.png',CANVAS_RELATIONS+'desktop-empty-relations.png'])
add('canvas-relations-mobile','Canvas','手机关系查看与本地定位','canvas-relations-mobile-v1',CANVAS_RELATIONS+'mobile-relation-drawer.png','canvas-relations-contract.md','P12 P15 P19',
    '390底部只读查看层，44px命中、滚动到末行、Escape回归入口焦点；定位来源关闭查看层而不改变选中对象/正文。',
    ['实际使用既有right单状态管理，未复制生成图新外壳、图标卡或额外导航。','实际viewer与已归档项目GET查看、定位均0命令POST；缺失项保留真实ID不补位置。','辅助技术完整矩阵、大连接数标签碰撞、生产性能与固定资源资格仍待完成。'],
    [CANVAS_RELATIONS+'result.json',CANVAS_RELATIONS+'readonly/result.json',CANVAS_RELATIONS+'README.md'],'K07 K14 K50',state='390真实关系抽屉，首项展开、关闭和定位均可达',extra=[CANVAS_RELATIONS+'mobile-last-row-and-note.png',CANVAS_RELATIONS+'mobile-locate-source-keeps-selection.png',CANVAS_RELATIONS+'readonly/mobile-archived-viewer-record.png'])

PROMPT_AUTHOR='../evidence/prompt-authoring/'
PROMPT_LIVE='../evidence/prompt-authoring-live-runtime/'
add('prompt-authoring-desktop','PromptAuthoring','保存、不可变发布与独立默认','prompt-author-desktop-v2',PROMPT_AUTHOR+'desktop-published-author.png','prompt-authoring-review.md','A07',
    '034作者工作台读取真实项目版本；保存草稿、发布新版本、设置默认独立，编译预览冻结来源。',
    ['图中示例由真实验收表单替换，不自动灌入项目。','发布v2不冒充最新，也不自动设默认；旧版与历史预览不会被回退覆盖。','主图保留原生5174；正式8089同一4组已通过并独立留图，Run POST受控阻断、零付费。全部专业控制/媒体组合/弃用管理仍待完成。'],
    [PROMPT_AUTHOR+'result.json',PROMPT_AUTHOR+'README.md','../evidence/prompt-authoring-production/result.json','../evidence/prompt-authoring-production/README.md','../docs/prompt-authoring-implementation.md'],'K05 K06 K07 K14 K40',state='真实已发布v2，保存/发布/默认各自独立',extra=[PROMPT_AUTHOR+'desktop-default-cas.png'])
add('prompt-authoring-mobile','PromptAuthoring','手机必填定位与冻结消息','prompt-author-mobile-v3',PROMPT_AUTHOR+'mobile-required-focus.png','prompt-authoring-review.md','A07',
    '390错误定位完整输入槽，保留已填0/false；底部保存和重新编译动作可达。',
    ['初版实机焦点被底栏遮挡，由根审发现后修为即时居中；完整矩形/44px/elementFromPoint均有断言。','实际来源与发布版来自服务器，不复制设计图例。','仅实测指定390视口与Chrome路径，不宣称全设备和辅助技术矩阵通过。'],
    [PROMPT_AUTHOR+'result.json',PROMPT_AUTHOR+'README.md'],'K05 K14 K40 K50',state='390主题缺项获得完整可见焦点，0/false保留',extra=[PROMPT_AUTHOR+'mobile-frozen-preview.png'])
add('prompt-authoring-controls','PromptAuthoring','类型槽、固定来源与明确动作','prompt-author-controls-v2',PROMPT_AUTHOR+'mobile-frozen-preview.png','prompt-authoring-review.md','A07',
    '10类有限输入名称区分已支持和不可执行；false/0与未绑定分开，编译结果含实际来源与Unicode跨度。',
    ['图稿当前原件内容改为固定原件内容；区域/裁切不支持时真实阻止执行。','数值、布尔、JSON错误与清理经过UI；所有引用与类型组合不冒称全矩阵验收。','实际HTTP mock的编译器/发布版/原预览/跨度显示于既有来源与版本；不新增虚假专业控制。'],
    [PROMPT_AUTHOR+'result.json',PROMPT_LIVE+'result.json',PROMPT_LIVE+'README.md','../backend/internal/harness/prompt_compile_test.go'],'K05 K06 K07 K40',status='shared_controls_subset',state='冻结实际消息预览与固定来源',extra=[PROMPT_LIVE+'desktop-runtime-frozen-sources.png',PROMPT_LIVE+'mobile-runtime-frozen-sources.png'])
add('prompt-authoring-states','PromptAuthoring','原回执、只读、离线与默认冲突','prompt-author-states-v1',PROMPT_AUTHOR+'mobile-unknown-run-get404.png','prompt-authoring-review.md','A07',
    '原Run未知仅GET，404仍保留身份；已提交保存失回应后撤权只读核验，默认CAS保留目标。',
    ['主图Run POST在服务器前受控abort；实际已接纳202丢回执另见独立Temporal补图，场景不混淆。','主提示为中文，原技术标识只在明细。离线稿与原命令身份独立保存。','默认冲突、离线、撤权路径有实际证据，其余全部媒体/异常/权限组合继续partial。'],
    [PROMPT_AUTHOR+'result.json',PROMPT_LIVE+'result.json',PROMPT_AUTHOR+'README.md'],'K14 K15 K34 K46 K50',status='state_implementation_subset',state='原Run真实GET404，不显示重试制作',extra=[PROMPT_AUTHOR+'mobile-readonly-receipt.png',PROMPT_AUTHOR+'desktop-unknown-save.png',PROMPT_LIVE+'desktop-real-lost-run-receipt.png'])
add('prompt-authoring-run-controls','PromptAuthoring','固定发布版与本次制作预算','prompt-author-run-controls-v1',PROMPT_AUTHOR+'desktop-frozen-run-confirmation.png','prompt-authoring-review.md','A07 A05',
    '明确核对固定版或编译时默认、实际能力与模型、1候选、TTL和token预算；接受后版本与输入冻结。',
    ['正文能力为文字生成，原能力ID在技术明细；发布vN不称最新。','实际隔离worker两次loopback HTTP执行分别使用默认回退前v4/后v2，预算512，与下载候选字节核对。','正式文字新对象采用实际模板名+固定发布vN+候选，完整名可在既有检查器/title读取；mock不证明真实供应商创意质量。'],
    [PROMPT_AUTHOR+'result.json',PROMPT_LIVE+'result.json',PROMPT_LIVE+'README.md'],'K06 K07 K14 K39 K40 K46',state='真实发布版和用户明确填写的时限/预算',extra=[PROMPT_AUTHOR+'mobile-run-confirmation.png',PROMPT_LIVE+'desktop-candidate-full-name.png',PROMPT_LIVE+'desktop-queued-receipt.png'])

PROMPT_EXPERIMENT='../evidence/prompt-experiments-live/'
PROMPT_EXPERIMENT_NATIVE='../evidence/prompt-experiments-native/'
PROMPT_EXPERIMENT_PRODUCTION='../evidence/prompt-experiments-production/'
PROMPT_EXPERIMENT_REVIEW='../evidence/prompt-experiments-review/'
add('prompt-experiment-setup','PromptExperiments','同一输入与两个固定发布版','prompt-experiment-setup-v2',PROMPT_EXPERIMENT_PRODUCTION+'desktop-setup.png','prompt-experiment-review.md','A08',
    '同一定义两个文字发布版，共用显式typed输入、模型参数、重复次数；真实编译冻结，无模型调用。',
    ['本轮限文字、同一定义和相同模型参数；跨模型、多因素、媒体、独立输入集/量表资源及完整报告仍未实现。','主图为正式8089桌面设置（0模型）；补图缺项为独立本机验收。完整制作链另用loopback HTTP mock，不代表真实供应商质量。','缺项按实际case/variable定位，390输入完整位于底栏上方，0与false保留；单位本地化只改变显示。'],
    [PROMPT_EXPERIMENT_PRODUCTION+'result.json',PROMPT_EXPERIMENT_PRODUCTION+'README.md',PROMPT_EXPERIMENT+'result.json',PROMPT_EXPERIMENT+'README.md',PROMPT_EXPERIMENT+'source-snapshot.json','../docs/prompt-experiment-implementation.md'],'K05 K06 K07 K39 K40',state='生产8089真实固定发布v2/v4，尚未调用模型',extra=[PROMPT_EXPERIMENT+'desktop-setup.png',PROMPT_EXPERIMENT+'mobile-missing-focus.png'])
add('prompt-experiment-results','PromptExperiments','隔离结果、实际用量与明确转存','prompt-experiment-results-v4',PROMPT_EXPERIMENT_REVIEW+'desktop-complete-no-pending.png','prompt-experiment-review.md','A08',
    '结果在独立容器，不自动进入普通Run/Asset/Take/Canvas/Timeline/ZIP；明确转存后才创建未采用候选。',
    ['四份实际loopback mock结果，输入输出tokens由该mock报告；货币费用仍未知，不能推断真实价格或创意优劣。','无已选结果时转存禁用；转存幂等恢复同一候选，不采用、不上时间线、不改默认。','实际服务端4完成0queued时停止按钮禁用，未知回执保留原核验边界；只读补拍没有新增模型请求。'],
    [PROMPT_EXPERIMENT+'result.json',PROMPT_EXPERIMENT_REVIEW+'result.json',PROMPT_EXPERIMENT_REVIEW+'README.md','../backend/internal/harness/experiment_test.go'],'K14 K25 K39 K40 K46',state='真实4完成0待派发，固定来源已揭盲',extra=[PROMPT_EXPERIMENT+'desktop-blind-results.png',PROMPT_EXPERIMENT+'mobile-revealed-results.png',PROMPT_EXPERIMENT_REVIEW+'mobile-complete-no-pending.png'])
add('prompt-experiment-mobile','PromptExperiments','手机次数费用与转存确认','prompt-experiment-mobile-v1',PROMPT_EXPERIMENT+'mobile-confirmation.png','prompt-experiment-review.md','A08',
    '390下核对实际矩阵、每次及总输出tokens、时限和费用未知，再明确授权整轮。',
    ['生成图仅批准白色确认面板，背景导航不采用，实际沿用现有方法页外壳。','真实4次×512tokens，共2048输出tokens授权；不能把token预算等同人民币硬上限。','转存确认展示目标项目/方案与候选边界，未勾选前确认禁用。'],
    [PROMPT_EXPERIMENT+'result.json',PROMPT_EXPERIMENT+'README.md','../backend/internal/harness/experiment_test.go'],'K06 K07 K39 K46 K50',state='390实际费用未知、确认未勾选',extra=[PROMPT_EXPERIMENT+'mobile-transfer-confirmation.png'])
add('prompt-experiment-controls','PromptExperiments','持久盲评、判断与永久揭盲','prompt-experiment-controls-v3',PROMPT_EXPERIMENT+'desktop-blind-results.png','prompt-experiment-review.md','A08',
    '随机服务器A/B映射；未揭盲网络投影隐藏Run/Attempt/原件/来源，人工A/B/平手/弃权/无法判断分别保存。',
    ['作者知道两个定义且输出特征可能暴露身份，不宣称严格双盲或无偏质量研究。','普通Runtime端点不能绕过匿名投影；明确永久揭盲后由专属接口合法读取固定来源。','人工判断不隐式调用LLM裁判，不因失败或评分改变默认发布版。'],
    [PROMPT_EXPERIMENT+'result.json',PROMPT_EXPERIMENT+'README.md','../backend/internal/harness/experiment_test.go'],'K07 K14 K40 K46',status='shared_controls_subset',state='实际匿名A/B，转存尚未选择，停止条件由最新补拍核验',extra=[PROMPT_EXPERIMENT+'desktop-revealed-results.png'])
add('prompt-experiment-states','PromptExperiments','失回执、离线与撤权恢复','prompt-experiment-states-v2',PROMPT_EXPERIMENT+'mobile-unknown-accept.png','prompt-experiment-review.md','A08',
    '原接纳或编译失回执保留同一身份；GET404不触发重发，权限撤销禁新写而旧回执仍可读。',
    ['主图为真实202提交后丢回应并注入一次GET404；第二次GET恢复原实验，实际只有一次accept。','离线与撤权补图为正式8089真实成员/PG/API，普通Run和实验accept在转发前阻断，0模型调用；主图整轮接纳失回执只属于独立loopback mock链。','未知外部结果的预算保留与禁止自动重试有后端真实loopback断连测试；全媒体/设备/辅助技术矩阵未覆盖。'],
    [PROMPT_EXPERIMENT+'result.json',PROMPT_EXPERIMENT_NATIVE+'result.json',PROMPT_EXPERIMENT_NATIVE+'README.md',PROMPT_EXPERIMENT_PRODUCTION+'result.json',PROMPT_EXPERIMENT_PRODUCTION+'README.md','../studio/src/experimentSubmission.test.ts','../backend/internal/harness/experiment_test.go'],'K14 K15 K34 K46 K50',status='state_implementation_subset',state='390原接纳只GET核验，不提供新试跑按钮',extra=[PROMPT_EXPERIMENT_PRODUCTION+'mobile-offline-draft.png',PROMPT_EXPERIMENT_PRODUCTION+'mobile-readonly-recovered.png',PROMPT_EXPERIMENT_PRODUCTION+'desktop-readonly-recovered.png'])

ASSET_ORG='../evidence/asset-organization-production-2026-09-21T05-59-24-262Z/'
ASSET_FEEDBACK='../evidence/asset-organization-production-feedback-2026-09-21T05-59-24-262Z/'
ASSET_STALE=ASSET_FEEDBACK
IMPORT_BATCH='../evidence/import-batches-2026-09-21T05-26-04-763Z/'
IMPORT_LAYOUT='../evidence/import-batch-layout-2026-09-21T05-31-39-202Z/'
IMPORT_PRODUCTION='../evidence/import-batch-layout-production-2026-09-21T06-06-31-740Z/'
ASSET_ORG_EVIDENCE=[ASSET_ORG+'README.md',ASSET_ORG+'result.json','../evidence/asset-organization-production-conflicts-2026-09-21T05-59-24-262Z/README.md','../evidence/asset-organization-production-conflicts-2026-09-21T05-59-24-262Z/result.json','../evidence/asset-organization-backend-2026-09-21T04-44-45-050Z/README.md','../docs/asset-organization-implementation.md','asset-organization-generation-record.json']
IMPORT_EVIDENCE=[IMPORT_BATCH+'README.md',IMPORT_BATCH+'result.json',IMPORT_BATCH+'source-verification.json',IMPORT_LAYOUT+'README.md',IMPORT_LAYOUT+'result.json',IMPORT_PRODUCTION+'README.md',IMPORT_PRODUCTION+'result.json','../evidence/import-batches-backend-2026-09-21T05-34-14-472Z/result.json','../docs/import-batches-implementation.md','asset-organization-generation-record.json']
add('asset-organization-rules','AssetOrganization','固定素材范围与批量规则','asset-organization-desktop-v3',ASSET_ORG+'desktop-full-rules.png','asset-organization-review.md','A01',
    '实际六份原件固定顺序、显示名称编号/前后缀、标签模式、用途和当前方案素材集合；试排后先核对服务端。',
    ['实际图是1550视口内表单下半部，完整控件通过滚动读取；不用图稿样例数据填充项目。','项目资料跨方案共用，集合仅属于当前方案；显示名不替换原文件名、字节或作品对象标题。','主图与主链已在035/036生产8089复验，真实Chrome/PG且0模型调用。完整素材收件箱、OCR证据搜索、代理与跨项目替换不属本轮已完成范围。'],
    ASSET_ORG_EVIDENCE,'K05 K06 K07 K44 K46',state='六份素材真实规则，保留未回车标签草稿与本地试排',extra=[ASSET_ORG+'desktop-cross-branch-shared-metadata.png'])
add('asset-organization-preview','AssetOrganization','整批字段差异与素材集合','asset-organization-controls-v2',ASSET_ORG+'desktop-atomic-preview.png','asset-organization-review.md','A01',
    '确切有序Asset范围、全部字段前后差异和集合成员差量；服务端摘要/CAS再次核验后整批提交。',
    ['生成控件板包含多个独立状态，实际截图是一次真实服务端预览；项目资料/方案集合同时生效。','预览变更或并发修改使整批失效，不悄悄缩减成员；原件、Entity、Take、BoardItem、Clip五组记录前后相同。','v2素材集合仅固定手动成员，旧v1作品集合保留；动态素材规则、全部键盘/辅助技术组合尚未完成。'],
    ASSET_ORG_EVIDENCE,'K07 K14 K40 K46',state='真实六份名称、标签、用途和集合增量预览',extra=[ASSET_ORG+'desktop-collection-only-undo-all-members.png'])
add('asset-organization-mobile','AssetOrganization','手机整批预览与精确撤销','asset-organization-mobile-v2',ASSET_ORG+'mobile-field-undo-preserves-later-purpose.png','asset-organization-review.md','A01',
    '390单列选择、完整服务端预览、固定底部动作；只撤本批次写入字段，保留后来修改的用途。',
    ['生成图两个面板是同一工作面的滚动位置，不在真实手机上并排显示。','真实18个启用按钮/select和应用按钮检查44px及中心命中；不代表每个设备和全部控件状态穷尽。','集合-only撤销独立展示全六成员；字段/成员ABA和原子拒绝另有真实PG测试，不由一张手机图代替。'],
    ASSET_ORG_EVIDENCE,'K14 K34 K40 K46 K50',state='真实名称撤销预览，后来用途保持',extra=[ASSET_ORG+'mobile-selection-and-scope.png',ASSET_ORG+'mobile-preview-and-footer.png'])
add('asset-organization-states','AssetOrganization','未知回执与只读原批次核验','asset-organization-states-v2',ASSET_FEEDBACK+'desktop-chinese-unknown-real-commit.png','asset-organization-review.md','A01',
    '真实命令已提交后丢回应；保留原commandId，中文说明未知状态，只GET核验原批次。',
    ['网络故障转发真实请求后仅丢HTTP回应；截图不宣称尚未知的请求已接受。','8089主链包含editor降viewer后原回执恢复，写控件保持禁用，0额外提交；生产中文提示定点已根审。','旧黄色白字失效徽章未收入通过图库；最终生产浅黄深字对比7.4997，桌面/390已根审。完整离线/设备/无障碍矩阵仍待验。'],
    ASSET_ORG_EVIDENCE+[ASSET_FEEDBACK+'result.json',ASSET_STALE+'result.json'],'K14 K15 K34 K46 K50',status='state_implementation_subset',state='真实已提交但HTTP回应丢失，尚未核验，写控件禁用',extra=[ASSET_FEEDBACK+'mobile-chinese-unknown-real-commit.png',ASSET_STALE+'desktop-yellow-invalidated-preview.png',ASSET_STALE+'mobile-yellow-invalidated-preview.png',ASSET_ORG+'mobile-viewer-original-receipt-confirmed.png'])
add('import-batch-desktop','AssetOrganization','目录清单与相同字节核对','asset-organization-import-v2',IMPORT_PRODUCTION+'desktop-exact-content-review.png','asset-organization-review.md','A02',
    '先持久完整100项清单再hash；逐项传输/检查、精确SHA+大小重复、独立跳过与保留另一份登记。',
    ['native100份合成混合文件为95完成/3失败/1取消/1跳过；一个本机hash错误由用户显式继续恢复，不声称首次全部成功。生产主图属于独立4文件定点，不将100文件改称生产。','原件/目录路径/状态和重复依据来自真实服务端；同名异字节提示仅用于独立文本案例，不与相同字节项矛盾显示。','现导入创建独立Asset、Entity、Take和BoardItem，候选未采用。生产新版4组定点已验：3份实际原件SHA、清单/skip回执及basename边界；完整断点与撤权长链仅native证据。'],
    IMPORT_EVIDENCE,'K14 K17 K32 K43 K46',state='8089生产1920真实相同字节对照；100文件结果为native补图',extra=[IMPORT_BATCH+'desktop-complete-distinct-outcomes.png',IMPORT_PRODUCTION+'desktop-independent-same-name-advisory.png'])
add('import-batch-mobile','AssetOrganization','手机恢复原件与明确重复决定','asset-organization-mobile-flow-v1',IMPORT_PRODUCTION+'mobile-both-decisions-and-confirm-visible.png','asset-organization-review.md','A02',
    '刷新恢复原清单、无File时明确重选相同字节；手机完整跳过/保留label与确认，已保存决定丢回执用GET恢复。',
    ['生成图三屏是三个独立流程位置；生产主实拍390完整两个label与底栏全部可见且中心命中，最小高度48px。','native错误同大小字节不发分片、确认8MiB恢复、关闭延迟keep后0新上传及viewer原结果仍单独保留，不改称生产验证。','8089定点真实skip成功后丢回执，只有一次decision POST、3份Asset，重载恢复同批。390重载先关闭默认展开检查器再打开更多菜单，未使用force；前三轮定位失败记录保留。'],
    IMPORT_EVIDENCE,'K14 K15 K17 K43 K46 K50',state='8089生产390两完整决定和确认在同一视口',extra=[IMPORT_PRODUCTION+'mobile-skip-receipt-recovered.png',IMPORT_PRODUCTION+'mobile-reload-same-batch.png',IMPORT_BATCH+'mobile-refresh-needs-original.png',IMPORT_BATCH+'mobile-viewer-original-receipt.png'])

def resource(path):
    file=(BASE/path).resolve()
    if not file.is_file(): raise FileNotFoundError(path)
    result={'path':path,'sha256':hashlib.sha256(file.read_bytes()).hexdigest(),'fileModifiedAt':datetime.fromtimestamp(file.stat().st_mtime,timezone.utc).isoformat()}
    if file.suffix.lower()=='.png':
        with Image.open(file) as image: result['width'],result['height']=image.size
    return result

inventory=(BASE/'ui-inventory.md').read_text(encoding='utf-8')
surfaces=re.findall(r'^\| ([PEADS]\d{2})\s+([^|]+)',inventory,re.M)
controls=re.findall(r'^\| (K\d{2})\s+([^|]+)',inventory,re.M)
assert len(surfaces)==104 and len(controls)==51
entries=[]
for row in rows:
    row['designApproval']={'status':'approved_for_limited_implementation','reviewer':'development_agents','reviewedAt':'2026-09-21' if row['category'] in ('PromptExperiments','AssetOrganization') or row['surface'] in ('canvas-relations-desktop','canvas-relations-mobile') else '2026-09-16' if row['category'] in ('Uploads','Transcript','Reference','MediaProduction','ReferenceProduction','DeliveryRevision','ScriptCoverage','ScriptFiles','VoiceStudio','PaperEdit','DeliveryExtended','CaptionLayout','Pronunciation','ProjectStages','BrandKits','Collections','LocalDrafts','EntityDetails','PromptAuthoring') or row['surface'] in ('project-brief','brief-change','brief-reference-mobile') else '2026-09-15','imagePersonallyViewed':True,'limit':'批准所述布局/语义范围；不批准尚未实现的图中功能，不代表真实用户研究。'}
    row['reviewResource']=resource(row['reviewFile'])
    row['designResource']=resource(row['image'])
    row['actualResource']=resource(row['actual']) if row['actual'] else None
    row['additionalResources']=[resource(p) for p in row['additionalImages']]
    row['browserEvidence']=[resource(p) for p in row['evidence']]
    row['actualVisualReview']='personally_viewed_with_limitations' if row['actual'] else 'not_claimed_no_current_matching_screenshot'
    row['stateCoverage']={'normal':'Only the observedState and evidence scope above are checked.','empty':'partial_or_pending_by_surface','loading':'partial_or_pending_by_surface','error':'partial_or_pending_by_surface','offline':'partial_or_pending_by_surface','readonly':'partial_or_pending_by_surface','conflict':'partial_or_pending_by_surface','rule':'未在链接证据中明确验证的状态，均保持待验；设计稿覆盖不等于实现覆盖。'}
    entries.append(row)
mapped={i for row in rows for i in row['inventoryIds']}
data={
    'version':2,'updatedAt':datetime.now(timezone.utc).isoformat(),
    'rule':'每个新界面先生成图并自评；图稿、实际页面和行为证据分别登记；示例作品与数字不能充当用户项目事实。',
    'coverage':{'inventorySurfaceCount':104,'controlFamilyCount':51,'registeredDesignEntries':len(entries),'all104Implemented':False,'allStatesVerified':False,'notice':'104是完整规格页面/工作面清单，51是控件家族清单；本登记只记录有限已设计/实现/实测范围，不是104页开发完成证明。'},
    'statusDefinitions':{'approved_for_limited_implementation':'设计在标明范围可实施，不表示完整功能已实现。','implemented_subset':'部分真实功能和正常界面落地，差异与未实现项仍有效。','state_design_only':'仅状态设计已评审，没有逐态浏览器完成证据。','state_implementation_subset':'状态板只有部分状态已有真实行为证据。','shared_controls_subset':'共用控件在页面复用，非完整控件测试矩阵。'},
    'approvedForImplementation':entries,
    'awaitingRevision':[],
    'superseded':[{'surface':'canvas','image':'generated/01-canvas-v3.png','replacedBy':'generated/01-canvas-v4.png','reason':'使用位置helper覆盖画幅标签已修。'}, {'surface':'design-editor','image':'generated/07-design-editor-v3.png','replacedBy':'generated/07-design-editor-v6.png','reason':'固定缩放/尺寸的生成几何不一致；v6仅批准布局，真实几何来自模型。'}],
    'inventoryStillNotFullyAccepted':[{'id':i,'title':t.strip(),'status':'partial_design_mapping_not_full_acceptance' if i in mapped else 'no_approved_surface_mapping_in_this_register'} for i,t in surfaces],
    'knownOpenGaps':['presence与时间线/蒙版租约已实现实测；文字CRDT共编仍待完成。','多对象生产计划持续集成，任意Skill步骤图仍待实现。','专业波形、调色、多机、完整音频工作台和代理功能未完成。','结构化Brief与固定参考已有主链证据；完整交付标准和补充冲突/撤权整组仍待验。结构化剧本已验稳定分块与手工覆盖子集，另有直接TXT/Fountain文件导入与受检导出；外部修订匹配、分合块和批量拆镜仍待完成。','S01断点上传及PF18.1目录/资料整理已有局部实证；生产定点与完整代理/OCR/跨项目影响等继续逐项验收。','固定源转录与字幕校正已有主链证据；纸上剪辑、粗剪及全部供应商异常和语言质量仍待验。','真实模型文字和图片已产生候选，技术成功与视觉验收分开；完整价格/费用核对仍待完成。','字幕单条排版/固定字体/安全区/真实FFmpeg/原回执子集已有证据；自动语义分行、多语言/RTL、批量规则和自动遮挡仍待实现。','品牌母版/固定版本/精确PNG图层与原回执有局部实证；Canon、自动品牌规则编译、字体安装、复杂资产与批量升级仍待完成。','104个工作面与全部异常/权限/无障碍状态仍需按inventory逐项推进。'],
    'promptRegister':resource('prompt-register.md'),
    'gallery':'review-gallery.html','generator':'build-review-gallery.py','oldShellNotice':OLD_SHELL}
(BASE/'implementation-gates.json').write_text(json.dumps(data,ensure_ascii=False,indent=2)+'\n',encoding='utf-8')
template=(BASE/'review-gallery.template.html').read_text(encoding='utf-8')
payload=json.dumps(data,ensure_ascii=False).replace('<','\\u003c')
(BASE/'review-gallery.html').write_text(template.replace('__REVIEW_DATA__',payload),encoding='utf-8')
print(json.dumps({'registeredDesignEntries':len(entries),'inventorySurfaces':104,'controlFamilies':51,'gallery':'design/review-gallery.html'},ensure_ascii=False))
