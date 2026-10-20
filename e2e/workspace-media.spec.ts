import { execFileSync } from "node:child_process";
import { mkdtemp, mkdir, readFile, rmdir, unlink } from "node:fs/promises";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { fileURLToPath } from "node:url";
import { expect, test, type Page } from "@playwright/test";
import { card, projectSnapshot, signIn, solidPng } from "./helpers";

const evidence=fileURLToPath(new URL("../evidence/workspace-media-20261016/",import.meta.url));
const library=(page:Page)=>page.getByRole("region",{name:"项目素材",exact:true});
let fixtureDirectory="";
let video:Buffer;

// These are local test originals, never provider output or shared project data.
function wav(dataBytes=16000){
  const bytes=Buffer.alloc(44+dataBytes);
  bytes.write("RIFF",0);bytes.writeUInt32LE(36+dataBytes,4);bytes.write("WAVEfmt ",8);bytes.writeUInt32LE(16,16);
  bytes.writeUInt16LE(1,20);bytes.writeUInt16LE(1,22);bytes.writeUInt32LE(8000,24);bytes.writeUInt32LE(16000,28);bytes.writeUInt16LE(2,32);bytes.writeUInt16LE(16,34);
  bytes.write("data",36);bytes.writeUInt32LE(dataBytes,40);
  for(let i=0;i<dataBytes/2;i++)bytes.writeInt16LE(Math.round(Math.sin(i*2*Math.PI*220/8000)*2000),44+i*2);
  return bytes;
}

test.beforeAll(async()=>{
  fixtureDirectory=await mkdtemp(join(tmpdir(),"orafo-media-proof-"));
  const path=join(fixtureDirectory,"original.mp4");
  execFileSync("ffmpeg",["-hide_banner","-loglevel","error","-f","lavfi","-i","color=c=0x345044:s=128x72:d=1","-c:v","libx264","-pix_fmt","yuv420p","-movflags","+faststart","-y",path],{windowsHide:true});
  video=await readFile(path);
});
test.afterAll(async()=>{if(fixtureDirectory){await unlink(join(fixtureDirectory,"original.mp4"));await rmdir(fixtureDirectory);}});

async function newImageProject(page:Page){
  await signIn(page);
  await page.getByRole("tab",{name:"图像",exact:true}).click();
  await expect(page.getByRole("button",{name:"张数",exact:true})).toContainText("张数 1");
  await page.getByLabel("你的创作想法",{exact:true}).fill(`[验收] 素材原件 ${Date.now()}`);
  await page.getByRole("button",{name:"开始创作",exact:true}).click();
  await page.getByRole("tab",{name:"工作流",exact:true}).click();
  await expect(page.locator("article.graph-shot").first()).toBeVisible();
  const projectId=await page.evaluate(()=>location.hash.slice("#editor/".length));
  await page.getByRole("tab",{name:"项目素材",exact:true}).click();
  await expect(library(page).getByRole("button",{name:"上传素材",exact:true})).toBeEnabled();
  return projectId;
}
async function openMedia(page:Page,name:string){
  await library(page).getByRole("button",{name:`预览${name}`,exact:true}).click();
  return page.getByRole("dialog",{name,exact:true});
}

