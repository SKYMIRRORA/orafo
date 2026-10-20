import fs from 'node:fs';
import path from 'node:path';
import crypto from 'node:crypto';
import {fileURLToPath} from 'node:url';
const here=path.dirname(fileURLToPath(import.meta.url)),root=path.resolve(here,'../..'),prior=path.resolve(here,'../narrative-first-film-next-v1');
const sha=b=>crypto.createHash('sha256').update(b).digest('hex');
const src=fs.readFileSync(path.join(prior,'contract-draft.md'));let s=src.toString('utf8');
const changes=[
 ['# 起稿后完成第一部有声叙事样片：下一批实施草案','# 起稿后完成第一部有声叙事样片：下一批实施草案 v2'],
 ['状态：只读审计后的实施草案；未实施、未验收、未登记正式需求。2026-10-04。','状态：只读审计后的实施草案；未实施、未验收、未登记正式需求。2026-10-04。\n\n本版依据 Root 审阅收敛：四镜与 15–30 秒只约束本批验收样例；产品沿既有起稿 1–36 镜范围按作者选择逐项制作。API/worker 的能力配置差异只作为私有验收环境的前置核验，不作为正式产品故障结论。v1 原件保留。'],
 ['下一批应交付同一新项目中的四镜有声叙事样片：','下一批应贯通同一新项目的有声叙事制作；以四镜故事作为本批合成验收样例：'],
 ['建议验收片长约 15–30 秒，由真实镜头和配音时长决定；不能把四段固定四秒占位当作成片。','该验收样例目标片长约 15–30 秒，由真实镜头和配音时长决定；这不是产品镜头数或时长上限。产品沿起稿已支持的 1–36 镜，按作者选择逐项制作；不能把任意故事改成四段固定四秒占位。'],
 ['### 三个必须先修的接线问题','### 三项接线前置与实现缺口'],
 ['1. **媒体能力来源与 worker 配置一致。** 现有 `/runtime/capabilities` 用 API 进程的 `Gateway.Capabilities()`，而当前叙事私有环境只有 worker 配有供应商凭据；媒体弹窗按 `capability.available` 禁用。需从实际可执行配置形成不泄密的能力与准入事实，或按部署合同为所需读取提供配置。Temporal 健康不等于图/视频/语音可用；不能为了放开按钮伪报 ready。','1. **先核对实际媒体执行配置。** 代码中的 `/runtime/capabilities` 用 API 进程的 `Gateway.Capabilities()`；当前 Root 叙事私有环境采用 worker-only 凭据部署。这是已知的私有环境配置差异，并未证明正式产品有故障。下一批先复用已有正常的 API/worker 同 channel 配置和真实 capability 准入，检查各媒体弹窗与实际可执行能力一致；只有验证现有架构确实不能满足时才提出最小能力桥。不得为测试环境另建子系统，Temporal 健康也不能当作图/视频/语音 ready。'],
 ['- 本批样例固定一个主角、一个场景方向、四个有完整起承转合的镜头，目标约 15–30 秒。镜头数量/时长来自已确认稿，不能为满足 UI 自动变成四镜四秒。超出该制作向导能力时保留原稿、说明限制，用户明确编辑后再开始。','- 本批合成验收样例选一个主角、一个场景方向、四个有完整起承转合的镜头，目标约 15–30 秒。产品不硬编码四镜：沿起稿 1–36 镜及作者已确认的时长和选择逐项制作，不自动删镜或强迫改短。复杂多镜项目可继续同一对象/候选机制；完整复杂故事 J1 的实际验收仍保留待办。'],
 ['1. 先固定 story 实际正式父版本和 worker 能力合同，做窄 typed 制作上下文与只读缺项计算；不改本批已冻结起稿提案。','1. 先固定 story 实际正式父版本，复用正常 API/worker 同 channel 配置核验真实媒体能力与准入，再做窄 typed 制作上下文与只读缺项计算；不改已冻结起稿提案、不为私有环境新造能力子系统。']
];
for(const [old,replacement]of changes){if(s.split(old).length!==2)throw Error('Expected one source phrase: '+old);s=s.replace(old,replacement);}
fs.writeFileSync(path.join(here,'contract-draft.md'),s,{flag:'wx'});
const oldIndex=fs.readFileSync(path.join(prior,'evidence-index.json')),index=JSON.parse(oldIndex);
index.schemaVersion=2;index.createdAt=new Date().toISOString();index.scope='起稿候选之后有声叙事制作衔接；四镜15–30秒仅本批合成验收样例，产品保留既有1–36镜逐项制作范围';
index.parent={contract:{path:'design/narrative-first-film-next-v1/contract-draft.md',sha256:sha(src)},evidenceIndex:{path:'design/narrative-first-film-next-v1/evidence-index.json',sha256:sha(oldIndex)}};
index.contract={path:'design/narrative-first-film-next-v2/contract-draft.md',sha256:sha(Buffer.from(s))};
index.reviewCorrections=['Four shots and 15–30 seconds apply only to the acceptance fixture, never a hard product cap.','API/worker capability mismatch is a private deployment condition, not an established formal product defect; prefer existing same-channel configuration.'];
fs.writeFileSync(path.join(here,'evidence-index.json'),JSON.stringify(index,null,2)+'\n',{flag:'wx'});
console.log(JSON.stringify({contract:index.contract,evidenceIndex:{path:'design/narrative-first-film-next-v2/evidence-index.json',sha256:sha(fs.readFileSync(path.join(here,'evidence-index.json')))},changes:changes.length,priorFilesUnchanged:sha(fs.readFileSync(path.join(prior,'contract-draft.md')))===sha(src)&&sha(fs.readFileSync(path.join(prior,'evidence-index.json')))===sha(oldIndex)}));
