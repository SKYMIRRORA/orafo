import fs from 'node:fs/promises';
import path from 'node:path';
import crypto from 'node:crypto';
import { fileURLToPath } from 'node:url';
const here=path.dirname(fileURLToPath(import.meta.url));
const hash=b=>crypto.createHash('sha256').update(b).digest('hex');
const rows=[
 ['desktop-v1','SUPERSEDED','首版媒体中心与青绿主动作清楚；全选勾与计数混淆、缺继续制作定位、技术限制脚注占作者区、未审看时裁剪按钮有误导。原自评保留。','desktop-v2','01a10511-f629-7571-9dfd-16a06bb7984d/exec-ab25bc1e-c529-4335-b02d-bd86daa85581.png'],
 ['desktop-v2','ROOT_VISUAL_BASELINE_APPROVED','轻量继续制作定位、纯计数、去除技术镜数限制、审看后才能采用与插入均落实。三条后续说明在实际UI应为说明卡，不能伪装成不可点击按钮。长列表、焦点、响应式仍需实际浏览器验收。',null,'01a10511-f629-7571-9dfd-16a06bb7984d/exec-7173d40c-6973-4005-9474-9f50919fbcf5.png'],
 ['direction-risk-v1','SUPERSEDED','方向比较与风险试样层级清楚，但左导航发明模块、口号和侧栏海报，偏离已批准六项壳；必须使用v2。','direction-risk-v2','01a10511-f629-7571-9dfd-16a06bb7984d/exec-6daab5cf-f4c6-426f-b85f-134f119bf371.png'],
 ['direction-risk-v2','ROOT_VISUAL_BASELINE_APPROVED','六项导航一致，首帧已批准来源和动作尚未审看分开，建议8秒/实际4.46秒清楚，审看CTA唯一。已从生成目录恢复未复制的原图；未重复生成。实际模型能力仍须真实准入。',null,'01a10511-f629-7571-9dfd-16a06bb7984d/exec-e124e8e6-5a0f-48fe-bf98-015faffa52da.png'],
 ['mobile-core-v1','ROOT_VISUAL_BASELINE_APPROVED','单栏媒体、固定首帧来源、待审看/待制作状态清楚；底部主动作可识别。它是生成设计稿，非390像素真实页面验收。实际顶部品牌区须压缩，清单末行不得被底部动作遮挡，点击目标至少44px，长标题不得挤压编号。',null,'01a10511-f629-7571-9dfd-16a06bb7984d/exec-7c4fa533-ee80-4be9-8158-592a127553e1.png'],
 ['voice-v1','SUPERSEDED','逐句编辑、真实时长示例、试听后采用顺序清楚；生成器增加未约定x/50限制，系统声线头像与角色混淆，需要v2。','voice-v2','01a10663-d660-7bf1-82cf-cc9a47d8d5da/exec-05fb1ca5-ed66-4a39-af09-bf67d9802f8b.png'],
 ['voice-v2','SUPERSEDED','去掉虚构字数上限、固定声线为中性图标。Root指出两候选无选择标记，当前候选CTA指向含糊，需v3。','voice-v3','01a10663-d660-7bf1-82cf-cc9a47d8d5da/exec-01fd3420-7ee4-4ea9-84b0-89d1e8a31d02.png'],
 ['voice-v3','ROOT_VISUAL_BASELINE_APPROVED','新候选3.48秒用实心radio、mint边框和当前试听明确选中；原候选空radio；两者均尚未采用，试听选择未冒充采用。无音频句的制作CTA见状态板。真实声线和停顿单位据API支持，不增加假能力。',null,'01a10663-d660-7bf1-82cf-cc9a47d8d5da/exec-d6514b83-0e17-40a8-a9cf-f5027e24f8c2.png'],
 ['animatic-v1','SUPERSEDED','预演画格与正式视频区别、建议/实际时长和独立声音轨清楚；总时长20:00格式错，时间轴块宽非时长比例，确认按钮播放图标错误。','animatic-v2','01a10663-d660-7bf1-82cf-cc9a47d8d5da/exec-31470163-ddb1-417a-82a0-13afbf678731.png'],
 ['animatic-v2','SUPERSEDED','时间格式与按钮图标修正，但意外丢失不自动延长、其他使用保持两条提示；比例仍不准确。保留失败稿并使用v3。','animatic-v3','01a10663-d660-7bf1-82cf-cc9a47d8d5da/exec-d32989b3-8255-4efd-8240-df1151bc53a3.png'],
 ['animatic-v3','ROOT_VISUAL_BASELINE_APPROVED','恢复不自动定格/拉伸和其他使用保持，第二镜更长，播放线与选中边框区分。精确5:8:4:3像素比例未达成；Root批准视觉结构并明确实际轨道宽度、播放头和声音起点按真实时间计算，图不作为配时证明。',null,'01a10663-d660-7bf1-82cf-cc9a47d8d5da/exec-7f7f8102-278e-4544-94ec-7357736ef2e4.png'],
 ['local-redo-v1','SUPERSEDED','原版/候选与U1/U2范围清楚，4.80源使用4.46秒披露清楚；确认按钮误用播放图标，服务器预览实现词应移除。','local-redo-v2','01a10663-d660-7bf1-82cf-cc9a47d8d5da/exec-2afc3a7c-99da-4a70-b237-f812c3c9a574.png'],
 ['local-redo-v2','ROOT_VISUAL_BASELINE_APPROVED','确认按钮用勾选且作者文案清楚，保留原候选和U2，不把默认采用与使用位置替换混在一个动作。实际撤销文案用“如有后续修改，先核对再撤销”，不得保证覆盖后来修改。',null,'01a10663-d660-7bf1-82cf-cc9a47d8d5da/exec-50f797d5-c05c-47a4-9dc4-de542d9105fb.png'],
 ['delivery-v1','ROOT_VISUAL_BASELINE_APPROVED','中心成片、固定版本和当前变化分开，作者审看待确认与技术检查分开，MP4/SRT/封面原图/可编辑工程四项清晰。实际检查勾必须有固定版本事实依据；字幕对齐说明明确人工或技术范围；可编辑工程必须可恢复，不能只是缺素材JSON。',null,'01a10663-d660-7bf1-82cf-cc9a47d8d5da/exec-183eb9a8-b72d-4459-ae1c-3f75ba1ce5b1.png'],
 ['states-making-v1','SUPERSEDED','四个局部控制语义清楚，但生成器给页眉与外边距加透明背景，标题出现白色杂点；不可作为最终板。','states-making-v2','01a10663-d660-7bf1-82cf-cc9a47d8d5da/exec-c5e7f8a8-f14d-4116-a5c8-1702281766a8.png'],
 ['states-making-v2','SELF_REVIEW_PASSED_ROOT_REVIEW_PENDING','实色页眉修复，原任务只查询、来源过期重新核对后才能确认、不支持引用解释能力边界、未制作句只有制作按钮且无伪波形。图中已接收只适用于已知接收事实，不能套在准入本身未知的状态。所有状态为独立设计示例。',null,'01a10663-d660-7bf1-82cf-cc9a47d8d5da/exec-3337f2e0-1be3-4797-a708-72d33b1a30a5.png'],
 ['states-recovery-v1','SELF_REVIEW_PASSED_ROOT_REVIEW_PENDING','已确认但本机失败保留确认事实，查询本句原任务而不重提；字幕版本不符阻止当前导出且旧文件仍保留；离开后查询原固定版本，完整文件未就绪不能下载。没有假进度、波形或自动重写。',null,'01a10663-d660-7bf1-82cf-cc9a47d8d5da/exec-94ebca28-b948-436a-a591-e370b23ef70f.png'],
];
const rootMessages=[
 'Root已亲看mock-desktop-v2/original.png，v1四项纠正落实，视觉批准；实施时右侧“审看之后”3条若纯说明应呈说明卡而非可点disabled按钮，避免误导。',
 'Root已亲看direction-risk-v2和mobile-core-v1原PNG，层级/媒体主导/来源与建议vs实际时长/明确审看CTA通过。批准进入实施设计基线，暂不授权产品代码（等当前story正式父版本）。移动实际实现须压缩顶部品牌+说明高度（设计示例标记仅mock非真实产品），可滚动镜头清单与底部CTA不能遮住最后行，点按≥44、长标题不挤编号。原图可能不是390像素真页面，别称移动验收通过。请存本Root图审原话和你逐图自评。',
 'Root已亲看delivery-v1，批准视觉基线：成片中心、固定版本与当前变化分开、作者审看待确认和技术检查分开、MP4/SRT/封面原图/可编辑工程四项清楚。实际实现绿勾必须来自固定版本真实检查，字幕时间/内容已核对需有人工决定或明确技术范围；设计中“可编辑工程含媒体引用清单”不能仅提供缺素材不可恢复JSON。请留入Root图审。',
 'Root亲看voice-v2/local-redo-v2。局部返工图通过：U1单次替换、U2/原件保护、4.80源仅取4.46范围清楚；实施撤销文案别保证覆盖后续修改，改“如有后续修改，先核对再撤销”。Voice需一处控件消歧：两候选卡均“尚未采用”，没有选中标记，“试听当前候选”不知指谁。请窄改voice-v3用radio/边框+“当前试听”明确所选候选；未制作句选中时主动作“制作这一句”，可在异常/状态板呈现。其余voice布局通过。',
 'Root亲看animatic-v3通过视觉结构：清楚标预演画格、8秒使用 vs4.46源短3.54、不会自动延长、保留其它使用、跟随开关与播放线区分。无需再为生图像素比例重做；明确实际轨道宽度/播放头/声音起点由真实时间计算，图不作为配时证明。当前最后只待voice-v3与两状态板。',
 'Root亲看voice-v3通过，选中radio+mint边框+当前试听已消歧。批准视觉基线，实际声线/停顿单位据现有API支持，不增加假能力。只剩两状态板Root查看，已通过主图无需再生成。'
];
const rootReview={schemaVersion:1,reviewer:'Root',source:'Direct parent-agent review messages received in this task on 2026-10-04',quotes:rootMessages,implementationAuthorized:false,actualBrowserAcceptance:false,reason:'Next first-film implementation waits for current story formal parent and explicit Root implementation scope.'};
await fs.writeFile(path.join(here,'root-visual-review-v2.json'),JSON.stringify(rootReview,null,2)+'\n');
const artifacts=[];
for(const [name,decision,review,supersededBy,source] of rows){
 const dir=path.join(here,`mock-${name}`), png=await fs.readFile(path.join(dir,'original.png'));
 const reviewPath='independent-self-review-v1.md';
 await fs.writeFile(path.join(dir,reviewPath),`# ${name} 独立自评\n\n评审者：story_design_review；方式：逐张直接查看原始PNG，2026-10-04。\n\n结论：${decision}\n\n${review}\n\n工具：内置 image_gen.imagegen。未用CLI或读取供应商凭据。${source.startsWith('01a105')?'本任务接手已有生成图并逐张查看，其中direction-risk-v2从生成目录恢复，未重复生成。':'本任务使用内置工具生成/有界修图并查看返回原图。'}\n\n生成源：C:/Users/qianye/.codex/generated_images/${source}\n\n此图只证明设计方案，不证明媒体实际存在、时长正确、点击区尺寸、键盘操作、移动端布局或产品实现通过。产品源码、正式数据、canonical和需求登记均未修改。${supersededBy?`\n\n替代稿：mock-${supersededBy}/original.png；旧稿保留，不纳入最终视觉基线。`:''}\n`);
 const files=[];
 for(const filename of ['prompt.txt','generation-prompt.txt','original.png',reviewPath]){
  try{const b=await fs.readFile(path.join(dir,filename));files.push({path:`mock-${name}/${filename}`,sha256:hash(b),bytes:b.length});}catch(e){if(e.code!=='ENOENT')throw e;}
 }
 artifacts.push({name,decision,supersededBy,sourceGeneratedImage:`C:/Users/qianye/.codex/generated_images/${source}`,dimensions:{width:png.readUInt32BE(16),height:png.readUInt32BE(20)},files});
}
const cover=[
 ['制作总览','desktop-v2','镜头选择、计数、筛选、来源、媒体播放、审看、暂存候选、实际与建议时长'],
 ['视觉方向/动作试样','direction-risk-v2','方向比较、批准首帧来源、风险动作说明、审看后采用'],
 ['旁白/声音','voice-v3','逐句编辑、保存、新增、选择试听候选、播放、试听后采用、单句重做、拼接就绪条件'],
 ['动态分镜','animatic-v3','预演画格、时间线/声音轨、播放头与选择、跟随开关、使用时长核对、返回镜头'],
 ['局部返工','local-redo-v2','原版候选比较、U1限定、U2保护、源范围、确认与返回、撤销范围提示'],
 ['审看交付','delivery-v1','作者审看、固定版本检查、版本差异、MP4/SRT/封面/可编辑工程下载'],
 ['手机核心布局','mobile-core-v1','主媒体、固定首帧、状态卡、可滚动列表、底部审看CTA'],
 ['制作异常/空态','states-making-v2','已知接收而结果暂不可读、源版本变化、不支持角色引用、未制作句制作CTA'],
 ['恢复/交付异常','states-recovery-v1','已确认本机保存失败、声音任务查询、字幕版本不符、导出离开后查询']
].map(([page,image,controls])=>({page,image,controls}));
const reviewBytes=await fs.readFile(path.join(here,'root-visual-review-v2.json'));
const manifest={schemaVersion:1,sealedAt:new Date().toISOString(),status:'DESIGN_HANDOFF_MAIN_PAGES_APPROVED_STATE_BOARDS_PENDING_ROOT',tool:'built-in image_gen.imagegen',totalImages:artifacts.length,selectedImages:cover.length,approvedMainAndMobileImages:7,stateBoardsPendingRoot:2,productImplementationChanged:false,formalEnvironmentTouched:false,actualBrowserAcceptance:false,wholeProductComplete:false,rootReview:{path:'root-visual-review-v2.json',sha256:hash(reviewBytes)},coverage:cover,artifacts};
await fs.writeFile(path.join(here,'design-handoff-v1.json'),JSON.stringify(manifest,null,2)+'\n');
console.log(JSON.stringify({path:'design/narrative-first-film-next-v2/design-handoff-v1.json',sha256:hash(await fs.readFile(path.join(here,'design-handoff-v1.json'))),images:artifacts.length,selected:cover.length,rootReviewSHA256:hash(reviewBytes)}));
