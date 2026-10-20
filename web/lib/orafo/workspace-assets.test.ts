import { describe, expect, it } from "vitest";
import type { Project, StoryCard } from "@/lib/studio";
import type { Candidate } from "./mapping";
import { collectWorkspaceAssets, filterWorkspaceAssets, snapshotWorkspaceMedia, workspaceAssetReferences, workspaceAssetWarnings } from "./workspace-assets";
import { imagePrompt } from "./runtime";
import type { LibrarySnapshot } from "./media-library";

const card = (id: string, values: Partial<StoryCard> = {}): StoryCard => ({ id, title: id, prompt: "", image: "", ...values });
const project = (values: Partial<Project> = {}): Project => ({
  id: "project", title: "雨夜", kind: "agent", style: "电影写实", ratio: "16:9", prompt: "", cover: "", updatedAt: 1, favorite: false,
  script: card("script"), characters: [], scenes: [], shots: [], ...values,
});
const candidate = (entityId: string, takeId: string, values: Partial<Candidate> = {}): Candidate => ({
  entityId, takeId, assetId: `asset-${takeId}`, url: `/assets/${takeId}`, createdAt: 123, selected: false, origin: "generated", ...values,
});

describe("workspace material collection", () => {
  it("shows only actual script and media, without turning blank nodes into assets", () => {
    const input = project({ script: card("script", { prompt: "  # 雨夜\n一封来信。" }), characters: [card("empty")], scenes: [card("room", { image: "/room.jpg" })] });
    expect(collectWorkspaceAssets(input, {})).toEqual([
      expect.objectContaining({ id: "card:script:text", cardId: "script", media: "text", kind: "script", adopted: true, prompt: input.script.prompt }),
      expect.objectContaining({ id: "card:room:image", cardId: "room", media: "image", kind: "scene", adopted: true, url: "/room.jpg" }),
    ]);
    expect(collectWorkspaceAssets(project({ script: card("script", { prompt: " \n " }) }), {})).toEqual([]);
  });

  it("deduplicates takes while preserving the adopted state, prompt, and source node", () => {
    const input = project({ characters: [card("hero", { takeId: "take", image: "/assets/take" })] });
    const first = candidate("hero", "take", { prompt: "红色雨衣", size: "1024x1536" });
    const assets = collectWorkspaceAssets(input, { hero: [first, { ...first, selected: true }] });
    expect(assets).toHaveLength(1);
    expect(assets[0]).toMatchObject({ id: "take:take", cardId: "hero", takeId: "take", adopted: true, prompt: "红色雨衣", size: "1024x1536", createdAt: 123 });
    expect(first.selected).toBe(false);
  });

  it("keeps an adopted image missing from candidate history alongside new unadopted takes", () => {
    const input = project({ characters: [card("hero", { takeId: "adopted", image: "/old.jpg" })] });
    const assets = collectWorkspaceAssets(input, { hero: [candidate("hero", "new")] });
    expect(assets.map(({ id, adopted }) => ({ id, adopted }))).toEqual([
      { id: "take:new", adopted: false }, { id: "take:adopted", adopted: true },
    ]);
    expect(collectWorkspaceAssets(input, {})[0].id).toBe("take:adopted");
  });

  it("ignores deleted cards and candidates belonging to another node", () => {
    const input = project({ characters: [card("hero")] });
    expect(collectWorkspaceAssets(input, {
      hero: [candidate("stranger", "foreign"), candidate("hero", "empty", { url: " " })],
      deleted: [candidate("deleted", "gone")],
    })).toEqual([]);
  });

  it("classifies posters separately from shots and keeps adopted URLs represented once", () => {
    const input = project({ shots: [
      { ...card("shot", { image: "/assets/s" }), duration: 4, movement: "固定" },
      { ...card("poster", { image: "/assets/p", takeId: "p" }), duration: 0, movement: "", kind: "poster" },
    ] });
    const assets = collectWorkspaceAssets(input, { shot: [candidate("shot", "s", { selected: true })], poster: [candidate("poster", "p", { selected: true })] });
    expect(assets.map(({ kind }) => kind)).toEqual(["shot", "poster"]);
    expect(assets).toHaveLength(2);
  });

  it("classifies adopted and candidate shot videos by their recorded MIME before the library loads", () => {
    const input = project({ shots: [{ ...card("shot", { takeId: "chosen" }), video: "/assets/chosen", duration: 5, movement: "固定" }] });
    const candidates = { shot: [
      candidate("shot", "chosen", { mimeType: "video/mp4", selected: true, durationMs: 5167 }),
      candidate("shot", "other", { mimeType: "video/mp4", url: "/looks-like-image.png", durationMs: 5000 }),
      candidate("shot", "frame", { mimeType: "image/png", url: "/looks-like-video.mp4" }),
      candidate("shot", "unsupported", { mimeType: "application/octet-stream", url: "/unknown.mp4" }),
    ] };
    const before = JSON.stringify({ input, candidates });
    const assets = collectWorkspaceAssets(input, candidates);
    expect(assets.map(({ takeId, media, adopted }) => ({ takeId, media, adopted }))).toEqual([
      { takeId: "chosen", media: "video", adopted: true },
      { takeId: "other", media: "video", adopted: false },
      { takeId: "frame", media: "image", adopted: false },
    ]);
    expect(assets[0]).toMatchObject({ mimeType: "video/mp4", durationMs: 5167 });
    for (const video of filterWorkspaceAssets(assets, { media: "video" })) {
      expect(video).not.toHaveProperty("old");
      expect(video).not.toHaveProperty("generationDiagnostics");
    }
    expect(JSON.stringify({ input, candidates })).toBe(before);
  });

  it("keeps recorded provenance and distinguishes an old prompt from the current description", () => {
    const input = project({ characters: [card("hero", { title: "林舟", prompt: "红色雨衣" })] });
    const references = ["reference-one", "reference-two"];
    const assets = collectWorkspaceAssets(input, { hero: [
      candidate("hero", "old", { runId: "run-old", prompt: "旧的蓝色雨衣", size: "1024x1536", referenceAssetIds: references }),
      candidate("hero", "current", { prompt: imagePrompt(input, "hero") }),
    ] });
    expect(assets[0]).toMatchObject({ assetId: "asset-old", runId: "run-old", origin: "generated", sourcePrompt: "旧的蓝色雨衣", old: true, referenceAssetIds: references, size: "1024x1536" });
    expect(assets[1].old).toBe(false);
    expect(assets[0].referenceAssetIds).not.toBe(references);
    expect(collectWorkspaceAssets(project({ characters: [card("hero", { image: "/historic.jpg" })] }), {})[0]).not.toHaveProperty("runId");
  });

  it("resolves a reference name from an actual current asset and leaves unrecorded names absent", () => {
    const input = project({ characters: [card("hero", { title: "林舟" })], scenes: [card("street", { title: "雨巷" })] });
    const assets = collectWorkspaceAssets(input, {
      hero: [candidate("hero", "hero-take", { assetId: "hero-file" })],
      street: [candidate("street", "street-take", { referenceAssetIds: ["hero-file", "off-board-file", "hero-file"] })],
    });
    expect(workspaceAssetReferences(assets[1], assets)).toEqual([
      { assetId: "hero-file", url: "/assets/hero-take", title: "林舟", cardId: "hero", media: "image" },
      { assetId: "off-board-file", url: "/api/v1/assets/off-board-file/file" },
    ]);
    expect(workspaceAssetReferences({ ...assets[0], referenceAssetIds: undefined }, assets)).toEqual([]);
  });
});

