import { createHash } from "node:crypto";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { Http, Method } from "./http";
import type { Session, Snapshot } from "./types";
import { getSnapshot, sendCommand } from "./projects";
import { cancelLibraryUpload, hashMediaFile, libraryMedia, setLibraryPurpose, uploadLibraryFile, uploadMediaType, type LibraryUpload } from "./media-library";

vi.mock("./projects", () => ({ getSnapshot: vi.fn(), sendCommand: vi.fn() }));
const session = {} as Session;
const sha = (value: string | Uint8Array) => createHash("sha256").update(value).digest("hex");
const clone = <T,>(value: T): T => structuredClone(value);
const source = () => new File(["hello world"], "voice.wav", { type: "audio/wav" });
const snapshot = { project: { id:"project", branchId:"branch", boardId:"board", timelineId:"timeline", name:"测试", kind:"image", description:"", tags:[], revision:1 }, brief:{id:"brief",revision:1}, entities:[], takes:[], assets:[], boardItems:[], relations:[] } as unknown as Snapshot;

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>(done => { resolve = done; });
  return { promise, resolve };
}

function uploadServer(options: { lost?: "create" | "part" | "complete"; unconfirmed?: boolean } = {}) {
  let current: LibraryUpload | undefined;
  let lost = false;
  const calls: { method:Method; path:string; body?:unknown; headers?:Record<string,string> }[] = [];
  const request = (async (method:Method, path:string, body?:unknown, headers?:Record<string,string>) => {
    calls.push({method,path,body,headers});
    if (method === "GET" && path.startsWith("/uploads?")) return { items:current?[clone(current)]:[], quota:{ limits:{audio:1000,image:1000,video:1000,text:1000}, usedBytes:0,reservedBytes:0,limitBytes:10000 } };
    if (method === "POST" && path === "/uploads") {
      current = { ...(body as LibraryUpload), state:"uploading", chunkSize:4, receivedBytes:0, parts:[] };
      if (options.lost === "create" && !lost) { lost=true; throw new Error("response lost"); }
      return clone(current);
    }
    if (!current) throw new Error(`unexpected ${method} ${path}`);
    if (method === "GET") return clone(current);
    if (method === "PUT") {
      const part=Number(path.match(/parts\/(\d+)/)?.[1]);
      const sum=new URLSearchParams(path.split("?")[1]).get("sha256")!;
      expect(headers?.["Content-Type"]).toBe("application/octet-stream");
      expect(body).toBeInstanceOf(Blob);
      const bytes=new Uint8Array(await (body as Blob).arrayBuffer());
      expect(sha(bytes)).toBe(sum);
      if (!options.unconfirmed) { current.parts.push({part,size:bytes.length,sha256:sum});current.receivedBytes+=bytes.length; }
      if (options.lost === "part" && !lost) { lost=true; throw new Error("response lost"); }
      return clone(current);
    }
    if (path.endsWith("/cancel")) { current.state="cancelled";return clone(current); }
    if (path.endsWith("/complete")) {
      expect(current.receivedBytes).toBe(current.size);
      current.state="completed";
      current.result={asset:{id:"asset",mimeType:current.mimeType},take:{id:"take",entityId:current.entityId||"native-audio",assetId:"asset",selected:false,revision:1,createdAt:"2026-10-16T00:00:00Z"}};
      if(options.lost === "complete" && !lost){lost=true;throw new Error("response lost");}
      return clone(current);
    }
    throw new Error(`unexpected ${method} ${path}`);
  }) as Http["request"];
  return { transport:{request}, calls, state:()=>clone(current!), seed(value:LibraryUpload){current=clone(value);} };
}

describe("media source identity",()=>{
  it("matches independent SHA-256 at padding and streaming boundaries",async()=>{
    for(const size of [0,1,55,56,63,64,65,127,128,8*1024*1024+19]){
      const bytes=Uint8Array.from({length:size},(_,i)=>(i*31+7)%256);
      const progress:number[]=[];
      expect(await hashMediaFile(new Blob([bytes]),undefined,value=>progress.push(value))).toBe(sha(bytes));
      if(size)expect(progress.at(-1)).toBe(size);
      expect(progress.every(value=>value<=size)).toBe(true);
    }
  });
  it("classifies actual MIME and safe file hints without URL guesses",()=>{
    expect(libraryMedia("application/octet-stream")).toBeNull();
    expect(libraryMedia("audio/mp4")).toBe("audio");
    expect(uploadMediaType({name:"VOICE.WAV",type:""})).toEqual({kind:"audio",mimeType:"audio/wav"});
    expect(uploadMediaType({name:"notes.md",type:""})).toEqual({kind:"text",mimeType:"text/plain"});
    expect(uploadMediaType({name:"looks.png",type:"image/svg+xml"})).toBeNull();
    expect(uploadMediaType({name:"unknown.bin",type:""})).toBeNull();
  });
});

