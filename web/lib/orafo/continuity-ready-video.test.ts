import { createHash } from "node:crypto";
import { existsSync, readFileSync } from "node:fs";
import { describe, expect, it, vi } from "vitest";
import { admitsReadyS6Video, authorizeReadyS6VideoDispatch, createReadyS6VideoDispatchGate, freezeReadyS6Video, readyS6Frame, readyS6OriginalGetPath, readyS6VideoContextMatches, recordReadyS6VideoIntent, type ReadyVideoContext, type ReadyVideoRun, type ReadyVideoSource } from "../../../e2e/continuity-ready-video";
const id = (n: number) => `00000000-0000-4000-8000-${String(n).padStart(12,"0")}`;
const sha = (v: string) => createHash("sha256").update(v).digest("hex");
function fixture(withRepair=false) {
  const projectId=id(20),branchId=id(21),orderedShotIds=[1,2,3,4,5,6].map(id);
  const runs: ReadyVideoRun[]=Array.from({length:withRepair?20:19},(_,i)=>{
    const targetId=i===19?orderedShotIds[4]:i<13?id(30+i):orderedShotIds[i-13],body={id:id(100+i),projectId,branchId,targetObjectId:targetId,modality:"image",goal:"retained-original-"+i};
    return {id:String(body.id),projectId,branchId,targetId,modality:"image",phase:i<13?"reference":"keyframe",body,bodyHash:sha(JSON.stringify(body)),state:[14,15,16].includes(i)?"waiting_external":"succeeded",reason:[14,15,16].includes(i)?"PROVIDER_OUTCOME_UNKNOWN: original connection":"complete",artifactRefs:[]};
  });
  const refs={bindingId:id(500),bindingRevision:2,takeId:id(501),assetId:id(502),sha256:sha("original-frame")};
  const source: ReadyVideoSource={targetId:orderedShotIds[5],...refs,sourceDigest:sha("server-image-source"),goal:"S6 exact original canonical from-to control action",goalSHA256:sha("S6 exact original canonical from-to control action"),sourceSHA256:sha("canonical-full-video-source"),referencesSHA256:sha(JSON.stringify(refs)),briefDigest:sha("fixed-brief"),model:"MiniMax-H3"};
  const current: ReadyVideoContext={projectId,branchId,orderedShotIds,runs,source,...(withRepair?{s5RepairRunId:id(119)}:{})};
  const manifest=freezeReadyS6Video(current,"2026-10-18T12:40:00Z"),body:Record<string,unknown>={id:id(999),projectId,branchId,targetObjectId:source.targetId,goal:source.goal,modality:"video",mode:"delegate",budget:{maxSteps:1,maxImages:0,maxAudio:0,maxVideos:1,maxOutputTokens:500,maxDurationSeconds:900},video:{durationSeconds:5,resolution:"768P",ratio:"adaptive"},referenceInputs:[{bindingId:source.bindingId,expectedRevision:source.bindingRevision}],expectedReferenceModel:source.model,expectedBriefDigest:source.briefDigest};
  return {current,manifest,body};
}
const entry=(f:ReturnType<typeof fixture>,body=f.body):ReadyVideoRun=>({id:String(body.id),projectId:f.current.projectId,branchId:f.current.branchId,targetId:f.current.source.targetId,phase:"video",modality:"video",state:"submitting",body:structuredClone(body),bodyHash:sha(JSON.stringify(body)),artifactRefs:[]});
describe("single first original S6 video with three retained UNKNOWNs",()=>{
  const actualAdoption = new URL("../../../evidence/continuity-chain-20261018/live/s6-first-frame-formal-adoption.json", import.meta.url);
  it.runIf(existsSync(actualAdoption))("actual formal-adoption947d/d074 frame and typed video source pass offline without inventing a binding",()=>{
    const actual=JSON.parse(readFileSync(actualAdoption,"utf8")),frame=readyS6Frame(actual.after);
    expect(actual.modelPOSTs).toBe(0);expect(frame.targetId).toBe(actual.entityId);
    expect(frame.takeId).toBe("947d6ed3-f1b7-5423-a957-856f3fba638a");expect(frame.assetId).toBe("d0747ec9-4cfa-5aea-8432-6f84b8c00b9e");
    expect(frame.goalSHA256).toBe(sha(frame.goal));expect(frame.sourceSHA256).toMatch(/^[a-f0-9]{64}$/);expect(frame.sha256).toMatch(/^[a-f0-9]{64}$/);
  });
  it.each([false,true])("freezes exact nineteen/twenty image IDs and retains three occupied slots (repair=%s)",repair=>{
    const f=fixture(repair),original=structuredClone(f.current);
    expect(readyS6VideoContextMatches(f.manifest,f.current)).toBe(true);
    expect(admitsReadyS6Video(f.manifest,f.current,f.body,true)).toBe(true);
    expect(admitsReadyS6Video(f.manifest,f.current,f.body,false)).toBe(false);
    expect(f.current).toEqual(original);expect(f.manifest.completed).toBe(false);
  });
  it("requires complete read-back durable intent and returns a single consumable original body",()=>{
    const f=fixture(),gate=createReadyS6VideoDispatchGate(),prepared=gate.prepare(f.manifest,f.current,f.body,"2026-10-18T12:41:00Z",true),saved=JSON.parse(JSON.stringify(prepared)),run=entry(f),post=vi.fn();
    f.current.runs.push(run);
    const claimed=gate.claim(prepared,saved,structuredClone(run),f.current);post(claimed.body);
    expect(post).toHaveBeenCalledTimes(1);expect(claimed.manifest.intent?.phase).toBe("dispatch-authorized");
    expect(()=>gate.claim(prepared,saved,run,f.current)).toThrow(/no live permit/);
    expect(()=>gate.prepare(f.manifest,{...f.current,runs:f.current.runs.filter(r=>r.id!==run.id)},{...f.body,id:id(998)},"2026-10-18T12:42:00Z",true)).toThrow(/one explicit/);
    expect(post).toHaveBeenCalledTimes(1);
  });
  it("refresh/unknown only returns the same original GET and cannot consume a new generation permit",()=>{
    const f=fixture(),prepared=recordReadyS6VideoIntent(f.manifest,f.current,f.body,"2026-10-18T12:41:00Z"),reloaded=JSON.parse(JSON.stringify(prepared)),post=vi.fn();
    expect(readyS6OriginalGetPath(reloaded,String(f.body.id))).toBe(`/runtime/runs/${f.body.id}`);
    expect(()=>readyS6OriginalGetPath(reloaded,id(998))).toThrow(/original/);
    expect(()=>authorizeReadyS6VideoDispatch(reloaded,f.current,false)).toThrow(/reload/);
    expect(()=>createReadyS6VideoDispatchGate().claim(reloaded,reloaded,entry(f),f.current)).toThrow(/no live permit/);
    expect(admitsReadyS6Video(reloaded,f.current,{...f.body,id:id(998)},true)).toBe(false);
    f.current.source.sourceSHA256=sha("edited after send");
    expect(readyS6OriginalGetPath(reloaded,String(f.body.id))).toContain(String(f.body.id));
    expect(post).not.toHaveBeenCalled();
  });
  it.each(["wrong-target","source-drift","goal-drift","model-drift","frame-take","frame-sha","binding-revision","brief-drift","unknown-count-less","unknown-count-more","unknown-body","unknown-state","unknown-scope","unknown-reason","unknown-artifact","image-id","image-body","image-state","extra-image","other-inflight","prior-video","repair-inflight","repair-missing","six-shots","duration-six","video-budget-two","model-H3Max","extra-control","body-reference","budget-token-drift"])("zero POST for %s",condition=>{
    const f=fixture(condition.startsWith("repair-")),post=vi.fn();
    if(condition==="wrong-target")f.body.targetObjectId=f.current.orderedShotIds[4];
    if(condition==="source-drift")f.current.source.sourceSHA256=sha("changed");
    if(condition==="goal-drift")f.body.goal="changed goal";
    if(condition==="model-drift")f.current.source.model="MiniMax-H3-Max" as "MiniMax-H3";
    if(condition==="frame-take")f.current.source.takeId=id(997);
    if(condition==="frame-sha")f.current.source.sha256=sha("changed");
    if(condition==="binding-revision")f.current.source.bindingRevision++;
    if(condition==="brief-drift")f.current.source.briefDigest=sha("changed");
    if(condition==="unknown-count-less")f.current.runs[14].state="failed";
    if(condition==="unknown-count-more")f.current.runs[13].state="waiting_external";
    if(condition==="unknown-body")f.current.runs[14].bodyHash=sha("changed");
    if(condition==="unknown-state")f.current.runs[14].state="unknown";
    if(condition==="unknown-scope")f.current.runs[14].branchId=id(997);
    if(condition==="unknown-reason")f.current.runs[14].reason="PROVIDER_RETRIEVAL_PENDING";
    if(condition==="unknown-artifact")f.current.runs[14].artifactRefs=[`take:${id(997)}`];
    if(condition==="image-id")f.current.runs[0].id=id(997);
    if(condition==="image-body")f.current.runs[0].body.goal="changed";
    if(condition==="image-state")f.current.runs[0].state="failed";
    if(condition==="extra-image")f.current.runs.push({...f.current.runs[0],id:id(997)});
    if(condition==="other-inflight")f.current.runs.push({...f.current.runs[0],id:id(997),modality:"text",state:"running"});
    if(condition==="prior-video")f.current.runs.push({...entry(f),state:"succeeded"});
    if(condition==="repair-inflight")f.current.runs[19].state="running";
    if(condition==="repair-missing")delete f.current.s5RepairRunId;
    if(condition==="six-shots")f.current.orderedShotIds.pop();
    if(condition==="duration-six")(f.body.video as Record<string,unknown>).durationSeconds=6;
    if(condition==="video-budget-two")(f.body.budget as Record<string,unknown>).maxVideos=2;
    if(condition==="model-H3Max")f.body.expectedReferenceModel="MiniMax-H3-Max";
    if(condition==="extra-control")f.body.referenceAssetIds=[id(997)];
    if(condition==="body-reference")f.body.referenceInputs=[{bindingId:id(997),expectedRevision:2}];
    if(condition==="budget-token-drift")(f.body.budget as Record<string,unknown>).maxOutputTokens=600;
    if(admitsReadyS6Video(f.manifest,f.current,f.body,true))post(f.body);
    expect(post).not.toHaveBeenCalled();
  });
  it.each(["missing-manifest-readback","missing-run-readback","source-changed-after-intent","run-body-changed"])("does not claim a POST after %s",condition=>{
    const f=fixture(),gate=createReadyS6VideoDispatchGate(),prepared=gate.prepare(f.manifest,f.current,f.body,"2026-10-18T12:41:00Z",true),saved=structuredClone(prepared),run=entry(f);
    f.current.runs.push(run);
    if(condition==="missing-manifest-readback")saved.intent!.bodySHA256=sha("other");
    if(condition==="missing-run-readback")f.current.runs.pop();
    if(condition==="source-changed-after-intent")f.current.source.sourceSHA256=sha("changed");
    if(condition==="run-body-changed")run.body.goal="changed";
    expect(()=>gate.claim(prepared,saved,run,f.current)).toThrow(/S6_READY_VIDEO_DENIED/);
    expect(()=>gate.claim(prepared,prepared,run,f.current)).toThrow(/no live permit/);
  });
});