describe("workspace material filtering", () => {
  it("combines actual kind, adoption and case-insensitive title or prompt search", () => {
    const input = project({ characters: [card("hero", { title: "Hero" })], scenes: [card("scene", { title: "雨夜街道" })] });
    const assets = collectWorkspaceAssets(input, {
      hero: [candidate("hero", "a", { selected: true, prompt: "红色雨衣" }), candidate("hero", "b", { prompt: "蓝色雨衣" })],
      scene: [candidate("scene", "c", { selected: true })],
    });
    expect(filterWorkspaceAssets(assets, { query: " hero ", adoptedOnly: true, kind: "character" })).toEqual([assets[0]]);
    expect(filterWorkspaceAssets(assets, { query: "蓝色", kind: "character" })).toEqual([assets[1]]);
    expect(filterWorkspaceAssets(assets, { kind: "scene" })).toEqual([assets[2]]);
    expect(filterWorkspaceAssets(assets, { kind: "poster" })).toEqual([]);
    expect(filterWorkspaceAssets(assets, { kind: "all" })).toHaveLength(3);
    expect(filterWorkspaceAssets(assets, { adoption: "unadopted" })).toEqual([assets[1]]);
    expect(filterWorkspaceAssets(assets, { adoption: "adopted" })).toEqual([assets[0], assets[2]]);
    expect(filterWorkspaceAssets(assets)[0]).toBe(assets[0]);
  });

  it("marks a cancelled result only when its recorded run belongs to that card's cancellation list", () => {
    const input = project({ characters: [card("hero")] });
    const asset = collectWorkspaceAssets(input, { hero: [candidate("hero", "a", { runId: "cancelled-run", prompt: "较早的描述" })] })[0];
    expect(workspaceAssetWarnings(asset, { hero: ["cancelled-run"] })).toEqual(["基于旧版本", "取消前完成"]);
    expect(workspaceAssetWarnings(asset, { other: ["cancelled-run"] })).toEqual(["基于旧版本"]);
    expect(workspaceAssetWarnings({ ...asset, old: false, runId: undefined }, { hero: ["cancelled-run"] })).toEqual([]);
  });
});