describe("verified resumable media upload",()=>{
  beforeEach(()=>{vi.mocked(getSnapshot).mockReset().mockResolvedValue(snapshot);vi.mocked(sendCommand).mockReset();});
  it("sends exact source and per-part hashes, then leaves the native take unselected",async()=>{
    const server=uploadServer();
    const result=await uploadLibraryFile({file:source(),projectId:"project",branchId:"branch",session,transport:server.transport});
    expect(result.result?.take.selected).toBe(false);
    expect(server.calls.filter(call=>call.method==="PUT")).toHaveLength(3);
    expect(server.calls.find(call=>call.path==="/uploads")?.body).toMatchObject({kind:"audio",mimeType:"audio/wav",size:11,sha256:sha("hello world")});
    expect(server.calls.filter(call=>call.path.endsWith("/complete"))).toHaveLength(1);
    expect(sendCommand).not.toHaveBeenCalled();
  });
  it("pauses at a confirmed boundary and skips confirmed parts after selecting the same file",async()=>{
    const server=uploadServer();const controller=new AbortController();
    await expect(uploadLibraryFile({file:source(),projectId:"project",branchId:"branch",session,transport:server.transport,signal:controller.signal,onProgress:progress=>{if(progress.phase==="uploading"&&progress.bytes===4)controller.abort();}})).rejects.toMatchObject({name:"AbortError"});
    const paused=server.state();expect(paused.receivedBytes).toBe(4);
    const result=await uploadLibraryFile({file:source(),projectId:"project",branchId:"branch",session,transport:server.transport,resume:paused});
    expect(result.state).toBe("completed");
    expect(server.calls.filter(call=>call.method==="PUT").map(call=>call.path.match(/parts\/(\d+)/)?.[1])).toEqual(["0","1","2"]);
    expect(server.calls.filter(call=>call.path==="/uploads")).toHaveLength(1);
  });
  it("rejects another local source before resuming any bytes",async()=>{
    const server=uploadServer();const controller=new AbortController();
    await expect(uploadLibraryFile({file:source(),projectId:"project",branchId:"branch",session,transport:server.transport,signal:controller.signal,onProgress:p=>{if(p.session)controller.abort();}})).rejects.toMatchObject({name:"AbortError"});
    await expect(uploadLibraryFile({file:new File(["wrong bytes"],"voice.wav",{type:"audio/wav"}),projectId:"project",branchId:"branch",session,transport:server.transport,resume:server.state()})).rejects.toThrow("原件不一致");
    expect(server.calls.filter(call=>call.method==="PUT")).toHaveLength(0);
  });
  it.each(["create","part","complete"] as const)("recovers a lost %s response by reading its immutable session, without replaying writes",async lost=>{
    const server=uploadServer({lost});
    const result=await uploadLibraryFile({file:source(),projectId:"project",branchId:"branch",session,transport:server.transport});
    expect(result.state).toBe("completed");
    expect(server.calls.filter(call=>call.path==="/uploads")).toHaveLength(1);
    expect(server.calls.filter(call=>call.method==="PUT")).toHaveLength(3);
    expect(server.calls.filter(call=>call.path.endsWith("/complete"))).toHaveLength(1);
    expect(server.calls.some(call=>call.method==="GET"&&call.path===`/uploads/${result.id}`)).toBe(true);
  });
  it("stops on an unknown part result unless the server confirms the exact chunk",async()=>{
    const server=uploadServer({lost:"part",unconfirmed:true});
    await expect(uploadLibraryFile({file:source(),projectId:"project",branchId:"branch",session,transport:server.transport})).rejects.toThrow("response lost");
    expect(server.calls.filter(call=>call.method==="PUT")).toHaveLength(1);
    expect(server.calls.filter(call=>call.path.endsWith("/complete"))).toHaveLength(0);
  });
  it("imports plain text into a reference entity instead of creating a replacement script",async()=>{
    const server=uploadServer();
    await uploadLibraryFile({file:new File(["source notes"],"notes.txt",{type:"text/plain"}),projectId:"project",branchId:"branch",session,transport:server.transport});
    expect(sendCommand).toHaveBeenCalledOnce();
    expect(vi.mocked(sendCommand).mock.calls[0][2]).toMatchObject({type:"entity.create",payload:{type:"reference",title:"notes.txt"}});
    const command=vi.mocked(sendCommand).mock.calls[0][2];
    expect(server.calls.find(call=>call.path==="/uploads")?.body).toMatchObject({entityId:command.payload.id,kind:"text"});
  });
  it("does not create a reference or upload when paused during the original snapshot read",async()=>{
    const server=uploadServer(),controller=new AbortController(),reading=deferred<Snapshot>();
    vi.mocked(getSnapshot).mockReturnValueOnce(reading.promise);
    const outcome=uploadLibraryFile({file:new File(["source notes"],"notes.txt",{type:"text/plain"}),projectId:"project",branchId:"branch",session,transport:server.transport,signal:controller.signal}).catch(error=>error);
    await vi.waitFor(()=>expect(getSnapshot).toHaveBeenCalledOnce());
    controller.abort();reading.resolve(snapshot);
    expect(await outcome).toMatchObject({name:"AbortError"});
    expect(sendCommand).not.toHaveBeenCalled();
    expect(server.calls.filter(call=>call.method!=="GET")).toEqual([]);
  });
  it("keeps the original reference command but does not start an upload when paused during that command",async()=>{
    const server=uploadServer(),controller=new AbortController(),writing=deferred<Awaited<ReturnType<typeof sendCommand>>>();
    vi.mocked(sendCommand).mockReturnValueOnce(writing.promise);
    const outcome=uploadLibraryFile({file:new File(["source notes"],"notes.txt",{type:"text/plain"}),projectId:"project",branchId:"branch",session,transport:server.transport,signal:controller.signal}).catch(error=>error);
    await vi.waitFor(()=>expect(sendCommand).toHaveBeenCalledOnce());
    const command=vi.mocked(sendCommand).mock.calls[0][2];
    controller.abort();writing.resolve({} as Awaited<ReturnType<typeof sendCommand>>);
    expect(await outcome).toMatchObject({name:"AbortError"});
    expect(sendCommand).toHaveBeenCalledOnce();
    expect(vi.mocked(sendCommand).mock.calls[0][2]).toBe(command);
    expect(command).toMatchObject({type:"entity.create",payload:{id:expect.any(String),type:"reference"}});
    expect(server.calls.filter(call=>call.method!=="GET")).toEqual([]);
  });
  it("preserves the original upload and confirmed parts when paused at the checking handoff",async()=>{
    const server=uploadServer(),controller=new AbortController();
    const outcome=uploadLibraryFile({file:source(),projectId:"project",branchId:"branch",session,transport:server.transport,signal:controller.signal,onProgress:progress=>{if(progress.phase==="checking")controller.abort();}}).catch(error=>error);
    expect(await outcome).toMatchObject({name:"AbortError"});
    const original=server.state();
    expect(original).toMatchObject({state:"uploading",receivedBytes:11});
    expect(server.calls.filter(call=>call.path==="/uploads")).toHaveLength(1);
    expect(server.calls.filter(call=>call.method==="PUT")).toHaveLength(3);
    expect(server.calls.filter(call=>call.path.endsWith("/complete"))).toEqual([]);
    expect(server.calls.filter(call=>call.path.endsWith("/cancel"))).toEqual([]);
    const resumed=await uploadLibraryFile({file:source(),projectId:"project",branchId:"branch",session,transport:server.transport,resume:original});
    expect(resumed).toMatchObject({id:original.id,state:"completed"});
    expect(server.calls.filter(call=>call.path==="/uploads")).toHaveLength(1);
    expect(server.calls.filter(call=>call.method==="PUT")).toHaveLength(3);
    expect(server.calls.filter(call=>call.path.endsWith("/complete"))).toHaveLength(1);
  });
  it("cancels the real upload session without touching any take",async()=>{
    const server=uploadServer();const controller=new AbortController();
    await expect(uploadLibraryFile({file:source(),projectId:"project",branchId:"branch",session,transport:server.transport,signal:controller.signal,onProgress:p=>{if(p.session)controller.abort();}})).rejects.toMatchObject({name:"AbortError"});
    expect((await cancelLibraryUpload(server.state().id,server.transport)).state).toBe("cancelled");
    expect(sendCommand).not.toHaveBeenCalled();
  });
  it("persists reference purpose with the current entity revision and preserves unrelated properties",async()=>{
    vi.mocked(getSnapshot).mockResolvedValue({...snapshot,entities:[{id:"voice",type:"audio",title:"声音原件",revision:8,properties:{tags:["custom","blocking"],sourceNote:"录音原件",volume:0.7}}]});
    await setLibraryPurpose(session,"project","voice","voice");
    expect(sendCommand).toHaveBeenCalledOnce();
    expect(vi.mocked(sendCommand).mock.calls[0][2]).toMatchObject({type:"entity.update",entityIds:["voice"],expected:{voice:8},payload:{id:"voice",properties:{tags:["custom","voice"],sourceNote:"录音原件",volume:0.7}}});
  });
});
