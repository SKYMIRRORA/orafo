import { createElement } from 'react';
import { renderToStaticMarkup } from 'react-dom/server';
import { describe,expect,it,vi } from 'vitest';
import { DramaCompletionEvidence,DramaCompletionPanel } from '@/components/canvas/drama-completion';
import { parseDramaCompletion,readDramaCompletion,type DramaCompletion } from './drama-completion';

const id=(n:number)=>`92000000-0000-4000-8000-${String(n).padStart(12,'0')}`;
const scope={workspaceId:id(1),userId:id(2),projectId:id(3),branchId:id(4),targetId:id(5)};
export function completionFixture():DramaCompletion{return{schemaVersion:1,planId:id(10),planRevision:2,coverage:'current_generations',tasks:[{taskId:id(11),generation:2,runId:id(12),taskType:'episode.revise',taskState:'delivered',runState:'succeeded',artifacts:[{artifactId:id(13),contractPassed:true,disposition:'delivered',reviews:[],adoptions:[{commandId:id(14),kind:'script',state:'pending'}],consumers:[{taskId:id(15),generation:1,kind:'context_accepted',receiptId:id(16)}]}],gaps:['independent_review_not_recorded','adoption_not_recorded','downstream_read_not_recorded']}]};}
describe('original completion evidence',()=>{
 it('performs only one GET of the selected original plan and rejects foreign/duplicate evidence',async()=>{
  const request=vi.fn().mockResolvedValue(completionFixture());
  expect((await readDramaCompletion(scope,id(10),{request})).tasks[0].runState).toBe('succeeded');
  expect(request).toHaveBeenCalledExactlyOnceWith('GET',`/runtime/drama-agents/v1/plans/${id(10)}/completion`);
  expect(()=>parseDramaCompletion(completionFixture(),id(99))).toThrow('原计划不符');
  const duplicate=completionFixture();duplicate.tasks.push({...duplicate.tasks[0]});expect(()=>parseDramaCompletion(duplicate,id(10))).toThrow();
  const privateBody={...completionFixture(),report:'private'};expect(()=>parseDramaCompletion(privateBody,id(10))).toThrow();
 });
 it('keeps successful execution, pending adoption and context acceptance separate',()=>{
  const html=renderToStaticMarkup(createElement(DramaCompletionEvidence,{report:completionFixture()}));
  for(const text of ['运行成功只说明原执行状态','原采用回执待核对','仅上下文签收','尚未记录这份产物的独审','尚未记录下游完整读取','不判断作品质量'])expect(html).toContain(text);
  expect(html).not.toContain('已查到原采用回执');expect(html).not.toContain('已查到完整读取回执');
 });
 it('preserves missing run state and provides an explicit read action on initial render',()=>{
  const report=completionFixture();report.tasks[0].runState=null;
  expect(renderToStaticMarkup(createElement(DramaCompletionEvidence,{report}))).toContain('原运行记录尚未取得');
  const html=renderToStaticMarkup(createElement(DramaCompletionPanel,{scope,planId:id(10),planRevision:2}));
  expect(html).toContain('读取完成证据');expect(html).not.toContain('运行成功');
 });
});
