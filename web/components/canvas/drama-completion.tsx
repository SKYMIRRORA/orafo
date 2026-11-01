"use client";

import { useEffect, useRef, useState } from 'react';
import { readDramaCompletion, type DramaCompletion } from '@/lib/orafo/drama-completion';
import { dramaTaskLabel, type DramaScope } from '@/lib/orafo/drama-production';
import { dramaSurfaceScopeNote } from '@/lib/orafo/drama-surface-honesty';
import './drama-completion.css';

const states: Record<string,string> = { succeeded: '运行成功', running: '执行中', queued: '排队中', failed: '运行失败', cancelled: '已取消', waiting_external: '结果待核对', interrupted: '结果待核对', waiting_input: '等待补充', waiting_approval: '等待确认', blocked: '等待处理' };
const gaps: Record<string,string> = { run_not_recorded: '尚未读到原运行记录', run_not_succeeded: '原运行尚未成功', artifact_not_recorded: '尚未记录本代产物', artifact_contract_not_passed: '产物合同未通过', independent_review_not_recorded: '尚未记录这份产物的独审', review_has_open_findings: '独审仍有未闭问题', review_run_not_succeeded: '有独审运行尚未成功', review_contract_not_passed: '有独审报告合同尚未通过', review_eligibility_not_checked: '采用资格仍需从原候选核对', adoption_not_recorded: '尚未记录人工采用', downstream_read_not_recorded: '尚未记录下游完整读取', specialty_independent_review_not_recorded: '专项建议尚未记录独立复核' };
export function DramaCompletionEvidence({ report }: { report: DramaCompletion }) {
  return <div className="drama-completion-evidence">
    <details className="drama-tip"><summary>完成证据说明</summary><p className="drama-note">当前计划 v{report.planRevision}，仅显示各任务当前代次。运行、候选、独审、人工采用与下游读取分别核对。历史记录保留在原任务中；这里不判断作品质量或整项目验收。</p></details>
    {!report.tasks.length && <p>此计划尚未记录可核对的文字任务。</p>}
    {report.tasks.map(task => <article key={task.taskId}>
      <h4>{dramaTaskLabel(task.taskType)} · 第 {task.generation} 代</h4>
      <p>{task.runState === null ? '原运行记录尚未取得' : states[task.runState] ?? task.runState}。运行成功只说明原执行状态。</p>
      <details><summary>原任务与运行编号</summary><p>任务 {task.taskId}<br />Run {task.runId}</p></details>
      {task.artifacts.map(artifact => <section key={artifact.artifactId} aria-label="产物完成证据">
        <p><strong>候选</strong> {artifact.contractPassed ? '合同检查通过' : '合同检查未通过'} · {artifact.disposition === 'accepted' ? '任务已接收' : artifact.disposition === 'delivered' ? '已交付候选' : artifact.disposition}</p>
        <details><summary>原候选编号</summary><p>{artifact.artifactId}</p></details>
        <p><strong>独立审阅</strong> {!artifact.reviews.length ? '尚未记录' : '已记录原报告，结论与采用资格须在原候选中核对'}</p>
        {artifact.reviews.map(review => <details key={review.artifactId}><summary>{dramaTaskLabel(review.taskType)} · 第 {review.generation} 代{review.openFindingIds.length ? ' · 仍有未闭问题' : ' · 已登记问题中无未闭项'}</summary><p>报告 {review.artifactId}<br />{review.runState ? states[review.runState] ?? review.runState : '原运行状态未取得'} · {review.contractPassed ? '报告合同通过' : '报告合同未通过'}</p><p>未闭问题 {review.openFindingIds.length} 项，已登记关闭 {review.closedFindingIds.length} 项。没有未闭项不能替代完整复验或用户认可。</p></details>)}
        <p><strong>人工采用</strong> {!artifact.adoptions.length ? '尚未记录' : ''}</p>
        {artifact.adoptions.map(adoption => <details key={adoption.commandId}><summary>{adoption.kind === 'shots' ? '文字分镜' : '原稿'} · {adoption.state === 'applied' ? '已查到原采用回执' : '原采用回执待核对'}</summary><p>{adoption.commandId}</p><p>这是原采用时的记录，当前正文或镜头可能已继续修改。</p></details>)}
        <p><strong>下游使用</strong> {!artifact.consumers.length ? '尚未记录读取或签收' : ''}</p>
        {artifact.consumers.map(consumer => <details key={`${consumer.kind}:${consumer.taskId}:${consumer.generation}:${consumer.receiptId}`}><summary>{consumer.kind === 'read' ? '已查到完整读取所用回执' : '仅上下文签收，尚不能据此判断已读'}</summary><p>接收任务 {consumer.taskId} · 第 {consumer.generation} 代<br />回执 {consumer.receiptId}</p><p>这些原回执证明已完整读取这份固定候选。读取不表示已人工采用或已经入片。</p></details>)}
      </section>)}
      {task.gaps.length > 0 && <p className="drama-note">仍需核对：{task.gaps.map(code => gaps[code]).join('；')}。这些是证据缺口，不代表每类任务都需要采用。</p>}
    </article>)}
  </div>;
}
export function DramaCompletionPanel({ scope, planId, planRevision }: { scope: DramaScope; planId: string; planRevision: number }) {
  const [report,setReport] = useState<DramaCompletion | null>(null), [error,setError] = useState(''), [busy,setBusy] = useState(false);
  const epoch = useRef(0);
  useEffect(() => { epoch.current++; setReport(null); setError(''); setBusy(false); return () => { epoch.current++; }; }, [scope.workspaceId,scope.userId,scope.projectId,scope.branchId,planId,planRevision]);
  const read = async () => {
    const request = ++epoch.current; setBusy(true); setError(''); setReport(null);
    try { const value = await readDramaCompletion(scope,planId); if (request === epoch.current) setReport(value); }
    catch (cause) { if (request === epoch.current) setError(cause instanceof Error ? cause.message : '完成证据暂时无法读取，请保留原任务后重试。'); }
    finally { if (request === epoch.current) setBusy(false); }
  };
  return <details className="drama-completion"><summary>完成证据与剩余关口</summary><p className="drama-note" role="note">{dramaSurfaceScopeNote()}</p><details className="drama-tip"><summary>读取说明</summary><p className="drama-note">从服务端读取原记录，不创建任务或调用模型。</p></details><button type="button" disabled={busy} onClick={() => void read()}>{busy ? '正在读取原证据' : '读取完成证据'}</button>{error && <p className="drama-error" role="alert">{error}</p>}{report && <DramaCompletionEvidence report={report} />}</details>;
}