test("真实多媒体上传、原地播放、用途引用、画布定位与刷新续传",async({page})=>{
  test.setTimeout(180_000);
  const runtimePosts:string[]=[];
  await page.route(/\/api\/v1\/runtime\/runs(?:\?.*)?$/,async route=>{
    if(route.request().method()!=="POST")return route.continue();
    runtimePosts.push(route.request().postDataJSON()?.modality??"unknown");
    await route.abort("blockedbyclient");
  });
  const projectId=await newImageProject(page);
  const before=await projectSnapshot(page,projectId);
  const originalScripts=before.entities.filter((row:{type:string})=>row.type==="script"||row.type==="text").map((row:{id:string;content:unknown})=>({id:row.id,content:row.content}));
  const input=library(page).getByLabel("上传项目素材文件",{exact:true});
  await input.setInputFiles([
    {name:"prop-original.png",mimeType:"image/png",buffer:solidPng(64,40)},
    {name:"continuity-notes.txt",mimeType:"text/plain",buffer:Buffer.from("工厂道具和人物连续性参考原件。")},
    {name:"voice-original.wav",mimeType:"audio/wav",buffer:wav()},
    {name:"video-original.mp4",mimeType:"video/mp4",buffer:video},
  ]);
  await expect(library(page).getByRole("status")).toContainText("已登记 video-original.mp4",{timeout:60_000});
  await expect(input).toBeAttached();
  const imported=await projectSnapshot(page,projectId);
  expect(imported.assets.filter((row:{name:string})=>["prop-original.png","continuity-notes.txt","voice-original.wav","video-original.mp4"].includes(row.name))).toHaveLength(4);
  for(const original of originalScripts)expect(imported.entities.find((row:{id:string})=>row.id===original.id)?.content).toEqual(original.content);
  const textEntity=imported.entities.find((row:{title:string})=>row.title==="continuity-notes.txt");
  expect(textEntity.type).toBe("reference");
  const importedIds=new Set(imported.assets.map((row:{id:string})=>row.id));
  const importedTakes=imported.takes.filter((row:{assetId:string})=>importedIds.has(row.assetId));
  expect(importedTakes).toHaveLength(4);
  expect(importedTakes.every((row:{selected:boolean})=>!row.selected)).toBe(true);

  await library(page).getByRole("navigation",{name:"媒体类型"}).getByRole("button",{name:/^音频/}).click();
  await expect(library(page).locator(".workspace-asset-card")).toHaveCount(1);
  const inlineAudio=library(page).locator("audio");
  await inlineAudio.click({position:{x:18,y:17}});
  await expect.poll(()=>inlineAudio.evaluate((element:HTMLAudioElement)=>!element.paused&&element.currentTime>0)).toBe(true);
  let preview=await openMedia(page,"voice-original.wav");
  await expect(preview.getByRole("button",{name:"采用这张图片",exact:true})).toHaveCount(0);
  await preview.getByLabel("素材用途",{exact:true}).selectOption("voice");
  await expect(preview.getByText("这是音色参考原件，尚未作为声音输入交给视频或配音生成。",{exact:true})).toBeVisible();
  await expect.poll(async()=>{const snap=await projectSnapshot(page,projectId);return snap.entities.find((row:{title:string})=>row.title==="voice-original.wav")?.properties?.tags??[];}).toContain("voice");
  await preview.getByRole("button",{name:"查看实际使用位置",exact:true}).click();
  await expect(preview.locator(".workspace-library-usages")).toContainText("原件登记");
  await expect(preview.getByRole("link",{name:"打开原件",exact:true})).toBeVisible();
  await preview.getByRole("button",{name:"Close",exact:true}).click();

  await library(page).getByRole("navigation",{name:"媒体类型"}).getByRole("button",{name:/^视频/}).click();
  const inlineVideo=library(page).locator("video");
  await expect.poll(()=>inlineVideo.evaluate((element:HTMLVideoElement)=>element.readyState)).toBeGreaterThanOrEqual(1);
  await library(page).getByRole("button",{name:"播放video-original.mp4",exact:true}).click();
  await expect.poll(()=>inlineVideo.evaluate((element:HTMLVideoElement)=>!element.paused&&element.currentTime>0)).toBe(true);
  preview=await openMedia(page,"video-original.mp4");
  await expect(preview.getByRole("paragraph").filter({hasText:"128 × 72 像素"})).toBeVisible();
  await expect(preview.locator("video")).toHaveAttribute("controls","");
  await mkdir(evidence,{recursive:true});
  await page.screenshot({path:join(evidence,"desktop-video-preview.png"),fullPage:true,animations:"disabled"});
  await page.setViewportSize({width:390,height:844});
  await expect(preview).toBeVisible();
  await page.screenshot({path:join(evidence,"mobile-video-preview.png"),fullPage:true,animations:"disabled"});
  await page.setViewportSize({width:1440,height:900});
  await preview.getByRole("button",{name:"Close",exact:true}).click();
  await library(page).getByRole("navigation",{name:"媒体类型"}).getByRole("button",{name:/^图片/}).click();
  await library(page).getByRole("button",{name:"预览prop-original.png，候选",exact:true}).click();
  preview=page.getByRole("dialog",{name:"prop-original.png",exact:true});
  await preview.getByLabel("素材用途",{exact:true}).selectOption("prop");
  await expect(preview.locator(".workspace-asset-preview-kind")).toContainText("道具");
  const propTake=(await projectSnapshot(page,projectId)).takes.find((row:{assetId:string})=>row.assetId===imported.assets.find((row:{name:string})=>row.name==="prop-original.png").id);
  await preview.getByRole("button",{name:"定位画布",exact:true}).click();
  await expect(page.getByRole("tab",{name:"工作流",exact:true})).toHaveAttribute("aria-selected","true");
  await expect(card(page,propTake.entityId)).toBeVisible();
  await expect(card(page,propTake.entityId)).toHaveClass(/free-node-selected/);
  const propBefore=(await projectSnapshot(page,projectId)).boardItems.find((row:{entityId:string})=>row.entityId===propTake.entityId);
  const propHeader=await card(page,propTake.entityId).locator(".auxiliary-node-head").boundingBox();
  expect(propHeader).toBeTruthy();
  const dragStart={x:propHeader!.x+32,y:propHeader!.y+propHeader!.height/2};
  await page.mouse.move(dragStart.x,dragStart.y);
  await page.mouse.down();
  await page.mouse.move(dragStart.x+84,dragStart.y+36,{steps:8});
  const propMoved=await card(page,propTake.entityId).evaluate(element=>({x:parseFloat(element.style.left),y:parseFloat(element.style.top)}));
  expect(propMoved.x).toBeGreaterThan(propBefore.x);
  expect(propMoved.y).toBeGreaterThan(propBefore.y);
  await page.mouse.up();
  await page.reload();
  await expect(page.locator("article.graph-shot").first()).toBeVisible();
  await expect.poll(async()=>{const snap=await projectSnapshot(page,projectId);const item=snap.boardItems.find((row:{id:string})=>row.id===propBefore.id);return item?{x:item.x,y:item.y}:null;}).toEqual(propMoved);
  await expect(card(page,propTake.entityId)).toHaveCSS("left",`${propMoved.x}px`);
  await expect(card(page,propTake.entityId)).toHaveCSS("top",`${propMoved.y}px`);
  await page.getByRole("tab",{name:"项目素材",exact:true}).click();
  await library(page).getByRole("navigation",{name:"媒体类型"}).getByRole("button",{name:/^文字/}).click();
  await library(page).getByRole("button",{name:"预览continuity-notes.txt",exact:true}).click();
  preview=page.getByRole("dialog",{name:"continuity-notes.txt",exact:true});
  await expect(preview.locator(".workspace-asset-preview-text")).toContainText("工厂道具和人物连续性参考原件。");
  await preview.getByRole("button",{name:"Close",exact:true}).click();

  const resumeFile={name:"resume-voice.wav",mimeType:"audio/wav",buffer:wav(9*1024*1024)};
  const parts:number[]=[];let breakOnce=true;
  await page.route(/\/api\/v1\/uploads\/[^/]+\/parts\/\d+\?/,async route=>{
    const part=Number(new URL(route.request().url()).pathname.split("/").at(-1));parts.push(part);
    if(part===1&&breakOnce){breakOnce=false;return route.abort("connectionfailed");}
    return route.continue();
  });
  await input.setInputFiles(resumeFile);
  await expect(library(page).getByRole("alert")).toContainText("已确认的分片仍会保留",{timeout:60_000});
  const uploadTask=library(page).getByRole("region",{name:"上传任务",exact:true}).locator(".workspace-upload-row").filter({hasText:resumeFile.name});
  await expect(uploadTask).toContainText("已确认 88%");
  const afterBreak=await projectSnapshot(page,projectId);
  expect(afterBreak.assets.some((row:{name:string})=>row.name===resumeFile.name)).toBe(false);
  await page.reload();
  await expect(page.locator("article.graph-shot").first()).toBeVisible();
  await page.getByRole("tab",{name:"项目素材",exact:true}).click();
  await expect(uploadTask).toBeVisible();
  const chooser=page.waitForEvent("filechooser");
  await uploadTask.getByRole("button",{name:"继续上传",exact:true}).click();
  await (await chooser).setFiles(resumeFile);
  await expect(library(page).getByRole("status")).toContainText("已登记 resume-voice.wav",{timeout:60_000});
  expect(parts).toEqual([0,1,1]);
  const final=await projectSnapshot(page,projectId);
  expect(final.assets.filter((row:{name:string})=>row.name===resumeFile.name)).toHaveLength(1);
  const resumedTakes=final.takes.filter((row:{assetId:string;selected:boolean})=>final.assets.some((asset:{id:string;name:string})=>asset.id===row.assetId&&asset.name===resumeFile.name));
  expect(resumedTakes).toHaveLength(1);
  expect(resumedTakes[0].selected).toBe(false);
  expect(final.clips??[]).toEqual(before.clips??[]);
  expect(final.entities.find((row:{title:string})=>row.title==="voice-original.wav").properties.tags).toContain("voice");
  expect(runtimePosts).toEqual([]);
  await library(page).getByRole("navigation",{name:"媒体类型"}).getByRole("button",{name:/^音频/}).click();
  await mkdir(evidence,{recursive:true});
  await page.screenshot({path:join(evidence,"desktop-audio.png"),fullPage:true,animations:"disabled"});
  await page.setViewportSize({width:390,height:844});
  await expect(page.getByRole("complementary",{name:"创作助手"})).toBeVisible();
  await page.screenshot({path:join(evidence,"mobile-audio.png"),fullPage:true,animations:"disabled"});
});
