import { createHash, randomUUID } from 'node:crypto';
import { expect, type Page } from '@playwright/test';
import { prepare } from './help-test-fixtures';

const sha=(b:Buffer|string)=>createHash('sha256').update(b).digest('hex');
export const docxParagraphs=['第一章 雨夜','🎬周宁保留  原句\t与标点。','第二章 来信','她收起信件。'];
export const docxText=docxParagraphs.join('\n\n');
// Minimal deterministic stored ZIP; fixture bytes are never a real user book.
function crc32(b:Buffer){let c=0xffffffff;for(const v of b){c^=v;for(let n=0;n<8;n++)c=(c>>>1)^((c&1)?0xedb88320:0);}return(c^0xffffffff)>>>0;}
function zip(files:Record<string,string>){const local:Buffer[]=[],central:Buffer[]=[];let offset=0;for(const[name,value]of Object.entries(files)){const n=Buffer.from(name),b=Buffer.from(value),crc=crc32(b);const h=Buffer.alloc(30);h.writeUInt32LE(0x04034b50);h.writeUInt16LE(20,4);h.writeUInt32LE(crc,14);h.writeUInt32LE(b.length,18);h.writeUInt32LE(b.length,22);h.writeUInt16LE(n.length,26);local.push(h,n,b);const d=Buffer.alloc(46);d.writeUInt32LE(0x02014b50);d.writeUInt16LE(20,4);d.writeUInt16LE(20,6);d.writeUInt32LE(crc,16);d.writeUInt32LE(b.length,20);d.writeUInt32LE(b.length,24);d.writeUInt16LE(n.length,28);d.writeUInt32LE(offset,42);central.push(d,n);offset+=h.length+n.length+b.length;}const directory=Buffer.concat(central),end=Buffer.alloc(22);end.writeUInt32LE(0x06054b50);end.writeUInt16LE(Object.keys(files).length,8);end.writeUInt16LE(Object.keys(files).length,10);end.writeUInt32LE(directory.length,12);end.writeUInt32LE(offset,16);return Buffer.concat([...local,directory,end]);}
export const docxBinary=zip({'[Content_Types].xml':'<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types"><Override PartName="/word/document.xml" ContentType="application/vnd.openxmlformats-officedocument.wordprocessingml.document.main+xml"/></Types>','_rels/.rels':'<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships"><Relationship Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="word/document.xml"/></Relationships>','word/document.xml':'<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body>'+docxParagraphs.map(p=>'<w:p><w:r><w:t xml:space="preserve">'+p.replaceAll('&','&amp;').replaceAll('<','&lt;').replaceAll('\t','</w:t><w:tab/><w:t>')+'</w:t></w:r></w:p>').join('')+'</w:body></w:document>'});

export async function novelDocxFixture(page:Page){
 const f=await prepare(page,{project:true,savedDraft:''}),snapshot=f.snapshot;
 const scriptId=snapshot.entities.find(e=>['text','script'].includes(e.type))!.id;
 let starts=0,release:(()=>void)|undefined,started:(()=>void)|undefined,paused=false;
 let received:Promise<void>=Promise.resolve();
 const previews:{actor:string|undefined;filename:string;bytes:number;hash:string}[]=[],commands:string[]=[];
 await page.route(`**/api/v1/projects/${snapshot.project.id}/novel-source-preview?*`,async route=>{
  const r=route.request();expect(r.method()).toBe('POST');const url=new URL(r.url());expect([...url.searchParams.keys()].sort()).toEqual(['branchId','scriptId']);expect(url.searchParams.get('branchId')).toBe(snapshot.project.branchId);expect(url.searchParams.get('scriptId')).toBe(scriptId);
  const form=await new Response(r.postDataBuffer(),{headers:{'content-type':r.headers()['content-type']}}).formData();expect([...form.keys()]).toEqual(['file']);const file=form.get('file') as File,b=Buffer.from(await file.arrayBuffer());
  f.ledger.writes.push('POST /novel-source-preview');previews.push({actor:r.headers()['x-orafo-actor-id'],filename:file.name,bytes:b.length,hash:sha(b)});starts++;
  if(paused){started?.();await new Promise<void>(r=>{release=r;});}
  if(file.name==='拒绝.docx'&&b.toString()==='known unsupported fixture')return route.fulfill({status:400,json:{code:'invalid_argument',message:'仅支持 DOCX 主正文纯段落；表格未导入，旧预览保持不变'}});
  expect(b.equals(docxBinary)).toBe(true);let end=0;const paragraphs=docxParagraphs.map((p,index)=>{const start=end+(index?2:0);end=start+Array.from(p).length;return{ordinal:index+1,start,end};});
  await route.fulfill({json:{schemaVersion:1,scope:{projectId:snapshot.project.id,branchId:snapshot.project.branchId,scriptId},text:docxText,origin:{schemaVersion:1,format:'docx_main_text',originalName:file.name,originalByteLength:b.length,binarySHA256:sha(b),textSHA256:sha(docxText),extractorVersion:'docx-main-text-v1',part:'word/document.xml',paragraphs,originalStored:false}}}).catch(()=>{});
 });
 await page.route(`**/api/v1/projects/${snapshot.project.id}/commands`,async route=>{
  const r=route.request(),c=r.postDataJSON(),p=c.payload;
  if(r.method()!=='POST'||!['entity.create','entity.update','board.item.delete'].includes(c.type)){f.ledger.unhandled.push(`forbidden ${r.method()} ${c.type}`);return route.abort('blockedbyclient');}
  expect(c.projectId).toBe(snapshot.project.id);expect(c.branchId).toBe(snapshot.project.branchId);expect(c.actor.id).toBe(f.session.user.id);commands.push(c.type);f.ledger.writes.push(`POST /commands ${c.type}`);
  if(c.type==='entity.create'){expect(p.type).toBe('note');expect(p.properties.tags).toEqual(['orafo:novel:v1']);snapshot.entities.push({id:p.id,type:'note',title:p.title,content:p.content,properties:p.properties,revision:1});snapshot.boardItems.push({id:randomUUID(),entityId:p.id,x:p.x,y:p.y,revision:1});}
  else if(c.type==='entity.update'){const old=snapshot.entities.find(e=>e.id===p.id)!;expect(c.expectedRevisions[p.id]).toBe(old.revision);Object.assign(old,p,{revision:old.revision+1});}
  else {const item=snapshot.boardItems.find(i=>i.id===p.id)!;expect(c.expectedRevisions[item.id]).toBe(item.revision);const entity=snapshot.entities.find(e=>e.id===item.entityId)!;if(Object.prototype.hasOwnProperty.call(c.expectedRevisions,entity.id))expect(c.expectedRevisions[entity.id]).toBe(entity.revision);snapshot.boardItems=snapshot.boardItems.filter(i=>i.id!==p.id);}
  await route.fulfill({json:{commandId:c.commandId,status:'applied',revisions:{[p.id]:snapshot.entities.find(e=>e.id===p.id)?.revision??1}}});
 });
 return{...f,previews,commands,get starts(){return starts;},pause(){paused=true;received=new Promise(r=>{started=r;});return received;},release(){paused=false;release?.();},async open(){if(!await page.locator('.script-editor-dialog:visible').isVisible())await page.getByRole('button',{name:'故事',exact:true}).click();await page.locator('.script-editor-dialog:visible').getByRole('button',{name:'小说改编',exact:true}).click();await expect(page.getByRole('dialog',{name:'小说改编工作区',exact:true}).getByRole('button',{name:'选择原著文件',exact:true})).toBeEnabled();}};
}
