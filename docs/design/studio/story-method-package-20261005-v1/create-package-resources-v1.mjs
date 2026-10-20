import fs from 'node:fs';import path from 'node:path';import crypto from 'node:crypto';
const root='.local/backend-work-story-method-source-20261005-v1/skills/story-short';if(fs.existsSync(root))throw Error('package already exists');const files=[];
function save(p,value){const raw=typeof value==='string'?value:JSON.stringify(value,null,2)+'\n';fs.mkdirSync(path.dirname(root+'/'+p),{recursive:true});fs.writeFileSync(root+'/'+p,raw,{flag:'wx'});files.push({path:p,sha256:crypto.createHash('sha256').update(raw).digest('hex'),bytes:Buffer.byteLength(raw)})}
const uuid={type:'string',format:'uuid'},digest={type:'string',pattern:'^[a-f0-9]{64}$'},integer={type:'integer',minimum:1};
const obj=(properties,required=Object.keys(properties))=>({type:'object',additionalProperties:false,properties,required});
const baseSchema=id=>({'$schema':'https://json-schema.org/draft/2020-12/schema','$id':'https://orafo.local/skills/story-short/0.1.0/'+id});
const source={oneOf:[obj({kind:{const:'outline-script'},scriptDocumentId:uuid,scriptRevision:integer,originOutlineCommandId:uuid}),obj({kind:{const:'saved-script'},scriptDocumentId:uuid,scriptRevision:integer})]};
save('schemas/source-v1.json',{...baseSchema('source-v1'),...source});
save('schemas/input-v1.json',{...baseSchema('input-v1'),...obj({schemaVersion:{const:1},brief:obj({id:uuid,revision:integer,sha256:digest}),start:{oneOf:[obj({kind:{const:'idea'},text:{type:'string',minLength:1,maxLength:8000}}),obj({kind:{const:'existing-script'},source:{$ref:'source-v1.json'}})]},targetDurationSeconds:{type:'number',exclusiveMinimum:0,maximum:3600},maxShots:{type:'integer',minimum:1,maximum:36},language:{type:'string',minLength:1,maxLength:80},aspectRatio:{enum:['16:9','9:16','1:1']},voicePlan:{enum:['narration','dialogue','silent']},deliverables:{type:'array',minItems:1,uniqueItems:true,items:{enum:['video','subtitles','source-project','cover']}},budget:obj({maxSteps:{type:'integer',minimum:1,maximum:1024},maxImages:{type:'integer',minimum:0,maximum:256},maxVideos:{type:'integer',minimum:0,maximum:72},maxAudio:{type:'integer',minimum:0,maximum:1000},maxOutputTokens:{type:'integer',minimum:1,maximum:1048576},maxDurationSeconds:{type:'integer',minimum:1,maximum:86400}})})});
const pin=kind=>obj({kind:{const:kind},id:uuid,revision:integer,sha256:digest,origin:{enum:['generated','reused','human-edited']}});
save('schemas/output-v1.json',{...baseSchema('output-v1'),...obj({schemaVersion:{const:1},methodRef:{const:'orafo.story-short@0.1.0'},state:{enum:['partial','checked']},results:{type:'array',items:{oneOf:['script-revision','direction-set','shot-coverage-set','speech-document','timeline-revision','render-output','fixed-delivery'].map(pin)}},missingItems:{type:'array',items:{type:'string',minLength:1}},humanReview:{type:'array',items:obj({itemId:uuid,actorId:uuid,reason:{type:'string',minLength:1},sourceDigest:digest})}})});
save('schemas/stage-action-v1.json',{...baseSchema('stage-action-v1'),description:'Declared package action shape only. Runtime domain adapter API is not installed by this package.',...obj({schemaVersion:{const:1},messageId:uuid,invocationId:uuid,stage:{enum:['structure','direction','sample','coverage','sound-edit','package']},itemId:uuid,generation:integer,expectedRevision:integer,action:{enum:['inspect','start-item','bind-reviewed-result','redo-item','pause','resume','cancel']},sourceDigest:digest})});
const stages=[['structure','结构与时长','story.outline','script-revision'],['direction','角色与场景定向','film.direction-image','direction-set'],['sample','首个试样','film.shot-sample','shot-coverage-set'],['coverage','覆盖分镜','film.shot-items','shot-coverage-set'],['sound-edit','声音与剪辑','film.voice-edit','timeline-revision'],['package','固定结果包','delivery.fixed','fixed-delivery']].map(([id,title,adapter,output],i)=>({id,title,adapter,output,dependsOn:i?[['structure','direction','sample','coverage','sound-edit'][i-1]]:[],requiresHumanReview:true}));
const resources=['SKILL.md','schemas/input-v1.json','schemas/output-v1.json','schemas/source-v1.json','schemas/stage-action-v1.json','prompts/structure-v1.md','prompts/visual-direction-v1.md','prompts/shot-v1.md','prompts/voice-cues-v1.md','templates/direction-sheet-v1.json','templates/coverage-checklist-v1.json','templates/result-package-v1.json','references/production-rules.md','assets/README.md','tests/positive.json','tests/negative.json','tests/recovery.json','tests/redo.json','tests/existing-script.json'];
save('skill.yaml',`schemaVersion: 1
id: orafo.story-short
version: 0.1.0
title: 故事短片
status: experimental
executionAvailable: false
description: 从明确原话或已存剧本制作可审看、可局部修改的短片与源工程。
whenToUse:
  - 需要按结构、试样、逐镜覆盖和声音剪辑推进一部短片。
  - 已有剧本，需要保留原稿并从缺少的制作环节继续。
whenNotToUse:
  - 只修改标题或只处理一个标准对象命令。
  - 缺少授权来源、必需输入或实际能力依赖。
  - 长于本版本一小时上限或超过36镜的任务。
inputSchema: schemas/input-v1.json
outputSchema: schemas/output-v1.json
actionSchema: schemas/stage-action-v1.json
domainExecution:
  schemaVersion: 1
  kind: story-short
  adapterVersion: story-short-v1
  maxShots: 36
  maxStageGroups: 6
  stages:
${stages.map(s=>`    - id: ${s.id}\n      title: ${s.title}\n      adapter: ${s.adapter}\n      output: ${s.output}\n      dependsOn: [${s.dependsOn.join(', ')}]\n      requiresHumanReview: true`).join('\n')}
missingDependencies:
  - story-short-domain-installation
  - story-short-domain-execution-adapter
  - story-short-checked-result-package
requiredCapabilities: [text.generate, image.generate, video.generate, audio.speech, media.transcribe, media.render]
permissions: [read-selected-project, create-reviewed-candidates, explicit-domain-command, fixed-delivery-review]
resources:
${resources.map(r=>'  - '+r).join('\n')}
`);
save('SKILL.md',`# 故事短片 · 0.1.0

实验方法包；资源可校验，领域安装与调度适配器尚未接入。此包不能单凭存在于目录中宣称已可执行或已完成真实能力验收。

## 输入与来源
读取固定 Brief、用户明确原话，或当前已保存的 ScriptDocument 修订。已有目标仅是保存位置。手工稿凭据证明本次纳入实际修订，不伪造模型起稿命令。可选参考须先明确用途与真实固定版本；不得把未读取的图像描述成已理解内容。

## 六个阶段
1. 结构与时长：保留原话和假设，允许作者改场次、镜头、顺序和时长。采用原领域命令后才算作品已写入。
2. 角色与场景定向：建立角色/场景与原文的明确映射，分开已知设定、创作选择与待确认内容。
3. 首个试样：先制作并审看一个真实镜头，再决定是否扩展。图片、首帧、视频采用互不混同。
4. 覆盖分镜：按实际 orderedShots 制作，保留全部 active requirement 与 link，不用生成数量代替覆盖审看。
5. 声音与剪辑：原句段与声线固定；只改一句时只重做相关项。实际使用源区间、人工对齐和字幕逐项核对。
6. 固定结果包：按真实节目特征选择最低适用 render 版本，固定 plan digest；交付文件、源工程和作者审核均对应同一固定版本。

## 确认、恢复与局部重做
候选、作者确认、采用、时间线使用与交付是不同事实。明确失败才提供人工选择重做；外部结果未知只核对原身份，不新建任务。已有接受结果不可被迟到回包重写。改已用镜头先比较候选，再按实际 U1 使用替换，U2 和其他镜头保持。改变上游源后列出下游待核对项，旧固定包仍可查。

## 完成条件
1–36 镜，四镜仅为示例。正文缺失、没有覆盖要求、没有实际镜头或遗漏映射都不能空集通过。技术检查不能代替剧情、人物与节奏的人审。无对白且 Brief 不要求字幕时可不交字幕；已明确必交的内容不能自行删掉。实际方法运行、媒体字节和源工程可回编辑证据未齐时只能标部分完成。

## 资源加载
先读取本说明与 schemas，再按当前阶段读取对应 prompts/templates。references 是确定性保护规则；assets 当前没有预置品牌、人物或供应商内容。模板是空结构，不是生成结果。费用按实际 provider Attempt 记录，不把输出上限当预估费用。
`);
save('prompts/structure-v1.md',`# 结构与时长
只使用明确的原话、固定 Brief 文本与本次输入。输出结构化场次和镜头提案，保持可编辑 local keys 与原文锚。设定未提供时标为假设；不得声称视觉参考已读入。总目标时长是规划而非媒体事实。输出必须供原 Story typed proposal 校验；无合法提案时保留原输出诊断，不自动放宽 schema。
`);
save('prompts/visual-direction-v1.md',`# 角色与场景定向
逐个读取明确的角色/场景原件和固定参考角色。区分人物身份、环境、风格与首帧。对每项保留原文来源；没有角色的故事允许明确空方向集，但不能虚构人物。先做试样，再由作者确认，未确认的参考不扩散到其他镜头。
`);
save('prompts/shot-v1.md',`# 单镜制作
本次只制作选定 shot 与其真实覆盖锚点，镜头编号仅作显示。使用明确首帧 Take、动作与受保护项；不同参考角色不可互换。技术成功后仍是候选，未经作者审看不得自动采用或覆盖已有 U1/U2。失败只隔离该 item，保留原 attempt 和其他已确认项。
`);
save('prompts/voice-cues-v1.md',`# 声音与剪辑
保留原句段身份、正文与声线版本。读音改写需明确确认；停顿变化不能伪称正文变化。音频时间与字幕来自真实文件/转录和人工校正，不估造字级时间。逐句试听采用，再拼接；字幕核对当前 usage 的完整非空句段，不用无关字幕补齐。
`);
save('templates/direction-sheet-v1.json',{schemaVersion:1,entries:[],requiredEntryFields:['sourceBlockIds','entityId','entityRevision','knownFields','assumptions','referenceBindings','review'],emptyMeaning:'Only an explicit author-confirmed no-character/no-location case may complete an empty direction set.'});
save('templates/coverage-checklist-v1.json',{schemaVersion:1,requirements:[],orderedShotIds:[],checks:['all-active-requirements-accounted-for','source-anchors-current','each-shot-explicit-target','fixed-take-reviewed','omissions-have-reason'],emptyMeaning:'Empty requirements or shot list never counts as ready for shot production.'});
save('templates/result-package-v1.json',{schemaVersion:1,methodRef:'orafo.story-short@0.1.0',state:'partial',results:[],missingItems:['structure','direction','sample','coverage','sound-edit','package'],humanReview:[]});
save('references/production-rules.md',`# 生产保护规则
同一方法固定版本与资源 hash。每次派发检查当前身份、来源修订、权限与预算。整个流程复用原 Production/Creative workflows 与领域事务，不新建平行调度器。稳定 Invocation/item/generation/Run 身份在本机与服务器保存；收到不等于已完成，GET 查询不重发。仅原 actor 读取原 canonical 凭据；协作者只有授权 projection。失去访问权不得通过历史 proof 绕过。

方法包未连接执行适配器；安装、启用和执行授权分别进行。禁止将本包 schema 任意注入 G01 v1 或旧 Film origin 字段。固定故事结果包含原件 pin，不复制另一份权威作品状态。原已接受产物不被自动重放撤销；当前包可因后续编辑而待核对，历史包不可偷偷改写。
`);
save('assets/README.md',`# 包资源
此版本没有预置媒体、品牌、字体或私人参考。实际媒体由有权限的项目原件或明确制作产生。模板中的空集合是待填结构，不是完成证据。
`);
const id='00000000-0000-4000-8000-000000000001',d='a'.repeat(64),input={schemaVersion:1,brief:{id,revision:1,sha256:d},start:{kind:'idea',text:'纸船顺着雨水抵达家门。'},targetDurationSeconds:20,maxShots:4,language:'中文',aspectRatio:'16:9',voicePlan:'narration',deliverables:['video','subtitles','source-project','cover'],budget:{maxSteps:20,maxImages:5,maxVideos:4,maxAudio:8,maxOutputTokens:8192,maxDurationSeconds:3600}};
save('tests/positive.json',{schema:'schemas/input-v1.json',valid:[input,{...input,maxShots:36,voicePlan:'silent',deliverables:['video','source-project']}],invalid:[]});
save('tests/negative.json',{schema:'schemas/input-v1.json',valid:[],invalid:[{...input,maxShots:0},{...input,maxShots:37},{...input,start:{kind:'idea',text:''}},{...input,start:{kind:'existing-script',source:{kind:'saved-script',scriptDocumentId:id,scriptRevision:0}}}]});
save('tests/existing-script.json',{schema:'schemas/input-v1.json',valid:[{...input,start:{kind:'existing-script',source:{kind:'saved-script',scriptDocumentId:id,scriptRevision:2}}},{...input,start:{kind:'existing-script',source:{kind:'outline-script',scriptDocumentId:id,scriptRevision:2,originOutlineCommandId:id}}}],invalid:[{...input,start:{kind:'existing-script',source:{kind:'saved-script',scriptDocumentId:id,scriptRevision:2,originOutlineCommandId:id}}}]});
save('tests/recovery.json',{scenario:'accepted reply lost',requiredEvidence:['same original sourceId GET','no second POST','full canonical original request','current permission checked'],forbidden:['new ID on HTTP error','accepted from recent-history heuristic'],runtimeExecuted:false});
save('tests/redo.json',{scenario:'one shot known failed',requiredEvidence:['same upstream accepted revision','one explicit new item generation','other shot and U2 unchanged','late old reply cannot overwrite'],forbidden:['redo external unknown','full outline reapply over human edits'],runtimeExecuted:false});
files.sort((a,b)=>a.path.localeCompare(b.path,'en'));const manifest={schemaVersion:1,id:'orafo.story-short',version:'0.1.0',files};fs.writeFileSync(root+'/manifest.json',JSON.stringify(manifest,null,2)+'\n',{flag:'wx'});console.log(JSON.stringify({root,files:files.length,manifestSHA256:crypto.createHash('sha256').update(fs.readFileSync(root+'/manifest.json')).digest('hex')}));
