import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';
const root=path.resolve(import.meta.dirname,'../..');
const dir=import.meta.dirname;
const sha=b=>crypto.createHash('sha256').update(b).digest('hex');
const ref=p=>{const b=fs.readFileSync(path.join(root,p));return{path:p.replaceAll('\\','/'),sha256:sha(b),bytes:b.length}};
const local=n=>ref(path.relative(root,path.join(dir,n)));
const write=(n,v)=>fs.writeFileSync(path.join(dir,n),JSON.stringify(v,null,2)+'\n',{flag:'wx'});
const prefix='C:/Users/qianye/.codex/generated_images/01a10663-aff3-75e1-9394-ea975103ac13/';
const outputs=[
 ['desktop-decisions-v1','c37b7f36-6f9e-4537-9690-a06eca044d9a'],
 ['question-editor-v1','1db58ee2-718d-4f93-88c6-c84db453ddb2'],
 ['question-editor-v2','10479ea1-a4e7-48e9-b7ae-55b4f6966023'],
 ['decision-book-v1','2d8f0af9-12f4-4020-b301-a1d232250f6f'],
 ['mobile-decisions-v1','93f58a5c-a6cb-48e5-9826-709ad814f587'],
 ['recovery-states-v1','ecca227a-445e-49ea-9c43-d8570e282749'],
 ['management-controls-v1','88ccc175-f16c-4269-921e-ea5027377cff'],
 ['desktop-decisions-v2','56f1baab-1575-4d69-b2d4-774beff36de7'],
 ['mobile-decisions-v2','dbf16636-352e-421c-a3ab-3e07491f2d39'],
 ['decision-book-v2','80df660c-0051-4551-b3c4-d42ac4746b60'],
 ['recovery-states-v2','6adea08a-e180-455b-bcf1-153bebb6bcfd'],
 ['management-controls-v2','d76e4681-f50d-4e33-9261-ec20a40144ce'],
 ['cancel-and-storage-v1','8fbd603c-f5cb-4d8f-b381-68ccad773a47'],
 ['plan-required-matters-v1','272404af-2090-407b-b77e-3efcf1a76171'],
 ['decision-book-v3','8ffaf30e-bbe4-4727-859f-c143beeea2a1'],
 ['cancel-and-storage-v2','6308cbcb-4588-4be6-a4e9-5960cdd11b01'],
 ['decision-book-v4','fe9dcfac-379a-440a-b742-ec91585925bc'],
 ['plan-required-matters-v2','4ba67c0b-be31-4aa3-a991-f0170b817a1e'],
];
const finals=['plan-required-matters-v2','question-editor-v2','desktop-decisions-v2','mobile-decisions-v2','management-controls-v2','cancel-and-storage-v2','decision-book-v4','recovery-states-v2'];
const promptOverrides={
 'question-editor-v2':'Use case: text-localization. Edit the supplied ORAFO question editor image only. Preserve high fidelity dark style, panel geometry, fields, colors and controls. Middle mode card 并列比较后决定 helper replace exactly 查看已声明选项，再由你明确选择。 It never generates new results. Third mode 按已确认默认推进 helper replace exactly 只将本题固定默认项记为方向决定。 Both A and B 说明 * labels become 说明（选填）. Remove 13/200 counter. Dim background left sidebar replace fabricated six-task dashboard with a restrained 子目标 list containing only 海岸主画面 · 等候方向决定 and 片头文稿 · 排队中, no thumbnails/version footer/slogan. Keep scope, values, pickers, checkbox, save status, submit controls. Clearly retain 设计样例.',
 'decision-book-v4':'Use case: text-localization. Make one tiny edit to supplied read-only ORAFO decision book. Right panel beneath receipt summary table: button with clipboard icon must have only two large Chinese characters “复制”, centered, no other characters. Preserve every other element and word unchanged.',
 'plan-required-matters-v2':'Use case: precise-object-edit. Edit supplied ORAFO necessary-questions design only by removing invented 16/500 counter inside left task-goal textarea. Preserve all exact content, geometry, required-checkbox controls, colors and typography. No other changes or additions.',
};
const entries=outputs.map(([n,id])=>{
 const p=prefix+'exec-'+id+'.png',b=fs.readFileSync(path.join(dir,n+'.png'));
 if(sha(b)!==sha(fs.readFileSync(p)))throw Error('copied output mismatch '+n);
 if(b.subarray(0,8).toString('hex')!=='89504e470d0a1a0a')throw Error('not PNG '+n);
 const match=n.match(/^(.*)-v(\d+)$/),v=Number(match[2]);
 return{file:local(n+'.png'),generatedPath:p,prompt:local(n+'.prompt.txt'),actualPromptOverride:promptOverrides[n]??null,reference:v>1?match[1]+'-v'+(v-1)+'.png':null,selected:finals.includes(n),width:b.readUInt32BE(16),height:b.readUInt32BE(20)};
});
write('generation-provenance-v1.json',{schemaVersion:1,tool:'image_gen.imagegen',mode:'built-in',newGenerationReferenceMode:'textual style synthesis after viewing approved desktop/mobile reference images; no reference path passed for brand-new generation',imageEditingOnlyViaBuiltin:true,originalsPreserved:true,callCount:entries.length,selectedCount:finals.length,outputs:entries});
const fe='.local/frontend-build-narrative-film-candidate-v16';
const mf=ref(fe+'/source-manifest.json');if(mf.sha256!=='402d0a99ddb5a542feee20d73d4c1a2ea48b1a9f5703789c6a5a52201e827c00')throw Error('FE source manifest changed');
const sourceFiles=['ProductionStudio.tsx','production-runtime.ts','production-studio.css','Runtime.tsx','App.tsx','Workbench.tsx','creative-studio.css','MethodInvocationViews.tsx','MethodInvocationEntry.tsx'];
const parent=JSON.parse(fs.readFileSync(path.join(root,fe,'source-manifest.json'),'utf8'));
const readSources=sourceFiles.map(n=>{const r=ref(fe+'/studio/src/'+n),p=parent.files.find(x=>x.path==='studio/src/'+n);if(!p||p.sha256!==r.sha256)throw Error('source pin mismatch '+n);return r});
write('existing-components-audit-v1.json',{
 schemaVersion:1,kind:'readonly-component-design-audit',frontendManifest:mf,readSources,
 backendContract:ref('design/creative-decisions-20261005-v1/contract-v2.md'),backendAddendum:ref('design/creative-decisions-20261005-v1/integration-addendum-v3.md'),backendHandoff:ref('evidence/creative-decisions-20261005-v1/handoff-v1.json'),
 approvedVisualReview:ref('design/skill-invocation-ui-20261005-v1/root-review-v1.json'),
 viewedStyleReferences:['desktop-studio-v3.png','mobile-studio-v2.png'].map(n=>ref('design/skill-invocation-ui-20261005-v1/'+n)),
 evidence:[
  {source:'Runtime.tsx',line:215,fact:'Existing plans view renders ProductionStudio; no new top-level runtime or scheduler proposed.'},
  {source:'ProductionStudio.tsx',line:245,fact:'PlanDetails owns current task, original plan GET, project snapshot and original inputs/receipts.'},
  {source:'ProductionStudio.tsx',line:298,fact:'Existing tabs tasks/artifacts/receipts; design adds a scoped readonly decision/source tab.'},
  {source:'ProductionStudio.tsx',line:771,fact:'Existing CreateProduction remains author of ordinary task specs and original budget; only bounded creativeMatters declaration is new.'},
  {source:'ProductionStudio.tsx',line:1093,fact:'Existing requiresReview checkbox remains independent of decision profile.'},
  {source:'ProductionStudio.tsx',line:473,fact:'Existing acceptance/takeover/pause/resume/correct/cancel handlers remain original task operations.'},
  {source:'production-runtime.ts',line:7,fact:'Current FEv16 task DTO has no creativeMatters; future implementation must derive final generated schema rather than silently treating design as existing capability.'},
  {source:'production-studio.css',line:31,fact:'Production has hardcoded white card colors; this design is a proposed scoped dark visual adaptation, not a verified current screenshot.'},
  {source:'creative-studio.css',line:2,fact:'Global shell has light/dark user theme variables, both must remain supported.'},
  {source:'MethodInvocationViews.tsx',line:23,fact:'G01 owns its stage inputs/results/acceptance; proposed source book links existing readonly inspector and never rewrites fixed method input.'}
 ],
 noProductionSourceEdited:true,noServiceAccess:true,noRealProductProviderCalls:true,visualGenerationBuiltinCalls:entries.length,notAProductionScreenshot:true,
 limitations:['No full historical receipt enumeration API; exact own messageId is required for original receipt GET.','CreativeRecord retains source digest and revisions, not an arbitrary old full target body; never reconstruct old content from current object.','No color-swatch DTO or generated option thumbnails; sample swatches are illustrative only.','Two human modes both need explicit selection; this slice does not provide model recommendations.','No browser behavior/accessibility validation was executed in this visual-only task.']
});
write('self-review-v1.json',{
 schemaVersion:1,reviewer:'/root/story_backend_finish',status:'READY_FOR_ROOT_VISUAL_REVIEW',rootApproved:false,implemented:false,browserValidated:false,
 selectedImages:entries.filter(x=>x.selected).map(x=>x.file),
 actualImagesViewed:entries.map(x=>x.file.path),
 resolvedFindings:[
  'Removed generated wording that falsely suggested offer-options makes extra provider results.',
  'Removed invented text limits/counters and kept optional description optional.',
  'Removed sequential connector between independent question writes.',
  'Removed fabricated landscape thumbnails from options with no evidence Take.',
  'Removed source-open button for absent candidate and unknown total-page count.',
  'Unified disabled permission rows and separated typed-not-found retry from unknown GET-only state.',
  'Replaced destructive-looking trash icon for cancel with history-preserving minus icon.',
  'Corrected color-question delegation example and defer task-waiting wording.',
  'Removed noisy image backgrounds and corrected original receipt copy label.'
 ],
 requiredImplementationConstraints:[
  'Mode changes must open explicit reason/default confirmation; cards do not write immediately.',
  'Preserve original task operations, budget, requiresReview, immutable method inputs and one canonical source of truth.',
  'Resolved or cancelled records cannot directly choose/delegate/defer/cancel; only allowed reopen/configure and final server gates.',
  'Exact actor-bound journal and complete Go canonical bytes; no silent same-ID mutation, no ordinary-404 rePOST.',
  'Historical accepted receipt and current effective invalidation are separate.',
  'Only show available actual source and receipt payload; missing historic body or original messageId is explicit.',
  '390px layout, min44px hit area, target48px; preserve focus, local draft and safe-area footer.',
  'Raster examples contain illustrative values, occasional fine glyph differences and no runtime proof; use explicit text in behavior draft during implementation.'
 ],
 reviewScope:'Visual and contract correspondence self-review, not independent approval, not implementation tests',testsRun:[]
});
const artifacts=['controls-and-behavior-draft-v1.md','generation-provenance-v1.json','existing-components-audit-v1.json','self-review-v1.json','seal-design-v1.mjs'];
write('design-manifest-v1.json',{schemaVersion:1,kind:'creative-decisions-ui-design-candidate',status:'PENDING_ROOT_REVIEW',selectedImages:entries.filter(x=>x.selected).map(x=>x.file),artifacts:artifacts.map(local),allPromptFiles:outputs.map(([n])=>local(n+'.prompt.txt')),notImplemented:true,wholeProductComplete:false});
write('handoff-v1.json',{schemaVersion:1,kind:'creative-decisions-ui-visual-handoff',status:'READY_FOR_ROOT_REVIEW',manifest:local('design-manifest-v1.json'),behaviorDraft:local('controls-and-behavior-draft-v1.md'),selfReview:local('self-review-v1.json'),sourceAudit:local('existing-components-audit-v1.json'),generatedImageCount:entries.length,finalImageCount:finals.length,productionEdited:false,servicesChanged:false,implementationAwaitingRootReview:true});
console.log(JSON.stringify({handoff:local('handoff-v1.json'),manifest:local('design-manifest-v1.json'),finalImages:finals.length},null,2));
