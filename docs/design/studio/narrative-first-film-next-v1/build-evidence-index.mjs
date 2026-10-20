import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';
import {fileURLToPath} from 'node:url';
const here=path.dirname(fileURLToPath(import.meta.url));
const root=path.resolve(here,'../..');
const sha=b=>crypto.createHash('sha256').update(b).digest('hex');
const be='.local/backend-build-paper-edit-existing-candidate-v1/';
const fe='.local/frontend-build-paper-edit-existing-release-v2/studio/src/';
const entries=[
 ['formal-parent','evidence/paper-edit-existing-20261004/release-result.json',[], '纸剪正式发布，BE637/FE1051/42迁移；不证明新故事成片'],
 ['candidate-only','.local/backend-build-story-outline-candidate-v2/source-manifest.json',[], '叙事BE662候选；尚非正式发布'],
 ['candidate-build','evidence/story-start-20261004/backend-image-v2/result.json',[], '镜像构建passed=true；fullRegressionPending=true，不是完整验收'],
 ['formal-requirements','docs/requirements-evidence.json',[], '当前需求证据原件；本审计不登记'],
 ['formal-requirements','docs/requirements-inventory.json',[], '当前库存原件；本审计不登记'],
 ['formal-requirements','docs/requirements-matrix.md',[], '当前需求矩阵原件；本审计不登记'],
 ['spec','../ORAFO-完全重构开发命令.md',[2540,2651,2653,2655], 'P02与阶段2：四镜真实预演、声音、实际成片、一镜两使用局部替换'],
 ['spec','../docs/design/ORAFO-用户需求与产品版图深设计.md',[273,275,280,286,291,293,468], 'J1原始完整旅程和资源调整条件；本批只覆盖有界子集'],
 ['spec','../docs/design/ORAFO-画布与制作工具深设计.md',[34,45,55,145,150,351,357], '候选/采用/使用位置修改分离；可编辑粗剪'],
 ['spec','../docs/design/ORAFO-提示词智能体Skill记忆Harness深设计.md',[15,103,105,154,170,180,203,209], '单一耐久调度、固定引用、能力限制、人工决定与成本'],
 ['candidate-code','.local/backend-build-story-outline-candidate-v2/internal/domain/story_outline.go',[344,366,367,378], '真实创建script+shot/board/document；没有媒体、配音或时间线'],
 ['parent-code',fe+'Workbench.tsx',[748,774,778,1278,1299,1300], 'addClip可建placeholder并默认4000ms；有独立候选及媒体弹窗'],
 ['parent-code',fe+'MediaProductionDialog.tsx',[33], '媒体制作依赖capability及durable availability'],
 ['parent-code',fe+'ReferenceProductionDialog.tsx',[], '固定binding/model/digest预检与独立Run制作；单参考限制'],
 ['parent-code',fe+'VoiceStudio.tsx',[46,83,85,86,100,101,107], '已有audio对象逐句声音文档、试听采用、拼接；不自动改时间线'],
 ['parent-code',fe+'Delivery.tsx',[143,167,391], '固定导出意图与GET恢复，区分当前版本和已导出版本'],
 ['parent-code',fe+'ProgramPreviewController.ts',[], '现有真实节目预览可复用，不等于本故事已通过'],
 ['parent-code',be+'internal/harness/http.go',[145,153,157], 'capabilities来自API本地Gateway；Temporal健康与模型能力分开'],
 ['parent-code',be+'internal/harness/production_types.go',[22,25,174,191], 'ProductionRoles影像recipe仅provider.image，无video/speech自动计划'],
 ['parent-code',be+'internal/harness/production_http.go',[16,23,60,110,116], '现有ProductionPlan durable API可扩展，不能另建调度器'],
 ['parent-code',be+'internal/data/brief_inputs.go',[30,55], 'fixed/current引用与实际selectedTake/asset解析'],
 ['parent-code',be+'internal/harness/speech_document.go',[185,276], 'speech文档查询和原命令回执'],
 ['parent-code',be+'internal/data/timeline_edit.go',[], '现有精确源范围、scope、轨道锁的时间线命令'],
 ['parent-code',be+'internal/httpapi/program_preview_v5.go',[21,22], 'V5 RenderPlan和真实预览入口'],
 ['parent-code',be+'internal/httpapi/server.go',[163,170,171], '实际导出提交/取消/GET receipt入口'],
 ['actual-evidence','evidence/real-media/result.json',[], '总体passed=false；实际Qwen/MiniMax媒体产生不能覆盖浏览器视频选择失败'],
 ['actual-evidence','evidence/real-first-frame/result.json',[], '实际单次首帧视频、全解码与播放下载；海岸单镜头非新故事闭环'],
 ['evidence-scope','evidence/real-first-frame/README.md',[], '记录首次JPEG预检拒绝及最终实际单镜头通过范围'],
 ['evidence-scope','evidence/reference-production/README.md',[], '大量本地fixture协议/Temporal测试；浏览器生成POST被拦截，不能称付费生成通过'],
 ['actual-evidence','evidence/real-opening/result.json',[], '真实6秒MP4/字幕/ZIP passed=true；重用归档素材，不是无素材新故事'],
 ['evidence-scope','evidence/real-opening/README.md',[], '4.4秒动态+1.6秒静帧+4.96秒真实声音的明确边界'],
 ['actual-evidence','evidence/real-voice/result.json',[], '三次真实句子生成与本地拼接、单句重做；无完整影片验收'],
 ['evidence-scope','evidence/real-voice/README.md',[], '保留旧采用、参数能力和听感未验边界'],
 ['actual-evidence','evidence/paper-edit-existing-20261004/root-qa-acceptance-v1.json',[], '既有素材纸剪/实际导出；providerCalls0，非新故事制作'],
 ['actual-evidence','evidence/paper-edit-existing-20261004/browser-runtime-v1/phase-oracle-v1/result.json',[], '61checks保护原件、其他usage/branch及真实编辑结果；非故事生成']
];
const indexed=entries.map(([kind,p,lines,boundary])=>{
 const bytes=fs.readFileSync(path.resolve(root,p));
 let reportedPassed;
 if(p.endsWith('.json')){const o=JSON.parse(bytes);if(Object.hasOwn(o,'passed'))reportedPassed=o.passed;}
 return {kind,path:p,sha256:sha(bytes),bytes:bytes.length,lineAnchors:lines,boundary,...(reportedPassed===undefined?{}:{reportedPassed})};
});
const draft=fs.readFileSync(path.join(here,'contract-draft.md'));
const value={schemaVersion:1,status:'READ_ONLY_AUDIT_DRAFT',createdAt:new Date().toISOString(),scope:'起稿候选之后四镜有声叙事样片的下一批实施边界；没有实现或全旅程通过声明',contract:{path:path.relative(root,path.join(here,'contract-draft.md')).replaceAll('\\','/'),sha256:sha(draft)},effects:{productWrites:0,formalRegistryWrites:0,formalServiceQueries:0,providerCalls:0,credentialReads:0},entries:indexed};
const output=path.join(here,'evidence-index.json');
fs.writeFileSync(output,JSON.stringify(value,null,2)+'\n',{flag:'wx'});
console.log(JSON.stringify({path:path.relative(root,output),sha256:sha(fs.readFileSync(output)),contract:value.contract,entries:indexed.length}));
