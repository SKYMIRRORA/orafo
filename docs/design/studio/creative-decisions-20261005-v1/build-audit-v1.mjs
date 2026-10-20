import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';
import assert from 'node:assert/strict';
import {fileURLToPath} from 'node:url';

// Offline read/hash/report only. No network, process spawning, database, or service calls.
const dir=path.dirname(fileURLToPath(import.meta.url));
const rebuild=path.resolve(dir,'../..');
const roots={spec:path.resolve(rebuild,'..'),backend:path.join(rebuild,'.local/backend-build-setting-image-builtin-candidate-v3'),frontend:path.join(rebuild,'.local/frontend-build-narrative-film-candidate-v11'),method:path.join(rebuild,'.local/frontend-work-method-invocation-20261005-v1')};
const sha=b=>crypto.createHash('sha256').update(b).digest('hex');
const read=p=>fs.readFileSync(p);
const pin=p=>({path:path.relative(rebuild,p).replaceAll('\\','/'),sha256:sha(read(p)),bytes:read(p).length});
const write=(name,v)=>fs.writeFileSync(path.join(dir,name),JSON.stringify(v,null,2)+'\n');
function verifyManifest(root,manifest,expected){
  assert.equal(sha(read(manifest)),expected);
  const m=JSON.parse(read(manifest));
  for(const f of m.files){const p=path.resolve(root,f.path);assert(p.startsWith(path.resolve(root)+path.sep));const b=read(p);assert.equal(sha(b),f.sha256,f.path);if(f.bytes!==undefined)assert.equal(b.length,f.bytes,f.path);}
  return {...pin(manifest),filesVerified:m.files.length};
}
const baselines={
  backend:verifyManifest(roots.backend,path.join(roots.backend,'source-manifest.json'),'26c40a141e2a7ff6b38324b2da11c6b10959bb74fb0c110509d70e65a984af30'),
  frontend:verifyManifest(roots.frontend,path.join(roots.frontend,'source-manifest.json'),'7b5eb5c087bf94eaac09b41316e24bf4732053876d12a8bfcd094bf463b8920f'),
  methodWork:verifyManifest(roots.method,path.join(rebuild,'evidence/skill-invocation-ui-20261005-v1/frontend-owned-v1/manifest.json'),'111c3f9ee03fa35237a5293ac7908ec6c8073a5d67c2880a0afd411517ae7b6c'),
  methodOwned:verifyManifest(path.join(rebuild,'evidence/skill-invocation-ui-20261005-v1/frontend-owned-v1/owned'),path.join(rebuild,'evidence/skill-invocation-ui-20261005-v1/frontend-owned-v1/manifest.json'),'111c3f9ee03fa35237a5293ac7908ec6c8073a5d67c2880a0afd411517ae7b6c'),
  formalStoryCanonical:pin(path.join(rebuild,'evidence/story-start-20261004/release-result.json'))
};
assert.equal(baselines.formalStoryCanonical.sha256,'2046151aea22448dc01eea16b1a0852c827f6fb15b8d6e44fc0b6f771d4bcfb6');
const definitions=[
 ['S01','spec','ORAFO-完全重构开发命令.md',[[3005,3021]],'PF17 five requirements and authorization separation'],
 ['S02','spec','ORAFO-完全重构开发命令.md',[[675,684],[1345,1347],[1945,1945],[2015,2015]],'Decision family, three decision kinds, scoped corrections and method changes'],
 ['S03','spec','ORAFO-完全重构开发命令.md',[[1616,1616],[2164,2164],[3199,3199]],'Durable input identity, data lifecycle and complete user-decision path'],
 ['S04','spec','docs/design/ORAFO-提示词智能体Skill记忆Harness深设计.md',[[197,222],[454,462],[504,510],[607,607],[723,735]],'Profile/request/supersession, takeover, authoritative memory and recovery'],
 ['S05','spec','docs/design/ORAFO-用户需求与产品版图深设计.md',[[71,73],[130,139],[175,181],[259,271],[284,292]],'User journey must preserve explicit decisions, current scope and outcomes'],
 ['S06','spec','docs/design/ORAFO-画布与制作工具深设计.md',[[397,397],[407,409],[419,431],[435,437],[679,679]],'Comparison/selection, atomic adoption, local rerun and no duplicated platform'],
 ['B01','backend','internal/data/commands.go',[[887,913],[942,960]],'Existing scoped Take adoption and constraint command'],
 ['B02','backend','internal/data/command_receipt.go',[[1,55],[218,250]],'Complete adoption/undo canonical receipt and later adoption guard'],
 ['B03','backend','internal/data/brief.go',[[424,506]],'Structured proposal and per-field human decision with CAS'],
 ['B04','backend','internal/data/brief_inputs.go',[[198,240]],'Reference decision transitions with actual source checks'],
 ['B05','backend','internal/data/commands.go',[[461,479],[942,960]],'Actual content field locks; no new synonymous ContentLock table needed'],
 ['B05A','backend','internal/data/entity_details.go',[[158,236]],'Version-specific confirmation and withdrawal with field constraint semantics'],
 ['B06','backend','internal/harness/production_inputs.go',[[63,83],[104,152],[253,293],[325,459]],'Stable input identity, actor/version fences, takeover, correct, accept and real return'],
 ['B07','backend','internal/harness/production_activities.go',[[91,175],[201,218],[261,302]],'Existing scheduler boundary, old generation artifacts, requiresReview and candidate-only dispatch'],
 ['B08','backend','internal/harness/repository.go',[[211,281],[341,396],[439,466],[638,659]],'Run mailbox supersession and final attempt/budget guard'],
 ['B09','backend','internal/harness/skill_invocation_inputs.go',[[179,208],[228,314]],'Closed G01 actions, original canonical, generation and accepted-stage immutability'],
 ['B10','backend','internal/data/management.go',[[68,111]],'Review decision requires assigned reviewer and exact reviewed version'],
 ['B11','backend','internal/harness/memory_source.go',[[109,145]],'Source-backed rejected reference is already a narrow G05 role'],
 ['B12','backend','internal/harness/production_types.go',[[12,56],[99,140]],'Existing role/spec/input model uses RequiresReview; no semantic ControlProfile'],
 ['B13','backend','internal/harness/production_repository.go',[[17,56],[58,89],[175,230]],'Authority, source freezing, separately bounded Run creation; Invocation target only'],
 ['B14','backend','internal/harness/http.go',[[490,516],[568,577]],'Discuss/delegate generation mode is not semantic decision authority'],
 ['B15','backend','migrations/013_production_plans.sql',[[1,35]],'Existing persisted plans, tasks, task runs, inputs, artifacts, handoffs, outbox'],
 ['B16','backend','migrations/051_runtime_admissions_command_receipts.sql',[[1,27]],'Complete command requests are a bounded profile, not universal old-command coverage'],
 ['B17','backend','internal/harness/memory_scope_write.go',[[99,113]],'Forget propagation and historical payload purge integration boundary'],
 ['F01','frontend','studio/src/TakeCompare.tsx',[[77,128]],'Candidate comparison and explicit current adoption, clips preserved'],
 ['F02','frontend','studio/src/ProtectedImageStudio.tsx',[[52,56]],'Actual explicit visual review and original adoption receipt UI'],
 ['F03','frontend','studio/src/BriefStudio.tsx',[[32,35],[62,64]],'Existing per-field accept/reject/wait UI'],
 ['F04','frontend','studio/src/ReferenceBindings.tsx',[[20,25]],'Confirm/reject/remove use original reference commands'],
 ['F05','frontend','studio/src/EntityDetailsStudio.tsx',[[61,69],[78,87]],'Details confirmation/withdrawal/protection and local unknown recovery'],
 ['F06','frontend','studio/src/ProductionStudio.tsx',[[425,519],[1262,1345],[1378,1400],[1453,1498]],'Production accept/takeover/return/correct UI and input recovery'],
 ['F07','frontend','studio/src/Runtime.tsx',[[615,629],[718,741],[881,916]],'Existing Run inputs and explicit lack of approval action'],
 ['F08','method','studio/src/MethodInvocationViews.tsx',[[21,29]],'New G01 stage human gate, redo/control and candidate-only package confirmation'],
 ['F09','method','studio/src/MethodInvocationClient.ts',[[10,22],[33,38]],'Scoped authority, original ID GET and known-failure fork without terminal inference'],
 ['F10','method','studio/src/MethodInvocationModel.ts',[[77,87],[98,107]],'Plan/source/accepted-result validation and exact closed input construction'],
 ['T01','backend','internal/data/command_receipt_test.go',[[265,285]],'Existing later Film adoption ABA regression source; not rerun'],
 ['T02','backend','internal/data/brief_test.go',[[27,73],[164,184]],'Existing Brief partial decision/CAS/protection test source; not rerun'],
 ['T03','backend','internal/harness/production_integration_test.go',[[100,113],[192,212]],'Existing correction/late output/takeover preservation tests; not rerun'],
 ['T04','backend','internal/harness/skill_invocation_boundaries_test.go',[[37,52],[78,92],[187,207]],'Existing accepted-stage, unknown and finish-replay tests; not rerun']
];
const refs=definitions.map(([id,root,file,ranges,claim])=>{
  const p=path.join(roots[root],file),content=read(p).toString('utf8'),lines=content.split(/\r?\n/);
  for(const [a,b] of ranges)assert(a>0&&b>=a&&b<=lines.length,`${id}: invalid ${a}-${b}, ${lines.length}`);
  return{id,root,...pin(p),claim,lineRanges:ranges,excerpts:ranges.map(([a,b])=>({startLine:a,endLine:b,text:lines.slice(a-1,b).join('\n')}))};
});
const keySet=new Set(refs.map(r=>r.id));
const gaps=[
 {id:'CD01',requirements:['PF17.1'],status:'missing_cross_cutting_model',userPath:'按当前制作任务的配色/光线事项设置自主、提供选项或必须人选',existing:'RequiresReview controls artifact acceptance; discuss/delegate controls generation mode',missing:'Versioned per-matter CreativeControlProfile with resolved scope, exact selector and decider',evidence:['S01','S04','B12','B14','F08'],firstSlice:'Exact ProductionTask/object scope; three modes; autonomous only author-declared deterministic default; no implicit profile on legacy tasks'},
 {id:'CD02',requirements:['PF17.1','PF17.4'],status:'missing_cross_cutting_model',userPath:'看问题、少量候选、证据和影响后选择方向或稍后决定',existing:'Take/Brief/Reference/Invocation have their own human actions',missing:'First-class finite DecisionRequest and immutable scoped resolution, independent recommendation/confirmed states',evidence:['S04','S05','B01','B03','B04','B09'],firstSlice:'2–8 options for visual.palette/visual.lighting before dispatch; choose/reject-options/defer/delegate/cancel/reopen closed actions'},
 {id:'CD03',requirements:['PF17.4'],status:'existing_domain_decisions_missing_unified_projection',userPath:'回项目查看哪些版本被采用/为何否决/决定作用于哪里',existing:'Scoped Take selection, Brief per-field decisions, Reference rejection, entity detail decisions, stage acceptance and fixed review records',missing:'Unified source-backed decision book; general rationale and reopen conditions unavailable in several legacy shapes',evidence:['B01','B03','B04','B05A','B09','B10','F01','F03','F04','F05'],firstSlice:'Read-only supported-source projection plus new directions; no duplicate adoption or forged legacy reason/canonical'},
 {id:'CD04',requirements:['PF17.1','SYS08','AI05'],status:'existing_primitives_need_new_decision_binding',userPath:'旧计划上答复的问题在新计划中仍只显示历史',existing:'Run input superseded and Production generation fences; G01 accepted-stage immutable',missing:'DecisionRequest/profile pins and final attempt consumed decision proof',evidence:['S04','B06','B07','B08','B09','T03','T04'],firstSlice:'Lock/CAS request+production plan/task/generation/source; final PrepareAttempt fence; no new scheduler'},
 {id:'CD05',requirements:['AI06','SYS08'],status:'existing_partial_not_a_new_decision_gap',userPath:'ProductionStudio 接管任务并交回真实产物',existing:'HandoffPackage, assignee, source version, output validation and preserved old results',missing:'General PlanStep-level takeover and arbitrary Skill replacement/skip are not established by current task-level path',evidence:['B06','B07','F06','T03'],firstSlice:'Reuse current task-level takeover/return unchanged; do not rebuild or claim arbitrary method edits'},
 {id:'CD06',requirements:['PF17.1','PF17.4'],status:'existing_narrow_source_partial_general_rejection',userPath:'停用某目标的参考，之后查看本轮记忆为何排除',existing:'Reference rejected + source-backed G05 rejected-direction with target/revision/hash',missing:'Arbitrary creative option rejection, scoped reason/reopen and general policy resolver',evidence:['B04','B11','F04'],firstSlice:'Explicit rejectedOptionIds only; unselected != rejected; same frozen option set/scope; future G05 resolver required for long-term reuse'},
 {id:'CD07',requirements:['PF17.1'],status:'existing_safety_boundary_must_preserve',userPath:'配色委托不解锁文案，不扩大模型生成或发布权限',existing:'Field constraints, current production authority, explicit generation mode and real budget reservations',missing:'New Profile must be a choice policy, never a capability/permission grant',evidence:['S01','S02','B05','B13','B14','B08','B10'],firstSlice:'Intersection with existing authority, budget and provider capability; keep RequiresReview; no tool/paid-job/publication expansion'},
 {id:'CD08',requirements:['PF17.2'],status:'not_implemented_as_general_feature',userPath:'把更克制更纪录片式理解为可编辑维度/保护条件/试样',existing:'Manual prompts, structured Brief, fixed constraints and actual image candidate workflow',missing:'Validated semantic decomposition, ambiguity clarification, dimension map and trial decision contract',evidence:['S01','B03','B05','F02'],firstSlice:'Deferred; explicit finite options only, no claim of semantic understanding test completion'},
 {id:'CD09',requirements:['PF17.3','AI05'],status:'partial_existing_correction_missing_direction_workbench',userPath:'从宣传感切换纪录片风格，保留人物和信息，只重做画面/声音',existing:'Selected-task Production correct, immutable generations, G01 unaccepted-stage redo and preserved siblings',missing:'Shared multi-target impact classification reuse/review/redo/stop, full additional usage estimate and partial-switch workbench',evidence:['S01','B06','B07','B09','F06','F08'],firstSlice:'Deferred beyond one not-yet-dispatched ProductionTask; accepted G01 input never silently changed'},
 {id:'CD10',requirements:['PF17.5'],status:'missing_learning_object_not_equivalent_to_memory',userPath:'把一次修正保存成可审核/停用的经验并用于后续合适项目',existing:'Confirmed scoped memory retrieval and method definitions',missing:'CreativeLesson with problem/method/counterexample/before-after plus candidate/confirmed/disabled lifecycle',evidence:['S01','S04','B11'],firstSlice:'Deferred; never automatically promote current resolution to a lasting memory or reusable rule'},
 {id:'CD11',requirements:['PF17.4','AI12'],status:'partial_existing_recovery_new_slice_requires_full_receipt',userPath:'回答丢响应后刷新，核对原决定，不重发新答案',existing:'G01 full input GET; complete generic command profile is only take.select/its undo; Run input events and source-bound memory',missing:'New decision full canonical receipt, historical/source-forget lifecycle and exact compiled pins',evidence:['S03','B02','B08','B09','B16','B17','F09'],firstSlice:'Dedicated bounded command/request persistence; typed not_found/rejected/accepted; temporary errors stay unknown; no last50 history inference'},
 {id:'CD12',requirements:['PF17.1','PF17.4'],status:'not_complete_external_approval_product',userPath:'区分方向选择、固定版本内容审阅、外部付费/发布授权',existing:'ReviewRound assigned reviewer and fixed version; generation admission separated; Runtime has waiting_approval state and no webpage approval action',missing:'General versioned external Approval request/delegation/expiry UX not proven by enum',evidence:['S02','S04','B10','B14','F07'],firstSlice:'Do not introduce or emulate general Approval; retain explicit existing admission and fixed review paths'}
];
for(const g of gaps)for(const id of g.evidence)assert(keySet.has(id),id);
const declarationEvidence=[];
for(const f of JSON.parse(read(path.join(roots.backend,'source-manifest.json'))).files){
  if(!/\.(go|sql)$/.test(f.path)||/_test\.go$/.test(f.path))continue;
  const text=read(path.join(roots.backend,f.path)).toString('utf8');
  for(const [i,line] of text.split(/\r?\n/).entries())if(/^\s*type\s+(CreativeDecision\w*|CreativeControlProfile\w*|DecisionRequest\w*)\s/.test(line)||/CREATE\s+TABLE\s+(creative_decision\w*|creative_control_profile\w*|decision_request\w*)/i.test(line))declarationEvidence.push({path:f.path,line:i+1,text:line});
}
write('source-evidence-v1.json',{schemaVersion:1,kind:'creative-decisions-code-and-spec-read-audit',baselines,roots,refs,declarationInventory:{matches:declarationEvidence,interpretation:'Absence is corroborated by actual Production/Input/Run/command/domain shapes and UI paths; not keyword search alone.'},reviewBoundary:{productCodeChanged:false,servicesTouched:false,providerRequests:0,testsExecuted:[],browserExecuted:false}});
write('gaps-v1.json',{schemaVersion:1,kind:'creative-decisions-requirements-gap-table',status:'DESIGN_ONLY_PENDING_ROOT_REVIEW',wholeProductComplete:false,requirementComplete:false,baselines,firstImplementation:'Scoped finite direction questions and immutable decisions for not-yet-dispatched existing ProductionTask; projection of existing domain decisions; no parallel scheduler',gaps,explicitUnfinished:['PF17.2 semantic dimension interpretation','PF17.3 multi-target change-direction workbench','PF17.5 CreativeLesson','General external Approval product','Skill Invocation creative-decision source declaration','Story world chronology'],validation:{kind:'static-read-and-hash-only',testsExecuted:[],behavioralClaims:'Code-inspected existing capability; this audit does not claim new execution proof'}});
const doc=read(path.join(dir,'contract-draft-v1.md')).toString('utf8');
for(const [,group] of doc.matchAll(/\[((?:[SBF]\d\d[A-Z]?(?:, )?)+)\]/g))for(const id of group.split(', '))assert(keySet.has(id),id);
const artifacts=['contract-draft-v1.md','source-evidence-v1.json','gaps-v1.json','build-audit-v1.mjs'].map(n=>pin(path.join(dir,n)));
write('audit-result-v1.json',{schemaVersion:1,status:'READ_ONLY_AUDIT_AND_DRAFT_READY_FOR_ROOT',staticAuditPassed:true,contractApproved:false,implemented:false,wholeProductComplete:false,baselines,artifacts,counts:{evidenceReferences:refs.length,gapRows:gaps.length},actions:{productionWrites:0,serviceOperations:0,databaseOperations:0,providerCalls:0,testRuns:0},limits:['No new product behavior implemented','No new functional tests or browser acceptance','Current candidate capability and formal deployment are distinguished','A G01 sealed owned source checked against both WORK and exact copy']});
console.log(JSON.stringify({status:'READ_ONLY_AUDIT_AND_DRAFT_READY_FOR_ROOT',result:pin(path.join(dir,'audit-result-v1.json')),artifacts,baselines,counts:{evidence:refs.length,gaps:gaps.length}}));
