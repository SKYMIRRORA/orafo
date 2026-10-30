import {afterEach,expect,it,vi} from 'vitest';
import {createElement} from 'react';
import {renderToStaticMarkup} from 'react-dom/server';
import {StorySeriesPanel} from '@/components/canvas/story-series';
import {LocalEditorDraftStore} from './editor-draft';
const id=(n:number)=>`c9000000-0000-4000-8000-${String(n).padStart(12,'0')}`;
afterEach(()=>vi.unstubAllGlobals());
it('shows the recovered half-edited story time on the first render, before any network hydration',()=>{
 const rows=new Map<string,string>(),storage={get length(){return rows.size},key:(n:number)=>[...rows.keys()][n]??null,getItem:(k:string)=>rows.get(k)??null,setItem:(k:string,v:string)=>rows.set(k,v),removeItem:(k:string)=>rows.delete(k),clear:()=>rows.clear()} as Storage;vi.stubGlobal('localStorage',storage);
 const draftScope=[id(3),id(4),id(1),id(2),id(5)],document={schemaVersion:1,title:'原联合记录未提交表单',members:[{id:id(6),projectId:id(1),branchId:id(2),entityId:id(5),scriptId:id(7),revision:1,entityRevision:1,documentSha256:'a'.repeat(64),episodeOrder:1}],subjects:[],knowledge:[],debts:[]},form={kind:'knowledge',id:id(8),fact:'',subject:'audience',state:'known',acquiredMember:'',acquiredBlock:'',order:'20',useMember:'',useBlock:'',useOrder:'35',obligation:'',plan:'',disposition:'tracking',reason:'',subjectName:''};
 const writer=new LocalEditorDraftStore([...draftScope,'story-series'],v=>v,storage);writer.setValue({id:id(9),revision:1,document,form,bindings:{}});expect(writer.getSnapshot().saved).toBe(true);
 const html=renderToStaticMarkup(createElement(StorySeriesPanel,{projectId:id(1),branchId:id(2),entityId:id(5),draftScope}));
 expect(html.match(/<input[^>]*aria-label="共享故事使用时点"[^>]*>/)?.[0]).toContain('value="35"');expect(html).toContain('原联合记录未提交表单');expect(html.match(/<input[^>]*aria-label="共享故事知情时点"[^>]*>/)?.[0]).toContain('value="20"');
});
