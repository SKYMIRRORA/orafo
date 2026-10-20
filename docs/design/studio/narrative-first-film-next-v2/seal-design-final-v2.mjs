import fs from 'node:fs/promises';
import path from 'node:path';
import crypto from 'node:crypto';
import {fileURLToPath} from 'node:url';
const base=path.dirname(fileURLToPath(import.meta.url));
const sha=b=>crypto.createHash('sha256').update(b).digest('hex');
const parentBytes=await fs.readFile(path.join(base,'design-handoff-v1.json'));
const priorReviewBytes=await fs.readFile(path.join(base,'root-visual-review-v2.json'));
const quote='Root 已实际看过两张状态板原图，批准 mock-states-recovery-v1 与 mock-states-making-v2。约束：同步已确认记录只能读服务端并本地持久，不能重放业务 POST；已受理只能用于 known accepted，真正未知必须写结果待核对。请追加 review-v3/handoff-v2 最终封件，不改旧封件。所有主图/状态图批准为下一批视觉基线，实际布局时间比例和真实能力仍须实现验收。请继续独立只读检查最终 v6 release-source-bridge 和 exact nginx dist/static pins，向 Root 报告，不运行业务。';
const review={schemaVersion:1,reviewer:'Root',source:'Direct parent-agent message received 2026-10-04',previousReview:{path:'root-visual-review-v2.json',sha256:sha(priorReviewBytes)},quote,decision:'ALL_NINE_SELECTED_IMAGES_APPROVED_AS_NEXT_BATCH_VISUAL_BASELINE',approvedImages:['desktop-v2','direction-risk-v2','mobile-core-v1','voice-v3','animatic-v3','local-redo-v2','delivery-v1','states-making-v2','states-recovery-v1'],implementationAuthorized:false,actualBrowserAcceptance:false,wholeProductComplete:false,constraints:['Synchronization of an accepted record performs read-only server lookup and local persistence; no business POST replay','Known accepted label requires an accepted receipt; unresolved admission/outcome is labeled result awaiting verification','True layout, timeline geometry, supported capabilities and interaction must be verified during implementation','Product implementation scope still waits for current story formal parent and explicit Root delegation']};
const reviewBytes=Buffer.from(JSON.stringify(review,null,2)+'\n');
await fs.writeFile(path.join(base,'root-visual-review-v3.json'),reviewBytes,{flag:'wx'});
const manifest=JSON.parse(parentBytes);
manifest.sealedAt=new Date().toISOString();
manifest.status='NEXT_BATCH_VISUAL_BASELINE_APPROVED';
manifest.parentHandoff={path:'design-handoff-v1.json',sha256:sha(parentBytes)};
manifest.rootReview={path:'root-visual-review-v3.json',sha256:sha(reviewBytes)};
manifest.approvedSelectedImages=9;manifest.stateBoardsPendingRoot=0;manifest.implementationAuthorized=false;
manifest.constraints=review.constraints;
for(const item of manifest.artifacts){
 if(!['states-making-v2','states-recovery-v1'].includes(item.name))continue;
 item.priorDecision=item.decision;item.decision='ROOT_VISUAL_BASELINE_APPROVED';
 const text=`# ${item.name} 最终复核\n\nRoot 已直接查看原PNG并批准为下一批视觉基线。原自评与暂存封件保留。\n\n- 原任务已接收只能表示已知接收，准入或结果未知时必须准确写结果待核对。\n- 同步已确认记录只允许读取已确认事实并保存本机，不能重新提交业务POST。\n- 当前字幕版本不匹配时仍允许下载旧固定版本文件；不将旧文件当成当前交付。\n- 所有状态为独立设计示例，未发生实际业务，不代表浏览器或接口验收。\n\n图片已逐项检查；最终原图外角和页眉采样alpha均为255，消除了制作板v1的透明页眉问题。\n`;
 const b=Buffer.from(text);const p=`mock-${item.name}/independent-self-review-final-v2.md`;await fs.writeFile(path.join(base,p),b,{flag:'wx'});item.files.push({path:p,sha256:sha(b),bytes:b.length});
}
for(const art of manifest.artifacts)for(const f of art.files){const b=await fs.readFile(path.join(base,f.path));if(sha(b)!==f.sha256||b.length!==f.bytes)throw Error(`pin mismatch ${f.path}`);}
const encoded=Buffer.from(JSON.stringify(manifest,null,2)+'\n');await fs.writeFile(path.join(base,'design-handoff-v2.json'),encoded,{flag:'wx'});
if(sha(await fs.readFile(path.join(base,'design-handoff-v1.json')))!==manifest.parentHandoff.sha256||sha(await fs.readFile(path.join(base,'root-visual-review-v2.json')))!==review.previousReview.sha256)throw Error('parent changed');
console.log(JSON.stringify({passed:true,path:'design/narrative-first-film-next-v2/design-handoff-v2.json',sha256:sha(encoded),rootReviewSHA256:sha(reviewBytes),approvedImages:9,retainedImages:manifest.artifacts.length,parentUnchanged:true,actualImplementation:false}));
