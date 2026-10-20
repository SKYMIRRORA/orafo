import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';
const root=path.resolve(import.meta.dirname);
const generated='C:/Users/qianye/.codex/generated_images/01a10663-aff3-75e1-9394-ea975103ac13';
const hash=b=>crypto.createHash('sha256').update(b).digest('hex');
const pin=p=>{const b=fs.readFileSync(p);return {path:path.relative(root,p).replaceAll('\\','/'),sha256:hash(b),bytes:b.length};};
const write=(name,value)=>fs.writeFileSync(path.join(root,name),JSON.stringify(value,null,2)+'\n',{flag:'wx'});
const finalNames=['identity-review-desktop-v1','consistency-review-desktop-v3','input-desktop-v1','input-states-desktop-v2','directions-desktop-v3','plan-budget-desktop-v2','progress-redo-desktop-v2','package-manifest-desktop-v2','fixed-reference-reuse-desktop-v1','identity-mobile-v4','consistency-mobile-v3','errors-recovery-desktop-v2','editors-desktop-v2','review-conditions-desktop-v3','budget-storage-states-desktop-v3','initial-plan-desktop-v2'];
const notes={
'identity-review-desktop-v1':['Inherited Root reviewed identity layout; actual status/detail DTO controls implementation.'],
'consistency-review-desktop-v3':['Inherited Root reviewed desktop QC; current-side neutral answers independent of prior front acceptance.'],
'input-desktop-v1':['Source nature and optional reference explicit; next step does not claim generation.'],
'input-states-desktop-v2':['No character blocks; absent optional reference permits text-only path; declared unavailable reference blocks silently dropping it.','v1 rejected: invented date and origin fields removed.'],
'directions-desktop-v3':['Three neutral choices and unchecked actual-image consent.','v1/v2 retired: invented origin metadata removed; image-view button glyph corrected.','Existing direction count/list cannot silently mutate accepted frozen input.'],
'plan-budget-desktop-v2':['Before-generation slots are numbered intentions, not fabricated completed views.','v1 rejected: fabricated five finished view images.','First/last reorder disabled in implementation; caps are not actual usage.'],
'progress-redo-desktop-v2':['Only two verified candidate placeholders; other unknown/failed/not-started slots use neutral icons.','v1 rejected: fake candidate thumbnails and counter.','Unknown gate scope must derive from actual backend.'],
'package-manifest-desktop-v2':['Unpublished state, actual path structure, registration/download disabled before confirmation.','v1 rejected: invented date and identity semver; final exposes collapsed true source details.','A pure manifest is not published ZIP evidence.'],
'fixed-reference-reuse-desktop-v1':['Fixed version, explicit empty target selection, change preview before mutation; no latest substitution.','Engineering Take/Asset labels should become human-readable original-image labels, detailed pins remain inspectable.'],
'identity-mobile-v4':['One expanded identity field with large knowledge control and two summary disclosures; human consent empty.','v1/v2 retired: density, fabricated counters and top artefacts; v3 counter removed.','Actual CSS 15/13px, AA and 44/48px targets require browser checks.'],
'consistency-mobile-v3':['All visibility and QC answers empty; actual human choice reveals branch; source-view consent empty.','v2 Root-rejected for preselected visible; v3 Root approved.','Implement neutral label 可见性, actual original aspect ratios, flat surfaces and readable scroll.'],
'errors-recovery-desktop-v2':['Current invalidation outranks old acceptance; original-operation GET only; permission and image failures preserve records.','v1 rejected for fabricated metadata, all removed.'],
'editors-desktop-v2':['Two explicitly independent editors; local drafts only, no immediate provider dispatch.','v1 retired: invented artwork and global save actions removed.'],
'review-conditions-desktop-v3':['Known visible cannot skip; nonvisual needs specific reason; unknown original remains unknown.','v1/v2 retired: invented gallery and incompatible pass option removed.','Any shown reason is sample text, never auto-filled as author observation.'],
'budget-storage-states-desktop-v3':['Optional proposal off; identity already confirmed forbids proposal; budget9-vs8 blocks.','Accepted/server receipt with local storage failure offers original GET/restore only, pure draft failure separately described.','v1/v2 rejected: invented gallery, unsupported colors and conflated storage heading.'],
'initial-plan-desktop-v2':['Latest initial input fully declares directions/slots/all budgets/concurrency1-3 before first admission.','v1 rejected: fabricated candidate artwork before execution; v2 removes it.','Current model observed, final runtime routes still pending; no new execution contract invented.']
};
const first=JSON.parse(fs.readFileSync(path.join(root,'root-review-first-batch-v1.json'),'utf8').replace(/^\uFEFF/,''));
const approved=new Set(first.approvedImageSha256);
approved.add('5920a580a6effed9ad109464060f5cdc66a47d49a657925d5fb75251903fbad9');
const inherited=new Set(finalNames.slice(0,2));
const approvedViaMessage=new Set(['editors-desktop-v2','review-conditions-desktop-v3','budget-storage-states-desktop-v3']);
const images=finalNames.map(name=>{const file=path.join(root,name+'.png');const p=pin(file);const bytes=fs.readFileSync(file);if(bytes.subarray(1,4).toString()!=='PNG')throw new Error('Not PNG:'+name);return {...p,width:bytes.readUInt32BE(16),height:bytes.readUInt32BE(20),prompt:pin(path.join(root,name+'.prompt.txt')),generator:'built-in image_gen',selfReviewed:!inherited.has(name),inheritedRootReviewed:inherited.has(name),rootReview:approved.has(p.sha256)||inherited.has(name)?'APPROVED_WITH_CONSTRAINTS':approvedViaMessage.has(name)?'APPROVED_VIA_PARENT_MESSAGE_RECORD_PENDING':'PENDING',notes:notes[name]};});
const retired=fs.readdirSync(root).filter(n=>n.endsWith('.png')&&!finalNames.includes(n.slice(0,-4))).map(n=>pin(path.join(root,n)));
const originals=new Map(fs.readdirSync(generated).filter(n=>n.endsWith('.png')).map(n=>{const f=path.join(generated,n);return [hash(fs.readFileSync(f)),f.replaceAll('\\','/')];}));
const allLocal=fs.readdirSync(root).filter(n=>n.endsWith('.png')).map(n=>{const p=pin(path.join(root,n));return {...p,originalGeneratedPath:originals.get(p.sha256)??null,inherited:!originals.has(p.sha256)};});
const reviewFiles=fs.readdirSync(root).filter(n=>n.startsWith('root-review-')&&n.endsWith('.json')).map(n=>pin(path.join(root,n)));
const constraints=['Design only: no production code, real provider request, deploy or runtime mutation.','All illustrations and example values are layout placeholders, never product facts.','A sampled bitmap cannot prove browser typography, contrast, focus, 390px overflow or target size.','No automatic consistency verdict or author confirmation.','Initial input is frozen before first admission; later stage editors do not silently alter it.','Await real runtime actions/receipts/package publication/reuse DTO before implementation.'];
write('generation-provenance-v1.json',{schemaVersion:1,method:'built-in image_gen',originalsKept:true,images:allLocal});
write('self-review-v1.json',{schemaVersion:1,reviewer:'B /root/story_backend_finish',actualVisualReview:true,scope:'Each generated output directly inspected; inherited Root images were separately viewed.',images:images.map(({path,sha256,notes})=>({path,sha256,notes})),retired,limitations:constraints,featureImplemented:false});
write('design-manifest-v1.json',{schemaVersion:1,status:'DESIGN_ONLY_INITIAL_PLAN_ROOT_REVIEW_PENDING',images,retired,controls:pin(path.join(root,'controls-contract-v1.md')),rootReviews:reviewFiles,selfReview:pin(path.join(root,'self-review-v1.json')),provenance:pin(path.join(root,'generation-provenance-v1.json')),featureImplemented:false});
write('handoff-v1.json',{schemaVersion:1,status:'DESIGN_ONLY_INITIAL_PLAN_ROOT_REVIEW_PENDING',manifest:pin(path.join(root,'design-manifest-v1.json')),controls:pin(path.join(root,'controls-contract-v1.md')),finalImages:images.length,inheritedRootImages:2,newFinalImages:14,retainedPriorImages:retired.length,constraints,remaining:['Root review initial-plan-desktop-v2','Actual runtime DTO completion and integration design','Future implementation only after authorization'],featureImplemented:false});
console.log(JSON.stringify({handoff:pin(path.join(root,'handoff-v1.json')),manifest:pin(path.join(root,'design-manifest-v1.json')),images:images.length,retained:retired.length}));