describe("real snapshot media projection",()=>{
  const realSnapshot=(values:Partial<LibrarySnapshot>={}):LibrarySnapshot=>({project:{id:"project",branchId:"branch",boardId:"board",timelineId:"timeline",name:"雨夜",kind:"agent",description:"",status:"active",tags:[],revision:1,createdAt:"",updatedAt:""},brief:{id:"brief",revision:1},entities:[],boardItems:[],relations:[],assets:[],takes:[],...values});
  const take=(id:string,entityId:string,assetId:string,values:Record<string,unknown>={})=>({id,entityId,assetId,selected:false,revision:1,createdAt:"2026-10-16T00:00:00Z",...values});
  it("uses the exact asset MIME to correct existing shot candidates without changing source or adoption", () => {
    const input = project({ shots: [{ ...card("shot", { takeId: "chosen" }), video: "/assets/chosen", duration: 5, movement: "固定" }] });
    const candidates = { shot: [
      candidate("shot", "chosen", { assetId: "chosen-mp4", mimeType: "image/png", selected: true, prompt: "原视频请求" }),
      candidate("shot", "other", { assetId: "other-mp4", prompt: "旧映射未记录MIME" }),
      candidate("shot", "frame", { assetId: "png", mimeType: "video/mp4" }),
    ] };
    const snap = realSnapshot({
      entities: [{ id: "shot", type: "shot", title: "本镜", revision: 2 }],
      assets: [{ id: "chosen-mp4", mimeType: "video/mp4", durationMs: 5167 }, { id: "other-mp4", mimeType: "video/mp4", durationMs: 5000 }, { id: "png", mimeType: "image/png" }],
      takes: [take("chosen", "shot", "chosen-mp4", { selected: true }), take("other", "shot", "other-mp4"), take("frame", "shot", "png")],
    });
    const before = JSON.stringify({ input, candidates, snap });
    const assets = snapshotWorkspaceMedia(input, candidates, snap);
    expect(assets).toHaveLength(3);
    expect(filterWorkspaceAssets(assets, { media: "video" }).map(({ takeId, adopted, durationMs }) => ({ takeId, adopted, durationMs }))).toEqual([
      { takeId: "chosen", adopted: true, durationMs: 5167 }, { takeId: "other", adopted: false, durationMs: 5000 },
    ]);
    expect(filterWorkspaceAssets(assets, { media: "image" })).toEqual([expect.objectContaining({ takeId: "frame", mimeType: "image/png" })]);
    for (const video of filterWorkspaceAssets(assets, { media: "video" })) {
      expect(video).not.toHaveProperty("old");
      expect(video).not.toHaveProperty("generationDiagnostics");
    }
    expect(JSON.stringify({ input, candidates, snap })).toBe(before);
  });
  it("marks object updates independently of a changed prompt and never suppresses the saved image", () => {
    const input = project({ characters: [card("hero", { prompt: "没有改过的描述" })] });
    const targetSnapshot = { schemaVersion: 1 as const, entityId: "hero", revision: 2 };
    const images = { hero: [candidate("hero", "same", { assetId: "png", targetSnapshot, targetUpdated: true, prompt: imagePrompt(input, "hero"), selected: true })] };
    const snap = realSnapshot({ entities: [{ id: "hero", type: "character", title: "仅标题改了", content: "没有改过的描述", revision: 3 }], assets: [{ id: "png", mimeType: "image/png" }], takes: [take("same", "hero", "png", { selected: true, provenance: { targetSnapshot } })] });
    const before = JSON.stringify(snap);
    const assets = snapshotWorkspaceMedia(input, images, snap);
    expect(assets).toHaveLength(1);
    expect(assets[0]).toMatchObject({ targetSnapshot, targetUpdated: true, old: false, adopted: true });
    expect(workspaceAssetWarnings(assets[0])).toEqual(["目标已更新"]);
    expect(input.characters[0].prompt).toBe("没有改过的描述");
    expect(JSON.stringify(snap)).toBe(before);
    snap.entities[0].revision = 1;
    expect(snapshotWorkspaceMedia(input, images, snap)[0].targetUpdated).toBeUndefined();
    snap.takes[0].provenance = { targetSnapshot: { ...targetSnapshot, entityId: "foreign" }, targetUpdated: true };
    expect(snapshotWorkspaceMedia(input, {}, snap)[0].targetSnapshot).toBeUndefined();
    expect(snapshotWorkspaceMedia(input, {}, snap)[0].targetUpdated).toBeUndefined();
  });

  it("keeps native target evidence scoped and does not infer an original file's current target", () => {
    const targetSnapshot = { schemaVersion: 1, entityId: "voice", revision: 2 };
    const snap = realSnapshot({ entities: [{ id: "voice", type: "audio", title: "声音", revision: 3 }], assets: [{ id: "audio", mimeType: "audio/wav" }, { id: "original", mimeType: "image/png", metadata: { provenance: { targetSnapshot, targetUpdated: true } } }], takes: [take("spoken", "voice", "audio", { provenance: { targetSnapshot } })] });
    const assets = snapshotWorkspaceMedia(project(), {}, snap);
    expect(assets[0]).toMatchObject({ media: "audio", targetSnapshot, targetUpdated: true });
    expect(assets[1].targetSnapshot).toBeUndefined();
    expect(assets[1].targetUpdated).toBeUndefined();
  });

  it("projects each image version's recorded provider fields without borrowing another version's source", () => {
    const input = project({ characters: [card("hero", { prompt: "当前已经修改的描述" })] });
    const images = { hero: [candidate("hero", "recorded", { assetId: "recorded-png", prompt: "原生成描述" }), candidate("hero", "legacy", { assetId: "legacy-png", origin: undefined })] };
    const provenance = { runId: "original-run", providerModel: "original-model", providerAdapter: "original-adapter", providerRequestId: "original-request", prompt: "原生成描述", endpoint: "private-endpoint", apiKey: "private-key" };
    const originalProvenance = structuredClone(provenance);
    const snap = realSnapshot({
      assets: [{ id: "recorded-png", mimeType: "image/png" }, { id: "legacy-png", mimeType: "image/png" }],
      takes: [take("recorded", "hero", "recorded-png", { provenance }), take("legacy", "hero", "legacy-png")],
    });
    const assets = snapshotWorkspaceMedia(input, images, snap);
    expect(assets).toHaveLength(2);
    expect(assets[0]).toMatchObject({ providerModel: "original-model", providerAdapter: "original-adapter", providerRequestId: "original-request", sourcePrompt: "原生成描述" });
    for (const field of ["providerModel", "providerAdapter", "providerRequestId"] as const) expect(assets[1][field]).toBeUndefined();
    expect(assets[1].sourcePrompt).toBeUndefined();
    expect(assets[1].prompt).toBe("当前已经修改的描述");
    expect(assets[0]).not.toHaveProperty("endpoint");
    expect(assets[0]).not.toHaveProperty("apiKey");
    expect(images.hero[0]).not.toHaveProperty("providerModel");
    expect(provenance).toEqual(originalProvenance);
  });

  it("reads native audio, video and original-file provider fields only from their own records", () => {
    const snap = realSnapshot({
      assets: [
        { id: "audio", mimeType: "audio/wav" }, { id: "video", mimeType: "video/mp4" },
        { id: "original", mimeType: "image/png", metadata: { provenance: { providerModel: "original-model", providerAdapter: "original-adapter", providerRequestId: "original-request", endpoint: "private-endpoint", apiKey: "private-key" } } },
      ],
      takes: [
        take("audio-take", "voice", "audio", { provenance: { runId: "audio-run", providerModel: "audio-model", providerAdapter: "audio-adapter", providerRequestId: "audio-request" } }),
        take("video-take", "movie", "video", { provenance: { runId: "video-run", providerModel: "video-model", providerAdapter: "video-adapter" } }),
      ],
    });
    const assets = snapshotWorkspaceMedia(project(), {}, snap);
    expect(assets.find((asset) => asset.assetId === "audio")).toMatchObject({ media: "audio", providerModel: "audio-model", providerAdapter: "audio-adapter", providerRequestId: "audio-request" });
    const video = assets.find((asset) => asset.assetId === "video")!;
    expect(video).toMatchObject({ media: "video", providerModel: "video-model", providerAdapter: "video-adapter" });
    expect(video.providerRequestId).toBeUndefined();
    const original = assets.find((asset) => asset.assetId === "original")!;
    expect(original).toMatchObject({ providerModel: "original-model", providerAdapter: "original-adapter", providerRequestId: "original-request" });
    expect(original.origin).toBeUndefined();
    expect(original.runId).toBeUndefined();
    expect(original).not.toHaveProperty("endpoint");
    expect(original).not.toHaveProperty("apiKey");
  });

  it("keeps malformed, blank and inherited provider fields unrecorded", () => {
    for (const provenance of [
      { providerModel: " ", providerAdapter: 42, providerRequestId: [] },
      { providerModel: {}, providerAdapter: "\t", providerRequestId: false },
      Object.create({ providerModel: "inherited-model", providerAdapter: "inherited-adapter", providerRequestId: "inherited-request" }) as Record<string, unknown>,
    ]) {
      const snap = realSnapshot({
        assets: [{ id: "media", mimeType: "video/mp4" }, { id: "original", mimeType: "image/png", metadata: { provenance } }],
        takes: [take("native", "movie", "media", { provenance })],
      });
      for (const asset of snapshotWorkspaceMedia(project(), {}, snap)) {
        expect(asset.providerModel).toBeUndefined();
        expect(asset.providerAdapter).toBeUndefined();
        expect(asset.providerRequestId).toBeUndefined();
      }
    }
  });

  it("uses the same recorded-source rules for native media and unassociated originals", () => {
    const snap = realSnapshot({
      assets: [
        { id: "unknown", mimeType: "audio/wav" }, { id: "generated", mimeType: "video/mp4" }, { id: "uploaded", mimeType: "audio/wav" },
        { id: "legacy-original", mimeType: "image/png", metadata: { provenance: { runId: " ", uploadSessionId: [] } } },
      ],
      takes: [
        take("unknown-take", "audio-node", "unknown", { provenance: { runId: " ", uploadSessionId: "\t" } }),
        take("generated-take", "video-node", "generated", { provenance: { runId: "real-video-run" } }),
        take("uploaded-take", "audio-node", "uploaded", { provenance: { runId: 123, uploadSessionId: "real-upload" } }),
      ],
    });
    const assets = snapshotWorkspaceMedia(project(), {}, snap);
    expect(assets).toHaveLength(4);
    expect(assets.find((asset) => asset.assetId === "unknown")).toMatchObject({ media: "audio" });
    expect(assets.find((asset) => asset.assetId === "unknown")?.origin).toBeUndefined();
    expect(assets.find((asset) => asset.assetId === "unknown")?.runId).toBeUndefined();
    expect(assets.find((asset) => asset.assetId === "generated")).toMatchObject({ origin: "generated", runId: "real-video-run" });
    expect(assets.find((asset) => asset.assetId === "uploaded")).toMatchObject({ origin: "upload" });
    expect(assets.find((asset) => asset.assetId === "legacy-original")?.origin).toBeUndefined();
    expect(assets.find((asset) => asset.assetId === "legacy-original")?.runId).toBeUndefined();
  });

  it("does not erase a recorded candidate source with missing or malformed enrichment", () => {
    const input = project({ characters: [card("hero")] });
    for (const origin of ["generated", "upload"] as const) {
      const images = { hero: [candidate("hero", "same", { assetId: "png", origin, ...(origin === "generated" ? { runId: "recorded-run" } : {}) })] };
      const snap = realSnapshot({ assets: [{ id: "png", mimeType: "image/png", width: 200, height: 300 }], takes: [take("same", "hero", "png", { provenance: { runId: " ", uploadSessionId: 42 } })] });
      const assets = snapshotWorkspaceMedia(input, images, snap);
      expect(assets).toHaveLength(1);
      expect(assets[0]).toMatchObject({ origin, width: 200, height: 300 });
      expect(assets[0].runId).toBe(origin === "generated" ? "recorded-run" : undefined);
      expect(images.hero[0]).not.toHaveProperty("width");
    }
  });

  it("includes native audio/video, voice and prop references with true durations and usages",()=>{
    const input=project({characters:[card("hero")]});
    const snap=realSnapshot({
      entities:[{id:"voice",type:"audio",title:"老李声音",properties:{tags:["voice"]},revision:1},{id:"movie",type:"video",title:"炉火片段",revision:1},{id:"tool",type:"reference",title:"扳手",properties:{tags:["prop"]},revision:1}],
      assets:[{id:"wav",mimeType:"audio/wav",name:"voice.wav",durationMs:2430,size:300,sha256:"true-hash"},{id:"mp4",mimeType:"video/mp4",width:1280,height:720,durationMs:5000},{id:"png",mimeType:"image/png",width:24,height:32}],
      takes:[take("speech","voice","wav",{provenance:{uploadSessionId:"upload"}}),take("film","movie","mp4",{provenance:{runId:"run-video",referenceAssetIds:["wav","png"]}}),take("prop","tool","png")],
      clips:[{id:"clip",revision:1,kind:"media",takeId:"film"}],boardItems:[{id:"movie-position",entityId:"movie",x:20,y:30,revision:1}],
    });
    const assets=snapshotWorkspaceMedia(input,{},snap);
    expect(assets).toHaveLength(3);
    expect(assets[0]).toMatchObject({id:"take:speech",kind:"voice",media:"audio",durationMs:2430,sha256:"true-hash",origin:"upload",canFocus:false,adopted:false});
    expect(assets[1]).toMatchObject({media:"video",kind:"video",width:1280,height:720,runId:"run-video",usedInClips:1,adopted:false,canFocus:true});
    expect(assets[2]).toMatchObject({kind:"prop",media:"image"});
    expect(workspaceAssetReferences(assets[1],assets)).toEqual([expect.objectContaining({assetId:"wav",title:"老李声音",media:"audio"}),expect.objectContaining({assetId:"png",title:"扳手",media:"image"})]);
    expect(filterWorkspaceAssets(assets,{media:"audio",query:"voice.wav"})).toEqual([assets[0]]);
    expect(filterWorkspaceAssets(assets,{query:"voice"})).toEqual([assets[0]]);
    expect(filterWorkspaceAssets(assets,{adoption:"adopted"})).toEqual([]);
  });
  it("enriches existing image candidates once and does not resurrect rejected takes as orphan assets",()=>{
    const input=project({characters:[card("hero")]});
    const images={hero:[candidate("hero","same",{assetId:"png"})]};
    const snap=realSnapshot({entities:[{id:"hero",type:"character",title:"英雄",properties:{tags:["blocking"]},revision:1}],assets:[{id:"png",mimeType:"image/png",width:200,height:300},{id:"rejected",mimeType:"video/mp4"}],takes:[take("same","hero","png"),take("rejected-take","hero","rejected",{status:"rejected"})]});
    const assets=snapshotWorkspaceMedia(input,images,snap);
    expect(assets).toHaveLength(1);
    expect(assets[0]).toMatchObject({id:"take:same",kind:"character",media:"image",width:200,height:300,tags:["blocking"],canFocus:true});
    expect(images.hero[0]).not.toHaveProperty("width");
    const adopted=snapshotWorkspaceMedia(project({characters:[card("hero",{image:"/old-image",takeId:"same"})]}),{},snap);
    expect(adopted[0]).toMatchObject({assetId:"png",takeId:"same",width:200,height:300,adopted:true});
  });
  it("shows true unassociated originals, ignores unsupported MIME, and never guesses media from names",()=>{
    const snap=realSnapshot({assets:[{id:"video",mimeType:"video/mp4",name:"original.mp4",durationMs:4000},{id:"notvideo",mimeType:"application/octet-stream",name:"fake-video.mp4"},{id:"doc",mimeType:"text/plain",name:"notes.txt"}],assetMetadata:[{assetId:"doc",displayName:"现场记录",purpose:"续写参考",tags:["工业"]}]});
    const assets=snapshotWorkspaceMedia(project(),{},snap);
    expect(assets).toHaveLength(2);
    expect(assets[0]).toMatchObject({id:"asset:video",media:"video",canFocus:false,adopted:false,cardId:""});
    expect(assets[1]).toMatchObject({title:"现场记录",media:"text",purpose:"续写参考",tags:["工业"]});
    expect(filterWorkspaceAssets(assets,{media:"text",query:"续写"})).toEqual([assets[1]]);
    expect(snapshotWorkspaceMedia(project(),{},realSnapshot({project:{...snap.project,id:"foreign"},assets:snap.assets}))).toEqual([]);
    expect(snapshotWorkspaceMedia(project(),{},realSnapshot())).toEqual([]);
  });
  it("keeps ordinary originals visible while hiding source-bound masks without changing the snapshot", () => {
    const snap = realSnapshot({ assets: [
      { id: "source", mimeType: "image/png", name: "source.png" },
      { id: "mask", mimeType: "image/png", name: "mask.png", metadata: { purpose: "mask", sourceAssetId: "source" } },
      { id: "ordinary", mimeType: "image/png", name: "mask.png" },
    ], assetMetadata: [{ assetId: "mask", purpose: "general" }] });
    const before = structuredClone(snap);
    const assets = snapshotWorkspaceMedia(project(), {}, snap);
    expect(assets.map((asset) => asset.assetId)).toEqual(["source", "ordinary"]);
    expect(snap).toEqual(before);
    expect(snap.assets.find((asset) => asset.id === "mask")?.metadata).toEqual({ purpose: "mask", sourceAssetId: "source" });
    expect(snap.takes).toEqual([]);
  });
});
