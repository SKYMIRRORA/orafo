import {afterEach,describe,expect,it,vi} from 'vitest';
import {readWatermarkSource,downloadWatermarkedCopy} from './account-authoring';
import {activateSessionScope,clearSessionScope} from './session-scope';
import type {Session} from './types';
import {api} from './http';
vi.mock('./http',()=>({api:{request:vi.fn()}}));
const preference={enabled:true,text:'原稿\r\n署名',position:'bottom-right' as const,opacity:0.6};
const session={workspace:{id:'workspace-a'},user:{id:'actor-a'},csrfToken:'csrf-a'} as Session;
afterEach(()=>{clearSessionScope();vi.unstubAllGlobals();vi.restoreAllMocks();vi.mocked(api.request).mockReset()});
describe('bounded watermark copies',()=>{
 it('refuses unknown media and oversized declared sources before decoding',async()=>{
  const invalidHeaders:HeadersInit[]=[{'content-type':'image/svg+xml'},{'content-type':'image/png','content-length':String(33*1024*1024)}];
  for(const headers of invalidHeaders){
   const cancel=vi.fn();const stream=new ReadableStream({cancel});
   await expect(readWatermarkSource(new Response(stream,{headers}),()=>{})).rejects.toThrow();expect(cancel).toHaveBeenCalledOnce();
  }
 });
 it('bounds chunked responses with no content length and cancels on scope changes',async()=>{
  const cancel=vi.fn();const stream=new ReadableStream({start(controller){controller.enqueue(new Uint8Array(17*1024*1024));controller.enqueue(new Uint8Array(17*1024*1024))},cancel});
  await expect(readWatermarkSource(new Response(stream,{headers:{'content-type':'image/png'}}),()=>{})).rejects.toThrow('32 MiB');expect(cancel).toHaveBeenCalledOnce();
  const scopedCancel=vi.fn();const scoped=new ReadableStream({start(controller){controller.enqueue(new Uint8Array(3))},cancel:scopedCancel});
  await expect(readWatermarkSource(new Response(scoped,{headers:{'content-type':'image/jpeg'}}),()=>{throw Error('scope changed')})).rejects.toThrow('scope changed');expect(scopedCancel).toHaveBeenCalledOnce();
 });
 it('rejects cross-origin sources and pins expected actor/workspace on the original file GET',async()=>{
  activateSessionScope(session);vi.stubGlobal('location',{href:'https://orafo.test/#assets',origin:'https://orafo.test'});
  const fetcher=vi.fn(async()=>new Response(new Uint8Array([1]),{headers:{'content-type':'image/png'}}));vi.stubGlobal('fetch',fetcher);vi.stubGlobal('createImageBitmap',vi.fn(async()=>{throw Error('decode sentinel')}));
  await expect(downloadWatermarkedCopy('https://other.test/file','x.png',preference)).rejects.toThrow('当前站点');expect(fetcher).not.toHaveBeenCalled();
  await expect(downloadWatermarkedCopy('/api/v1/assets/file','x.png',preference)).rejects.toThrow('decode sentinel');expect(fetcher).toHaveBeenCalledWith(new URL('https://orafo.test/api/v1/assets/file'),{credentials:'same-origin',headers:{'X-ORAFO-Actor-ID':'actor-a','X-ORAFO-Workspace-ID':'workspace-a'}});
 });
 it('rechecks the active cookie principal before browser handoff and closes the decoded source on rejection',async()=>{
  activateSessionScope(session);vi.stubGlobal('location',{href:'https://orafo.test/#assets',origin:'https://orafo.test'});
  vi.stubGlobal('fetch',vi.fn(async()=>new Response(new Uint8Array([1]),{headers:{'content-type':'image/png'}})));
  const close=vi.fn(),click=vi.fn();vi.stubGlobal('createImageBitmap',vi.fn(async()=>({width:640,height:320,close})));
  const context={drawImage:vi.fn(),fillText:vi.fn()};const canvas={getContext:()=>context,toBlob:(done:(blob:Blob)=>void)=>done(new Blob(['copy'],{type:'image/png'}))};vi.stubGlobal('document',{createElement:(name:string)=>name==='canvas'?canvas:{click}});
  vi.mocked(api.request).mockRejectedValueOnce(Error('session_changed'));
  await expect(downloadWatermarkedCopy('/file','x.png',preference)).rejects.toThrow('session_changed');expect(api.request).toHaveBeenCalledWith('GET','/auth/session',undefined,{'X-ORAFO-Actor-ID':'actor-a','X-ORAFO-Workspace-ID':'workspace-a'});expect(click).not.toHaveBeenCalled();expect(close).toHaveBeenCalledOnce();
 });
});
